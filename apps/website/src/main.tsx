import { initDemoTelemetry } from "@opentickly/monitoring/browser";

import { captureInstallPrompt } from "./shared/pwa/install-prompt.ts";
import {
  recoverFromStaleChunks,
  registerServiceWorker,
} from "./shared/pwa/register-service-worker.ts";

initDemoTelemetry();
captureInstallPrompt();
recoverFromStaleChunks();

if (import.meta.env.PROD && "serviceWorker" in navigator) {
  window.addEventListener(
    "load",
    () => {
      const base = import.meta.env.BASE_URL;
      registerServiceWorker(`${base}sw.js`, base);
    },
    { once: true },
  );
}

void import("./app/bootstrap.tsx");
