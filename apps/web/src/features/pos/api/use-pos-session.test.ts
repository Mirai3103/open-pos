import { describe, expect, it } from "bun:test";
import { createElement } from "react";
import { renderToString } from "react-dom/server";
import {
  decideSwitchMode,
  executeSwitchMode,
  INITIAL_SERVICE_MODE,
  planStartSession,
  recoverAfterRoundConflict,
  rereadSession,
  selectPosSession,
  shouldDropSessionPointer,
  shouldOpenNextRound,
  subscribePosSessionSelect,
  usePosSession,
} from "./use-pos-session";
import type { SalesServiceSessionResponse } from "@/api/generated/models";
import { axiosInstance } from "@/lib/api-client";
import { ApiError } from "@/lib/unwrap";
import { QueryClient, QueryClientProvider, QueryObserver } from "@tanstack/react-query";
import { getGetSalesServiceSessionsIdQueryKey } from "@/api/generated/endpoints/sales/sales";
import { createChangeInvalidator } from "@/features/realtime/lib/change-topics";

describe("shouldDropSessionPointer", () => {
  it("keeps an active session", () => {
    expect(shouldDropSessionPointer({ id: "s1", state: "ACTIVE" }, null)).toBe(false);
  });

  it("keeps a closed session so its Completed Sale can be shown", () => {
    expect(shouldDropSessionPointer({ id: "s1", state: "CLOSED" }, null)).toBe(false);
  });

  it("keeps the pointer while the session is still loading", () => {
    expect(shouldDropSessionPointer(null, null)).toBe(false);
    expect(shouldDropSessionPointer({ id: "s1" }, null)).toBe(false);
  });

  it("follows a merged session instead of dropping it", () => {
    expect(
      shouldDropSessionPointer(
        { id: "s1", state: "MERGED", merged_into_service_session_id: "s2" },
        null,
      ),
    ).toBe(false);
  });

  it("drops a merged session that names no survivor", () => {
    expect(shouldDropSessionPointer({ id: "s1", state: "MERGED" }, null)).toBe(true);
  });

  it("keeps a session already read when a refresh fails", () => {
    const offline = new ApiError(0, "NETWORK_ERROR", "offline");
    expect(shouldDropSessionPointer({ id: "s1", state: "ACTIVE" }, offline)).toBe(false);
  });

  it("drops the pointer on a read error with nothing read, or an unknown state", () => {
    expect(shouldDropSessionPointer(null, new ApiError(0, "NETWORK_ERROR", "offline"))).toBe(true);
    expect(shouldDropSessionPointer({ id: "s1", state: "ABANDONED" }, null)).toBe(true);
  });
});

describe("usePosSession", () => {
  it("is exported", () => {
    expect(typeof usePosSession).toBe("function");
  });
});

describe("selectPosSession", () => {
  it("stores the pointer the POS reads on mount", () => {
    if (typeof sessionStorage === "undefined") return;
    selectPosSession("s-42");
    expect(sessionStorage.getItem("pos_active_session_id")).toBe("s-42");
  });

  it("notifies active subscribers immediately and stops after unsubscribe", () => {
    const received: string[] = [];
    const unsubscribe = subscribePosSessionSelect((id) => {
      received.push(id);
    });

    selectPosSession("s-100");
    selectPosSession("s-200");
    unsubscribe();
    selectPosSession("s-300");

    expect(received).toEqual(["s-100", "s-200"]);
  });
});

/**
 * ensureDraft calls startNextDraft only when this predicate holds; the
 * dedup-in-flight behaviour lives in a ref inside the hook and needs no
 * separate test here, since it only ever guards a second call once this
 * predicate has already said yes.
 */
describe("shouldOpenNextRound", () => {
  it("opens a round for a dine-in Session between rounds", () => {
    expect(
      shouldOpenNextRound({ id: "s1", service_mode: "DINE_IN", draft: null, checks: [] }, "s1"),
    ).toBe(true);
  });

  it("is a no-op when the Session still has an editable draft", () => {
    expect(
      shouldOpenNextRound(
        { id: "s1", service_mode: "DINE_IN", draft: { state: "EDITABLE", items: [] } },
        "s1",
      ),
    ).toBe(false);
  });

  it("is a no-op for a takeaway Session", () => {
    expect(
      shouldOpenNextRound({ id: "s1", service_mode: "TAKEAWAY", draft: null }, "s1"),
    ).toBe(false);
  });

  it("is a no-op once another Session became current before this one ran", () => {
    expect(
      shouldOpenNextRound({ id: "s2", service_mode: "DINE_IN", draft: null }, "s1"),
    ).toBe(false);
  });

  it("is a no-op while the previous round is still unsubmitted", () => {
    expect(
      shouldOpenNextRound(
        {
          id: "s1",
          service_mode: "DINE_IN",
          draft: null,
          checks: [{ id: "c1", state: "OPEN", allocations: [{ id: "a1", submitted: false }] }],
        },
        "s1",
      ),
    ).toBe(false);
  });

  it("is a no-op with no current Session at all", () => {
    expect(shouldOpenNextRound(null, "s1")).toBe(false);
    expect(shouldOpenNextRound(undefined, "s1")).toBe(false);
  });
});

