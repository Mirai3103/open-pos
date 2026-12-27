# Unorderable Item Reasons & Modifier Group Retirement Warning — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Show managers on the availability board and catalog administration screens why any active Menu Item is missing from the staff menu (including which Modifier Group caused it), give a direct next step to fix it, and warn before retiring a Modifier Group still required by active items.

**Architecture:** `internal/orderability` gains an additive `CheckDetail(Menu) CheckResult` returning `(Reason, GroupID)`. `internal/catalog` shares one bulk `orderabilityEvaluator` across its three projections and emits `unorderable` (`reason`, `group_id`, `group_name`) on `GET /catalog/menu/availability` and `GET /catalog/menu/manage` with zero extra SQL queries. The web availability board deletes its client-side rule copy and reads `unorderable` from the server; catalog administration displays status badges, exposes retired group assignments for one-click detachment via existing replace-set commands, and adds an effective-item impact warning to `RetireDialog` without blocking retirement.

**Tech Stack:** Go, Echo, swaggo, testify, Postgres (integration tests), React 19, TypeScript, TanStack Router/Query, Orval, Bun test, oxlint.

**Spec:** `docs/superpowers/specs/2026-12-27-unorderable-item-reasons-design.md`. Read sections 2–6 before starting: section 2 has the full truth table, sections 3–4 have the exact Go types, and section 6 has every verbatim Vietnamese string.

## Global Constraints

