import * as React from "react";
import { useQueryClient, type QueryClient } from "@tanstack/react-query";
import {
  getGetSalesServiceSessionsIdQueryKey,
  getSalesServiceSessionsId,
  getGetSalesServiceSessionsIdQueryOptions,
} from "@/api/generated/endpoints/sales/sales";
import { ApiError } from "@/lib/unwrap";
import { needsNewRound } from "../lib/dine-in";
import {
  extendFollow,
  followNotice,
  mergedSurvivorId,
  nextSessionPointer,
  tableSnapshot,
  type PendingFollow,
  type TableSnapshot,
} from "../lib/session-actions";
import { useServiceSession, useStartNextDraft, useStartTakeawaySession } from "./use-pos";
import type { SalesServiceSessionResponse } from "@/api/generated/models";

const STORAGE_SESSION_KEY = "pos_active_session_id";

export interface PosSessionHandle {
  activeSessionId: string | null;
  session: SalesServiceSessionResponse | null;
  isSessionError: boolean;
  ensureSessionId: () => Promise<string>;
  clearSession: () => void;
  switchSession: (id: string) => void;
  ensureDraft: (sessionId: string) => Promise<void>;
  /**
   * After a command on `sessionId` was refused with a 409: re-reads that
   * Session and, when another terminal merged it, points this tab at the
   * survivor (the same move the follow effect makes, toast included) and
   * returns the survivor's id with its projection loaded. Null when the
   * Session was not merged, so the caller rethrows the original error.
   */
  followIfMerged: (sessionId: string) => Promise<string | null>;
  /**
   * One-shot toast text after this tab followed a merge to the surviving
   * Session ("Bàn 4 đã gộp vào Bàn 3"); null otherwise. The caller shows it
   * and calls dismissFollowNotice.
   */
  followNotice: string | null;
  dismissFollowNotice: () => void;
}

function readStoredSessionId(): string | null {
  try {
    return sessionStorage.getItem(STORAGE_SESSION_KEY);
  } catch {
    return null;
  }
}

function writeStoredSessionId(id: string | null): void {
  try {
    if (id === null) sessionStorage.removeItem(STORAGE_SESSION_KEY);
    else sessionStorage.setItem(STORAGE_SESSION_KEY, id);
  } catch {
    // ignore storage errors
  }
}

type SessionSelectListener = (id: string) => void;
const sessionSelectListeners = new Set<SessionSelectListener>();

/** Subscribes to out-of-band session selections (e.g. floor view or guest inbox). */
export function subscribePosSessionSelect(listener: SessionSelectListener): () => void {
  sessionSelectListeners.add(listener);
  return () => {
    sessionSelectListeners.delete(listener);
  };
}

/**
 * Points this tab's POS at a Session before navigating to it, and notifies any
 * already-mounted POS view so it switches immediately even when already on `/`.
 * The floor view and guest inbox drawer use it to hand a seated party to the
 * cashier terminal.
 */
export function selectPosSession(id: string): void {
  writeStoredSessionId(id);
  for (const listener of sessionSelectListeners) {
    listener(id);
  }
}

/**
 * Whether the stored pointer no longer names a session this terminal can show.
 * A CLOSED session is kept: the close flow reads back its Completed Sale and
 * clears the pointer when the cashier dismisses it. A MERGED session is
 * followed, not dropped (nextSessionPointer).
 */
export function shouldDropSessionPointer(
  session: SalesServiceSessionResponse | null | undefined,
  error: unknown,
): boolean {
  return nextSessionPointer(session, error).action === "drop";
}

/**
 * NEW_ORDER_DRAFT_NOT_AVAILABLE after a refetch: another terminal may already
 * have opened the round, in which case the add can go ahead.
 */
export function recoverAfterRoundConflict(
  projection: SalesServiceSessionResponse | null | undefined,
): boolean {
  return projection?.draft?.state === "EDITABLE";
}

/**
 * Reads a Session again for a command that was just refused.
 *
 * The request is made directly, not through refetchQueries: a command starting
 * in this tab cancels signal refetches, and a cancelled one would answer with
 * the data from before the refusal. As with refetchQueries, a failed read does
 * not throw and what was last read decides; the refused command's own
 * invalidation (lib/session-staleness) reports the failure on the query.
 */
