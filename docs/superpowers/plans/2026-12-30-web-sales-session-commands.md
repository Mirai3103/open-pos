# Web Sales Session Command, Closure, and Manager Approval Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Consolidate Sales Session cache reconciliation, Service Session closure, draft editing, retryable request IDs, and Manager Approval outcomes behind one command module and one typed command contract, then adopt them across POS, Pending Orders, Tables, Guest Orders, KDS, Staff, Catalog, and Shift.

**Architecture:** `features/pos/api/sales-session-command.ts` owns `applySessionProjection`, `createServiceSessionClosure`, and `createDraftEditorController`. React hooks become thin adapters; generated mutation hooks remain where #95's `MutationCache` handles 409 recovery, while raw draft commands reconcile 409 explicitly through `applySessionProjection`. `lib/command.ts` gains injectable feedback and optional Manager Approval; the approval store resolves typed outcomes.

**Tech Stack:** TypeScript, React 19, TanStack Query v5, Zustand, Bun test.

**Spec:** `docs/superpowers/specs/2026-12-30-web-sales-session-commands-design.md`

## Global Constraints

- `apps/web` only; no server/android/guest changes, no generated-client edits, no new dependencies, no server/backend changes.
- ADR-053: React Query remains authoritative; no Session projection in Zustand.
- #95 remains intact: no manual `resolveForbidden` imports or `lib/{feature-disabled,menu-staleness,session-staleness}` resurrection.
- Preserve PosView workflows (#97) and checkout/dine-in settlement orchestration (#94); change only cache writes, closure wiring, and request-id ownership required here.
- `use-preparation-actions.ts` adopts non-throwing `CommandResult`; update every caller.
- Delete obsolete files/symbols completely: no shims, aliases, re-exports, or dead code.
- `lib/command.test.ts` must not mock `@/lib/sound`.
- Do not edit `apps/web/src/features/reports/**`, `inventory*/**`, `history/**`, `use-reports.ts`, `use-shift.ts`, or polling lines in `use-pos.ts`.

## Review Focus

1. Manager Approval cancellation/supersede never calls `send`, feedback, or `invalidate`, and every approval caller treats it as a silent dismissal rather than an error.
2. Draft command 409s invalidate the Session detail/list even though raw calls bypass `MutationCache`; survivor retry uses a new request id, while same-payload retries reuse the previous one.
3. A configured add with quantity > 1 patches the right line to the correct absolute quantity, including when the server merged into an existing line or retried on a merge survivor.
4. POS and Pending Orders closures both invalidate `completedSales`, Session detail, and Session list; retries reuse the close request id.
5. Guest-order retries reuse a per-order/per-bill request id; edited payloads or a success mint a fresh one.

## File Map

| File | Action | Responsibility |
|---|---|---|
| `apps/web/src/features/pos/api/sales-session-command.ts` | Create | Projection helper, shared closure factory, draft editor controller |
| `apps/web/src/features/pos/api/sales-session-command.test.ts` | Create | Interface tests for projection, closure, controller |
| `apps/web/src/features/pos/hooks/use-draft-editor.ts` | Rewrite | Thin React adapter over controller |
| `apps/web/src/features/pos/api/use-pos.ts` | Modify | Delete six draft hooks; use projection helper on remaining hooks |
| `apps/web/src/features/pos/lib/draft-edit.ts`, `survivor-retry.ts` and tests | Delete | Absorbed by controller |
| `apps/web/src/features/pos/api/use-session-actions.ts` | Modify | Use `createRetryableRequestId` + projection helper |
| `apps/web/src/features/pos/api/use-checkout.ts`, `use-dine-in.ts` | Modify | Use projection helper for Session cache writes/invalidation |
| `apps/web/src/features/pos/api/use-manual-discount.ts` | Modify | Use projection helper |
| `apps/web/src/features/tables/api/use-tables.ts` | Modify | Use projection helper |
| `apps/web/src/features/guest-orders/api/use-guest-inbox.ts` | Modify | Use projection helper; own guest request IDs |
| `apps/web/src/features/guest-orders/lib/inbox-helpers.ts` | Modify | Request-id-free confirm payload builder and input types |
| `apps/web/src/features/guest-orders/components/{pending-order-card,bill-call-card,guest-inbox-drawer}.tsx` | Modify | Remove UI request-id ownership |
| `apps/web/src/features/pending-orders/api/use-fulfill-units.ts` | Modify | Use projection helper |
| `apps/web/src/features/pending-orders/api/use-quick-close-session.ts` | Modify | Use shared closure; return `CommandResult<SalesCompletedSaleResponse>` |
| `apps/web/src/features/pos/api/use-close-session.ts` | Modify | Use shared closure |
| `apps/web/src/lib/command.ts`, `command.test.ts` | Modify | Approval/feedback options; remove sound mock |
| `apps/web/src/stores/use-manager-approval-store.ts`, `.test.ts` | Modify | Typed outcomes |
| `apps/web/src/features/kds/api/use-preparation-actions.ts`, `.test.ts` | Modify | Non-throwing results |
| `apps/web/src/features/kds/components/{kds-view,waste-dialog,correct-state-dialog}.tsx` | Modify | Consume `CommandResult` / typed approval outcomes |
| `apps/web/src/features/staff/api/use-staff.ts`, components | Modify | Shared `CommandResult`, runCommand approval, retryable IDs |
| `apps/web/src/features/catalog/api/use-catalog-admin.ts` | Modify | Typed approval outcome |
| `apps/web/src/features/shift/components/{cash-movement-dialog,close-shift-dialog}.tsx` | Modify | `runCommand` approval and typed results |

---

### Task 1: Projection helper and shared Service Session closure

**Files:**
- Create: `apps/web/src/features/pos/api/sales-session-command.ts`
- Create: `apps/web/src/features/pos/api/sales-session-command.test.ts`

**Interfaces:**
- Produces `SessionRelatedCache`, `SessionProjectionInvalidator`, `SessionProjectionClient`, `SessionProjectionEffect`, `applySessionProjection` overloads, `ServiceSessionClosureDeps`, `ServiceSessionClosure`, `createServiceSessionClosure` as specified in spec §5.
- Consumes generated Sales keys/hooks, `runCommand`/`createRetryableRequestId` from `@/lib/command`, `unwrap` from `@/lib/unwrap`.

- [ ] **Step 1: Write failing projection and closure tests in `sales-session-command.test.ts`**

Use real `QueryClient` and a fake `SessionProjectionInvalidator`/`send`/feedback:
- `applySessionProjection` stores `{ success: true, data: { id: "s1", ... } }` under `getGetSalesServiceSessionsIdQueryKey("s1")` when `write.sessionId` is explicit, returns the unwrapped projection, and writes under the projection's `id` when omitted.
- It marks requested related keys invalidated (`sessionList`, `tablesOverview`, `preparationQueue`, `completedSales`) and extra `invalidateSessionIds`; no id skips the write; an error envelope throws before writing.
- `createServiceSessionClosure({ client, send, feedback, requestIds: createRetryableRequestId(counter) })`:
  - success sends `{ request_id: "id-1" }`, returns `{ ok: true, value: sale }`, calls success feedback once, invalidates Session detail/list/completedSales.
  - retry after a rejected send reuses `"id-1"`, returns `{ ok: false, error: sameError }`, buzzes once, does not invalidate; after success the next closure call for another Session mints `"id-2"`.

- [ ] **Step 2: Run the tests and confirm RED**

Run: `bun test apps/web/src/features/pos/api/sales-session-command.test.ts`
Expected: FAIL — module `./sales-session-command` not found.

- [ ] **Step 3: Implement `applySessionProjection` and `createServiceSessionClosure`**

In `sales-session-command.ts`:
- Use generated keys `getGetSalesServiceSessionsIdQueryKey`, `getGetSalesServiceSessionsQueryKey`, `getGetTablesOverviewQueryKey`, `getGetPreparationQueueQueryKey`, `getGetSalesCompletedSalesQueryKey`.
- `applySessionProjection` unwraps write responses before mutation, writes the raw envelope under the resolved id, invalidates related keys first and deduplicated extra Session ids after.
- `createServiceSessionClosure` creates/uses one `createRetryableRequestId`, calls `runCommand` with `deps.feedback`, sends `{ request_id: ids.idFor(sessionId) }`, unwraps the Completed Sale, applies invalidation (`invalidateSessionIds: [sessionId]`, `invalidate: ["sessionList", "completedSales"]`), and resets ids only when `runCommand` returns ok.

- [ ] **Step 4: Run the test file and confirm GREEN**

Run: `bun test apps/web/src/features/pos/api/sales-session-command.test.ts`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add apps/web/src/features/pos/api/sales-session-command.ts apps/web/src/features/pos/api/sales-session-command.test.ts
git commit -m "refactor(web): add session projection and shared close closure"
```

---

### Task 2: DraftEditorController replaces draft hooks and retry/diff helpers

**Files:**
- Modify: `apps/web/src/features/pos/api/sales-session-command.ts`
- Modify: `apps/web/src/features/pos/api/sales-session-command.test.ts`
- Rewrite: `apps/web/src/features/pos/hooks/use-draft-editor.ts`
- Modify: `apps/web/src/features/pos/api/use-pos.ts`, `apps/web/src/features/pos/api/use-pos.test.ts`
- Modify: `apps/web/src/features/pos/components/pos-view.test.tsx`, `apps/web/src/features/pos/components/item-picker-dialog.tsx`
- Delete: `apps/web/src/features/pos/lib/draft-edit.ts`, `draft-edit.test.ts`, `survivor-retry.ts`, `survivor-retry.test.ts`

**Interfaces:**
- Consumes Task 1's `applySessionProjection` / `SessionProjectionClient`.
- Produces `DraftItemConfig`, `DroppedSelection`, `DraftLineEdit`, `DraftCommandAdapter`, `DraftSessionOrchestration`, `DraftEditorControllerDeps`, `DraftEditorController`, `createDraftEditorController`; `useDraftEditor` keeps its existing `DraftEditorOptions` and `DraftEditor` public shape.

- [ ] **Step 1: Write failing DraftEditorController tests**

Append to `sales-session-command.test.ts` with a fake command adapter, real `QueryClient`, counter `mint`, and recording `ensureSessionId`/`ensureDraft`/`followIfMerged`:
- Merge-survivor retry: add on `s-old` throws `ApiError(409, "SERVICE_SESSION_MERGED")`; `followIfMerged("s-old")` returns `"s-new"`; `ensureDraft` runs for both; add on `"s-new"` uses a different request id; response projection is written under `"s-new"` and returned.
- Non-merge 409 rethrows original after invalidating `"s-old"` detail/list; non-409 does not call `followIfMerged`.
- Configured add with `{ quantity: 3, sizeId, selectedOptionIds, preparationNote }` sends explicit fields and, when the returned projection has a matching line id `"line-1"` quantity 1 (or an existing line quantity 2 returning 3 with config quantity 2), patches quantity to 3 (or 4) on the returned session; simple `addItem("item-1")` sends only `{ menu_item_id: "item-1" }` and no quantity patch.
- `openLine` produces the same stored/prefill/dropped split for retired and temporarily unavailable size/options.
- `editItem` sends only changed fields in order quantity → modifiers → note → size, sends `size_id: undefined` when clearing a stored size, sends nothing for an identical config, and reuses the failed operation's request id on retry (success resets it).

- [ ] **Step 2: Run tests and confirm RED**

Run: `bun test apps/web/src/features/pos/api/sales-session-command.test.ts`
Expected: FAIL — `createDraftEditorController` missing.

- [ ] **Step 3: Implement controller and rewrite hook**

- Implement `createDraftEditorController` with default generated raw commands, six `createRetryableRequestId` instances, inline survivor retry, 409 reconciliation through `applySessionProjection`, post-add quantity patching from the returned projection, edit diffing with size last, and `openLine`.
- Rewrite `use-draft-editor.ts` to hold picker/line UI state and pending count only, instantiate the controller once with the `QueryClient`, pass current `ensureSessionId`/`ensureDraft`/`followIfMerged` callbacks into each `addItem` call, and delegate operations, preserving existing error-toasting and picker labels.
- Delete the six draft hooks and their imports/models from `use-pos.ts`; update `use-pos.test.ts` and `pos-view.test.tsx` mocks.
- Move `DroppedSelection` import in `item-picker-dialog.tsx` to the command module.
- Delete `draft-edit.ts`, `draft-edit.test.ts`, `survivor-retry.ts`, `survivor-retry.test.ts`; coverage now lives in `sales-session-command.test.ts`.

- [ ] **Step 4: Run controller/hook-adjacent tests and confirm GREEN**

Run:
```bash
bun test apps/web/src/features/pos/api/sales-session-command.test.ts apps/web/src/features/pos/api/use-pos.test.ts apps/web/src/features/pos/components/pos-view.test.tsx apps/web/src/features/pos/components/item-picker-dialog.test.tsx
```
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add apps/web/src/features/pos/api/sales-session-command.ts apps/web/src/features/pos/api/sales-session-command.test.ts apps/web/src/features/pos/hooks/use-draft-editor.ts apps/web/src/features/pos/api/use-pos.ts apps/web/src/features/pos/api/use-pos.test.ts apps/web/src/features/pos/components/pos-view.test.tsx apps/web/src/features/pos/components/item-picker-dialog.tsx
git rm apps/web/src/features/pos/lib/draft-edit.ts apps/web/src/features/pos/lib/draft-edit.test.ts apps/web/src/features/pos/lib/survivor-retry.ts apps/web/src/features/pos/lib/survivor-retry.test.ts
git commit -m "refactor(web): replace pos draft hooks with DraftEditorController"
```

---

### Task 3: Adopt projection reconciliation and remove session-action request-id duplication

**Files:**
- Modify: `apps/web/src/features/pos/api/use-pos.ts` (remaining hooks)
- Modify: `apps/web/src/features/pos/api/use-checkout.ts`
- Modify: `apps/web/src/features/pos/api/use-dine-in.ts`
- Modify: `apps/web/src/features/pos/api/use-session-actions.ts`, `use-session-actions.test.ts`
- Modify: `apps/web/src/features/pos/api/use-manual-discount.ts`
- Modify: `apps/web/src/features/tables/api/use-tables.ts`
- Modify: `apps/web/src/features/guest-orders/api/use-guest-inbox.ts` (projection invalidation/writes only)
- Modify: `apps/web/src/features/pending-orders/api/use-fulfill-units.ts`

**Interfaces:**
- Consumes Task 1's `applySessionProjection` and `createRetryableRequestId`.
- Produces no new exports; existing hook return shapes stay the same except deletion of `createRequestIds`.

- [ ] **Step 1: Update `use-session-actions.test.ts` to delete `createRequestIds` tests**

Keep the `useSessionActions` export check; `createRequestIds` is gone and covered by `lib/command.test.ts` for the underlying helper.

- [ ] **Step 2: Replace direct Session cache code**

- `use-pos.ts`: remaining start/note/mode hooks use `applySessionProjection` (`couple` writes with list/tables/prepQueue per spec table).
- `use-checkout.ts`: commit/cash/manual-QR write via helper; submit writes + invalidates `sessionList`; `refetchSession` uses helper invalidation.
- `use-dine-in.ts`: `refetchSession` uses helper invalidation.
- `use-session-actions.ts`: delete `createRequestIds`; use five `createRetryableRequestId()` instances in hook state keyed by the same strings; settle via `applySessionProjection` (merge writes survivor and invalidates absorbed detail).
- `use-manual-discount.ts`: `storeProjection` uses helper write.
- `use-tables.ts`: use helper for detail write + Session list/tables invalidations.
- `use-guest-inbox.ts`: keep inbox invalidation; move Session/tables/list/detail invalidation and fetched-Session write onto helper.
- `use-fulfill-units.ts`: finally block uses helper with `invalidate: ["sessionList"]` + `invalidateSessionIds: sessionId ? [sessionId] : []`; leave feature invalidation outside.

- [ ] **Step 3: Run affected tests and confirm GREEN**

Run:
```bash
bun test apps/web/src/features/pos/api/use-session-actions.test.ts apps/web/src/features/pos/api/use-checkout.test.ts apps/web/src/features/pos/api/use-checkout.flow.test.tsx apps/web/src/features/pos/api/use-dine-in.test.ts apps/web/src/features/pos/api/use-dine-in.flow.test.tsx apps/web/src/features/pos/api/use-manual-discount.test.tsx apps/web/src/features/tables/api/use-tables.test.ts apps/web/src/features/guest-orders/api/use-guest-inbox.test.ts apps/web/src/features/pending-orders/api/use-fulfill-units.test.ts
```
Expected: PASS.

- [ ] **Step 4: Commit**

```bash
git add apps/web/src/features/pos/api/use-pos.ts apps/web/src/features/pos/api/use-checkout.ts apps/web/src/features/pos/api/use-dine-in.ts apps/web/src/features/pos/api/use-session-actions.ts apps/web/src/features/pos/api/use-session-actions.test.ts apps/web/src/features/pos/api/use-manual-discount.ts apps/web/src/features/tables/api/use-tables.ts apps/web/src/features/guest-orders/api/use-guest-inbox.ts apps/web/src/features/pending-orders/api/use-fulfill-units.ts
git commit -m "refactor(web): reconcile session projections through one helper"
```

---

### Task 4: Both closure hooks use the shared Service Session closure

**Files:**
- Modify: `apps/web/src/features/pos/api/use-close-session.ts`
- Modify: `apps/web/src/features/pending-orders/api/use-quick-close-session.ts`
- Modify: `apps/web/src/features/pending-orders/components/pending-orders-view.tsx`
- Modify: `apps/web/src/features/pending-orders/components/pending-orders-view.test.tsx`

**Interfaces:**
- Consumes Task 1's `createServiceSessionClosure` and lib `CommandResult`.
- `useQuickCloseSession.closeSession` returns `Promise<CommandResult<SalesCompletedSaleResponse>>`; `useCloseFlow` public shape unchanged.

- [ ] **Step 1: Update closure hook callers/tests to the new result**

- In `use-close-session.ts`, hold one `useRetryableRequestId()`, call `createServiceSessionClosure` with generated close `mutateAsync` as `send` and that request-id source, and remove `requestIdRef`/raw cache imports; use `result.ok` / `result.value` / `result.message`.
- In `use-quick-close-session.ts`, replace its map/request-id/invalidation/sound logic with the same closure factory and a stable `useRetryableRequestId()`; keep `closingRef`/`closingSessionId`; return the shared `CommandResult`; return an in-progress failure with code `"CLOSE_IN_PROGRESS"` when busy.
- Update `pending-orders-view.tsx` to use `result.value`; update `pending-orders-view.test.tsx` mock result to `{ ok: true, value: { id: "sale-1", service_number: "001" } }` and remove the `QuickCloseResult` import.

- [ ] **Step 2: Run relevant tests and confirm GREEN**

Run:
```bash
bun test apps/web/src/features/pos/api/use-close-session.test.ts apps/web/src/features/pending-orders/components/pending-orders-view.test.tsx apps/web/src/features/pending-orders/components/pending-order-card.test.tsx
```
Expected: PASS.

- [ ] **Step 3: Commit**

```bash
git add apps/web/src/features/pos/api/use-close-session.ts apps/web/src/features/pending-orders/api/use-quick-close-session.ts apps/web/src/features/pending-orders/components/pending-orders-view.tsx apps/web/src/features/pending-orders/components/pending-orders-view.test.tsx
git commit -m "refactor(web): share service session closure between pos and pending orders"
```

---

### Task 5: Move guest-order request-id ownership out of UI cards

**Files:**
- Modify: `apps/web/src/features/guest-orders/lib/inbox-helpers.ts`, `inbox-helpers.test.ts`
- Modify: `apps/web/src/features/guest-orders/components/pending-order-card.tsx`
- Modify: `apps/web/src/features/guest-orders/components/bill-call-card.tsx`
- Modify: `apps/web/src/features/guest-orders/components/guest-inbox-drawer.tsx`
- Modify: `apps/web/src/features/guest-orders/api/use-guest-inbox.ts`

**Interfaces:**
- Produces `GuestOrderConfirmInput`, `GuestOrderRejectInput`, and request-id-free `buildConfirmPayload` per spec §5.
- Consumes `useRetryableRequestId`/`createRetryableRequestId` from `@/lib/command`.

- [ ] **Step 1: Update `inbox-helpers.test.ts` for the new signature (RED)**

Remove the request-id argument from all `buildConfirmPayload` calls and assert payloads do not contain `request_id`; keep the remaining session/quantity/cap assertions.

Run: `bun test apps/web/src/features/guest-orders/lib/inbox-helpers.test.ts`
Expected: FAIL against the old `buildConfirmPayload` signature.

- [ ] **Step 2: Implement request-id-free payload helpers and cards**

- Change `buildConfirmPayload(originalItems, editedQuantities, targetSessionId?, createNewSession?)` to return `GuestOrderConfirmInput`; export both input types.
- `PendingOrderCard`: remove `newRequestId`, request refs, payload-key code; callbacks accept request-id-free payloads; confirm uses the built payload, reject sends `{ reason_code, note? }`.
- `BillCallCard`: remove request-id ref/import; callbacks take only bill request/action data; open-checkout calls `onOpenTableCheckout(billRequest)`, acknowledge calls `onAcknowledge(billRequest.id)`.
- `GuestInboxDrawer`: update handler signatures and calls.

- [ ] **Step 3: Move request-id minting into `useGuestInboxActions`**

- Maintain per-entity/action `RetryableRequestId` entries in a hook ref map keyed by confirm/reject/acknowledge entity (`confirm:${orderId}`, `reject:${orderId}`, `ack:${billRequestId}`).
- Add `request_id` when invoking mutations; key confirm/reject ids by the logical payload; delete the map entry on success; retain on failure for retry.
- `acknowledgeBill(billRequestId, activeSessionId?)` no longer accepts a request id; update drawer calls.

- [ ] **Step 4: Run helper and guest tests and confirm GREEN**

Run:
```bash
bun test apps/web/src/features/guest-orders/lib/inbox-helpers.test.ts apps/web/src/features/guest-orders/api/use-guest-inbox.test.ts
```
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add apps/web/src/features/guest-orders/lib/inbox-helpers.ts apps/web/src/features/guest-orders/lib/inbox-helpers.test.ts apps/web/src/features/guest-orders/components/pending-order-card.tsx apps/web/src/features/guest-orders/components/bill-call-card.tsx apps/web/src/features/guest-orders/components/guest-inbox-drawer.tsx apps/web/src/features/guest-orders/api/use-guest-inbox.ts
git commit -m "refactor(web): own guest-order request ids in inbox commands"
```

---

### Task 6: Manager Approval typed outcomes and injectable command feedback

**Review:** per-task — authentication

**Files:**
- Modify: `apps/web/src/stores/use-manager-approval-store.ts`, `use-manager-approval-store.test.ts`
- Modify: `apps/web/src/lib/command.ts`, `command.test.ts`

**Interfaces:**
- Produces `ManagerApprovalOutcome`, store `promptApproval` resolving outcomes, `CommandFeedback`, `defaultCommandFeedback`, `ManagerApprovalPrompt`, `RunCommandOptions`, `ApprovedRunCommandOptions`, `MANAGER_APPROVAL_CANCELLED_CODE`, `MANAGER_APPROVAL_SUPERSEDED_CODE`, `isApprovalDismissed`, overloaded `runCommand`.

- [ ] **Step 1: Write failing store outcome tests and command tests**

- Store tests: `confirm` resolves `{ status: "approved", credentials }`; `cancel` resolves `{ status: "cancelled" }`; a second `promptApproval` resolves the first `{ status: "superseded" }`; dialog state clears after confirm/cancel.
- `command.test.ts`: delete the `mock.module("@/lib/sound")` block and `afterAll`/counters; pass fake `feedback` objects to existing `runCommand` cases. Add:
  - cancelled outcome → send/feedback/invalidate not called, result code `MANAGER_APPROVAL_CANCELLED`, `isApprovalDismissed` true.
  - superseded outcome → code `MANAGER_APPROVAL_SUPERSEDED`, `isApprovalDismissed` true.
  - approved outcome → `approve` receives request, `send` receives credentials, success feedback/invalidate run, result ok.
  - approval adapter rejection maps to a failure result with error feedback (never throws).

Run: `bun test apps/web/src/stores/use-manager-approval-store.test.ts apps/web/src/lib/command.test.ts`
Expected: FAIL — outcomes/codes/feedback missing.

- [ ] **Step 2: Implement typed approval store**

- Replace store `reject` with `resolve: ((outcome: ManagerApprovalOutcome) => void) | null`.
- `promptApproval` resolves existing pending prompt as `superseded` before installing a new promise.
- `confirm` resolves approved + credentials; `cancel` resolves cancelled; both clear state.

- [ ] **Step 3: Implement `runCommand` feedback and optional approval**

- Add `CommandFeedback`/default feedback using existing sound functions; replace direct calls inside `runCommand`.
- Add overloads per spec §5. On approval: resolve via `options.approve ?? store.promptApproval`; dismiss without send/feedback/invalidate with code; approved passes credentials to `send`. Map adapter rejection like a command failure.
- Keep existing invalidate, `invalidateOn`, message mapping, FEATURE_DISABLED skip behavior.

- [ ] **Step 4: Run tests and confirm GREEN**

Run: `bun test apps/web/src/stores/use-manager-approval-store.test.ts apps/web/src/lib/command.test.ts`
Expected: PASS; `command.test.ts` contains no `mock.module("@/lib/sound")`.

- [ ] **Step 5: Commit**

```bash
git add apps/web/src/stores/use-manager-approval-store.ts apps/web/src/stores/use-manager-approval-store.test.ts apps/web/src/lib/command.ts apps/web/src/lib/command.test.ts
git commit -m "refactor(web): typed manager approval outcomes and command feedback"
```

---

### Task 7: Adopt typed approvals and non-throwing command results in callers

**Review:** per-task — authentication/money

**Files:**
- Modify: `apps/web/src/features/kds/api/use-preparation-actions.ts`, `use-preparation-actions.test.ts`
- Modify: `apps/web/src/features/kds/components/{kds-view,waste-dialog,correct-state-dialog}.tsx`
- Modify: `apps/web/src/features/staff/api/use-staff.ts`
- Modify: `apps/web/src/features/staff/components/{staff-form-modal,reset-pin-modal,toggle-enabled-dialog}.tsx`
- Modify: `apps/web/src/features/catalog/api/use-catalog-admin.ts`
- Modify: `apps/web/src/features/shift/components/{cash-movement-dialog,close-shift-dialog}.tsx`

**Interfaces:**
- Consumes Task 6's typed `ManagerApprovalOutcome`, `runCommand` approval/feedback options, `isApprovalDismissed`, and lib `CommandResult`.
- `PreparationActions` methods return `Promise<CommandResult<T>>`.

- [ ] **Step 1: Update `use-preparation-actions.test.ts` to the non-throwing contract (RED)**

- Success assertions expect `{ ok: true, value: ... }`; request payload and sound/invalidation assertions stay.
- Failure tests assert `{ ok: false, code: "UNKNOWN", message, error }` (or `FEATURE_DISABLED` code) with `error` identical to the rejection, buzz once, and no invalidation.

Run: `bun test apps/web/src/features/kds/api/use-preparation-actions.test.ts`
Expected: FAIL — current wrapper rethrows.

- [ ] **Step 2: Implement non-throwing preparation actions and update KDS callers**

- `usePreparationActions.run` returns `runCommand(...)`; remove `if (!result.ok) throw result.error`.
- `kds-view.tsx`: read `result.ok`; on failure set `result.message`; on success use `result.value` for bulk outcomes/remake; remove `messageForError` if unused.
- `waste-dialog.tsx`: inspect result, show `result.message` on failure, close/reset on success.
- `correct-state-dialog.tsx`: await typed `promptApproval`; return silently on non-approved; call `correctState`, show `result.message` on failure, reset/close on success; delete `isApprovalDismissal`.
- Update `kds-view.test.tsx` idle stubs to return `{ ok: true, value: ... }`.

- [ ] **Step 3: Update staff, catalog, and shift approval callers**

- `use-staff.ts`: delete shadow `CommandResult`/`toApiError`; use lib `CommandResult`; add four `useRetryableRequestId` instances (key payloads exclude `manager_pin`); `run` calls `runCommand(send, { approval, invalidate })`; each operation resets its id on `ok`. Update staff modals to check `result.ok`, `isApprovalDismissed(result)`, `result.code === "CONFLICT"`, and `result.message`.
- `use-catalog-admin.ts`: typed approval outcome; non-approved returns `{ ...EMPTY_OUTCOME, ok: false, cancelled: true }`; use `credentials.managerPin`.
- `cash-movement-dialog.tsx`: use `runCommand(send, { approval })`; key request id on command including approver login code, excluding PIN; reset on ok; remove command-path `playSuccess`/`playError` (runCommand owns feedback); ignore dismissed approvals.
- `close-shift-dialog.tsx`: branch with approval only when `hasDiscrepancy`; build command without credentials for id key; use `runCommand`; reset id on ok; remove command-path sound calls; show `result.message` on non-dismissal failure.

- [ ] **Step 4: Run affected tests and confirm GREEN**

Run:
```bash
bun test apps/web/src/features/kds/api/use-preparation-actions.test.ts apps/web/src/features/kds/components/correct-state-dialog.test.tsx apps/web/src/features/kds/components/waste-dialog.test.tsx apps/web/src/features/kds/components/kds-view.test.tsx apps/web/src/features/staff/components/staff-components.test.tsx apps/web/src/features/catalog/lib/run-plan.test.ts apps/web/src/features/shift/components/shift-components.test.ts
```
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add apps/web/src/features/kds apps/web/src/features/staff apps/web/src/features/catalog/api/use-catalog-admin.ts apps/web/src/features/shift/components/cash-movement-dialog.tsx apps/web/src/features/shift/components/close-shift-dialog.tsx
git commit -m "refactor(web): adopt typed manager approval and command results"
```

---

### Task 8: Full verification and cleanup

- [ ] **Step 1: Grep for removed symbols**

Run:
```bash
rg -n "createRequestIds|useAddDraftItem|useUpdateDraftItem|useRemoveDraftItem|draft-edit|survivor-retry|MANAGER_APPROVAL_CANCELLED|MANAGER_APPROVAL_SUPERSEDED|isApprovalDismissal|toApiError|mock\\.module\\(\"@/lib/sound\"" apps/web/src
```
Expected: only the lib command constants/tests and intentional command-code comparisons remain; no deleted symbols, no magic-string message checks, no sound mock in `command.test.ts`.

- [ ] **Step 2: Run full web lint, tests, build**

Run:
```bash
bun run --cwd apps/web lint
bun run --cwd apps/web test
bun run --cwd apps/web build
```
Expected: 0 lint errors, all tests pass, build exit 0. If a failure is clearly pre-existing/unrelated, record exact output and do not fix unrelated code.

- [ ] **Step 3: Verify issue #101 Done-when checklist and clean tree**

- One projection helper and one closure serve POS/Pending Orders with `completedSales` invalidation.
- Six draft hooks, `createRequestIds`, duplicate `toApiError`/shadow `CommandResult` deleted.
- Typed approval outcome and injectable feedback implemented; `command.test.ts` has no sound mock.
- Behavioral tests cover `DraftEditorController`, shared closure, and Manager-approved cancellation through fake adapters.
- `git status --short` clean after commits.
