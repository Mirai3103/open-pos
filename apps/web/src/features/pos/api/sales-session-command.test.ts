import { describe, expect, it } from "bun:test";
import { QueryClient } from "@tanstack/react-query";
import { getGetPreparationQueueQueryKey } from "@/api/generated/endpoints/preparation/preparation";
import {
  getGetSalesCompletedSalesQueryKey,
  getGetSalesServiceSessionsIdQueryKey,
  getGetSalesServiceSessionsQueryKey,
} from "@/api/generated/endpoints/sales/sales";
import { getGetTablesOverviewQueryKey } from "@/api/generated/endpoints/tables/tables";
import type {
  CatalogSellableItemResponse,
  SalesCompletedSaleResponse,
  SalesDraftItemResponse,
  SalesServiceSessionResponse,
} from "@/api/generated/models";
import { ApiError } from "@/lib/unwrap";
import {
  applySessionProjection,
  createDraftEditorController,
  createServiceSessionClosure,
  type DraftCommandAdapter,
  type DraftItemConfig,
  type DraftSessionOrchestration,
} from "./sales-session-command";

function seed(client: QueryClient) {
  const keys = {
    session: getGetSalesServiceSessionsIdQueryKey("s1"),
    otherSession: getGetSalesServiceSessionsIdQueryKey("s2"),
    list: getGetSalesServiceSessionsQueryKey(),
    tables: getGetTablesOverviewQueryKey(),
    queue: getGetPreparationQueueQueryKey(),
    completed: getGetSalesCompletedSalesQueryKey(),
  };
  for (const key of Object.values(keys)) {
    client.setQueryData(key, { success: true, data: [] });
  }
  return keys;
}

describe("applySessionProjection", () => {
  it("writes the raw envelope under an explicit Session id and returns the unwrapped projection", () => {
    const client = new QueryClient();
    const envelope = {
      success: true,
      data: { id: "s1", state: "ACTIVE", service_number: "001" } satisfies SalesServiceSessionResponse,
    };

    const projection = applySessionProjection(client, {
      write: { sessionId: "s1", response: envelope },
    });

    expect(projection).toEqual({ id: "s1", state: "ACTIVE", service_number: "001" });
    expect(client.getQueryData(getGetSalesServiceSessionsIdQueryKey("s1"))).toBe(envelope);
  });

  it("uses the projection id when write.sessionId is omitted", () => {
    const client = new QueryClient();
    const envelope = {
      success: true,
      data: { id: "s9", state: "ACTIVE" } satisfies SalesServiceSessionResponse,
    };

    applySessionProjection(client, { write: { response: envelope } });

    expect(client.getQueryData(getGetSalesServiceSessionsIdQueryKey("s9"))).toBe(envelope);
  });

  it("invalidates every requested related cache and extra Session detail", () => {
    const client = new QueryClient();
    const keys = seed(client);

    applySessionProjection(client, {
      invalidateSessionIds: ["s2"],
      invalidate: ["sessionList", "tablesOverview", "preparationQueue", "completedSales"],
    });

    expect(client.getQueryState(keys.session)?.isInvalidated).toBe(false);
    expect(client.getQueryState(keys.otherSession)?.isInvalidated).toBe(true);
    expect(client.getQueryState(keys.list)?.isInvalidated).toBe(true);
    expect(client.getQueryState(keys.tables)?.isInvalidated).toBe(true);
    expect(client.getQueryState(keys.queue)?.isInvalidated).toBe(true);
    expect(client.getQueryState(keys.completed)?.isInvalidated).toBe(true);
  });

  it("throws on an error envelope before writing the Session detail", () => {
    const client = new QueryClient();
    const original = { success: true, data: { id: "s1", state: "ACTIVE" } };
    client.setQueryData(getGetSalesServiceSessionsIdQueryKey("s1"), original);

    expect(() =>
      applySessionProjection(client, {
        write: {
          sessionId: "s1",
          response: { success: false, error: { code: "SERVICE_SESSION_NOT_FOUND", message: "gone" } },
        },
      }),
    ).toThrow(ApiError);
    expect(client.getQueryData(getGetSalesServiceSessionsIdQueryKey("s1"))).toBe(original);
  });

  it("skips the detail write when neither the effect nor the projection names a Session", () => {
    const client = new QueryClient();
    const envelope = { success: true, data: {} satisfies SalesServiceSessionResponse };

    const projection = applySessionProjection(client, { write: { response: envelope } });

    expect(projection).toEqual({});
  });
});

