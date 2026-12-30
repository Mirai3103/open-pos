# Web PosView Workflow Modules Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Extract Manual Discount, Session Corrections, and Print Feedback into deep Service Session-scoped workflow modules with compact handles, delete `PosOrderPanel` and the two shallow reset hooks, and share one Manual Discount control + Check total breakdown across the three POS panels.

**Architecture:** Framework-free cores in `features/pos/api/{manual-discount-workflow,session-corrections,print-feedback}.ts` own transient state, session-switch reset, pending/generation guards, and ports for Sales/Print/Timers. Thin React adapters (`use-*.ts`, `useSyncExternalStore`, generated hooks + `applySessionProjection`) wire them into `PosView`. Shared presentational components (`manual-discount-controls.tsx`, `check-total-breakdown.tsx`) remove duplicated markup from `DineInPanel`, `CheckPanel`, `DraftPanel`; `PosView` renders panels directly.

**Tech Stack:** TypeScript, React 19, TanStack Query v5, Bun test, oxlint.

**Spec:** `docs/superpowers/specs/2026-12-30-web-pos-view-workflows-design.md`

## Global Constraints

- `apps/web` only; no server/android/guest/generated-client/dependency changes; no printing controller or preference changes.
- ADR-053: React Query remains authoritative for Service Session/Draft/Check/Order projections; workflow modules own only ephemeral dialog/banner state, pending intents, and timers.
- Keep #94 `OrderSettlementFlow` untouched except `PosView` wiring through a `printFeedbackRef` to avoid a hook-order cycle.
- Keep #101 `useSessionActions` request-id/cache behavior; Session Corrections uses it as its Sales port.
- Every core handle exposes `getState/subscribe/sync`, resets on `activeSessionId` change with a generation guard, and reports `isModalOpen` (`false` for Print Feedback, which has no modal).
- No new test dependencies; workflow behavioral tests use fake ports/timers, no `mock.module` SSR workarounds or axios adapter patching.
- Delete `features/pos/components/pos-order-panel.tsx`, `api/use-manual-discount.ts`, `hooks/use-change-tables.ts`, `hooks/use-merge-sessions.ts` and their obsolete tests completely; no shims/aliases/re-exports.
- Move target routing out of `lib/manual-discount.ts`; keep validation/formatting/locking/`zeroConfirmDiscountAmountVnd` there.
- Do not re-wire `PosView` until all three modules exist and are green; the old inline code keeps working until the integration task.

## Review Focus

1. Session switch while a manual discount dialog, zero-confirm, cancel/withdraw/cancel-unit/merge dialog, or print banner is open resets all of that module's state and timers, and a late async completion/print result from the old generation writes nothing into the new Session.
2. Manual discount zero-confirm: `DISCOUNT_ZERO_UNCONFIRMED` shows the computed amount without a page error; `confirmZero` sends `confirm_zero: true` with a NEW `request_id`; failure routes to the page error and clears the prompt; dialog submit failure keeps the dialog with its inline error.
3. Cancel unit builds the exact cancellation DTO (session/tables/reason/unit fields/CANCELLED state), auto-prints, and shows the post-cancel banner only when kitchen printing is enabled; withdraw/merge/cancel-unit failures keep their dialogs open.
4. Print timers: post-submit and post-cancel dismiss at 12 s; post-submit timer resets when printed keys update, pauses while the payment dialog is open and starts a fresh 12 s timer after it closes; paid receipt has no timer, clears on dialog open transition and session switch.
5. Shared total/control markup preserves every label, amount, order, tone/color assertion, and never forwards the MouseEvent to panel discount callbacks (`DineInPanel`, `CheckPanel`, `DraftPanel`).

## File Map

