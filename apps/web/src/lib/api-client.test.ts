import { describe, expect, it, mock } from "bun:test";
import { CanceledError } from "axios";
import {
  axiosInstance,
  setTransportFailureHandler,
  toApiError,
  toApiErrorAsync,
  type TransportFailure,
} from "./api-client";
import { ApiError } from "./unwrap";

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

const axiosFailure = (status: number, code: string, message: string) => ({
  isAxiosError: true,
  config: { url: "/changes" },
  response: { status, data: { success: false, error: { code, message } } },
});

describe("transport failure handler", () => {
  it("hands the normalized ApiError and url to the handler and waits for it before rejecting", async () => {
    const seen: TransportFailure[] = [];
    const called = Promise.withResolvers<void>();
    const gate = Promise.withResolvers<void>();
    const restore = setTransportFailureHandler(async (failure) => {
      seen.push(failure);
      called.resolve();
      await gate.promise;
    });

    try {
      const request = axiosInstance.get("/changes", {
        adapter: () => Promise.reject(axiosFailure(403, "FORBIDDEN", "no")),
      });
      await called.promise;
      let settled = false;
      void request.then(
        () => {
          settled = true;
        },
        () => {
          settled = true;
        },
      );
      await Promise.resolve();
      expect(settled).toBe(false);
      gate.resolve();
      await expect(request).rejects.toMatchObject({ status: 403, code: "FORBIDDEN" });
      expect(seen).toHaveLength(1);
      expect(seen[0]?.error).toBeInstanceOf(ApiError);
      expect(seen[0]?.url).toBe("/changes");
    } finally {
      restore();
    }
  });

  it("is not called by a request the client aborted", async () => {
    const handler = mock(async () => {});
    const restore = setTransportFailureHandler(handler);
    try {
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
      expect(handler).not.toHaveBeenCalled();
    } finally {
      restore();
    }
  });

  it("never masks the request error when recovery throws", async () => {
    const restore = setTransportFailureHandler(() => {
      throw new Error("recovery failed");
    });
    try {
      const request = axiosInstance.get("/changes", {
        adapter: () => Promise.reject(axiosFailure(500, "INTERNAL_ERROR", "boom")),
      });
      await expect(request).rejects.toMatchObject({ status: 500, code: "INTERNAL_ERROR" });
    } finally {
      restore();
    }
  });
});
