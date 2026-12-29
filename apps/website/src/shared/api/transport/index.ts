import { captureTraceContext } from "@opentickly/monitoring/operations";

type Success<R> = R[Extract<keyof R, `2${string}`>];
type Result<R> = { data: Success<R>; error: undefined; request: Request; response: Response };
type Failure = { data: undefined; error: unknown; request?: Request; response?: Response };
export type RequestResult<R, Throw extends boolean> = Throw extends true
  ? Result<R>
  : Result<R> | Failure;

type Controls = {
  fetch?: typeof fetch;
  signal?: AbortSignal;
  headers?: HeadersInit;
  parseAs?: "blob" | "text" | "json" | "arrayBuffer";
  auth?: () => Promise<string>;
};

export type Options<T, Throw extends boolean> = Omit<T, "headers"> &
  Controls & {
    client?: Client;
    contentType?: { request?: string };
    throwOnError?: Throw;
  };

export type ResponseErrorConfig<T> = T | string | Record<string, unknown>;
export type RequestConfig<Throw extends boolean = boolean> = Controls & {
  method: string;
  url: string;
  path?: Record<string, unknown>;
  query?: Record<string, unknown>;
  body?: unknown;
  contentType?: { request?: string };
  throwOnError?: Throw | false;
  security?: readonly { type: string; scheme: string }[];
  styles?: {
    path?: Record<string, unknown>;
    query?: Record<string, { style: string; explode: boolean }>;
  };
};

type Client = <R, Throw extends boolean = false>(
  config: RequestConfig<Throw>,
) => Promise<RequestResult<R, Throw>>;

function parameter(value: unknown): string {
  if (typeof value === "object" && value !== null)
    throw new TypeError("Expected a scalar URL parameter");
  return String(value);
}

function buildUrl(prefix: string, config: RequestConfig) {
  const path = config.url.replace(/\{([^}]+)\}/g, (_, key: string) => {
    const value = config.path?.[key];
    if (value == null) throw new Error(`Missing path parameter: ${key}`);
    return Array.isArray(value)
      ? value.map((item) => encodeURIComponent(parameter(item))).join(",")
      : encodeURIComponent(parameter(value));
  });
  const url = new URL((globalThis.location?.origin ?? "http://localhost") + prefix + path);
  for (const [key, value] of Object.entries(config.query ?? {})) {
    if (value == null) continue;
    if (Array.isArray(value)) {
      if (config.styles?.query?.[key]?.explode === false)
        url.searchParams.set(key, value.join(","));
      else for (const item of value) url.searchParams.append(key, parameter(item));
    } else if (typeof value === "object") {
      for (const [name, item] of Object.entries(value))
        url.searchParams.append(`${key}[${name}]`, parameter(item));
    } else url.searchParams.append(key, parameter(value));
  }
  return url;
}

function serialize(config: RequestConfig, headers: Headers): BodyInit | undefined {
  const { body } = config;
  if (body === undefined) return;
  if (body instanceof FormData) {
    headers.delete("content-type");
    return body;
  }
  const type = config.contentType?.request ?? "application/json";
  if (type === "multipart/form-data") {
    headers.delete("content-type");
    const form = new FormData();
    for (const [key, value] of Object.entries(body ?? {})) {
      if (value == null) continue;
      for (const item of Array.isArray(value) ? value : [value]) {
        form.append(
          key,
          typeof item === "string" || item instanceof Blob ? item : JSON.stringify(item),
        );
      }
    }
    return form;
  }
  if (!headers.has("content-type")) headers.set("content-type", type);
  if (type === "text/plain" && typeof body === "string") return body;
  return JSON.stringify(body, (_, v) => (typeof v === "bigint" ? v.toString() : v));
}

async function readResponse(response: Response, parseAs: Controls["parseAs"]): Promise<unknown> {
  if (!response.ok) {
    const text = await response.text();
    let error: unknown = text;
    try {
      error = JSON.parse(text);
    } catch {
      /* Preserve non-JSON error bodies. */
    }
    throw error ?? text;
  }
  const type = response.headers.get("content-type")?.split(";")[0]?.trim();
  if (parseAs === "blob") return response.blob();
  if (parseAs === "arrayBuffer") return response.arrayBuffer();
  if (parseAs === "text") return response.text();
  if (response.status === 204 || response.headers.get("content-length") === "0") return {};
  if (!parseAs && type && !type.endsWith("json")) {
    if (type.startsWith("text/")) return response.text();
    if (type === "multipart/form-data") return response.formData();
    return response.blob();
  }
  const text = await response.text();
  return text ? JSON.parse(text) : {};
}

export function createClient(prefix = ""): Client {
  return async function request<R, Throw extends boolean = false>(
    config: RequestConfig<Throw>,
  ): Promise<RequestResult<R, Throw>> {
    const context = captureTraceContext();
    let request: Request | undefined;
    let response: Response | undefined;
    try {
      const headers = new Headers(config.headers);
      if (config.auth) headers.set("Authorization", `Bearer ${await config.auth()}`);
      const body = serialize(config, headers);
      const outgoing = new Request(buildUrl(prefix, config), {
        method: config.method,
        credentials: "same-origin",
        headers,
        body,
        signal: config.signal,
      });
      request = outgoing;
      const send = config.fetch ?? globalThis.fetch;
      response = await context.run(() => send(outgoing));
      const data = (await readResponse(response, config.parseAs)) as Success<R>;
      return { data, error: undefined, request, response };
    } catch (error) {
      if (config.throwOnError) throw error;
      return { data: undefined, error: error ?? {}, request, response } as RequestResult<R, Throw>;
    }
  };
}
export const client = createClient();
