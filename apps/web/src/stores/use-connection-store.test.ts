import { afterEach, describe, expect, it } from "bun:test";
import {
  classifyHealthOutcome,
  shouldReportNetworkDisruption,
  useConnectionStore,
} from "./use-connection-store";

const originalFetch = globalThis.fetch;

afterEach(() => {
  globalThis.fetch = originalFetch;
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

  it("markBrowserOffline marks status as server_unreachable", () => {
    useConnectionStore.setState({ status: "connected", serverVersion: "v1.2.0", checking: false });
    useConnectionStore.getState().markBrowserOffline();
    expect(useConnectionStore.getState().status).toBe("server_unreachable");
  });
});
