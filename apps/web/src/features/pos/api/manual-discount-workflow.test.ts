import { describe, expect, it } from "bun:test";
import type {
  SalesDraftItemResponse,
  SalesManualDiscountResponse,
  SalesServiceSessionResponse,
} from "@/api/generated/models";
import { ApiError } from "@/lib/unwrap";
import {
  createManualDiscountWorkflow,
  latestOpenCheck,
  resolveBillDiscountTarget,
  strandedDraftDiscount,
  zeroConfirmCheckForItem,
  type ManualDiscountCommands,
  type ManualDiscountContext,
  type SetManualDiscountCommand,
} from "./manual-discount-workflow";

const draftDiscount: SalesManualDiscountResponse = {
  kind: "PERCENT",
  value: 10,
  reason: "Khách quen",
};

const baseSession: SalesServiceSessionResponse = {
  id: "s1",
  draft: {
    state: "EDITABLE",
    check_target: "CURRENT_UNPAID",
    items: [
      {
        id: "di1",
        name: "Cà phê",
        price_vnd: 30_000,
        quantity: 1,
        manual_discount: draftDiscount,
      },
    ],
    manual_discount: { kind: "FIXED", value: 5_000, reason: "Bàn 1" },
    estimate: { draft_subtotal_vnd: 30_000, added_charge_vnd: 30_000 },
  },
  checks: [
    {
      id: "c1",
      state: "OPEN",
      created_at: "2026-12-28T01:00:00Z",
      base_charge_vnd: 100_000,
      charge_vnd: 90_000,
      discount_vnd: 10_000,
      balance_vnd: 90_000,
      allocations: [
        {
          id: "a1",
          committed_item_id: "ci1",
          name: "Cà phê",
          allocated_quantity: 1,
          amount_vnd: 100_000,
        },
      ],
    },
  ],
};

interface Call {
  method: string;
  targetId?: string;
  command?: SetManualDiscountCommand;
  requestId?: string;
}

function deferred<T = void>() {
  return Promise.withResolvers<T>();
}

function setup(overrides: {
  session?: SalesServiceSessionResponse | null;
  activeSessionId?: string | null;
  commands?: Partial<ManualDiscountCommands>;
} = {}) {
  const calls: Call[] = [];
  const errors: string[] = [];
  let counter = 0;
  const record = (method: string, targetId?: string, command?: SetManualDiscountCommand, requestId?: string) => {
    calls.push({ method, targetId, command, requestId });
  };
  const baseCommands: ManualDiscountCommands = {
    setDraftItemDiscount: async (itemId, command) => {
      record("setDraftItemDiscount", itemId, command);
    },
    removeDraftItemDiscount: async (itemId, requestId) => {
      record("removeDraftItemDiscount", itemId, undefined, requestId);
    },
    setDraftBillDiscount: async (command) => {
      record("setDraftBillDiscount", undefined, command);
    },
    removeDraftBillDiscount: async (requestId) => {
      record("removeDraftBillDiscount", undefined, undefined, requestId);
    },
    setCheckDiscount: async (checkId, command) => {
      record("setCheckDiscount", checkId, command);
    },
    removeCheckDiscount: async (checkId, requestId) => {
      record("removeCheckDiscount", checkId, undefined, requestId);
    },
    setCommittedItemDiscount: async (committedItemId, command) => {
      record("setCommittedItemDiscount", committedItemId, command);
    },
    removeCommittedItemDiscount: async (committedItemId, requestId) => {
      record("removeCommittedItemDiscount", committedItemId, undefined, requestId);
    },
  };
  const commands: ManualDiscountCommands = { ...baseCommands, ...overrides.commands };
  const context: ManualDiscountContext = {
    activeSessionId: overrides.activeSessionId === undefined ? "s1" : overrides.activeSessionId,
    session: overrides.session === undefined ? baseSession : overrides.session,
  };
  const workflow = createManualDiscountWorkflow({
    context,
    commands,
    effects: { onError: (message) => errors.push(message) },
    mintRequestId: () => `req-${++counter}`,
  });
  return { workflow, calls, errors, sync: (next: ManualDiscountContext) => workflow.sync(next) };
}