describe("createServiceSessionClosure", () => {
  const sale: SalesCompletedSaleResponse = {
    id: "sale-1",
    service_number: "001",
    service_session_id: "s1",
    state: "CLOSED",
  };

  it("closes with a request id, chirps, returns the sale and invalidates Session caches plus completedSales", async () => {
    const client = new QueryClient();
    const keys = seed(client);
    const sent: Array<{ sessionId: string; requestId: string | undefined }> = [];
    let chirps = 0;
    let buzzes = 0;

    const close = createServiceSessionClosure({
      client,
      send: async (sessionId, command) => {
        sent.push({ sessionId, requestId: command.request_id });
        return { success: true, data: sale };
      },
      feedback: {
        success: () => {
          chirps += 1;
        },
        error: () => {
          buzzes += 1;
        },
      },
    });

    const result = await close("s1");

    expect(result).toEqual({ ok: true, value: sale });
    expect(sent).toHaveLength(1);
    expect(sent[0]?.sessionId).toBe("s1");
    expect(sent[0]?.requestId).toBeTruthy();
    expect(chirps).toBe(1);
    expect(buzzes).toBe(0);
    expect(client.getQueryState(keys.session)?.isInvalidated).toBe(true);
    expect(client.getQueryState(keys.list)?.isInvalidated).toBe(true);
    expect(client.getQueryState(keys.completed)?.isInvalidated).toBe(true);
  });

  it("keeps the request id across a failed attempt and retries it, then resets after success", async () => {
    const client = new QueryClient();
    const requestIds: Array<string | undefined> = [];
    const failure = new ApiError(503, "UNAVAILABLE", "try again");
    let fail = true;
    let chirps = 0;
    let buzzes = 0;

    const close = createServiceSessionClosure({
      client,
      send: async (_sessionId, command) => {
        requestIds.push(command.request_id);
        if (fail) {
          fail = false;
          throw failure;
        }
        return { success: true, data: sale };
      },
      feedback: {
        success: () => {
          chirps += 1;
        },
        error: () => {
          buzzes += 1;
        },
      },
    });

    const failed = await close("s1");
    expect(failed).toMatchObject({ ok: false, code: "UNAVAILABLE", error: failure });
    expect(buzzes).toBe(1);
    expect(chirps).toBe(0);

    const retried = await close("s1");
    expect(retried).toEqual({ ok: true, value: sale });
    expect(requestIds[0]).toBeTruthy();
    expect(requestIds[1]).toBe(requestIds[0]);
    expect(chirps).toBe(1);

    await close("s1");
    expect(requestIds[3]).not.toBe(requestIds[0]);
  });
});

type DraftOp = "add" | "quantity" | "size" | "modifiers" | "note" | "remove";

interface DraftCall {
  op: DraftOp;
  sessionId: string;
  itemId?: string;
  data: Record<string, unknown>;
}

type DraftHandler = (call: DraftCall) => Promise<unknown>;

function recordingCommands(handlers: Partial<Record<DraftOp, DraftHandler>> = {}) {
  const calls: DraftCall[] = [];
  const respond = async (op: DraftOp, sessionId: string, itemId: string | undefined, command: object) => {
    const call: DraftCall = {
      op,
      sessionId,
      ...(itemId ? { itemId } : {}),
      data: command as Record<string, unknown>,
    };
    calls.push(call);
    const handler = handlers[op];
    return handler ? handler(call) : { success: true, data: { id: sessionId } };
  };
  const commands: DraftCommandAdapter = {
    addItem: (sessionId, command) => respond("add", sessionId, undefined, command),
    setQuantity: (sessionId, itemId, command) => respond("quantity", sessionId, itemId, command),
    setSize: (sessionId, itemId, command) => respond("size", sessionId, itemId, command),
    setModifiers: (sessionId, itemId, command) => respond("modifiers", sessionId, itemId, command),
    setNote: (sessionId, itemId, command) => respond("note", sessionId, itemId, command),
    removeItem: (sessionId, itemId, command) => respond("remove", sessionId, itemId, command),
  };
  return { commands, calls };
}

