import { create } from "zustand";

export type ConnectionStatus = "connected" | "server_unreachable" | "database_down";

export const HEALTH_PROBE_TIMEOUT_MS = 5_000;

export interface HealthProbePayload {
  status?: string;
  database?: string;
  version?: string;
}

export interface ProbeHealthOptions {
  force?: boolean;
  timeoutMs?: number;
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
  probeHealth: (options?: ProbeHealthOptions) => Promise<void>;
  markBrowserOffline: () => void;
  resetForServerChange: () => void;
}

let activeController: AbortController | null = null;
let activeGeneration = 0;

function cancelActiveProbe(): void {
  activeGeneration += 1;
  if (activeController) {
    activeController.abort();
    activeController = null;
  }
}

export const useConnectionStore = create<ConnectionStore>((set, get) => ({
  status: "connected",
  serverVersion: null,
  checking: false,
  markBrowserOffline: () => {
    cancelActiveProbe();
    set({ status: "server_unreachable", checking: false });
  },
  resetForServerChange: () => {
    cancelActiveProbe();
    set({ serverVersion: null, checking: false });
  },
  probeHealth: async (options) => {
    const force = options?.force ?? false;
    const timeoutMs = options?.timeoutMs ?? HEALTH_PROBE_TIMEOUT_MS;
    if (!force && get().checking) return;

    cancelActiveProbe();
    const generation = activeGeneration;
    const controller = new AbortController();
    activeController = controller;
    const timeoutId = setTimeout(() => {
      controller.abort();
    }, timeoutMs);

    set({ checking: true });
    try {
      const res = await fetch("/health", { cache: "no-store", signal: controller.signal });
      let body: HealthProbePayload | null = null;
      try {
        body = (await res.json()) as HealthProbePayload;
      } catch {
        body = null;
      }
      if (generation !== activeGeneration) return;
      const outcome = classifyHealthOutcome(res.status, body);
      set({
        status: outcome.status,
        serverVersion: outcome.serverVersion ?? get().serverVersion,
        checking: false,
      });
    } catch {
      if (generation !== activeGeneration) return;
      set({ status: "server_unreachable", checking: false });
    } finally {
      clearTimeout(timeoutId);
      if (activeController === controller) {
        activeController = null;
      }
    }
  },
}));