describe("Manual Discount workflow", () => {
  describe("targets", () => {
    it("opens a draft item target with its current discount", () => {
      const { workflow } = setup();
      workflow.editDraftItem(baseSession.draft!.items![0]! as SalesDraftItemResponse);
      expect(workflow.getState().target).toEqual({
        sessionId: "s1",
        scope: "ITEM",
        kind: "DRAFT_ITEM",
        targetId: "di1",
        current: draftDiscount,
        error: null,
      });
      expect(workflow.getState().isModalOpen).toBe(true);
    });

    it("opens a committed item target", () => {
      const { workflow } = setup();
      workflow.editCommittedItem("ci1", null);
      expect(workflow.getState().target).toMatchObject({
        sessionId: "s1",
        scope: "ITEM",
        kind: "COMMITTED_ITEM",
        targetId: "ci1",
        current: null,
      });
    });

    it("routes bill editing to the open Check when one exists", () => {
      const { workflow } = setup();
      workflow.editBill();
      expect(workflow.getState().target).toEqual({
        sessionId: "s1",
        scope: "BILL",
        kind: "CHECK",
        targetId: "c1",
        current: null,
        error: null,
      });
    });

    it("uses an explicit Check id and current discount when given", () => {
      const { workflow } = setup();
      const current: SalesManualDiscountResponse = { kind: "FIXED", value: 15_000, reason: "VIP" };
      workflow.editBill("c-explicit", current);
      expect(workflow.getState().target).toMatchObject({
        scope: "BILL",
        kind: "CHECK",
        targetId: "c-explicit",
        current,
      });
    });

    it("routes bill editing to the draft when there is no open target Check", () => {
      const session: SalesServiceSessionResponse = {
        ...baseSession,
        checks: [],
      };
      const { workflow } = setup({ session });
      workflow.editBill();
      expect(workflow.getState().target).toEqual({
        sessionId: "s1",
        scope: "BILL",
        kind: "DRAFT_BILL",
        targetId: "s1",
        current: { kind: "FIXED", value: 5_000, reason: "Bàn 1" },
        error: null,
      });
    });

    it("does nothing for a locked bill target and ignores missing ids", () => {
      const session: SalesServiceSessionResponse = {
        ...baseSession,
        checks: [{ ...baseSession.checks![0]!, effective_received_vnd: 10_000 }],
      };
      const { workflow } = setup({ session });
      workflow.editBill();
      expect(workflow.getState().target).toBeNull();

      const noSession = setup({ activeSessionId: null, session: null });
      noSession.workflow.editDraftItem({ id: "di1" });
      noSession.workflow.editCommittedItem("ci1", null);
      noSession.workflow.editBill("c1", null);
      expect(noSession.workflow.getState().target).toBeNull();
    });

    it("closes the dialog", () => {
      const { workflow } = setup();
      workflow.editCommittedItem("ci1", null);
      workflow.closeDialog();
      expect(workflow.getState().target).toBeNull();
      expect(workflow.getState().isModalOpen).toBe(false);
    });
  });

  describe("submit", () => {
    it("submits a Check discount with a minted request id and closes the dialog", async () => {
      const { workflow, calls } = setup();
      workflow.editCommittedItem("ci1", null);
      await workflow.submit({ kind: "PERCENT", value: 20, reason: "Khách quen" });
      expect(calls).toEqual([
        {
          method: "setCommittedItemDiscount",
          targetId: "ci1",
          command: {
            request_id: "req-1",
            kind: "PERCENT",
            value: 20,
            reason: "Khách quen",
          },
        },
      ]);
      expect(workflow.getState().target).toBeNull();
      expect(workflow.getState().isPending).toBe(false);
    });

    it("tracks pending while the command is in flight", async () => {
      const pending = deferred();
      const { workflow } = setup({
        commands: {
          setCheckDiscount: async () => {
            await pending.promise;
          },
        },
      });
      workflow.editBill("c1", null);
      const request = workflow.submit({ kind: "FIXED", value: 10_000, reason: "Voucher" });
      expect(workflow.getState().isPending).toBe(true);
      pending.resolve();
      await request;
      expect(workflow.getState().isPending).toBe(false);
    });

    it("keeps the dialog open with an inline error when submit fails", async () => {
      const { workflow, errors } = setup({
        commands: {
          setCheckDiscount: async () => {
            throw new ApiError(400, "DISCOUNT_REASON_INVALID", "Lý do giảm giá bắt buộc");
          },
        },
      });
      workflow.editBill("c1", null);
      await workflow.submit({ kind: "PERCENT", value: 20, reason: "x" });
      expect(workflow.getState().target?.error).toBe("Lý do giảm giá bắt buộc");
      expect(errors).toEqual([]);
    });

    it("submits a draft item / draft bill discount to the right command", async () => {
      const { workflow, calls } = setup({ session: { ...baseSession, checks: [] } });
      workflow.editDraftItem(baseSession.draft!.items![0]! as SalesDraftItemResponse);
      await workflow.submit({ kind: "PERCENT", value: 15, reason: "Khách quen" });
      expect(calls[0]).toMatchObject({
        method: "setDraftItemDiscount",
        targetId: "di1",
        command: { kind: "PERCENT", value: 15, reason: "Khách quen" },
      });

      workflow.editBill();
      await workflow.submit({ kind: "FIXED", value: 5_000, reason: "Voucher" });
      expect(calls[1]).toMatchObject({
        method: "setDraftBillDiscount",
        command: { kind: "FIXED", value: 5_000, reason: "Voucher" },
      });
    });
  });

  describe("zero-discount confirmation", () => {
    it("opens confirmation for a Check and retries with confirm_zero and a new request id", async () => {
      const { workflow, calls, errors } = setup({
        commands: {
          setCheckDiscount: async (checkId, command) => {
            calls.push({ method: "setCheckDiscount", targetId: checkId, command });
            if (!command.confirm_zero) {
              throw new ApiError(409, "DISCOUNT_ZERO_UNCONFIRMED", "confirm zero");
            }
          },
        },
      });
      workflow.editBill("c1", null);
      await workflow.submit({ kind: "PERCENT", value: 100, reason: "Mời bạn" });

      expect(workflow.getState().target).toBeNull();
      expect(workflow.getState().zeroConfirm).toEqual({ discountAmountVnd: 100_000 });
      expect(workflow.getState().isModalOpen).toBe(true);
      expect(errors).toEqual([]);
      expect(calls[0]?.command?.confirm_zero).toBeUndefined();

      await workflow.confirmZero();
      expect(workflow.getState().zeroConfirm).toBeNull();
      expect(calls).toHaveLength(2);
      expect(calls[1]?.command?.confirm_zero).toBe(true);
      expect(calls[1]?.command?.request_id).not.toBe(calls[0]?.command?.request_id);
      expect(workflow.getState().isModalOpen).toBe(false);
    });

    it("opens confirmation for a committed item and retries with a fresh request id", async () => {
      const { workflow, calls } = setup({
        commands: {
          setCommittedItemDiscount: async (committedItemId, command) => {
            calls.push({ method: "setCommittedItemDiscount", targetId: committedItemId, command });
            if (!command.confirm_zero) {
              throw new ApiError(409, "DISCOUNT_ZERO_UNCONFIRMED", "confirm zero");
            }
          },
        },
      });
      workflow.editCommittedItem("ci1", null);
      await workflow.submit({ kind: "FIXED", value: 100_000, reason: "Bù lỗi" });
      expect(workflow.getState().zeroConfirm).toEqual({ discountAmountVnd: 100_000 });

      await workflow.confirmZero();
      expect(calls).toHaveLength(2);
      expect(calls[1]?.command?.confirm_zero).toBe(true);
      expect(calls[1]?.command?.request_id).not.toBe(calls[0]?.command?.request_id);
    });

    it("routes a failed zero-confirm retry to the page error and clears the prompt", async () => {
      const { workflow, errors } = setup({
        commands: {
          setCheckDiscount: async (_checkId, command) => {
            if (!command.confirm_zero) {
              throw new ApiError(409, "DISCOUNT_ZERO_UNCONFIRMED", "confirm zero");
            }
            throw new ApiError(409, "DISCOUNT_ZERO_LOCKED", "Không thể giảm giá");
          },
        },
      });
      workflow.editBill("c1", null);
      await workflow.submit({ kind: "PERCENT", value: 100, reason: "Mời bạn" });
      await workflow.confirmZero();
      expect(workflow.getState().zeroConfirm).toBeNull();
      expect(errors).toEqual(["Không thể giảm giá"]);
    });

    it("dismisses the confirmation without sending", async () => {
      const { workflow, calls } = setup({
        commands: {
          setCheckDiscount: async (checkId, command) => {
            calls.push({ method: "setCheckDiscount", targetId: checkId, command });
            if (!command.confirm_zero) {
              throw new ApiError(409, "DISCOUNT_ZERO_UNCONFIRMED", "confirm zero");
            }
          },
        },
      });
      workflow.editBill("c1", null);
      await workflow.submit({ kind: "PERCENT", value: 100, reason: "Mời bạn" });
      workflow.dismissZero();
      expect(workflow.getState().zeroConfirm).toBeNull();
      expect(workflow.getState().isModalOpen).toBe(false);
      expect(calls).toHaveLength(1);
    });
  });

  describe("remove", () => {
    it("removes the open dialog target by kind and closes on success", async () => {
      const { workflow, calls } = setup();
      workflow.editCommittedItem("ci1", null);
      await workflow.removeTarget();
      expect(calls).toEqual([
        { method: "removeCommittedItemDiscount", targetId: "ci1", requestId: "req-1", command: undefined },
      ]);
      expect(workflow.getState().target).toBeNull();

      workflow.editBill("c1", null);
      await workflow.removeTarget();
      expect(calls[1]).toMatchObject({ method: "removeCheckDiscount", targetId: "c1", requestId: "req-2" });

      const draftOnly = setup({ session: { ...baseSession, checks: [] } });
      draftOnly.workflow.editBill();
      await draftOnly.workflow.removeTarget();
      expect(draftOnly.calls[0]).toMatchObject({ method: "removeDraftBillDiscount", requestId: "req-1" });
    });

    it("keeps the dialog open with the inline error when remove fails", async () => {
      const { workflow, errors } = setup({
        commands: {
          removeCheckDiscount: async () => {
            throw new ApiError(400, "DISCOUNT_LOCKED", "Hóa đơn đã khóa");
          },
        },
      });
      workflow.editBill("c1", null);
      await workflow.removeTarget();
      expect(workflow.getState().target?.error).toBe("Hóa đơn đã khóa");
      expect(errors).toEqual([]);
    });

    it("direct removes route to the right commands and report errors to the page", async () => {
      const { workflow, calls } = setup();
      await workflow.removeDraftItemDiscount("di1");
      await workflow.removeCommittedItemDiscount("ci1");
      await workflow.removeBillDiscount("c1");
      await workflow.removeBillDiscount();
      await workflow.removeDraftBillDiscount();
      expect(calls.map((call) => [call.method, call.targetId])).toEqual([
        ["removeDraftItemDiscount", "di1"],
        ["removeCommittedItemDiscount", "ci1"],
        ["removeCheckDiscount", "c1"],
        ["removeCheckDiscount", "c1"],
        ["removeDraftBillDiscount", undefined],
      ]);
      expect(calls.every((call) => Boolean(call.requestId))).toBe(true);

      const failing = setup({
        commands: {
          removeDraftItemDiscount: async () => {
            throw new ApiError(400, "DRAFT_LOCKED", "Không xóa được");
          },
        },
      });
      await failing.workflow.removeDraftItemDiscount("di1");
      expect(failing.errors).toEqual(["Không xóa được"]);
      expect(failing.workflow.getState().target).toBeNull();
    });
  });

  describe("session switch", () => {
    it("resets target, zero confirm, pending and drops late completions from the old session", async () => {
      const pending = deferred();
      let callCount = 0;
      const { workflow, sync, errors, calls } = setup({
        commands: {
          setCheckDiscount: async (checkId, command) => {
            callCount += 1;
            calls.push({ method: "setCheckDiscount", targetId: checkId, command });
            if (callCount === 1) {
              throw new ApiError(409, "DISCOUNT_ZERO_UNCONFIRMED", "confirm zero");
            }
            await pending.promise;
          },
        },
      });
      workflow.editBill("c1", null);
      await workflow.submit({ kind: "PERCENT", value: 100, reason: "Mời bạn" });
      const confirm = workflow.confirmZero();
      expect(workflow.getState().isPending).toBe(true);

      sync({ activeSessionId: "s2", session: { ...baseSession, id: "s2" } });
      expect(workflow.getState()).toEqual({
        target: null,
        zeroConfirm: null,
        isPending: false,
        isModalOpen: false,
      });
      pending.resolve();
      await confirm;
      expect(workflow.getState()).toEqual({
        target: null,
        zeroConfirm: null,
        isPending: false,
        isModalOpen: false,
      });
      expect(errors).toEqual([]);

      workflow.editBill("c1", null);
      await workflow.submit({ kind: "PERCENT", value: 5, reason: "Khách quen" });
      expect(calls.at(-1)?.command?.request_id).toBe("req-3");
    });

    it("ignores direct-remove failure from an old session after switching", async () => {
      const pending = deferred();
      const { workflow, sync, errors } = setup({
        commands: {
          removeDraftItemDiscount: async () => {
            await pending.promise;
            throw new ApiError(400, "DRAFT_LOCKED", "Không xóa được");
          },
        },
      });
      const removal = workflow.removeDraftItemDiscount("di1");
      sync({ activeSessionId: "s2", session: { ...baseSession, id: "s2" } });
      pending.resolve();
      await removal;
      expect(errors).toEqual([]);
    });
  });
});

