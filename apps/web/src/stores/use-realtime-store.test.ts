import { afterEach, beforeEach, describe, expect, it } from "bun:test";
import { createElement } from "react";
import { renderToString } from "react-dom/server";
import { signalInterval, useRealtimeStore, useSignalPollInterval } from "./use-realtime-store";

describe("useRealtimeStore", () => {
  beforeEach(() => useRealtimeStore.setState(useRealtimeStore.getInitialState()));

  it("starts unhealthy and records the latest health", () => {
    expect(useRealtimeStore.getState().healthy).toBe(false);
    useRealtimeStore.getState().setHealthy(true);
    expect(useRealtimeStore.getState().healthy).toBe(true);
  });
});

describe("signalInterval", () => {
  it("slows a fast poll to 30 s while signals are healthy", () => {
    expect(signalInterval(true, 5_000)).toBe(30_000);
    expect(signalInterval(false, 5_000)).toBe(5_000);
  });

  it("gives a query with no fast poll a 30 s poll either way", () => {
    expect(signalInterval(true, false)).toBe(30_000);
    expect(signalInterval(false, false)).toBe(30_000);
  });
});

describe("useSignalPollInterval", () => {
  // Zustand 5 passes getInitialState as the server snapshot to
  // useSyncExternalStore, so renderToString reads the initial snapshot.
  const initialState = useRealtimeStore.getInitialState();
  const originalInitialState = { ...initialState };

  afterEach(() => {
    Object.assign(initialState, originalInitialState);
    useRealtimeStore.setState({ healthy: originalInitialState.healthy });
  });

  function setHealth(healthy: boolean) {
    Object.assign(initialState, { healthy });
    useRealtimeStore.setState({ healthy });
  }

  function renderedInterval(fastMs: number | false): number {
    function Probe() {
      return String(useSignalPollInterval(fastMs));
    }
    return Number(renderToString(createElement(Probe)));
  }

  it("slows a fast poll to 30 s while signals are healthy", () => {
    setHealth(false);
    expect(renderedInterval(5_000)).toBe(5_000);
    setHealth(true);
    expect(renderedInterval(5_000)).toBe(30_000);
  });

  it("gives a query with no fast poll a 30 s poll either way", () => {
    setHealth(false);
    expect(renderedInterval(false)).toBe(30_000);
    setHealth(true);
    expect(renderedInterval(false)).toBe(30_000);
  });
});