| File | Action | Responsibility |
|---|---|---|
| `apps/web/src/features/pos/api/manual-discount-workflow.ts` | Create | Manual Discount core: target state, routing, commands, zero-confirm, pending/reset |
| `apps/web/src/features/pos/api/manual-discount-workflow.test.ts` | Create | Behavioral tests + moved routing/helper tests |
| `apps/web/src/features/pos/api/use-manual-discount-workflow.ts` | Create | React adapter: generated discount mutations + projection writes |
| `apps/web/src/features/pos/api/session-corrections.ts` | Create | Session Corrections core: cancel/withdraw/cancel-unit/merge/change-tables, DTO builder |
| `apps/web/src/features/pos/api/session-corrections.test.ts` | Create | Behavioral tests for corrections + DTO |
| `apps/web/src/features/pos/api/use-session-corrections.ts` | Create | React adapter: `useSessionActions` commands, active sessions polling |
| `apps/web/src/features/pos/api/print-feedback.ts` | Create | Print Feedback core: banner state, 12 s timers, print actions |
| `apps/web/src/features/pos/api/print-feedback.test.ts` | Create | Behavioral tests with fake print port + manual timer scheduler |
| `apps/web/src/features/pos/api/use-print-feedback.ts` | Create | React adapter: print controllers as port, filtered state |
| `apps/web/src/features/pos/components/manual-discount-controls.tsx` | Create | Shared `BillDiscountControl` + `ItemDiscountControl` |
| `apps/web/src/features/pos/components/manual-discount-controls.test.tsx` | Create | Control states + no-event-forwarding tests |
| `apps/web/src/features/pos/components/check-total-breakdown.tsx` | Create | Shared subtotal/deduction/total row renderer |
| `apps/web/src/features/pos/components/check-total-breakdown.test.tsx` | Create | Row variant/order/class tests |
| `apps/web/src/features/pos/components/{dine-in,check,draft}-panel.tsx` | Modify | Use shared controls + breakdown |
| `apps/web/src/features/pos/components/pos-view.tsx` | Modify | Wire the three adapters, render panels directly, dialog/banner mounts, hotkey guard |
| `apps/web/src/features/pos/components/pos-order-panel.tsx`, `.test.tsx` | Delete | Replaced by direct panels; order-note cases move |
| `apps/web/src/features/pos/components/panel-order-note.test.tsx` | Create | Moved order-note visibility cases |
| `apps/web/src/features/pos/api/use-manual-discount.ts`, `.test.tsx` | Delete | Absorbed by manual-discount workflow |
| `apps/web/src/features/pos/hooks/use-change-tables.ts`, `use-merge-sessions.ts` | Delete | Absorbed by session-corrections |
| `apps/web/src/features/pos/lib/manual-discount.ts`, `.test.ts` | Modify | Remove moved target routing/functions; keep validation/format/locking/zero-amount |
| `apps/web/src/features/pos/api/use-session-actions.ts`, `components/cancel-unit-dialog.tsx` | Modify | Constants/type move to `session-corrections.ts` |
| `apps/web/src/features/pos/components/pos-view.test.tsx` | Modify | Mock new adapters, remove moved `isBannerForSession` suite, add state→dialog/banner wiring tests |

---

### Task 1: Manual Discount workflow core, adapter, and tests

**Review:** per-task — money

**Files:**
- Create: `apps/web/src/features/pos/api/manual-discount-workflow.ts`
- Create: `apps/web/src/features/pos/api/manual-discount-workflow.test.ts`
- Create: `apps/web/src/features/pos/api/use-manual-discount-workflow.ts`

**Interfaces:**
- Produces the §5.1 core types/functions and §5.4 `useManualDiscountWorkflow`/`ManualDiscountFlow`. (For this task, target-routing functions may still live in `lib/manual-discount.ts` and be imported; Task 6 moves them into the workflow module and updates imports/tests.)
- Consumes `isZeroDiscountUnconfirmedError` from `./order-settlement`, `messageForError` from `@/lib/error-messages`, `newRequestId` from `@/lib/command`, `listLiveChecks`/`findCheckById` from `../lib/phase`, and `isCheckDiscountsLocked`/`zeroConfirmDiscountAmountVnd` from `../lib/manual-discount`.
- Adapter consumes the four generated discount PUT/DELETE hook pairs; keeps `meta: { sessionId }` on the two Check-scoped hooks; writes returned projections with `applySessionProjection`.

- [ ] **Step 1: Write the failing behavioral suite in `manual-discount-workflow.test.ts`**

