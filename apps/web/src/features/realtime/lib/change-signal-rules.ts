import type { SessionState } from "@/stores/use-session-store";

// The decisions behind useChangeSignals, kept apart from React so they can be tested.

/** Existing polls pause in a hidden tab, and so does the loop. */
export function shouldRunChangeLoop(session: SessionState, visible: boolean): boolean {
  return session === "authenticated" && visible;
}

/** A hidden tab keeps its health: it catches up from the same cursor on return. */
export function shouldMarkUnhealthy(session: SessionState): boolean {
  return session !== "authenticated";
}

/** A cursor and held topics belong to one session on one server. */
export function changeScope(token: string | null, serverUrl: string | null): string {
  return JSON.stringify([token, serverUrl]);
}
