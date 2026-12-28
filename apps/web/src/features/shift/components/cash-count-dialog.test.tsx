import { describe, expect, it } from "bun:test";
import { readFileSync } from "node:fs";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderToStaticMarkup } from "react-dom/server";
import {
  CashCountDialog,
  applyCashCountModeChange,
  applyCashCountQuickFill,
  applyGuidedChange,
  computeCountedCash,
  createCashCountFormState,
  parseWholeVnd,
} from "./cash-count-dialog";
import { StartReconciliationModalContent } from "./open-shift-dashboard";

function renderWithQuery(node: React.ReactElement): string {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return renderToStaticMarkup(
    <QueryClientProvider client={client}>{node}</QueryClientProvider>,
  );
}

describe("cash count entry state transitions", () => {
  it("parses exact whole VND integers including non-1,000 multiples", () => {
    expect(parseWholeVnd("1330500")).toBe(1_330_500);
    expect(parseWholeVnd("1.330.500")).toBe(1_330_500);
    expect(parseWholeVnd("")).toBe(0);
  });

  it("initializes in quick mode when guided and denomination mode when blind", () => {
    expect(createCashCountFormState(true).countMode).toBe("quick");
    expect(createCashCountFormState(false).countMode).toBe("denomination");
  });

  it("preserves in-progress denomination counts when blind_shift_count toggles OFF (false -> true)", () => {
    const midCount = {
      ...createCashCountFormState(false),
      counts: { 500_000: 2, 100_000: 1 },
      countsDirty: true,
    };

    const afterFlip = applyGuidedChange(midCount, true);
    expect(afterFlip).toBe(midCount);
    expect(afterFlip.countMode).toBe("denomination");
    expect(afterFlip.counts).toEqual({ 500_000: 2, 100_000: 1 });
    expect(computeCountedCash(afterFlip, true)).toEqual({
      effectiveMode: "denomination",
      countedCash: 1_100_000,
    });
  });

  it("clears only guided fields and preserves denomination counts when blind_shift_count toggles ON (true -> false)", () => {
    const guidedState = {
      countMode: "quick" as const,
      quickTotalInput: "1330500",
      counts: { 200_000: 3 },
      countsDirty: true,
      error: "Lỗi cũ",
    };

    const afterFlip = applyGuidedChange(guidedState, false);
    expect(afterFlip).toEqual({
      countMode: "denomination",
      quickTotalInput: "",
      counts: { 200_000: 3 },
      countsDirty: false,
      error: null,
    });
    expect(computeCountedCash(afterFlip, false)).toEqual({
      effectiveMode: "denomination",
      countedCash: 600_000,
    });
  });

  it("preserves quick-total value when toggling to denomination without editing counts, and syncs when edited", () => {
    const filled = applyCashCountQuickFill(createCashCountFormState(true), 1_330_500);
    expect(filled.quickTotalInput).toBe("1330500");

    const toDenom = applyCashCountModeChange(filled, "quick", "denomination");
    const backUnchanged = applyCashCountModeChange(toDenom, "denomination", "quick");
    expect(backUnchanged.quickTotalInput).toBe("1330500");

    const editedDenom = { ...toDenom, counts: { 500_000: 2 }, countsDirty: true };
    const backSynced = applyCashCountModeChange(editedDenom, "denomination", "quick");
    expect(backSynced.quickTotalInput).toBe("1000000");
    expect(backSynced.countsDirty).toBe(false);
  });

  it("clamps negative, non-finite, and fractional quick-fill expected cash values without sign-flipping", () => {
    const base = createCashCountFormState(true);

    const negFilled = applyCashCountQuickFill(base, -50_000);
    expect(negFilled.quickTotalInput).toBe("0");
    expect(computeCountedCash(negFilled, true).countedCash).toBe(0);

    expect(applyCashCountQuickFill(base, Number.NaN).quickTotalInput).toBe("0");
    expect(applyCashCountQuickFill(base, Number.POSITIVE_INFINITY).quickTotalInput).toBe("0");
    expect(applyCashCountQuickFill(base, Number.NEGATIVE_INFINITY).quickTotalInput).toBe("0");
    expect(applyCashCountQuickFill(base, -0).quickTotalInput).toBe("0");
    expect(applyCashCountQuickFill(base, 123_456.9).quickTotalInput).toBe("123456");
  });
});

describe("cash count dialog invariants and scroll safety", () => {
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

  it("does not reset counts via useEffect([isOpen, showGuided]) and shares useCashCountEntry", () => {
    const cashSource = readFileSync(new URL("./cash-count-dialog.tsx", import.meta.url), "utf8");
    const dashboardSource = readFileSync(
      new URL("./open-shift-dashboard.tsx", import.meta.url),
      "utf8",
    );

    expect(cashSource).not.toContain("useEffect");
    expect(cashSource).toContain("useCashCountEntry");
    expect(dashboardSource).toContain("useCashCountEntry");
  });
});
