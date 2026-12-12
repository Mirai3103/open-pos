import { afterAll, describe, expect, it, mock } from "bun:test";
import { ERROR_MESSAGES } from "./error-messages";
import { FEATURE_DISABLED_NOTICE_MS } from "./feature-disabled";
import { ApiError } from "./unwrap";

// Bun's `mock.module` outlives this file (see use-preparation-actions.test.ts):
// capture the real sound module first and delegate to it once this file is done.
const realSound = { ...(await import("@/lib/sound")) };
let isolated = true;
let successChirps = 0;
let errorBuzzes = 0;
afterAll(() => {
  isolated = false;
});
mock.module("@/lib/sound", () => ({
  playSuccessChirp: () => {
    if (!isolated) return realSound.playSuccessChirp();
    successChirps += 1;
  },
  playErrorBuzz: () => {
    if (!isolated) return realSound.playErrorBuzz();
    errorBuzzes += 1;
  },
}));

import { createRetryableRequestId, newRequestId, runCommand, withRequestId } from "./command";

describe("newRequestId", () => {
  it("generates a valid UUID v4 string", () => {
    const id = newRequestId();
    expect(id).toMatch(
      /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i
    );
  });

  it("generates unique IDs across calls", () => {
    const id1 = newRequestId();
    const id2 = newRequestId();
    expect(id1).not.toBe(id2);
  });
});

describe("withRequestId", () => {
  it("attaches a new request_id if none provided", () => {
    const payload = { amount: 1000 };
    const wrapped = withRequestId(payload);
    expect(wrapped.amount).toBe(1000);
    expect(wrapped.request_id).toMatch(
      /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i
    );
  });

  it("reuses provided request_id if specified", () => {
    const fixedId = "11111111-1111-4111-8111-111111111111";
    const payload = { amount: 2000 };
    const wrapped = withRequestId(payload, fixedId);
    expect(wrapped.request_id).toBe(fixedId);
  });
});

describe("runCommand", () => {
  it("returns the value, plays the success chirp and invalidates once", async () => {
    const chirps = successChirps;
    let invalidations = 0;
    const result = await runCommand(() => Promise.resolve("done"), {
      invalidate: () => {
        invalidations += 1;
        return Promise.resolve();
      },
    });
    expect(result).toEqual({ ok: true, value: "done" });
    expect(successChirps).toBe(chirps + 1);
    expect(invalidations).toBe(1);
  });

  it("maps a rejection to its code and message, keeps the original error and plays the buzz", async () => {
    const buzzes = errorBuzzes;
    const error = new ApiError(409, "REQUEST_CONFLICT", "x");
    const result = await runCommand(() => Promise.reject(error));
    expect(result).toMatchObject({ ok: false, code: "REQUEST_CONFLICT", message: ERROR_MESSAGES.REQUEST_CONFLICT });
    expect(result.ok === false && result.error).toBe(error);
    expect(errorBuzzes).toBe(buzzes + 1);
  });

  it("prefers a message override for the code", async () => {
    const result = await runCommand(() => Promise.reject(new ApiError(400, "INVALID_QUANTITY", "x")), {
      messages: { INVALID_QUANTITY: "m" },
    });
    expect(result).toMatchObject({ ok: false, code: "INVALID_QUANTITY", message: "m" });
  });

  it("falls back to the server message for an unmapped code", async () => {
    const result = await runCommand(() => Promise.reject(new ApiError(400, "SOMETHING_NEW", "server words")));
    expect(result).toMatchObject({ ok: false, code: "SOMETHING_NEW", message: "server words" });
  });

  it("reports UNKNOWN and the network message for a non-ApiError rejection", async () => {
    const error = new TypeError("Failed to fetch");
    const result = await runCommand(() => Promise.reject(error));
    expect(result).toMatchObject({ ok: false, code: "UNKNOWN" });
    expect(result.ok === false && result.error).toBe(error);
    expect(result.ok === false && result.message).toBe("Không kết nối được máy chủ. Kiểm tra mạng nội bộ rồi thử lại.");
  });

  it("invalidates after a rejection by default", async () => {
    let invalidations = 0;
    await runCommand(() => Promise.reject(new ApiError(409, "CONFLICT", "x")), {
      invalidate: () => {
        invalidations += 1;
        return Promise.resolve();
      },
    });
    expect(invalidations).toBe(1);
  });

  it("does not invalidate a rejection when invalidateOn is success", async () => {
    let invalidations = 0;
    const invalidate = () => {
      invalidations += 1;
      return Promise.resolve();
    };
    await runCommand(() => Promise.reject(new ApiError(409, "CONFLICT", "x")), { invalidate, invalidateOn: "success" });
    expect(invalidations).toBe(0);
    await runCommand(() => Promise.resolve(1), { invalidate, invalidateOn: "success" });
    expect(invalidations).toBe(1);
  });

  it("skips the invalidate on FEATURE_DISABLED and schedules one notice-window callback", async () => {
    let invalidations = 0;
    let disabled = 0;
    const scheduled: { fn: () => void; ms: number }[] = [];
    const result = await runCommand(() => Promise.reject(new ApiError(403, "FEATURE_DISABLED", "off")), {
      invalidate: () => {
        invalidations += 1;
        return Promise.resolve();
      },
      onFeatureDisabled: () => {
        disabled += 1;
      },
      schedule: (fn, ms) => void scheduled.push({ fn, ms }),
    });
    expect(result).toMatchObject({ ok: false, code: "FEATURE_DISABLED", message: ERROR_MESSAGES.FEATURE_DISABLED });
    expect(invalidations).toBe(0);
    expect(scheduled.map((s) => s.ms)).toEqual([FEATURE_DISABLED_NOTICE_MS]);
    expect(disabled).toBe(0);
    scheduled[0]!.fn();
    expect(disabled).toBe(1);
  });
});

describe("createRetryableRequestId", () => {
  const counter = () => {
    let n = 0;
    return () => `id-${(n += 1)}`;
  };

  it("returns the same id for the same payload", () => {
    const ids = createRetryableRequestId(counter());
    expect(ids.idFor({ a: 1 })).toBe("id-1");
    expect(ids.idFor({ a: 1 })).toBe("id-1");
  });

  it("returns a new id when the payload changed", () => {
    const ids = createRetryableRequestId(counter());
    expect(ids.idFor({ a: 1 })).toBe("id-1");
    expect(ids.idFor({ a: 2 })).toBe("id-2");
  });

  it("returns a new id for the same payload after reset", () => {
    const ids = createRetryableRequestId(counter());
    expect(ids.idFor({ a: 1 })).toBe("id-1");
    ids.reset();
    expect(ids.idFor({ a: 1 })).toBe("id-2");
  });

  it("mints a real request id by default", () => {
    expect(createRetryableRequestId().idFor({})).toMatch(/^[0-9a-f]{8}-[0-9a-f]{4}-4/i);
  });
});