- `internal/orderability` changes are strictly minimal and additive (branch #80 may touch it): `Check(Menu) Reason` keeps its exact signature and behaviour, and imports remain stdlib + `github.com/google/uuid` only.
- `RetireModifierGroupHandler` must NOT start refusing retirement of required Modifier Groups.
- Zero extra SQL queries on management reads: `loadCatalogSnapshot` already loads every required row in bulk.
- Do not hand-edit `apps/server/api/openapi/*` or `apps/web/src/api/generated/*`; regenerate with `task codegen`.
- UI copy is plain Vietnamese using `“...”` quotes (exact strings in spec section 6).
- Commits: conventional message, NO `Co-Authored-By` or AI attribution. One commit per task. Every commit must be independently green.
- Never stop, reset, or restart Postgres. Always use database `cafe_pos_w81_test` and `-p 2` for Go tests.

Server commands run from `apps/server`. Integration command, written `ITEST <packages>` below:

```powershell
$env:TEST_DATABASE_URL = 'postgres://cafe_pos:cafe_pos_dev@localhost:5432/cafe_pos_w81_test?sslmode=disable'
go test -count=1 -p 2 -tags=integration <packages>
```

Web commands run from `apps/web`: `bun test`, `bun run lint`, `bun run build`.

Before every Go commit: `gofmt -l internal cmd` prints nothing; `go vet ./...` and `go vet -tags=integration ./...` pass.

## Affected Test Packages & Files (Direct and Indirect)

- **Go (direct):**
  - `apps/server/internal/orderability` (`orderability_test.go`)
  - `apps/server/internal/catalog` (`projections_integration_test.go`, `assignment_sets_integration_test.go`, `lifecycle_integration_test.go`, `routes_test.go`, `catalog_integration_test.go`)
- **Go (indirect — regression check on shared `internal/orderability` & catalog reads):**
  - `apps/server/internal/guestorder` (calls `orderability.Check`)
  - `apps/server/internal/sales` (imports `internal/orderability`)
- **Web (direct):**
  - `apps/web/src/features/manage/lib/availability.test.ts`
  - `apps/web/src/features/manage/lib/availability-cards.test.ts`
  - `apps/web/src/features/manage/components/availability-item-card.test.tsx`
  - `apps/web/src/features/manage/components/availability-board.test.tsx`
  - `apps/web/src/features/catalog/lib/catalog-model.test.ts`
  - `apps/web/src/features/catalog/lib/save-plan.test.ts`
  - `apps/web/src/features/catalog/components/item-card.test.tsx`
  - `apps/web/src/features/catalog/components/item-form-panel.test.tsx`
  - `apps/web/src/features/catalog/components/category-form-panel.test.tsx`
  - `apps/web/src/features/catalog/components/retire-dialog.test.tsx`
- **Web (indirect — construct `CatItem`, `CatCategory`, or `CatalogModel` literals and fail `tsc -b` when required fields are added):**
  - `apps/web/src/features/catalog/lib/forms.test.ts`
  - `apps/web/src/features/catalog/lib/item-inheritance.test.ts`
  - `apps/web/src/features/catalog/lib/linker.test.ts`
  - `apps/web/src/features/catalog/lib/sellable-preview.test.ts`
  - `apps/web/src/features/catalog/components/station-manager-modal.test.tsx`
  - `apps/web/src/features/manage/components/availability-stats.test.tsx` (regression check)

---

### Task 1: Add `CheckDetail` to `internal/orderability`

**Files:**
- Modify: `apps/server/internal/orderability/orderability.go`
- Test: `apps/server/internal/orderability/orderability_test.go`

**Interfaces produced:**
```go
type CheckResult struct {
	Reason  Reason
	GroupID uuid.UUID
}

func CheckDetail(m Menu) CheckResult
```
`Check(m Menu) Reason` stays unchanged in signature and delegates to `return CheckDetail(m).Reason`.

- [ ] **Step 1: Add failing `TestCheckDetail` table test in `apps/server/internal/orderability/orderability_test.go`.**
  Cover:
  - `OK` → `CheckResult{Reason: orderability.OK}` (`GroupID == uuid.Nil`)
  - `ReasonCategoryRetired`, `ReasonItemRetired`, `ReasonPricingInvalid`, `ReasonItemUnavailable`, `ReasonNoSizeAvailable` → matching `Reason`, `GroupID == uuid.Nil`
  - Required retired group `g1` → `CheckResult{Reason: orderability.ReasonGroupRetired, GroupID: g1}`
  - Required unsatisfiable group `g2` (`min: 2`, 1 orderable option) → `CheckResult{Reason: orderability.ReasonGroupUnsatisfiable, GroupID: g2}`
  - Optional retired group `g0` followed by required unsatisfiable group `g2` → `CheckResult{Reason: orderability.ReasonGroupUnsatisfiable, GroupID: g2}`
  - Two broken required groups `[g1 (unsatisfiable), g2 (retired)]` → returns `g1` (first in caller's `Menu.Groups` order)
  - Item unavailable + retired required group `g1` → `ReasonItemUnavailable`, `GroupID == uuid.Nil` (item availability precedes group checks)
- [ ] **Step 2:** Run `go test -p 2 ./internal/orderability/` — verify compile failure (`CheckDetail` undefined).
- [ ] **Step 3: Implement `CheckResult` and `CheckDetail` in `apps/server/internal/orderability/orderability.go`.**
  Move `Check`'s body into `CheckDetail`, setting `GroupID: g.ID` on `ReasonGroupRetired` and `ReasonGroupUnsatisfiable`. Replace `Check`'s body with `return CheckDetail(m).Reason`.
- [ ] **Step 4:** Run `go test -p 2 ./internal/orderability/ ./internal/catalog/ ./internal/guestorder/ ./internal/sales/` and `go list -deps ./internal/orderability` (confirm only stdlib + `github.com/google/uuid` + self). Run `gofmt -l internal/orderability` and `go vet ./internal/orderability/...`.
- [ ] **Step 5: Commit:** `feat(orderability): return offending group ID from CheckDetail`

---

### Task 2: Return `unorderable` on availability and management projections

**Files:**
- Modify: `apps/server/internal/catalog/dto.go` (add `UnorderableInfo`, reason string constants, and `Unorderable *UnorderableInfo` on `AvailabilityItemResponse` and `ManagementItemResponse`)
- Modify: `apps/server/internal/catalog/projections.go` (add `orderabilityEvaluator`, `newOrderabilityEvaluator`, `checkDetail`, `unorderableInfo`, `mapOrderabilityReason`)
- Modify: `apps/server/internal/catalog/projection_sellable.go` (reuse `orderabilityEvaluator`)
- Modify: `apps/server/internal/catalog/projection_availability.go` (populate `AvailabilityItemResponse.Unorderable` via `orderabilityEvaluator`)
- Modify: `apps/server/internal/catalog/projection_management.go` (populate `ManagementItemResponse.Unorderable` via `orderabilityEvaluator`)
- Test: `apps/server/internal/catalog/projections_integration_test.go`, `apps/server/internal/catalog/assignment_sets_integration_test.go`, `apps/server/internal/catalog/lifecycle_integration_test.go`

**Interfaces produced:**
```go
const (
	UnorderableReasonCategoryRetired    = "CATEGORY_RETIRED"
	UnorderableReasonItemRetired        = "ITEM_RETIRED"
	UnorderableReasonPricingInvalid     = "PRICING_INVALID"
	UnorderableReasonItemUnavailable    = "ITEM_UNAVAILABLE"
	UnorderableReasonNoSizeAvailable    = "NO_SIZE_AVAILABLE"
	UnorderableReasonGroupRetired       = "GROUP_RETIRED"
	UnorderableReasonGroupUnsatisfiable = "GROUP_UNSATISFIABLE"
)

type UnorderableInfo struct {
	Reason    string     `json:"reason" enums:"CATEGORY_RETIRED,ITEM_RETIRED,PRICING_INVALID,ITEM_UNAVAILABLE,NO_SIZE_AVAILABLE,GROUP_RETIRED,GROUP_UNSATISFIABLE"`
	GroupID   *uuid.UUID `json:"group_id,omitempty"`
	GroupName *string    `json:"group_name,omitempty"`
}
```
Added as `Unorderable *UnorderableInfo` (`json:"unorderable,omitempty"`) on both `AvailabilityItemResponse` and `ManagementItemResponse`.

- [ ] **Step 1: Baseline.** Run `ITEST ./internal/catalog/` to confirm green baseline.
- [ ] **Step 2: Add DTO types and constants in `apps/server/internal/catalog/dto.go`.**
- [ ] **Step 3: Implement `orderabilityEvaluator` in `apps/server/internal/catalog/projections.go`.**
  - `newOrderabilityEvaluator(snap *catalogSnapshot, assignments assignmentIndex)` builds `retiredCategories`, `sizesByItem` (`map[uuid.UUID][]orderability.Size`), and `optionsByGroup` (`map[uuid.UUID][]orderability.Option`) once per snapshot.
  - `checkDetail(item sqlc.MenuItem)` resolves `e.assignments.effectiveGroups(item)`, looks up each `sqlc.ModifierGroup` (retired included), sorts them by `(grp.NormalizedName, grp.ID.String())`, converts to `[]orderability.Group`, and calls `orderability.CheckDetail(...)`. `PriceVND` is set only when `item.PriceVnd.Valid && item.PriceVnd.Int64 > 0`.
  - `unorderableInfo(item sqlc.MenuItem) *UnorderableInfo` calls `checkDetail`, returns `nil` for `orderability.OK`, translates `res.Reason` via an explicit `switch` (`mapOrderabilityReason`), and populates `GroupID` + `GroupName` from `e.assignments.groupByID[res.GroupID]` when `res.GroupID != uuid.Nil`.
- [ ] **Step 4: Wire all three projections.**
  - `projection_sellable.go`: embed/hold `eval orderabilityEvaluator`, remove its duplicate `retiredCategories` and `orderabilityOptions` maps, check `p.eval.checkDetail(item).Reason == orderability.OK`, reuse `p.eval.optionsByGroup` for `orderability.OrderableDefaults`.
  - `projection_availability.go`: hold `eval orderabilityEvaluator` on `availabilityProjection`, set `Unorderable: p.eval.unorderableInfo(item)` in `item(...)`.
  - `projection_management.go`: hold `eval orderabilityEvaluator` on `managementProjection`, set `Unorderable: p.eval.unorderableInfo(item)` in `item(...)`.
- [ ] **Step 5: Write integration tests.**
  - In `projections_integration_test.go`:
    - Add `TestAvailabilityMenu` subtest `Unorderable_Reasons_And_Group_Names`: assert on seeded catalog that:
      - `Espresso` / `Americano` / `Latte` / `Black Coffee` / `Iced Peach Tea` have `Unorderable == nil`
      - `Seasonal Brew` (`ITEM_UNAVAILABLE`) has `Reason == UnorderableReasonItemUnavailable`, `GroupID == nil`, `GroupName == nil`
      - `Cappuccino Out of Stock` (`NO_SIZE_AVAILABLE`) has `Reason == UnorderableReasonNoSizeAvailable`
      - `Special Herbal Tea` (`GROUP_UNSATISFIABLE`) has `Reason == UnorderableReasonGroupUnsatisfiable`, `*GroupID == seed.GroupUnavailOptions`, `*GroupName == "Temp Unavailable Mod"`
      - `Classic Green Tea` (`GROUP_RETIRED`) has `Reason == UnorderableReasonGroupRetired`, `*GroupID == seed.GroupRetired`, `*GroupName == "Old Toppings"`
      - Also seed and assert: sized item with all Sizes retired → `UnorderableReasonPricingInvalid`; item with inherited retired required group → `UnorderableReasonGroupRetired` with group name; item excluding that inherited retired group → `Unorderable == nil`; item with retired optional group → `Unorderable == nil`; item with two broken required groups (`"Alpha Broken"` and `"Zeta Broken"`) → deterministically reports `"Alpha Broken"`.
    - Add `TestManagementMenu` subtest `Unorderable_Reasons_Match_Orderability`: verify all active states above match `AvailabilityMenu`, plus `Old Mocha` (retired item) → `UnorderableReasonItemRetired`, and items under a retired category → `UnorderableReasonCategoryRetired`.
    - In `TestProjectionSecurity_FieldSeparation`: assert Barista availability JSON contains `"unorderable"` and `"GROUP_RETIRED"` while still excluding `"price_vnd"`, `"surcharge_vnd"`, `"retired"`, `"default_option_ids"`, and `"excluded_modifier_group_ids"`.
  - In `assignment_sets_integration_test.go`:
    - Add subtest in `TestReplaceItemModifierGroups` and `TestReplaceCategoryModifierGroups`: removing a retired required group succeeds (200 OK), clears `Unorderable` on `AvailabilityMenu` and `ManagementMenu`, and makes the item reappear on `SellableMenu`.
  - In `lifecycle_integration_test.go`:
    - In `TestRetireModifierGroup`: add subtest confirming retiring a required group (`min_selections = 1`) attached directly to one active item and via category to another (with a third excluding it) still returns 200 OK (warning-only rule), marks the first two `GROUP_RETIRED`, and leaves the excluding item `Unorderable == nil`.
- [ ] **Step 6:** Run `gofmt -l internal cmd`, `go vet ./...`, `go vet -tags=integration ./...`, `go test -p 2 ./internal/catalog/ ./internal/orderability/`, and `ITEST ./internal/catalog/ ./internal/guestorder/`.
- [ ] **Step 7: Commit:** `feat(catalog): return orderability reasons on availability and management menus`

---

### Task 3: Regenerate OpenAPI spec and Orval web client

**Files:**
- Regenerated: `apps/server/api/openapi/docs.go`, `apps/server/api/openapi/swagger.json`, `apps/server/api/openapi/swagger.yaml`
- Regenerated: `apps/web/src/api/generated/models/*` (adds `catalogUnorderableInfo.ts` and `catalogUnorderableInfoReason.ts`, updates `catalogAvailabilityItemResponse.ts` and `catalogManagementItemResponse.ts`)

- [ ] **Step 1:** From repo root, ensure web deps are installed (`bun install` if `node_modules` missing), then run `task codegen` (or `task server:swagger` + `task web:codegen` since SQL did not change).
- [ ] **Step 2:** Verify `git diff --stat` touches only `apps/server/api/openapi/` and `apps/web/src/api/generated/`. Confirm `CatalogUnorderableInfo` exists with `reason`, `group_id?`, `group_name?` and appears on `CatalogAvailabilityItemResponse` and `CatalogManagementItemResponse`.
- [ ] **Step 3:** From `apps/web`, run `bun run lint` and `bun test` (existing web code must still compile and pass).
- [ ] **Step 4: Commit:** `chore(api): regenerate OpenAPI spec and web client for unorderable item reasons`

---

### Task 4: Availability board — consume server reasons and add next-step actions

**Files:**
- Modify: `apps/web/src/routes/_app/manage/availability.tsx` (add optional `validateSearch`: `q`, `scope`, `onlyUnavailable`)
- Modify: `apps/web/src/features/manage/lib/availability.ts` (replace `blockedBy`/`blockedMessage`/`SIZE_BLOCK_LABEL` with `UnorderableReason`, `UnorderableView`, `availabilityWarning`, `hasUnavailableOptionInGroup`, update `toAvailabilityView` and `applyAvailability`)
- Modify: `apps/web/src/features/manage/lib/availability-cards.ts` (replace `StockCard.blockedBy` with `unorderable: UnorderableView | null`; include `card.unorderable !== null` in `hasUnavailable`)
- Modify: `apps/web/src/features/manage/components/availability-item-card.tsx` (render amber border + warning banner + capability-gated next-step button/link/hint)
- Modify: `apps/web/src/features/manage/components/availability-board.tsx` (pass `canAdministerCatalog`, `hasOffOptionForGroup`, `onInspectGroupOptions`)
- Modify: `apps/web/src/features/manage/components/availability-view.tsx` (read `catalog.administer_structure` from `useSessionStore`, initialize `filter` from route search params, wire `onInspectGroupOptions`)
- Test: `apps/web/src/features/manage/lib/availability.test.ts`, `availability-cards.test.ts`, `apps/web/src/features/manage/components/availability-item-card.test.tsx`, `availability-board.test.tsx`

**Key types & helpers (`availability.ts`):**
Use Orval's generated `CatalogUnorderableInfoReason` from `@/api/generated/models` (re-exported as `UnorderableReason` if convenient, with a runtime narrowing helper so malformed values cannot slip through) rather than duplicating the enum across features:
```ts
export type UnorderableReason = CatalogUnorderableInfoReason;

export interface UnorderableView {
  reason: UnorderableReason;
  groupId: string | null;
  groupName: string | null;
}

export function availabilityWarning(unorderable: UnorderableView | null): string | null
export function hasUnavailableOptionInGroup(view: AvailabilityView, groupId: string | null): boolean
```
Use the exact Vietnamese strings from spec section 6.1. Return `null` from `availabilityWarning` for `null`, `ITEM_UNAVAILABLE`, `ITEM_RETIRED`, and `CATEGORY_RETIRED`.

- [ ] **Step 1: Update `availability.ts` and `availability-cards.ts`.**
  - Map `item.unorderable` directly in `toAvailabilityView`; delete all client-side `min_selections` and `sizes.some` blocking rules.
  - In `applyAvailability`: when `kind === "item" && item.id === id && available && item.unorderable?.reason === "ITEM_UNAVAILABLE"`, set `unorderable: undefined`.
  - In `hasUnavailable`: return `!card.available || card.sizes.some((s) => !s.available) || card.unorderable !== null`.
- [ ] **Step 2: Update `availability-item-card.tsx`, `availability-board.tsx`, `availability-view.tsx`, and `routes/_app/manage/availability.tsx`.**
  - On `StockCard`:
    - When `card.available && warning`: apply `border-warning/50 bg-card hover:border-warning` and render the amber warning box with:
      - `GROUP_UNSATISFIABLE` with off option (`hasOffOption === true`): button `Xem tùy chọn “${groupName}”` calling `onInspectGroupOptions(groupName)`.
      - `GROUP_UNSATISFIABLE` without off option: if `canAdministerCatalog`, `<Link to="/manage/catalog" search={{ view: "groups", group: groupId }}>Chỉnh nhóm trong Thực đơn</Link>`; else `Liên hệ Quản lý để chỉnh nhóm tùy chọn`.
      - `GROUP_RETIRED`: if `canAdministerCatalog`, `<Link to="/manage/catalog" search={{ view: "items", item: card.id }}>Mở trong Thực đơn</Link>`; else `Liên hệ Quản lý để gỡ nhóm đã ngừng bán`.
      - `PRICING_INVALID`: if `canAdministerCatalog`, `<Link to="/manage/catalog" search={{ view: "items", item: card.id }}>Mở trong Thực đơn</Link>`; else `Liên hệ Quản lý để thêm kích cỡ`.
      - `NO_SIZE_AVAILABLE`: warning text only (size chips are directly above).
    - Note: to keep `StockCard` unit-testable with `renderToString` without requiring a RouterProvider, either accept a callback `onOpenCatalog?: (target: { view: "items"; item: string } | { view: "groups"; group: string }) => void` (wired in `AvailabilityView` via `useNavigate()`) instead of importing `<Link>` directly inside `StockCard`! That keeps `StockCard` and `AvailabilityBoard` pure and 100% SSR-testable with `renderToString`!
  - In `routes/_app/manage/availability.tsx` and `AvailabilityView`:
    - Wrap `<AvailabilityView>` in `AvailabilityRoute` (matching `routes/_app/manage/catalog.tsx`), read `Route.useSearch()`, and pass `initialFilter={{ query: search.q ?? "", scope: search.scope ?? ALL_SCOPE, onlyUnavailable: search.onlyUnavailable ?? false }}` to `<AvailabilityView initialFilter={...} />`.
    - Inside `AvailabilityView`, read `canAdministerCatalog = useSessionStore((s) => s.capabilities.includes("catalog.administer_structure"))`, initialize `useState(() => initialFilter ?? EMPTY_FILTER)`, wire `onInspectGroupOptions={(groupName) => setFilter({ scope: TOPPINGS_SCOPE, query: groupName, onlyUnavailable: true })}`, and wire `onOpenCatalog={(target) => void navigate({ to: "/manage/catalog", search: target })}` only when `canAdministerCatalog` is true.
- [ ] **Step 3: Update and expand tests.**
  - `availability.test.ts`: replace `blockedBy` tests with `toAvailabilityView` mapping of `item.unorderable`, `availabilityWarning` for all 5 active reasons + `null`, `hasUnavailableOptionInGroup`, and `applyAvailability` clearing `ITEM_UNAVAILABLE` when toggling item ON.
  - `availability-cards.test.ts`: add test that `filterCards(..., { onlyUnavailable: true })` includes an available item with `unorderable: { reason: "GROUP_RETIRED", ... }`.
  - `availability-item-card.test.tsx`: test `NO_SIZE_AVAILABLE`, `PRICING_INVALID`, `GROUP_RETIRED`, `GROUP_UNSATISFIABLE` (both with off option and without), Manager (`canAdministerCatalog: true`) vs Barista/Cashier (`canAdministerCatalog: false`), and verify `ITEM_UNAVAILABLE` does NOT render a redundant amber banner.
  - `availability-board.test.tsx`: test that an available item with `GROUP_RETIRED` appears under `onlyUnavailable: true` and renders the warning text.
- [ ] **Step 4:** From `apps/web`, run `bun test src/features/manage/`, `bun run lint`, and `bun run build`.
- [ ] **Step 5: Commit:** `feat(web): display server-computed unorderable reasons and next steps on availability board`

---

### Task 5: Catalog model — preserve retired group assignments, unorderable status, and retirement impact helpers

**Files:**
- Modify: `apps/web/src/features/catalog/lib/catalog-model.ts` (add `CatRetiredGroup`, `UnorderableInfo`, new fields on `CatItem`, `CatCategory`, `CatalogModel`; add `requiredItemsAffectedByRetiringGroup`, `formatGroupRetireWarning`, `itemUnorderableBadgeLabel`)
- Modify: `apps/web/src/features/catalog/lib/save-plan.ts` (preserve `retiredDirectGroupIds`, `retiredExcludedGroupIds`, `retiredGroupIds` on normal saves; add `planDetachRetiredGroupFromItem` and `planDetachRetiredGroupFromCategory`)
- Test (direct): `apps/web/src/features/catalog/lib/catalog-model.test.ts`, `apps/web/src/features/catalog/lib/save-plan.test.ts`
- Test (indirect fixture updates for new required fields on `CatItem`, `CatCategory`, `CatalogModel`):
  - `apps/web/src/features/catalog/lib/forms.test.ts`
  - `apps/web/src/features/catalog/lib/item-inheritance.test.ts`
  - `apps/web/src/features/catalog/lib/linker.test.ts`
  - `apps/web/src/features/catalog/lib/sellable-preview.test.ts`
  - `apps/web/src/features/catalog/components/item-card.test.tsx`
  - `apps/web/src/features/catalog/components/item-form-panel.test.tsx`
  - `apps/web/src/features/catalog/components/station-manager-modal.test.tsx`

**Key types & helpers (`catalog-model.ts` & `save-plan.ts`):**
Import `CatalogUnorderableInfoReason` directly from `@/api/generated/models` (do not import from `features/manage`):
```ts
export interface CatRetiredGroup {
  id: string;
  name: string;
  min: number;
  max: number;
}

export interface CatItemUnorderable {
  reason: CatalogUnorderableInfoReason;
  groupId: string | null;
  groupName: string | null;
}

// Added to CatCategory: retiredGroupIds: string[]
// Added to CatItem: available: boolean; unorderable: CatItemUnorderable | null; retiredDirectGroupIds: string[]; retiredExcludedGroupIds: string[]
// Added to CatalogModel: retiredGroups: CatRetiredGroup[]

export function requiredItemsAffectedByRetiringGroup(
  model: CatalogModel,
  group: Pick<CatGroup, "id" | "min">,
): CatItem[]

export function formatGroupRetireWarning(items: readonly Pick<CatItem, "name">[]): string | null

export function itemUnorderableBadgeLabel(u: CatItemUnorderable): string | null

// In save-plan.ts:
export function planDetachRetiredGroupFromItem(
  item: CatItem,
  category: CatCategory | null,
  groupId: string,
  groupName: string,
): Step[]

export function planDetachRetiredGroupFromCategory(
  category: CatCategory,
  groupId: string,
  groupName: string,
): Step[]
```

- [ ] **Step 1: Update `catalog-model.ts`.**
  - `toCatalogModel`:
    - Build `retiredGroups` from `(groups ?? []).filter((g) => g.retired)` (and fallback from `item.modifier_groups` if a retired group appears there).
    - Keep `category.groupIds`, `item.directGroupIds`, `item.excludedGroupIds` filtered to active `liveIds` (preserving all existing picker behaviour).
    - Populate `category.retiredGroupIds`, `item.retiredDirectGroupIds`, `item.retiredExcludedGroupIds` filtered to `retiredIds`.
    - Populate `item.available = i.available ?? true` and `item.unorderable` from `i.unorderable`.
  - Implement `requiredItemsAffectedByRetiringGroup` (returns `[]` when `group.min <= 0`; otherwise active items in `model.items` whose `effectiveGroupIds` includes `group.id`, sorted by `a.name.localeCompare(b.name, "vi")`).
  - Implement `formatGroupRetireWarning` with the exact Vietnamese strings from spec section 6.3 (`MAX_SAMPLE_ITEMS = 3`).
  - Implement `itemUnorderableBadgeLabel` with the exact Vietnamese badge labels from spec section 6.2.
- [ ] **Step 2: Update `save-plan.ts`.**
  - In `planItemSave`: when emitting `item.groups` on edit (`snap !== null`), send `directGroupIds: [...form.directGroupIds, ...snap.retiredDirectGroupIds]` and `excludedGroupIds: [...form.excludedGroupIds, ...snap.retiredExcludedGroupIds]`.
  - In `planCategorySave`: when emitting `category.groups` on edit (`snap !== null`), send `groupIds: [...form.groupIds, ...snap.retiredGroupIds]`.
  - Implement `planDetachRetiredGroupFromItem`:
    - If `item.retiredDirectGroupIds.includes(groupId)`, emit `item.groups` omitting `groupId` from `retiredDirectGroupIds` while keeping all other active/retired direct & excluded IDs.
    - If `category?.retiredGroupIds.includes(groupId)` (and `!item.retiredExcludedGroupIds.includes(groupId)`), emit `category.groups` omitting `groupId` from `category.retiredGroupIds` while keeping all other active/retired IDs.
    - When attached to both item and category, emit both steps (`item.groups`, then `category.groups`).
  - Implement `planDetachRetiredGroupFromCategory`: emits `category.groups` omitting `groupId` from `category.retiredGroupIds`.
- [ ] **Step 3: Update all direct and indirect test fixtures and add new unit tests.**
  - Update fixtures in `forms.test.ts`, `item-inheritance.test.ts`, `linker.test.ts`, `sellable-preview.test.ts`, `item-card.test.tsx`, `item-form-panel.test.tsx`, `station-manager-modal.test.tsx`.
  - In `catalog-model.test.ts`:
    - Test `toCatalogModel` preserves `retiredGroups`, `category.retiredGroupIds`, `item.retiredDirectGroupIds`, `item.retiredExcludedGroupIds`, `item.available`, and `item.unorderable`.
    - Test `requiredItemsAffectedByRetiringGroup`: direct assignment, category inheritance, exclusion override, direct+inherited deduplicated, optional group (`min: 0`) → `[]`, retired item/category ignored, Vietnamese alphabetical sort.
    - Test `formatGroupRetireWarning` for 0, 1, 3, and 5 items (exact Vietnamese output).
  - In `save-plan.test.ts`:
    - Test `planItemSave` and `planCategorySave` preserve retired group IDs when editing active groups.
    - Test `planDetachRetiredGroupFromItem` for direct-only, inherited-only, and both; test `planDetachRetiredGroupFromCategory`.
- [ ] **Step 4:** From `apps/web`, run `bun test src/features/catalog/`, `bun run lint`, and `bun run build`.
- [ ] **Step 5: Commit:** `feat(web): model unorderable status and retired group assignments in catalog admin`

---

### Task 6: Catalog admin UI — item/category unorderable indicators, remediation actions, and deep-links

**Files:**
- Modify: `apps/web/src/routes/_app/manage/catalog.tsx` (add optional `item`, `group` search params in `validateSearch`; pass `initialItemId`, `initialGroupId`, `onClearItem`, `onClearGroup`)
- Modify: `apps/web/src/features/catalog/components/catalog-view.tsx` (handle deep-linked `item` and `group` params; pass `onOpenGroup` to `ItemFormModal` and `initialGroupId`/`onClearGroup` to `GroupsView`)
- Modify: `apps/web/src/features/catalog/components/item-card.tsx` (render unorderable badge and warning/destructive border accent)
- Modify: `apps/web/src/features/catalog/components/items-view.tsx` (add `"Đang ẩn trên POS (<count>)"` filter toggle when unorderable items exist)
- Modify: `apps/web/src/features/catalog/components/item-form-panel.tsx` (render unorderable banner + next-step button/link; render attached retired direct & inherited groups with detach actions)
- Modify: `apps/web/src/features/catalog/components/item-form-modal.tsx` (wire one-click detach via `useCatalogSave` + `planDetachRetiredGroupFromItem`, navigation to `/manage/availability`, and switching to `view="groups"` for unsatisfiable retired-option groups)
- Modify: `apps/web/src/features/catalog/components/categories-view.tsx` (render amber chips `<name> (đã ngừng bán)` for `c.retiredGroupIds`)
- Modify: `apps/web/src/features/catalog/components/category-form-panel.tsx` (render warning box listing attached retired groups with `Gỡ khỏi danh mục` button)
- Modify: `apps/web/src/features/catalog/components/category-form-modal.tsx` (wire `onDetachRetiredGroup` via `useCatalogSave` + `planDetachRetiredGroupFromCategory`)
- Modify: `apps/web/src/features/catalog/components/groups-view.tsx` (accept optional `initialGroupId?: string` and `onClearGroup?: () => void` to open `GroupFormModal` from deep-links)
- Test: `apps/web/src/features/catalog/components/item-card.test.tsx`, `item-form-panel.test.tsx`, `category-form-panel.test.tsx`

- [ ] **Step 1: Update `ItemCard` and `ItemsView`.**
  - `ItemCard`: render badge from `itemUnorderableBadgeLabel(item.unorderable)` using destructive tone for `ITEM_UNAVAILABLE` and warning tone for all others; adjust card border (`border-destructive/40` / `border-warning/50`).
  - `ItemsView`: compute `unorderableCount = model.items.filter((i) => i.unorderable !== null).length`; add `onlyUnorderable` toggle button when `unorderableCount > 0`.
- [ ] **Step 2: Update `ItemFormPanel` and `ItemFormModal`.**
  - Pass `unorderable`, `categoryName`, `retiredDirectGroups`, `retiredInheritedGroups`, `groupHasOffOption`, `onDetachRetiredGroup`, `onOpenAvailability`, `onOpenGroup` into `ItemFormPanel` (keep callbacks optional with clean defaults so `ItemFormPanel` remains pure and SSR-testable with `renderToString`).
  - Render the exact Vietnamese messages and button labels from spec section 6.2.
  - Render retired direct and retired inherited groups in the modifier groups column even when `ITEM_UNAVAILABLE` masks `GROUP_RETIRED` or the retired group is optional.
  - In `ItemFormModal`, execute `planDetachRetiredGroupFromItem` via `useCatalogSave` and emit `onSaved(...)` with the Vietnamese confirmation toast from spec section 6.2 (keep the modal open so the manager immediately sees the warning disappear!).
- [ ] **Step 3: Update `CategoriesView`, `CategoryFormPanel`, and `CategoryFormModal`.**
  - `CategoriesView`: display `c.retiredGroupIds` as amber chips `<name> (đã ngừng bán)`.
  - `CategoryFormPanel`: accept optional `retiredGroups?: CatRetiredGroup[]` and `onDetachRetiredGroup?: (groupId: string) => void`; render the `"Nhóm đã ngừng bán vẫn đang gắn với danh mục"` box with `Gỡ khỏi danh mục` buttons.
  - `CategoryFormModal`: wire `onDetachRetiredGroup` using `planDetachRetiredGroupFromCategory` + `useCatalogSave`.
- [ ] **Step 4: Wire deep-links in `routes/_app/manage/catalog.tsx`, `catalog-view.tsx`, and `groups-view.tsx`.**
  - Support `/manage/catalog?view=items&item=<id>` and `/manage/catalog?view=groups&group=<id>`.
  - Derive the active editor cleanly while `useCatalogModel()` loads (e.g. `const activeItemEditor = itemEditor ?? (initialItemId && model.items.some((i) => i.id === initialItemId) ? { id: initialItemId, session: 0 } : null)` and the same pattern for `initialGroupId` in `GroupsView`), and call `onClearItem()` / `onClearGroup()` when closing the modal so closing does not reopen it.
- [ ] **Step 5: Add component tests.**
  - `item-card.test.tsx`: assert all 5 unorderable badges and border classes, plus normal item with `unorderable: null`.
  - `item-form-panel.test.tsx`: assert `GROUP_RETIRED` (direct, inherited, both), `GROUP_UNSATISFIABLE` (with off option vs without), `ITEM_UNAVAILABLE`, `NO_SIZE_AVAILABLE`, `PRICING_INVALID`, and visible retired groups under `ITEM_UNAVAILABLE`.
  - `category-form-panel.test.tsx`: assert retired attached groups warning box and `Gỡ khỏi danh mục` button render when `retiredGroups` is non-empty and stay hidden when empty.
- [ ] **Step 6:** From `apps/web`, run `bun test src/features/catalog/`, `bun run lint`, and `bun run build`.
- [ ] **Step 7: Commit:** `feat(web): show unorderable reasons and remediation actions in catalog admin`

---

### Task 7: Modifier Group retirement impact warning

**Files:**
- Modify: `apps/web/src/features/catalog/components/retire-dialog.tsx` (add optional `warning?: string | null` prop to `RetirePanelProps` and `RetireDialogProps`; render amber warning box with `AlertTriangle`)
- Modify: `apps/web/src/features/catalog/components/groups-view.tsx` (pass `warning` to `RetireDialog`; pass `model` to `GroupFormModal`; support `initialGroupId` / `onClearGroup` from Task 6 if not already wired)
- Modify: `apps/web/src/features/catalog/components/group-form-modal.tsx` (accept `model: CatalogModel`; pass `warning` to `RetireDialog` when `retiring?.kind === "group"`, using `snapshot`, never for `retiring?.kind === "option"`)
- Test: `apps/web/src/features/catalog/components/retire-dialog.test.tsx`

- [ ] **Step 1: Add failing test in `retire-dialog.test.tsx`.**
  Assert `RetirePanel` renders `warning` inside an amber warning block when provided, omits it when `warning` is `null`/`undefined`, and keeps the `"Ngừng bán"` button enabled (not disabled) while `busy === false`.
- [ ] **Step 2: Implement `warning` prop in `retire-dialog.tsx`.**
  Render between the dialog header and the reason chips:
  `rounded-xl border border-warning/30 bg-warning-soft px-3 py-2.5 text-xs font-medium text-warning` with `<AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" />`.
- [ ] **Step 3: Wire `warning` in `groups-view.tsx` and `group-form-modal.tsx`.**
  - `GroupsView`: `warning={retiring ? formatGroupRetireWarning(requiredItemsAffectedByRetiringGroup(model, retiring)) : null}`.
  - `GroupFormModal`: add `model: CatalogModel` prop; `warning={retiring?.kind === "group" && snapshot ? formatGroupRetireWarning(requiredItemsAffectedByRetiringGroup(model, snapshot)) : null}`.
- [ ] **Step 4:** From `apps/web`, run `bun test src/features/catalog/`, `bun run lint`, and `bun run build`.
- [ ] **Step 5: Commit:** `feat(web): warn before retiring a required modifier group with affected item count`

---

### Task 8: ADR-099 and final verification

**Files:**
- Modify: `spec/decisions.md`

- [ ] **Step 1: Update `spec/decisions.md`.**
  - Append ADR-099 from spec section 10 (without blockquote markers) after the last ADR in the file's exact format.
  - Update ADR-096's Status line to `Accepted. Amended by ADR-099`.
- [ ] **Step 2: Full verification across all affected packages.**
  From `apps/server`:
  ```powershell
  gofmt -l internal cmd
  go vet ./...
  go vet -tags=integration ./...
  golangci-lint run ./...
  go test -p 2 ./internal/orderability/ ./internal/catalog/ ./internal/guestorder/ ./internal/sales/
  $env:TEST_DATABASE_URL = 'postgres://cafe_pos:cafe_pos_dev@localhost:5432/cafe_pos_w81_test?sslmode=disable'
  go test -count=1 -p 2 -tags=integration ./internal/catalog/ ./internal/guestorder/
  ```
  From `apps/web`:
  ```powershell
  bun test
  bun run lint
  bun run build
  ```
- [ ] **Step 3: Commit:** `docs(adr): record ADR-099 for management unorderable reasons and group retirement warning`
