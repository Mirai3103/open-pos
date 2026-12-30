# Design Specification: Web Order Settlement module

- **Date:** 2026-12-30
- **Status:** Approved (owner delegated end-to-end)
- **Scope:** `apps/web` only — `features/pos/api/{order-settlement,use-order-settlement}.ts` (new), `features/pos/api/{use-checkout,use-dine-in}.ts` (deleted), `features/pos/lib/{checkout-ids,dine-in-ids,pay-request-id}.ts` (deleted), `features/pos/components/pos-payment-dialog.tsx` (deleted), and the minimal wiring in `features/pos/components/{pos-view,pos-order-panel}.tsx`, `features/pos/api/use-manual-discount.ts`, `features/pos/components/pos-view.test.tsx`, `features/pos/components/pos-order-panel.test.tsx`.
- **Related:** #94, #101, #95, ADR-053, ADR-088, ADR-090, ADR-091

## 1. Intent

Takeaway checkout and dine-in settlement duplicated the same four operations — Commit, Cash Payment, Manual QR Payment, and Submit — across `use-checkout.ts` and `use-dine-in.ts`, with three shallow request-id modules, three separate zero-discount dialog mounts, and a branching `PosPaymentDialog` pass-through. The duplication already caused a locality bug: `useDineInFlow` reset all six payment-dialog fields on a Session switch while `useCheckoutFlow` reset only ids/zero-confirm/submit state, leaving dialog/payment fields from the previous Session; and the Check-drift guard existed only for dine-in.

This change collapses all of it into one deep, framework-free Order Settlement module (`features/pos/api/order-settlement.ts`) parameterized by service mode, behind a small command port (`OrderSettlementCommands`: HTTP + React Query in production, in-memory in tests) and a small effects port (`OrderSettlementEffects`: audio, draft toast, submit/settle callbacks, clear-session). A thin React adapter (`use-order-settlement.ts`) owns only the generated mutation hooks, query-cache reconciliation, and the `useSyncExternalStore` subscription. `PosView` mounts `PaymentDialog` directly with the unified state.

## 2. Goals, Non-Goals, Anti-Goals

### Goals

1. One Order Settlement module handles Commit, Cash Payment, Manual QR Payment, and Submit for both takeaway and dine-in.
2. Service Session switches (and mode switches) reset every transient settlement field and every request id in both modes; in-flight operations from the previous Session do not write state into the new one.
3. The Check-drift guard runs identically in both modes: the payment dialog displays the Check balance captured when the dialog opened (or committed), and confirm refuses with `STALE_PAYMENT_TOTAL_MESSAGE` when the live Check id or balance moved, re-capturing the new total before allowing a retry.
4. Request-id rules live in one place for both modes: commit, submit, and pay ids are retained across retries of the same intent and reset when the intent changes.
5. `PosPaymentDialog`, `checkout-ids.ts`, `dine-in-ids.ts`, and `pay-request-id.ts` are deleted; `use-checkout.ts` and `use-dine-in.ts` are replaced by the core module and its React adapter.
6. Behavioral tests cover takeaway, dine-in, Session switch, zero-bill retry (`DISCOUNT_ZERO_UNCONFIRMED`), and stale-Check recovery through an in-memory command adapter, without `renderToStaticMarkup` and without monkey-patching `axiosInstance.defaults.adapter`.
7. ADR-053 stays intact: React Query remains the authority for Order Draft, Check, Payment, and Session projections; the module owns only transient dialog, retry, and idempotency state. ADR-088/090/091 printing and audio attachment points are preserved through one injected effects port.

### Non-Goals

- No server, Android, guest-app, generated-client, dependency, or business-rule changes.
- No change to printing controllers (`features/printing/**`), manual-discount mutations, panels' internal UI (`DraftPanel`, `CheckPanel`, `DineInPanel`), or the rest of `pos-view.tsx` (#97 follows).
- No new state-management library, no Zustand projection, no DOM/hook test harness dependency.