describe("recoverAfterRoundConflict", () => {
  it("proceeds when another terminal already opened the round", () => {
    expect(recoverAfterRoundConflict({ id: "s1", draft: { state: "EDITABLE", items: [] } })).toBe(true);
  });

  it("gives up when the round is still blocked", () => {
    expect(recoverAfterRoundConflict({ id: "s1", draft: null })).toBe(false);
    expect(recoverAfterRoundConflict(undefined)).toBe(false);
  });
});

describe("rereadSession", () => {
  const key = getGetSalesServiceSessionsIdQueryKey("s1");
  const active = { data: { id: "s1", state: "ACTIVE" } };
  const merged = {
    data: { id: "s1", state: "MERGED", merged_into_service_session_id: "s2" },
  };
  const settle = () => new Promise((resolve) => setTimeout(resolve, 10));

  /** The Session on screen as ACTIVE; its own refetches are never answered. */
  function onScreen() {
    const client = new QueryClient();
    client.setQueryData(key, active);
    const observer = new QueryObserver(client, {
      queryKey: key,
      queryFn: () => new Promise<typeof active>(() => {}),
      staleTime: Infinity,
      retry: false,
    });
    observer.subscribe(() => {});
    return client;
  }

  it("still sees a merge when a command cancels signal refetches", async () => {
    const client = onScreen();
    const invalidator = createChangeInvalidator(client);
    invalidator.invalidate(["sales"]);
    const answer = Promise.withResolvers<typeof merged>();
    const reread = rereadSession(client, "s1", () => answer.promise);

    // Another tap starts a command.
    await client.getMutationCache().build(client, { mutationFn: async () => {} }).execute(undefined);
    await settle();
    answer.resolve(merged);

    expect((await reread)?.state).toBe("MERGED");
    expect(client.getQueryData<typeof merged>(key)).toEqual(merged);
    invalidator.dispose();
  });

  it("decides on what was last read when the read fails", async () => {
    const client = onScreen();
    const offline = new ApiError(0, "NETWORK_ERROR", "offline");

    expect(await rereadSession(client, "s1", () => Promise.reject(offline))).toEqual(active.data);
  });
});

describe("planStartSession", () => {
  it("defaults to TAKEAWAY and plans dine-in start with an empty table list", () => {
    expect(INITIAL_SERVICE_MODE).toBe("TAKEAWAY");
    expect(planStartSession("TAKEAWAY")).toEqual({ kind: "TAKEAWAY" });
    expect(planStartSession("DINE_IN")).toEqual({ kind: "DINE_IN", tableIds: [] });
  });
});