Use a fake `ManualDiscountCommands` recording every call (`{ method, id, command|requestId }`), a counter `mintRequestId`, an effects log, and deferred promises for pending/generation tests. Cover:
- Target opens: draft item (`DRAFT_ITEM`, scope ITEM, item discount), committed item (`COMMITTED_ITEM`), bill routing (`editBill()` → CHECK or DRAFT_BILL; explicit check id/current wins; LOCKED/NONE does nothing); closeDialog clears.
- Submit success: correct command, minted `request_id`, target closed; `isPending` true while deferred, false after.
- Submit failure: dialog stays with `error = messageForError(err)`; no `onError` call.
- Zero confirm (CHECK and COMMITTED_ITEM): command rejects `new ApiError(409, "DISCOUNT_ZERO_UNCONFIRMED", "confirm")`; target closes, `zeroConfirm = { discountAmountVnd }` from the session Check/draft amount, no `onError`; `confirmZero()` calls the same setter with `confirm_zero: true` and a different `request_id` from the first attempt, clears `zeroConfirm`; zero-retry failure calls `onError` and clears prompt; `dismissZero()` clears without sending.
- Remove target: each kind issues its delete with fresh request id; success closes; failure keeps dialog with inline error.
- Direct removes: draft item, committed item, explicit check, routed bill (CHECK/DRAFT), draft bill; failures call `onError` without opening a dialog; empty/absent session or id no-ops.
- Session switch: with target + zeroConfirm + pending deferred, `sync({ activeSessionId: "s2", session })` resets state/isPending/generation; resolving the old deferred writes nothing/calls no effect; new session operations mint fresh ids.
- `isModalOpen` true for target or zeroConfirm, false after dismiss.

- [ ] **Step 2: Run the suite and confirm RED**

Run: `bun run --cwd apps/web test src/features/pos/api/manual-discount-workflow.test.ts`
Expected: FAIL/module-not-found because `manual-discount-workflow.ts` does not exist.

- [ ] **Step 3: Implement `manual-discount-workflow.ts` per spec §6.1**

Track state as a stable object (`getState` returns the same reference until `setState` changes it), recompute `isModalOpen`, use a pending counter and generation token, and check the token after every await before mutating state or calling effects. Keep zero-confirm pending intent internal (`{ target, input }`).

- [ ] **Step 4: Run the suite and confirm GREEN**

Run: `bun run --cwd apps/web test src/features/pos/api/manual-discount-workflow.test.ts`
Expected: PASS (0 fail).

- [ ] **Step 5: Implement `use-manual-discount-workflow.ts` adapter**

Mirror `use-order-settlement.ts`: `useState` bridge holding commands/effects + core, `Object.assign` refresh effect, `sync` effect on `[activeSessionId, session]`, `useSyncExternalStore`, return state + bound action methods. Generated commands map to the same URLs/bodies as the old `useManualDiscountMutations` and write projection via `applySessionProjection(queryClient, { write: { sessionId: sid, response } })`.

- [ ] **Step 6: Run the suite plus type check and commit**

Run: `bun run --cwd apps/web test src/features/pos/api/manual-discount-workflow.test.ts` (PASS) and `bun run --cwd apps/web build` (exit 0).
Commit:
```bash
git add apps/web/src/features/pos/api/manual-discount-workflow.ts apps/web/src/features/pos/api/manual-discount-workflow.test.ts apps/web/src/features/pos/api/use-manual-discount-workflow.ts
git commit -m "refactor(web/pos): add Manual Discount workflow module"
```

---

### Task 2: Session Corrections workflow core, adapter, and tests

**Review:** per-task — money (cancel/withdraw/merge run money-affecting commands)

**Files:**
- Create: `apps/web/src/features/pos/api/session-corrections.ts`
- Create: `apps/web/src/features/pos/api/session-corrections.test.ts`
- Create: `apps/web/src/features/pos/api/use-session-corrections.ts`
- Modify: `apps/web/src/features/pos/api/use-session-actions.ts` (remove `CANCEL_UNIT_REASONS`/`CANCEL_UNIT_REASON_LABELS` exports; import `AbandonReason` from `./session-corrections`)
- Modify: `apps/web/src/features/pos/components/cancel-unit-dialog.tsx` (import `CANCEL_UNIT_REASONS` from `../api/session-corrections`)

**Interfaces:**
- Produces the §5.2 core types/functions and §5.4 `useSessionCorrections`/`SessionCorrectionsFlow`.
- Adapter consumes `useSessionActions(activeSessionId ?? "")` and `useActiveSessions(state.mergeOpen)`, derives `mergeCandidates` via `isDineIn` + `mergeCandidates(session, data ?? [])`.

- [ ] **Step 1: Write the failing behavioral suite in `session-corrections.test.ts`**

