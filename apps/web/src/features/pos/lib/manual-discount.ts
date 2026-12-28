import type {
  SalesCheckResponse,
  SalesManualDiscountResponse,
  SalesServiceSessionResponse,
} from "@/api/generated/models";
import { formatVND } from "@/lib/utils";
import { listLiveChecks } from "./phase";

export type ManualDiscountKind = "PERCENT" | "FIXED";
export type ManualDiscountScope = "ITEM" | "BILL";

export const MAX_MANUAL_DISCOUNT_REASON_LENGTH = 200;

export type ManualDiscountValidationResult =
  | { ok: true; value: number; reason: string }
  | { ok: false; error: string };

/**
 * Validates manual discount inputs matching the server's rules:
 * - kind `PERCENT`: integer 1–100
 * - kind `FIXED`: positive whole VND integer
 * - reason: required, trimmed, 1–200 Unicode code points
 */
export function validateManualDiscount(
  kind: ManualDiscountKind,
  rawValue: string,
  reason: string,
): ManualDiscountValidationResult {
  const trimmedReason = reason.trim();
  if (trimmedReason.length === 0) {
    return { ok: false, error: "Vui lòng nhập lý do giảm giá." };
  }
  if (Array.from(trimmedReason).length > MAX_MANUAL_DISCOUNT_REASON_LENGTH) {
    return { ok: false, error: "Lý do giảm giá tối đa 200 ký tự." };
  }

  const trimmedValue = rawValue.trim();
  if (trimmedValue.length === 0) {
    return { ok: false, error: "Vui lòng nhập giá trị giảm giá." };
  }
  if (!/^\d+$/.test(trimmedValue)) {
    return {
      ok: false,
      error:
        kind === "PERCENT"
          ? "Phần trăm giảm giá phải là số nguyên từ 1 đến 100."
          : "Số tiền giảm giá phải là số nguyên dương (VNĐ).",
    };
  }

  const value = Number(trimmedValue);
  if (!Number.isSafeInteger(value) || value <= 0) {
    return {
      ok: false,
      error:
        kind === "PERCENT"
          ? "Phần trăm giảm giá phải từ 1 đến 100."
          : "Số tiền giảm giá phải lớn hơn 0.",
    };
  }
  if (kind === "PERCENT" && value > 100) {
    return { ok: false, error: "Phần trăm giảm giá phải từ 1 đến 100." };
  }

  return { ok: true, value, reason: trimmedReason };
}

/** Short display label for a manual discount setting (e.g. `20%` or `15.000 ₫`). */
export function formatManualDiscountSummary(
  discount: SalesManualDiscountResponse | null | undefined,
): string {
  if (!discount || typeof discount.value !== "number") return "";
  if (discount.kind === "PERCENT") return `${discount.value}%`;
  return formatVND(discount.value);
}

/**
 * True once a Check's discounts can no longer be edited: locked by the server,
 * non-OPEN state, effective money received, or any payment record (a void never
 * unlocks).
 */
export function isCheckDiscountsLocked(
  check: SalesCheckResponse | null | undefined,
): boolean {
  if (!check) return true;
  if (check.state !== "OPEN") return true;
  if (check.discounts_locked) return true;
  if ((check.effective_received_vnd ?? 0) > 0) return true;
  if ((check.payments?.length ?? 0) > 0) return true;
  return false;
}

/**
 * Finds the latest OPEN Check that a `CURRENT_UNPAID` draft commits onto,
 * matching the server's `LockCurrentOpenCheck` ordering (`created_at DESC`).
 */
export function latestOpenCheck(
  session: SalesServiceSessionResponse | null | undefined,
): SalesCheckResponse | null {
  const open = listLiveChecks(session).filter((check) => check.state === "OPEN");
  if (open.length === 0) return null;
  return open.reduce((latest, candidate) => {
    const latestAt = latest.created_at ?? "";
    const candidateAt = candidate.created_at ?? "";
    if (candidateAt !== "" && latestAt !== "" && candidateAt >= latestAt) {
      return candidate;
    }
    if (latestAt === "" && candidateAt !== "") return candidate;
    return latestAt === "" && candidateAt === "" ? candidate : latest;
  });
}

