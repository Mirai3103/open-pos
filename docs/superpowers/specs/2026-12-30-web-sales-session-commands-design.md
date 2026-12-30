# Design Specification: Web Sales Session Command module, shared closure, and Manager Approval outcomes

- **Date:** 2026-12-30
- **Status:** Approved (owner delegated end-to-end)
- **Scope:** `apps/web` only — `features/pos/api/**`, `features/pos/hooks/use-draft-editor.ts`, `features/pos/lib/{draft-edit,survivor-retry}.ts`, `features/pos/lib/selection.ts` consumers, `features/pending-orders/**`, `features/tables/api/use-tables.ts`, `features/guest-orders/**`, `features/kds/api/use-preparation-actions.ts` and its callers, `features/staff/**`, `features/catalog/api/use-catalog-admin.ts`, `features/shift/components/{cash-movement,close-shift}-dialog.tsx`, `lib/command.ts`, and `stores/use-manager-approval-store.ts`
- **Related:** #101, ADR-053, ADR-009, ADR-048, #95

## 1. Intent

Sales Session mutations repeat three jobs that belong to one command seam: reconciling the returned projection into React Query, keeping a retryable `request_id` for the same intent, and closing a Session with the same cache effects from POS and Pending Orders. Manager Approval also leaks a rejection-based protocol into every caller while `runCommand` hardcodes sound calls, making command behavior depend on module mocking.

This change makes one deep Sales Session Command module in `features/pos/api/sales-session-command.ts` own projection cache reconciliation, shared Service Session closure, and draft editing. Requests and UI adapters become thin; behavior is tested through the module's public interface with real `QueryClient`s and fake command/approval/feedback adapters.

## 2. Goals, Non-Goals, Anti-Goals

### Goals

1. One `applySessionProjection` helper owns every Sales Service Session detail write and every related cache invalidation (`serviceSessions` list, `serviceSessions/:id`, `tablesOverview`, `preparationQueue`, `completedSales`) across POS, Pending Orders, Tables, and Guest Orders.
2. One `createServiceSessionClosure` implementation serves both `useCloseFlow` (POS) and `useQuickCloseSession` (Pending Orders). Both paths invalidate `completedSales` (and the closed Session detail plus list), and both keep the close `request_id` stable across retries.
3. A testable `DraftEditorController` replaces the six single-caller draft hooks in `use-pos.ts` and absorbs `lib/survivor-retry.ts` and `lib/draft-edit.ts`. It owns draft command request IDs, merge-survivor retry, post-add quantity patching, and edit diffing.
4. `useManagerApprovalStore.promptApproval` resolves to a discriminated outcome and never rejects for cancel/supersede. `runCommand` accepts optional Manager Approval and injectable audio feedback; `lib/command.test.ts` no longer mocks `@/lib/sound`.
5. `use-staff.ts` uses `CommandResult` and message fields from `lib/command.ts`; its shadow result type and `toApiError` are deleted.
6. `usePreparationActions` uses `runCommand`'s non-throwing `CommandResult` directly, with every KDS/dialog caller updated.
7. Retryable `request_id` ownership lives inside command modules via `createRetryableRequestId`; guest-order UI cards and `use-session-actions.ts` own no request-id state.

### Non-Goals

