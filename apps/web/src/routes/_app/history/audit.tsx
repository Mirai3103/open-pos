import { createFileRoute } from "@tanstack/react-router";
import { requireCapability } from "@/lib/guards";

/**
 * Placeholder so the "Nhật ký" tab has somewhere valid to land. Task 8
 * replaces the body with the audit history read.
 */
export const Route = createFileRoute("/_app/history/audit")({
  beforeLoad: () => requireCapability("audit.inspect"),
  component: () => (
    <div className="rounded-2xl border border-border bg-card p-6 text-sm text-muted-foreground">
      Nhật ký hoạt động đang được hoàn thiện.
    </div>
  ),
});
