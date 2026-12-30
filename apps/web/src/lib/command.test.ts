import { describe, expect, it } from "bun:test";
import { ERROR_MESSAGES } from "./error-messages";
import { ApiError } from "./unwrap";
import {
  createRetryableRequestId,
  isApprovalDismissed,
  MANAGER_APPROVAL_CANCELLED_CODE,
  MANAGER_APPROVAL_SUPERSEDED_CODE,
  newRequestId,
  runCommand,
  withRequestId,
  type CommandFeedback,
} from "./command";
import type {
  ManagerApprovalCredentials,
  ManagerApprovalRequest,
} from "@/stores/use-manager-approval-store";

function feedbackRecorder(): {
  counts: { success: number; error: number };
  feedback: CommandFeedback;
} {
  const counts = { success: 0, error: 0 };
  return {
    counts,
    feedback: {
      success: () => {
        counts.success += 1;
      },
      error: () => {
        counts.error += 1;
      },
    },
  };
}

describe("newRequestId", () => {
  it("generates a valid UUID v7 string", () => {
    const id = newRequestId();
    expect(id).toMatch(
      /^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i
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
      /^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i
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
    const { counts, feedback } = feedbackRecorder();
    let invalidations = 0;
    const result = await runCommand(() => Promise.resolve("done"), {
      feedback,
      invalidate: () => {
        invalidations += 1;
        return Promise.resolve();
      },
    });
    expect(result).toEqual({ ok: true, value: "done" });
    expect(counts).toEqual({ success: 1, error: 0 });
    expect(invalidations).toBe(1);
  });

  it("maps a rejection to its code and message, keeps the original error and plays the buzz", async () => {
    const { counts, feedback } = feedbackRecorder();
    const error = new ApiError(409, "REQUEST_CONFLICT", "x");
    const result = await runCommand(() => Promise.reject(error), { feedback });
    expect(result).toMatchObject({ ok: false, code: "REQUEST_CONFLICT", message: ERROR_MESSAGES.REQUEST_CONFLICT });
    expect(result.ok === false && result.error).toBe(error);
    expect(counts).toEqual({ success: 0, error: 1 });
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

  it("skips the invalidate on FEATURE_DISABLED", async () => {
    let invalidations = 0;
    const result = await runCommand(() => Promise.reject(new ApiError(403, "FEATURE_DISABLED", "off")), {
      invalidate: () => {
        invalidations += 1;
        return Promise.resolve();
      },
    });
    expect(result).toMatchObject({ ok: false, code: "FEATURE_DISABLED", message: ERROR_MESSAGES.FEATURE_DISABLED });
    expect(invalidations).toBe(0);
  });

  it("returns a dismissal without sending, feedback, or invalidation when Manager Approval is cancelled", async () => {
    const { counts, feedback } = feedbackRecorder();
    let sent = 0;
    let invalidations = 0;
    const result = await runCommand(
      async () => {
        sent += 1;
        return "done";
      },
      {
        approval: { title: "Duyệt", description: "Thao tác cần duyệt" },
        approve: async () => ({ status: "cancelled" }),
        feedback,
        invalidate: async () => {
          invalidations += 1;
        },
      },
    );

    expect(result).toMatchObject({ ok: false, code: MANAGER_APPROVAL_CANCELLED_CODE });
    expect(isApprovalDismissed(result)).toBe(true);
    expect(sent).toBe(0);
    expect(counts).toEqual({ success: 0, error: 0 });
    expect(invalidations).toBe(0);
  });

  it("returns a superseded dismissal without sending or feedback", async () => {
    const { counts, feedback } = feedbackRecorder();
    let sent = 0;
    const result = await runCommand(
      async () => {
        sent += 1;
        return "done";
      },
      {
        approval: { title: "Duyệt", description: "Thao tác cần duyệt" },
        approve: async () => ({ status: "superseded" }),
        feedback,
      },
    );

    expect(result).toMatchObject({ ok: false, code: MANAGER_APPROVAL_SUPERSEDED_CODE });
    expect(isApprovalDismissed(result)).toBe(true);
    expect(sent).toBe(0);
    expect(counts).toEqual({ success: 0, error: 0 });
  });

  it("passes approved credentials to send and runs feedback and invalidation", async () => {
    const { counts, feedback } = feedbackRecorder();
    const approval: ManagerApprovalRequest = { title: "Duyệt", description: "Thao tác cần duyệt" };
    const credentials: ManagerApprovalCredentials = {
      approverLoginCode: "MGR01",
      managerPin: "1234",
    };
    const seenRequests: ManagerApprovalRequest[] = [];
    const seenCredentials: ManagerApprovalCredentials[] = [];
    let invalidations = 0;

    const result = await runCommand(
      async (given) => {
        seenCredentials.push(given);
        return "done";
      },
      {
        approval,
        approve: async (request) => {
          seenRequests.push(request);
          return { status: "approved", credentials };
        },
        feedback,
        invalidate: async () => {
          invalidations += 1;
        },
      },
    );

    expect(seenRequests).toEqual([approval]);
    expect(seenCredentials).toEqual([credentials]);
    expect(result).toEqual({ ok: true, value: "done" });
    expect(isApprovalDismissed(result)).toBe(false);
    expect(counts).toEqual({ success: 1, error: 0 });
    expect(invalidations).toBe(1);
  });

  it("maps an approval adapter rejection to a failure result without throwing", async () => {
    const { counts, feedback } = feedbackRecorder();
    const error = new Error("dialog failed");
    let sent = 0;
    const result = await runCommand(
      async () => {
        sent += 1;
        return "done";
      },
      {
        approval: { title: "Duyệt", description: "Thao tác cần duyệt" },
        approve: async () => {
          throw error;
        },
        feedback,
      },
    );

    expect(result).toMatchObject({ ok: false, code: "UNKNOWN", error });
    expect(result.ok === false && result.error).toBe(error);
    expect(isApprovalDismissed(result)).toBe(false);
    expect(sent).toBe(0);
    expect(counts).toEqual({ success: 0, error: 1 });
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
    expect(createRetryableRequestId().idFor({})).toMatch(/^[0-9a-f]{8}-[0-9a-f]{4}-7/i);
  });
});