Use fake commands recording calls, effect log (`clearSession`, `leaveToFloor`, `switchSession`, `clearSendError`, `onError`), fake print port (`canPrintKitchen`, auto-print input log, post-cancel banner log), and a deferred promise helper. Cover:
- Cancel: `requestCancel` for each surface (`draft`, `check`, `dine-in-panel`) opens only when `cancelActionFor` returns an action; `confirmCancel` for `abandon-takeaway` sends `CUSTOMER_LEFT` on `check` and `CUSTOMER_REQUEST` on `draft` then `clearSession`; `clear-draft` calls clearDraft; `abandon-table` sends `CUSTOMER_REQUEST` and calls `leaveToFloor` when `session.tables` non-empty else `clearSession`; failure calls `onError` and still closes the confirm; `dismissCancel` closes.
- Withdraw: `requestWithdraw` respects `canWithdrawRound(session, sendError)` (needs dine-in, non-null sendError, orders, unsubmitted work); success calls `withdrawRound(reason, note)`, `clearSendError`, closes; failure keeps dialog open and calls `onError`; dismiss closes.
- Cancel unit: `requestCancelUnit` requires `activeSessionId` and unit id; `confirmCancelUnit` success calls `cancelUnit(unitId, reason, note)`, builds expected `CancellationPrintInput` via `buildCancellationPrintInput` (assert session service number, mode, trimmed table names, note/fallback reason label, order note, `occurredAt` Date, unit id/name/size/modifiers trimmed/prep note/station/skipKitchenTicket/printLabel/priority/state `"CANCELLED"`/unitPriceVnd null), calls `autoPrintCancellationTicket`; calls `showPostCancelBanner(item_name ?? "món", input)` only when `canPrintKitchen`; closes. Failure keeps dialog open and calls `onError` (no print/banner).
- Merge: `openMerge`/`closeMerge`; `confirmMerge` success calls `merge(into)` then `switchSession(into)` and closes; failure keeps open and calls `onError`.
- Change tables: `openChangeTables`/`closeChangeTables`; `changeTablesOpened(id)` calls `switchSession(id)` and closes.
- Session switch: with cancel/withdraw/cancel-unit/merge/change-tables + pending deferred, `sync` to new session resets all fields/isPending/generation; late completion does not mutate new state or call effects; new session `requestWithdraw` uses new context.
- `isModalOpen` true when any dialog open, false when all closed; `buildCancellationPrintInput` unit cases for reason note override vs label fallback (and `now` argument).

- [ ] **Step 2: Run the suite and confirm RED**

Run: `bun run --cwd apps/web test src/features/pos/api/session-corrections.test.ts`
Expected: FAIL/module-not-found.

- [ ] **Step 3: Implement `session-corrections.ts` per spec §6.2 and move constants/type**

Export `AbandonReason`, `CANCEL_UNIT_REASONS`, `CANCEL_UNIT_REASON_LABELS`, `buildCancellationPrintInput`, and `createSessionCorrections`. Update `use-session-actions.ts` and `cancel-unit-dialog.tsx` imports so the old exports disappear cleanly.

- [ ] **Step 4: Run the suite and confirm GREEN**

Run: `bun run --cwd apps/web test src/features/pos/api/session-corrections.test.ts`
Expected: PASS.

- [ ] **Step 5: Implement `use-session-corrections.ts` adapter**

Create bridge with core, commands delegating to `useSessionActions(sid)` refreshed each render, effects refreshed each render, mutable print port object copied from `options.print`, subscribe with `useSyncExternalStore`, call `useActiveSessions(state.mergeOpen)` and derive `mergeCandidates`, sync on `[activeSessionId, session, sendError]`.

- [ ] **Step 6: Run tests + build and commit**

Run: `bun run --cwd apps/web test src/features/pos/api/session-corrections.test.ts src/features/pos/api/use-session-actions.test.ts` (PASS) and `bun run --cwd apps/web build` (exit 0).
Commit:
```bash
git add apps/web/src/features/pos/api/session-corrections.ts apps/web/src/features/pos/api/session-corrections.test.ts apps/web/src/features/pos/api/use-session-corrections.ts apps/web/src/features/pos/api/use-session-actions.ts apps/web/src/features/pos/components/cancel-unit-dialog.tsx
git commit -m "refactor(web/pos): add Session Corrections workflow module"
```

---

### Task 3: Print Feedback workflow core, adapter, and tests

**Files:**
- Create: `apps/web/src/features/pos/api/print-feedback.ts`
- Create: `apps/web/src/features/pos/api/print-feedback.test.ts`
- Create: `apps/web/src/features/pos/api/use-print-feedback.ts`

