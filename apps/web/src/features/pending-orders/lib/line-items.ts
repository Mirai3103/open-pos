import type {
  SalesPreparationUnitResponse,
  SalesServiceSessionResponse,
} from "@/api/generated/models";
import { toPendingOrders } from "@/features/pos/lib/pending-orders";
import {
  hasUnsubmittedWork,
  listLiveChecks,
  selectOpenCheck,
  type PosPhase,
  type PreparationProgress,
} from "@/features/pos/lib/phase";

export type PendingOrderLineItemKind = "submitted" | "unsubmitted" | "draft";

export interface PendingOrderLineItem {
  id: string;
  kind: PendingOrderLineItemKind;
  orderItemId?: string;
  roundNumber?: number;
  itemName: string;
  quantity: number;
  totalUnitCount: number;
  sizeName?: string;
  modifiers: string[];
  preparationNote?: string;
  stationName?: string;
  isRemake: boolean;
  activeUnitIds: string[];
  queuedCount: number;
  inPrepCount: number;
  readyCount: number;
  fulfilledCount: number;
  cancelledCount: number;
  wastedCount: number;
  allFulfilled: boolean;
  allCancelled: boolean;
  allWasted: boolean;
  hasPartialRemoval: boolean;
}

export type PendingOrderStatusBadge =
  | "READY_TO_CLOSE"
  | "IN_PREPARATION"
  | "AWAITING_PAYMENT"
  | "AWAITING_SUBMIT"
  | "DRAFTING";

export type PendingOrderStatusFilter =
  | "all"
  | "in_preparation"
  | "ready_to_close"
  | "awaiting_payment"
  | "other";

export type PendingOrderModeFilter = "all" | "TAKEAWAY" | "DINE_IN";

export interface PendingOrderCardModel {
  sessionId: string;
  serviceNumber: string;
  serviceMode: "TAKEAWAY" | "DINE_IN";
  createdAt: string;
  phase: PosPhase;
  progress: PreparationProgress;
  totalVnd: number;
  tableLabel: string | null;
  roundCount: number;
  badges: PendingOrderStatusBadge[];
  lineItems: PendingOrderLineItem[];
  allActiveUnitIds: string[];
  hasActiveUnits: boolean;
  hasOpenCheck: boolean;
  hasUnsubmittedWork: boolean;
  hasEditableDraft: boolean;
  draftItemCount: number;
  orderNote?: string;
  session: SalesServiceSessionResponse;
}

const ACTIVE_UNIT_STATES = new Set(["QUEUED", "IN_PREPARATION", "READY"]);

interface OrderItemPosition {
  roundNumber: number;
  sequence: number;
}

function buildOrderItemPositions(
  session: SalesServiceSessionResponse,
): { positions: Map<string, OrderItemPosition>; roundCount: number } {
  const orders = (session.orders ?? []).map((order, index) => ({ order, index }));
  orders.sort((a, b) => {
    const aTime = a.order.submitted_at ?? "";
    const bTime = b.order.submitted_at ?? "";
    if (aTime !== bTime) return aTime.localeCompare(bTime);
    return a.index - b.index;
  });

  const positions = new Map<string, OrderItemPosition>();
  let sequence = 0;
  orders.forEach(({ order }, sortedIndex) => {
    const roundNumber = sortedIndex + 1;
    for (const item of order.items ?? []) {
      if (item.id && !positions.has(item.id)) {
        positions.set(item.id, { roundNumber, sequence });
        sequence += 1;
      }
    }
  });

  return { positions, roundCount: orders.length };
}

interface UnitGroup {
  key: string;
  orderItemId?: string;
  isRemake: boolean;
  firstSeenIndex: number;
  units: SalesPreparationUnitResponse[];
}

function toSubmittedLineItem(
  group: UnitGroup,
  positions: Map<string, OrderItemPosition>,
  roundCount: number,
): PendingOrderLineItem {
  const first = group.units[0];
  let queuedCount = 0;
  let inPrepCount = 0;
  let readyCount = 0;
  let fulfilledCount = 0;
  let cancelledCount = 0;
  let wastedCount = 0;
  const activeUnitIds: string[] = [];

  for (const unit of group.units) {
    const state = unit.state ?? "";
    switch (state) {
      case "QUEUED":
        queuedCount += 1;
        break;
      case "IN_PREPARATION":
        inPrepCount += 1;
        break;
      case "READY":
        readyCount += 1;
        break;
      case "FULFILLED":
        fulfilledCount += 1;
        break;
      case "CANCELLED":
        cancelledCount += 1;
        break;
      case "WASTED":
        wastedCount += 1;
        break;
      default:
        break;
    }
    if (ACTIVE_UNIT_STATES.has(state) && unit.id) {
      activeUnitIds.push(unit.id);
    }
  }

  const totalUnitCount = group.units.length;
  const nonRemovedCount = totalUnitCount - cancelledCount - wastedCount;
  const pos = group.orderItemId ? positions.get(group.orderItemId) : undefined;

  return {
    id: group.key,
    kind: "submitted",
    orderItemId: group.orderItemId,
    roundNumber: roundCount > 1 ? pos?.roundNumber : undefined,
    itemName: first.item_name ?? "",
    quantity: nonRemovedCount > 0 ? nonRemovedCount : totalUnitCount,
    totalUnitCount,
    sizeName: first.size_name,
    modifiers: (first.modifiers ?? []).map((m) => m.option_name ?? "").filter(Boolean),
    preparationNote: first.preparation_note,
    stationName: first.station_name,
    isRemake: group.isRemake,
    activeUnitIds,
    queuedCount,
    inPrepCount,
    readyCount,
    fulfilledCount,
    cancelledCount,
    wastedCount,
    allFulfilled: nonRemovedCount > 0 && fulfilledCount === nonRemovedCount,
    allCancelled: totalUnitCount > 0 && cancelledCount === totalUnitCount,
    allWasted: totalUnitCount > 0 && wastedCount === totalUnitCount,
    hasPartialRemoval: nonRemovedCount > 0 && (cancelledCount > 0 || wastedCount > 0),
  };
}

