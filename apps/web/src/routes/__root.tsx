import * as React from "react";
import { createRootRoute, Outlet, useRouter, useRouterState } from "@tanstack/react-router";
import { QueryClientProvider } from "@tanstack/react-query";
import { ThemeProvider } from "next-themes";
import { queryClient } from "@/lib/query-client";
import { hydrateSession } from "@/lib/guards";
import { documentTitle } from "@/lib/route-title";
import { useSessionStore } from "@/stores/use-session-store";
import { usePreferencesStore } from "@/stores/use-preferences-store";
import { ensureDesktopConfigLoaded, useDesktopStore } from "@/stores/use-desktop-store";
import { DesktopServerSetup } from "@/features/desktop/components/desktop-server-setup";
import { ChangeServerDialog } from "@/features/desktop/components/change-server-dialog";
import { ConnectionBanner } from "@/components/connection-banner";
import { Toaster } from "@/components/ui/sonner";

export const Route = createRootRoute({
  beforeLoad: async () => {
    const desktop = await ensureDesktopConfigLoaded();
    if (desktop.isDesktop && !desktop.serverUrl) return;
    await hydrateSession();
  },
  component: RootComponent,
});

function RootComponent() {
  const state = useSessionStore((s) => s.state);
  const isDesktop = useDesktopStore((s) => s.isDesktop);
  const serverUrl = useDesktopStore((s) => s.serverUrl);
  const router = useRouter();
  const zoom = usePreferencesStore((s) => s.zoom);
  const pathname = useRouterState({ select: (s) => s.location.pathname });

  // Tailwind sizes in rem, so scaling the root font size scales the whole app.
  React.useEffect(() => {
    document.documentElement.style.fontSize = `${zoom}%`;
  }, [zoom]);

  // Route-specific tab title for history and screen readers (WCAG 2.4.2).
  React.useEffect(() => {
    document.title = documentTitle(pathname);
  }, [pathname]);

  React.useEffect(() => {
    // Wait until a Desktop client has a configured server before routing
    // unauthenticated sessions to login.
    if (isDesktop && !serverUrl) return;
    // Infrastructure paths (the 401 interceptor, the global 403 resolution,
    // sign-out from the lock overlay) end the session without a navigation
    // attached; this effect is the single place that routes a dead session
    // to the login screen.
    if (state === "signed_out") {
      void router.navigate({ to: "/auth/login" });
    }
  }, [state, isDesktop, serverUrl, router]);

  return (
    <ThemeProvider attribute="class" defaultTheme="light" storageKey="pos_theme" disableTransitionOnChange>
      <QueryClientProvider client={queryClient}>
        {isDesktop && !serverUrl ? (
          <DesktopServerSetup />
        ) : (
          <div className="flex h-dvh w-screen flex-col overflow-hidden">
            <ChangeServerDialog />
            <ConnectionBanner />
            <div className="min-h-0 flex-1 overflow-auto">
              <Outlet />
            </div>
          </div>
        )}
        <Toaster />
      </QueryClientProvider>
    </ThemeProvider>
  );
}