**Interfaces:**
- Produces the §5.3 core types/functions and §5.4 `usePrintFeedback`/`PrintFeedbackFlow`.
- Consumes `SettlementOutcome` from `./order-settlement`; `ALL_STATIONS_PRINTED_KEY`/`isKitchenPrintReprint`/`recordKitchenPrintKey` and `CancellationPrintInput`/`OperationalPrintResult` from `@/features/printing/use-operational-print`; `AutoPrintAfterPaymentInput`/`AutoPrintAfterPaymentOutcome`/`CustomerBillPrintResult` from `@/features/printing/use-customer-bill-print`.

- [ ] **Step 1: Write the failing behavioral suite in `print-feedback.test.ts`**

Build a fake `PrintFeedbackPrintPort` recording every call and returning configurable results, and a manual `PrintFeedbackTimers` scheduler (`schedule(fn, ms)`, `advance(ms)`, `clear` log). Cover:
- `onOrderSubmitted`: no banner/no auto-print when both capabilities false; with capabilities sets `postSubmit { session, orderId, printedKitchenKeys: empty }`, clears `postCancel`, calls `autoPrintAfterSubmit(session, orderId)`; kitchen printed result records `ALL_STATIONS_PRINTED_KEY`; non-kitchen/unprinted result does not.
- `onSettled` DINE_IN: sets `paidReceipt { session, checkId, printed: false }`, calls `autoPrintAfterPayment({ session, serviceMode: "DINE_IN", checkId })`; `printedReceipt` marks printed only matching session/check; does not set postSubmit.
- `onSettled` TAKEAWAY: sets paidReceipt; when `submitSucceeded && submittedOrderId` and capabilities set postSubmit and clear postCancel; calls `autoPrintAfterPayment({ session, serviceMode: "TAKEAWAY", checkId, submittedOrderId, submitSucceeded })`; result marks receipt and, when `printedKitchen` + submittedOrderId, records ALL station key. No postSubmit when submitSucceeded false or submittedOrderId null.
- `showPostCancel`: sets postCancel with sessionId/itemName/input, clears postSubmit (and its timer), schedules 12 s dismissal; `advance(12_000)` clears it; `dismissPostCancel` clears + cancels timer.
- Post-submit timer: scheduled at 12 s; update via `printPostSubmitKitchen` result restarts a fresh 12 s; `sync({ isPaymentDialogOpen: true })` clears timer and advancing does not dismiss; `sync({ isPaymentDialogOpen: false })` starts fresh 12 s; `dismissPostSubmit` cancels timer; `onSettled` setting postSubmit uses timer.
- Paid receipt: survives payment dialog open if set while open; cleared on closed→open transition; not cleared on first sync with open true; cleared on session switch; no auto-dismiss timer.
- Session switch: all banners/timers reset, generation changes; late auto-print/print result promises from old session write nothing/call no effects.
- Print actions: `printPostSubmitKitchen(null)` first call `isReprint: false`, records ALL; next call `isReprint: true`; station filter records station key and computes reprint correctly (ALL present or station key); `printPostSubmitLabels` calls `printOrderCupLabels`; `printPaidReceipt` passes `isReprint: printed` and marks printed on `printed: true`; `printPostCancelTicket` calls `printCancellationTicket(input)`.
- `isBannerForSession` true only matching non-null active id/banner; `isModalOpen === false`; `hasBanner` reflects any banner.

- [ ] **Step 2: Run the suite and confirm RED**

Run: `bun run --cwd apps/web test src/features/pos/api/print-feedback.test.ts`
Expected: FAIL/module-not-found.

- [ ] **Step 3: Implement `print-feedback.ts` per spec §6.3**

Use a stable state object, `publish()` recomputing `hasBanner`/`isModalOpen`, timer handles for postSubmit/postCancel, generation check in `.then` callbacks, and rejection handlers that swallow print errors. Default timers use `globalThis.setTimeout`/`clearTimeout` cast as `unknown`.

- [ ] **Step 4: Run the suite and confirm GREEN**

Run: `bun run --cwd apps/web test src/features/pos/api/print-feedback.test.ts`
Expected: PASS.

- [ ] **Step 5: Implement `use-print-feedback.ts` adapter**

Bridge with mutable print port object refreshed from `options.print` each render, `sync` effect on `[activeSessionId, isPaymentDialogOpen]`, `useSyncExternalStore`, and return state filtered through `isBannerForSession`/postCancel `sessionId === activeSessionId` plus bound methods.

