import { createFileRoute, Outlet, useRouterState } from "@tanstack/react-router";
import { PosHeader } from "@/components/layout/pos-header";
import { LockOverlay } from "@/features/auth/components/lock-overlay";
import { ManagerApprovalDialog } from "@/components/feedback/manager-approval-dialog";
import { useActivityPing } from "@/hooks/use-activity-ping";
import { requireAuthenticated } from "@/lib/guards";
import { useChangeSignals } from "@/features/realtime/hooks/use-change-signals";
import { useSessionStore } from "@/stores/use-session-store";

export const Route = createFileRoute("/_app")({
  beforeLoad: () => requireAuthenticated(),
  component: AppLayout,
});

function AppLayout() {
  const state = useSessionStore((s) => s.state);
  useActivityPing();
  useChangeSignals();
  // Quản lý is a full-screen dashboard with its own navigation.
  const inManage = useRouterState({ select: (s) => s.location.pathname === "/manage" || s.location.pathname.startsWith("/manage/") });

  return (
    <div className="flex h-full w-full flex-col overflow-hidden bg-background text-foreground">
      {!inManage && <PosHeader />}
      <main className="min-h-0 flex-1 overflow-hidden">
        <Outlet />
      </main>
      {state === "locked" && <LockOverlay />}
      <ManagerApprovalDialog />
    </div>
  );
}