function createHarness(
  handlers: Partial<Record<DraftOp, DraftHandler>> = {},
  options: { sessionId?: string; survivor?: string | null } = {},
) {
  const client = new QueryClient();
  const { commands, calls } = recordingCommands(handlers);
  let minted = 0;
  const ensured: string[] = [];
  const followed: string[] = [];
  const controller = createDraftEditorController({
    client,
    commands,
    mint: () => `req-${(minted += 1)}`,
  });
  const session: DraftSessionOrchestration = {
    ensureSessionId: async () => options.sessionId ?? "s1",
    ensureDraft: async (sessionId) => {
      ensured.push(sessionId);
    },
    followIfMerged: async (sessionId) => {
      followed.push(sessionId);
      return options.survivor ?? null;
    },
  };
  return { controller, session, client, calls, ensured, followed };
}

const sessionEnvelope = (data: SalesServiceSessionResponse) => ({ success: true, data });

const itemConfig: DraftItemConfig = {
  sizeId: "size-m",
  selectedOptionIds: ["opt-1"],
  preparationNote: "it da",
  quantity: 1,
};

function draftLine(quantity: number): SalesDraftItemResponse {
  return {
    id: "line-1",
    menu_item_id: "item-1",
    size_id: "size-m",
    preparation_note: "it da",
    selected_modifier_options: [{ id: "opt-1" }],
    quantity,
  };
}

