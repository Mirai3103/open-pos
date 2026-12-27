import type {
  SalesCheckResponse,
  SalesPreparationUnitResponse,
  SalesServiceSessionResponse,
} from "@/api/generated/models";
import { formatVND } from "@/lib/utils";
import { ApiError } from "@/lib/unwrap";
import { isDineIn, sessionName } from "./dine-in";
import { hasUnsubmittedWork, listLiveChecks } from "./phase";

type MaybeSession = SalesServiceSessionResponse | null | undefined;

const SESSION_ACTIVE = "ACTIVE";
const SESSION_CLOSED = "CLOSED";
const SESSION_MERGED = "MERGED";
const CHECK_OPEN = "OPEN";

/** Which cancel button a screen shows, and so which command it runs. */
export type CancelAction = "abandon-takeaway" | "clear-draft" | "abandon-table" | null;

export type CancelSurface = "draft" | "check" | "dine-in-panel";

/**
 * Whether Abandon Checkout would be accepted: an ACTIVE Session with no Order
 * that holds no money. Mirrors the server's rule in lockAbandonableSession
 * (internal/sales/checkout_recovery.go), which reads every Check of the
 * Session: valid Payments equal completed Refunds, and no Refund is pending.
 *
 * `total_applied_vnd` is the gross, immutable sum of original Payments
 * (projection.go), so a fully refunded takeaway still shows it. The net
 * `effective_received_vnd` is valid receipt less completed Refunds
 * (financials.go), so zero means "Payments equal completed Refunds". A
 * Refund with no completion is the server's pending count; `pending_refund_vnd`
 * is the separate over-receipt owed back. All Checks count, not only live
 * ones, because the server's money read does.
 */
export function canAbandon(session: MaybeSession): boolean {
  if (!session || session.state !== SESSION_ACTIVE) return false;
  if ((session.orders?.length ?? 0) > 0) return false;

  return (session.checks ?? []).every(
    (check) =>
      (check.effective_received_vnd ?? 0) === 0 &&
      (check.pending_refund_vnd ?? 0) === 0 &&
      (check.refunds ?? []).every((refund) => Boolean(refund.completion)),
  );
}

/** Why a takeaway that holds money keeps Hủy đơn disabled (spec §5). */
export const REFUND_FIRST_HINT = "Hoàn tiền cho khách trước khi hủy đơn";

/**
 * A live takeaway that holds money but has no Order: Hủy đơn would end it,
 * Abandon refuses, so the button stays visible but disabled until the money
 * is refunded.
 */
export function holdsMoneyWithoutOrder(session: MaybeSession): boolean {
  if (!session || session.state !== SESSION_ACTIVE || isDineIn(session)) return false;
  return (session.orders?.length ?? 0) === 0 && !canAbandon(session);
}

/** The editable draft holds something Hủy đơn would remove. */
function hasDraftItems(session: SalesServiceSessionResponse): boolean {
  return session.draft?.state === "EDITABLE" && (session.draft.items?.length ?? 0) > 0;
}

/** Spec §5: one row per screen. Anything not listed shows no cancel button. */
export function cancelActionFor(session: MaybeSession, surface: CancelSurface): CancelAction {
  if (!session) return null;
  const dineIn = isDineIn(session);

  switch (surface) {
    case "draft":
      if (!dineIn) return canAbandon(session) ? "abandon-takeaway" : null;
      return hasDraftItems(session) ? "clear-draft" : null;
    case "check":
      return !dineIn && canAbandon(session) ? "abandon-takeaway" : null;
    case "dine-in-panel":
      return dineIn && canAbandon(session) ? "abandon-table" : null;
  }
}

/**
 * A committed round that never reached the bar, after Submit failed, on a
 * Session that already has an Order: the only case Withdraw Round serves.
 */
export function canWithdrawRound(session: MaybeSession, sendError: string | null): boolean {
  if (!session || !isDineIn(session) || sendError === null) return false;
  return (session.orders?.length ?? 0) > 0 && hasUnsubmittedWork(session);
}

