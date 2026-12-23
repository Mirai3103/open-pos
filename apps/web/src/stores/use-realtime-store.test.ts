import { beforeEach, describe, expect, it } from "bun:test";
import { signalInterval, useRealtimeStore } from "./use-realtime-store";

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
