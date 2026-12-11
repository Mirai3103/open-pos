import { useState } from "react";
import { messageForError } from "./error-messages";
import { FEATURE_DISABLED_NOTICE_MS, isFeatureDisabledError } from "./feature-disabled";
import { playErrorBuzz, playSuccessChirp } from "./sound";
import { ApiError } from "./unwrap";

export function newRequestId(): string {
  if (typeof crypto !== "undefined" && typeof crypto.randomUUID === "function") {
    return crypto.randomUUID();
  }
  return "xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx".replace(/[xy]/g, (c) => {
    const r = (Math.random() * 16) | 0;
    const v = c === "x" ? r : (r & 0x3) | 0x8;
    return v.toString(16);
  });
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

export type Schedule = (fn: () => void, ms: number) => void;

const scheduleTimeout: Schedule = (fn, ms) => {
  setTimeout(fn, ms);
};

export interface RunCommandOptions {
  /** Refetch what the command may have changed. */
  invalidate?: () => Promise<unknown>;
  /** "always" (default): after the attempt, worked or not. "success": only after it worked. */
  invalidateOn?: "always" | "success";
  /** Per-code wording that wins over the shared ERROR_MESSAGES. */
  messages?: Record<string, string>;
  /** Runs one notice window after a FEATURE_DISABLED refusal, so the screen closes once the refusal has been read. */
  onFeatureDisabled?: () => void;
  schedule?: Schedule;
}

/**
 * One mutation: the success chirp or the error buzz, the result as a value
 * (never a throw), then the caller's refetch. A FEATURE_DISABLED refusal skips
 * that refetch (every read would be refused too, and waiting for those refusals
 * would hold back the message on screen) and schedules onFeatureDisabled one
 * notice window later instead (spec §8.1).
 */
export async function runCommand<T>(send: () => Promise<T>, options: RunCommandOptions = {}): Promise<CommandResult<T>> {
  const { invalidate, invalidateOn = "always", messages, onFeatureDisabled, schedule = scheduleTimeout } = options;
  let result: CommandResult<T>;
  let refresh = true;
  try {
    const value = await send();
    playSuccessChirp();
    result = { ok: true, value };
  } catch (error) {
    playErrorBuzz();
    if (isFeatureDisabledError(error)) {
      refresh = false;
      if (onFeatureDisabled) schedule(onFeatureDisabled, FEATURE_DISABLED_NOTICE_MS);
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