### Anti-Goals

- A Session switch must never leave a payment dialog open, a paying/sending flag set, an error/change/result value shown, or a zero-confirm prompt pending from the previous Session.
- A retry must not mint a new `request_id` for the same logical command, and a changed payload/Check/method must not reuse one (the server would answer `REQUEST_CONFLICT` or replay an unrelated result).
- A confirm must never charge a Check total the cashier did not see on screen after the Check drifted.
- Audio or printing callbacks must never break the money path; zero-bill settlement must chirp only when the submit reached the bar.
- Manual-discount zero confirmation must not be churned into a second shared dialog protocol.

## 3. Constraints & Decisions

- **ADR-053 is intact:** the settlement core stores no Session projection; every command returns the authoritative `SalesServiceSessionResponse`, and the production adapter writes/invalidate it through `applySessionProjection` (React Query). Transient UI/dialog/retry/idempotency state lives in the module.
- **ADR-088 / ADR-090 / ADR-091 are intact:** the settlement module does not import printing or audio modules. Its effects port exposes the attachment points; the React adapter supplies the real chirp/buzz, and `PosView` wires `onSubmitted` and `onSettled` to the existing printing controllers/controllers' banners unchanged.
- **#101 is intact:** the production adapter uses the generated mutation hooks and `applySessionProjection`; pay-check/pay-manual-QR hooks keep `meta: { sessionId }` so #95's `MutationCache` 409 reconciliation still fires. `use-manual-discount.ts` keeps using `applySessionProjection` and imports only the shared `isZeroDiscountUnconfirmedError` predicate.
- **[call] Manual-discount zero-bill confirmation stays with the Manual Discount workflow.** `executeManualDiscountSubmit` / `useManualDiscountMutations` keep their own `onZeroConfirm({ discountAmountVnd, retry })` callback shape and `PosView` keeps its Manual Discount `ZeroDiscountConfirmDialog` mount. Only the pure `isZeroDiscountUnconfirmedError` predicate is shared, because the settlement seam handles Commit-time zero confirmations (cash, QR prepare, dine-in send) whose retry must also re-enter commit. Folding the manual-discount retry callback into the settlement seam would create a third pending-intent shape and churn the Manual Discount module owned by #97.
- **[call] Printing and audio attach through one injected port.** `OrderSettlementEffects` has `success()` / `error()` (real chirp/buzz in the adapter, fakes in tests), `onDraftError(message)`, `onSubmitted(session, orderId)`, `onSettled(outcome)`, and `clearSession()`. `onSettled` replaces both `onCheckoutSettled` (takeaway) and `onPaid` (dine-in) with one `SettlementOutcome { session, checkId, submittedOrderId, submitSucceeded, serviceMode }`. For takeaway it fires after the settled-Check submit decision (suppressing the separate `onSubmitted` exactly as before so ADR-091 prints receipt + kitchen in one batch); for dine-in it fires only when the paid Check is settled, with `submittedOrderId: null` and `submitSucceeded: false`. `PosView` routes the outcome by `serviceMode` to the existing `autoPrintAfterPayment` calls (`DINE_IN` vs `TAKEAWAY`) and banner state. Callback throws are swallowed; the money path never fails on printing/audio.
- **[call] Module split.** Framework-free core at `features/pos/api/order-settlement.ts` (no React, React Query, sound, or printing imports); thin React adapter at `features/pos/api/use-order-settlement.ts`. The core takes `OrderSettlementCommands` and `OrderSettlementEffects` and exposes `createOrderSettlement(deps)` returning `{ getState, subscribe, sync, ...actions }`. Tests instantiate the core directly with an in-memory adapter; the adapter is wired in `PosView` and mocked in `pos-view.test.tsx`.
- **[call] One transient state shape for both modes.**
  `OrderSettlementState = { isPaymentOpen, isPaying, paymentError, changeDueVnd, paidMethod, paidAmountVnd, paymentTotalVnd, isSending, sendError, submitStatus, submitError, zeroConfirm }`.
  `paymentTotalVnd` is the amount the dialog displays: the draft estimate while drafting takeaway, or the captured Check balance once a Check exists (both modes). `isSending`/`sendError` remain the dine-in send-to-bar status; `submitStatus`/`submitError` remain the takeaway post-payment/manual-submit status (the dine-in payment dialog therefore still shows no post-submit outcome). `sync(context)` updates the latest projection/context; when the Session identity (`mode + activeSessionId`) changes it resets the entire state to `RESET_STATE`, clears every request id, snapshot, and pending zero intent, increments a generation token so late async results from the old Session are dropped, and notifies subscribers.
