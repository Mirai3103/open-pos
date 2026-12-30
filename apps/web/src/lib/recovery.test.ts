import { afterEach, describe, expect, it, mock } from "bun:test";
import type { QueryClient } from "@tanstack/react-query";
import { AxiosError } from "axios";
import "./app-recovery";
import { axiosInstance } from "./api-client";
import { getGetCatalogMenuSellableQueryKey } from "@/api/generated/endpoints/catalog/catalog";
import { getGetFeaturesQueryKey } from "@/api/generated/endpoints/features/features";
import {
  getGetSalesServiceSessionsIdQueryKey,
  getGetSalesServiceSessionsQueryKey,
} from "@/api/generated/endpoints/sales/sales";
import { useConnectionStore } from "@/stores/use-connection-store";
import { useSessionStore } from "@/stores/use-session-store";
import {
  createAppQueryClient,
  createRecovery,
  FEATURE_DISABLED_NOTICE_MS,
  isFeatureDisabledError,
  isMenuStaleError,
  MENU_STALE_CODES,
  staleSessionId,
} from "./recovery";
import { ApiError } from "./unwrap";

function signedIn() {
  useSessionStore.getState().signIn("tok-1", {
    staffId: "staff-1",
    displayName: "Nguyen Thu Ngan",
    loginCode: "TN01",
    roles: ["CASHIER"],
    capabilities: ["sales.operate"],
  });
}

function fakeClock() {
  const tasks: { fn: () => void; ms: number }[] = [];
  return {
    tasks,
    schedule: (fn: () => void, ms: number) => {
      tasks.push({ fn, ms });
    },
    runAll: () => {
      for (const task of tasks.splice(0)) task.fn();
    },
  };
}

function deferred<T>() {
  const { promise, resolve, reject } = Promise.withResolvers<T>();
  return { promise, resolve, reject };
}

async function failMutation(
  client: QueryClient,
  error: ApiError,
  options: { mutationKey?: readonly unknown[]; meta?: Record<string, unknown> },
  variables: unknown,
): Promise<void> {
  const mutation = client.getMutationCache().build(client, {
    mutationFn: () => Promise.reject(error),
    mutationKey: options.mutationKey,
    meta: options.meta,
  });
  await mutation.execute(variables).catch(() => {});
  await Promise.resolve();
}

const forbidden = new ApiError(403, "FORBIDDEN", "phiên đang bị khóa");

afterEach(() => {
  useSessionStore.getState().clear();
});

describe("predicates", () => {
  it("recognises FEATURE_DISABLED and nothing else", () => {
    expect(isFeatureDisabledError(new ApiError(403, "FEATURE_DISABLED", "off"))).toBe(true);
    expect(isFeatureDisabledError(new ApiError(403, "FORBIDDEN", "no"))).toBe(false);
    expect(isFeatureDisabledError(new Error("boom"))).toBe(false);
  });

  it("recognises draft and commit availability refusals as stale menu", () => {
    for (const code of [
      "MENU_ITEM_UNAVAILABLE",
      "SIZE_RETIRED",
      "MODIFIER_OPTION_UNAVAILABLE",
      "COMMIT_MENU_ITEM_UNAVAILABLE",
      "COMMIT_MODIFIER_GROUP_RETIRED",
      "MODIFIER_GROUP_RETIRED",
      "MODIFIER_GROUP_UNAVAILABLE",
    ]) {
      expect(isMenuStaleError(new ApiError(409, code, "x"))).toBe(true);
    }
    expect(isMenuStaleError(new ApiError(409, "EMPTY_DRAFT", "x"))).toBe(false);
    expect(isMenuStaleError(new Error("network"))).toBe(false);
  });

  it("holds exactly fifteen menu-stale codes", () => {
    expect(MENU_STALE_CODES.size).toBe(15);
  });
});