export type BillDiscountTarget =
  | { kind: "CHECK"; checkId: string; current: SalesManualDiscountResponse | null }
  | { kind: "DRAFT"; sessionId: string; current: SalesManualDiscountResponse | null }
  | { kind: "LOCKED" }
  | { kind: "NONE" };

/**
 * Decides which resource the POS bill discount control targets:
 * - An editable draft with NO open target Check edits the draft bill discount.
 * - An editable draft targeting an open Check (or a session with an open Check
 *   and no editable draft) edits that Check, or is LOCKED if it has a payment.
 */
export function resolveBillDiscountTarget(
  session: SalesServiceSessionResponse | null | undefined,
): BillDiscountTarget {
  if (!session?.id) return { kind: "NONE" };
  const draft = session.draft;
  const hasEditableDraft = draft?.state === "EDITABLE";
  const targetsExistingCheck =
    !hasEditableDraft || (draft?.check_target ?? "CURRENT_UNPAID") === "CURRENT_UNPAID";

  if (targetsExistingCheck) {
    const targetCheck = latestOpenCheck(session);
    if (targetCheck?.id) {
      if (isCheckDiscountsLocked(targetCheck)) return { kind: "LOCKED" };
      return {
        kind: "CHECK",
        checkId: targetCheck.id,
        current: targetCheck.manual_discount ?? null,
      };
    }
  }

  if (hasEditableDraft) {
    return {
      kind: "DRAFT",
      sessionId: session.id,
      current: draft?.manual_discount ?? null,
    };
  }

  return { kind: "NONE" };
}

/**
 * The Check a line discount would bring to zero, among those holding the item:
 * only one with nothing else on it can get there.
 */
export function zeroConfirmCheckForItem(
  session: SalesServiceSessionResponse | null | undefined,
  committedItemId: string,
): SalesCheckResponse | null {
  const holding = listLiveChecks(session).filter((check) =>
    (check.allocations ?? []).some((a) => a.committed_item_id === committedItemId),
  );
  const alone = holding.find((check) =>
    (check.allocations ?? []).every((a) => a.withdrawn || a.committed_item_id === committedItemId),
  );
  return alone ?? holding[0] ?? null;
}

/**
 * Server-derived discount amount shown in the zero-check confirmation dialog.
 * Never computes prices from catalog data.
 */
export function zeroConfirmDiscountAmountVnd(
  session: SalesServiceSessionResponse | null | undefined,
  targetCheck?: SalesCheckResponse | null,
): number {
  if (targetCheck) {
    if (targetCheck.charge_vnd != null) {
      return Math.max(0, targetCheck.charge_vnd + (targetCheck.discount_vnd ?? 0));
    }
    return targetCheck.base_charge_vnd ?? targetCheck.discount_vnd ?? 0;
  }
  const estimate = session?.draft?.estimate;
  if (estimate && typeof estimate.draft_subtotal_vnd === "number") {
    const added = estimate.added_charge_vnd ?? 0;
    return Math.max(0, estimate.draft_subtotal_vnd - added);
  }
  return 0;
}

/**
 * The bill discount still held by the unsent items while the bill control points
 * at a Check (typically after a table merge). Commit may refuse it, so the
 * cashier needs its own way to remove it.
 */
export function strandedDraftDiscount(
  session: SalesServiceSessionResponse | null | undefined,
): SalesManualDiscountResponse | null {
  if (session?.draft?.state !== "EDITABLE") return null;
  const target = resolveBillDiscountTarget(session);
  if (target.kind !== "CHECK" && target.kind !== "LOCKED") return null;
  return session.draft.manual_discount ?? null;
}