- **[call] Context derives phase/status from the projection.** `OrderSettlementContext = { activeSessionId, session, isShiftOpen, mode }`; the core derives `PosPhase` via `derivePosPhase(session)` and dine-in status via `deriveDineInStatus(session)`, so callers cannot pass a phase that disagrees with the Session. `mode` is explicit (`isDineInSession(session) ? "DINE_IN" : "TAKEAWAY"` in the adapter) so tests can parameterize the module directly.
- **[call] Request-id rules are unified in the core.**
  - `commit`: minted on the first commit attempt of an intent; retained across retries and after a takeaway commit lands (so a retry before the projection refreshes replays the same commit); cleared on `finishPayment`, Session switch, or a Commit revalidation failure (`COMMIT_FAILURE_CODES`); cleared after a dine-in send's commit lands (`commitDone`) because the next round is a new intent. `confirmZero()` always mints a fresh commit id before resending with `confirm_zero: true`.
  - `submit`: minted on first submit attempt; retained across failures; cleared when the submit lands or answers `NOTHING_TO_SUBMIT`.
  - `pay`: keyed by `{ checkId, balanceVnd, method }`; reused only when all three match (a retry of the same method against the same Check balance). A different method, Check, or balance mints a new id; a stale Check re-capture clears the pay intent. `finishPayment` clears commit + pay ids and keeps an unlanded submit id; the next customer resets all ids.
- **[call] Stale-Check guard.** `openPaymentDialog` captures a `PaymentSnapshot { checkId, balanceVnd }` when an OPEN Check exists (dine-in always; takeaway when `AWAITING_PAYMENT`) and sets `paymentTotalVnd` from it; for takeaway in `DRAFTING` it captures no snapshot and sets the estimate from `draftExpectedChargeVnd(session.draft)`. After a takeaway Commit inside `confirmPayment` / `prepareQr`, the committed balance becomes the snapshot and `paymentTotalVnd` (including the `total-changed` branch, which sets `COMMITTED_TOTAL_CHANGED_MESSAGE` and posts no payment). Before Cash or Manual QR payment in either mode, `refuseIfStale` compares the live Check with the snapshot via `isPaymentSnapshotStale`: when stale (different/absent Check or changed balance), it re-captures the live Check (or clears the snapshot), updates `paymentTotalVnd`, clears the pay intent, sets `paymentError = STALE_PAYMENT_TOTAL_MESSAGE`, and returns without posting a payment. The cashier then confirms the new total.
- **[call] Zero-bill confirmation is a pending-intent retry.** `zeroConfirm` state drives the single settlement `ZeroDiscountConfirmDialog` mount in `PosView`. A Commit refused with `DISCOUNT_ZERO_UNCONFIRMED` stores a pending intent (`{ kind: "cash", tenderedVnd }`, `{ kind: "qr" }`, or `{ kind: "send" }`) and `{ discountAmountVnd: zeroConfirmDiscountAmountVnd(session) }` without playing the error buzz. `confirmZero()` mints a fresh commit id and re-runs that intent with `confirm_zero: true`; `dismissZero()` drops the pending intent. Dismissing does not disturb the retained commit id, so a later unconfirmed send retries the same intent and is refused the same way.
- **[call] Failure routing.** `COMMIT_FAILURE_CODES` close the payment dialog (or keep the dine-in panel on the draft), clear the commit id, and call `onDraftError(message)`. Other payment/collect failures set `paymentError`; dine-in send failures set `sendError` unless draft-classified. All real failures play `error()`; zero-unconfirmed does not. `SUBMIT_ALREADY_DONE_CODES` (`NOTHING_TO_SUBMIT`) is treated as submitted: the Session detail is invalidated through the commands port, the submit id is cleared, and no buzz sounds.
- **Deletion:** `features/pos/api/use-checkout.ts`, `use-dine-in.ts`, `features/pos/lib/checkout-ids.ts`, `dine-in-ids.ts`, `pay-request-id.ts`, `features/pos/components/pos-payment-dialog.tsx`, and their test files are deleted. No shims, aliases, or re-exports remain. `PosOrderPanel` takes one `settlement: OrderSettlementFlow` prop instead of `checkout` + `dineIn`; panels keep their own props.