- [ ] **Step 6: Run tests + build and commit**

Run: `bun run --cwd apps/web test src/features/pos/api/print-feedback.test.ts` (PASS) and `bun run --cwd apps/web build` (exit 0).
Commit:
```bash
git add apps/web/src/features/pos/api/print-feedback.ts apps/web/src/features/pos/api/print-feedback.test.ts apps/web/src/features/pos/api/use-print-feedback.ts
git commit -m "refactor(web/pos): add Print Feedback workflow module"
```

---

### Task 4: Shared Manual Discount controls and Check total breakdown

**Files:**
- Create: `apps/web/src/features/pos/components/manual-discount-controls.tsx`
- Create: `apps/web/src/features/pos/components/manual-discount-controls.test.tsx`
- Create: `apps/web/src/features/pos/components/check-total-breakdown.tsx`
- Create: `apps/web/src/features/pos/components/check-total-breakdown.test.tsx`
- Modify: `apps/web/src/features/pos/components/dine-in-panel.tsx`
- Modify: `apps/web/src/features/pos/components/check-panel.tsx`
- Modify: `apps/web/src/features/pos/components/draft-panel.tsx`
- Modify: `apps/web/src/features/pos/components/dine-in-panel.test.tsx`, `draft-panel.test.tsx` (expand shared control components in the `findButtons` traversal helper only)

**Interfaces:**
- Produces §5.5 props/components.
- Consumes `formatManualDiscountSummary`/`isCheckDiscountsLocked` from `../lib/manual-discount`; `resolveBillDiscountTarget`/`strandedDraftDiscount` (still from `../lib/manual-discount` in this task, will re-point in Task 6); `DiscountLines`; `formatVND`; `DiscountLineItem` type.

- [ ] **Step 1: Write failing component tests**

`manual-discount-controls.test.tsx`: `BillDiscountControl` renders "Chiết khấu đơn" + "+ Giảm giá" with no discount, "Chiết khấu đơn 20%" + "sửa"/"bỏ" with discount, omits "bỏ" without `onRemove`, marks buttons `disabled` with `disabled`; `ItemDiscountControl` renders "Giảm tay" / "Giảm tay 10%" states; calling button `onClick` with a fake event invokes `onEdit`/`onRemove` with zero arguments.
`check-total-breakdown.test.tsx`: renders subtotal label/value, `DiscountLines`, `total` variant with tone class (`text-warning`/`text-success`/`text-foreground`), `totalCompact`, `secondary` with weight/tone, `divider` border class, `dimmed` opacity class, and order subtotal → discount lines → rows.

Run: `bun run --cwd apps/web test src/features/pos/components/manual-discount-controls.test.tsx src/features/pos/components/check-total-breakdown.test.tsx`
Expected: FAIL/module-not-found.

- [ ] **Step 2: Implement the two shared components per spec §5.5/§6.4**

Keep exact Vietnamese labels/classes from the existing panels. `BillDiscountControl`/`ItemDiscountControl` use `onClick={() => handler()}`.

- [ ] **Step 3: Replace duplicated panel markup**

In `DineInPanel`: use `ItemDiscountControl` for committed allocation rows and `BillDiscountControl` + `CheckTotalBreakdown` for the footer (keep stranded row, show conditions, disabled states; tone logic per spec §6.4). In `CheckPanel`: use `ItemDiscountControl` for allocation discount rows, `BillDiscountControl` for the summary control, `CheckTotalBreakdown` for all footer totals. In `DraftPanel`: use `BillDiscountControl` and `CheckTotalBreakdown`, moving stranded/bill controls above `Tạm tính`; keep the `aria-busy`/`opacity-50` wrapper.

- [ ] **Step 4: Update panel component-tree tests and run panel suites**

Update the two `never forwards MouseEvent` `findButtons` helpers to expand `BillDiscountControl`/`ItemDiscountControl` elements (not arbitrary function components, since other children use hooks). Run:
`bun run --cwd apps/web test src/features/pos/components`
Expected: all PASS (including `discount-summary.test.tsx`, `check-panel.test.tsx`, `dine-in-panel.test.tsx`, `draft-panel.test.tsx`, new tests).

- [ ] **Step 5: Commit**

