import { initDemoTelemetry } from "@opentickly/monitoring/browser";
initDemoTelemetry();

if (import.meta.env.PROD && "serviceWorker" in navigator) {
  window.addEventListener(
    "load",
    () => {
      const base = import.meta.env.BASE_URL;
      // Private browsing, in-app WebViews, and browser policies reject
      // registration by design; the app then runs without offline caching.
      // Handling the rejection keeps it out of the global error reporter.
      void navigator.serviceWorker.register(`${base}sw.js`, { scope: base }).catch(() => {});
    },
    { once: true },
  );
}

void import("./app/bootstrap.tsx");
