import { describe, expect, it } from "bun:test";
import type {
  SalesPreparationUnitResponse,
  SalesServiceSessionResponse,
} from "@/api/generated/models";
import { ApiError } from "@/lib/unwrap";
import type { CancellationPrintInput } from "@/features/printing/use-operational-print";
import {
  buildCancellationPrintInput,
  CANCEL_UNIT_REASON_LABELS,
  CANCEL_UNIT_REASONS,
  createSessionCorrections,
  type SessionCorrectionsCommands,
  type SessionCorrectionsContext,
  type SessionCorrectionsEffects,
  type SessionCorrectionsPrintPort,
} from "./session-corrections";

const unit: SalesPreparationUnitResponse = {
  id: "u1",
  service_number: 12,
  item_name: "Trà đào",
  size_name: "L",
  modifiers: [{ option_name: " Ít đá " }, { option_name: "  " }],
  preparation_note: "Không ống hút",
  station_name: " Quầy bar ",
  skip_kitchen_ticket: true,
  print_label: false,
  priority: 2,
  state: "QUEUED",
};

const baseSession = (over: Partial<SalesServiceSessionResponse> = {}): SalesServiceSessionResponse => ({
  id: "s1",
  service_number: 12,
  service_mode: "DINE_IN",
  state: "ACTIVE",
  order_note: "Ghi chú đơn",
  tables: [
    { id: "t1", name: " Bàn 1 " },
    { id: "t2", name: "  " },
  ],
  draft: {
    state: "EDITABLE",
    items: [{ id: "di1", name: "Cà phê", price_vnd: 30_000, quantity: 1 }],
  },
  checks: [],
  orders: [],
  preparation_units: [],
  ...over,
});

const takeawaySession = (over: Partial<SalesServiceSessionResponse> = {}): SalesServiceSessionResponse =>
  baseSession({
    service_mode: "TAKEAWAY",
    tables: [],
    draft: { state: "EDITABLE", items: [] },
    ...over,
  });

const withdrawSession = () =>
  baseSession({
    orders: [{ id: "o1" }],
    checks: [
      {
        id: "c1",
        state: "OPEN",
        allocations: [{ id: "a1", name: "Trà đào", allocated_quantity: 1, submitted: false }],
        payments: [],
      },
    ],
  });

function setup(contextOverrides: Partial<SessionCorrectionsContext> = {}) {
  const calls: Array<{ method: string; args: unknown[] }> = [];
  const effectsLog: string[] = [];
  const printLog: Array<{ method: string; args: unknown[] }> = [];
  const errors: string[] = [];
  let commandOverrides: Partial<SessionCorrectionsCommands> = {};

  const commands: SessionCorrectionsCommands = {
    abandon: async (...args) => {
      calls.push({ method: "abandon", args });
      return commandOverrides.abandon ? commandOverrides.abandon(...args) : undefined;
    },
    clearDraft: async (...args) => {
      calls.push({ method: "clearDraft", args });
      return commandOverrides.clearDraft ? commandOverrides.clearDraft(...args) : undefined;
    },
    withdrawRound: async (...args) => {
      calls.push({ method: "withdrawRound", args });
      return commandOverrides.withdrawRound ? commandOverrides.withdrawRound(...args) : undefined;
    },
    cancelUnit: async (...args) => {
      calls.push({ method: "cancelUnit", args });
      return commandOverrides.cancelUnit ? commandOverrides.cancelUnit(...args) : undefined;
    },
    merge: async (...args) => {
      calls.push({ method: "merge", args });
      return commandOverrides.merge ? commandOverrides.merge(...args) : undefined;
    },
  };

  const effects: SessionCorrectionsEffects = {
    clearSession: () => effectsLog.push("clearSession"),
    leaveToFloor: () => effectsLog.push("leaveToFloor"),
    switchSession: (id) => effectsLog.push(`switchSession:${id}`),
    clearSendError: () => effectsLog.push("clearSendError"),
    onError: (message) => errors.push(message),
  };

  const print: SessionCorrectionsPrintPort = {
    canPrintKitchen: true,
    autoPrintCancellationTicket: (input) => {
      printLog.push({ method: "autoPrintCancellationTicket", args: [input] });
    },
    showPostCancelBanner: (itemName, input) => {
      printLog.push({ method: "showPostCancelBanner", args: [itemName, input] });
    },
  };

  const context: SessionCorrectionsContext = {
    activeSessionId: "s1",
    session: baseSession(),
    sendError: null,
    ...contextOverrides,
  };

  const corrections = createSessionCorrections({ context, commands, effects, print });
  return {
    corrections,
    calls,
    effectsLog,
    printLog,
    errors,
    print,
    context,
    setSession: (next: SessionCorrectionsContext) => corrections.sync(next),
    setCommands: (next: Partial<SessionCorrectionsCommands>) => {
      commandOverrides = next;
    },
    sync: (next: SessionCorrectionsContext) => corrections.sync(next),
  };
}