describe("staleSessionId", () => {
  const conflict = new ApiError(409, "EDITABLE_DRAFT_NOT_FOUND", "x");

  it("names the Session of a refused Session-scoped command", () => {
    for (const key of [
      "postSalesServiceSessionsIdDraftItems",
      "patchSalesServiceSessionsIdDraftItemsItemIdQuantity",
      "deleteSalesServiceSessionsIdDraftItemsItemId",
      "putSalesServiceSessionsIdTables",
      "postSalesServiceSessionsIdDraftCommit",
      "postSalesServiceSessionsIdMerge",
    ]) {
      expect(staleSessionId(conflict, { id: "s-4", data: {} }, [key])).toBe("s-4");
    }
  });

  it("uses meta.sessionId for check-scoped or unnamed-session commands", () => {
    expect(
      staleSessionId(conflict, { checkId: "c-1" }, ["putSalesChecksCheckIdDiscount"], { sessionId: "s-4" }),
    ).toBe("s-4");
    expect(staleSessionId(conflict, { data: {} }, ["postPreparationUnitsCancel"], { sessionId: "s-4" })).toBe("s-4");
  });

  it("ignores refusals that are not a 409 even with meta", () => {
    const key = ["postSalesServiceSessionsIdDraftItems"];
    expect(staleSessionId(new ApiError(400, "INVALID_QUANTITY", "x"), { id: "s-4" }, key)).toBeNull();
    expect(staleSessionId(new ApiError(403, "FORBIDDEN", "x"), { id: "s-4" }, key)).toBeNull();
    expect(staleSessionId(new Error("network"), { id: "s-4" }, key)).toBeNull();
    expect(staleSessionId(new ApiError(400, "INVALID_QUANTITY", "x"), { checkId: "c-1" }, ["x"], { sessionId: "s-4" })).toBeNull();
  });

  it("ignores commands that are not scoped to a Session", () => {
    expect(staleSessionId(conflict, { id: "s-4" }, ["postSalesServiceSessionsTakeaway"])).toBeNull();
    expect(staleSessionId(conflict, { id: "s-4" }, ["postSalesServiceSessionsDineIn"])).toBeNull();
    expect(staleSessionId(conflict, { checkId: "c-1" }, ["postSalesChecksCheckIdPaymentsCash"])).toBeNull();
    expect(staleSessionId(conflict, { id: "s-4" }, undefined)).toBeNull();
  });

  it("ignores variables that carry no Session id", () => {
    const key = ["postSalesServiceSessionsIdDraftItems"];
    expect(staleSessionId(conflict, undefined, key)).toBeNull();
    expect(staleSessionId(conflict, { data: {} }, key)).toBeNull();
    expect(staleSessionId(conflict, { id: "" }, key)).toBeNull();
    expect(staleSessionId(conflict, { id: 4 }, key)).toBeNull();
  });
});

