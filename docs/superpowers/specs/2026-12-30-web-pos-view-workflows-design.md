# Design Specification: Web PosView workflow modules and shared discount/total controls

- **Date:** 2026-12-30
- **Status:** Approved (owner delegated end-to-end)
- **Scope:** `apps/web` only — `features/pos/api/{manual-discount-workflow,session-corrections,print-feedback}.ts` and their React adapters/tests (new), `features/pos/api/use-manual-discount.ts` (deleted), `features/pos/hooks/{use-change-tables,use-merge-sessions}.ts` (deleted), `features/pos/components/{manual-discount-controls,check-total-breakdown}.tsx` (new), `features/pos/components/{pos-view,dine-in-panel,check-panel,draft-panel}.tsx`, `features/pos/components/pos-order-panel.tsx` (deleted), `features/pos/lib/manual-discount.ts` (target routing moved out), and minimal related pos component/test files.
- **Related:** #97, #94, #101, #95, ADR-053

## 1. Intent

`PosView` orchestrates eight unrelated transient workflows inline: Manual Discount dialog + direct removals, Order Note, cancel/abandon, withdraw round, cancel unit + cancellation print DTO, session merge, session table change, and the post-submit/paid/post-cancel print banners with 12 s timers. It also drills 45 props through a shallow `PosOrderPanel` pass-through into `DineInPanel`, `CheckPanel`, and `DraftPanel`. Three of those panels duplicate the same bill/line Manual Discount controls and Check total breakdown markup, and `use-change-tables.ts` / `use-merge-sessions.ts` are shallow hooks wrapping one open flag and a session-switch reset.

This change extracts three deep, Service Session-scoped, framework-free workflow modules with thin React adapters:

1. **Manual Discount** (`manual-discount-workflow.ts`) — owns target routing, dialog/zero-confirm state, all discount mutations (submit, remove, direct removes), Service Session reset, and modal-open reporting. Absorbs `use-manual-discount.ts` and the target-routing functions from `lib/manual-discount.ts`.
2. **Session Corrections** (`session-corrections.ts`) — owns cancel/abandon confirms, withdraw round, cancel unit + cancellation print input, merge, and change-tables dialogs, Service Session reset, and modal-open reporting. Replaces `use-change-tables.ts` and `use-merge-sessions.ts`.
3. **Print Feedback** (`print-feedback.ts`) — owns post-submit, paid-receipt, and post-cancel banner state, 12 s auto-dismiss timers, and the banner-driven reprint actions behind a small Print port.

`PosView` renders the three panels directly with compact handles instead of `PosOrderPanel`; the panels share one Manual Discount control implementation and one Check total breakdown implementation.

## 2. Goals, Non-Goals, Anti-Goals

### Goals

1. `PosView` holds no manual-discount, cancel/withdraw/cancel-unit/merge/change-tables, or print-banner state or handlers; it only syncs module context and renders their dialogs/banners.
2. Each workflow module is Service Session-scoped: changing `activeSessionId` resets all its transient state, clears timers, and drops late async results from the old generation.
3. Each module exposes a compact handle with state, actions, `sync(context)`, and modal-open reporting (`isModalOpen`).
4. Manual Discount behavior is preserved exactly: target routing, direct removals, dialog error retention, and `DISCOUNT_ZERO_UNCONFIRMED` confirmation rows with a new `request_id` on retry.
5. Session Corrections behavior is preserved exactly: confirm copy/actions per surface, abandon reasons, leave-to-floor when the table party had tables, withdraw/merge failure keeps the dialog open, cancel-unit builds the same `CancellationPrintInput`, auto-prints the cancellation ticket, and shows the post-cancel banner only when kitchen printing is enabled.
6. Print Feedback behavior is preserved: post-submit banner only when kitchen/label printing is enabled, takeaway settle sets paid-receipt and (when submitted) post-submit, dine-in settle sets only paid-receipt, 12 s auto-dismiss on post-submit (paused while the payment dialog is open) and post-cancel, paid-receipt cleared when the payment dialog opens and on Session switch.
7. `DineInPanel`, `CheckPanel`, and `DraftPanel` share one `BillDiscountControl` / `ItemDiscountControl` implementation and one `CheckTotalBreakdown` implementation.
8. `PosOrderPanel`, `use-change-tables.ts`, `use-merge-sessions.ts`, and `use-manual-discount.ts` are deleted with no shims, aliases, or re-exports.
9. Behavioral tests exercise cancel, withdraw, cancel-unit, merge, manual discount, and banner timers through the framework-free cores with fake ports — no `mock.module` SSR workarounds and no axios adapter monkey-patching.

### Non-Goals

