import { QueryClientProvider, type QueryClient } from "@tanstack/react-query";
import { RouterProvider } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { Toaster } from "sonner";

import { AppDisplayProvider } from "./AppDisplayProvider.tsx";
import { type AppRouter } from "./create-app-router.tsx";
import "./i18n.ts";
import { useTheme } from "./theme-context.tsx";

type AppProvidersProps = {
  queryClient: QueryClient;
  router: AppRouter;
};

export function AppProviders({ queryClient, router }: AppProvidersProps): ReactElement {
  return (
    <AppDisplayProvider>
      <QueryClientProvider client={queryClient}>
        <RouterProvider router={router} />
        <AppToaster />
      </QueryClientProvider>
    </AppDisplayProvider>
  );
}

// Keep phone toasts clear of the status bar and home indicator.
const MOBILE_TOAST_OFFSET = {
  bottom: "calc(16px + env(safe-area-inset-bottom))",
  top: "calc(16px + env(safe-area-inset-top))",
};

function AppToaster(): ReactElement {
  const { resolvedTheme } = useTheme();
  return (
    <Toaster
      mobileOffset={MOBILE_TOAST_OFFSET}
      position="bottom-right"
      richColors
      theme={resolvedTheme}
    />
  );
}
