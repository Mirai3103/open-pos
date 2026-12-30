import { describe, expect, it } from "bun:test";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderToStaticMarkup } from "react-dom/server";
import { CashCountDialog } from "./cash-count-dialog";
import { StartReconciliationModalContent } from "./open-shift-dashboard";

function renderWithQuery(node: React.ReactElement): string {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return renderToStaticMarkup(
    <QueryClientProvider client={client}>{node}</QueryClientProvider>,
  );
}

describe("cash count dialog scroll safety", () => {
  it("uses max-h-[90vh] overflow-y-auto instead of overflow-hidden on both guided cash-count modals", () => {
    const cashCountHtml = renderWithQuery(
      <CashCountDialog
        shiftId="shift-1"
        isOpen
        onClose={() => {}}
        expectedCashVnd={1_330_500}
        guidedMode
      />,
    );
    expect(cashCountHtml).toContain("max-h-[90vh]");
    expect(cashCountHtml).toContain("overflow-y-auto");
    expect(cashCountHtml).not.toMatch(/data-slot="modal-panel"[^>]*overflow-hidden/);

    const reconcileHtml = renderToStaticMarkup(
      <StartReconciliationModalContent
        blindCountOn={false}
        expectedCashVnd={1_330_500}
        countMode="denomination"
        quickTotalInput=""
        counts={{}}
        isPending={false}
        error={null}
        onClose={() => {}}
        onModeChange={() => {}}
        onQuickTotalInputChange={() => {}}
        onCountsChange={() => {}}
        onQuickFill={() => {}}
        onSubmit={() => {}}
      />,
    );
    expect(reconcileHtml).toContain("max-h-[90vh]");
    expect(reconcileHtml).toContain("overflow-y-auto");
    expect(reconcileHtml).not.toMatch(/data-slot="modal-panel"[^>]*overflow-hidden/);
  });
});
