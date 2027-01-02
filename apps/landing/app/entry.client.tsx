import { initBrowser } from "@opentickly/monitoring/browser";
import { startTransition, StrictMode, type ComponentProps } from "react";
import { hydrateRoot } from "react-dom/client";
import { HydratedRouter } from "react-router/dom";
import { installStaleChunkRecovery, shouldInitLandingSentry } from "./lib/client-runtime.ts";
import { officialSentryDsn } from "./lib/sentry-dsn.ts";

if (
  shouldInitLandingSentry({
    prod: import.meta.env.PROD,
    hostname: window.location.hostname,
  })
) {
  initBrowser("landing", {
    dsn: officialSentryDsn,
    environment: import.meta.env.VITE_SENTRY_ENVIRONMENT || "production",
    release: import.meta.env.VITE_SENTRY_RELEASE,
  });
}

installStaleChunkRecovery();

const fetchNavigationData: NonNullable<
  ComponentProps<typeof HydratedRouter>["unstable_fetch"]
> = async (request, context) => {
  if (context.type !== "navigation" || context.fetcherKey !== null || request.method !== "GET") {
    return fetch(request);
  }

  const url = new URL(request.url);
  if (url.origin !== window.location.origin || !url.pathname.endsWith(".data")) {
    return fetch(request);
  }

  try {
    return await fetch(request);
  } catch (error) {
    if (!(error instanceof TypeError) || request.signal.aborted) throw error;
    return fetch(request);
  }
};

startTransition(() => {
  hydrateRoot(
    document,
    <StrictMode>
      <HydratedRouter unstable_fetch={fetchNavigationData} />
    </StrictMode>,
  );
});