/**
 * Projects an active Service Session into display line items:
 * 1. Submitted preparation units grouped by order_item_id (separating REMAKE units)
 * 2. Unsubmitted committed allocations (!submitted && !withdrawn)
 * 3. Editable draft items (draft.state === "EDITABLE")
 */
export function projectSessionLineItems(
  session: SalesServiceSessionResponse,
): PendingOrderLineItem[] {
  const { positions, roundCount } = buildOrderItemPositions(session);
  const groups = new Map<string, UnitGroup>();

  (session.preparation_units ?? []).forEach((unit, index) => {
    const isRemake = unit.priority === "REMAKE";
    const baseId = unit.order_item_id || unit.id || `unit-${index}`;
    const key = `${baseId}::${isRemake ? "REMAKE" : "NORMAL"}`;
    const existing = groups.get(key);
    if (existing) {
      existing.units.push(unit);
    } else {
      groups.set(key, {
        key,
        orderItemId: unit.order_item_id,
        isRemake,
        firstSeenIndex: index,
        units: [unit],
      });
    }
  });

  const submitted = Array.from(groups.values())
    .sort((a, b) => {
      const aPos = a.orderItemId ? positions.get(a.orderItemId)?.sequence : undefined;
      const bPos = b.orderItemId ? positions.get(b.orderItemId)?.sequence : undefined;
      if (aPos !== undefined && bPos !== undefined && aPos !== bPos) {
        return aPos - bPos;
      }
      if (aPos !== undefined && bPos === undefined) return -1;
      if (aPos === undefined && bPos !== undefined) return 1;
      if (a.isRemake !== b.isRemake) return a.isRemake ? 1 : -1;
      return a.firstSeenIndex - b.firstSeenIndex;
    })
    .map((group) => toSubmittedLineItem(group, positions, roundCount));

  const unsubmitted: PendingOrderLineItem[] = [];
  for (const check of listLiveChecks(session)) {
    (check.allocations ?? []).forEach((allocation, idx) => {
      if (allocation.submitted === true || allocation.withdrawn === true) return;
      const quantity = allocation.allocated_quantity ?? allocation.committed_quantity ?? 1;
      unsubmitted.push({
        id: `unsubmitted-${allocation.id ?? `${check.id ?? "check"}-${idx}`}`,
        kind: "unsubmitted",
        itemName: allocation.name ?? "",
        quantity,
        totalUnitCount: 0,
        sizeName: allocation.size_name,
        modifiers: (allocation.modifiers ?? []).map((m) => m.option_name ?? "").filter(Boolean),
        preparationNote: allocation.preparation_note,
        isRemake: false,
        activeUnitIds: [],
        queuedCount: 0,
        inPrepCount: 0,
        readyCount: 0,
        fulfilledCount: 0,
        cancelledCount: 0,
        wastedCount: 0,
        allFulfilled: false,
        allCancelled: false,
        allWasted: false,
        hasPartialRemoval: false,
      });
    });
  }

  const draft: PendingOrderLineItem[] = [];
  if (session.draft?.state === "EDITABLE") {
    (session.draft.items ?? []).forEach((item, idx) => {
      draft.push({
        id: `draft-${item.id ?? idx}`,
        kind: "draft",
        itemName: item.name ?? "",
        quantity: item.quantity ?? 1,
        totalUnitCount: 0,
        sizeName: item.size_name,
        modifiers: (item.selected_modifier_options ?? [])
          .map((m) => m.name ?? "")
          .filter(Boolean),
        preparationNote: item.preparation_note,
        isRemake: false,
        activeUnitIds: [],
        queuedCount: 0,
        inPrepCount: 0,
        readyCount: 0,
        fulfilledCount: 0,
        cancelledCount: 0,
        wastedCount: 0,
        allFulfilled: false,
        allCancelled: false,
        allWasted: false,
        hasPartialRemoval: false,
      });
    });
  }

  return [...submitted, ...unsubmitted, ...draft];
}