export async function rereadSession(
  client: QueryClient,
  sessionId: string,
  read: (id: string) => Promise<unknown> = getSalesServiceSessionsId,
): Promise<SalesServiceSessionResponse | undefined> {
  const key = getGetSalesServiceSessionsIdQueryKey(sessionId);
  try {
    client.setQueryData(key, await read(sessionId));
  } catch {
    // Fall through to the last read.
  }
  return client.getQueryData<{ data?: SalesServiceSessionResponse }>(key)?.data;
}

/**
 * Whether ensureDraft should actually open a round: only for the Session
 * still current when it runs (a switch mid-flight must not open a round on
 * the Session the cashier already left), and only when that Session needs
 * one at all. A dine-in Session with an editable draft, or unsubmitted work
 * still waiting on a commit, must never have a second round opened under it.
 */
export function shouldOpenNextRound(
  current: SalesServiceSessionResponse | null | undefined,
  sessionId: string,
): boolean {
  return Boolean(current) && current?.id === sessionId && needsNewRound(current);
}

/**
 * Owns the single active Service Session pointer for this browser tab.
 *
 * The Session is opened lazily, on the first item added, so browsing the menu
 * never leaves an empty Session behind.
 */
export function usePosSession(): PosSessionHandle {
  const [activeSessionId, setActiveSessionId] = React.useState<string | null>(
    readStoredSessionId,
  );

  const activeSessionIdRef = React.useRef<string | null>(activeSessionId);
  React.useEffect(() => {
    activeSessionIdRef.current = activeSessionId;
  }, [activeSessionId]);

  const creatingSessionPromiseRef = React.useRef<Promise<string> | null>(null);

  const {
    data: session,
    error: sessionError,
    isError: isSessionError,
  } = useServiceSession(activeSessionId);
  const { startTakeaway } = useStartTakeawaySession();

  const queryClient = useQueryClient();
  const { startNextDraft } = useStartNextDraft();
  const sessionRef = React.useRef(session);
  React.useEffect(() => {
    sessionRef.current = session;
  }, [session]);
  const openingRoundRef = React.useRef<Promise<void> | null>(null);

  /**
   * A dine-in Session between rounds has no editable draft; the first item of
   * the next round opens one. Deduplicated like the lazy takeaway Session, so
   * a burst of taps opens one round, and never run otherwise, so sending a
   * round never leaves an empty draft behind.
   */
  const ensureDraft = React.useCallback(
    async (sessionId: string): Promise<void> => {
      // The Session on screen, or one this tab was just pointed at before its
      // render caught up (followIfMerged): the cache already holds it.
      const current =
        sessionRef.current?.id === sessionId
          ? sessionRef.current
          : activeSessionIdRef.current === sessionId
            ? queryClient.getQueryData<{ data?: SalesServiceSessionResponse }>(
                getGetSalesServiceSessionsIdQueryKey(sessionId),
              )?.data
            : undefined;
      if (!shouldOpenNextRound(current, sessionId)) return;
      if (openingRoundRef.current) return await openingRoundRef.current;

      const promise = (async () => {
        try {
          await startNextDraft(sessionId);
        } catch (err) {
          if (!(err instanceof ApiError && err.code === "NEW_ORDER_DRAFT_NOT_AVAILABLE")) throw err;
          const reread = await rereadSession(queryClient, sessionId);
          if (!recoverAfterRoundConflict(reread)) throw err;
        } finally {
          openingRoundRef.current = null;
        }
      })();

      openingRoundRef.current = promise;
      return await promise;
    },
    [startNextDraft, queryClient],
  );

  const [pendingFollow, setPendingFollow] = React.useState<PendingFollow | null>(null);

  const clearSession = React.useCallback(() => {
    writeStoredSessionId(null);
    activeSessionIdRef.current = null;
    setActiveSessionId(null);
    setPendingFollow(null);
  }, []);

  const pointTo = React.useCallback((id: string) => {
    writeStoredSessionId(id);
    activeSessionIdRef.current = id;
    setActiveSessionId(id);
  }, []);

  /** Reopens a session picked from the pending orders drawer. */
  const switchSession = React.useCallback(
    (id: string) => {
      pointTo(id);
      setPendingFollow(null);
    },
    [pointTo],
  );

  // Sync an already-mounted POS view whenever another surface (e.g. the guest
  // inbox drawer in PosHeader) calls selectPosSession while already on `/`.
  React.useEffect(() => {
    return subscribePosSessionSelect((id) => {
      switchSession(id);
    });
  }, [switchSession]);

  // Tables of Sessions seen ACTIVE: once merged, a Session no longer holds
  // its Tables, so the toast needs the label and ids from before.
  const snapshotsRef = React.useRef(new Map<string, TableSnapshot>());
  React.useEffect(() => {
    const snapshot = session?.state === "ACTIVE" ? tableSnapshot(session) : null;
    if (session?.id && snapshot) snapshotsRef.current.set(session.id, snapshot);
  }, [session]);

  /**
   * The one way this tab moves to a merge's survivor, for the effect below and
   * for an add that met the merge first (followIfMerged), so the two cannot
   * drift. Idempotent: both may run for the same merge.
   */
  const followTo = React.useCallback(
    (absorbed: SalesServiceSessionResponse, intoSessionId: string) => {
      const snapshot = tableSnapshot(absorbed) ?? snapshotsRef.current.get(absorbed.id ?? "") ?? null;
      setPendingFollow((current) => extendFollow(current, snapshot, intoSessionId));
      pointTo(intoSessionId);
    },
    [pointTo],
  );

  // Drop the pointer when the Session is gone or in a state this terminal
  // cannot show; follow it to the survivor when another terminal merged it.
  React.useEffect(() => {
    const next = nextSessionPointer(session, sessionError);
    if (next.action === "drop") {
      writeStoredSessionId(null);
      activeSessionIdRef.current = null;
      // oxlint-disable-next-line react/set-state-in-effect
      setActiveSessionId(null);
    } else if (next.action === "follow" && session) {
      followTo(session, next.sessionId);
    }
  }, [session, sessionError, followTo]);

  const followIfMerged = React.useCallback(
    async (sessionId: string): Promise<string | null> => {
      const reread = await rereadSession(queryClient, sessionId);
      const survivorId = mergedSurvivorId(reread);
      if (!reread || !survivorId) return null;
      // Load the survivor before pointing at it, so the retried add reads a
      // real projection (ensureDraft) instead of the dead Session's.
      await queryClient.fetchQuery({
        ...getGetSalesServiceSessionsIdQueryOptions(survivorId),
        staleTime: 0,
      });
      followTo(reread, survivorId);
      return survivorId;
    },
    [queryClient, followTo],
  );

  const dismissFollowNotice = React.useCallback(() => setPendingFollow(null), []);
  const notice =
    pendingFollow && session?.id === pendingFollow.intoSessionId
      ? followNotice(pendingFollow.fromLabel, session, pendingFollow.absorbedTableIds)
      : null;

  const ensureSessionId = React.useCallback(async (): Promise<string> => {
    if (activeSessionIdRef.current) return activeSessionIdRef.current;
    if (creatingSessionPromiseRef.current) return await creatingSessionPromiseRef.current;

    const promise = (async () => {
      try {
        const newSession = await startTakeaway();
        if (!newSession.id) {
          throw new Error("Không thể khởi tạo phiên phục vụ: thiếu mã phiên");
        }
        const id = newSession.id;
        writeStoredSessionId(id);
        activeSessionIdRef.current = id;
        setActiveSessionId(id);
        return id;
      } finally {
        creatingSessionPromiseRef.current = null;
      }
    })();

    creatingSessionPromiseRef.current = promise;
    return await promise;
  }, [startTakeaway]);

  return {
    activeSessionId,
    session: session ?? null,
    isSessionError,
    ensureSessionId,
    clearSession,
    switchSession,
    ensureDraft,
    followIfMerged,
    followNotice: notice,
    dismissFollowNotice,
  };
}
