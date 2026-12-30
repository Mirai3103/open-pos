# Web Order Settlement Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Collapse takeaway and dine-in Check settlement, Order submission, zero-bill confirmation retry, Check-drift guarding, and per-intent request ids into one framework-free Order Settlement module plus a thin React adapter.

**Architecture:** `features/pos/api/order-settlement.ts` owns transient settlement state and orchestration behind `OrderSettlementCommands` (production: generated mutation hooks + `applySessionProjection`; tests: in-memory Sales adapter) and `OrderSettlementEffects` (audio, draft toast, `onSubmitted`, `onSettled`, `clearSession`). `features/pos/api/use-order-settlement.ts` is the thin React hook (`useSyncExternalStore`); `PosView` mounts `PaymentDialog` directly with its state. Old hooks, id modules, and `PosPaymentDialog` are deleted.

**Tech Stack:** TypeScript, React 19, TanStack Query v5, Bun test.

**Spec:** `docs/superpowers/specs/2026-12-30-web-order-settlement-design.md`

## Global Constraints

- `apps/web` only; no server/android/guest changes, no generated-client edits, no new dependencies, no printing-controller edits.
- ADR-053: React Query remains authoritative for Order Draft, Check, Payment, and Session projections; the module owns only transient dialog/retry/idempotency state.
- ADR-088/090/091: audio is injected (`success`/`error`), printing attaches via `onSubmitted` and one `onSettled(SettlementOutcome)`; printing/audio callbacks must never break the money path.
- One `OrderSettlementState` shape for both modes; a Session/mode switch resets every field, id, snapshot, and pending zero intent, and drops late async results from the old generation.
- Delete `use-checkout.ts`, `use-dine-in.ts`, `checkout-ids.ts`, `dine-in-ids.ts`, `pay-request-id.ts`, `pos-payment-dialog.tsx` and their tests completely: no shims, aliases, or re-exports.
- Manual-discount zero confirmation stays in `executeManualDiscountSubmit` / `PosView`'s Manual Discount dialog; only `isZeroDiscountUnconfirmedError` is shared.
- Do not refactor the rest of `PosView` or the panels (#97 follows); `PosOrderPanel` only swaps `checkout`/`dineIn` props for `settlement`.

## Review Focus

1. A Session switch while the dialog is open, mid-payment, or mid-send leaves no dialog/error/result/zero-confirm/request-id state from the old Session, and a late async completion from the old generation writes no state into the new Session.
2. A Check that drifts after the dialog opened (different id or changed balance) is never charged at the displayed total in either mode: confirm refuses with `STALE_PAYMENT_TOTAL_MESSAGE`, re-captures the total, drops the pay intent, and the next confirm uses a fresh pay id.
3. `DISCOUNT_ZERO_UNCONFIRMED` opens the confirmation without an error buzz; confirming resends with `confirm_zero: true` and a new commit `request_id`; dismissing keeps the pending intent retryable; 0 ₫ submit chirps only after the submit succeeded.
4. Request-id idempotency: retries of the same commit/submit/pay intent reuse their id; changed method/Check/balance or draft failure mints/resets appropriately; `NOTHING_TO_SUBMIT` is treated as submitted, invalidates the Session detail, and clears the submit id.
5. Takeaway settle with `onSettled` present suppresses the separate `onSubmitted` (single print batch), dine-in `onSettled` fires only when the Check settled, and a throwing callback does not fail the payment/result state.

## File Map

| File | Action | Responsibility |
|---|---|---|
| `apps/web/src/features/pos/api/order-settlement.ts` | Create | Framework-free Order Settlement core: state, ids, snapshot guard, both modes' flows |
| `apps/web/src/features/pos/api/order-settlement.test.ts` | Create | Behavioral tests with in-memory adapter + pure helpers |
| `apps/web/src/features/pos/api/use-order-settlement.ts` | Create | Thin React adapter: generated mutations, projection writes, effect/state subscription |
| `apps/web/src/features/pos/api/use-checkout.ts`, `use-dine-in.ts` and tests | Delete | Replaced by core + adapter |
| `apps/web/src/features/pos/lib/{checkout-ids,dine-in-ids,pay-request-id}.ts` and tests | Delete | Absorbed into core request-id rules |
| `apps/web/src/features/pos/components/pos-payment-dialog.tsx`, `.test.tsx` | Delete | `PosView` mounts `PaymentDialog` directly |
| `apps/web/src/features/pos/components/pos-view.tsx` | Modify | Mount unified settlement, one `PaymentDialog`, one settlement zero-confirm dialog, one `handleSettled` |
| `apps/web/src/features/pos/components/pos-order-panel.tsx`, `.test.tsx` | Modify | Take `settlement: OrderSettlementFlow` instead of `checkout`/`dineIn` |
| `apps/web/src/features/pos/api/use-manual-discount.ts` | Modify | Import `isZeroDiscountUnconfirmedError` from `order-settlement` |
| `apps/web/src/features/pos/components/pos-view.test.tsx` | Modify | Mock `../api/use-order-settlement` with the unified flow |

---

### Task 1: Framework-free Order Settlement core

**Review:** per-task — money

**Files:**
- Create: `apps/web/src/features/pos/api/order-settlement.ts`
- Create: `apps/web/src/features/pos/api/order-settlement.test.ts`

**Interfaces:**
- Produces everything under "Interface" in spec §5: `createOrderSettlement(deps)` returning `getState/subscribe/sync/openPaymentDialog/closePaymentDialog/confirmPayment/prepareQr/confirmQrPayment/sendToBar/submitOrder/finishPayment/nextCustomer/clearSendError/confirmZero/dismissZero`; `isPaymentSnapshotStale`, `isZeroDiscountUnconfirmedError`, `COMMITTED_TOTAL_CHANGED_MESSAGE`, `STALE_PAYMENT_TOTAL_MESSAGE`, `COMMIT_FAILURE_CODES` (12 codes pinned to `internal/sales/errors.go`), `SUBMIT_ALREADY_DONE_CODES` (`NOTHING_TO_SUBMIT`), types `SettlementMode`, `OrderSettlementContext`, `OrderSettlementCommands`, `SettlementOutcome`, `OrderSettlementEffects`, `OrderSettlementState`, `OrderSettlement`, `OrderSettlementDeps`, `PaymentSnapshot`.
- Consumes `derivePosPhase`/`selectOpenCheck`/`findCheckById`/`listLiveChecks`/`hasUnsubmittedWork`/`hasMultipleOpenChecks` from `../lib/phase`, `canCollect`/`planSendToBar`/`deriveDineInStatus` from `../lib/dine-in`, `draftExpectedChargeVnd` from `../lib/discounts`, `zeroConfirmDiscountAmountVnd` from `../lib/manual-discount`, `latestPaymentChangeDue` from `../lib/payment`, `findNewlySubmittedOrderId` from `@/features/printing/use-operational-print`, `ApiError` from `@/lib/unwrap`, `messageForError` from `@/lib/error-messages`, `newRequestId` from `@/lib/command`.

- [ ] **Step 1: Write the failing behavioral suite in `order-settlement.test.ts`**

Build an in-memory Sales adapter implementing `OrderSettlementCommands` over a mutable `SalesServiceSessionResponse`: `commitDraft` freezes an editable draft into a Check (throws `ApiError(409, "DISCOUNT_ZERO_UNCONFIRMED")` when a discount makes the charge 0 and `confirm_zero` is not true; a 0 ₫ commit settles the Check immediately), `payCash`/`payManualQr` settle an OPEN Check and append a Payment (`change_due_vnd = tendered - applied` for cash, 0 for QR), `submitOrder` marks unsubmitted allocations submitted and appends an Order + Preparation Units (throws `NOTHING_TO_SUBMIT` when none), `invalidateSession` records the id. Record every call `{ command, requestId, payload }`; expose the latest `session()` and a `harness.sync()` that calls `settlement.sync({ ..., session: adapter.session() })`.

Write these cases (assert state, recorded calls/ids, and effect log):
- **Request-id rules:** commit retry after a thrown network error reuses its id; a Commit revalidation failure (`ApiError(409, "COMMIT_SIZE_REQUIRED")` etc.) clears the commit id and next attempt mints a new one; pay id is reused only for same `{checkId, balanceVnd, method}`, new for changed method or check/balance; submit id retained across failure, cleared after success and after `NOTHING_TO_SUBMIT`; `finishPayment` keeps an unlanded submit id.
- **Takeaway:** from `DRAFTING`, `openPaymentDialog` + `confirmPayment(200_000)` commits then pays cash (applied = committed balance, change due shown), chirps once, auto-submits, calls `onSettled` with `serviceMode: "TAKEAWAY"`, `submittedOrderId`, `submitSucceeded: true`, and suppresses `onSubmitted`; cash against an already committed Check pays without commit; `prepareQr` commits and shows the committed balance without paying, then `confirmQrPayment` pays Manual QR and auto-submits; `confirmQrPayment` on `DRAFTING` is a no-op.
- **Zero-bill (takeaway):** `confirmPayment(0)` and `prepareQr()` on a zero-estimate draft whose commit settles at 0 ₫ show `paidAmountVnd: 0`/`paidMethod: "CASH" | "MANUAL_QR"` before submit, submit, chirp only when submit succeeds; no payment call is made.
- **Total changed:** commit returns a balance different from the draft estimate → `paymentError === COMMITTED_TOTAL_CHANGED_MESSAGE`, `paymentTotalVnd` shows the committed balance, no `payCash`/`payManualQr`/`submit` call; the next confirm pays the committed balance.
- **Zero-unconfirmed retry:** commit refusal opens `zeroConfirm { discountAmountVnd }` (no error buzz); `confirmZero()` sends `confirm_zero: true` with a new commit request id then continues cash/QR; `dismissZero()` clears the prompt; same for a dine-in `sendToBar` refusal (resends commit with `confirm_zero: true` and a new id, then submits).
- **Dine-in:** `sendToBar` commits the round then submits (onSubmitted fires with new order id, chirp once); a submit network failure sets `sendError`, keeps ids for retry; a commit revalidation failure calls `onDraftError`, clears the commit id, sets no `sendError`; `openPaymentDialog` only when `canCollect`; `confirmPayment`/`confirmQrPayment` pay the open Check and call `onSettled` only when the paid Check is settled (`state === "SETTLED"` or balance 0; a fake command returning OPEN with positive balance skips it), with `submitSucceeded: false`, `submittedOrderId: null`, `serviceMode: "DINE_IN"`; dine-in payment never commits or submits.
- **Stale-Check recovery (both modes):** open the dialog on a Check at 30,000; mutate the projection to 45,000 and `sync()`; `confirmPayment` (or `confirmQrPayment`) sets `paymentError = STALE_PAYMENT_TOTAL_MESSAGE`, `paymentTotalVnd = 45_000`, sends no payment; the next confirm sends `applied_amount_vnd: 45_000` with a fresh pay id. Cover takeaway committed-check dialog first with a failed prior payment attempt to prove the pay id changes after drift.
- **Session switch:** put dialog open/paying/error/change/paid result/send error/submit failed/zeroConfirm/ids non-default, then `sync` a different `activeSessionId` (and separately a different `mode` on the same id) → `getState()` equals the reset state and next operations mint fresh ids; a late resolution from an old-generation `confirmPayment` promise leaves the new Session's state untouched.
- **Effects/printing seam:** `onSubmitted` fires when `onSettled` is absent and is suppressed when present; `onSettled` gets `{ session, checkId, submittedOrderId, submitSucceeded, serviceMode }`; a throwing `onSubmitted`/`onSettled` does not reject the flow nor undo the paid state; `success`/`error` counts match (cash paid → success 1; commit failure → error 1, `onDraftError` once; zero-unconfirmed → error 0). Add a flow test wiring the real `createCustomerBillPrintController` with a fake `printBatch` and `autoPrintAfterSubmit` to `onSubmitted`/`onSettled`: takeaway cash pay+submit succeeds → one `["payment_receipt", "kitchen_ticket"]` batch when receipt auto-print on, `[["kitchen_ticket"]]` when off, `[["payment_receipt"]]` when submit fails, empty when auto-print off and submit fails; 0 ₫ and QR paths behave the same; dine-in pay prints `["payment_receipt"]` only.
- **Pure helpers:** `isPaymentSnapshotStale` cases (null capture, same check+balance, same check changed balance, different check, disappeared check); `isZeroDiscountUnconfirmedError` only true for `ApiError` with that code; `classifySendFailure` draft/done/retry; `STALE_PAYMENT_TOTAL_MESSAGE` is a user-facing non-code string; code sets are exact.

- [ ] **Step 2: Run the suite and confirm RED**

Run: `bun test apps/web/src/features/pos/api/order-settlement.test.ts` (from repo root; or `bun run --cwd apps/web test src/features/pos/api/order-settlement.test.ts`).
Expected: FAIL/module-not-found because `order-settlement.ts` does not exist yet.

- [ ] **Step 3: Implement `order-settlement.ts`**

Implement the exact interface and transitions from spec §5–§6.1–§6.4:
- internal `SettlementIds { commit, submit, pay: { id, method, checkId, balanceVnd } }`, `snapshot`, `pendingZero`, `generation`; `sync` resets on `mode + activeSessionId` change; async actions capture the generation and ignore post-await state writes/callbacks when it changed.
- `settleAfterCheckout(paid, checkId)` as in spec §6.1; `runSubmit` updates takeaway `submitStatus`/`submitError` and calls `feedback.error()` + `messageForError` on failure; `NOTHING_TO_SUBMIT` calls `commands.invalidateSession(sid)` and counts as success; order id from `findNewlySubmittedOrderId(previousOrderIds, submittedSession)` where `previousOrderIds` comes from the pre-submit context Session's `orders`.
- `finishPayment`, `nextCustomer`, `closePaymentDialog`, `openPaymentDialog` guards, `refuseIfStale`, `zeroConfirm` pending intents, and effects as specified.

- [ ] **Step 4: Run the suite and confirm GREEN**

Run: `bun test apps/web/src/features/pos/api/order-settlement.test.ts`.
Expected: PASS, 0 failures.

- [ ] **Step 5: Commit**

```bash
git add apps/web/src/features/pos/api/order-settlement.ts apps/web/src/features/pos/api/order-settlement.test.ts
git commit -m "refactor(web/pos): add framework-free Order Settlement module (#94)"
```

---

### Task 2: React adapter, PosView/PosOrderPanel wiring, and deletions

**Review:** per-task — money

**Files:**
- Create: `apps/web/src/features/pos/api/use-order-settlement.ts`
- Modify: `apps/web/src/features/pos/components/pos-view.tsx`
- Modify: `apps/web/src/features/pos/components/pos-order-panel.tsx`, `pos-order-panel.test.tsx`
- Modify: `apps/web/src/features/pos/api/use-manual-discount.ts`
- Modify: `apps/web/src/features/pos/components/pos-view.test.tsx`
- Delete: `apps/web/src/features/pos/api/{use-checkout,use-dine-in}.ts` and their `.test.ts` / `.flow.test.tsx`; `apps/web/src/features/pos/lib/{checkout-ids,dine-in-ids,pay-request-id}.ts` and their `.test.ts`; `apps/web/src/features/pos/components/pos-payment-dialog.tsx` and `.test.tsx`.

**Interfaces:**
- Consumes `createOrderSettlement` and all Task 1 exports; generates mutations via `usePostSalesServiceSessionsIdDraftCommit`, `usePostSalesChecksCheckIdPaymentsCash({ mutation: { meta: { sessionId } } })`, `usePostSalesChecksCheckIdPaymentsManualQr({ mutation: { meta: { sessionId } } })`, `usePostSalesServiceSessionsIdSubmit`; uses `applySessionProjection` from `./sales-session-command`; `playSuccessChirp`/`playErrorBuzz` from `@/lib/sound`; `isDineIn` from `../lib/dine-in`.
- Produces `useOrderSettlement(options): OrderSettlementFlow` and `UseOrderSettlementOptions` per spec §5.

- [ ] **Step 1: Create `use-order-settlement.ts`**

Call the four generated hooks each render; keep current `mutateAsync` wrappers + `sid` in a `runtimeRef` updated each render; create the settlement once with `useState(() => createOrderSettlement({ context, commands, effects }))` whose command/effect functions delegate through refs; `useEffect` calls `settlement.sync({ activeSessionId, session, isShiftOpen, mode: isDineIn(session) ? "DINE_IN" : "TAKEAWAY" })`; return `{ ...useSyncExternalStore(settlement.subscribe, settlement.getState), ...actions }`. Commands: commit `mutateAsync({ id, data: command })` → `applySessionProjection(queryClient, { write: { sessionId: id, response } })`; cash/QR `mutateAsync({ checkId, data: command })` → write under current `sid`; submit `mutateAsync({ id, data: command })` → write + `invalidate: ["sessionList"]`; `invalidateSession` → `applySessionProjection(queryClient, { invalidateSessionIds: [id] })`.

- [ ] **Step 2: Wire `pos-view.tsx` and `pos-order-panel.tsx`**

- Replace `useCheckoutFlow`/`useDineInFlow` with one `useOrderSettlement` call and one `settlement` value; replace `handleCheckoutSettled` + `handleDineInPaid` with `handleSettled(outcome: SettlementOutcome)` preserving the existing `paidReceiptBanner`, `postSubmitBanner`, `autoPrintAfterPayment` calls keyed by `outcome.serviceMode`.
- Update `isPaymentDialogOpen`, hotkey `blocked`, `onCheckout`/`onSubmit`/`onNextCustomer`/`dineIn.*` wiring, `canWithdrawRound(..., settlement.sendError)`, `settlement.clearSendError()`, `PosOrderPanel settlement={settlement}`.
- Mount `<PaymentDialog>` directly (spec §6.4) using `useStoreProfile`, `useSessionStore`, `usePaymentMethodStore`, `buildPaymentQr`, `withSnapshotAmount`, `paymentTableLabel`, `selectOpenCheck`, `settlement.paymentTotalVnd`, etc.; delete `PosPaymentDialog` import.
- Replace the two settlement `<ZeroDiscountConfirmDialog>` mounts with one driven by `settlement.zeroConfirm`, `settlement.isPaying || settlement.isSending`, `settlement.confirmZero`, `settlement.dismissZero`; keep the Manual Discount mount untouched.
- `PosOrderPanel`: replace `checkout`/`dineIn` props with `settlement: OrderSettlementFlow`, forwarding the same fields to `DineInPanel`/`CheckPanel`/`DraftPanel`; update pos-order-panel.test fixtures to pass a `settlement` object with those fields.
- `use-manual-discount.ts`: import `isZeroDiscountUnconfirmedError` from `./order-settlement`.

- [ ] **Step 3: Delete obsolete modules and update tests**

Delete the six production files and their tests listed above. Update `pos-view.test.tsx` to mock `../api/use-order-settlement` (exporting `useOrderSettlement` returning the unified flow fixture with all state fields and actions used by `PosView`). Remove any now-dangling imports/mocks; no aliases/re-exports remain.

- [ ] **Step 4: Run targeted tests**

Run: `bun test apps/web/src/features/pos/api/order-settlement.test.ts apps/web/src/features/pos/components/pos-view.test.tsx apps/web/src/features/pos/components/pos-order-panel.test.tsx apps/web/src/features/pos/components/payment-dialog.test.tsx apps/web/src/features/pos/api/use-manual-discount.test.tsx`.
Expected: PASS, 0 failures.

- [ ] **Step 5: Commit**

```bash
git add -A apps/web/src/features/pos docs/superpowers
git commit -m "refactor(web/pos): unify takeaway and dine-in settlement in Order Settlement (#94)"
```

---

### Task 3: Full verification and issue checklist

- [ ] **Step 1: Run required checks**

```bash
bun run --cwd apps/web lint
bun run --cwd apps/web test
bun run --cwd apps/web build
```

Expected: all exit 0; report exact pass counts.

- [ ] **Step 2: Confirm deletions and issue "Done when"**

- `grep -rn "useCheckoutFlow\|useDineInFlow\|PosPaymentDialog\|checkout-ids\|dine-in-ids\|pay-request-id\|use-checkout\|use-dine-in\|PAYMENT_DIALOG_RESET_STATE\|notifyDineInPaid" apps/web/src` returns nothing.
- One Order Settlement module handles Commit, Cash Payment, Manual QR Payment, and Submit for both modes; Session switch resets dialog state and stale-Check guards run in both modes; behavioral tests cover takeaway, dine-in, session switch, zero-bill retry, and stale-Check recovery via the in-memory adapter with no `renderToStaticMarkup`/axios patching in `order-settlement.test.ts`.
- `git status` is clean after commits.

- [ ] **Step 3: Commit any remaining docs/verification fixups, then push and open PR**

```bash
git push -u origin HEAD
gh pr create --repo Mirai3103/open-pos --base master --title "refactor(web/pos): unify Takeaway and Dine-In Check settlement (#94)" --body-file <pr-body>
```

PR body links `docs/superpowers/specs/2026-12-30-web-order-settlement-design.md` and `docs/superpowers/plans/2026-12-30-web-order-settlement.md`, includes `Closes #94`, key `[call]` decisions, and test evidence; then wait for CI and squash-merge once green.