```bash
git add apps/web/src/features/pos/components/manual-discount-controls.tsx apps/web/src/features/pos/components/manual-discount-controls.test.tsx apps/web/src/features/pos/components/check-total-breakdown.tsx apps/web/src/features/pos/components/check-total-breakdown.test.tsx apps/web/src/features/pos/components/dine-in-panel.tsx apps/web/src/features/pos/components/check-panel.tsx apps/web/src/features/pos/components/draft-panel.tsx apps/web/src/features/pos/components/dine-in-panel.test.tsx apps/web/src/features/pos/components/draft-panel.test.tsx
git commit -m "refactor(web/pos): share panel discount controls and total breakdown"
```

---

### Task 5: PosView integration, deletions, and moved tests

**Review:** per-task — money (wires cancel/withdraw/cancel-unit/merge/manual discount flows to PosView)

**Files:**
- Modify: `apps/web/src/features/pos/components/pos-view.tsx`
- Modify: `apps/web/src/features/pos/lib/manual-discount.ts` (remove target routing/helpers)
- Modify: `apps/web/src/features/pos/lib/manual-discount.test.ts` (remove moved cases)
- Modify: `apps/web/src/features/pos/api/manual-discount-workflow.ts` (add moved routing helpers + imports)
- Modify: `apps/web/src/features/pos/api/manual-discount-workflow.test.ts` (add moved routing helper tests)
- Modify: `apps/web/src/features/pos/components/{dine-in,check,draft}-panel.tsx` (re-point `resolveBillDiscountTarget`/`strandedDraftDiscount` imports to `../api/manual-discount-workflow`)
- Modify: `apps/web/src/features/pos/components/pos-view.test.tsx`
- Delete: `apps/web/src/features/pos/components/pos-order-panel.tsx`, `pos-order-panel.test.tsx`
- Delete: `apps/web/src/features/pos/api/use-manual-discount.ts`, `use-manual-discount.test.tsx`
- Delete: `apps/web/src/features/pos/hooks/use-change-tables.ts`, `use-merge-sessions.ts`
- Create: `apps/web/src/features/pos/components/panel-order-note.test.tsx`

**Interfaces:**
- Consumes all §5 interfaces from Tasks 1–3 and shared components from Task 4.
- Produces `PosView` wiring with direct `DineInPanel`/`CheckPanel`/`DraftPanel` branches and hotkey guard per spec §6.5.

- [ ] **Step 1: Move target routing into `manual-discount-workflow.ts`**

Move `latestOpenCheck`, `BillDiscountTarget`, `resolveBillDiscountTarget`, `zeroConfirmCheckForItem`, `strandedDraftDiscount` out of `lib/manual-discount.ts`; re-export them from `manual-discount-workflow.ts` (update internal imports: `listLiveChecks`, `findCheckById`, `isCheckDiscountsLocked`; keep `zeroConfirmDiscountAmountVnd` in lib). Update `pos-view`/panel imports and move the related test cases from `lib/manual-discount.test.ts` to `manual-discount-workflow.test.ts`. Run `bun run --cwd apps/web test src/features/pos/api/manual-discount-workflow.test.ts src/features/pos/lib/manual-discount.test.ts` — PASS.

- [ ] **Step 2: Rewire `PosView`**

Apply §6.5:
- Add `printFeedbackRef`; call `useOrderSettlement` with handlers delegating to the ref; call `usePrintFeedback` with `settlement.isPaymentOpen` + print port from `operationalPrint`/`customerBillPrint`; assign ref.
- Add `useManualDiscountWorkflow({ activeSessionId, session, onError: setErrorMessage })` and `useSessionCorrections({...})` with `leaveToFloor`, `clearSession`, `switchSession`, `clearSendError: settlement.clearSendError`, print port wired to `operationalPrint` + `printFeedback.showPostCancel`.
- Delete old manual-discount/cancel/withdraw/cancel-unit/merge/change-tables/banner state, handlers, effects, `isBannerForSession`, `useChangeTables`, `useMergeSessions`, `useManualDiscountMutations`, `executeManualDiscountSubmit`, `useSessionActions` direct usage, `CANCEL_UNIT_REASON_LABELS` import.
- Replace `PosOrderPanel` with direct conditional `<DineInPanel>`, `<CheckPanel>`, `<DraftPanel>` passing the same props; wire callbacks from the handles (shift-closed editing callbacks remain `undefined`).
- Mount dialogs/banners from handle state per §6.5; keep `ManualDiscountDialog`, `ZeroDiscountConfirmDialog` (manual + settlement), `ChangeTablesDialog`, `MergeSessionDialog`, `ConfirmActionDialog`, `WithdrawRoundDialog`, `CancelUnitDialog`, floating post-submit/post-cancel banners, PaymentDialog quick actions.
- Update hotkey `blocked` to `settlement.isPaymentOpen || sessionCorrections.isModalOpen || manualDiscount.isModalOpen || editor.isPickerOpen || Boolean(settlement.zeroConfirm) || closeFlow.completedSale !== null` (drawer behavior unchanged).
- Order Note inline handling stays as is.