describe("DraftEditorController", () => {
  it("retries an add once on the merge survivor with a new request id and writes its projection", async () => {
    const conflict = new ApiError(409, "SERVICE_SESSION_MERGED", "merged");
    const survivorEnvelope = sessionEnvelope({ id: "s-new", state: "ACTIVE" });
    const { controller, session, client, calls, ensured, followed } = createHarness(
      {
        add: async ({ sessionId }) => {
          if (sessionId === "s-old") throw conflict;
          return survivorEnvelope;
        },
      },
      { sessionId: "s-old", survivor: "s-new" },
    );
    const oldDetail = getGetSalesServiceSessionsIdQueryKey("s-old");
    const list = getGetSalesServiceSessionsQueryKey();
    client.setQueryData(oldDetail, { success: true, data: { id: "s-old" } });
    client.setQueryData(list, { success: true, data: [] });

    const projection = await controller.addItem("item-1", session, itemConfig);

    expect(projection.id).toBe("s-new");
    expect(calls.map((call) => [call.op, call.sessionId])).toEqual([
      ["add", "s-old"],
      ["add", "s-new"],
    ]);
    expect(calls[0]?.data.request_id).not.toBe(calls[1]?.data.request_id);
    expect(ensured).toEqual(["s-old", "s-new"]);
    expect(followed).toEqual(["s-old"]);
    expect(client.getQueryState(oldDetail)?.isInvalidated).toBe(true);
    expect(client.getQueryState(list)?.isInvalidated).toBe(true);
    expect(client.getQueryData(getGetSalesServiceSessionsIdQueryKey("s-new"))).toBe(
      survivorEnvelope,
    );
  });

  it("rethrows a 409 that was not a merge after invalidating the Session, and never follows other errors", async () => {
    const conflict = new ApiError(409, "EDITABLE_DRAFT_NOT_FOUND", "gone");
    const merged = createHarness(
      {
        add: async () => {
          throw conflict;
        },
      },
      { sessionId: "s-old", survivor: null },
    );
    const detail = getGetSalesServiceSessionsIdQueryKey("s-old");
    const list = getGetSalesServiceSessionsQueryKey();
    merged.client.setQueryData(detail, { success: true, data: { id: "s-old" } });
    merged.client.setQueryData(list, { success: true, data: [] });

    await expect(merged.controller.addItem("item-1", merged.session)).rejects.toBe(conflict);
    expect(merged.followed).toEqual(["s-old"]);
    expect(merged.client.getQueryState(detail)?.isInvalidated).toBe(true);
    expect(merged.client.getQueryState(list)?.isInvalidated).toBe(true);

    const network = new Error("socket hang up");
    const unmerged = createHarness(
      {
        add: async () => {
          throw network;
        },
      },
      { sessionId: "s-old", survivor: "s-new" },
    );
    await expect(unmerged.controller.addItem("item-1", unmerged.session)).rejects.toBe(network);
    expect(unmerged.followed).toEqual([]);
  });

  it("patches a configured add's quantity on the returned line, including after a merge into an existing line", async () => {
    const first = createHarness({
      add: async () =>
        sessionEnvelope({ id: "s1", draft: { state: "EDITABLE", items: [draftLine(1)] } }),
      quantity: async ({ data }) =>
        sessionEnvelope({
          id: "s1",
          draft: { state: "EDITABLE", items: [draftLine(data.quantity as number)] },
        }),
    });

    const added = await first.controller.addItem(
      "item-1",
      first.session,
      { ...itemConfig, quantity: 3 },
    );
    expect(added.draft?.items?.[0]?.quantity).toBe(3);
    expect(first.calls.map((call) => call.op)).toEqual(["add", "quantity"]);
    expect(first.calls[0]?.data).toMatchObject({
      menu_item_id: "item-1",
      size_id: "size-m",
      modifier_option_ids: ["opt-1"],
      preparation_note: "it da",
    });
    expect(first.calls[1]).toMatchObject({
      sessionId: "s1",
      itemId: "line-1",
      data: { quantity: 3 },
    });

    const merged = createHarness({
      add: async () =>
        sessionEnvelope({ id: "s1", draft: { state: "EDITABLE", items: [draftLine(3)] } }),
      quantity: async ({ data }) =>
        sessionEnvelope({
          id: "s1",
          draft: { state: "EDITABLE", items: [draftLine(data.quantity as number)] },
        }),
    });

    const mergedResult = await merged.controller.addItem(
      "item-1",
      merged.session,
      { ...itemConfig, quantity: 2 },
    );
    expect(mergedResult.draft?.items?.[0]?.quantity).toBe(4);
    expect(merged.calls[1]?.data.quantity).toBe(4);
  });

  it("sends only menu_item_id for a one-tap add and does not patch quantity", async () => {
    const harness = createHarness({
      add: async () =>
        sessionEnvelope({ id: "s1", draft: { state: "EDITABLE", items: [draftLine(1)] } }),
    });

    await harness.controller.addItem("item-1", harness.session);

    expect(harness.calls).toHaveLength(1);
    expect(Object.keys(harness.calls[0]!.data).sort()).toEqual(["menu_item_id", "request_id"]);
    expect(harness.calls[0]?.data.menu_item_id).toBe("item-1");
  });

  it("opens a draft line with dropped selections named and only still-offered choices prefilled", () => {
    const menuItem: CatalogSellableItemResponse = {
      id: "item-1",
      name: "Cà phê sữa",
      sizes: [{ id: "size-m", name: "Vừa", price_vnd: 30000 }],
      modifier_groups: [
        {
          id: "group-topping",
          name: "Topping",
          min_selections: 0,
          max_selections: 2,
          options: [{ id: "flan", name: "Flan" }],
        },
      ],
    };
    const line: SalesDraftItemResponse = {
      id: "line-1",
      menu_item_id: "item-1",
      size_id: "size-l",
      size_name: "Lớn",
      quantity: 2,
      preparation_note: "ít đá",
      selected_modifier_options: [
        { id: "flan", name: "Flan" },
        { id: "pearl", name: "Trân châu", temporarily_unavailable: true },
      ],
    };
    const { controller } = createHarness();

    const edit = controller.openLine(menuItem, line);

    expect(edit.stored).toEqual({
      sizeId: "size-l",
      selectedOptionIds: ["flan", "pearl"],
      preparationNote: "ít đá",
      quantity: 2,
    });
    expect(edit.prefill).toEqual({
      sizeId: undefined,
      selectedOptionIds: ["flan"],
      preparationNote: "ít đá",
      quantity: 2,
    });
    expect(edit.dropped).toEqual({ size: true, gone: ["Lớn"], temporary: ["Trân châu"] });
  });

  it("sends only changed attributes in quantity, modifiers, note, size order", async () => {
    const harness = createHarness();
    const stored: DraftItemConfig = {
      sizeId: "size-m",
      selectedOptionIds: ["opt-1", "opt-2"],
      preparationNote: "it da",
      quantity: 2,
    };
    const next: DraftItemConfig = {
      sizeId: "size-l",
      selectedOptionIds: ["opt-3"],
      preparationNote: "",
      quantity: 3,
    };

    await harness.controller.editItem("s1", "line-1", stored, next);

    expect(harness.calls.map((call) => call.op)).toEqual([
      "quantity",
      "modifiers",
      "note",
      "size",
    ]);
    expect(harness.calls.map((call) => call.data)).toEqual([
      expect.objectContaining({ quantity: 3 }),
      expect.objectContaining({ modifier_option_ids: ["opt-3"] }),
      expect.objectContaining({ preparation_note: "" }),
      expect.objectContaining({ size_id: "size-l" }),
    ]);
    expect(harness.calls.every((call) => call.sessionId === "s1" && call.itemId === "line-1")).toBe(
      true,
    );
  });

  it("clears a dropped size, sends nothing for an identical config, and reuses retry ids", async () => {
    const identical = createHarness();
    const stored: DraftItemConfig = {
      sizeId: "size-m",
      selectedOptionIds: [],
      preparationNote: "",
      quantity: 1,
    };
    await identical.controller.editItem("s1", "line-1", stored, { ...stored });
    expect(identical.calls).toEqual([]);

    const cleared = createHarness();
    await cleared.controller.editItem("s1", "line-1", stored, { ...stored, sizeId: undefined });
    expect(cleared.calls.map((call) => call.op)).toEqual(["size"]);
    expect("size_id" in cleared.calls[0]!.data).toBe(true);
    expect(cleared.calls[0]?.data.size_id).toBeUndefined();

    let attempts = 0;
    const retrying = createHarness({
      quantity: async () => {
        attempts += 1;
        if (attempts === 1) throw new ApiError(503, "UNAVAILABLE", "try again");
        return sessionEnvelope({ id: "s1" });
      },
    });
    const changed = { ...stored, quantity: 2 };
    await expect(retrying.controller.editItem("s1", "line-1", stored, changed)).rejects.toThrow(
      "try again",
    );
    await retrying.controller.editItem("s1", "line-1", stored, changed);
    await retrying.controller.editItem("s1", "line-1", stored, changed);

    const ids = retrying.calls.map((call) => call.data.request_id);
    expect(ids).toHaveLength(3);
    expect(ids[1]).toBe(ids[0]);
    expect(ids[2]).not.toBe(ids[0]);
  });

  it("reuses a remove request id after failure and resets it after success", async () => {
    let attempts = 0;
    const harness = createHarness({
      remove: async () => {
        attempts += 1;
        if (attempts === 1) throw new ApiError(503, "UNAVAILABLE", "try again");
        return sessionEnvelope({ id: "s1" });
      },
    });

    await expect(harness.controller.removeItem("s1", "line-1")).rejects.toThrow("try again");
    await harness.controller.removeItem("s1", "line-1");
    await harness.controller.removeItem("s1", "line-1");

    const ids = harness.calls.map((call) => call.data.request_id);
    expect(ids).toHaveLength(3);
    expect(ids[1]).toBe(ids[0]);
    expect(ids[2]).not.toBe(ids[0]);
    expect(harness.calls.every((call) => call.op === "remove" && call.itemId === "line-1")).toBe(
      true,
    );
  });
});
