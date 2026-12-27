# Orderability Module Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Put the Availability, Retirement and Modifier Group rules in one pure package used by the staff menu, guest menu, guest submission and Commit.

**Architecture:** `internal/orderability` takes catalog facts and returns effective groups, a reason, or a priced selection. Callers keep loading, locks and error codes. Callers move one per commit.

**Tech Stack:** Go, sqlc, testify, Postgres for the integration tests.

**Spec:** `docs/superpowers/specs/2026-12-27-orderability-module-design.md`. Read sections 4 to 7 first: section 4 holds the exact types and rule order.

## Global Constraints

- HTTP statuses, codes, bodies and message texts do not change. Only exception: spec section 7.
- `internal/orderability` imports the standard library and `github.com/google/uuid` only.
- `internal/guestorder` and `internal/sales` must not import `internal/catalog` in non-test code.
- Do not change SQL semantics or locks. Do not hand-edit `internal/platform/database/sqlc`.
- `sales/commit_test.go` passes without edits.
- In `internal/sales`, touch only `commit.go` lines for `BuildSnapshot` and its validators (another branch, #64, edits the rest).
- Commits: conventional message, no Co-Authored-By or AI attribution. One commit per task.
- Never stop or reset the Postgres container. Use only database `cafe_pos_w65_test`.

All commands run from `apps/server`. Integration command, written `ITEST <packages>` below:

```bash
TEST_DATABASE_URL='postgres://cafe_pos:cafe_pos_dev@localhost:5432/cafe_pos_w65_test?sslmode=disable' \
  go test -count=1 -p 2 -tags=integration <packages>
```

Before every commit: `gofmt -l internal cmd` prints nothing; `go vet ./...` and `go vet -tags=integration ./...` pass.

## Review Focus

1. Mispriced and unavailable item on the guest menu: stays absent, not shown as sold out (Task 1 `Check` order test).
2. Guest sends an unknown option together with a missing Size: the Size error still wins (Task 1 order test).
3. Direct-priced item with an unknown Size id: "does not accept a size", not "size not found" (Task 4 test).
4. Optional retired group whose option is still selected: refused as retired, not skipped (Task 1 test).
5. Two groups broken at once: the first in caller order is reported (Task 1 test).

---

### Task 1: The leaf package

**Files:**
- Create: `internal/orderability/orderability.go` (types, `Orderable`, `EffectiveGroupIDs`, `OrderableDefaults`, `Check`)
- Create: `internal/orderability/selection.go` (`Selection`, `Refusal`, `Select`)
- Test: `internal/orderability/orderability_test.go`, `internal/orderability/selection_test.go` (package `orderability_test`)

**Interfaces:** Produces every name in spec section 4, exactly as written there.

- [ ] **Step 1: Write `orderability_test.go`.**
  - `TestEffectiveGroupIDs`: copy the four cases from `catalog/domain_test.go`, plus `"sorted by id"` asserting the exact order for unsorted input.
  - `TestOrderableDefaults`: drops retired, unavailable and unknown ids; sorts; returns non-nil empty for nil input.
  - `TestCheck`, a table with `want Reason`. Base case: available item, `PriceVND` 25000, no groups, `OK`. Cases:

| Case | want |
|---|---|
| category retired, item also retired | `ReasonCategoryRetired` |
| item retired and unavailable | `ReasonItemRetired` |
| no price, no Sizes | `ReasonPricingInvalid` |
| no price, only a retired Size | `ReasonPricingInvalid` |
| price plus an unavailable, active Size | `ReasonPricingInvalid` |
| price plus a retired Size | `OK` |
| no price, no Sizes, item unavailable | `ReasonPricingInvalid` |
| item unavailable | `ReasonItemUnavailable` |
| no price, one active unavailable Size | `ReasonNoSizeAvailable` |
| no price, one orderable Size | `OK` |
| required group retired, with orderable options | `ReasonGroupRetired` |
| optional group retired | `OK` |
| min 2, one orderable and one unavailable option | `ReasonGroupUnsatisfiable` |
| min 2, two orderable options | `OK` |
| optional group with no options | `OK` |
| first group unsatisfiable, second required and retired | `ReasonGroupUnsatisfiable` |

- [ ] **Step 2: Write `selection_test.go`.** `TestSelect` is a table with `wantPrice int64` and `want *orderability.Refusal`, compared with `require.Equal`. Cases:

| Case | want |
|---|---|
| direct price 25000 | 25000 |
| direct 25000, options 5000 and 3000, group 0..2 | 33000 |
| Size 30000 | 30000 |
| category retired | `ReasonCategoryRetired` |
| item retired and unavailable | `ReasonItemRetired` |
| item unavailable, Size missing | `ReasonItemUnavailable` |
| direct price, `SizeID` set, `Size` nil | `ReasonSizeNotAccepted` |
| sized, no `SizeID` | `ReasonSizeRequired` |
| sized, `SizeID` set, `Size` nil | `ReasonSizeInvalid` |
| Size with another `ItemID` | `ReasonSizeInvalid` |
| Size retired and unavailable | `ReasonSizeRetired` |
| Size unavailable | `ReasonSizeUnavailable` |
| Size missing and an unknown option | `ReasonSizeRequired` |
| `OptionIDs` has an id with no row | `ReasonOptionUnknown`, `OptionID` set |
| same option twice in both lists | `ReasonOptionDuplicate`, `OptionID` set |
| option of a non-effective group | `ReasonOptionNotOffered`, `OptionID` and `GroupID` set |
| option retired and unavailable | `ReasonOptionRetired`, same fields |
| option active, its optional group retired | `ReasonOptionRetired`, same fields |
| option unavailable | `ReasonOptionUnavailable`, same fields |
| required group retired, nothing selected | `ReasonGroupRetired`, `GroupID` set |
| optional group retired, nothing selected | valid |
| group 1..1, none selected | `ReasonGroupCount`, `GroupID`, `Selected: 0` |
| group 0..1, two selected | `ReasonGroupCount`, `GroupID`, `Selected: 2` |
| two groups 1..1, none selected | `ReasonGroupCount` for the first group |
| price `math.MaxInt64`, surcharge 1 | `ReasonPriceOutOfRange` |

- [ ] **Step 3:** `go test ./internal/orderability/` fails to compile (undefined names).
- [ ] **Step 4: Implement** both files from spec section 4. Move the body of `catalog.EffectiveGroupIDs` as is (including the sort and nil for empty). Price: guard `surcharge > math.MaxInt64 - unit`; a negative price or surcharge is also `ReasonPriceOutOfRange`.
- [ ] **Step 5:** `go test ./internal/orderability/` passes. `go list -deps ./internal/orderability | grep open-pos` prints only the package itself.
- [ ] **Step 6: Commit** `feat(orderability): add the pure module that decides what can be ordered`

---

### Task 2: Staff menu, and the SQL pin

**Files:**
- Modify: `internal/catalog/domain.go` (delete `EffectiveGroup`, `ItemState`, `EffectiveGroupIDs`, `IsSellable`)
- Modify: `internal/catalog/projections.go` (`assignmentIndex.effectiveGroups` calls `orderability.EffectiveGroupIDs`)
- Modify: `internal/catalog/projection_sellable.go`
- Modify: `sql/queries/sales.sql` (comments only), then regenerate
- Test: `internal/catalog/domain_test.go` (delete `TestEffectiveGroupIDs`, `TestIsSellable`), `internal/catalog/commands_integration_test.go` (two calls near lines 2742 and 2766), `internal/sales/catalog_resolution_integration_test.go`

**Interfaces:** Consumes `EffectiveGroupIDs`, `OrderableDefaults`, `Check`, `Menu`, `Orderable()`. Produces nothing new.

- [ ] **Step 1: Baseline.** `ITEST ./internal/catalog/ ./internal/sales/` passes before any edit.
- [ ] **Step 2: Rework `projection_sellable.go`.**
  - `newSellableProjection` additionally builds `orderabilityOptions map[uuid.UUID][]orderability.Option` (keyed by group; `Retired` is the option's own) and `retiredCategories map[uuid.UUID]bool`.
  - `item` builds an `orderability.Menu` from the row, all its Sizes and all its effective groups, retired ones included. `PriceVND` is set only when the column is valid and positive. It returns false unless `orderability.Check(menu) == orderability.OK`.
  - `modifierGroups(item)` now returns only `[]SellableModifierGroupResponse`, still skipping retired groups.
  - `modifierGroup` uses `Orderable()` and `OrderableDefaults`.
  - In `menu`, drop `cat.RetiredAt.Valid ||`: `Check` already refuses those items.
- [ ] **Step 3: Delete the four `catalog` symbols** and their unit tests. Point the remaining test calls at `orderability.EffectiveGroupIDs`; drop the `catalog` import from the Sales test if unused, and update its comments and assertion messages.
- [ ] **Step 4: Comments in `sales.sql`.** In `ListEffectiveModifierGroupIDs` and `ListEffectiveModifierGroupsForCommit`, replace the references to `internal/catalog` and `catalog.EffectiveGroupIDs` with `orderability.EffectiveGroupIDs`, and cite ADR-012 and ADR-096. Run `sqlc generate`; `git diff --stat internal/platform/database/sqlc` shows comment changes only.
- [ ] **Step 5:** `go test ./internal/catalog/ ./internal/orderability/` and `ITEST ./internal/catalog/ ./internal/sales/` pass. `grep -rn "catalog.EffectiveGroupIDs\|IsSellable" internal` finds nothing.
- [ ] **Step 6: Commit** `refactor(catalog): build the staff menu on the orderability module`

---

### Task 3: Guest menu

**Files:**
- Modify: `internal/guestorder/guest_reads.go` (`loadGuestMenuCategories`; delete `resolveEffectiveGroupIDs`)
- Test: `internal/guestorder/guest_integration_test.go`

**Interfaces:** Consumes the same names as Task 2.

- [ ] **Step 1: Write a characterization test** `TestGuestMenuListsSoldOutButOmitsUnsellableItems`, seeding rows as `TestRetiredRequiredModifierGroupMarksItemUnavailable` does, with cleanup. Assert: a sized item whose only Size is unavailable is listed with `Available == false` and its Size shown with `Available == false`; a sized item whose only Size is retired is absent; an item in a retired Category is absent.
- [ ] **Step 2:** `ITEST -run 'TestGuestMenu|TestRetiredRequired' ./internal/guestorder/` passes on the old code. This pins behaviour, so it must be green before the change.
- [ ] **Step 3: Rework `loadGuestMenuCategories`.** Build `Menu` per item as in Task 2. On `ReasonCategoryRetired`, `ReasonItemRetired` or `ReasonPricingInvalid`, skip the item. Otherwise project as today and set `Available: reason == orderability.OK`. Use `orderability.EffectiveGroupIDs` (exclusions become a plain `[]uuid.UUID` map) and `OrderableDefaults`. Keep the group sort by lower-cased trimmed name then id. Delete `resolveEffectiveGroupIDs`, `requiredSatisfied`, and the size and option counters.
- [ ] **Step 4:** `ITEST ./internal/guestorder/` passes.
- [ ] **Step 5: Commit** `refactor(guestorder): build the guest menu on the orderability module`

---

### Task 4: Guest submission

**Files:**
- Modify: `internal/guestorder/guest_writes.go` (`validateItemsAgainstCatalog`; delete `resolveGuestItemBasePrice`, `resolveGuestItemModifiers`)
- Create: `internal/guestorder/selection.go`
- Test: `internal/guestorder/selection_internal_test.go` (package `guestorder`), `internal/guestorder/guest_integration_test.go`

**Interfaces:** Consumes `Item`, `Size`, `Group`, `Option`, `Selection`, `Select`, `Refusal`. Produces, in `selection.go`:

```go
// guestSelectionRows are the catalog rows behind one guest item, kept so a
// refusal can name what it is about. size is nil when none was found.
type guestSelectionRows struct {
    itemName string
    size     *sqlc.MenuItemSize
    groups   []sqlc.ListEffectiveModifierGroupsForCommitRow
    options  []sqlc.ListGuestModifierOptionsByIDsRow
}

// selectionError translates a refusal into guest ordering's own errors.
func (r guestSelectionRows) selectionError(refusal orderability.Refusal) error
```

- [ ] **Step 1: Pin today's messages.** In the "validation errors" subtest of `TestSubmitGuestOrderMultiRoundAndValidation`, add `require.EqualError` for two existing cases (missing Size; exceeding max selections) and add one new case: `cat.directItemID` with a random `SizeID` gives `ErrInvalidSelection` and a message ending in `does not accept a size`. `ITEST -run TestSubmitGuestOrder ./internal/guestorder/` passes on the old code.
- [ ] **Step 2: Write `TestSelectionError`**, a table over every row of the message table in spec section 5, asserting `require.EqualError` with the full text (sentinel text, `": "`, then the listed text) and `require.ErrorIs`. Use item `Trà sữa`, Size `Lớn`, group `Đường`, option `Ít đường`. It fails to compile.
- [ ] **Step 3: Implement `selectionError`** as a switch on `refusal.Reason`, finding names by `refusal.OptionID` and `refusal.GroupID`. For `ReasonSizeInvalid`, `r.size == nil` selects "size not found". `ReasonOptionDuplicate` and any unlisted reason return a plain `fmt.Errorf("unexpected selection refusal %s on %s", ...)`, which maps to 500: request-shape validation already refuses duplicates.
- [ ] **Step 4: Rework `validateItemsAgainstCatalog`.** Per item: load item and category as today (keep the "menu item not found" error). Load the Size only when the item has no direct price and a `SizeID` was sent; `sql.ErrNoRows` leaves it nil. Load option rows only when ids were sent. Convert `group_retired` with the existing `sqlBool`. Set `Option.Retired` to `OptionRetired || GroupRetired`. Call `Select`, translate a refusal, then compute line and round totals with `multiplyWholeVND` and `addWholeVND` as today. Build `modifierOptionIDs` and the snapshots from the option rows in query order; both stay non-nil when empty.
- [ ] **Step 5:** `go test ./internal/guestorder/` and `ITEST ./internal/guestorder/ ./internal/guestsales/` pass.
- [ ] **Step 6: Commit** `refactor(guestorder): validate and price guest rounds with the orderability module`

---

### Task 5: Commit's validation and unit price

**Files:**
- Modify: `internal/sales/commit.go` (`BuildSnapshot`; delete `resolveBasePrice`, `validateSelections`, `validateGroupRules`)
- Test: `internal/sales/commit_test.go` runs unedited

**Interfaces:** Consumes `Select` and its types. Produces `func commitSelectionError(refusal orderability.Refusal, itemName string) error` in `commit.go`. `BuildSnapshot`, `CommitCandidate`, `CommitSize`, `EffectiveGroup`, `SelectedOption` and `ItemSnapshot` keep their shapes.

- [ ] **Step 1:** `go test -run TestBuildSnapshot ./internal/sales/` passes on the old code.
- [ ] **Step 2: Rework `BuildSnapshot`.** Convert the candidate to `Select` arguments; `OptionIDs` comes from `c.Selected`; `Option.Retired` is `Retired || GroupRetired`. Pass `Available: true` with this comment: `// loadCommitCandidates has already refused retired and unavailable items across the whole draft.` Set `SizeName` from `c.Size` only when `c.ItemPriceVND` is nil. Build `Modifiers` in `c.Selected` order (non-nil when empty). Then `LineTotal` as today. Keep the doc comment's points on precedence and on naming the item; replace the duplicate-option paragraph with one line saying the primary key makes it unrepresentable.
- [ ] **Step 3: `commitSelectionError`**, always `fmt.Errorf("%w: %s", sentinel, itemName)`:

| Reason | Sentinel |
|---|---|
| size required | `ErrCommitSizeRequired` |
| size not accepted, size invalid | `ErrCommitSizeInvalid` |
| size retired / unavailable | `ErrCommitSizeRetired` / `ErrCommitSizeUnavailable` |
| option unknown, duplicate, not offered | `ErrCommitModifierOptionInvalid` |
| option retired / unavailable | `ErrCommitModifierOptionRetired` / `ErrCommitModifierOptionUnavailable` |
| group retired / count | `ErrCommitModifierGroupRetired` / `ErrCommitModifierGroupInvalid` |
| price out of range | `ErrCheckChargeOutOfRange` |
| anything else | plain error, no sentinel (500) |

  These codes send only the sentinel text to clients, so the text after it is for logs.

- [ ] **Step 4:** `go test ./internal/sales/` passes with `git diff --stat internal/sales/commit_test.go` empty. `ITEST ./internal/sales/ ./internal/guestsales/ ./internal/guestorder/` passes.
- [ ] **Step 5: Commit** `refactor(sales): validate and price Commit with the orderability module`

---

### Task 6: ADR and final check

**Files:** Modify `spec/decisions.md`.

- [ ] **Step 1:** Append ADR-096 from spec section 9 (without the quote marks), after the last ADR, in the file's format. Set ADR-012's Status to `Accepted. Amended by ADR-096`. If the owner has answered question 8.3 with "refuse", stop and raise it as a separate change.
- [ ] **Step 2: Full check.** `gofmt -l .` is empty; `go vet ./...`; `go vet -tags=integration ./...`; `golangci-lint run ./...` reports 0 issues; `go test -p 2 ./...` passes; `ITEST ./internal/catalog/ ./internal/guestorder/ ./internal/guestsales/ ./internal/sales/` passes. No swagger or web client diff is expected.
- [ ] **Step 3: Commit** `docs(adr): record ADR-096 for the orderability module`
- [ ] **Step 4:** Propose follow-up issues for spec 8.1 with 8.2, and for 8.3 once answered. Do not open them without approval.