## 4. Approaches

| Approach | Trade-off |
|---|---|
| **A. Framework-free state machine + command/effects ports + thin React adapter (chosen)** | One module owns both modes' orchestration, ids, snapshots, zero-confirm retry, and reset rules; behavioral tests run against an in-memory adapter with no DOM or axios patching. Cost: a small React adapter and `PosView` wiring for the payment dialog props. |
| B. Keep two React hooks and extract shared pure helpers | Minimal file churn, but the hooks still duplicate state, effects, and reset logic, and tests still need a React render harness. Rejected: keeps the locality bug class. |
| C. Reducer + React `useReducer` with command thunks in components | Testable reducer, but async orchestration (commit→pay→submit, retry ids, snapshot guards) leaks back into the hook; tests of the real behavior still need React. Rejected. |
| D. Put settlement state in Zustand | Rejected by ADR-053's spirit (transient dialog state is fine in React, but a store adds a second source without benefit). Rejected. |

## 5. Interface

`apps/web/src/features/pos/api/order-settlement.ts`:

```ts
export type SettlementMode = "TAKEAWAY" | "DINE_IN";

export interface OrderSettlementContext {
  activeSessionId: string | null;
  session: SalesServiceSessionResponse | null;
  isShiftOpen: boolean;
  mode: SettlementMode;
}

export interface OrderSettlementCommands {
  commitDraft(
    sessionId: string,
    command: { request_id: string; confirm_zero?: boolean },
  ): Promise<SalesServiceSessionResponse>;
  payCash(
    checkId: string,
    command: { request_id: string; applied_amount_vnd: number; cash_tendered_vnd: number },
  ): Promise<SalesServiceSessionResponse>;
  payManualQr(
    checkId: string,
    command: { request_id: string; applied_amount_vnd: number; receipt_observed_in_bank_app: true },
  ): Promise<SalesServiceSessionResponse>;
  submitOrder(
    sessionId: string,
    command: { request_id: string },
  ): Promise<SalesServiceSessionResponse>;
  /** Marks the Session detail stale (react-query invalidation in production). */
  invalidateSession(sessionId: string): void;
}

export interface SettlementOutcome {
  session: SalesServiceSessionResponse;
  checkId: string;
  submittedOrderId: string | null;
  submitSucceeded: boolean;
  serviceMode: SettlementMode;
}

export interface OrderSettlementEffects {
  success(): void;
  error(): void;
  onDraftError(message: string): void;
  onSubmitted?(session: SalesServiceSessionResponse, submittedOrderId: string): void;
  onSettled?(outcome: SettlementOutcome): void;
  clearSession?(): void;
}

export interface OrderSettlementState {
  isPaymentOpen: boolean;
  isPaying: boolean;
  paymentError: string | null;
  changeDueVnd: number | null;
  paidMethod: PaymentMethod | null;
  paidAmountVnd: number | null;
  paymentTotalVnd: number;
  isSending: boolean;
  sendError: string | null;
  submitStatus: SubmitStatus;
  submitError: string | null;
  zeroConfirm: { discountAmountVnd: number } | null;
}

export interface OrderSettlement {
  getState(): OrderSettlementState;
  subscribe(listener: () => void): () => void;
  sync(context: OrderSettlementContext): void;
  openPaymentDialog(): void;
  closePaymentDialog(): void;
  confirmPayment(tenderedVnd: number): Promise<void>;
  prepareQr(): Promise<void>;
  confirmQrPayment(): Promise<void>;
  sendToBar(): Promise<void>;
  submitOrder(): Promise<void>;
  finishPayment(): void;
  nextCustomer(): void;
  clearSendError(): void;
  confirmZero(): Promise<void>;
  dismissZero(): void;
}

export interface OrderSettlementDeps {
  context: OrderSettlementContext;
  commands: OrderSettlementCommands;
  effects: OrderSettlementEffects;
  mint?: () => string;
}

export function createOrderSettlement(deps: OrderSettlementDeps): OrderSettlement;

export interface PaymentSnapshot {
  checkId: string;
  balanceVnd: number;
}

export function isPaymentSnapshotStale(
  captured: PaymentSnapshot | null,
  current: { id?: string | null; balance_vnd?: number | null } | null | undefined,
): boolean;

export const COMMITTED_TOTAL_CHANGED_MESSAGE: string;
export const STALE_PAYMENT_TOTAL_MESSAGE: string;
export const COMMIT_FAILURE_CODES: Readonly<Record<string, true>>;
export const SUBMIT_ALREADY_DONE_CODES: Readonly<Record<string, true>>;
export function isZeroDiscountUnconfirmedError(err: unknown): boolean;
```