/**
 * Returns active `QUEUED` preparation units that can safely be cancelled from POS
 * without creating an unhandled pending refund (`PENDING_REFUND_FOR_CLOSURE`).
 *
 * Until the web app exposes a refund workflow, any unit belonging to a live Check
 * that already received payment (`effective_received_vnd > 0` or `pending_refund_vnd > 0`)
 * is excluded. When a unit cannot be mapped to a specific Check, falls back to
 * requiring every live Check of the Session to hold no money.
 */
export function selectCancellableQueuedUnits(
  session: MaybeSession,
): SalesPreparationUnitResponse[] {
  if (!session || session.state !== SESSION_ACTIVE) return [];
  const queuedUnits = (session.preparation_units ?? []).filter(
    (unit) => Boolean(unit.id) && unit.state === "QUEUED",
  );
  if (queuedUnits.length === 0) return [];

  const liveChecks = listLiveChecks(session);
  const checkHoldsMoney = (check: SalesCheckResponse): boolean =>
    (check.effective_received_vnd ?? 0) > 0 || (check.pending_refund_vnd ?? 0) > 0;
  const anyLiveCheckHoldsMoney = liveChecks.some(checkHoldsMoney);

  const committedItemByOrderItem = new Map<string, string>();
  for (const order of session.orders ?? []) {
    for (const item of order.items ?? []) {
      if (item.id && item.committed_item_id) {
        committedItemByOrderItem.set(item.id, item.committed_item_id);
      }
    }
  }

  const checksByCommittedItem = new Map<string, SalesCheckResponse[]>();
  for (const check of liveChecks) {
    for (const allocation of check.allocations ?? []) {
      if (!allocation.committed_item_id || allocation.withdrawn) continue;
      const list = checksByCommittedItem.get(allocation.committed_item_id);
      if (list) {
        if (!list.includes(check)) list.push(check);
      } else {
        checksByCommittedItem.set(allocation.committed_item_id, [check]);
      }
    }
  }

  return queuedUnits.filter((unit) => {
    const committedId = unit.order_item_id
      ? committedItemByOrderItem.get(unit.order_item_id)
      : undefined;
    const owningChecks = committedId ? checksByCommittedItem.get(committedId) : undefined;
    if (owningChecks && owningChecks.length > 0) {
      return owningChecks.every((check) => !checkHoldsMoney(check));
    }
    return !anyLiveCheckHoldsMoney;
  });
}

/**
 * Whether the round about to be withdrawn was already paid for: a live Check
 * that still holds an unsent allocation has money in hand. Withdrawing then
 * leaves a refund owed to the customer, which the dialog warns about.
 *
 * Reads the net `effective_received_vnd`, as canAbandon does: the gross
 * `total_applied_vnd` never falls, so a Check already refunded in full would
 * still announce a refund as due.
 */
export function withdrawRoundIsPaid(session: MaybeSession): boolean {
  return listLiveChecks(session).some(
    (check) =>
      (check.effective_received_vnd ?? 0) > 0 &&
      (check.allocations ?? []).some(
        (allocation) => allocation.submitted !== true && allocation.withdrawn !== true,
      ),
  );
}

export interface MergeCandidate {
  sessionId: string;
  tableLabel: string;
  rounds: number;
  openTotalVnd: number;
}

/** A Session as the Gộp bàn dialog shows it: label, rounds sent, open bill. */
export function toMergeCandidate(session: SalesServiceSessionResponse): MergeCandidate {
  const openTotalVnd = listLiveChecks(session)
    .filter((check) => check.state === CHECK_OPEN)
    .reduce((sum, check) => sum + (check.balance_vnd ?? 0), 0);
  return {
    sessionId: session.id ?? "",
    tableLabel: sessionName(session),
    rounds: session.orders?.length ?? 0,
    openTotalVnd,
  };
}

/** Every other ACTIVE dine-in Session; the server still decides eligibility. */
export function mergeCandidates(
  self: SalesServiceSessionResponse,
  active: SalesServiceSessionResponse[],
): MergeCandidate[] {
  return active
    .filter(
      (other) => other.id !== self.id && other.state === SESSION_ACTIVE && isDineIn(other),
    )
    .map(toMergeCandidate);
}

export function mergeConfirmLine(from: MergeCandidate, into: MergeCandidate): string {
  return `Gộp ${from.tableLabel} (${from.rounds} đợt · ${formatVND(from.openTotalVnd)}) vào ${into.tableLabel} (${into.rounds} đợt · ${formatVND(into.openTotalVnd)})?`;
}

