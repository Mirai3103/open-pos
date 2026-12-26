import { afterEach, beforeEach, describe, expect, it, mock } from "bun:test";
import { CanceledError } from "axios";
import { axiosInstance, toApiError, toApiErrorAsync } from "./api-client";
import { ApiError } from "./unwrap";
import { useConnectionStore } from "@/stores/use-connection-store";

describe("toApiError", () => {
  it("carries the status and the server code", () => {
    const err = toApiError({
      isAxiosError: true,
      response: {
        status: 403,
        data: { success: false, error: { code: "FORBIDDEN", message: "phiên đang bị khóa" } },
      },
    });
    expect(err).toBeInstanceOf(ApiError);
    expect(err.status).toBe(403);
    expect(err.code).toBe("FORBIDDEN");
    expect(err.message).toBe("phiên đang bị khóa");
  });

  it("represents a transport failure with status 0", () => {
    const err = toApiError({ isAxiosError: true, message: "Network Error" });
    expect(err.status).toBe(0);
    expect(err.code).toBe("NETWORK_ERROR");
  });

  it("passes an ApiError through unchanged", () => {
    const original = new ApiError(429, "TOO_MANY_REQUESTS", "chờ chút");
    expect(toApiError(original)).toBe(original);
  });

  it("parses JSON error envelopes returned inside a Blob (e.g. failed xlsx export)", async () => {
    const blob = new Blob(
      [JSON.stringify({ success: false, error: { code: "FEATURE_DISABLED", message: "inventory off" } })],
      { type: "application/json" },
    );
    const err = await toApiErrorAsync({
      isAxiosError: true,
      response: { status: 403, data: blob },
    });
    expect(err).toBeInstanceOf(ApiError);
    expect(err.status).toBe(403);
    expect(err.code).toBe("FEATURE_DISABLED");
    expect(err.message).toBe("inventory off");
  });
});

describe("connection health probe", () => {
  const original = useConnectionStore.getState().probeHealth;
  const probeHealth = mock(async () => {});

  beforeEach(() => {
    probeHealth.mockClear();
    useConnectionStore.setState({ probeHealth });
  });
  afterEach(() => useConnectionStore.setState({ probeHealth: original }));

  it("is not triggered by a request the client aborted", async () => {
    const controller = new AbortController();
    const request = axiosInstance.get("/changes", {
      signal: controller.signal,
      adapter: (config) =>
        new Promise((_resolve, reject) => {
          config.signal?.addEventListener?.("abort", () => reject(new CanceledError()));
          controller.abort();
        }),
    });

    await expect(request).rejects.toBeDefined();
    expect(probeHealth).not.toHaveBeenCalled();
  });

  it("is triggered by a network failure", async () => {
    const request = axiosInstance.get("/changes", {
      adapter: () => Promise.reject(new Error("Network Error")),
    });

    await expect(request).rejects.toMatchObject({ status: 0 });
    expect(probeHealth).toHaveBeenCalledTimes(1);
  });
});