`apps/web/src/features/pos/api/use-order-settlement.ts`:

```ts
export interface UseOrderSettlementOptions {
  activeSessionId: string | null;
  session: SalesServiceSessionResponse | null;
  isShiftOpen: boolean;
  onDraftError: (message: string) => void;
  onSubmitted?: (session: SalesServiceSessionResponse, submittedOrderId: string) => void;
  onSettled?: (outcome: SettlementOutcome) => void;
  clearSession: () => void;
}

export type OrderSettlementFlow = OrderSettlementState &
  Omit<OrderSettlement, "getState" | "subscribe" | "sync">;

export function useOrderSettlement(options: UseOrderSettlementOptions): OrderSettlementFlow;
```

## 6. Implementation

### 6.1 State transitions

- `openPaymentDialog()`: dine-in requires `canCollect(deriveDineInStatus(session))`; takeaway requires an open shift when drafting, phase `DRAFTING` with draft items or `AWAITING_PAYMENT` without multiple open Checks. Captures the snapshot and `paymentTotalVnd` as described in §3, clears `paymentError`/`changeDueVnd`/`paidMethod`/`paidAmountVnd`, sets `isPaymentOpen`.
- `confirmPayment(tenderedVnd)`:
  - takeaway: if drafting, commit with the retained/minted commit id (`confirm_zero` on retry); zero-settled commit shows a `CASH` 0 ₫ result and goes through `settleAfterCheckout`; `total-changed` updates the snapshot/total and sets `COMMITTED_TOTAL_CHANGED_MESSAGE`; otherwise refuse stale or pay the captured Check balance (`applied_amount_vnd` from the projection, `cash_tendered_vnd` from the cashier), show `CASH` result with `changeDueVnd` from `latestPaymentChangeDue`, `success()`, then `settleAfterCheckout`.
  - dine-in: refuse stale, pay the open Check's balance with the keyed pay id, show the `CASH` result, `success()`, and `onSettled` when the paid Check is settled (or missing).
