import { ErrorBoundary } from "@opentickly/monitoring/browser";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";

import "./styles.css";
import { AppProviders } from "./AppProviders.tsx";
import { createAppRouter } from "./create-app-router.tsx";
import { connectQueryClientToPwa } from "../shared/pwa/query-bridge.ts";
import { createAppQueryClient } from "../shared/query/query-client.ts";
import { sessionQueryKey } from "../shared/query/web-shell.ts";
import { unwrapWebApiResult } from "../shared/api/web-client.ts";
import { getWebSession } from "../shared/api/web/index.ts";

const container = document.querySelector("#app");

if (!container) {
  throw new Error("Missing #app root container");
}

const queryClient = createAppQueryClient();
// The app's single cache drives offline-queue ownership, per-account cache
// isolation, and the "don't reload under a running timer" update rule.
connectQueryClientToPwa(queryClient);
const router = createAppRouter();

// Prefetch session before first render to avoid flash-of-login-screen.
// Errors are silently ignored — the route guards will handle unauthenticated state.
void queryClient.prefetchQuery({
  queryFn: () => unwrapWebApiResult(getWebSession()),
  queryKey: sessionQueryKey,
});

createRoot(container).render(
  <StrictMode>
    <ErrorBoundary>
      <AppProviders queryClient={queryClient} router={router} />
    </ErrorBoundary>
  </StrictMode>,
);