- No server, Android, guest-app, generated-client, dependency, or business-rule changes.
- No printing controller/preference changes (#96 follows): Print Feedback calls the existing `useOperationalPrint` / `useCustomerBillPrint` controllers through its Print port; no controller signature or auto-print policy changes.
- No changes to realtime polling hooks (`use-pos.ts`, `use-pending-orders.ts`) beyond `useActiveSessions` remaining the merge candidate source.
- No change to Order Note handling (it stays the small inline mutation in `PosView`).
- No panel prop-interface redesign: panels keep their existing presentational callback props; only their internals share controls/totals, and `PosView` supplies the callbacks from the new handles.
- No new state-management library; transient UI state stays in the workflow cores, authoritative Service Session state stays in React Query (ADR-053).

### Anti-Goals

- A Session switch must never leave an old Session's discount dialog, zero-confirm prompt, cancel/withdraw/cancel-unit/merge/change-tables dialog, or print banner visible or reported to hotkeys.
- A late mutation/print result from the previous Session must never mutate the new Session's transient state or call its effects.
- A failed cancel-unit must not lose the dialog; a failed withdraw/merge must keep its dialog open; a failed manual-discount dialog submit must keep the dialog open with the inline error.
- Manual discount zero-confirm retry must send `confirm_zero: true` with a fresh `request_id`.
- Print timers must not keep running after dismiss/Session switch, and the post-submit timer must not run while the payment dialog is open.
- A banner/modal callback throwing must not break a money-path settlement or cancel command.

## 3. Constraints & Decisions

- **[call] ADR-053 stays intact.** React Query owns all Service Session, Check, Draft, and Order projections; the workflows own only ephemeral dialog/banner/open flags, pending intent, and timers. Production React adapters write/invalidate through `applySessionProjection` / existing `useSessionActions`, never a client store.
- **[call] #94 sequencing is already resolved.** `useOrderSettlement` and `OrderSettlementFlow` stay as landed. `PosView` passes `printFeedback` handlers into `useOrderSettlement` via a ref (`printFeedbackRef`) while `usePrintFeedback` receives `settlement.isPaymentOpen`, avoiding a hook-order cycle. `Session Corrections` reads `settlement.sendError` as context and calls `settlement.clearSendError()` on a successful withdraw.
- **[call] Module layout mirrors #94/#101.** Framework-free cores and their test suites live at:
  - `features/pos/api/manual-discount-workflow.ts` + `manual-discount-workflow.test.ts`
  - `features/pos/api/session-corrections.ts` + `session-corrections.test.ts`
  - `features/pos/api/print-feedback.ts` + `print-feedback.test.ts`
  Thin React adapters (`useSyncExternalStore` + ports refreshed in place like `use-order-settlement.ts`) live beside them:
  - `features/pos/api/use-manual-discount-workflow.ts`
  - `features/pos/api/use-session-corrections.ts`
  - `features/pos/api/use-print-feedback.ts`
- **[call] Uniform compact handle contract.** Each core returns `{ getState, subscribe, sync, ...actions }`; each adapter returns state fields + actions (`Flow` type). State includes `isModalOpen`; Print Feedback also exposes `hasBanner` and reports `isModalOpen: false` because it owns no modal and banners never block hotkeys (preserving current behavior). `sync(context)` resets all transient state, clears timers/pending intents, and increments a generation token when `activeSessionId` changes; async continuations check the generation before writing state, calling effects, or updating pointers.
- **[call] Manual Discount absorption.** Target routing (`latestOpenCheck`, `resolveBillDiscountTarget`, `BillDiscountTarget`, `zeroConfirmCheckForItem`, `strandedDraftDiscount`) moves from `lib/manual-discount.ts` into `manual-discount-workflow.ts`. `lib/manual-discount.ts` keeps pure validation (`validateManualDiscount`, `MAX_MANUAL_DISCOUNT_REASON_LENGTH`), formatting, `isCheckDiscountsLocked`, and `zeroConfirmDiscountAmountVnd` (also consumed by `order-settlement.ts`). `use-manual-discount.ts` and its test are deleted; request ids are minted by the core (`newRequestId` injectable as `mintRequestId`) per submit/remove attempt, matching today.
- **[call] Manual Discount command port carries full commands.** `ManualDiscountCommands` takes `{ request_id, kind, value, reason, confirm_zero? }` (or `requestId` for deletes); the adapter maps them to the same generated hooks (`meta: { sessionId }` retained on check-scoped hooks for #95 reconciliation) and `applySessionProjection`. The core tracks `isPending` with its own in-flight counter so the dialog/zero-confirm disable state does not depend on mockable hooks.
- **[call] Session Corrections reuses `useSessionActions` as its Sales port.** `use-session-actions.ts` keeps its #101 request-id/cache logic and tests; `useSessionCorrections` passes its `abandon/clearDraft/withdrawRound/cancelUnit/merge` methods as commands. `CANCEL_UNIT_REASONS`, `CANCEL_UNIT_REASON_LABELS`, and `AbandonReason` move to `session-corrections.ts` (the dialog imports them from there). `buildCancellationPrintInput(session, unit, reason, note, now?)` is exported from the core and reproduces today's DTO exactly.
- **[call] Session Corrections effects and print ports.** `SessionCorrectionsEffects` = `{ clearSession, leaveToFloor, switchSession, clearSendError, onError }`. `SessionCorrectionsPrintPort` = `{ canPrintKitchen, autoPrintCancellationTicket, showPostCancelBanner }`. The adapter's `print.showPostCancelBanner` is wired by `PosView` to `printFeedback.showPostCancel`; `autoPrintCancellationTicket` calls `operationalPrint.autoPrintCancellationTicket`. The adapter calls `useActiveSessions(state.mergeOpen)` (fast polling while Gộp bàn is open) and returns `mergeCandidates` derived with `mergeCandidates(session, data ?? [])`.
- **[call] Print Feedback port and timers.** `PrintFeedbackPrintPort` wraps the existing controllers: `canPrintKitchen`, `canPrintLabels`, `autoPrintAfterSubmit`, `autoPrintAfterPayment`, `printOrderKitchenTickets`, `printOrderCupLabels`, `printSessionReceipt`, `printCancellationTicket`. Timers go through an injectable `PrintFeedbackTimers` `{ setTimeout, clearTimeout }` (default global) with `PRINT_BANNER_DISMISS_MS = 12_000`, making timer transitions deterministic in tests. Exact rules:
  - `onOrderSubmitted`: if neither kitchen nor label printing is enabled, no banner and no auto-print call; otherwise set post-submit banner `{ session, orderId, printedKitchenKeys: new Set() }`, clear post-cancel, start/restart the 12 s timer, and call `autoPrintAfterSubmit`; a printed kitchen result records `ALL_STATIONS_PRINTED_KEY` for that order.
  - `onSettled`: always set `paidReceipt { session, checkId, printed: false }`; for `DINE_IN` call `autoPrintAfterPayment({ session, serviceMode: "DINE_IN", checkId })` and mark receipt printed when `printedReceipt`; for `TAKEAWAY`, when `submitSucceeded && submittedOrderId` and kitchen/label printing is enabled set the post-submit banner + clear post-cancel, then call `autoPrintAfterPayment({ serviceMode: "TAKEAWAY", ... })` and mark receipt printed / kitchen keys from the result.
  - `showPostCancel`: set `postCancel { sessionId, itemName, input }`, clear post-submit, start/restart post-cancel 12 s timer.
  - `dismissPostSubmit` / `dismissPostCancel`: clear banner and its timer.
  - Paid-receipt banner has no auto-dismiss timer (preserving current behavior); `sync` clears it on the payment dialog's closed→open transition and clears all banners/timers on Session switch. `sync` pauses/cancels the post-submit timer while the payment dialog is open and starts a fresh 12 s timer when it closes with a banner present.
  - Any post-submit banner state update (e.g. recording printed keys) restarts its timer, matching the existing effect dependency.
  - Banner-driven actions: `printPostSubmitKitchen(stationFilter)` computes `isReprint` from recorded keys and records the printed station/ALL key; `printPostSubmitLabels()`; `printPaidReceipt()` uses `isReprint: printed` and marks printed on success; `printPostCancelTicket()`.
- **[call] `isBannerForSession` moves to `print-feedback.ts`.** The adapter filters `postSubmit`/`paidReceipt`/`postCancel` to the current `activeSessionId`, so `PosView` never flashes an old Session's banner while `sync` catches up; the old export/tests in `pos-view.tsx` move to the print-feedback suite.
- **[call] Shared Manual Discount controls.** New `components/manual-discount-controls.tsx` exports `BillDiscountControl` (summary/trigger + `sửa`/`bỏ`/`+ Giảm giá`, disabled state) and `ItemDiscountControl` (committed-line `Giảm tay` + actions). Both call handlers with no arguments (`onClick={() => onEdit()}`), preserving the existing no-MouseEvent-forwarding behavior. `DineInPanel`, `CheckPanel`, `DraftPanel` keep their callback prop names and render these components; `DraftItemRow` keeps its existing draft-line layout.
- **[call] Shared Check total breakdown.** New `components/check-total-breakdown.tsx` exports `CheckTotalBreakdown` taking an optional `subtotal` row, `discountLines`, and `rows` (`variant: "total" | "totalCompact" | "secondary"`, `tone`, `weight`, `divider`, `dimmed`). All three panels render their summary through it, preserving every label/amount/order tested by `discount-summary.test.tsx` and panel tests. `DraftPanel`'s stranded/bill discount rows move above `Tạm tính` (matching `DineInPanel`/`CheckPanel`) so the shared block owns the full summary below the controls.
- **[call] Delete `PosOrderPanel`; `PosView` renders panels directly.** The three conditional branches move into `PosView` (using `isDineIn && session`, `AWAITING_PAYMENT`/`isPostPaymentPhase`, else draft). Panel prop interfaces stay unchanged, so panel tests stay focused and `PosView` directly supplies their callbacks from the compact handles. `pos-order-panel.test.tsx` is deleted; its order-note visibility cases move to a focused `panel-order-note.test.tsx` rendering the panels directly.
- **[call] Hotkey blocked guard composes module flags.** `blocked: settlement.isPaymentOpen || sessionCorrections.isModalOpen || manualDiscount.isModalOpen || editor.isPickerOpen || Boolean(settlement.zeroConfirm) || closeFlow.completedSale !== null` (plus pending drawer unchanged). This equals the old 13-flag guard because `sessionCorrections.isModalOpen` covers change-tables, merge, cancel confirm, withdraw, and cancel-unit, and `manualDiscount.isModalOpen` covers the discount dialog and its zero-confirm.
- **Deletion:** `components/pos-order-panel.tsx`, `components/pos-order-panel.test.tsx`, `api/use-manual-discount.ts`, `api/use-manual-discount.test.tsx`, `hooks/use-change-tables.ts`, `hooks/use-merge-sessions.ts`. No shims/aliases/re-exports remain.

## 4. Approaches

| Approach | Trade-off |
|---|---|
| **A. Framework-free cores + ports + thin React adapters, shared panel controls (chosen)** | Mirrors #94/#101: behavioral tests run the real state machines with fake Sales/Print/Timer ports; React adapters stay thin; panels share one control/total implementation. Cost: three new module pairs and wiring in `PosView`. |
| B. Keep the workflows as `PosView` React hooks, only extract panel controls | Less file churn, but the interactive workflows stay untestable without a DOM harness and session-switch resets remain hand-copied. Rejected: leaves the main friction of #97. |
| C. One combined "PosView workflows" module | One file/port, but merges unrelated concerns (discounts, cancellations, banners) and makes the session-reset config and tests monolithic. Rejected: issue asks for three deep modules. |
| D. Keep `PosOrderPanel` as a thin router | Least `PosView` JSX, but keeps the 45-prop pass-through the issue explicitly deletes. Rejected. |

## 5. Interface

### 5.1 `features/pos/api/manual-discount-workflow.ts`

```ts
export type ManualDiscountTargetKind = "DRAFT_ITEM" | "DRAFT_BILL" | "CHECK" | "COMMITTED_ITEM";

export interface ManualDiscountTarget {
  sessionId: string;
  scope: ManualDiscountScope;
  kind: ManualDiscountTargetKind;
  targetId: string;
  current: SalesManualDiscountResponse | null;
  error: string | null;
}

export interface ManualDiscountInput {
  kind: ManualDiscountKind;
  value: number;
  reason: string;
}

export interface ManualDiscountContext {
  activeSessionId: string | null;
  session: SalesServiceSessionResponse | null;
}

export interface SetManualDiscountCommand {
  request_id: string;
  kind: ManualDiscountKind;
  value: number;
  reason: string;
  confirm_zero?: boolean;
}

export interface ManualDiscountCommands {
  setDraftItemDiscount(itemId: string, command: SetManualDiscountCommand): Promise<void>;
  removeDraftItemDiscount(itemId: string, requestId: string): Promise<void>;
  setDraftBillDiscount(command: SetManualDiscountCommand): Promise<void>;
  removeDraftBillDiscount(requestId: string): Promise<void>;
  setCheckDiscount(checkId: string, command: SetManualDiscountCommand): Promise<void>;
  removeCheckDiscount(checkId: string, requestId: string): Promise<void>;
  setCommittedItemDiscount(committedItemId: string, command: SetManualDiscountCommand): Promise<void>;
  removeCommittedItemDiscount(committedItemId: string, requestId: string): Promise<void>;
}

export interface ManualDiscountEffects {
  onError(message: string): void;
}

export interface ManualDiscountState {
  target: ManualDiscountTarget | null;
  zeroConfirm: { discountAmountVnd: number } | null;
  isPending: boolean;
  isModalOpen: boolean;
}

export interface ManualDiscount {
  getState(): ManualDiscountState;
  subscribe(listener: () => void): () => void;
  sync(context: ManualDiscountContext): void;
  editDraftItem(item: SalesDraftItemResponse): void;
  editCommittedItem(committedItemId: string, current: SalesManualDiscountResponse | null): void;
  editBill(checkId?: string, current?: SalesManualDiscountResponse | null): void;
  closeDialog(): void;
  submit(input: ManualDiscountInput): Promise<void>;
  removeTarget(): Promise<void>;
  removeDraftItemDiscount(itemId: string): Promise<void>;
  removeCommittedItemDiscount(committedItemId: string): Promise<void>;
  removeBillDiscount(checkId?: string): Promise<void>;
  removeDraftBillDiscount(): Promise<void>;
  confirmZero(): Promise<void>;
  dismissZero(): void;
}

export interface ManualDiscountDeps {
  context: ManualDiscountContext;
  commands: ManualDiscountCommands;
  effects: ManualDiscountEffects;
  mintRequestId?: () => string;
}

export function createManualDiscountWorkflow(deps: ManualDiscountDeps): ManualDiscount;

export function latestOpenCheck(session: SalesServiceSessionResponse | null | undefined): SalesCheckResponse | null;
export type BillDiscountTarget =
  | { kind: "CHECK"; checkId: string; current: SalesManualDiscountResponse | null }
  | { kind: "DRAFT"; sessionId: string; current: SalesManualDiscountResponse | null }
  | { kind: "LOCKED" }
  | { kind: "NONE" };
export function resolveBillDiscountTarget(session: SalesServiceSessionResponse | null | undefined): BillDiscountTarget;
export function zeroConfirmCheckForItem(session: SalesServiceSessionResponse | null | undefined, committedItemId: string): SalesCheckResponse | null;
export function strandedDraftDiscount(session: SalesServiceSessionResponse | null | undefined): SalesManualDiscountResponse | null;
```

### 5.2 `features/pos/api/session-corrections.ts`

```ts
export type AbandonReason = "CUSTOMER_REQUEST" | "CUSTOMER_LEFT";
export const CANCEL_UNIT_REASONS: readonly { value: string; label: string }[];
export const CANCEL_UNIT_REASON_LABELS: Readonly<Record<string, string>>;

export interface CancelRequest {
  surface: CancelSurface;
  action: NonNullable<CancelAction>;
}

export interface SessionCorrectionsContext {
  activeSessionId: string | null;
  session: SalesServiceSessionResponse | null;
  sendError: string | null;
}

export interface SessionCorrectionsCommands {
  abandon(reason: AbandonReason): Promise<unknown>;
  clearDraft(): Promise<unknown>;
  withdrawRound(reason: string, note?: string): Promise<unknown>;
  cancelUnit(unitId: string, reason: string, note?: string): Promise<unknown>;
  merge(intoSessionId: string): Promise<unknown>;
}

export interface SessionCorrectionsEffects {
  clearSession(): void;
  leaveToFloor(): void;
  switchSession(sessionId: string): void;
  clearSendError(): void;
  onError(message: string): void;
}

export interface SessionCorrectionsPrintPort {
  canPrintKitchen: boolean;
  autoPrintCancellationTicket(input: CancellationPrintInput): void;
  showPostCancelBanner(itemName: string, input: CancellationPrintInput): void;
}

export interface SessionCorrectionsState {
  cancelRequest: CancelRequest | null;
  withdrawOpen: boolean;
  cancelUnit: SalesPreparationUnitResponse | null;
  mergeOpen: boolean;
  changeTablesOpen: boolean;
  isPending: boolean;
  isModalOpen: boolean;
}

export interface SessionCorrections {
  getState(): SessionCorrectionsState;
  subscribe(listener: () => void): () => void;
  sync(context: SessionCorrectionsContext): void;
  requestCancel(surface: CancelSurface): void;
  dismissCancel(): void;
  confirmCancel(): Promise<void>;
  requestWithdraw(): void;
  dismissWithdraw(): void;
  confirmWithdraw(reason: string, note?: string): Promise<void>;
  requestCancelUnit(unit: SalesPreparationUnitResponse): void;
  dismissCancelUnit(): void;
  confirmCancelUnit(reason: string, note?: string): Promise<void>;
  openMerge(): void;
  closeMerge(): void;
  confirmMerge(intoSessionId: string): Promise<void>;
  openChangeTables(): void;
  closeChangeTables(): void;
  changeTablesOpened(sessionId: string): void;
}

export interface SessionCorrectionsDeps {
  context: SessionCorrectionsContext;
  commands: SessionCorrectionsCommands;
  effects: SessionCorrectionsEffects;
  print: SessionCorrectionsPrintPort;
}

export function createSessionCorrections(deps: SessionCorrectionsDeps): SessionCorrections;
export function buildCancellationPrintInput(
  session: SalesServiceSessionResponse | null | undefined,
  unit: SalesPreparationUnitResponse,
  reason: string,
  note?: string,
  now?: Date,
): CancellationPrintInput;
```

### 5.3 `features/pos/api/print-feedback.ts`

```ts
export const PRINT_BANNER_DISMISS_MS = 12_000;

export interface PostSubmitBanner {
  session: SalesServiceSessionResponse;
  orderId: string;
  printedKitchenKeys: ReadonlySet<string>;
}
export interface PaidReceiptBanner {
  session: SalesServiceSessionResponse;
  checkId: string;
  printed: boolean;
}
export interface PostCancelBanner {
  sessionId: string;
  itemName: string;
  input: CancellationPrintInput;
}

export interface PrintFeedbackState {
  postSubmit: PostSubmitBanner | null;
  paidReceipt: PaidReceiptBanner | null;
  postCancel: PostCancelBanner | null;
  isModalOpen: boolean;
  hasBanner: boolean;
}

export interface PrintFeedbackContext {
  activeSessionId: string | null;
  isPaymentDialogOpen: boolean;
}

export interface PrintFeedbackPrintPort {
  canPrintKitchen: boolean;
  canPrintLabels: boolean;
  autoPrintAfterSubmit(session: SalesServiceSessionResponse, submittedOrderId: string): Promise<OperationalPrintResult>;
  autoPrintAfterPayment(input: AutoPrintAfterPaymentInput): Promise<AutoPrintAfterPaymentOutcome>;
  printOrderKitchenTickets(
    session: SalesServiceSessionResponse,
    orderId: string,
    opts?: { isReprint?: boolean; stationFilter?: string | null },
  ): Promise<OperationalPrintResult>;
  printOrderCupLabels(session: SalesServiceSessionResponse, orderId: string): Promise<OperationalPrintResult>;
  printSessionReceipt(
    session: SalesServiceSessionResponse,
    opts?: { checkId?: string; isReprint?: boolean },
  ): Promise<CustomerBillPrintResult>;
  printCancellationTicket(input: CancellationPrintInput): Promise<OperationalPrintResult>;
}

export interface PrintFeedbackTimers {
  setTimeout(callback: () => void, ms: number): unknown;
  clearTimeout(handle: unknown): void;
}

export interface PrintFeedbackDeps {
  context: PrintFeedbackContext;
  print: PrintFeedbackPrintPort;
  timers?: PrintFeedbackTimers;
}

export interface PrintFeedback {
  getState(): PrintFeedbackState;
  subscribe(listener: () => void): () => void;
  sync(context: PrintFeedbackContext): void;
  onOrderSubmitted(session: SalesServiceSessionResponse, submittedOrderId: string): void;
  onSettled(outcome: SettlementOutcome): void;
  showPostCancel(itemName: string, input: CancellationPrintInput): void;
  dismissPostSubmit(): void;
  dismissPostCancel(): void;
  printPostSubmitKitchen(stationFilter: string | null): void;
  printPostSubmitLabels(): void;
  printPaidReceipt(): void;
  printPostCancelTicket(): void;
}

export function createPrintFeedback(deps: PrintFeedbackDeps): PrintFeedback;
export function isBannerForSession(
  banner: { session: SalesServiceSessionResponse } | null | undefined,
  activeSessionId: string | null,
): boolean;
```

### 5.4 React adapters

```ts
// use-manual-discount-workflow.ts
export interface UseManualDiscountWorkflowOptions {
  activeSessionId: string | null;
  session: SalesServiceSessionResponse | null;
  onError: (message: string) => void;
}
export type ManualDiscountFlow = ManualDiscountState &
  Omit<ManualDiscount, "getState" | "subscribe" | "sync">;
export function useManualDiscountWorkflow(options: UseManualDiscountWorkflowOptions): ManualDiscountFlow;

// use-session-corrections.ts
export interface UseSessionCorrectionsOptions {
  activeSessionId: string | null;
  session: SalesServiceSessionResponse | null;
  sendError: string | null;
  clearSession: () => void;
  leaveToFloor: () => void;
  switchSession: (sessionId: string) => void;
  clearSendError: () => void;
  onError: (message: string) => void;
  print: SessionCorrectionsPrintPort;
}
export type SessionCorrectionsFlow = SessionCorrectionsState &
  Omit<SessionCorrections, "getState" | "subscribe" | "sync"> & {
    mergeCandidates: MergeCandidate[];
  };
export function useSessionCorrections(options: UseSessionCorrectionsOptions): SessionCorrectionsFlow;

// use-print-feedback.ts
export interface UsePrintFeedbackOptions {
  activeSessionId: string | null;
  isPaymentDialogOpen: boolean;
  print: PrintFeedbackPrintPort;
}
export type PrintFeedbackFlow = PrintFeedbackState &
  Omit<PrintFeedback, "getState" | "subscribe" | "sync">;
export function usePrintFeedback(options: UsePrintFeedbackOptions): PrintFeedbackFlow;
```

### 5.5 Shared panel components

`components/manual-discount-controls.tsx`:

```ts
export interface BillDiscountControlProps {
  discount: SalesManualDiscountResponse | null | undefined;
  disabled?: boolean;
  onEdit: () => void;
  onRemove?: () => void;
}
export function BillDiscountControl(props: BillDiscountControlProps): ReactElement;

export interface ItemDiscountControlProps {
  manualDiscount: SalesManualDiscountResponse | null | undefined;
  disabled?: boolean;
  onEdit: () => void;
  onRemove?: () => void;
}
export function ItemDiscountControl(props: ItemDiscountControlProps): ReactElement;
```

`components/check-total-breakdown.tsx`:

```ts
export type CheckTotalTone = "foreground" | "success" | "warning";
export type CheckTotalRowVariant = "total" | "totalCompact" | "secondary";

export interface CheckTotalRow {
  label: string;
  valueVnd: number;
  variant?: CheckTotalRowVariant;
  tone?: CheckTotalTone;
  weight?: "semibold" | "bold";
  divider?: boolean;
  dimmed?: boolean;
}

export interface CheckTotalBreakdownProps {
  subtotal?: { label?: string; valueVnd: number };
  discountLines?: readonly DiscountLineItem[];
  rows: readonly CheckTotalRow[];
}

export function CheckTotalBreakdown(props: CheckTotalBreakdownProps): ReactElement;
```

## 6. Implementation

### 6.1 Manual Discount state machine

- **Open target:** `editDraftItem(item)` requires `activeSessionId` and `item.id`, sets `{ sessionId, scope: "ITEM", kind: "DRAFT_ITEM", targetId: item.id, current: item.manual_discount ?? null, error: null }`. `editCommittedItem(id, current)` checks `activeSessionId` and `id` and uses `kind: "COMMITTED_ITEM"`. `editBill(explicitCheckId?, explicitCurrent?)`: a non-empty explicit check id targets `CHECK` with `current ?? null`; otherwise `resolveBillDiscountTarget(session)` — `CHECK` targets `CHECK` with its id/current, `DRAFT` targets `DRAFT_BILL` with `targetId: activeSessionId` and draft current, `LOCKED`/`NONE` does nothing.
- **Submit:** `submit(input)` requires a current target; mints a fresh `request_id` via `mintRequestId ?? newRequestId`, calls the matching command (`setCheckDiscount` / `setCommittedItemDiscount` include `confirm_zero: true` only when true), increments `isPending` around the command, closes the target on success. On error:
  - `isZeroDiscountUnconfirmedError(err) && !confirmZero` → close target, compute amount with `zeroConfirmDiscountAmountVnd(session, targetCheck)` (`findCheckById` for CHECK, `zeroConfirmCheckForItem` for COMMITTED_ITEM, `null` otherwise), store pending intent `{ target, input }`, show `zeroConfirm { discountAmountVnd }`. No page error.
  - Other errors with `confirmZero === false`: keep the target open and set its `error` to `messageForError(err)` (if the dialog was closed meanwhile, do nothing).
  - Other errors with `confirmZero === true`: call `effects.onError(messageForError(err))`.
- **Zero confirm:** `confirmZero()` re-runs the stored target/input with `confirmZero: true` (fresh `request_id`, `confirm_zero: true`), clears `zeroConfirm` and pending intent when it settles (success or error). `dismissZero()` clears both without sending.
- **Remove target (dialog):** runs the matching delete with a fresh request id; success closes target; failure sets `target.error` and keeps it open.
- **Direct removes:** `removeDraftItemDiscount(itemId)`, `removeCommittedItemDiscount(id)`, `removeBillDiscount(explicitCheckId?)`, `removeDraftBillDiscount()`; each mints a request id, tracks pending, and routes failures to `effects.onError(message)` without opening/touching a dialog. `removeBillDiscount` without explicit id routes via `resolveBillDiscountTarget` (CHECK → delete check, DRAFT → delete draft bill, else no-op).
- **Session switch:** `sync` resets `target`, `zeroConfirm`, pending intent, `isPending`, increments generation on `activeSessionId` change; late command completions from the old generation write nothing and call no effect.
- **`isModalOpen`:** `target !== null || zeroConfirm !== null`.

### 6.2 Session Corrections state machine

- **Cancel:** `requestCancel(surface)` stores `{ surface, action }` only when `activeSessionId` exists and `cancelActionFor(session, surface)` is non-null. `confirmCancel()` runs the stored action:
  - `abandon-takeaway`: `abandon(surface === "check" ? "CUSTOMER_LEFT" : "CUSTOMER_REQUEST")`, then `effects.clearSession()`.
  - `clear-draft`: `clearDraft()`.
  - `abandon-table`: capture `hadTables = (session?.tables?.length ?? 0) > 0`; `abandon("CUSTOMER_REQUEST")`; `hadTables ? effects.leaveToFloor() : effects.clearSession()`.
  On failure call `effects.onError(messageForError(err))`; always dismiss the confirm afterward (current behavior).
- **Withdraw:** `requestWithdraw()` opens only when `activeSessionId` and `canWithdrawRound(session, sendError)`. `confirmWithdraw(reason, note)` runs `withdrawRound(reason, note)`: success calls `effects.clearSendError()` and closes; failure keeps the dialog open and calls `onError`.
- **Cancel unit:** `requestCancelUnit(unit)` opens when `activeSessionId` and `unit.id`. `confirmCancelUnit(reason, note)` runs `cancelUnit(unit.id, reason, note)`: success builds `buildCancellationPrintInput(context.session, unit, reason, note)`, calls `print.autoPrintCancellationTicket(input)`, and when `print.canPrintKitchen` calls `print.showPostCancelBanner(unit.item_name ?? "món", input)`; closes the dialog. Failure keeps the dialog open and calls `onError`.
- **Merge:** `openMerge()` opens when `activeSessionId` exists; `closeMerge()` closes. `confirmMerge(intoSessionId)` runs `merge(intoSessionId)`: success closes and calls `effects.switchSession(intoSessionId)`; failure keeps the dialog open and calls `onError`. The adapter polls `useActiveSessions(state.mergeOpen)` and derives candidates; `PosView` renders the dialog only while `isDineIn`.
- **Change tables:** `openChangeTables()` / `closeChangeTables()`; `changeTablesOpened(sessionId)` calls `effects.switchSession(sessionId)` then closes.
- **Pending & reset:** shared in-flight counter powers `isPending` for dialog buttons; `sync` resets all dialogs, pending, generation on `activeSessionId` change; late completions from the old generation do not mutate state, call `onError`, or switch/clear the pointer. `isModalOpen` is true when any of cancel/withdraw/cancel-unit/merge/change-tables is open.

### 6.3 Print Feedback state machine

Implemented per §3 timer rules, with `getState` returning a stable object (new object only on change), `isModalOpen: false`, and `hasBanner` computed from non-null banners. `sync` first call records `activeSessionId`/`isPaymentDialogOpen` without resetting; later `activeSessionId` changes reset banners, clear both timers, increment generation, record the current payment-dialog flag, and emit. A closed→open payment dialog transition cancels the post-submit timer and clears `paidReceipt`; an open→closed transition with a post-submit banner starts a fresh 12 s timer. Print port calls are fire-and-forget (`void promise.then(...)`), and promise callbacks check generation before writing state. All `.then` success handlers swallow rejections from fake/print adapters so printing can never break settlement.

### 6.4 Shared panel controls and total breakdown

- Replace the inline bill discount JSX in `DineInPanel`, `CheckPanel`, `DraftPanel` with `BillDiscountControl`; replace committed-line manual discount JSX in `DineInPanel` and `CheckPanel` with `ItemDiscountControl`. Preserve conditions for showing controls (`showBillDiscountControl`, `canEditDiscounts && onEditBillDiscount`, `canEditCheckItem`).
- Replace the footer/summary totals markup in all three panels with `CheckTotalBreakdown`:
  - Draft: `subtotal={draftSubtotalVnd}`, lines when `showEstimate`, rows `[Dự kiến phải trả (total success, divider), Bill sau khi thêm món (secondary)]` or `[Tổng cộng (total success, divider)]`.
  - DineIn: stranded + bill control above; `subtotal=totalBaseCharge` + `deductions` when `hasAnyCheckDiscounts` with rows `[Phải trả (total, tone warning when owed > 0 else foreground, divider), Còn phải thu (secondary, tone, weight bold) when totalApplied > 0]`; `Dự kiến phải trả (total success, dimmed)` when `nothingBilledYet`; else `Còn phải thu (total, warning/foreground)`.
  - Check: bill control above; `subtotal=base_charge` + `deductions` when `showCheckDiscounts`; settled rows `[Phải trả (totalCompact, divider) when discounted, Đã thu (secondary), Tiền thối (total success, divider)]`; unsettled discounted rows `[Phải trả (total warning, divider), Còn phải thu (secondary warning, bold) when totalApplied > 0]`; else `Còn phải thu (total warning)`.
- Keep all aria/role/text content intact; component tests cover controls and breakdown variants.

### 6.5 PosView wiring and panel rendering

- Create `printFeedbackRef`, call `useOrderSettlement` with `onSubmitted`/`onSettled` delegating to `printFeedbackRef.current`, then call `usePrintFeedback` with `isPaymentDialogOpen: settlement.isPaymentOpen`, a port built from `operationalPrint`/`customerBillPrint`, and assign `printFeedbackRef.current`.
- `useManualDiscountWorkflow({ activeSessionId, session, onError: setErrorMessage })`; `useSessionCorrections({ activeSessionId, session, sendError: settlement.sendError, clearSession, leaveToFloor, switchSession, clearSendError: settlement.clearSendError, onError: setErrorMessage, print: { canPrintKitchen: operationalPrint.canPrintKitchen, autoPrintCancellationTicket: (input) => void operationalPrint.autoPrintCancellationTicket(input), showPostCancelBanner: (itemName, input) => printFeedback.showPostCancel(itemName, input) } })`.
- Mount dialogs from handle state:
  - `ManualDiscountDialog` from `manualDiscount.target`; `ZeroDiscountConfirmDialog` from `manualDiscount.zeroConfirm` (manual) and existing settlement zero-confirm dialog remains.
  - `ChangeTablesDialog` from `sessionCorrections.isChangeTablesOpen && (isDineIn || !session)` with `onOpened: (id) => sessionCorrections.changeTablesOpened(id)`; `MergeSessionDialog` from `sessionCorrections.isMergeOpen && isDineIn ? session : null` with `candidates={sessionCorrections.mergeCandidates}`; `ConfirmActionDialog` from `sessionCorrections.cancelRequest` (copy via `confirmCopyFor(cancelRequest.action, session)`); `WithdrawRoundDialog` from `sessionCorrections.withdrawOpen`; `CancelUnitDialog` from `sessionCorrections.cancelUnit`.
  - Floating post-submit / post-cancel banners and PaymentDialog quick actions use `printFeedback.postSubmit` / `postCancel` / `paidReceipt` and its actions (`dismissPostSubmit`, `printPostSubmitKitchen`, `printPostSubmitLabels`, `dismissPostCancel`, `printPostCancelTicket`, `printPaidReceipt`). `DineInPanel`/`CheckPanel` `onPrintReceipt` keeps the dine-in paid-banner branch via `printFeedback.paidReceipt` + `printFeedback.printPaidReceipt()`; `receiptPrinted` from `printFeedback.paidReceipt?.printed ?? false`.
  - Panel callbacks from Manual Discount: edit draft item → `manualDiscount.editDraftItem`; remove draft item → `void manualDiscount.removeDraftItemDiscount(id)`; committed item edit/remove → `editCommittedItem` / `removeCommittedItemDiscount`; bill edit/remove → `editBill` / `removeBillDiscount`; draft bill remove → `removeDraftBillDiscount`. When the shift is closed, pass `undefined` for editing callbacks exactly as before.
  - Panel corrections callbacks: cancel → `sessionCorrections.requestCancel`; withdraw → `requestWithdraw`; cancel unit → `requestCancelUnit`; change tables → `openChangeTables`; merge → `openMerge`.
- Replace `orderPanel = <PosOrderPanel .../>` with direct conditional rendering of `DineInPanel` / `CheckPanel` / `DraftPanel` with the same props the old pass-through forwarded.
- Hotkey `blocked` uses the compact flags per §3.
- Remove old inline state, callbacks, timer effects, `isBannerForSession`, and `prevIsPaymentDialogOpenRef`.

### 6.6 Deleted files and moved tests

- Delete `components/pos-order-panel.tsx`, `components/pos-order-panel.test.tsx`; move their order-note visibility tests to `components/panel-order-note.test.tsx` rendering the three panels directly.
- Delete `api/use-manual-discount.ts`, `api/use-manual-discount.test.tsx`; the zero-confirm retry cases move into `manual-discount-workflow.test.ts` (fake commands recording request ids).
- Delete `hooks/use-change-tables.ts`, `hooks/use-merge-sessions.ts`; their reset/close behaviors are covered by `session-corrections.test.ts`.
- Move `resolveBillDiscountTarget` / `strandedDraftDiscount` / `zeroConfirmCheckForItem` tests from `lib/manual-discount.test.ts` into `manual-discount-workflow.test.ts`; keep validation/format/locking/zero-amount tests in `lib/manual-discount.test.ts`.
- Update `manual-discount-dialog.tsx` to import `CANCEL_UNIT`? No — it imports validation from `lib/manual-discount.ts` unchanged; `cancel-unit-dialog.tsx` imports `CANCEL_UNIT_REASONS` from `../api/session-corrections`; `use-session-actions.ts` imports `AbandonReason` type from `./session-corrections` (or defines it in core and re-imports).
- `pos-view.test.tsx`: mock the three new adapters with controllable handle state/actions (in addition to existing settlement/close-flow mocks), remove the moved `isBannerForSession` suite, and add wiring assertions that handle state opens the matching dialog/banner (manual discount dialog + zero confirm, cancel confirm with copy, withdraw/cancel-unit/merge/change-tables dialogs, post-submit/post-cancel banners) so the file tests PosView wiring beyond render smoke.

## 7. Test Strategy

All workflow tests instantiate the real framework-free core with in-memory/fake ports (`mintRequestId` counter, deferred promises, manual timer scheduler, fake print port) — no `mock.module`, no `renderToString` for workflow behavior, no axios adapter patching.

- **`manual-discount-workflow.test.ts`:** target routing/helpers; open/edit targets; submit success closes dialog, mints request id, carries `confirm_zero` only on confirm; submit failure keeps dialog with inline error; `DISCOUNT_ZERO_UNCONFIRMED` for CHECK and COMMITTED_ITEM closes dialog, computes displayed discount amount, `confirmZero` resends with `confirm_zero: true` and a new request id, clears on settle; zero retry failure routes to `onError`; `dismissZero` clears without sending; target remove success/error; direct removes route to correct commands and surface errors via `onError`; pending toggles; `isModalOpen`; Session switch resets target/zero/pending/generation and drops late completions.
- **`session-corrections.test.ts`:** cancel action mapping and each command path (abandon reasons, clear-draft, abandon-table leave-to-floor vs clear-session, error closes + toast); withdraw eligibility/success clears sendError/failure keeps dialog; cancel-unit success builds expected DTO (tables trimmed, reason note/label fallback, unit fields, CANCELLED state, null price), auto-prints, shows post-cancel banner only when `canPrintKitchen`, failure keeps dialog; merge open/confirm success switches Session/error keeps open; change-tables open/opened; pending/modalOpen; Session-switch resets dialogs and drops late results.
- **`print-feedback.test.ts`:** capability gating for `onOrderSubmitted`; auto-print result records kitchen keys; takeaway vs dine-in `onSettled` (paid receipt, post-submit condition, auto-print payloads, printed receipt/kitchen marking); `showPostCancel` clears post-submit and schedules 12 s dismiss; post-submit timer start/restart on printed-key update, pause while payment dialog open, fresh timer after close, dismiss cancels; paid-receipt cleared on dialog closed→open transition but not on initial open sync; Session switch resets all banners/cancels timers/drops late print results; print actions use reprint flags and record keys; `isBannerForSession`; `isModalOpen === false` / `hasBanner`.
- **Shared component tests:** new `manual-discount-controls.test.tsx` (bill/item states, disabled, harmless event args) and `check-total-breakdown.test.tsx` (row variants/tones/order); existing `discount-summary.test.tsx`, `check-panel.test.tsx`, `dine-in-panel.test.tsx`, `draft-panel.test.tsx` remain green (panel tests that traverse component trees expand the new pure control components where needed).
- **`panel-order-note.test.tsx`:** moves the deleted `pos-order-panel.test.tsx` order-note visibility cases onto direct panel renders.
- **`pos-view.test.tsx`:** routing/render states remain; new mocked-handle wiring tests cover dialogs/banners; `isBannerForSession` tests move to `print-feedback.test.ts`.

## 8. Verification

- Targeted while iterating:
  - `bun run --cwd apps/web test src/features/pos/api/manual-discount-workflow.test.ts`
  - `bun run --cwd apps/web test src/features/pos/api/session-corrections.test.ts`
  - `bun run --cwd apps/web test src/features/pos/api/print-feedback.test.ts`
  - `bun run --cwd apps/web test src/features/pos/components`
- Required after the last edit:
  - `bun run --cwd apps/web lint`
  - `bun run --cwd apps/web test`
  - `bun run --cwd apps/web build`
- Confirm no references remain to deleted files/symbols: `PosOrderPanel`, `use-change-tables`, `use-merge-sessions`, `use-manual-discount` (old hook), `executeManualDiscountSubmit`, `useManualDiscountMutations`; confirm `lib/manual-discount.ts` has no target-routing exports.
- Verify each issue "Done when" item against code and tests; confirm `git status` clean after commits.