- [ ] **Step 3: Delete obsolete files and move order-note tests**

Delete `pos-order-panel.tsx`, `pos-order-panel.test.tsx`, `use-manual-discount.ts`, `use-manual-discount.test.tsx`, `use-change-tables.ts`, `use-merge-sessions.ts`. Create `panel-order-note.test.tsx` adapted from the deleted order-note cases rendering `DraftPanel`, `DineInPanel`, and `CheckPanel` directly (takeaway draft, dine-in paid, takeaway post-payment, closed shift disabled states). Verify no references remain via `grep -rn "PosOrderPanel\|use-change-tables\|use-merge-sessions\|useManualDiscountMutations\|executeManualDiscountSubmit" apps/web/src` (zero matches).

- [ ] **Step 4: Update `pos-view.test.tsx`**

Add mocks for `../api/use-manual-discount-workflow`, `../api/use-session-corrections`, `../api/use-print-feedback` returning configurable state + action spies (default: empty/closed; `sessionCorrections.mergeCandidates: []`, `isModalOpen: false`, `isPending: false`; `printFeedback` banners null, `isModalOpen: false`). Remove the moved `isBannerForSession` suite. Add wiring tests:
- Manual discount target state opens `ManualDiscountDialog` with scope title/current/error; zeroConfirm state opens `ZeroDiscountConfirmDialog`.
- `cancelRequest` opens `ConfirmActionDialog` with `confirmCopyFor` title; `withdrawOpen`, `cancelUnit`, `mergeOpen`, `changeTablesOpen` open their dialogs.
- `postSubmit` banner renders "Đã gửi bếp đơn #..." / "Đã gửi thêm món..." and dismiss calls action; `postCancel` shows "Đã hủy ..." (mock feature flags if needed for kitchen capability); `paidReceipt` shows post-payment action label.
Keep all existing routing/render assertions (update expected markup only if shared total/control changes text/order; verify against panel tests first).

- [ ] **Step 5: Run targeted tests and confirm GREEN**

Run:
`bun run --cwd apps/web test src/features/pos`
Expected: PASS (0 fail).

- [ ] **Step 6: Commit**

```bash
git add -A apps/web/src/features/pos docs/superpowers/specs/2026-12-30-web-pos-view-workflows-design.md docs/superpowers/plans/2026-12-30-web-pos-view-workflows.md
git commit -m "refactor(web/pos): wire PosView workflow modules and delete PosOrderPanel"
```

---

### Task 6: Full verification and completion checks

- [ ] **Step 1: Verify no deleted symbols remain**

Run: `grep -rn "PosOrderPanel\|use-change-tables\|use-merge-sessions\|use-manual-discount\"\|executeManualDiscountSubmit\|useManualDiscountMutations\|isBannerForSession" apps/web/src` — only `print-feedback` symbol/tests and docs should remain; no old files/exports.

- [ ] **Step 2: Run required checks from repo root**

- `bun run --cwd apps/web lint` → 0 errors
- `bun run --cwd apps/web test` → 0 failures
- `bun run --cwd apps/web build` → exit 0

- [ ] **Step 3: Verify every Done-when item**

- `PosOrderPanel`, `use-change-tables.ts`, `use-merge-sessions.ts` deleted.
- Manual Discount, Session Corrections, Print Feedback export compact handles with `sync` reset + `isModalOpen` reporting.
- `DineInPanel`, `CheckPanel`, `DraftPanel` all render `BillDiscountControl`/`ItemDiscountControl` (DraftItemRow aside) and `CheckTotalBreakdown`.
- Behavioral tests cover cancel, withdraw, cancel-unit, merge, manual discount (incl. zero-confirm), banner timers without mock.module SSR/axios adapter workarounds.
- `git status --short` clean after commits.

- [ ] **Step 4: Commit spec/plan/implementation and push**

Ensure spec and plan are committed (Task 5 includes them); run `git status --short` (clean), `git log --oneline -6`, then `git push -u origin HEAD`.