- `prepareQr()` (takeaway `DRAFTING`, not paying): commit with the retained/minted id; if the commit leaves an open Check, snapshot it and show its balance for the QR; if it settles at 0 ₫ with unsubmitted work, show the `MANUAL_QR` 0 ₫ result and call `settleAfterCheckout` (chirp only if submit succeeded).
- `confirmQrPayment()`: both modes refuse stale first; takeaway requires `AWAITING_PAYMENT`, dine-in requires `canCollect`; records the full open-check balance with `MANUAL_QR`, `receipt_observed_in_bank_app: true`, shows the `MANUAL_QR` result (`changeDueVnd: 0`), `success()`, then takeaway `settleAfterCheckout` or dine-in `onSettled` when settled.
- `sendToBar()` (dine-in): `planSendToBar` decides commit and/or submit. Commit uses the retained/minted commit id and clears it on success; submit uses the submit id, treats `NOTHING_TO_SUBMIT` as done + invalidates the Session, then `success()` and `onSubmitted`. Failures route through zero-confirm, `sendError`, or `onDraftError` (clearing the commit id).
- `submitOrder()` (takeaway, phase `AWAITING_SUBMIT`, not already submitting): runs the shared submit path, `success()` when it succeeded.
- `settleAfterCheckout(paid, checkId)`: returns early if an open Check remains; otherwise submits when `hasUnsubmittedWork(paid)` with `suppressOnSubmitted: Boolean(effects.onSettled)`, then (on the same Session generation) invokes `onSettled` with `{ session: submitted?.session ?? paid, checkId, submittedOrderId, submitSucceeded, serviceMode }` and returns whether the submit succeeded. Used by takeaway cash/QR paths and dine-in send never (dine-in pays do not submit).
- `finishPayment()`: closes the dialog, clears change/error/result fields, snapshot, commit id and pay intent (keeps an unlanded submit id). `closePaymentDialog()` refuses while paying and clears only the dialog + error. `nextCustomer()` resets ids/paid/submit state/snapshot/pending zero and calls `clearSession()`. `clearSendError()` clears only `sendError`.
- `confirmZero()` / `dismissZero()` as in §3.

### 6.2 Stale guard and total display

- `paymentTotalVnd` is what `PaymentDialog` renders as `totalVnd`; for dine-in QR it is passed through `withSnapshotAmount(openCheck, paymentTotalVnd)` as before, and for takeaway `selectOpenCheck(session)` (or live check) builds the QR only once committed.
- `refuseIfStale` updates `paymentTotalVnd` and the snapshot so the dialog immediately shows the new total under `STALE_PAYMENT_TOTAL_MESSAGE`; the next confirm pays the re-captured Check.
- The same helper runs for cash and Manual QR in both modes whenever a snapshot exists.

### 6.3 Session locality

- `sync` compares `mode + activeSessionId`; on change it resets state to all-false/null/zero/idle/idle values, clears ids/snapshot/pending zero, increments `generation`, and emits.
- Every async action captures the generation at entry and checks it after each await before writing transient state or invoking UI effects; late results from a previous Session are dropped (the command itself already reconciled its own Session projection through the adapter).

### 6.4 React adapter and PosView wiring

