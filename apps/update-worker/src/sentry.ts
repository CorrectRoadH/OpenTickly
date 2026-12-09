import { traceOperation } from "@opentickly/monitoring/operations";
import { officialSentryDsn } from "./sentry-dsn.ts";
import { envelopePrivacy } from "@opentickly/monitoring/envelope";
import * as Sentry from "@sentry/cloudflare";
import { wrapRequestHandler } from "@sentry/cloudflare/request";
import { privacyOptions, telemetryConfig } from "@opentickly/monitoring/policy";
import type { WorkerEnv } from "./types.ts";

const NON_PRODUCTION_ENVIRONMENTS = new Set([
  "ci",
  "dev",
  "development",
  "local",
  "preview",
  "test",
]);

function isTruthyCI(value: unknown): boolean {
  if (typeof value !== "string") return false;
  const normalized = value.trim().toLowerCase();
  return normalized === "true" || normalized === "1";
}

function isLocalHostname(hostname: string): boolean {
  const normalized = hostname.trim().toLowerCase();
  return (
    normalized === "localhost" ||
    normalized === "127.0.0.1" ||
    normalized === "[::1]" ||
    normalized === "::1" ||
    normalized.endsWith(".localhost")
  );
}

function isNonProductionEnvironment(env: WorkerEnv, checkProcessCI: boolean): boolean {
  if (isTruthyCI(env.CI)) return true;
  if (checkProcessCI && typeof process !== "undefined" && isTruthyCI(process.env?.CI)) {
    return true;
  }
  const environment = env.SENTRY_ENVIRONMENT?.trim().toLowerCase();
  if (environment && NON_PRODUCTION_ENVIRONMENTS.has(environment)) return true;
  return false;
}

export function sentryOptions(env: WorkerEnv, production?: boolean) {
  const explicitProduction = production !== undefined;
  const enabled =
    production ??
    (typeof __SENTRY_UPDATE_PRODUCTION__ !== "undefined" && __SENTRY_UPDATE_PRODUCTION__);
  if (!enabled) return;
  if (isNonProductionEnvironment(env, !explicitProduction)) return;
  const config = telemetryConfig({
    dsn: officialSentryDsn,
    environment: env.SENTRY_ENVIRONMENT,
    release:
      typeof __SENTRY_UPDATE_RELEASE__ === "undefined"
        ? env.SENTRY_RELEASE
        : __SENTRY_UPDATE_RELEASE__,
  });
  if (!config) return undefined;
  return {
    ...privacyOptions("update", config),
    tracesSampleRate: 0.01,
    tracePropagationTargets: [],
    integrations: [
      envelopePrivacy(config, "update"),
      Sentry.linkedErrorsIntegration(),
      Sentry.spanStreamingIntegration(),
    ],
    defaultIntegrations: false as const,
  };
}
const responseErrorCauses = new WeakMap<Response, unknown>();

/**
 * Associates a caught error cause with an HTTP 5xx Response so monitorWorker's
 * synthesized `HTTP 5xx` Sentry event preserves the original error chain.
 */
export function attachResponseErrorCause<T extends Response>(response: T, cause: unknown): T {
  responseErrorCauses.set(response, cause);
  return response;
}

export function captureUpdateError(error: unknown, status: number) {
  if (status >= 400 && status < 500) return;
  Sentry.captureException(error, { tags: { "http.status_code": String(status) } });
}
declare const __SENTRY_UPDATE_RELEASE__: string;
declare const __SENTRY_UPDATE_PRODUCTION__: boolean;
type FetchHandler = {
  fetch(request: Request, env: WorkerEnv, ctx: ExecutionContext): Promise<Response>;
};
export function monitorWorker(
  handler: FetchHandler,
  optionsForEnv: (env: WorkerEnv) => Sentry.CloudflareOptions | undefined = sentryOptions,
): FetchHandler {
  const originalRequests = new WeakMap<Request, Request>();
  const instrumented = {
    ...handler,
    async fetch(request: Request, env: WorkerEnv, ctx: ExecutionContext) {
      const original = originalRequests.get(request) ?? request;
      const route = new URL(original.url).pathname === "/" ? "/" : "unmatched";
      let responseStatus = 500;
      Sentry.getIsolationScope().addEventProcessor((event) => {
        if (original.signal.aborted) return null;
        event.tags = {
          ...event.tags,
          route,
          "http.method": original.method,
          "http.status_code": event.tags?.["http.status_code"] ?? String(responseStatus),
        };
        event.request = { ...event.request, url: original.url, method: original.method };
        event.transaction ??= "update.request";
        return event;
      });
      const root = Sentry.getActiveSpan();
      if (root) Sentry.updateSpanName(root, "update.request");
      return traceOperation(
        "update.request",
        async () => {
          const response = await handler.fetch(original, env, ctx);
          responseStatus = response.status;
          if (responseStatus >= 500) {
            const cause = responseErrorCauses.get(response);
            responseErrorCauses.delete(response);
            const message = `HTTP ${responseStatus} ${response.statusText}`.trimEnd();
            captureUpdateError(
              cause !== undefined ? new Error(message, { cause }) : new Error(message),
              responseStatus,
            );
          }
          return response;
        },
        root,
      );
    },
  };
  const wrapped = Sentry.withSentry(optionsForEnv, instrumented);
  return {
    ...handler,
    fetch(request: Request, env: WorkerEnv, ctx: ExecutionContext) {
      if (isLocalHostname(new URL(request.url).hostname) || !optionsForEnv(env)) {
        return handler.fetch(request, env, ctx);
      }
      const headers = new Headers(request.headers);
      const trace = headers.get("sentry-trace") ?? "";
      const match = trace.match(/^([a-f0-9]{32})-([a-f0-9]{16})(?:-([01]))?$/);
      if (!match || /^0+$/.test(match[1]!) || /^0+$/.test(match[2]!))
        headers.delete("sentry-trace");
      headers.delete("baggage");
      // Only the SDK sees this metadata carrier; business receives the original body/signal.
      const carrier = new Request(request.url, {
        method: request.method,
        headers,
        signal: request.signal,
      });
      originalRequests.set(carrier, request);
      const result =
        request.method === "HEAD" || request.method === "OPTIONS"
          ? wrapRequestHandler(
              { options: optionsForEnv(env)!, request: carrier, context: ctx },
              () => instrumented.fetch(carrier, env, ctx),
            )
          : wrapped.fetch(carrier, env, ctx);
      return result.finally(() => originalRequests.delete(carrier));
    },
  };
}