describe("transport recovery", () => {
  it("clears the Staff Access Session on 401", async () => {
    signedIn();
    const recovery = createRecovery({ probeSession: async () => ({ state: "authenticated" }) });
    await recovery.handleTransportError(new ApiError(401, "UNAUTHORIZED", "expired"), { url: "/features" });
    expect(useSessionStore.getState().state).toBe("signed_out");
    expect(useSessionStore.getState().token).toBeNull();
  });

  it("probes once for concurrent 403s and locks the terminal when the session is locked", async () => {
    signedIn();
    const gate = deferred<{ state: string }>();
    let probeCalls = 0;
    const recovery = createRecovery({
      probeSession: () => {
        probeCalls += 1;
        return gate.promise;
      },
    });

    const pending = Promise.all([
      recovery.handleTransportError(forbidden, { url: "/sales/service-sessions/s-1" }),
      recovery.handleTransportError(forbidden, { url: "/features" }),
      recovery.handleTransportError(forbidden, { url: "/catalog/menu/sellable" }),
    ]);
    expect(probeCalls).toBe(1);

    let settled = false;
    void pending.then(() => {
      settled = true;
    });
    await Promise.resolve();
    expect(settled).toBe(false);

    gate.resolve({ state: "locked" });
    await pending;
    expect(probeCalls).toBe(1);
    expect(useSessionStore.getState().state).toBe("locked");
    expect(useSessionStore.getState().token).toBe("tok-1");

    // A later 403 after the in-flight probe settled probes again.
    const second = deferred<{ state: string }>();
    const recovery2 = createRecovery({
      probeSession: () => {
        probeCalls += 1;
        return second.promise;
      },
    });
    const next = recovery2.handleTransportError(forbidden, { url: "/features" });
    expect(probeCalls).toBe(2);
    second.resolve({ state: "authenticated" });
    await next;
  });

  it("clears the session when the probe reports signed_out", async () => {
    signedIn();
    const recovery = createRecovery({ probeSession: async () => ({ state: "signed_out" }) });
    await recovery.handleTransportError(forbidden, { url: "/features" });
    expect(useSessionStore.getState().state).toBe("signed_out");
    expect(useSessionStore.getState().token).toBeNull();
  });

  it("keeps the session when the probe reports authenticated (role denial)", async () => {
    signedIn();
    const recovery = createRecovery({ probeSession: async () => ({ state: "authenticated" }) });
    await recovery.handleTransportError(forbidden, { url: "/features" });
    expect(useSessionStore.getState().state).toBe("authenticated");
    expect(useSessionStore.getState().token).toBe("tok-1");
  });

  it("leaves the session as it is when the probe fails", async () => {
    signedIn();
    const recovery = createRecovery({ probeSession: () => Promise.reject(new Error("offline")) });
    await expect(recovery.handleTransportError(forbidden, { url: "/features" })).resolves.toBeUndefined();
    expect(useSessionStore.getState().state).toBe("authenticated");
  });

  it("never probes the session for auth endpoints", async () => {
    signedIn();
    let probeCalls = 0;
    const recovery = createRecovery({
      probeSession: async () => {
        probeCalls += 1;
        return { state: "locked" };
      },
    });
    for (const url of ["/auth/session", "/auth/unlock", "/auth/sign-in", "/auth/lock", "/api/v1/auth/session"]) {
      await recovery.handleTransportError(forbidden, { url });
    }
    expect(probeCalls).toBe(0);
    expect(useSessionStore.getState().state).toBe("authenticated");
  });

  it("locks the terminal when an imperative HTTP call receives 403 FORBIDDEN through the app wiring", async () => {
    const originalAdapter = axiosInstance.defaults.adapter;
    signedIn();
    const calls: string[] = [];
    axiosInstance.defaults.adapter = async (config) => {
      calls.push(config.url ?? "");
      if (config.url === "/auth/session") {
        return {
          data: { success: true, data: { state: "locked" } },
          status: 200,
          statusText: "OK",
          headers: {},
          config,
        };
      }
      throw new AxiosError(
        "Forbidden",
        "ERR_BAD_REQUEST",
        config,
        null,
        {
          status: 403,
          statusText: "Forbidden",
          headers: {},
          config,
          data: { success: false, error: { code: "FORBIDDEN", message: "phiên đang bị khóa" } },
        },
      );
    };
    try {
      await expect(axiosInstance.get("/inventory/ingredients")).rejects.toMatchObject({ status: 403 });
      expect(calls).toEqual(["/inventory/ingredients", "/auth/session"]);
      expect(useSessionStore.getState().state).toBe("locked");
    } finally {
      axiosInstance.defaults.adapter = originalAdapter;
    }
  });

  it("probes the network health on 0, 502 and 503", async () => {
    const original = useConnectionStore.getState().probeHealth;
    const probeHealth = mock(async () => {});
    useConnectionStore.setState({ probeHealth });
    try {
      const recovery = createRecovery({ probeSession: async () => ({ state: "authenticated" }) });
      await recovery.handleTransportError(new ApiError(0, "NETWORK_ERROR", "x"));
      await recovery.handleTransportError(new ApiError(502, "BAD_GATEWAY", "x"));
      await recovery.handleTransportError(new ApiError(503, "UNAVAILABLE", "x"));
      expect(probeHealth).toHaveBeenCalledTimes(3);
    } finally {
      useConnectionStore.setState({ probeHealth: original });
    }
  });
});

describe("FEATURE_DISABLED delayed refresh", () => {
  it("skips the probe and invalidates the features query once after the notice window", async () => {
    signedIn();
    const clock = fakeClock();
    let probeCalls = 0;
    const recovery = createRecovery({
      probeSession: async () => {
        probeCalls += 1;
        return { state: "authenticated" };
      },
      schedule: clock.schedule,
    });
    const client = createAppQueryClient(recovery);
    client.setQueryData(getGetFeaturesQueryKey(), { success: true, data: { kds: true } });

    const error = () => new ApiError(403, "FEATURE_DISABLED", "off");
    await recovery.handleTransportError(error(), { url: "/preparation/queue" });
    await recovery.handleTransportError(error(), { url: "/inventory/ingredients" });

    expect(probeCalls).toBe(0);
    expect(clock.tasks.map((task) => task.ms)).toEqual([FEATURE_DISABLED_NOTICE_MS]);
    expect(FEATURE_DISABLED_NOTICE_MS).toBe(1_600);
    expect(client.getQueryState(getGetFeaturesQueryKey())?.isInvalidated).toBe(false);

    clock.runAll();
    expect(client.getQueryState(getGetFeaturesQueryKey())?.isInvalidated).toBe(true);
  });
});

