import { useState } from "react";
import {
  useManagerApprovalStore,
  type ManagerApprovalCredentials,
  type ManagerApprovalOutcome,
  type ManagerApprovalRequest,
} from "@/stores/use-manager-approval-store";
import { messageForError } from "./error-messages";
import { isFeatureDisabledError } from "./recovery";
import { playErrorBuzz, playSuccessChirp } from "./sound";
import { ApiError } from "./unwrap";

function formatUuidV7Bytes(bytes: Uint8Array, nowMs: number): string {
  const timestamp = Math.max(0, Math.floor(nowMs));
  const high = Math.floor(timestamp / 0x100000000);
  const low = timestamp >>> 0;

  bytes[0] = (high >>> 8) & 0xff;
  bytes[1] = high & 0xff;
  bytes[2] = (low >>> 24) & 0xff;
  bytes[3] = (low >>> 16) & 0xff;
  bytes[4] = (low >>> 8) & 0xff;
  bytes[5] = low & 0xff;

  // RFC 9562 version 7 & variant 10xx
  bytes[6] = (bytes[6] & 0x0f) | 0x70;
  bytes[8] = (bytes[8] & 0x3f) | 0x80;

  const hex: string[] = [];
  for (let i = 0; i < bytes.length; i += 1) {
    hex.push(bytes[i].toString(16).padStart(2, "0"));
  }
  return `${hex.slice(0, 4).join("")}-${hex.slice(4, 6).join("")}-${hex.slice(6, 8).join("")}-${hex.slice(8, 10).join("")}-${hex.slice(10, 16).join("")}`;
}

export function newRequestId(): string {
  const bytes = new Uint8Array(16);
  if (typeof crypto !== "undefined" && typeof crypto.getRandomValues === "function") {
    crypto.getRandomValues(bytes);
  } else {
    for (let i = 6; i < bytes.length; i += 1) {
      bytes[i] = Math.floor(Math.random() * 256);
    }
  }
  return formatUuidV7Bytes(bytes, Date.now());
}

export function withRequestId<T extends Record<string, unknown>>(
  payload: T,
  requestId?: string
): T & { request_id: string } {
  return {
    ...payload,
    request_id: requestId ?? newRequestId(),
  };
}

export type CommandResult<T> = { ok: true; value: T } | { ok: false; code: string; message: string; error: unknown };

export interface CommandFeedback {
  success: () => void;
  error: () => void;
}

export const defaultCommandFeedback: CommandFeedback = {
  success: () => playSuccessChirp(),
  error: () => playErrorBuzz(),
};

export type ManagerApprovalPrompt = (
  request: ManagerApprovalRequest,
) => Promise<ManagerApprovalOutcome>;

export const MANAGER_APPROVAL_CANCELLED_CODE = "MANAGER_APPROVAL_CANCELLED";
export const MANAGER_APPROVAL_SUPERSEDED_CODE = "MANAGER_APPROVAL_SUPERSEDED";

export interface RunCommandOptions {
  /** Refetch what the command may have changed. */
  invalidate?: () => Promise<unknown>;
  /** "always" (default): after the attempt, worked or not. "success": only after it worked. */
  invalidateOn?: "always" | "success";
  /** Per-code wording that wins over the shared ERROR_MESSAGES. */
  messages?: Record<string, string>;
  /** Injectable sound feedback; defaults to the app chirps. */
  feedback?: CommandFeedback;
}

export interface ApprovedRunCommandOptions extends RunCommandOptions {
  /** Prompt for Manager Approval before sending. */
  approval: ManagerApprovalRequest;
  /** Test/DI seam; defaults to the Manager Approval dialog store. */
  approve?: ManagerApprovalPrompt;
}

export function isApprovalDismissed(result: CommandResult<unknown>): boolean {
  return (
    !result.ok &&
    (result.code === MANAGER_APPROVAL_CANCELLED_CODE ||
      result.code === MANAGER_APPROVAL_SUPERSEDED_CODE)
  );
}

/**
 * One mutation: the success chirp or the error buzz, the result as a value
 * (never a throw), then the caller's refetch. A FEATURE_DISABLED refusal skips
 * that refetch (every read would be refused too, and waiting for those refusals
 * would hold back the message on screen); the recovery seam refreshes the Store
 * Feature switch one notice window later (spec §8.1).
 */
export function runCommand<T>(
  send: () => Promise<T>,
  options?: RunCommandOptions,
): Promise<CommandResult<T>>;
export function runCommand<T>(
  send: (credentials: ManagerApprovalCredentials) => Promise<T>,
  options: ApprovedRunCommandOptions,
): Promise<CommandResult<T>>;
export async function runCommand<T>(
  send: (credentials: ManagerApprovalCredentials) => Promise<T>,
  options: RunCommandOptions & {
    approval?: ManagerApprovalRequest;
    approve?: ManagerApprovalPrompt;
  } = {},
): Promise<CommandResult<T>> {
  const {
    invalidate,
    invalidateOn = "always",
    messages,
    feedback = defaultCommandFeedback,
    approval,
    approve,
  } = options;

  let credentials: ManagerApprovalCredentials | undefined;
  if (approval) {
    let outcome: ManagerApprovalOutcome;
    try {
      const prompt =
        approve ??
        ((request: ManagerApprovalRequest) =>
          useManagerApprovalStore.getState().promptApproval(request));
      outcome = await prompt(approval);
    } catch (error) {
      feedback.error();
      const code = error instanceof ApiError ? error.code : "UNKNOWN";
      return {
        ok: false,
        code,
        message: messages?.[code] ?? messageForError(error),
        error,
      };
    }
    if (outcome.status === "cancelled" || outcome.status === "superseded") {
      return {
        ok: false,
        code:
          outcome.status === "cancelled"
            ? MANAGER_APPROVAL_CANCELLED_CODE
            : MANAGER_APPROVAL_SUPERSEDED_CODE,
        message:
          outcome.status === "cancelled"
            ? "Đã hủy xác thực Quản lý."
            : "Yêu cầu xác thực Quản lý đã được thay thế.",
        error: outcome,
      };
    }
    credentials = outcome.credentials;
  }

  let result: CommandResult<T>;
  let refresh = true;
  try {
    // Callers with no approval pass a zero-argument send; it ignores this value.
    const value = await send(credentials as ManagerApprovalCredentials);
    feedback.success();
    result = { ok: true, value };
  } catch (error) {
    feedback.error();
    if (isFeatureDisabledError(error)) {
      refresh = false;
    }
    const code = error instanceof ApiError ? error.code : "UNKNOWN";
    result = { ok: false, code, message: messages?.[code] ?? messageForError(error), error };
  }
  if (invalidate && refresh && (invalidateOn === "always" || result.ok)) await invalidate();
  return result;
}

export interface RetryableRequestId {
  /** The id for this payload: the last attempt's while the payload is the same, a fresh one otherwise. */
  idFor(payload: unknown): string;
  /** Forget the last attempt, e.g. after the command worked. */
  reset(): void;
}

/**
 * Reuse the last attempt's request_id while the payload is the same, so a retry
 * after a lost response replays on the server instead of recording twice.
 */
export function createRetryableRequestId(mint: () => string = newRequestId): RetryableRequestId {
  let last: { key: string; id: string } | null = null;
  return {
    idFor(payload) {
      const key = JSON.stringify(payload);
      if (last?.key !== key) last = { key, id: mint() };
      return last.id;
    },
    reset() {
      last = null;
    },
  };
}

/** One retry-stable id source per mounted component. */
export function useRetryableRequestId(): RetryableRequestId {
  const [ids] = useState(() => createRetryableRequestId());
  return ids;
}
