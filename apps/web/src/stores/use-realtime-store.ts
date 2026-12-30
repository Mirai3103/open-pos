import { create } from "zustand";

/** How often a screen re-reads while change signals keep it current. */
export const SIGNAL_FALLBACK_POLL_MS = 30_000;

interface RealtimeStore {
  /** True while change signals are arriving. */
  healthy: boolean;
  setHealthy: (healthy: boolean) => void;
}

export const useRealtimeStore = create<RealtimeStore>()((set) => ({
  healthy: false,
  setHealthy: (healthy) => set({ healthy }),
}));

/**
 * A query's polling interval: the 30 s fallback while signals are healthy, its
 * own fast poll while they are not. A query with no fast poll (`false`) takes
 * the fallback either way.
 */
export function signalInterval(healthy: boolean, fastMs: number | false): number {
  return healthy || fastMs === false ? SIGNAL_FALLBACK_POLL_MS : fastMs;
}

/** A query's polling interval, shared by every feature hook. */
export function useSignalPollInterval(fastMs: number | false): number {
  return useRealtimeStore((s) => signalInterval(s.healthy, fastMs));
}
