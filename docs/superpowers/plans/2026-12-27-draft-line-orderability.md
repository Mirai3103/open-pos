# Draft Line Orderability Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Mark draft lines whose required Modifier Group was retired (or whose live catalog dependencies broke) using `internal/orderability`, refuse un-orderable required groups on `AddDraftItem` and `AcceptGuestOrderRound`, and display accurate Vietnamese warnings and removal guidance in the web POS.

**Architecture:** `internal/orderability` gains two pure, additive helpers (`CheckGroups`, `CheckDraftLine`). `internal/sales` reuses its existing batched `ListEffectiveModifierGroupsForCommit` plus one conditional batched `ListModifierOptionsByGroupIDs` query in `loadDraftItems`, `AddDraftItem`, and `addGuestRoundItem`, translating `orderability.Reason` into Sales' own wire codes (`unavailable_reason`) and 409 error codes (`MODIFIER_GROUP_RETIRED`, `MODIFIER_GROUP_UNAVAILABLE`). The web POS renders exact Vietnamese badges and hints in `DraftItemRow` (shared by takeaway and dine-in).

**Tech Stack:** Go, sqlc (`C:/Users/Laffy/go/bin/sqlc.exe` if not on PATH), swaggo, Orval, React/TypeScript, Bun test, Postgres (integration tests).

**Spec:** `docs/superpowers/specs/2026-12-27-draft-line-orderability-design.md`. Read sections 2 to 7 before starting.

## Global Constraints