export type SessionPointerAction =
  | { action: "keep" }
  | { action: "drop" }
  | { action: "follow"; sessionId: string };

/**
 * What this terminal's Session pointer should do with the Session it reads.
 * A CLOSED Session is kept: the close flow reads back its Completed Sale and
 * clears the pointer when the cashier dismisses it. A MERGED one is followed
 * to its survivor, so a tab still on the absorbed table does not keep sending
 * commands to a dead Session.
 *
 * `error` is the last read's failure, null when it succeeded. A failed refresh
 * (offline, inactivity lock, server restart) keeps acting on what was last
 * read; only a 404, or a failure with nothing read at all, drops the pointer.
 */
export function nextSessionPointer(session: MaybeSession, error: unknown): SessionPointerAction {
  const notFound = error instanceof ApiError && error.status === 404;
  if (error && (!session || notFound)) return { action: "drop" };

  const state = session?.state;
  if (state === SESSION_MERGED) {
    const into = session?.merged_into_service_session_id;
    return into ? { action: "follow", sessionId: into } : { action: "drop" };
  }
  if (state && state !== SESSION_ACTIVE && state !== SESSION_CLOSED) return { action: "drop" };
  return { action: "keep" };
}

/** The Tables a Session held while ACTIVE, kept because a merged Session no longer holds them. */
export interface TableSnapshot {
  label: string;
  tableIds: string[];
}

/** What to remember of an ACTIVE Session so a later merge can be worded; null without a dine-in Session or Tables. */
export function tableSnapshot(session: MaybeSession): TableSnapshot | null {
  if (!session) return null;
  const tables = session.tables ?? [];
  if (tables.length === 0 && !isDineIn(session)) return null;
  return {
    label: sessionName(session),
    tableIds: tables.map((table) => table.id ?? "").filter(Boolean),
  };
}

/** A merge this tab followed, waiting for the survivor to load so it can be worded. */
export interface PendingFollow {
  fromLabel: string | null;
  /** Every Table folded into the survivor along the way; the notice leaves them out of its label. */
  absorbedTableIds: string[];
  intoSessionId: string;
}

/**
 * The pending follow after this tab moved one more step to `intoSessionId`.
 * A chain of merges keeps the label of the Table the tab started on and
 * gathers every absorbed Table. Idempotent: following the same step twice
 * (the effect and an add that met a 409) changes nothing.
 */
export function extendFollow(
  current: PendingFollow | null,
  absorbed: TableSnapshot | null,
  intoSessionId: string,
): PendingFollow {
  const ids = new Set([...(current?.absorbedTableIds ?? []), ...(absorbed?.tableIds ?? [])]);
  return {
    fromLabel: current?.fromLabel ?? absorbed?.label ?? null,
    absorbedTableIds: [...ids],
    intoSessionId,
  };
}

/**
 * The survivor's Session id when `session` is MERGED and names one, else null.
 * An add that met a 409 retries on this Session once, and only for this case.
 */
export function mergedSurvivorId(session: MaybeSession): string | null {
  const next = nextSessionPointer(session, null);
  return next.action === "follow" ? next.sessionId : null;
}

/**
 * The toast shown after following a merge: the absorbed table's label, kept
 * from before the merge since the merged Session no longer holds its Tables,
 * and the survivor's own Tables, without the absorbed ones it now also holds
 * ("Bàn 4 đã gộp vào Bàn 3", not "...vào Bàn 3, Bàn 4"). Null until the
 * survivor has loaded.
 */
export function followNotice(
  fromLabel: string | null,
  into: MaybeSession,
  absorbedTableIds: readonly string[] = [],
): string | null {
  if (!into || into.state !== SESSION_ACTIVE) return null;
  const own = (into.tables ?? []).filter((table) => !absorbedTableIds.includes(table.id ?? ""));
  const intoLabel = sessionName(own.length > 0 ? { ...into, tables: own } : into);
  return fromLabel
    ? `${fromLabel} đã gộp vào ${intoLabel}`
    : `Bàn đã được gộp vào ${intoLabel}`;
}