describe("Manual Discount target routing", () => {
  it("finds the latest open Check by created_at", () => {
    const session: SalesServiceSessionResponse = {
      id: "s1",
      checks: [
        { id: "old", state: "OPEN", created_at: "2026-12-28T01:00:00Z" },
        { id: "new", state: "OPEN", created_at: "2026-12-28T02:00:00Z" },
        { id: "settled", state: "SETTLED", created_at: "2026-12-28T03:00:00Z" },
      ],
    };
    expect(latestOpenCheck(session)?.id).toBe("new");
    expect(latestOpenCheck({ id: "s1", checks: [] })).toBeNull();
  });

  it("targets DRAFT when there is an editable draft and no open check", () => {
    const session: SalesServiceSessionResponse = {
      id: "s1",
      draft: {
        state: "EDITABLE",
        check_target: "CURRENT_UNPAID",
        items: [{ id: "i1", price_vnd: 30_000, quantity: 1 }],
        manual_discount: { kind: "PERCENT", value: 10, reason: "Khách quen" },
      },
      checks: [],
    };
    expect(resolveBillDiscountTarget(session)).toEqual({
      kind: "DRAFT",
      sessionId: "s1",
      current: { kind: "PERCENT", value: 10, reason: "Khách quen" },
    });
  });

  it("targets the latest open CHECK when draft check_target is CURRENT_UNPAID", () => {
    const session: SalesServiceSessionResponse = {
      id: "s1",
      draft: {
        state: "EDITABLE",
        check_target: "CURRENT_UNPAID",
        items: [{ id: "i1", price_vnd: 30_000, quantity: 1 }],
      },
      checks: [
        { id: "c1", state: "OPEN", created_at: "2026-12-28T01:00:00Z", payments: [] },
        {
          id: "c2",
          state: "OPEN",
          created_at: "2026-12-28T02:00:00Z",
          payments: [],
          manual_discount: { kind: "FIXED", value: 5_000, reason: "Voucher" },
        },
      ],
    };
    expect(resolveBillDiscountTarget(session)).toEqual({
      kind: "CHECK",
      checkId: "c2",
      current: { kind: "FIXED", value: 5_000, reason: "Voucher" },
    });
  });

  it("returns LOCKED when the target open CHECK has a payment", () => {
    const session: SalesServiceSessionResponse = {
      id: "s1",
      draft: {
        state: "EDITABLE",
        check_target: "CURRENT_UNPAID",
        items: [{ id: "i1", price_vnd: 30_000, quantity: 1 }],
      },
      checks: [
        { id: "c1", state: "OPEN", created_at: "2026-12-28T01:00:00Z", effective_received_vnd: 10_000 },
      ],
    };
    expect(resolveBillDiscountTarget(session)).toEqual({ kind: "LOCKED" });
  });

  it("targets DRAFT when check_target is NEW_CHECK even if an open locked check exists", () => {
    const session: SalesServiceSessionResponse = {
      id: "s1",
      draft: {
        state: "EDITABLE",
        check_target: "NEW_CHECK",
        items: [{ id: "i1", price_vnd: 30_000, quantity: 1 }],
      },
      checks: [{ id: "c1", state: "OPEN", effective_received_vnd: 10_000 }],
    };
    expect(resolveBillDiscountTarget(session)).toEqual({
      kind: "DRAFT",
      sessionId: "s1",
      current: null,
    });
  });

  it("describes the draft bill discount held while the bill control points at a Check", () => {
    const draftDiscount = { kind: "PERCENT", value: 20, reason: "Bàn 1" };
    const sessionWith = (check: object | null, state = "EDITABLE") =>
      ({
        id: "s1",
        checks: check ? [{ id: "c1", state: "OPEN", created_at: "2026-12-28T00:00:00Z", ...check }] : [],
        draft: { state, check_target: "CURRENT_UNPAID", manual_discount: draftDiscount, items: [] },
      }) as unknown as SalesServiceSessionResponse;
    expect(strandedDraftDiscount(sessionWith({}))).toEqual(draftDiscount);
    expect(strandedDraftDiscount(sessionWith({ effective_received_vnd: 1_000 }))).toEqual(draftDiscount);
    expect(strandedDraftDiscount(sessionWith(null))).toBeNull();
    expect(strandedDraftDiscount(sessionWith({}, "COMMITTED"))).toBeNull();
  });

  it("picks the Check a split line can bring to zero", () => {
    const session = {
      checks: [
        { id: "mixed", state: "OPEN", allocations: [{ committed_item_id: "ci1" }, { committed_item_id: "ci2" }] },
        { id: "alone", state: "OPEN", allocations: [{ committed_item_id: "ci1" }] },
      ],
    } as SalesServiceSessionResponse;
    expect(zeroConfirmCheckForItem(session, "ci1")?.id).toBe("alone");
    expect(zeroConfirmCheckForItem(session, "ci2")?.id).toBe("mixed");
  });
});