- `use-order-settlement.ts` calls the four generated hooks (`usePostSalesServiceSessionsIdDraftCommit`, `usePostSalesChecksCheckIdPaymentsCash`, `usePostSalesChecksCheckIdPaymentsManualQr`, `usePostSalesServiceSessionsIdSubmit`), keeping `meta: { sessionId }` on the check-scoped ones. Command wrappers call `mutateAsync` and `applySessionProjection` exactly as the old hooks did (`write` for commit/pay/submit, `invalidate: ["sessionList"]` on submit, `invalidateSessionIds` for `NOTHING_TO_SUBMIT`). The settlement instance is created once with refs delegating to the current render's wrappers/effects; a `useEffect` calls `sync(...)` with the current `{ activeSessionId, session, isShiftOpen, mode }`; state comes from `useSyncExternalStore(settlement.subscribe, settlement.getState)`.
- `PosView` keeps one `settlement = useOrderSettlement({ activeSessionId, session, isShiftOpen, onDraftError: setErrorMessage, onSubmitted: handleOrderSubmitted, onSettled: handleSettled, clearSession })`. `handleSettled` replaces `handleCheckoutSettled` + `handleDineInPaid`: common `setPaidReceiptBanner`; `DINE_IN` calls `autoPrintAfterPayment({ session, serviceMode: "DINE_IN", checkId })`; `TAKEAWAY` keeps the post-submit banner condition and `autoPrintAfterPayment({ session, serviceMode: "TAKEAWAY", checkId, submittedOrderId, submitSucceeded })` + kitchen banner update.
- `PosView` mounts `<PaymentDialog>` directly with `isOpen={settlement.isPaymentOpen}`, `hotkeysDisabled={Boolean(settlement.zeroConfirm)}`, `totalVnd={settlement.paymentTotalVnd}`, `isCommitted={isDineIn || phase === "AWAITING_PAYMENT"}`, `isZeroBill={!isDineIn && phase === "DRAFTING" && settlement.paymentTotalVnd === 0}`, `isSubmitting={settlement.isPaying}`, snapshot QR (`withSnapshotAmount` for dine-in), `paidMethod/paidAmountVnd/submitStatus/submitError` from settlement, mode label/table label/QR from existing hooks (`useStoreProfile`, `useSessionStore`, `usePaymentMethodStore`, `buildPaymentQr`).
- One settlement `<ZeroDiscountConfirmDialog open={Boolean(settlement.zeroConfirm)} ... isPending={settlement.isPaying || settlement.isSending} onConfirm={() => void settlement.confirmZero()} onClose={settlement.dismissZero} />`; the Manual Discount mount stays.
- `PosOrderPanel` takes `settlement: OrderSettlementFlow` and forwards `sendError/isSending/sendToBar/openPaymentDialog/nextCustomer/submitOrder/submitStatus/submitError` to the existing panels unchanged.

### 6.5 Deleted files/symbols

- Delete `features/pos/api/use-checkout.ts`, `use-checkout.test.ts`, `use-checkout.flow.test.tsx`, `use-dine-in.ts`, `use-dine-in.test.ts`, `use-dine-in.flow.test.tsx`.
- Delete `features/pos/lib/checkout-ids.ts`, `checkout-ids.test.ts`, `dine-in-ids.ts`, `dine-in-ids.test.ts`, `pay-request-id.ts`, `pay-request-id.test.ts`.
- Delete `features/pos/components/pos-payment-dialog.tsx`, `pos-payment-dialog.test.tsx`.
- Remove exports only used by those modules (`CheckoutFlow`, `DineInFlow`, `PAYMENT_DIALOG_RESET_STATE`, `notifyDineInPaid`, `settleAfterCheckout`, `runCheckoutCashPayment`, `runCheckoutPrepareQr`, `useCommitDraft`, `usePayCash`, `usePayManualQr`, `useSubmitOrder`). `isZeroDiscountUnconfirmedError`, constants, and types are exported from `order-settlement.ts`.

## 7. Test Strategy