function deriveBadges(params: {
  phase: PosPhase;
  hasActiveUnits: boolean;
  hasOpenCheck: boolean;
  unsubmittedWork: boolean;
  hasEditableDraft: boolean;
  draftItemCount: number;
  hasNoOrdersOrChecks: boolean;
}): PendingOrderStatusBadge[] {
  if (params.phase === "READY_TO_CLOSE") {
    return ["READY_TO_CLOSE"];
  }
  const badges: PendingOrderStatusBadge[] = [];
  if (params.hasActiveUnits) badges.push("IN_PREPARATION");
  if (params.hasOpenCheck) badges.push("AWAITING_PAYMENT");
  if (params.unsubmittedWork) badges.push("AWAITING_SUBMIT");
  if (params.hasEditableDraft && (params.draftItemCount > 0 || params.hasNoOrdersOrChecks)) {
    badges.push("DRAFTING");
  }
  return badges;
}

/**
 * Builds sorted card models for `/orders`, decoupling orthogonal status badges
 * from the mutually-exclusive `PosPhase` enum so unpaid dine-in sessions
 * waiting for drinks expose both `IN_PREPARATION` and `AWAITING_PAYMENT`.
 */
export function buildPendingOrderCards(
  sessions: SalesServiceSessionResponse[] | undefined,
): PendingOrderCardModel[] {
  return toPendingOrders(sessions)
    .filter((order): order is typeof order & { session: SalesServiceSessionResponse } =>
      Boolean(order.session),
    )
    .map((order) => {
      const session = order.session;
      const lineItems = projectSessionLineItems(session);
      const allActiveUnitIds = lineItems.flatMap((item) => item.activeUnitIds);
      const hasActiveUnits = allActiveUnitIds.length > 0;
      const hasOpenCheck = selectOpenCheck(session) !== null;
      const unsubmittedWork = hasUnsubmittedWork(session);
      const hasEditableDraft = session.draft?.state === "EDITABLE";
      const draftItemCount = hasEditableDraft ? (session.draft?.items?.length ?? 0) : 0;
      const hasNoOrdersOrChecks =
        (session.orders?.length ?? 0) === 0 && (session.checks?.length ?? 0) === 0;

      return {
        sessionId: order.sessionId,
        serviceNumber: order.serviceNumber,
        serviceMode: session.service_mode === "DINE_IN" ? "DINE_IN" : "TAKEAWAY",
        createdAt: order.createdAt,
        phase: order.phase,
        progress: order.progress,
        totalVnd: order.totalVnd,
        tableLabel: order.tableLabel,
        roundCount: session.orders?.length ?? 0,
        badges: deriveBadges({
          phase: order.phase,
          hasActiveUnits,
          hasOpenCheck,
          unsubmittedWork,
          hasEditableDraft,
          draftItemCount,
          hasNoOrdersOrChecks,
        }),
        lineItems,
        allActiveUnitIds,
        hasActiveUnits,
        hasOpenCheck,
        hasUnsubmittedWork: unsubmittedWork,
        hasEditableDraft,
        draftItemCount,
        orderNote: session.order_note?.trim() || undefined,
        session,
      };
    });
}

function matchesStatusFilter(
  card: PendingOrderCardModel,
  status: PendingOrderStatusFilter,
): boolean {
  switch (status) {
    case "all":
      return true;
    case "in_preparation":
      return card.hasActiveUnits;
    case "ready_to_close":
      return card.phase === "READY_TO_CLOSE";
    case "awaiting_payment":
      return card.hasOpenCheck;
    case "other":
      return card.badges.includes("AWAITING_SUBMIT") || card.badges.includes("DRAFTING");
  }
}

export function filterPendingOrderCards(
  cards: readonly PendingOrderCardModel[],
  filters: {
    mode: PendingOrderModeFilter;
    status: PendingOrderStatusFilter;
    query: string;
  },
): PendingOrderCardModel[] {
  const normalizedQuery = filters.query.trim().toLocaleLowerCase("vi");
  return cards.filter((card) => {
    if (filters.mode !== "all" && card.serviceMode !== filters.mode) return false;
    if (!matchesStatusFilter(card, filters.status)) return false;
    if (!normalizedQuery) return true;

    if (card.serviceNumber.toLocaleLowerCase("vi").includes(normalizedQuery)) return true;
    if ((card.tableLabel ?? "").toLocaleLowerCase("vi").includes(normalizedQuery)) return true;
    return card.lineItems.some((item) =>
      item.itemName.toLocaleLowerCase("vi").includes(normalizedQuery),
    );
  });
}

export function countByStatusFilter(
  cards: readonly PendingOrderCardModel[],
): Record<PendingOrderStatusFilter, number> {
  return {
    all: cards.length,
    in_preparation: cards.filter((c) => matchesStatusFilter(c, "in_preparation")).length,
    ready_to_close: cards.filter((c) => matchesStatusFilter(c, "ready_to_close")).length,
    awaiting_payment: cards.filter((c) => matchesStatusFilter(c, "awaiting_payment")).length,
    other: cards.filter((c) => matchesStatusFilter(c, "other")).length,
  };
}