describe("mutation cache staleness invalidation", () => {
  it("invalidates the sellable menu on a menu-stale 409", async () => {
    const recovery = createRecovery({ probeSession: async () => ({ state: "authenticated" }) });
    const client = createAppQueryClient(recovery);
    client.setQueryData(getGetCatalogMenuSellableQueryKey(), { success: true, data: [] });

    await failMutation(
      client,
      new ApiError(409, "MENU_ITEM_UNAVAILABLE", "stale"),
      { mutationKey: ["postSalesServiceSessionsIdDraftCommit"] },
      { id: "s-9", data: {} },
    );
    expect(client.getQueryState(getGetCatalogMenuSellableQueryKey())?.isInvalidated).toBe(true);
  });

  it("does not invalidate the menu for an unrelated 409", async () => {
    const recovery = createRecovery({ probeSession: async () => ({ state: "authenticated" }) });
    const client = createAppQueryClient(recovery);
    client.setQueryData(getGetCatalogMenuSellableQueryKey(), { success: true, data: [] });

    await failMutation(
      client,
      new ApiError(409, "EMPTY_DRAFT", "x"),
      { mutationKey: ["postSalesServiceSessionsIdDraftCommit"] },
      { id: "s-9", data: {} },
    );
    expect(client.getQueryState(getGetCatalogMenuSellableQueryKey())?.isInvalidated).toBe(false);
  });

  it("invalidates the named Session and the Session list on a Session-scoped 409", async () => {
    const recovery = createRecovery({ probeSession: async () => ({ state: "authenticated" }) });
    const client = createAppQueryClient(recovery);
    const detailKey = getGetSalesServiceSessionsIdQueryKey("s-4");
    const listKey = getGetSalesServiceSessionsQueryKey();
    client.setQueryData(detailKey, { success: true, data: { id: "s-4" } });
    client.setQueryData(listKey, { success: true, data: [] });

    await failMutation(
      client,
      new ApiError(409, "EDITABLE_DRAFT_NOT_FOUND", "gone"),
      { mutationKey: ["postSalesServiceSessionsIdDraftItems"] },
      { id: "s-4", data: {} },
    );

    expect(client.getQueryState(detailKey)?.isInvalidated).toBe(true);
    expect(client.getQueryState(listKey)?.isInvalidated).toBe(true);
  });

  it("uses meta.sessionId for a check-scoped 409", async () => {
    const recovery = createRecovery({ probeSession: async () => ({ state: "authenticated" }) });
    const client = createAppQueryClient(recovery);
    const detailKey = getGetSalesServiceSessionsIdQueryKey("s-4");
    client.setQueryData(detailKey, { success: true, data: { id: "s-4" } });

    await failMutation(
      client,
      new ApiError(409, "CHECK_STALE", "changed"),
      { mutationKey: ["putSalesChecksCheckIdDiscount"], meta: { sessionId: "s-4" } },
      { checkId: "c-1", data: {} },
    );

    expect(client.getQueryState(detailKey)?.isInvalidated).toBe(true);
  });

  it("leaves Session caches alone for a 409 without a Session id", async () => {
    const recovery = createRecovery({ probeSession: async () => ({ state: "authenticated" }) });
    const client = createAppQueryClient(recovery);
    const detailKey = getGetSalesServiceSessionsIdQueryKey("s-4");
    client.setQueryData(detailKey, { success: true, data: { id: "s-4" } });

    await failMutation(
      client,
      new ApiError(409, "CHECK_STALE", "changed"),
      { mutationKey: ["postSalesChecksCheckIdPaymentsCash"] },
      { checkId: "c-1", data: {} },
    );

    expect(client.getQueryState(detailKey)?.isInvalidated).toBe(false);
  });
});
