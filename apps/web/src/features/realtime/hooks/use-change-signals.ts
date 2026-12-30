import { useEffect, useRef, useSyncExternalStore } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { getChanges } from "@/api/generated/endpoints/changes/changes";
import { unwrap } from "@/lib/unwrap";
import { useDesktopStore } from "@/stores/use-desktop-store";
import { useRealtimeStore } from "@/stores/use-realtime-store";
import { useSessionStore } from "@/stores/use-session-store";
import { createChangeSync, type ChangeSignal, type ChangeSync } from "../lib/change-sync";

function subscribeVisibility(onChange: () => void): () => void {
  document.addEventListener("visibilitychange", onChange);
  return () => document.removeEventListener("visibilitychange", onChange);
}

const isVisible = () => document.visibilityState === "visible";

async function fetchChanges(cursor: string | undefined, signal: AbortSignal): Promise<ChangeSignal> {
  const data = unwrap(await getChanges({ since: cursor }, undefined, signal));
  return { cursor: data.cursor ?? "", topics: data.topics ?? [], reset: data.reset ?? false };
}

/**
 * Keeps this tab's queries current with what other terminals commit (ADR-079).
 * One loop per tab, run while signed in and visible.
 */
export function useChangeSignals(): void {
  const queryClient = useQueryClient();
  const session = useSessionStore((s) => s.state);
  const token = useSessionStore((s) => s.token);
  const serverUrl = useDesktopStore((s) => s.serverUrl);
  const visible = useSyncExternalStore(subscribeVisibility, isVisible);
  const sync = useRef<ChangeSync | null>(null);

  useEffect(() => {
    const controller = createChangeSync({
      queryClient,
      fetchChanges,
      setHealthy: (healthy) => useRealtimeStore.getState().setHealthy(healthy),
      isSessionUsable: () => useSessionStore.getState().state === "authenticated",
    });
    sync.current = controller;
    return () => {
      controller.dispose();
      if (sync.current === controller) sync.current = null;
    };
  }, [queryClient]);

  useEffect(() => {
    sync.current?.updateContext({ session, token, serverUrl, visible });
  }, [queryClient, session, token, serverUrl, visible]);
}
