import { create } from "zustand";

export type ConnectionStatus = "connected" | "server_unreachable" | "database_down";

export interface HealthProbePayload {
  status?: string;
  database?: string;
  version?: string;
}

export function classifyHealthOutcome(
  httpStatus: number,
  body: HealthProbePayload | null,
): { status: ConnectionStatus; serverVersion: string | null } {
  const version = typeof body?.version === "string" && body.version ? body.version : null;
  if (httpStatus === 200 && body?.status === "healthy") {
    return { status: "connected", serverVersion: version };
  }
  if (body?.database === "down") {
    return { status: "database_down", serverVersion: version };
  }
  return { status: "server_unreachable", serverVersion: version };
}

export function shouldReportNetworkDisruption(httpStatus: number): boolean {
  return httpStatus === 0 || httpStatus === 502 || httpStatus === 503;
}

interface ConnectionStore {
  status: ConnectionStatus;
  serverVersion: string | null;
  checking: boolean;
  probeHealth: () => Promise<void>;
  markBrowserOffline: () => void;
}

export const useConnectionStore = create<ConnectionStore>((set, get) => ({
  status: "connected",
  serverVersion: null,
  checking: false,
  markBrowserOffline: () => set({ status: "server_unreachable" }),
  probeHealth: async () => {
    if (get().checking) return;
    set({ checking: true });
    try {
      const res = await fetch("/health", { cache: "no-store" });
      let body: HealthProbePayload | null = null;
      try {
        body = (await res.json()) as HealthProbePayload;
      } catch {
        body = null;
      }
      const outcome = classifyHealthOutcome(res.status, body);
      set({
        status: outcome.status,
        serverVersion: outcome.serverVersion ?? get().serverVersion,
        checking: false,
      });
    } catch {
      set({ status: "server_unreachable", checking: false });
    }
  },
}));
