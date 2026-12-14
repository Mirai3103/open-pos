import { afterEach, describe, expect, it } from "bun:test";
import {
  classifyHealthOutcome,
  shouldReportNetworkDisruption,
  useConnectionStore,
} from "./use-connection-store";

const originalFetch = globalThis.fetch;

afterEach(() => {
  globalThis.fetch = originalFetch;
  useConnectionStore.getState().resetForServerChange();
  useConnectionStore.setState({
    status: "connected",
    serverVersion: null,
    checking: false,
  });
});

describe("classifyHealthOutcome", () => {
  it("returns connected when status is healthy", () => {
    expect(classifyHealthOutcome(200, { status: "healthy", database: "up", version: "v1.0.0" })).toEqual({
      status: "connected",
      serverVersion: "v1.0.0",
    });
  });

  it("returns database_down when health reports database down", () => {
    expect(classifyHealthOutcome(503, { status: "unhealthy", database: "down", version: "v1.0.0" })).toEqual({
      status: "database_down",
      serverVersion: "v1.0.0",
    });
  });

  it("returns server_unreachable on network failure or unknown body", () => {
    expect(classifyHealthOutcome(0, null)).toEqual({
      status: "server_unreachable",
      serverVersion: null,
    });
    expect(classifyHealthOutcome(502, { error: "server_unreachable" })).toEqual({
      status: "server_unreachable",
      serverVersion: null,
    });
  });
});

describe("shouldReportNetworkDisruption", () => {
  it("flags status 0, 502, 503 only", () => {
    expect(shouldReportNetworkDisruption(0)).toBe(true);
    expect(shouldReportNetworkDisruption(502)).toBe(true);
    expect(shouldReportNetworkDisruption(503)).toBe(true);
    expect(shouldReportNetworkDisruption(401)).toBe(false);
    expect(shouldReportNetworkDisruption(409)).toBe(false);
    expect(shouldReportNetworkDisruption(500)).toBe(false);
  });
});

describe("useConnectionStore", () => {
  it("probes /health, deduplicates concurrent calls, and tracks status transitions", async () => {
    let fetchCount = 0;
    let resolveFetch: ((value: Response) => void) | null = null;
    globalThis.fetch = (() => {
      fetchCount += 1;
      return new Promise<Response>((resolve) => {
        resolveFetch = resolve;
      });
    }) as unknown as typeof fetch;

    const first = useConnectionStore.getState().probeHealth();
    const second = useConnectionStore.getState().probeHealth();
    expect(fetchCount).toBe(1);
    expect(useConnectionStore.getState().checking).toBe(true);

    resolveFetch!(
      new Response(
        JSON.stringify({ status: "healthy", database: "up", version: "v1.2.0" }),
        { status: 200, headers: { "Content-Type": "application/json" } },
      ),
    );
    await Promise.all([first, second]);

    expect(useConnectionStore.getState().status).toBe("connected");
    expect(useConnectionStore.getState().serverVersion).toBe("v1.2.0");
    expect(useConnectionStore.getState().checking).toBe(false);

    // Next probe returns 503 database down without version -> preserves last known serverVersion
    globalThis.fetch = (async () =>
      new Response(JSON.stringify({ status: "unhealthy", database: "down" }), {
        status: 503,
        headers: { "Content-Type": "application/json" },
      })) as unknown as typeof fetch;

    await useConnectionStore.getState().probeHealth();
    expect(useConnectionStore.getState().status).toBe("database_down");
    expect(useConnectionStore.getState().serverVersion).toBe("v1.2.0");
    expect(useConnectionStore.getState().checking).toBe(false);

    // Network failure -> server_unreachable, checking resets
    globalThis.fetch = (async () => {
      throw new Error("Failed to fetch");
    }) as unknown as typeof fetch;

    await useConnectionStore.getState().probeHealth();
    expect(useConnectionStore.getState().status).toBe("server_unreachable");
    expect(useConnectionStore.getState().serverVersion).toBe("v1.2.0");
    expect(useConnectionStore.getState().checking).toBe(false);
  });

  it("aborts a stalled probe on timeout and transitions to server_unreachable with checking false", async () => {
    let capturedSignal: AbortSignal | undefined;
    globalThis.fetch = ((_input: RequestInfo | URL, init?: RequestInit) => {
      capturedSignal = init?.signal;
      return new Promise<Response>((_resolve, reject) => {
        init?.signal?.addEventListener("abort", () => {
          reject(new DOMException("The operation was aborted.", "AbortError"));
        });
      });
    }) as unknown as typeof fetch;

    await useConnectionStore.getState().probeHealth({ timeoutMs: 15 });

    expect(capturedSignal?.aborted).toBe(true);
    expect(useConnectionStore.getState().status).toBe("server_unreachable");
    expect(useConnectionStore.getState().checking).toBe(false);
  });

  it("supersedes an in-flight probe and clears stale serverVersion on resetForServerChange / forced re-probe", async () => {
    useConnectionStore.setState({ status: "server_unreachable", serverVersion: "v1.0.0", checking: false });

    const signals: AbortSignal[] = [];
    let resolveFirst: ((value: Response) => void) | null = null;
    let resolveSecond: ((value: Response) => void) | null = null;
    let callIndex = 0;

    globalThis.fetch = ((_input: RequestInfo | URL, init?: RequestInit) => {
      callIndex += 1;
      if (init?.signal) signals.push(init.signal);
      if (callIndex === 1) {
        return new Promise<Response>((resolve) => {
          resolveFirst = resolve;
        });
      }
      return new Promise<Response>((resolve) => {
        resolveSecond = resolve;
      });
    }) as unknown as typeof fetch;

    // Start first probe against old server
    const firstProbe = useConnectionStore.getState().probeHealth();
    expect(useConnectionStore.getState().checking).toBe(true);
    expect(signals[0]?.aborted).toBe(false);

    // Server URL changes: abort old probe, clear stale serverVersion, and force a fresh probe
    useConnectionStore.getState().resetForServerChange();
    expect(signals[0]?.aborted).toBe(true);
    expect(useConnectionStore.getState().serverVersion).toBeNull();
    expect(useConnectionStore.getState().checking).toBe(false);

    const secondProbe = useConnectionStore.getState().probeHealth({ force: true });
    expect(useConnectionStore.getState().checking).toBe(true);

    // Even if the first probe resolves late with old server data, it must be ignored
    resolveFirst!(
      new Response(JSON.stringify({ status: "unhealthy", database: "down", version: "v1.0.0" }), {
        status: 503,
        headers: { "Content-Type": "application/json" },
      }),
    );
    await firstProbe;
    expect(useConnectionStore.getState().checking).toBe(true);
    expect(useConnectionStore.getState().serverVersion).toBeNull();

    // Second probe resolves from the new server
    resolveSecond!(
      new Response(JSON.stringify({ status: "healthy", database: "up", version: "v2.0.0" }), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      }),
    );
    await secondProbe;

    expect(useConnectionStore.getState().status).toBe("connected");
    expect(useConnectionStore.getState().serverVersion).toBe("v2.0.0");
    expect(useConnectionStore.getState().checking).toBe(false);
  });

  it("markBrowserOffline marks status as server_unreachable", () => {
    useConnectionStore.setState({ status: "connected", serverVersion: "v1.2.0", checking: false });
    useConnectionStore.getState().markBrowserOffline();
    expect(useConnectionStore.getState().status).toBe("server_unreachable");
    expect(useConnectionStore.getState().checking).toBe(false);
  });
});