- No server, Android, guest-app, dependency, generated-client, or business-rule changes.
- No Zustand projection or mirrored Session state (ADR-053); React Query remains authoritative.
- No rewrite of PosView workflows/panels (#97), checkout/dine-in settlement orchestration (#94), or the separate takeaway/dine-in money-path ID modules (`checkout-ids.ts`, `dine-in-ids.ts`).
- No change to reports/inventory/shift/realtime modules owned by parallel issues except the Manager Approval callers named above.
- No new DOM/hook test dependency; behavioral tests use real pure modules, real `QueryClient`, `renderToStaticMarkup`, and fake adapters.

### Anti-Goals

- A successful Session command must not leave a related cache silently stale (especially `completedSales` on POS closure).
- A retry of the same logical command with no prior success must not mint a new `request_id`; a different payload/session or a success must.
- Draft edits that hit a 409 must still invalidate the Session detail and list (the effect #95's `MutationCache` gives generated mutation hooks).
- Manager Approval cancellation must not send the command, play success/error feedback, or invalidate caches.
- A Manager PIN must never become part of a request-id fingerprint.

## 3. Constraints & Decisions

- **ADR-053 is intact:** the command module may write or invalidate React Query cache entries through its injected `QueryClient`; it stores no projection state.
- **#95 is intact:** `resolveForbidden` manual imports and the removed shallow staleness modules are not reintroduced. Hooks using generated mutation hooks keep `MutationCache` 409 reconciliation; raw draft commands explicitly call the same cache invalidation through `applySessionProjection`, because raw calls bypass `MutationCache`.
- **[call] `use-preparation-actions.ts` adopts `runCommand`'s non-throwing `CommandResult` directly.** Its KDS view, Waste/Correct-State dialogs, and tests are updated to inspect `ok`/`value`/`message` instead of wrapping and rethrowing. This removes a second error protocol and makes KDS consistent with inventory/promotions/staff commands.
- **[call] The Sales Session Command module lives at `features/pos/api/sales-session-command.ts`.** It exports `applySessionProjection`, `createServiceSessionClosure`, and `createDraftEditorController`. Other features import it directly (not through `features/pos/index.ts`) to avoid the existing POS↔Tables barrel cycle.
- **[call] `applySessionProjection` writes the raw API envelope to the Session detail key and returns its unwrapped projection.** Writing the envelope preserves every existing `useGetSalesServiceSessionsId` query shape (`select: unwrap` or direct `.data` reads). The helper accepts:
  - `write?: { sessionId?: string | null; response: unknown }` — when `sessionId` is omitted, the projection's own `id` is used; no id means no write.
  - `invalidateSessionIds?: readonly string[]` — other Session details to mark stale (for example, the absorbed Session after a merge).
  - `invalidate?: readonly ("sessionList" | "tablesOverview" | "preparationQueue" | "completedSales")[]`.
- **[call] Cache subsets stay operation-specific but come from one helper.**
  | Operation | Write | Additional invalidations |
  |---|---|---|
  | Draft add/edit/remove | target Session | `sessionList` only on 409 conflict |
  | Start takeaway / next draft | new/target Session | none |
  | Set order note | target Session | `sessionList`, `preparationQueue` |
  | Set service mode | target Session | `sessionList`, `tablesOverview` |
  | Commit / cash / manual-QR / manual discounts | target Session | none |
  | Submit order | target Session | `sessionList` |
  | Abandon / clear draft / withdraw round | target Session | `sessionList`, `tablesOverview` |
  | Merge | survivor Session | absorbed Session detail, `sessionList`, `tablesOverview` |
  | Cancel preparation unit | none | target Session detail, `sessionList`, `preparationQueue` |
  | Start / move dine-in Session | target/new Session | `sessionList`, `tablesOverview` |
  | Table administration | none | `sessionList`, `tablesOverview` |
  | Guest confirm / reject / bill acknowledge | none (confirm later writes the fetched Session) | guest inbox, `sessionList`, `tablesOverview`, and the named Session detail when known |
  | Fulfill preparation units | none | `sessionList` and the named Session detail when known |
  | Close Service Session | none (response is a Completed Sale) | target Session detail, `sessionList`, `completedSales` |
- **[call] `createServiceSessionClosure` owns the close request-id and feedback behavior.** It wraps the injected `send` (the generated close mutation's `mutateAsync` in both hooks, retaining #95 `MutationCache` 409 recovery), uses one `createRetryableRequestId` keyed by Session id (or a hook-held stable `RetryableRequestId` via `deps.requestIds`), runs through `runCommand`, and on success invalidates Session detail, Session list, and completedSales. `useCloseFlow` and `useQuickCloseSession` both call this same factory; neither hand-rolls invalidation or request ids.
- **[call] `DraftEditorController` uses injected command senders defaulting to the generated raw Sales endpoints.** Tests inject fake senders, real `QueryClient`, and a fake `DraftSessionOrchestration` (`ensureSessionId`/`ensureDraft`/`followIfMerged`) passed to `addItem`. The hook creates one controller with the stable `QueryClient` and passes its current orchestration callbacks on each add, avoiding stale closures and render-time ref reads. Because raw senders bypass `MutationCache`, the controller reconciles any 409 via `applySessionProjection({ invalidateSessionIds: [sessionId], invalidate: ["sessionList"] })` before rethrowing.
- **[call] Draft request IDs use one `createRetryableRequestId` per command kind (add, quantity, size, modifiers, note, remove) keyed by session/item/payload.** Add-on-survivor is a new session key, so it mints a new id. Retrying an uncompleted add/edit/remove/quantity operation with the same payload reuses its id; successful operations reset the ids they used.
- **[call] Post-add quantity patch derives the prior quantity from the returned projection, not from a stale prop.** The matching returned line has quantity `previous + 1`; target quantity is `previous + config.quantity`. If no line matches the config, the last returned line is targeted with `previous = 0`. This works whether the add ran on the original Session or its merge survivor.
- **[call] Manager Approval outcome type:**
  ```ts
  type ManagerApprovalOutcome =
    | { status: "approved"; credentials: ManagerApprovalCredentials }
    | { status: "cancelled" }
    | { status: "superseded" };
  ```
  `promptApproval` always resolves. Starting a new prompt resolves the previous pending prompt as `superseded` before installing the new one. `confirm` resolves `approved`; `cancel` resolves `cancelled`; both clear the dialog state.
- **[call] `runCommand` gains overloads and options:**
  - `feedback?: CommandFeedback` (`{ success(): void; error(): void }`), defaulting to the real sound module. Cancellation skips feedback.
  - `approval?: ManagerApprovalRequest` (with an optional `approve?: (request) => Promise<ManagerApprovalOutcome>` adapter defaulting to the store) prompts before calling `send(credentials)`.
  - A dismissed approval returns `{ ok: false, code: "MANAGER_APPROVAL_CANCELLED" | "MANAGER_APPROVAL_SUPERSEDED", message, error }` without calling `send`, feedback, or `invalidate`. `isApprovalDismissed(result)` recognizes both codes.
  - Existing zero-argument `send` callers keep working; approved callers receive `ManagerApprovalCredentials` in `send`.
- **[call] Guest-order payloads are request-id-free at the UI boundary.** `buildConfirmPayload` no longer takes a request id; `PendingOrderCard` and `BillCallCard` emit logical payloads. `useGuestInboxActions` keeps a per-entity map of `createRetryableRequestId` instances keyed by order/bill id and action, adds `request_id` when sending, and deletes the map entry on success. This preserves per-card retry stability without request-id refs in components.
- **[call] Staff commands use one `useRetryableRequestId` per operation, keyed by the payload without `manager_pin`.** They run through `runCommand` with `{ approval, invalidate }`; components read the lib `CommandResult` directly and ignore approval dismissals with `isApprovalDismissed`. `update` keeps its self-edit session refresh inside `send`.
- **[call] Cash Movement and Close Shift dialogs use `runCommand`'s optional approval path.** Command sounds come from `runCommand` (no double chirp/buzz); validation errors still use `playError`. Dismissed approval returns silently without an error buzz. Catalog's multi-step save and KDS Correct State still prompt through the store directly because they own multi-step/dialog flows, but handle the typed outcome without magic-string catches.
- **[call] Manager-approval caller changes:**
  - Catalog save treats any non-`approved` outcome as `{ cancelled: true }`.
  - KDS Correct State returns quietly on non-approved outcomes and removes `isApprovalDismissal`.
  - Staff modals check `result.ok` and `isApprovalDismissed`; errors use `result.code` / `result.message`.
  - Shift dialogs check `result.ok` / `isApprovalDismissed`; successful commands reset their retryable request IDs.

## 4. Approaches

| Approach | Trade-off |
|---|---|
| **A. One command module with injected raw senders + one projection helper (chosen)** | Centralizes cache writes, request IDs, closure, and draft behavior in one testable module. Requires explicit 409 reconciliation for raw draft sends and thin React adapters. |
| B. Keep generated mutation hooks per operation and only extract cache helpers | Minimal change, but leaves six draft wrappers and retry-id copies; controller behavior remains untestable without Bun module mocks. |
| C. Put projection in a Zustand store | Rejected by ADR-053: authoritative Session state stays in React Query. |
| D. Make `runCommand` return a thrown error for approval cancellation | Rejected: keeps exception protocol and duplicates handling in five callers; discriminated outcomes plus `isApprovalDismissed` are explicit. |

## 5. Interface

`apps/web/src/features/pos/api/sales-session-command.ts`:

```ts
export type SessionRelatedCache =
  | "sessionList"
  | "tablesOverview"
  | "preparationQueue"
  | "completedSales";

export interface SessionProjectionInvalidator {
  invalidateQueries(filters: { queryKey: readonly unknown[] }): Promise<unknown>;
}
export type SessionProjectionClient = SessionProjectionInvalidator &
  Pick<QueryClient, "setQueryData">;

export interface SessionProjectionEffect {
  write?: { sessionId?: string | null; response: unknown };
  invalidateSessionIds?: readonly string[];
  invalidate?: readonly SessionRelatedCache[];
}

export function applySessionProjection(
  client: SessionProjectionClient,
  effect: SessionProjectionEffect & { write: { sessionId?: string | null; response: unknown } },
): SalesServiceSessionResponse;
export function applySessionProjection(
  client: SessionProjectionInvalidator,
  effect: SessionProjectionEffect,
): SalesServiceSessionResponse | null;

export interface ServiceSessionClosureDeps {
  client: SessionProjectionInvalidator;
  send: (sessionId: string, command: SalesCloseServiceSessionCommand) => Promise<unknown>;
  feedback?: CommandFeedback;
  requestIds?: RetryableRequestId;
}
export type ServiceSessionClosure = (
  sessionId: string,
) => Promise<CommandResult<SalesCompletedSaleResponse>>;
export function createServiceSessionClosure(
  deps: ServiceSessionClosureDeps,
): ServiceSessionClosure;

export interface DraftItemConfig {
  sizeId?: string;
  selectedOptionIds: string[];
  preparationNote: string;
  quantity: number;
}
export interface DroppedSelection {
  size: boolean;
  gone: string[];
  temporary: string[];
}
export interface DraftLineEdit {
  stored: DraftItemConfig;
  prefill: DraftItemConfig;
  dropped: DroppedSelection;
}

export interface DraftCommandAdapter {
  addItem(sessionId: string, command: SalesAddDraftItemCommand): Promise<unknown>;
  setQuantity(sessionId: string, itemId: string, command: SalesSetDraftItemQuantityCommand): Promise<unknown>;
  setSize(sessionId: string, itemId: string, command: SalesSetDraftItemSizeCommand): Promise<unknown>;
  setModifiers(sessionId: string, itemId: string, command: SalesSetDraftItemModifiersCommand): Promise<unknown>;
  setNote(sessionId: string, itemId: string, command: SalesSetDraftItemNoteCommand): Promise<unknown>;
  removeItem(sessionId: string, itemId: string, command: SalesRemoveDraftItemCommand): Promise<unknown>;
}

export interface DraftSessionOrchestration {
  ensureSessionId: () => Promise<string>;
  ensureDraft: (sessionId: string) => Promise<void>;
  followIfMerged: (sessionId: string) => Promise<string | null>;
}

export interface DraftEditorControllerDeps {
  client: SessionProjectionClient;
  commands?: DraftCommandAdapter;
  mint?: () => string;
}

export interface DraftEditorController {
  openLine(
    item: CatalogSellableItemResponse,
    line: SalesDraftItemResponse,
  ): DraftLineEdit;
  /** Without config: one-tap add using menu defaults. With config: explicit selection. */
  addItem(
    menuItemId: string,
    session: DraftSessionOrchestration,
    config?: DraftItemConfig,
  ): Promise<SalesServiceSessionResponse>;
  /** Applies only changed attributes in the order quantity, modifiers, note, size last. */
  editItem(
    sessionId: string,
    draftItemId: string,
    stored: DraftItemConfig,
    config: DraftItemConfig,
  ): Promise<void>;
  changeQuantity(
    sessionId: string,
    itemId: string,
    quantity: number,
  ): Promise<SalesServiceSessionResponse>;
  removeItem(sessionId: string, itemId: string): Promise<SalesServiceSessionResponse>;
}
export function createDraftEditorController(
  deps: DraftEditorControllerDeps,
): DraftEditorController;
```

`apps/web/src/lib/command.ts`:

```ts
export interface CommandFeedback {
  success: () => void;
  error: () => void;
}
export const defaultCommandFeedback: CommandFeedback;
export type ManagerApprovalPrompt = (
  request: ManagerApprovalRequest,
) => Promise<ManagerApprovalOutcome>;

export interface RunCommandOptions {
  invalidate?: () => Promise<unknown>;
  invalidateOn?: "always" | "success";
  messages?: Record<string, string>;
  feedback?: CommandFeedback;
}
export interface ApprovedRunCommandOptions extends RunCommandOptions {
  approval: ManagerApprovalRequest;
  approve?: ManagerApprovalPrompt;
}
export const MANAGER_APPROVAL_CANCELLED_CODE = "MANAGER_APPROVAL_CANCELLED";
export const MANAGER_APPROVAL_SUPERSEDED_CODE = "MANAGER_APPROVAL_SUPERSEDED";
export function isApprovalDismissed(result: CommandResult<unknown>): boolean;

export function runCommand<T>(
  send: () => Promise<T>,
  options?: RunCommandOptions,
): Promise<CommandResult<T>>;
export function runCommand<T>(
  send: (credentials: ManagerApprovalCredentials) => Promise<T>,
  options: ApprovedRunCommandOptions,
): Promise<CommandResult<T>>;
```

`apps/web/src/stores/use-manager-approval-store.ts`:

```ts
export type ManagerApprovalOutcome =
  | { status: "approved"; credentials: ManagerApprovalCredentials }
  | { status: "cancelled" }
  | { status: "superseded" };

export interface ManagerApprovalState {
  isOpen: boolean;
  request: ManagerApprovalRequest | null;
  resolve: ((outcome: ManagerApprovalOutcome) => void) | null;
  promptApproval: (request: ManagerApprovalRequest) => Promise<ManagerApprovalOutcome>;
  confirm: (creds: ManagerApprovalCredentials) => void;
  cancel: () => void;
}
```

`apps/web/src/features/guest-orders/lib/inbox-helpers.ts`:

```ts
export type GuestOrderConfirmInput = Omit<GuestorderConfirmGuestOrderCommand, "request_id">;
export type GuestOrderRejectInput = Omit<GuestorderRejectGuestOrderCommand, "request_id">;

export function buildConfirmPayload(
  originalItems: readonly GuestorderGuestOrderRequestItemResponse[],
  editedQuantities: Readonly<Record<string, number>>,
  targetSessionId?: string | null,
  createNewSession?: boolean,
): { canConfirm: boolean; payload: GuestOrderConfirmInput | null; ... };
```

## 6. Implementation

### 6.1 Projection reconciliation

- `write`: unwrap the response envelope (`unwrap<SalesServiceSessionResponse>`) so a malformed/error envelope throws before mutating; resolve the target id from `write.sessionId ?? projection.id`; write the raw envelope to `getGetSalesServiceSessionsIdQueryKey(targetId)`. Skip the write when no id exists.
- Invalidate each named related cache with the generated prefix key:
  - `sessionList` → `getGetSalesServiceSessionsQueryKey()`
  - `tablesOverview` → `getGetTablesOverviewQueryKey()`
  - `preparationQueue` → `getGetPreparationQueueQueryKey()` (prefix covers every filter variant)
  - `completedSales` → `getGetSalesCompletedSalesQueryKey()` (prefix covers all filter/cursor variants)
- Then invalidate each `invalidateSessionIds` detail key (deduplicated). Invalidation calls are fire-and-forget (`void`), matching existing hooks.
- Replace direct detail/list/table/prep/completed cache writes and invalidations in `use-pos.ts` (remaining hooks), `use-checkout.ts`, `use-dine-in.ts` (`refetchSession`), `use-session-actions.ts`, `use-manual-discount.ts`, `use-tables.ts`, `use-guest-inbox.ts`, and `use-fulfill-units.ts` with this helper. Non-Session caches (guest inbox, features, catalog) stay outside it.

### 6.2 Shared closure adoption

- `useCloseFlow`: hold one `useRetryableRequestId()` for the hook and call `createServiceSessionClosure` with the generated close hook's current `mutateAsync` as `send` and that request-id source; do not create its own request-id ref. On success set `closedSale` to `result.value`; on failure call `onError(result.message)`. The closure's invalidation covers `completedSales` in addition to list and detail. Keep `recoverySessionId`, `isCloseReady`, recovery effect, and dismiss behavior unchanged (except removing the raw query-key import if only used there).
- `useQuickCloseSession`: use the same closure factory with its own generated close hook and a stable `useRetryableRequestId()`; keep single-in-flight `closingRef` and `closingSessionId` state. Return `CommandResult<SalesCompletedSaleResponse>`; replace the `QuickCloseResult` shape and update `PendingOrdersView` / tests to read `result.value` / `result.message`.
- Closure request IDs: `createServiceSessionClosure` defaults to one `createRetryableRequestId()` keyed by `sessionId` (and accepts a hook-held stable `RetryableRequestId` via `deps.requestIds`), reset after a successful `runCommand`; failures retain the same id for retry.

### 6.3 Draft editor

- Rewrite `features/pos/hooks/use-draft-editor.ts` as a thin React adapter around one controller instance created once with the `QueryClient`. It passes the current `ensureSessionId`/`ensureDraft`/`followIfMerged` callbacks into each `addItem` call, keeps only picker/item/line UI state and pending counter, and delegates `selectItem`, `editDraftItem`, `confirmPicker`, `changeQuantity`, and `removeItem` to the controller, catching errors to set the page error.
- Delete six draft hooks from `use-pos.ts` and remove their imports/tests/mocks. Delete `features/pos/lib/draft-edit.ts`, `features/pos/lib/survivor-retry.ts`, and their test files; move their behavioral coverage into `sales-session-command.test.ts`. Update `item-picker-dialog.tsx` to import `DroppedSelection` from the command module.
- `addItem`: `ensureSessionId`, then `ensureDraft` + add with survivor retry. Add command omits fields when config is absent (server defaults). When config is present, send explicit size/modifiers/note; if `quantity > 1`, apply the post-add quantity patch on the finally used session. On any 409, invalidate that session detail + session list before either retrying on the survivor or rethrowing.
- `editItem`: use `diffDraftItemEdits` (selection utilities) to send only changed attributes; size is last; a stored size with no chosen size sends `size_id: undefined`; no diff sends no request. Each patch updates the cache and a 409 reconciliation applies. Do not reset ids until the whole edit succeeds.
- `openLine`: same dropped-selection logic as the deleted `openDraftLine` (retired/off-menu names in `gone`, temporary names in `temporary`, dropped size leaves prefill undefined, stored remains complete).
- `changeQuantity` / `removeItem`: send with the corresponding retryable id, write projection, reset id on success.

### 6.4 Request-id ownership migration

- `use-session-actions.ts`: delete `createRequestIds`; keep five `createRetryableRequestId` instances (abandon, clearDraft, withdrawRound, merge, cancelUnits) in hook state, keyed by the same logical fingerprint (session/reason/note/target/unit), reset after success. Delete the test block for `createRequestIds` (the lib helper has direct tests).
- Guest orders:
  - `buildConfirmPayload` loses its `requestId` parameter and emits `GuestOrderConfirmInput` (no `request_id`). Update helper tests and callers.
  - `PendingOrderCard`: remove `newRequestId`, request-id refs, and payload-key logic; pass logical confirm/reject payloads to callbacks.
  - `BillCallCard`: remove `newRequestId`/`requestIdRef`; callbacks take no request id; both checkout-open and acknowledge call the same acknowledge action.
  - `GuestInboxDrawer` passes the request-id-free handlers.
  - `useGuestInboxActions`: per-entity map of `createRetryableRequestId` instances for confirm/reject/acknowledge; add `request_id` in the hook before sending; delete map entries on success. Keep existing error behavior (`isConflictError` refreshes inbox) and projection invalidation through `applySessionProjection`.
- `use-staff.ts`: four `useRetryableRequestId` instances; key payloads exclude `manager_pin`; reset on `result.ok`. Delete `toApiError` and the local `CommandResult` type.

### 6.5 Manager Approval and command results

- Store: remove `reject`; resolve previous pending as `superseded`; `confirm` → `approved` with credentials; `cancel` → `cancelled`; clear request/resolve after settle. Update store tests to assert resolved outcomes.
- `runCommand`:
  - Options parse feedback default; when `approval` is present call `approve` (default `useManagerApprovalStore.getState().promptApproval`). If outcome is cancelled/superseded, return the dismissal result immediately without send/feedback/invalidate. If approval adapter throws, map it like a command failure with error feedback (defensive only; store never rejects).
  - On approved, pass `credentials` to `send`. Success calls `feedback.success`; failure calls `feedback.error`; FEATURE_DISABLED still skips invalidate.
  - `command.test.ts` removes the `mock.module("@/lib/sound")` setup/counters and passes fake feedback; adds approval-cancelled/superseded/approved cases with fake `approve`, `send`, and `feedback`.
- `use-preparation-actions.ts`: methods return `Promise<CommandResult<T>>`; `run` returns `runCommand(mutate, { invalidate, invalidateOn: "success" })` directly. Update `kds-view.tsx`, `waste-dialog.tsx`, `correct-state-dialog.tsx`, `use-preparation-actions.test.ts`, and `kds-view.test.tsx` stubs.
- `use-staff.ts` / staff modals: `run` invokes `runCommand` with `{ approval, invalidate }`; modal components close on `ok`, ignore `isApprovalDismissed`, show `result.message`, and use `result.code === "CONFLICT"` where needed.
- `use-catalog-admin.ts`, `correct-state-dialog.tsx`, `cash-movement-dialog.tsx`, `close-shift-dialog.tsx`: replace try/catch magic-string checks with typed outcome checks. Cash movement and close shift go through `runCommand` with approval; remove duplicate command-path sound calls.
- `use-preparation-actions.test.ts` keeps its queue/feature invalidation and rethrow-free assertions: success returns `{ ok: true, value }`, failure returns `{ ok: false, code, message, error }` with the identical original `error` and no queue invalidation.

### 6.6 Deleted symbols/files

- `features/pos/lib/draft-edit.ts`, `features/pos/lib/survivor-retry.ts` and their tests.
- Six draft hooks in `features/pos/api/use-pos.ts`: `useAddDraftItem`, `useUpdateDraftItemQuantity`, `useUpdateDraftItemSize`, `useUpdateDraftItemModifiers`, `useUpdateDraftItemPreparationNote`, `useRemoveDraftItem`.
- `createRequestIds` in `features/pos/api/use-session-actions.ts`.
- Shadow `CommandResult` and `toApiError` in `features/staff/api/use-staff.ts`.
- `isApprovalDismissal` in `features/kds/components/correct-state-dialog.tsx`.
- Request-id refs/imports in `guest-orders/components/pending-order-card.tsx` and `bill-call-card.tsx`.

## 7. Test Strategy

- New `apps/web/src/features/pos/api/sales-session-command.test.ts`:
  - `applySessionProjection`: real `QueryClient`; writes raw envelope under explicit/inferred Session id, returns unwrapped projection; invalidates each related cache key and extra Session details; no id skips write; error envelope throws before write.
  - Shared closure: fake `send` + real `QueryClient` + fake feedback; success returns sale, chirps once, invalidates Session detail/list/completedSales, sends a `request_id`; failure buzzes, returns original error, keeps same id for retry; success resets it; second session gets a different id.
  - `DraftEditorController`:
    - merge-survivor retry: add 409 → `followIfMerged` returns survivor → ensureDraft/add run on survivor with a new request id, projection stored under survivor, original detail/list invalidated.
    - add failure not merged rethrows original 409 after invalidation; non-409 does not follow.
    - post-add quantity patch: config quantity 3 on new line patches to 3; existing matching line quantity 2 + config quantity 3 returns/patches to 5; simple no-config add sends only `menu_item_id` and no patch.
    - edit diffing: opens a line with dropped options/size; sends only changed attributes in quantity → modifiers → note → size order; clearing a dropped size sends `size_id: undefined`; identical config sends nothing; retry after a partial failure reuses the failed/earlier request ids.
    - simple retry: failed quantity/remove reuses request id; success resets.
- Update `lib/command.test.ts`: incorporate fake feedback; approval cancelled/superseded do not call send/feedback/invalidate and expose dismissal code; approved passes credentials and calls feedback/invalidate; adapter exception returns mapped failure.
- Update `stores/use-manager-approval-store.test.ts`: typed outcomes for confirm/cancel/supersede, state cleanup.
- Update existing tests and add focused coverage where contracts moved:
  - `use-pos.test.ts` drops deleted hook assertions; `pos-view.test.tsx` mock drops deleted hooks.
  - `use-session-actions.test.ts` drops `createRequestIds` cases.
  - `inbox-helpers.test.ts` asserts payloads without `request_id`; `buildConfirmPayload` signature updated.
  - `use-preparation-actions.test.ts` non-throwing results; `kds-view.test.tsx` idle stubs return `CommandResult` shapes.
  - `pending-orders-view.test.tsx` quick-close fake returns `CommandResult` with `value`; `use-fulfill-units.test.ts` retains invalidation expectations through the helper.
  - Update any affected staff/shift/catalog dialog tests/types.

## 8. Verification

- Run targeted files during each task, then:
  - `bun run --cwd apps/web lint`
  - `bun run --cwd apps/web test`
  - `bun run --cwd apps/web build`
- Confirm no references remain to: `useAddDraftItem`, `useUpdateDraftItem*`, `useRemoveDraftItem`, `createRequestIds`, `MANAGER_APPROVAL_CANCELLED`/`MANAGER_APPROVAL_SUPERSEDED` magic-string catches, `isApprovalDismissal`, `toApiError`, `draft-edit`, `survivor-retry`, or `mock.module("@/lib/sound")` in `command.test.ts`.
- Confirm `useCloseFlow` and `useQuickCloseSession` both call the shared closure and both invalidate `completedSales`; confirm every named cache writer in the seven original files now goes through `applySessionProjection`.
- Confirm `git status` is clean after commits and every issue "Done when" item is checked against code and tests.