- `internal/orderability` changes are strictly additive: keep all existing `Reason` values, `Check` rule order, and `Select` untouched (branch #81 may reuse it). `internal/orderability` imports only stdlib and `github.com/google/uuid`.
- `internal/sales` must not import `internal/catalog` in non-test code (ADR-012 / ADR-096).
- Do not add a new copy of the effective-group SQL algebra; reuse `ListEffectiveModifierGroupsForCommit`.
- Do not hand-edit `apps/server/internal/platform/database/sqlc/*`, `apps/server/api/openapi/*`, or `apps/web/src/api/generated/*`; regenerate them with `sqlc generate` and `task codegen`.
- Items of a retired Category keep ADR-096's behaviour: no warning on draft lines, no refusal in `AddDraftItem`, `Commit`, or `AcceptGuestOrderRound`.
- Unfinished draft selections stay allowed (no Size on a sized item; 0 options on a satisfiable required group).
- UI text is plain Vietnamese, no unnecessary English; never show `"Tạm hết hàng"` for a retired modifier group.
- Never stop, reset, or restart Postgres; use only database `cafe_pos_w80_test` and `-p 2` on Go tests to respect shared RAM limits.
- Commits: conventional message, NO `Co-Authored-By` or AI attribution. One commit per task; every commit must compile and pass its checks independently.

All Go commands run from `apps/server`. Integration command, written `ITEST <packages>` below (PowerShell syntax):

```powershell
$env:TEST_DATABASE_URL='postgres://cafe_pos:cafe_pos_dev@localhost:5432/cafe_pos_w80_test?sslmode=disable'; go test -count=1 -p 2 -tags=integration <packages>
```

Before every Go commit: `gofmt -l internal cmd` prints nothing; `go vet ./...` and `go vet -tags=integration ./...` pass.

## Review Focus

1. Required group retired when the draft line *already has* an option selected from that group: `CheckDraftLine` returns `ReasonGroupRetired` (`MODIFIER_GROUP_RETIRED`), NOT `ReasonOptionRetired`.
2. Optional group retired: `OK` when nothing from it is selected; `ReasonOptionRetired` (`MODIFIER_OPTION_RETIRED`) when an option from it is selected.
3. Retired Category: draft line stays `available: true`, `unavailable_reason: null`; `AddDraftItem` and `AcceptGuestOrderRound` still accept it.
4. `ListActiveSessions` query count stays O(1) constant across 1× vs 3× sessions even when drafts include active required groups.
5. `MENU_STALE_CODES.size` test in `apps/web/src/lib/menu-staleness.test.ts` updated from `13` to `15`.
6. Removing a broken draft line (`RemoveDraftItem`, `ClearOrderDraft`) always succeeds; `DraftItemRow` renders a prominent `"Xóa món"` button for `MODIFIER_GROUP_RETIRED` and `MENU_ITEM_RETIRED`.

---

### Task 1: Additive `CheckGroups` and `CheckDraftLine` in `internal/orderability`

**Files:**
- Modify: `apps/server/internal/orderability/orderability.go` (extract `CheckGroups`, call it from `Check`)
- Create: `apps/server/internal/orderability/draft.go` (`DraftLine`, `CheckDraftLine`)
- Modify: `apps/server/internal/orderability/orderability_test.go` (add `TestCheckGroups`)
- Create: `apps/server/internal/orderability/draft_test.go` (add `TestCheckDraftLine`)

**Interfaces:** Produces `CheckGroups(groups []Group, options map[uuid.UUID][]Option) Reason`, `type DraftLine struct`, and `CheckDraftLine(d DraftLine) Reason` matching spec section 2.

- [ ] **Step 1: Write unit tests first.**
  - In `orderability_test.go`, add `TestCheckGroups` covering: empty groups (`OK`), retired optional group (`OK`), active optional group with 0 options (`OK`), retired required group even with orderable options (`ReasonGroupRetired`), active required group with fewer orderable options than `MinSelections` (`ReasonGroupUnsatisfiable`), active required group with retired+available mix below `MinSelections` (`ReasonGroupUnsatisfiable`), active required group satisfied (`OK`), and caller-order precedence (first unsatisfiable before second retired returns `ReasonGroupUnsatisfiable`).
  - Create `draft_test.go` (package `orderability_test`) with table-driven `TestCheckDraftLine`:

| Case | want |
|---|---|
| available direct item, no groups, no selected options | `OK` |
| available sized item, `Size == nil` (incomplete draft) | `OK` |
| available item with active satisfiable required group, 0 selected (incomplete draft) | `OK` |
| `CategoryRetired: true` and `Item.Retired: true` | `ReasonCategoryRetired` |
| `Item.Retired: true` and `Item.Available: false` | `ReasonItemRetired` |
| `Item.Available: false` and chosen Size retired | `ReasonItemUnavailable` |
| chosen Size retired and unavailable | `ReasonSizeRetired` |
| chosen Size unavailable | `ReasonSizeUnavailable` |
| required group retired, no option selected | `ReasonGroupRetired` |
| required group retired, option from that group selected (must report group, not option) | `ReasonGroupRetired` |
| active required group with all options unavailable, option selected | `ReasonGroupUnsatisfiable` |
| optional group retired, no option selected | `OK` |
| optional group retired, option from that group selected (`Option.Retired: false`, `Group.Retired: true`) | `ReasonOptionRetired` |
| selected option belonging to group not in `Groups` (detached/excluded) | `ReasonOptionNotOffered` |
| selected option retired and unavailable (active group) | `ReasonOptionRetired` |
| selected option unavailable (active group with another orderable option) | `ReasonOptionUnavailable` |
| valid chosen Size + valid selected option in active required group | `OK` |

- [ ] **Step 2:** Run `go test -p 2 ./internal/orderability/...` and confirm compilation fails (undefined `CheckGroups`, `DraftLine`, `CheckDraftLine`).
- [ ] **Step 3: Implement** `CheckGroups` in `orderability.go` (calling it from `Check`) and `DraftLine` / `CheckDraftLine` in `draft.go` exactly as specified in spec section 2.
- [ ] **Step 4: Verify:**
  - `go test -count=1 -p 2 ./internal/orderability/... ./internal/catalog/... ./internal/guestorder/... ./internal/sales/...` passes (all existing `Check`, `Select`, and `BuildSnapshot` tests remain green).
  - `go list -deps ./internal/orderability | Select-String open-pos` prints only `internal/orderability`.
  - `gofmt -l internal cmd` is empty; `go vet ./...` and `go vet -tags=integration ./...` pass.
- [ ] **Step 5: Commit** `feat(orderability): add CheckGroups and CheckDraftLine for draft orderability`

---

### Task 2: Service Session draft-line orderability reason (SQL + `internal/sales` projection & DTO)

**Files:**
- Modify: `apps/server/sql/queries/sales.sql`
  - Replace `ListDraftItems` with `HasDraftItems :one` (`SELECT EXISTS (SELECT 1 FROM order_draft_items WHERE order_draft_id = $1) AS has_items;`).
  - Update `ListDraftItemsByDraftIDs`: remove the SQL `available` expression; add `mi.available AS item_available`, `(mi.retired_at IS NOT NULL) AS item_retired`, `s.available AS size_available`, `(s.retired_at IS NOT NULL) AS size_retired`.
  - Update `ListDraftItemModifierOptionsByDraftIDs`: add `o.available AS option_available`, `(o.retired_at IS NOT NULL) AS option_retired`, `(g.retired_at IS NOT NULL) AS group_retired`.
  - Add `ListModifierOptionsByGroupIDs :many` (spec section 3.1).
  - Update the doc comment on `ListEffectiveModifierGroupsForCommit` to note it also serves draft-line reads and `AddDraftItem`.
- Regenerate: `apps/server/internal/platform/database/sqlc/*` via `sqlc generate`
- Modify: `apps/server/internal/sales/guest_round.go` (`ensureEmptyEditableDraft` calls `q.HasDraftItems` instead of `q.ListDraftItems`)
- Modify: `apps/server/internal/sales/dto.go` (add `DraftItemUnavailable*` constants and `UnavailableReason *string` with `enums:` and `extensions:"x-nullable"` on `DraftItemResponse`)
- Modify: `apps/server/internal/sales/projection.go` (`loadDraftItems` loads effective groups + conditional required-group options, evaluates `orderability.CheckDraftLine`, sets `Available` and `UnavailableReason` via `draftLineUnavailableReason`)
- Test:
  - Create: `apps/server/internal/sales/draft_orderability_test.go` (unit tests for `draftLineUnavailableReason`)
  - Modify: `apps/server/internal/sales/dto_test.go` (`TestDraftItemResponseNullables` asserts `"unavailable_reason":null` and non-null serialization)
  - Modify: `apps/server/internal/sales/projection_integration_test.go` (draft line orderability cases)
  - Modify: `apps/server/internal/sales/list_sessions_batch_integration_test.go` (add a drafting session with an active required group to `seedVariedSessions` and verify `TestListActiveSessionsMatchesSingleReads` + `TestListActiveSessionsQueryCountIsConstant`)

**Interfaces:** Consumes `orderability.CheckDraftLine`, `orderability.DraftLine`. Produces `DraftItemResponse.UnavailableReason` and `DraftItemUnavailable*` constants (spec section 4).

- [ ] **Step 1: Update `sql/queries/sales.sql` and run `sqlc generate`** (`C:/Users/Laffy/go/bin/sqlc.exe generate` from `apps/server`). Verify `git diff --stat internal/platform/database/sqlc` shows only the expected query changes.
- [ ] **Step 2: Update `guest_round.go`** (`ensureEmptyEditableDraft` switches `q.ListDraftItems` -> `q.HasDraftItems`).
- [ ] **Step 3: Update `dto.go` and write unit tests (`dto_test.go`, `draft_orderability_test.go`).**
  - `draft_orderability_test.go` (package `sales`) tests every row in spec section 4.2's translation table, plus an unexpected reason (e.g., `orderability.ReasonCategoryRetired` or `orderability.ReasonPricingInvalid`) returning a non-nil error.
  - `dto_test.go` checks `newDraftItemResponse()` marshals `"unavailable_reason":null`, and a populated `UnavailableReason` marshals `"unavailable_reason":"MODIFIER_GROUP_RETIRED"`.
- [ ] **Step 4: Implement `loadDraftItems` and `draftLineUnavailableReason` in `projection.go`.**
  - Early return empty map if `len(itemRows) == 0` (avoids option/group queries on empty drafts).
  - Deduplicate `menuItemIDs` across `itemRows`; call `q.ListEffectiveModifierGroupsForCommit(ctx, menuItemIDs)` once and group into `map[uuid.UUID][]orderability.Group`.
  - Collect deduplicated `activeRequiredGroupIDs` (groups where `!g.Retired && g.MinSelections > 0`). Only when `len(activeRequiredGroupIDs) > 0`, call `q.ListModifierOptionsByGroupIDs(ctx, activeRequiredGroupIDs)` once and group into `map[uuid.UUID][]orderability.Option`.
  - Build `selectedByItem` (both `[]SelectedModifierOptionResponse` and `[]orderability.Option` with `Retired: optionRetired || groupRetired`) from `optionRows`.
  - Per `itemRow`:
    - Convert `item_retired` via `sqlBool`.
    - Build `*orderability.Size` only when `row.SizeID.Valid` (using `row.SizeAvailable.Bool` and `sqlBool(row.SizeRetired, ...)`).
    - Pass `Item.CategoryRetired: false` with a comment citing ADR-096.
    - Call `reason := orderability.CheckDraftLine(...)`, translate via `draftLineUnavailableReason(reason)`.
    - Set `Available: reason == orderability.OK`, `UnavailableReason: wireReason`.
- [ ] **Step 5: Write integration tests.**
  - In `projection_integration_test.go`, add `TestDraftItemProjectionOrderabilityReasons` testing both `GetServiceSession` and `ListActiveSessions` for:
    1. Required group retired (with NO option selected, AND with an option from that group selected) -> `Available: false`, `UnavailableReason: "MODIFIER_GROUP_RETIRED"`.
    2. Active required group whose options are all `available = false` -> `Available: false`, `UnavailableReason: "MODIFIER_GROUP_UNAVAILABLE"`.
    3. Optional group retired with no option selected -> `Available: true`, `UnavailableReason: nil`.
    4. Optional group retired with an option from it selected -> `Available: false`, `UnavailableReason: "MODIFIER_OPTION_RETIRED"`.
    5. Item retired -> `Available: false`, `UnavailableReason: "MENU_ITEM_RETIRED"`; Item unavailable -> `Available: false`, `UnavailableReason: "MENU_ITEM_UNAVAILABLE"`.
    6. Chosen Size retired -> `SIZE_RETIRED`; chosen Size unavailable -> `SIZE_UNAVAILABLE`.
    7. Selected option unavailable (active group with another orderable option) -> `MODIFIER_OPTION_UNAVAILABLE`; selected option from excluded/detached group -> `MODIFIER_OPTION_INVALID`.
    8. Item in a retired Category -> `Available: true`, `UnavailableReason: nil` (ADR-096).
    9. Incomplete draft (sized item with `size_id = NULL`, or active satisfiable required group with 0 selected) -> `Available: true`, `UnavailableReason: nil`.
  - In `list_sessions_batch_integration_test.go`, inside `seedVariedSessions`, seed a **fresh** Menu Item with a **fresh** active required Modifier Group (1 available option) and add it to `drafting` (do not mutate shared `env.CoffeeID` or `env.ToppingGroupID`, because `TestListActiveSessionsQueryCountIsConstant` calls `seedVariedSessions` three times on one `env`). This exercises the `ListModifierOptionsByGroupIDs` query and pins O(1) constant query count across 1× vs 3× sessions, and verifies `TestListActiveSessionsMatchesSingleReads` passes.
- [ ] **Step 6: Verify:**
  - `go test -count=1 -p 2 ./internal/sales/... ./internal/orderability/...`
  - `ITEST ./internal/sales/... ./internal/guestorder/...` (check `TestListActiveSessionsQueryCountIsConstant` output to confirm exact query count is constant!)
  - `gofmt -l internal cmd`, `go vet ./...`, `go vet -tags=integration ./...`.
- [ ] **Step 7: Commit** `feat(sales): project draft line orderability reasons from orderability module`

---

### Task 3: Refuse un-orderable required groups in `AddDraftItem` and `AcceptGuestOrderRound`

**Files:**
- Modify: `apps/server/internal/sales/errors.go` (add `ErrModifierGroupRetired`, `ErrModifierGroupUnavailable` and `httpErrors` mappings to `409 MODIFIER_GROUP_RETIRED` and `409 MODIFIER_GROUP_UNAVAILABLE`)
- Modify: `apps/server/internal/sales/catalog_resolution.go` (add `loadAndRequireOrderableGroups(ctx, q, itemID, itemName) ([]uuid.UUID, error)` reusing `ListEffectiveModifierGroupsForCommit`, `ListModifierOptionsByGroupIDs`, and `orderability.CheckGroups`)
- Modify: `apps/server/internal/sales/draft_add.go` (`resolveAddedOptionIDs` uses `loadAndRequireOrderableGroups` before defaults/option validation)
- Modify: `apps/server/internal/sales/guest_round.go` (`addGuestRoundItem` uses `loadAndRequireOrderableGroups` before `validateModifierOptionsForGroups`)
- Modify: `apps/server/internal/sales/errors_test.go` (pin both new 409 codes)
- Modify: `apps/server/internal/sales/draft_add_integration_test.go` (new tests for required group checks + unfinished selections + retired Category)
- Modify: `apps/server/internal/sales/guest_round_integration_test.go` (new tests for retired/unavailable required group + retired Category acceptance)
- Modify: `apps/server/internal/guestsales/round_acceptor_test.go` (pin forwarding of `ErrModifierGroupRetired` and `ErrModifierGroupUnavailable` to `409 MODIFIER_GROUP_RETIRED` / `409 MODIFIER_GROUP_UNAVAILABLE`)

**Interfaces:** Consumes `orderability.CheckGroups`, `ListEffectiveModifierGroupsForCommit`, `ListModifierOptionsByGroupIDs`. Produces `ErrModifierGroupRetired` (`409 MODIFIER_GROUP_RETIRED`) and `ErrModifierGroupUnavailable` (`409 MODIFIER_GROUP_UNAVAILABLE`).

- [ ] **Step 1: Add sentinels & HTTP mappings in `errors.go` and unit tests in `errors_test.go` and `guestsales/round_acceptor_test.go`.**
  - `ErrModifierGroupRetired = errors.New("a required modifier group is retired")` -> `409 MODIFIER_GROUP_RETIRED`
  - `ErrModifierGroupUnavailable = errors.New("a required modifier group has no valid available selection")` -> `409 MODIFIER_GROUP_UNAVAILABLE`
- [ ] **Step 2: Implement `loadAndRequireOrderableGroups` in `catalog_resolution.go`.**
  - Calls `q.ListEffectiveModifierGroupsForCommit(ctx, []uuid.UUID{menuItemID})`.
  - Builds `[]orderability.Group`, `[]uuid.UUID` (all effective group IDs), and `activeRequiredGroupIDs`.
  - If `len(activeRequiredGroupIDs) > 0`, calls `q.ListModifierOptionsByGroupIDs(ctx, activeRequiredGroupIDs)` and builds `map[uuid.UUID][]orderability.Option`.
  - Calls `orderability.CheckGroups(groups, optionsByGroup)`:
    - `ReasonGroupRetired` -> `fmt.Errorf("%w: %s", ErrModifierGroupRetired, itemName)`
    - `ReasonGroupUnsatisfiable` -> `fmt.Errorf("%w: %s", ErrModifierGroupUnavailable, itemName)`
  - Returns `effectiveGroupIDs, nil`.
  - Keep `effectiveGroupIDs` / `validateModifierOptions` (using `ListEffectiveModifierGroupIDs`) intact for `SetDraftItemModifiers` (draft edits remain shallow).
- [ ] **Step 3: Wire `loadAndRequireOrderableGroups` into `draft_add.go` and `guest_round.go`.**
  - In `draft_add.go`: `resolveAddedOptionIDs(ctx, q, item.ID, item.Name, cmd.ModifierOptionIDs)` calls `loadAndRequireOrderableGroups` first, then either loads defaults (skipping `q.ListDefaultModifierOptionIDs` when `len(groupIDs) == 0`) + `validateModifierOptionsForGroups` (when `requested == nil`) or runs `validateModifierOptionsForGroups(ctx, q, groupIDs, *requested)` (when `requested != nil`). Delete `defaultOptionIDs` from `catalog_resolution.go` (`draft_add.go:233` is its only caller).
  - In `guest_round.go`: `addGuestRoundItem` calls `loadAndRequireOrderableGroups(ctx, q, menuItem.ID, menuItem.Name)` then `validateModifierOptionsForGroups(ctx, q, groupIDs, optionIDs)`.
- [ ] **Step 4: Write integration tests.**
  - In `draft_add_integration_test.go`:
    - Adding an item whose required Modifier Group is retired (both with `ModifierOptionIDs: nil`, with `&[]uuid.UUID{}`, and with an option from that group) returns `ErrModifierGroupRetired` (and does not mutate or increment an existing line).
    - Adding an item whose active required Modifier Group has fewer orderable options than `min_selections` (e.g., all options `available = false`, or `min = 2` with only 1 available) returns `ErrModifierGroupUnavailable`.
    - Adding an item with an active satisfiable required Modifier Group and `ModifierOptionIDs: &[]uuid.UUID{}` (or `nil` with no defaults) **succeeds** (unfinished selection stays allowed).
    - Adding an item with a retired **optional** Modifier Group and `ModifierOptionIDs: &[]uuid.UUID{}` **succeeds**.
    - Adding an item whose **Category** is retired **succeeds** (ADR-096).
    - `RemoveDraftItem` and `ClearOrderDraft` still succeed on a line whose required group was retired after adding; `SetDraftItemQuantity` / `SetDraftItemNote` / `SetDraftItemModifiers` (with empty list) remain unblocked.
  - In `guest_round_integration_test.go`:
    - `AcceptGuestOrderRound` returns `ErrModifierGroupRetired` when a required group was retired after the guest chose an option from it.
    - `AcceptGuestOrderRound` returns `ErrModifierGroupUnavailable` when all options of an active required group became unavailable.
    - `AcceptGuestOrderRound` still **succeeds** when only the item's Category was retired (ADR-096).
- [ ] **Step 5: Verify (including indirect packages):**
  - `go test -count=1 -p 2 ./internal/sales/... ./internal/guestsales/... ./internal/guestorder/... ./internal/orderability/...`
  - `ITEST ./internal/sales/... ./internal/guestorder/... ./internal/preparation/... ./internal/inventory/...`
  - `gofmt -l internal cmd`, `go vet ./...`, `go vet -tags=integration ./...`.
- [ ] **Step 6: Commit** `feat(sales): refuse un-orderable required modifier groups on draft add and guest accept`

---

### Task 4: Regenerate OpenAPI Swagger and Web TypeScript client

**Files:**
- Modify: `apps/server/internal/sales/http.go` (update `handleAddDraftItem` swagger `@Description` to note 409 when a required Modifier Group is retired or has no valid available selection)
- Regenerate: `apps/server/api/openapi/*` and `apps/web/src/api/generated/*` via `task codegen` (run `bun install` at repo root first if `node_modules` is absent in the worktree)

- [ ] **Step 1:** Update `@Description` on `handleAddDraftItem` in `apps/server/internal/sales/http.go`.
- [ ] **Step 2:** From repo root, ensure `node_modules` is installed (`bun install` if needed), then run `task codegen`.
- [ ] **Step 3: Inspect generated output:**
  - Verify `apps/web/src/api/generated/models/salesDraftItemResponse.ts` carries `unavailable_reason?: SalesDraftItemResponseUnavailableReason;` (nullable) and `salesDraftItemResponseUnavailableReason.ts` exports all 9 enum values from spec section 4.
  - Verify no unintended files changed outside `api/openapi/` and `src/api/generated/` (plus `sales/http.go`).
- [ ] **Step 4: Verify:**
  - From `apps/web`: `bun run build` and `bun run test` pass with the updated generated types.
  - From `apps/server`: `go vet ./...` passes.
- [ ] **Step 5: Commit** `chore(codegen): regenerate openapi and web client for draft line unavailable_reason`

---

### Task 5: Web POS draft-line warning UI, Vietnamese messages, and menu staleness

**Files:**
- Create: `apps/web/src/features/pos/lib/draft-item-status.ts`
- Create: `apps/web/src/features/pos/lib/draft-item-status.test.ts`
- Modify: `apps/web/src/features/pos/components/draft-item-row.tsx`
- Modify: `apps/web/src/features/pos/components/draft-panel.test.tsx`
- Modify: `apps/web/src/features/pos/components/dine-in-panel.test.tsx`
- Modify: `apps/web/src/lib/error-messages.ts`
- Modify: `apps/web/src/lib/error-messages.test.ts`
- Modify: `apps/web/src/lib/menu-staleness.ts`
- Modify: `apps/web/src/lib/menu-staleness.test.ts`
- Modify: `apps/web/src/features/guest-orders/lib/inbox-helpers.test.ts`

**Interfaces:** Consumes generated `SalesDraftItemResponse` and `SalesDraftItemResponseUnavailableReason`. Produces `getDraftItemWarning(item)` in `draft-item-status.ts` matching spec section 7.

- [ ] **Step 1: Write `draft-item-status.test.ts` first** covering every row of spec section 7.2's table:
  - `available: true, unavailable_reason: null` -> `null`
  - Every one of the 9 `unavailable_reason` codes -> exact Vietnamese `badge`, `hint`, `tone`, and `mustRemove`
  - `available: false, unavailable_reason: undefined` (and `null`) -> defensive fallback `{ badge: "Tạm hết hàng", hint: null, tone: "warning", mustRemove: false }`
  - `MODIFIER_GROUP_RETIRED` badge and hint do **not** contain `"Tạm hết hàng"`.
- [ ] **Step 2: Implement `apps/web/src/features/pos/lib/draft-item-status.ts`.**
- [ ] **Step 3: Update `apps/web/src/features/pos/components/draft-item-row.tsx`** per spec section 7.3:
  - Replace `isAvailable` badge check with `const warning = getDraftItemWarning(item)`.
  - When `warning` is present, render badge with `warning.tone === "destructive"` (`bg-destructive-soft text-destructive border-destructive/30`) vs `warning.tone === "warning"` (`bg-warning-soft text-warning border-warning/30`).
  - When `warning?.hint` is non-null, render `<p role="status" ...>{warning.hint}</p>` beneath options/note.
  - When `warning?.mustRemove` is `true`:
    - Render the top info container without `role="button"`, `tabIndex`, `cursor-pointer`, or `onClick`/`onKeyDown` (so staff are not misled into tapping an uneditable row).
    - Disable `-` and `+` stepper buttons.
    - Render the remove button prominently with visible `"Xóa món"` text next to `Trash2` (`min-h-[44px] px-3 rounded-xl bg-destructive-soft text-destructive border border-destructive/30 hover:bg-destructive/20`), preserving `aria-label="Xóa món"` and keeping it enabled (unless `disabled` is true).
- [ ] **Step 4: Update `error-messages.ts`, `error-messages.test.ts`, `menu-staleness.ts`, and `menu-staleness.test.ts`.**
  - Add `MODIFIER_GROUP_RETIRED` and `MODIFIER_GROUP_UNAVAILABLE` to `ERROR_MESSAGES` with exact texts from spec section 7.4, and update `COMMIT_MODIFIER_GROUP_RETIRED`.
  - Add `"MODIFIER_GROUP_RETIRED"` and `"MODIFIER_GROUP_UNAVAILABLE"` to `MENU_STALE_CODES`; update `menu-staleness.test.ts` expected size from `13` to `15` and assert both new codes return `true`.
  - In `apps/web/src/features/guest-orders/lib/inbox-helpers.test.ts`, add assertions that `guestOrderErrorMessage` maps `MODIFIER_GROUP_RETIRED` and `MODIFIER_GROUP_UNAVAILABLE` to their Vietnamese texts via `messageForError` fallback.
- [ ] **Step 5: Update component tests (`draft-panel.test.tsx`, `dine-in-panel.test.tsx`).**
  - In `draft-panel.test.tsx`:
    - Existing `mockItemUnavailable` test (`available: false`, no `unavailable_reason`) stays green (`"Tạm hết hàng"`).
    - Add test for `MODIFIER_GROUP_RETIRED`: asserts `"Nhóm tùy chọn ngừng bán"`, `"Nhóm tùy chọn bắt buộc đã ngừng bán. Xóa món khỏi đơn."`, does NOT contain `"Tạm hết hàng"`, remove button stays enabled with `"Xóa món"` and `aria-label="Xóa món"`, top block is not `role="button"`, and stepper buttons are disabled.
    - Add test for `MODIFIER_GROUP_UNAVAILABLE` (`"Hết tùy chọn bắt buộc"`), `MENU_ITEM_RETIRED` (`"Món đã ngừng bán"`, `mustRemove`), and `MODIFIER_OPTION_RETIRED` (`"Tùy chọn ngừng bán"`, still editable).
  - In `dine-in-panel.test.tsx`: add a test with a draft item carrying `unavailable_reason: "MODIFIER_GROUP_RETIRED"` verifying `DineInPanel` renders `"Nhóm tùy chọn ngừng bán"` and `"Xóa món khỏi đơn"` under `"Lượt đang gọi"`.
- [ ] **Step 6: Verify from `apps/web`:**
  - `bun run test` (all web unit tests including `draft-item-status.test.ts`, `draft-panel.test.tsx`, `dine-in-panel.test.tsx`, `pos-view.test.tsx`, `use-checkout.test.ts`, `error-messages.test.ts`, `menu-staleness.test.ts`, `inbox-helpers.test.ts`, `change-topics.test.ts`)
  - `bun run lint`
  - `bun run build`
- [ ] **Step 7: Commit** `feat(web): warn on draft lines with retired or unavailable required modifier groups`

---

### Task 6: Record ADR-098 and final verification

**Files:**
- Modify: `spec/decisions.md` (append ADR-098 from spec section 8; set ADR-096's Status to `Accepted. Amended by ADR-098.`)

- [ ] **Step 1:** Update `spec/decisions.md` in the file's exact formatting.
- [ ] **Step 2: Final verification across all affected packages:**
  - From `apps/server`:
    - `gofmt -l internal cmd` prints nothing
    - `go vet ./...` and `go vet -tags=integration ./...` pass
    - `golangci-lint run ./...` reports 0 issues
    - `go test -count=1 -p 2 ./internal/orderability/... ./internal/sales/... ./internal/guestsales/... ./internal/guestorder/... ./internal/catalog/...`
    - `ITEST ./internal/sales/... ./internal/guestorder/... ./internal/catalog/... ./internal/preparation/... ./internal/inventory/... ./cmd/api/...`
  - From `apps/web`:
    - `bun run lint`
    - `bun run test`
    - `bun run build`
- [ ] **Step 3: Commit** `docs(adr): record ADR-098 for draft line orderability and add guards`