describe("decideSwitchMode & executeSwitchMode", () => {
  it("updates local mode when no session exists yet", async () => {
    let localMode = INITIAL_SERVICE_MODE;
    let serverCalls = 0;

    await executeSwitchMode(
      {
        awaitPendingCreation: async () => {},
        awaitPendingSwitch: async () => {},
        getSessionId: () => null,
        getSession: () => null,
        setLocalMode: (m) => {
          localMode = m;
        },
        setServerMode: async () => {
          serverCalls += 1;
          return {};
        },
        reread: async () => undefined,
      },
      "DINE_IN",
    );

    expect(localMode).toBe("DINE_IN");
    expect(serverCalls).toBe(0);
    // Clearing returns to TAKEAWAY.
    localMode = INITIAL_SERVICE_MODE;
    expect(localMode).toBe("TAKEAWAY");
  });

  it("sends nothing when the session is already in the target mode", async () => {
    const existing: SalesServiceSessionResponse = {
      id: "s1",
      state: "ACTIVE",
      service_mode: "DINE_IN",
    };
    expect(decideSwitchMode(existing, "s1", "DINE_IN")).toEqual({ action: "noop" });

    let serverCalls = 0;
    await executeSwitchMode(
      {
        awaitPendingCreation: async () => {},
        awaitPendingSwitch: async () => {},
        getSessionId: () => "s1",
        getSession: () => existing,
        setLocalMode: () => {},
        setServerMode: async () => {
          serverCalls += 1;
          return existing;
        },
        reread: async () => existing,
      },
      "DINE_IN",
    );
    expect(serverCalls).toBe(0);
  });

  it("awaits pending session creation and ends in the last mode tapped with one session", async () => {
    const creation = Promise.withResolvers<void>();
    let createdCount = 0;
    let sessionId: string | null = null;
    let currentSession: SalesServiceSessionResponse | null = null;
    let pendingSwitch: Promise<void> = Promise.resolve();

    // Start creating a TAKEAWAY session (simulating tapping an item first).
    const startCreation = (async () => {
      createdCount += 1;
      await creation.promise;
      sessionId = "s-created";
      currentSession = { id: "s-created", state: "ACTIVE", service_mode: "TAKEAWAY" };
    })();

    const tapSwitch = (nextMode: "DINE_IN" | "TAKEAWAY") => {
      const priorSwitch = pendingSwitch;
      const p = executeSwitchMode(
        {
          awaitPendingCreation: () => startCreation,
          awaitPendingSwitch: () => priorSwitch,
          getSessionId: () => sessionId,
          getSession: () => currentSession,
          setLocalMode: () => {},
          setServerMode: async (id, mode) => {
            currentSession = { id, state: "ACTIVE", service_mode: mode };
            return currentSession;
          },
          reread: async () => currentSession ?? undefined,
        },
        nextMode,
      );
      pendingSwitch = p.catch(() => {});
      return p;
    };

    const firstTap = tapSwitch("DINE_IN");
    const secondTap = tapSwitch("TAKEAWAY");
    const thirdTap = tapSwitch("DINE_IN");

    creation.resolve();
    await Promise.all([firstTap, secondTap, thirdTap]);

    expect(createdCount).toBe(1);
    expect(currentSession?.id).toBe("s-created");
    expect(currentSession?.service_mode).toBe("DINE_IN");
  });

  it("rereads the session and rethrows on 409 conflict", async () => {
    const client = new QueryClient();
    const key = getGetSalesServiceSessionsIdQueryKey("s1");
    const stale: SalesServiceSessionResponse = { id: "s1", state: "ACTIVE", service_mode: "TAKEAWAY" };
    const committed: SalesServiceSessionResponse = {
      id: "s1",
      state: "ACTIVE",
      service_mode: "TAKEAWAY",
      checks: [{ id: "c1", state: "OPEN" }],
    };
    client.setQueryData(key, { data: stale });

    const conflict = new ApiError(409, "SERVICE_MODE_LOCKED", "locked");
    await expect(
      executeSwitchMode(
        {
          awaitPendingCreation: async () => {},
          awaitPendingSwitch: async () => {},
          getSessionId: () => "s1",
          getSession: () => stale,
          setLocalMode: () => {},
          setServerMode: async () => {
            throw conflict;
          },
          reread: () => rereadSession(client, "s1", async () => ({ data: committed })),
        },
        "DINE_IN",
      ),
    ).rejects.toBe(conflict);

    expect(client.getQueryData<{ data?: SalesServiceSessionResponse }>(key)?.data).toEqual(committed);
  });
});

describe("usePosSession switchMode", () => {
  it("applies the last mode tapped when an earlier switch lands before the next render", async () => {
    const takeaway: SalesServiceSessionResponse = { id: "s1", state: "ACTIVE", service_mode: "TAKEAWAY" };
    const client = new QueryClient();
    client.setQueryData(getGetSalesServiceSessionsIdQueryKey("s1"), { success: true, data: takeaway });

    const originalAdapter = axiosInstance.defaults.adapter;
    const originalStorage = Object.getOwnPropertyDescriptor(globalThis, "sessionStorage");
    const sentModes: string[] = [];
    Object.defineProperty(globalThis, "sessionStorage", {
      configurable: true,
      value: { getItem: () => "s1", setItem: () => {}, removeItem: () => {} },
    });
    axiosInstance.defaults.adapter = async (config) => {
      const mode = (JSON.parse(String(config.data)) as { service_mode: string }).service_mode;
      sentModes.push(mode);
      return {
        data: { success: true, data: { ...takeaway, service_mode: mode } },
        status: 200,
        statusText: "OK",
        headers: {},
        config,
      };
    };

    try {
      // One render only: the hook never sees the answer to the first switch.
      const captured: { handle?: ReturnType<typeof usePosSession> } = {};
      const Probe = () => {
        captured.handle = usePosSession();
        return null;
      };
      renderToString(createElement(QueryClientProvider, { client }, createElement(Probe)));

      await Promise.all([
        captured.handle!.switchMode("DINE_IN"),
        captured.handle!.switchMode("TAKEAWAY"),
      ]);
      expect(sentModes).toEqual(["DINE_IN", "TAKEAWAY"]);
    } finally {
      axiosInstance.defaults.adapter = originalAdapter;
      if (originalStorage) Object.defineProperty(globalThis, "sessionStorage", originalStorage);
      else Reflect.deleteProperty(globalThis, "sessionStorage");
    }
  });
});