- New `apps/web/src/features/pos/api/order-settlement.test.ts` with an **in-memory Sales adapter** that implements `OrderSettlementCommands` over a mutable `SalesServiceSessionResponse`: commit freezes a draft into a Check (refusing with `DISCOUNT_ZERO_UNCONFIRMED` unless `confirm_zero`, zero-charge commits settle immediately), cash/QR payments settle the Check and append a Payment with change due, submit marks allocations submitted and adds an Order + Preparation Units (refusing with `NOTHING_TO_SUBMIT` when nothing is unsubmitted), and `invalidateSession` records the invalidation. The adapter records every command's `request_id` and payload. Tests sync the updated projection into the settlement exactly as the React adapter would.
- Coverage through that adapter:
  - **Takeaway:** cash from drafting (commit→cash→auto-submit→outcome), cash from an already-committed Check, Manual QR prepare (commit, shows balance) then QR confirm (pay→submit), 0 ₫ cash and 0 ₫ QR tabs (submit + chirp only on success, result before submit), `total-changed` guard (no payment posted), commit revalidation failure routes to `onDraftError` and clears the commit intent, `NOTHING_TO_SUBMIT` treated as submitted with invalidation, submit failure state on the result screen, manual `submitOrder`.
  - **Dine-in:** `sendToBar` commit+submit for a round, retry failure keeps commit/submit ids, draft failure clears commit id + `onDraftError`, `NOTHING_TO_SUBMIT`; `openPaymentDialog` guards (`canCollect`), cash collect and Manual QR collect settle the Check and call `onSettled` only when settled; `confirmPayment`/`confirmQrPayment` do not commit or submit; partial/unsettled payment skips `onSettled`.
  - **Session switch:** setting dialog open, paying, error, change, paid result, send error, submit failure, zero-confirm pending, and ids non-default, then syncing a different active session resets the entire state to reset values and mints fresh ids for the new Session; late completion from an old generation writes nothing.
  - **Zero-bill retry:** `DISCOUNT_ZERO_UNCONFIRMED` produces `zeroConfirm` with the discounted amount and no buzz; `confirmZero` resends with `confirm_zero: true` and a **new** commit `request_id`; `dismissZero` clears the prompt without losing the retained commit intent; both takeaway (cash + QR prepare) and dine-in send paths covered.
  - **Stale-Check recovery:** open dialog on a Check (balance 30k), drift the projection to a different balance/Check, confirm cash and QR in both modes → `STALE_PAYMENT_TOTAL_MESSAGE`, no payment sent, `paymentTotalVnd` re-captured, pay id dropped; next confirm pays the new balance with a new pay id; a prior failed payment attempt's id is not reused after drift.
  - **Request-id idempotency:** commit retry reuses id; pay retry same Check+balance+method reuses id, method change/check or balance change mints fresh; submit retry reuses id, success/done clears; `finishPayment` clears commit+pay but keeps unlanded submit.
  - **Effects/audio/printing seam:** fake `success`/`error` counts (no `mock.module("@/lib/sound")`), `onSubmitted` suppressed when `onSettled` present, `onSettled` outcome shape and serviceMode, callback throws swallowed, and a printing-flow test wiring the real `createCustomerBillPrintController` to `onSubmitted`/`onSettled` asserting the takeaway single-batch `["payment_receipt", "kitchen_ticket"]` behavior (auto-print on/off, submit success/fail, 0 ₫ and QR paths) and dine-in receipt-only print.
- Existing tests updated: `pos-view.test.tsx` mocks `../api/use-order-settlement` with the unified flow; `pos-order-panel.test.tsx` fixtures pass `settlement`; `payment-dialog.test.tsx` stays; `use-manual-discount.test.tsx` stays (import path change only).
- No `renderToStaticMarkup` and no `axiosInstance.defaults.adapter` monkey-patching in the new settlement tests.

## 8. Verification

- Run targeted tests while iterating: `bun test apps/web/src/features/pos/api/order-settlement.test.ts` (from repo root or `bun run --cwd apps/web test <path>`).
- Then the required checks after the last edit:
  - `bun run --cwd apps/web lint`
  - `bun run --cwd apps/web test`
  - `bun run --cwd apps/web build`
- Confirm no references remain to deleted files/symbols: `useCheckoutFlow`, `useDineInFlow`, `PosPaymentDialog`, `checkout-ids`, `dine-in-ids`, `pay-request-id`, `use-checkout`, `use-dine-in`, `PAYMENT_DIALOG_RESET_STATE`, `notifyDineInPaid`.
- Confirm every issue "Done when" item against code and tests; confirm `git status` clean after commits.