describe("Session Corrections workflow", () => {
  describe("cancel / abandon", () => {
    it("abandons a takeaway via draft with CUSTOMER_REQUEST and clears the session", async () => {
      const h = setup({ session: takeawaySession() });
      h.corrections.requestCancel("draft");
      expect(h.corrections.getState().cancelRequest).toEqual({
        surface: "draft",
        action: "abandon-takeaway",
      });
      expect(h.corrections.getState().isModalOpen).toBe(true);
      await h.corrections.confirmCancel();
      expect(h.calls).toEqual([{ method: "abandon", args: ["CUSTOMER_REQUEST"] }]);
      expect(h.effectsLog).toEqual(["clearSession"]);
      expect(h.corrections.getState().cancelRequest).toBeNull();
    });

    it("abandons a takeaway via check with CUSTOMER_LEFT", async () => {
      const h = setup({ session: takeawaySession() });
      h.corrections.requestCancel("check");
      await h.corrections.confirmCancel();
      expect(h.calls).toEqual([{ method: "abandon", args: ["CUSTOMER_LEFT"] }]);
      expect(h.effectsLog).toEqual(["clearSession"]);
    });

    it("clears a dine-in draft without clearing the session", async () => {
      const h = setup({ session: baseSession() });
      h.corrections.requestCancel("draft");
      expect(h.corrections.getState().cancelRequest?.action).toBe("clear-draft");
      await h.corrections.confirmCancel();
      expect(h.calls).toEqual([{ method: "clearDraft", args: [] }]);
      expect(h.effectsLog).toEqual([]);
    });

    it("abandons a table party and leaves to the floor when it had tables", async () => {
      const h = setup({ session: baseSession() });
      h.corrections.requestCancel("dine-in-panel");
      expect(h.corrections.getState().cancelRequest?.action).toBe("abandon-table");
      await h.corrections.confirmCancel();
      expect(h.calls).toEqual([{ method: "abandon", args: ["CUSTOMER_REQUEST"] }]);
      expect(h.effectsLog).toEqual(["leaveToFloor"]);
    });

    it("clears the session instead of leaving when the table party had no tables", async () => {
      const h = setup({ session: baseSession({ tables: [] }) });
      h.corrections.requestCancel("dine-in-panel");
      await h.corrections.confirmCancel();
      expect(h.effectsLog).toEqual(["clearSession"]);
    });

    it("routes failures to onError and still dismisses the confirm", async () => {
      const h = setup({ session: takeawaySession() });
      h.setCommands({
        abandon: async () => {
          throw new ApiError(400, "CANCEL_FAILED", "Không thể hủy đơn");
        },
      });
      h.corrections.requestCancel("draft");
      await h.corrections.confirmCancel();
      expect(h.errors).toEqual(["Không thể hủy đơn"]);
      expect(h.effectsLog).toEqual([]);
      expect(h.corrections.getState().cancelRequest).toBeNull();
    });

    it("does not open for a surface with no cancel action, and dismisses on request", () => {
      const h = setup({ session: baseSession() });
      h.corrections.requestCancel("check");
      expect(h.corrections.getState().cancelRequest).toBeNull();

      h.corrections.requestCancel("draft");
      h.corrections.dismissCancel();
      expect(h.corrections.getState().cancelRequest).toBeNull();
      expect(h.corrections.getState().isModalOpen).toBe(false);
    });
  });

  describe("withdraw round", () => {
    it("opens only for a dine-in session with sendError, orders and unsubmitted work", () => {
      const h = setup({ session: baseSession(), sendError: "Lỗi gửi bếp" });
      h.corrections.requestWithdraw();
      expect(h.corrections.getState().withdrawOpen).toBe(false);

      const takeaway = setup({ session: takeawaySession({ orders: [{ id: "o1" }] }), sendError: "x" });
      takeaway.corrections.requestWithdraw();
      expect(takeaway.corrections.getState().withdrawOpen).toBe(false);

      const valid = setup({ session: withdrawSession(), sendError: "Lỗi gửi bếp" });
      valid.corrections.requestWithdraw();
      expect(valid.corrections.getState().withdrawOpen).toBe(true);
      expect(valid.corrections.getState().isModalOpen).toBe(true);
    });

    it("withdraws, clears the stale send error and closes on success", async () => {
      const h = setup({ session: withdrawSession(), sendError: "Lỗi gửi bếp" });
      h.corrections.requestWithdraw();
      await h.corrections.confirmWithdraw("CUSTOMER_REQUEST", "Khách đổi ý");
      expect(h.calls).toEqual([
        { method: "withdrawRound", args: ["CUSTOMER_REQUEST", "Khách đổi ý"] },
      ]);
      expect(h.effectsLog).toEqual(["clearSendError"]);
      expect(h.corrections.getState().withdrawOpen).toBe(false);
    });

    it("keeps the dialog open and reports the error on failure", async () => {
      const h = setup({ session: withdrawSession(), sendError: "Lỗi gửi bếp" });
      h.setCommands({
        withdrawRound: async () => {
          throw new ApiError(400, "WITHDRAW_FAILED", "Không bỏ được đợt");
        },
      });
      h.corrections.requestWithdraw();
      await h.corrections.confirmWithdraw("CUSTOMER_REQUEST");
      expect(h.errors).toEqual(["Không bỏ được đợt"]);
      expect(h.effectsLog).toEqual([]);
      expect(h.corrections.getState().withdrawOpen).toBe(true);
    });

    it("dismisses without withdrawing", () => {
      const h = setup({ session: withdrawSession(), sendError: "Lỗi gửi bếp" });
      h.corrections.requestWithdraw();
      h.corrections.dismissWithdraw();
      expect(h.corrections.getState().withdrawOpen).toBe(false);
      expect(h.calls).toEqual([]);
    });
  });

  describe("cancel unit", () => {
    it("cancels, builds the cancellation print input, auto-prints, shows the banner and closes", async () => {
      const h = setup({ session: baseSession() });
      h.corrections.requestCancelUnit(unit);
      expect(h.corrections.getState().cancelUnit).toEqual(unit);
      expect(h.corrections.getState().isModalOpen).toBe(true);
      await h.corrections.confirmCancelUnit("CUSTOMER_REQUEST");

      expect(h.calls).toEqual([{ method: "cancelUnit", args: ["u1", "CUSTOMER_REQUEST", undefined] }]);
      expect(h.printLog).toHaveLength(2);
      const autoPrint = h.printLog[0]!;
      expect(autoPrint.method).toBe("autoPrintCancellationTicket");
      const input = autoPrint.args[0] as CancellationPrintInput;
      expect(input).toMatchObject({
        serviceNumber: 12,
        serviceMode: "DINE_IN",
        tableNames: ["Bàn 1"],
        reasonLabel: "Khách yêu cầu",
        orderNote: "Ghi chú đơn",
        units: [
          {
            id: "u1",
            itemName: "Trà đào",
            sizeName: "L",
            modifiers: ["Ít đá"],
            preparationNote: "Không ống hút",
            stationName: "Quầy bar",
            skipKitchenTicket: true,
            printLabel: false,
            priority: 2,
            state: "CANCELLED",
            unitPriceVnd: null,
          },
        ],
      });
      expect(input.occurredAt).toBeInstanceOf(Date);
      expect(h.printLog[1]).toEqual({
        method: "showPostCancelBanner",
        args: ["Trà đào", input],
      });
      expect(h.corrections.getState().cancelUnit).toBeNull();
      expect(h.corrections.getState().isModalOpen).toBe(false);
    });

    it("uses the note as the reason label and skips the banner when kitchen printing is off", async () => {
      const h = setup({ session: baseSession() });
      h.print.canPrintKitchen = false;
      h.corrections.requestCancelUnit(unit);
      await h.corrections.confirmCancelUnit("OTHER", " Khách đổi ý ");
      expect(h.calls[0]?.args).toEqual(["u1", "OTHER", " Khách đổi ý "]);
      expect(h.printLog).toHaveLength(1);
      expect(h.printLog[0]?.method).toBe("autoPrintCancellationTicket");
      expect((h.printLog[0]!.args[0] as CancellationPrintInput).reasonLabel).toBe("Khách đổi ý");
    });

    it("keeps the dialog open and reports the error when cancel fails", async () => {
      const h = setup({ session: baseSession() });
      h.setCommands({
        cancelUnit: async () => {
          throw new ApiError(400, "CANCEL_UNIT_FAILED", "Không hủy được món");
        },
      });
      h.corrections.requestCancelUnit(unit);
      await h.corrections.confirmCancelUnit("CUSTOMER_REQUEST");
      expect(h.errors).toEqual(["Không hủy được món"]);
      expect(h.corrections.getState().cancelUnit).toEqual(unit);
      expect(h.printLog).toEqual([]);
    });

    it("ignores a unit without an id or an inactive session", () => {
      const h = setup({ session: baseSession() });
      h.corrections.requestCancelUnit({ ...unit, id: undefined });
      expect(h.corrections.getState().cancelUnit).toBeNull();

      const inactive = setup({ activeSessionId: null, session: baseSession() });
      inactive.corrections.requestCancelUnit(unit);
      expect(inactive.corrections.getState().cancelUnit).toBeNull();
    });

    it("dismisses without cancelling", () => {
      const h = setup({ session: baseSession() });
      h.corrections.requestCancelUnit(unit);
      h.corrections.dismissCancelUnit();
      expect(h.corrections.getState().cancelUnit).toBeNull();
      expect(h.calls).toEqual([]);
    });
  });

  describe("merge", () => {
    it("switches to the survivor and closes on success", async () => {
      const h = setup({ session: baseSession() });
      h.corrections.openMerge();
      expect(h.corrections.getState().mergeOpen).toBe(true);
      await h.corrections.confirmMerge("s2");
      expect(h.calls).toEqual([{ method: "merge", args: ["s2"] }]);
      expect(h.effectsLog).toEqual(["switchSession:s2"]);
      expect(h.corrections.getState().mergeOpen).toBe(false);
    });

    it("keeps the dialog open and reports the error on failure", async () => {
      const h = setup({ session: baseSession() });
      h.setCommands({
        merge: async () => {
          throw new ApiError(409, "MERGE_CONFLICT", "Bàn đã gộp");
        },
      });
      h.corrections.openMerge();
      await h.corrections.confirmMerge("s2");
      expect(h.errors).toEqual(["Bàn đã gộp"]);
      expect(h.effectsLog).toEqual([]);
      expect(h.corrections.getState().mergeOpen).toBe(true);
    });

    it("closes without merging", () => {
      const h = setup({ session: baseSession() });
      h.corrections.openMerge();
      h.corrections.closeMerge();
      expect(h.corrections.getState().mergeOpen).toBe(false);
      expect(h.calls).toEqual([]);
    });
  });

  describe("change tables", () => {
    it("opens, closes, and switches to the newly opened session", () => {
      const h = setup({ session: baseSession() });
      h.corrections.openChangeTables();
      expect(h.corrections.getState().changeTablesOpen).toBe(true);
      h.corrections.closeChangeTables();
      expect(h.corrections.getState().changeTablesOpen).toBe(false);

      h.corrections.openChangeTables();
      h.corrections.changeTablesOpened("s-new");
      expect(h.effectsLog).toEqual(["switchSession:s-new"]);
      expect(h.corrections.getState().changeTablesOpen).toBe(false);
    });
  });

  describe("session switch", () => {
    it("resets every dialog, pending and generation, and drops late completions", async () => {
      const pending = Promise.withResolvers<void>();
      const h = setup({ session: withdrawSession(), sendError: "Lỗi gửi bếp" });
      h.setCommands({
        withdrawRound: async () => {
          await pending.promise;
        },
      });
      h.corrections.requestWithdraw();
      const withdraw = h.corrections.confirmWithdraw("CUSTOMER_REQUEST");
      expect(h.corrections.getState().isPending).toBe(true);

      h.sync({
        activeSessionId: "s2",
        session: baseSession({ id: "s2" }),
        sendError: null,
      });
      expect(h.corrections.getState()).toEqual({
        cancelRequest: null,
        withdrawOpen: false,
        cancelUnit: null,
        mergeOpen: false,
        changeTablesOpen: false,
        isPending: false,
        isModalOpen: false,
      });
      pending.resolve();
      await withdraw;
      expect(h.effectsLog).toEqual([]);
      expect(h.errors).toEqual([]);
      expect(h.corrections.getState()).toEqual({
        cancelRequest: null,
        withdrawOpen: false,
        cancelUnit: null,
        mergeOpen: false,
        changeTablesOpen: false,
        isPending: false,
        isModalOpen: false,
      });
    });

    it("drops a late merge failure from the old session", async () => {
      const pending = Promise.withResolvers<void>();
      const h = setup({ session: baseSession() });
      h.setCommands({
        merge: async () => {
          await pending.promise;
          throw new ApiError(409, "MERGE_CONFLICT", "Bàn đã gộp");
        },
      });
      h.corrections.openMerge();
      const merge = h.corrections.confirmMerge("s2");
      h.sync({ activeSessionId: "s2", session: baseSession({ id: "s2" }), sendError: null });
      pending.resolve();
      await merge;
      expect(h.errors).toEqual([]);
      expect(h.corrections.getState().mergeOpen).toBe(false);
    });
  });

  describe("constants and cancellation DTO builder", () => {
    it("keeps the cancel unit reasons and labels in lockstep", () => {
      expect(CANCEL_UNIT_REASONS.map((r) => r.value)).toEqual([
        "CUSTOMER_REQUEST",
        "ORDER_ENTRY_ERROR",
        "ITEM_UNAVAILABLE",
        "OTHER",
      ]);
      for (const reason of CANCEL_UNIT_REASONS) {
        expect(CANCEL_UNIT_REASON_LABELS[reason.value]).toBe(reason.label);
      }
    });

    it("builds the cancellation DTO with a supplied clock and fallbacks", () => {
      const now = new Date("2026-12-30T10:00:00Z");
      const input = buildCancellationPrintInput(
        takeawaySession({ service_number: undefined, tables: [] }),
        { ...unit, item_name: undefined, modifiers: undefined, station_name: "  " },
        "UNKNOWN_REASON",
        undefined,
        now,
      );
      expect(input).toEqual({
        serviceNumber: unit.service_number,
        serviceMode: "TAKEAWAY",
        tableNames: [],
        reasonLabel: "UNKNOWN_REASON",
        orderNote: "Ghi chú đơn",
        occurredAt: now,
        units: [
          {
            id: "u1",
            itemName: "",
            sizeName: "L",
            modifiers: [],
            preparationNote: "Không ống hút",
            stationName: null,
            skipKitchenTicket: true,
            printLabel: false,
            priority: 2,
            state: "CANCELLED",
            unitPriceVnd: null,
          },
        ],
      });
    });
  });
});
