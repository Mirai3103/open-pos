import { useEffect, useRef, useSyncExternalStore } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { getChanges } from "@/api/generated/endpoints/changes/changes";
import { resolveForbidden } from "@/lib/query-client";
import { unwrap } from "@/lib/unwrap";
import { useDesktopStore } from "@/stores/use-desktop-store";
import { useRealtimeStore } from "@/stores/use-realtime-store";
import { useSessionStore } from "@/stores/use-session-store";
import { runChangeLoop, type ChangeSignal } from "../lib/change-loop";
import { changeScope, shouldMarkUnhealthy, shouldRunChangeLoop } from "../lib/change-signal-rules";
import { createChangeInvalidator } from "../lib/change-topics";

function subscribeVisibility(onChange: () => void): () => void {
  document.addEventListener("visibilitychange", onChange);
  return () => document.removeEventListener("visibilitychange", onChange);
}

const isVisible = () => document.visibilityState === "visible";

async function fetchChanges(cursor: string | undefined, signal: AbortSignal): Promise<ChangeSignal> {
  const data = unwrap(await getChanges({ since: cursor }, undefined, signal));
  return { cursor: data.cursor ?? "", topics: data.topics ?? [], reset: data.reset ?? false };
}

async function isSessionUnusable(error: unknown): Promise<boolean> {
  await resolveForbidden(error);
  return useSessionStore.getState().state !== "authenticated";
}

function sleep(ms: number, signal: AbortSignal): Promise<void> {
  return new Promise((resolve) => {
    if (signal.aborted) {
      resolve();
      return;
    }
    const done = () => {
      clearTimeout(timer);
      signal.removeEventListener("abort", done);
      resolve();
    };
    const timer = setTimeout(done, ms);
    signal.addEventListener("abort", done);
  });
}

/**
 * Keeps this tab's queries current with what other terminals commit (ADR-079).
 * One loop per tab, run while signed in and visible.
 */
export function useChangeSignals(): void {
  const queryClient = useQueryClient();
  const sessionState = useSessionStore((s) => s.state);
  const token = useSessionStore((s) => s.token);
  const serverUrl = useDesktopStore((s) => s.serverUrl);
  const scope = changeScope(token, serverUrl);
  const visible = useSyncExternalStore(subscribeVisibility, isVisible);
  const cursor = useRef<string | undefined>(undefined);
  const invalidator = useRef<ReturnType<typeof createChangeInvalidator> | null>(null);

  // What belongs to one scope. It outlives a hidden tab, so
  // topics held for a running command are not lost. Declared first: the loop
  // below reads the invalidator this creates.
  useEffect(() => {
    cursor.current = undefined;
    const current = createChangeInvalidator(queryClient);
    invalidator.current = current;
    return () => {
      current.dispose();
      useRealtimeStore.getState().setHealthy(false);
    };
  }, [queryClient, scope]);

  useEffect(() => {
    if (shouldMarkUnhealthy(sessionState)) useRealtimeStore.getState().setHealthy(false);
  }, [sessionState]);

  useEffect(() => {
    if (!shouldRunChangeLoop(sessionState, visible)) return;
    const controller = new AbortController();
    void runChangeLoop(
      {
        cursor,
        fetchChanges,
        sleep,
        onTopics: (topics) => invalidator.current?.invalidate(topics),
        setHealthy: (healthy) => useRealtimeStore.getState().setHealthy(healthy),
        resolveForbidden: isSessionUnusable,
      },
      controller.signal,
    );
    return () => controller.abort();
  }, [sessionState, visible, scope, queryClient]);
}
