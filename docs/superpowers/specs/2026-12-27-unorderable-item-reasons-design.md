# Show managers why an item is missing from the staff menu: design

**Date:** 2026-12-27. **Issue:** #81. **Background:** ADR-096, `docs/superpowers/specs/2026-12-27-orderability-module-design.md`, `apps/server/internal/orderability`. **ADR:** 099 (draft in section 10), amends ADR-096.

## 1. Problem, claim audit, and corrected scope

Issue #81 was opened from code reading during review of #72 rather than from reproducing the behaviour in the running app. Auditing the current codebase confirms the core gap, corrects two inaccurate claims, and uncovers one remediation bug that blocks managers from fixing the problem today.

| Claim in #81 | Verified against code | Scope adjustment |
|---|---|---|
| An item whose required Modifier Group is retired, or has no available option, is left out of the staff menu. | **Confirmed, with broader cases.** `SellableMenuHandler` (`projection_sellable.go`) omits any item where `orderability.Check(menu) != orderability.OK`. That covers `GROUP_RETIRED` (required group retired), `GROUP_UNSATISFIABLE` (fewer active, available options than `min_selections`, not only zero), `NO_SIZE_AVAILABLE`, `PRICING_INVALID` (e.g. all Sizes of a sized item retired), `ITEM_UNAVAILABLE`, `ITEM_RETIRED`, and `CATEGORY_RETIRED`. | Surface every whole-item reason returned by `internal/orderability`, not only the two named in the issue. |
| "No management screen says why." | **Partially wrong.** The availability board (`apps/web/src/features/manage/`) *already* shows an amber banner on `StockCard` (`availability-item-card.tsx`) for `NO_SIZE_AVAILABLE` and active `GROUP_UNSATISFIABLE`. However, it computes that banner client-side in `toAvailabilityView` (`availability.ts`), copying the deleted `catalog.IsSellable` rule instead of reading `internal/orderability`. Because the availability API omits retired groups and retired sizes, the board is blind to `GROUP_RETIRED` and `PRICING_INVALID`; its `"Chỉ xem món Tạm hết"` filter (`hasUnavailable`) also misses items that are switched ON (`available: true`) but blocked by a required group; and it provides no next-step link. | Delete the client-side rule copy in `availability.ts`, return the server-computed reason from `internal/orderability` on `GET /catalog/menu/availability`, include blocked items in `"Chỉ xem món Tạm hết"`, and add capability-gated next-step actions. |
| "The availability board and the catalog administration screens leave out retired groups, so the item looks normal there." | **Split between backend and frontend.** `AvailabilityMenuHandler` (`projection_availability.go`) omits retired groups and retired sizes in Go. `ManagementMenuHandler` (`projection_management.go`) **already includes** retired groups in `modifier_groups`, `direct_modifier_group_ids`, `excluded_modifier_group_ids`, and `category.modifier_group_ids`. It is the web mapper `toCatalogModel` (`apps/web/src/features/catalog/lib/catalog-model.ts`) that strips retired groups and drops `item.available`, causing **two** defects: (1) `ItemCard` and `ItemFormPanel` show no orderability status at all; (2) a manager **cannot see or detach a retired group** in `ItemFormPanel` or `CategoryFormPanel` — saving without touching an unrelated active group is a no-op (`sameSet`), so `PUT /catalog/items/{id}/modifier-groups` and `PUT /catalog/categories/{id}/modifier-groups` are never called. | Return the server-computed reason on `GET /catalog/menu/manage`; keep retired group IDs in `CatalogModel` (separately from active picker lists); display status badges on `ItemCard` and a remediation banner with one-click detach in `ItemFormPanel` and `CategoryFormPanel` (reusing the existing replace-set commands, which already allow removing retired groups). |
| `RetireModifierGroupHandler` does not check whether a retired group is still required. | **Confirmed.** `retirement.go` retires the group without checking assignments. **Coordinator decision:** keep retiring allowed (`RetireModifierGroupHandler` must not start refusing), and show a warning in the retirement dialog naming how many active items will disappear from the staff menu plus a few sample names, counted by effective-group rules (Category + Item assignments with exclusions), not only direct assignments. | Keep `RetireModifierGroupHandler` unchanged. Add the effective-item warning to `RetireDialog` in both places a Modifier Group can be retired (`GroupsView` and `GroupFormModal`). |

**Overlap with branch #80:** Another branch adds reasons to draft lines in `internal/sales` and may touch `internal/orderability`. All changes to `internal/orderability` here are minimal and strictly additive: `Check(m Menu) Reason` keeps its exact signature and behaviour.

## 2. Truth table of item states

"Staff menu" is `GET /api/v1/catalog/menu/sellable`. "Availability board" is `GET /api/v1/catalog/menu/availability` + `/manage/availability`. "Catalog admin" is `GET /api/v1/catalog/menu/manage` + `/manage/catalog`.

| # | Item state | `orderability.CheckDetail` | Staff menu | Availability board (today) | Availability board (after #81) | Catalog admin (today) | Catalog admin (after #81) |
|---|---|---|---|---|---|---|---|
| 1 | Active item in active category, orderable | `OK` | Shown | `Còn hàng`, no warning | `Còn hàng`, `unorderable: nil`, no warning | Normal card | Normal card, `unorderable: nil` |
| 2 | Active item, `available = false` | `ITEM_UNAVAILABLE` | Absent | `Tạm hết` (red card, switch OFF) | Same (`unorderable.reason = ITEM_UNAVAILABLE`; switch OFF + red card, no redundant amber banner) | Normal card (no status) | `ItemCard`: red badge `Tạm hết hàng`; `ItemFormPanel`: banner + link to `Món tạm hết` |
| 3 | Active sized item, `available = true`, ≥1 active Size, all Sizes `available = false` | `NO_SIZE_AVAILABLE` | Absent | `Còn hàng` + client-computed amber banner `Không bán được: hết kích cỡ` | `Còn hàng`, amber border + banner `Không bán được: tất cả kích cỡ đều đang tạm hết` (Size chips right above to restore); shown in `Chỉ xem món Tạm hết` | Normal card (no status) | `ItemCard`: amber badge `Hết kích cỡ`; `ItemFormPanel`: banner + link to `Món tạm hết` |
| 4 | Active sized item, `available = true`, all Sizes retired | `PRICING_INVALID` | Absent | **`Còn hàng`, NO warning** (retired sizes dropped) | `Còn hàng`, amber border + banner `Không bán được: chưa có kích cỡ còn hoạt động` + next step (Manager: link to item; others: contact Manager); shown in `Chỉ xem món Tạm hết` | Normal card (`—` price, no warning) | `ItemCard`: amber badge `Chưa có kích cỡ`; `ItemFormPanel`: banner pointing to `Thêm kích cỡ` or retire |
| 5a | Active item, `available = true`, active required group has `< min_selections` available options, **≥1 active option is `available = false`** | `GROUP_UNSATISFIABLE` + `GroupID` | Absent | `Còn hàng` + client-computed amber banner; **missed by `Chỉ xem món Tạm hết`**; no next step | `Còn hàng`, amber border + banner `Không bán được: nhóm bắt buộc “<group>” không đủ tùy chọn còn hàng` + button `Xem tùy chọn “<group>”` (filters board to off options of that group); shown in `Chỉ xem món Tạm hết` | Normal card (no status) | `ItemCard`: amber badge `Thiếu tùy chọn: <group>`; `ItemFormPanel`: banner + link `Mở Món tạm hết để bật lại` |
| 5b | Active item, `available = true`, active required group has `< min_selections` active options because options were retired (**0 active options are `available = false`**) | `GROUP_UNSATISFIABLE` + `GroupID` | Absent | `Còn hàng` + client-computed amber banner; missed by filter; no next step | `Còn hàng`, amber border + banner `Không bán được: nhóm bắt buộc “<group>” không đủ tùy chọn còn hàng` + next step (Manager: `Chỉnh nhóm trong Thực đơn`; others: contact Manager); shown in `Chỉ xem món Tạm hết` | Normal card (no status) | `ItemCard`: amber badge `Thiếu tùy chọn: <group>`; `ItemFormPanel`: banner + button `Chỉnh nhóm “<group>”` |
| 6 | Active item, `available = true`, effective required group is retired (direct, inherited from category, or both) | `GROUP_RETIRED` + `GroupID` | Absent | **`Còn hàng`, NO warning** (retired group omitted by API) | `Còn hàng`, amber border + banner `Không bán được: nhóm bắt buộc “<group>” đã ngừng bán` + next step (Manager: `Mở trong Thực đơn`; others: contact Manager); shown in `Chỉ xem món Tạm hết` | **Normal card, NO warning; retired group stripped by `toCatalogModel` and impossible to detach** | `ItemCard`: amber badge `Nhóm “<group>” đã ngừng bán`; `ItemFormPanel`: banner + 1-click detach (`Gỡ “<group>” khỏi món` / `khỏi danh mục “<cat>”` / both) + retired group shown in group section; `CategoriesView` & `CategoryFormPanel`: retired group warning chip + `Gỡ khỏi danh mục` |
| 7 | Active item, effective **optional** (`min = 0`) group is retired or has 0 available options | `OK` | Shown (retired group skipped) | `Còn hàng`, no warning | `Còn hàng`, `unorderable: nil`, no warning | Normal card | Normal card, `unorderable: nil` (any attached retired optional group still appears as a removable muted row inside edit panels so managers can tidy up without false alarms) |
| 8 | Active item excludes an inherited retired required group | `OK` | Shown | `Còn hàng`, no warning | `Còn hàng`, `unorderable: nil`, no warning | Normal card | Normal card, `unorderable: nil` |
| 9 | Active item has `available = false` **and** a retired required group | `ITEM_UNAVAILABLE` (`Check` precedence) | Absent | `Tạm hết`, switch OFF | `Tạm hết`, switch OFF; flipping ON immediately reveals `GROUP_RETIRED` on refetch | Normal card | `ItemCard`: `Tạm hết hàng`; `ItemFormPanel`: `ITEM_UNAVAILABLE` banner **and** retired group still visible/removable in modifier section |
| 10 | Retired item in active category | `ITEM_RETIRED` | Absent | Omitted by API | Omitted by API | API returns `retired: true`; `toCatalogModel` omits | API returns `retired: true` + `unorderable.reason = ITEM_RETIRED`; `toCatalogModel` still omits |
| 11 | Item in retired category | `CATEGORY_RETIRED` | Absent | Omitted by API | Omitted by API | API returns `category.retired: true`; `toCatalogModel` omits | API returns `unorderable.reason = CATEGORY_RETIRED`; `toCatalogModel` still omits |

## 3. Minimal additive change in `internal/orderability`

In `apps/server/internal/orderability/orderability.go`:

```go
// CheckResult reports why an item cannot be ordered. When Reason is
// ReasonGroupRetired or ReasonGroupUnsatisfiable, GroupID names the first
// offending group in Menu.Groups order.
type CheckResult struct {
	Reason  Reason
	GroupID uuid.UUID
}

// CheckDetail reports why nothing about the item can be ordered, together
// with the offending Modifier Group ID when a group caused it.
func CheckDetail(m Menu) CheckResult

// Check reports why nothing about the item can be ordered, or OK.
func Check(m Menu) Reason {
	return CheckDetail(m).Reason
}
```

- `CheckDetail` runs the exact body of today's `Check`, returning `CheckResult{Reason: ReasonGroupRetired, GroupID: g.ID}` and `CheckResult{Reason: ReasonGroupUnsatisfiable, GroupID: g.ID}` on the two group failure branches, `CheckResult{Reason: ...}` with `uuid.Nil` on all other non-OK branches, and `CheckResult{Reason: OK}` when orderable.
- `Check` stays source- and behaviour-compatible for every existing caller (`sellable`, `guest_reads`) and for branch #80.
- Imports remain standard library + `github.com/google/uuid` only.

## 4. Backend management reads, bulk loading, and DTOs

### 4.1 Which reads return the reason

| Endpoint | Handler | Changes? | Why |
|---|---|---|---|
| `GET /api/v1/catalog/menu/availability` | `AvailabilityMenuHandler` | **Yes:** add `unorderable` to `AvailabilityItemResponse` | Drives `/manage/availability`. Already loads the full `catalogSnapshot` (including retired groups, sizes, and options) in one repeatable-read transaction via `loadCatalogSnapshot`. Zero extra SQL queries. |
| `GET /api/v1/catalog/menu/manage` | `ManagementMenuHandler` | **Yes:** add `unorderable` to `ManagementItemResponse` | Drives `/manage/catalog`. Already loads the full `catalogSnapshot` via `loadCatalogSnapshot`. Zero extra SQL queries. |
| `GET /api/v1/catalog/menu/sellable` | `SellableMenuHandler` | **No DTO change** (reuses shared `orderabilityEvaluator` internally) | Only emits items where `Reason == OK`. |
| `GET /api/v1/catalog/modifier-groups` | `ModifierGroupsHandler` | **No change** | `useCatalogModel` already fetches `GET /catalog/menu/manage` together with `GET /catalog/modifier-groups`. Adding 7 more queries to `ModifierGroupsHandler` would duplicate bulk data already in memory on the web client. |

### 4.2 Response DTO shape

Add one shared struct in `apps/server/internal/catalog/dto.go`:

```go
// UnorderableInfo explains why a Menu Item is absent from the staff sellable menu.
// Nil (omitted) when the item is currently orderable.
type UnorderableInfo struct {
	Reason    string     `json:"reason" enums:"CATEGORY_RETIRED,ITEM_RETIRED,PRICING_INVALID,ITEM_UNAVAILABLE,NO_SIZE_AVAILABLE,GROUP_RETIRED,GROUP_UNSATISFIABLE"`
	GroupID   *uuid.UUID `json:"group_id,omitempty"`
	GroupName *string    `json:"group_name,omitempty"`
}
```

Add `Unorderable *UnorderableInfo` (`json:"unorderable,omitempty"`) to both `AvailabilityItemResponse` and `ManagementItemResponse`.

- **No raw leak of `internal/orderability`:** `internal/catalog` translates `orderability.CheckResult` through an explicit `switch` (`unorderableInfo`) into catalog-owned string constants (`UnorderableReasonCategoryRetired`, `UnorderableReasonItemRetired`, `UnorderableReasonPricingInvalid`, `UnorderableReasonItemUnavailable`, `UnorderableReasonNoSizeAvailable`, `UnorderableReasonGroupRetired`, `UnorderableReasonGroupUnsatisfiable`). Even if a future branch adds new `orderability.Reason` constants, nothing unrecognized leaks onto the HTTP wire.
- **No price or retirement-field leak on availability:** `UnorderableInfo` carries no prices or surcharges (preserving ADR-061 for Barista) and uses none of the forbidden availability JSON field keys (`"retired"`, `"default_option_ids"`, `"excluded_modifier_group_ids"` checked by `TestProjectionSecurity_FieldSeparation`).

### 4.3 Shared bulk evaluator (`orderabilityEvaluator`)

In `apps/server/internal/catalog/projections.go`, extract one helper constructed once per `catalogSnapshot`:

```go
type orderabilityEvaluator struct {
	assignments       assignmentIndex
	retiredCategories map[uuid.UUID]bool
	sizesByItem       map[uuid.UUID][]orderability.Size
	optionsByGroup    map[uuid.UUID][]orderability.Option
}
```

- `newOrderabilityEvaluator(snap *catalogSnapshot, assignments assignmentIndex)` indexes `retiredCategories`, `sizesByItem`, and `optionsByGroup` once in O(C + S + O) over the snapshot already loaded in 10 bulk queries by `loadCatalogSnapshot`. Zero queries per item.
- `checkDetail(item sqlc.MenuItem) orderability.CheckResult`:
  - Sets `PriceVND` only when `item.PriceVnd.Valid && item.PriceVnd.Int64 > 0` (matching `projection_sellable.go`).
  - Resolves `e.assignments.effectiveGroups(item)` (via `orderability.EffectiveGroupIDs`), looks up each `sqlc.ModifierGroup` (retired ones included), and **sorts them by `(grp.NormalizedName, grp.ID.String())`** before passing `Groups` to `orderability.CheckDetail`.
  - Sorting by normalized name guarantees deterministic, human-stable tie-breaking when two required groups are broken at once, and ensures `AvailabilityMenu` and `ManagementMenu` always report the exact same offending group for a given item.
- `unorderableInfo(item sqlc.MenuItem) *UnorderableInfo`:
  - Calls `res := e.checkDetail(item)`. Returns `nil` when `res.Reason == orderability.OK`.
  - Maps `res.Reason` explicitly and attaches `GroupID` and `GroupName` (looked up from `e.assignments.groupByID[res.GroupID]`) when `res.GroupID != uuid.Nil`.
- All three projections (`sellableProjection`, `availabilityProjection`, `managementProjection`) use `orderabilityEvaluator`. `sellableProjection` deletes its private duplicate `retiredCategories` and `orderabilityOptions` maps and checks `p.orderability.checkDetail(item).Reason == orderability.OK`.

### 4.4 Backend remediation commands (verified, no new endpoints)

No new write endpoint or SQL query is needed:
- `RetireModifierGroupHandler` (`retirement.go`) stays unchanged — retiring a required Modifier Group continues to return 200 OK.
- `ReplaceItemModifierGroupsHandler` (`PUT /api/v1/catalog/items/{item_id}/modifier-groups`) and `ReplaceCategoryModifierGroupsHandler` (`PUT /api/v1/catalog/categories/{category_id}/modifier-groups`) in `assignment_sets.go` **already allow removing retired groups** (`lockGroupsForSet` rejects retired groups only in `added`, not in `removed` or unchanged). Removing a retired group from a category also deletes orphaned item exclusions in the same transaction (ADR-059).
- Note: adding a retired group to an item's `excluded_group_ids` is rejected with 409 `ENTITY_RETIRED` by both `ExcludeInheritedModifierGroupHandler` and `ReplaceItemModifierGroupsHandler`. Therefore, an **inherited** retired required group is fixed by removing it from the **Category** (fixing every affected item in that category at once), not by trying to exclude it per item.

## 5. Permissions

| Role | `catalog.manage_availability` | `catalog.view_prices` | `catalog.administer_structure` | Sees availability board (`/manage/availability`) | Sees prices on availability board | Can navigate from availability board to `/manage/catalog` | Sees catalog admin (`/manage/catalog`) & can detach/retire groups |
|---|---|---|---|---|---|---|---|
| **Manager** | Yes | Yes | Yes | Yes | Yes | **Yes** (`Mở trong Thực đơn` / `Chỉnh nhóm trong Thực đơn`) | **Yes** |
| **Cashier** | Yes | Yes | No | Yes | Yes | **No** (sees plain text hint to contact Manager) | No |
| **Barista** | Yes | No | No | Yes | No (ADR-061 unchanged) | **No** (sees plain text hint to contact Manager) | No |

- **API capabilities do not change:** `GET /catalog/menu/availability` stays `catalog.manage_availability` (prices gated by `catalog.view_prices`); `GET /catalog/menu/manage` stays `catalog.view_prices`; `PUT /catalog/items/:id/modifier-groups`, `PUT /catalog/categories/:id/modifier-groups`, and `POST /catalog/modifier-groups/:id/retirement` stay `catalog.administer_structure`.
- **Web capability gating:** `AvailabilityView` reads `capabilities` from `useSessionStore` (`capabilities.includes("catalog.administer_structure")`) and passes `canAdministerCatalog: boolean` down to `AvailabilityBoard` / `StockCard`. Non-managers never see links to `/manage/catalog` (which would redirect to `/no-access`).

## 6. Web screens, components, and exact Vietnamese copy

All copy is plain Vietnamese, uses Vietnamese quotes `“...”` (matching `retire-dialog.tsx`), and reuses existing styling tokens and components (`AlertTriangle` amber banner `border-warning/30 bg-warning-soft text-warning`, destructive badges `border-destructive/40 bg-destructive-soft text-destructive`, `ItemCard` pill chips, `RetireDialog` / `RetirePanel`, `useCatalogSave`, `StockToast`).

### 6.1 Availability board (`/manage/availability`)

**Files:** `apps/web/src/routes/_app/manage/availability.tsx`, `apps/web/src/features/manage/lib/availability.ts`, `availability-cards.ts`, `apps/web/src/features/manage/components/availability-item-card.tsx`, `availability-board.tsx`, `availability-view.tsx`.

1. **Remove client-side rule copy:**
   - Replace `blockedBy: string[]` on `AvailabilityItemView` and `StockCard` with `unorderable: UnorderableReasonView | null` (`{ reason: UnorderableReason; groupId: string | null; groupName: string | null }`) mapped directly from `CatalogAvailabilityItemResponse.unorderable`.
   - Delete `SIZE_BLOCK_LABEL` and the client-side `min_selections` / `sizes.some` checks in `toAvailabilityView`.
   - In `applyAvailability`: keep patching `available` on the toggled entity for instant switch feedback, and when toggling an item back ON (`kind === "item" && item.id === id && available && item.unorderable?.reason === "ITEM_UNAVAILABLE"`), clear `unorderable: undefined` so no stale `ITEM_UNAVAILABLE` flashes during the ~20ms refetch window. Do not recompute other reasons client-side; `invalidateMenus()` refreshes the authoritative server `unorderable`.
2. **Card visuals (`StockCard`):**
   - When `!card.available`: unchanged (`Tạm hết` switch + `border-destructive/40 bg-destructive-soft/40`, no redundant amber banner).
   - When `card.available && card.unorderable && card.unorderable.reason !== "ITEM_UNAVAILABLE"`:
     - Card border becomes `border-warning/50 bg-card hover:border-warning`.
     - Render the existing amber banner (`AlertTriangle` + `rounded-xl border border-warning/30 bg-warning-soft px-3 py-2 text-xs text-warning`) with the message and next-step control from the table below.
3. **Filter and stats:**
   - `hasUnavailable(card)` becomes `!card.available || card.sizes.some((s) => !s.available) || card.unorderable !== null` so `"Chỉ xem món Tạm hết"` surfaces every item hidden from the POS, including `GROUP_RETIRED`, `GROUP_UNSATISFIABLE`, and `PRICING_INVALID`.
   - `unavailableRefs`, `restoreCount`, `summarizeCards`, and `TabCounter` stay strictly entities with `available === false` (since `POST /catalog/availability/batch` only flips `available` flags).
4. **Search params for cross-screen deep-linking:**
   - `routes/_app/manage/availability.tsx` adds optional `validateSearch`: `{ q?: string; scope?: string; onlyUnavailable?: boolean }`. `AvailabilityView` initializes `filter` from search params (falling back to `EMPTY_FILTER`).
5. **Availability board copy & next-step table (when `card.available === true`):**

| Reason | Banner text | Next step (all roles) | Next step (`canAdministerCatalog === true`) | Next step (`canAdministerCatalog === false`) |
|---|---|---|---|---|
| `NO_SIZE_AVAILABLE` | `Không bán được: tất cả kích cỡ đều đang tạm hết` | Size chips are directly above on the same card (no extra button) | — | — |
| `PRICING_INVALID` | `Không bán được: chưa có kích cỡ còn hoạt động` | — | Link button `Mở trong Thực đơn` → `/manage/catalog?view=items&item=<itemId>` | Hint `Liên hệ Quản lý để thêm kích cỡ` |
| `GROUP_RETIRED` | `Không bán được: nhóm bắt buộc “<group>” đã ngừng bán` | — | Link button `Mở trong Thực đơn` → `/manage/catalog?view=items&item=<itemId>` | Hint `Liên hệ Quản lý để gỡ nhóm đã ngừng bán` |
| `GROUP_UNSATISFIABLE` (≥1 active option in `<group>` is off) | `Không bán được: nhóm bắt buộc “<group>” không đủ tùy chọn còn hàng` | Button `Xem tùy chọn “<group>”` → sets board filter `{ scope: "toppings", query: groupName, onlyUnavailable: true }` | Same | Same |
| `GROUP_UNSATISFIABLE` (0 active options in `<group>` are off — options retired below `min`) | `Không bán được: nhóm bắt buộc “<group>” không đủ tùy chọn còn hàng` | — | Link button `Chỉnh nhóm trong Thực đơn` → `/manage/catalog?view=groups&group=<groupId>` | Hint `Liên hệ Quản lý để chỉnh nhóm tùy chọn` |

*(If `groupName` is somehow null/empty in malformed data, fall back to `"nhóm tùy chọn bắt buộc"` without quotes.)*

### 6.2 Catalog administration (`/manage/catalog`)

**Files:** `apps/web/src/routes/_app/manage/catalog.tsx`, `apps/web/src/features/catalog/lib/catalog-model.ts`, `save-plan.ts`, `apps/web/src/features/catalog/components/catalog-view.tsx`, `items-view.tsx`, `item-card.tsx`, `item-form-panel.tsx`, `item-form-modal.tsx`, `categories-view.tsx`, `category-form-panel.tsx`, `category-form-modal.tsx`, `groups-view.tsx`, `group-form-modal.tsx`, `retire-dialog.tsx`.

1. **Model (`catalog-model.ts`):**
   - Keep `model.groups` strictly active (non-retired) groups so pickers, `GroupsView`, and `LinkerView` never offer retired groups for attachment.
   - Add `CatRetiredGroup { id: string; name: string; min: number; max: number }` and `retiredGroups: CatRetiredGroup[]` on `CatalogModel`.
   - On `CatCategory`: add `retiredGroupIds: string[]` (retired group IDs still attached to the category).
   - On `CatItem`: add `available: boolean`, `unorderable: UnorderableReasonView | null`, `retiredDirectGroupIds: string[]`, `retiredExcludedGroupIds: string[]`.
   - In `planItemSave` and `planCategorySave` (`save-plan.ts`): when emitting `item.groups` or `category.groups` for normal active-group edits, preserve `snap.retiredDirectGroupIds` / `snap.retiredExcludedGroupIds` / `snap.retiredGroupIds` unchanged so editing unrelated active groups never silently drops or resurrects retired attachments. Add dedicated 1-step/2-step helpers `planDetachRetiredGroupFromItem(item, category, groupId, groupName)` and `planDetachRetiredGroupFromCategory(category, groupId, groupName)` that omit only the target retired `groupId` while preserving all other active and retired IDs.

2. **`ItemsView` & `ItemCard`:**
   - When `item.unorderable` is non-null, add a status badge next to code/marketing badge (reusing `ItemCard`'s `rounded-md px-1.5 py-0.5 text-3xs font-bold` pill style) and border accent (`border-destructive/40` for `ITEM_UNAVAILABLE`, `border-warning/50` for the other four):
     - `ITEM_UNAVAILABLE` → destructive badge `Tạm hết hàng`
     - `NO_SIZE_AVAILABLE` → warning badge `Hết kích cỡ`
     - `PRICING_INVALID` → warning badge `Chưa có kích cỡ`
     - `GROUP_RETIRED` → warning badge `Nhóm “<group>” đã ngừng bán`
     - `GROUP_UNSATISFIABLE` → warning badge `Thiếu tùy chọn: <group>`
   - In `ItemsView`, when `unorderableCount > 0`, show next to `"Hiển thị: X món"` a filter toggle chip (reusing `Chip` or matching pill button): **`Đang ẩn trên POS (<count>)`** (active state: **`Đang lọc: Món đang ẩn (<count>)`**).

3. **`ItemFormPanel` & `ItemFormModal`:**
   - When editing an item whose `snapshot.unorderable` is non-null, show a banner at the top of the modal body (`AlertTriangle`, `rounded-xl border border-warning/30 bg-warning-soft p-3.5 text-xs text-warning`, or destructive tone for `ITEM_UNAVAILABLE`):

| Reason | Banner message | Next-step action in `ItemFormPanel` |
|---|---|---|
| `GROUP_RETIRED` (direct only) | `Món đang ẩn khỏi thực đơn bán hàng vì nhóm tùy chọn bắt buộc “<group>” đã ngừng bán. Nhóm này đang được gán trực tiếp cho món.` | Button **`Gỡ “<group>” khỏi món`** → runs `item.groups` via `useCatalogSave`, toast `Đã gỡ nhóm “<group>” khỏi món` |
| `GROUP_RETIRED` (inherited from category only) | `Món đang ẩn khỏi thực đơn bán hàng vì nhóm tùy chọn bắt buộc “<group>” đã ngừng bán. Nhóm này đang được kế thừa từ danh mục “<category>”.` | Button **`Gỡ “<group>” khỏi danh mục “<category>”`** → runs `category.groups` via `useCatalogSave`, toast `Đã gỡ nhóm “<group>” khỏi danh mục “<category>”` |
| `GROUP_RETIRED` (both direct and inherited) | `Món đang ẩn khỏi thực đơn bán hàng vì nhóm tùy chọn bắt buộc “<group>” đã ngừng bán. Nhóm này đang được gán cho cả món và danh mục “<category>”.` | Button **`Gỡ “<group>” khỏi món và danh mục`** → runs `[item.groups, category.groups]` via `useCatalogSave`, toast `Đã gỡ nhóm “<group>” khỏi món và danh mục “<category>”` |
| `GROUP_UNSATISFIABLE` (≥1 active option off) | `Món đang ẩn khỏi thực đơn bán hàng vì nhóm tùy chọn bắt buộc “<group>” không đủ lựa chọn đang còn hàng.` | Link button **`Mở Món tạm hết để bật lại`** → `/manage/availability?scope=toppings&q=<group>&onlyUnavailable=true` |
| `GROUP_UNSATISFIABLE` (0 active options off) | `Món đang ẩn khỏi thực đơn bán hàng vì nhóm tùy chọn bắt buộc “<group>” không đủ lựa chọn đang còn hàng.` | Button **`Chỉnh nhóm “<group>”`** → closes item modal and switches to `view="groups"` with `group=<groupId>` |
| `ITEM_UNAVAILABLE` | `Món đang tạm tắt hết hàng nên không hiển thị trên thực đơn bán hàng.` | Link button **`Mở Món tạm hết để bật lại`** → `/manage/availability?q=<itemName>` |
| `NO_SIZE_AVAILABLE` | `Món đang ẩn khỏi thực đơn bán hàng vì tất cả kích cỡ đều đang tạm hết hàng.` | Link button **`Mở Món tạm hết để bật lại`** → `/manage/availability?q=<itemName>` |
| `PRICING_INVALID` | `Món đang ẩn khỏi thực đơn bán hàng vì chưa có kích cỡ nào còn hoạt động. Thêm ít nhất một kích cỡ ở bên dưới rồi lưu món, hoặc ngừng bán món này.` | Inline (the `Thêm kích cỡ` and `Xóa món ăn` buttons are already in the modal) |

   - **Always visible retired attachments in `ItemFormPanel`:** Even when `ITEM_UNAVAILABLE` masks `GROUP_RETIRED` (truth table row 9) or when a retired *optional* group is still attached (row 7), render any retired inherited groups (category's `retiredGroupIds` not in `snapshot.retiredExcludedGroupIds`) under *"Nhóm tùy chọn Kế thừa từ Danh mục"* with tag `Đã ngừng bán` + button `Gỡ khỏi danh mục`, and any `snapshot.retiredDirectGroupIds` under *"Nhóm Topping & Tùy chọn Bổ sung"* with tag `Đã ngừng bán` + button `Gỡ`.

4. **`CategoriesView`, `CategoryFormPanel`, `CategoryFormModal`:**
   - On category cards (`CategoriesView`): render `c.retiredGroupIds` as amber chips `<groupName> (đã ngừng bán)` (`border border-warning/30 bg-warning-soft text-warning`) alongside active group chips.
   - In `CategoryFormPanel`: when editing a category with `retiredGroups.length > 0`, show a warning box `"Nhóm đã ngừng bán vẫn đang gắn với danh mục"` listing each retired group (`<groupName>` + `bắt buộc` when `min > 0`) with a **`Gỡ khỏi danh mục`** button backed by `planDetachRetiredGroupFromCategory` + `useCatalogSave`.

5. **Deep-link search params on `/manage/catalog`:**
   - `routes/_app/manage/catalog.tsx` extends `validateSearch` to `{ view?: CatalogViewKey; item?: string; group?: string }`.
   - `CatalogView` opens `ItemFormModal` when `item` matches an existing `model.items` entry (and clears `item` from search params on close); `GroupsView` opens `GroupFormModal` when `group` matches an existing `model.groups` entry (and clears `group` on close).

### 6.3 Modifier Group retirement warning (`RetireDialog`, `GroupsView`, `GroupFormModal`)

1. **Effective-item calculation (`requiredItemsAffectedByRetiringGroup` in `catalog-model.ts`):**
   - If `group.min <= 0`: return `[]` (retiring an optional group hides zero items).
   - If `group.min > 0`: filter `model.items` (which already contains only non-retired items in non-retired categories) to items where `effectiveGroupIds(inheritedGroupIds(model.categories, item.categoryId), item.directGroupIds, item.excludedGroupIds).includes(group.id)`.
   - Sort matching items by `a.name.localeCompare(b.name, "vi")` for stable, readable sample names.
   - Note: includes active items currently toggled `available: false`, because retiring a required group makes them permanently unorderable even after stock is restored.
2. **Exact Vietnamese warning text (`formatGroupRetireWarning`, `MAX_SAMPLE_ITEMS = 3`):**
   - `count === 0` → `null` (no warning box rendered).
   - `1 <= count <= 3`:
     `Ngừng bán nhóm bắt buộc này sẽ làm ẩn <count> món khỏi thực đơn bán hàng: <name1>, <name2>. Bạn vẫn có thể tiếp tục và gỡ nhóm khỏi các món sau.`
   - `count > 3`:
     `Ngừng bán nhóm bắt buộc này sẽ làm ẩn <count> món khỏi thực đơn bán hàng: <name1>, <name2>, <name3> và <count - 3> món khác. Bạn vẫn có thể tiếp tục và gỡ nhóm khỏi các món sau.`
3. **UI (`RetirePanel` / `RetireDialog`):**
   - Add optional prop `warning?: string | null`.
   - When non-empty, render an amber warning block (`AlertTriangle` + `rounded-xl border border-warning/30 bg-warning-soft px-3 py-2.5 text-xs font-medium text-warning`) right between the header and the retirement reason chips.
   - The **`Ngừng bán`** button stays **enabled** (warning only, never refuses).
   - Pass `warning` in **both** places a Modifier Group can be retired:
     - `GroupsView` (card trash button): `formatGroupRetireWarning(requiredItemsAffectedByRetiringGroup(model, retiring))`.
     - `GroupFormModal` (modal footer `Xóa nhóm topping` button — pass `model` into `GroupFormModal`, compute warning only when `retiring?.kind === "group"` using `snapshot`, NOT `form.min`, because retirement executes immediately without saving unsaved form edits).

## 7. Behaviour exceptions and edge cases

1. **Multiple broken groups on one item:** `CheckDetail` returns the first offending group in `(NormalizedName, ID)` order rather than a list of all broken groups. Fixing the reported group immediately surfaces the next one on refetch. This replaces the old client-side comma-joined `blockedBy` list on the availability board (e.g. `hết kích cỡ; hết tùy chọn bắt buộc (Mức đường, Đá)`) with one authoritative, actionable reason at a time (`NO_SIZE_AVAILABLE` first, then the first broken group).
2. **Optimistic toggle window on the availability board:** Flipping a size or option switch updates its `available` state optimistically while `unorderable` updates on the immediate `invalidateMenus()` refetch (~20ms on LAN). We intentionally do not re-evaluate `unorderable` in TypeScript to avoid keeping a second copy of the orderability rules.
3. **Concurrency during detach:** `PUT /catalog/items/{id}/modifier-groups` and `PUT /catalog/categories/{id}/modifier-groups` are whole-set replacements (ADR-059) using the current `snapshot` from `useCatalogModel`, matching existing catalog admin behaviour (ADR-062).

## 8. Self-review of this spec

Checked against the codebase for contradictions and gaps:
- **ADR-096 conflict resolved:** ADR-096 stated *"reasons never appear in a response"*. Returning `UnorderableInfo` on management read projections intentionally amends that sentence for management reads (while keeping error responses translated and never leaking raw `orderability.Reason` types). Draft ADR-099 below records this explicitly.
- **Inherited retired group cannot be excluded:** Verified in `assignment_sets.go` (`lockGroupsForSet`) and `assignments.go` (`ExcludeInheritedModifierGroupHandler`) that adding a retired group to `excluded_group_ids` returns 409 `ENTITY_RETIRED`, whereas omitting it from `category.group_ids` via `PUT /catalog/categories/{id}/modifier-groups` succeeds and deletes orphaned exclusions. The UI therefore offers `Gỡ khỏi danh mục`, never "Loại trừ".
- **Both retirement entry points covered:** Confirmed via grep that `RetireModifierGroup` is called from both `GroupsView` and `GroupFormModal`; both receive `model` and pass `warning` to `RetireDialog`.
- **No dead links for Barista/Cashier:** Verified in `auth/domain.go` and `routes/_app/manage/catalog.tsx` that only Manager holds `catalog.administer_structure`. Availability board gates `/manage/catalog` links on that capability.
- **Security field separation preserved:** Verified `TestProjectionSecurity_FieldSeparation` checks for `"\"retired\""`, `"\"default_option_ids\""`, `"\"excluded_modifier_group_ids\""`, and (for Barista) `"\"price_vnd\""`, `"\"surcharge_vnd\""`. `UnorderableInfo` (`unorderable.reason`, `group_id`, `group_name`) triggers none of these.

## 9. Testing strategy

- **Unit (`internal/orderability`):** Table tests for `CheckDetail` covering all 7 reasons, `OK`, `GroupID` populated on `ReasonGroupRetired` and `ReasonGroupUnsatisfiable`, `uuid.Nil` on all other reasons, and first-group precedence.
- **Integration (`internal/catalog`):**
  - `TestAvailabilityMenu` & `TestManagementMenu`: verify `Unorderable` on every state in the truth table (`OK`, `ITEM_UNAVAILABLE`, `NO_SIZE_AVAILABLE`, `PRICING_INVALID` via retiring all Sizes, `GROUP_RETIRED` direct and inherited, `GROUP_UNSATISFIABLE` via unavailable options and via retired options, excluded retired group -> `nil`, retired optional group -> `nil`, deterministic group name tie-break when two required groups fail).
  - `TestProjectionSecurity_FieldSeparation`: confirm Barista availability JSON includes `unorderable` without leaking prices or forbidden fields.
  - `TestReplaceItemModifierGroups` / `TestReplaceCategoryModifierGroups`: confirm detaching a retired required group succeeds and clears `Unorderable` on both management reads and restores the item to `SellableMenu`.
  - `TestRetireModifierGroup`: confirm retiring a required group still attached to active items (direct and via category) still returns 200 OK.
- **Web unit & component tests (`apps/web`):**
  - Availability: `availability.test.ts`, `availability-cards.test.ts`, `availability-item-card.test.tsx`, `availability-board.test.tsx` (every reason, capability gating for Manager vs non-Manager, `onlyUnavailable` filter including blocked items, `GROUP_UNSATISFIABLE` with vs without off options).
  - Catalog: `catalog-model.test.ts`, `forms.test.ts`, `item-inheritance.test.ts`, `linker.test.ts`, `save-plan.test.ts`, `sellable-preview.test.ts`, `item-card.test.tsx`, `item-form-panel.test.tsx`, `category-form-panel.test.tsx`, `station-manager-modal.test.tsx`, `retire-dialog.test.tsx`.

## 10. Draft ADR-099

> ## ADR-099: Management catalog reads expose orderability reasons, and retiring a required Modifier Group warns without blocking
>
> * **Decision Date:** 2026-12-27
> * **Status:** Accepted. Amends ADR-096.
> * **Context:** ADR-096 centralized orderability rules in `internal/orderability` and kept its reasons out of HTTP responses. That left managers without an explanation when an active Menu Item disappeared from the staff menu because a required Modifier Group was retired or ran out of options, or because all Sizes were retired: the availability board copied a partial rule in TypeScript (blind to retired groups and retired sizes), and catalog administration showed no status and stripped retired group assignments so managers could not detach them. Meanwhile, retiring a required Modifier Group gave no advance notice of affected items.
> * **Decision:**
> * `internal/orderability` adds `CheckDetail(Menu) CheckResult`, returning the existing `Reason` plus the offending `GroupID` when a Modifier Group caused it; `Check(Menu) Reason` delegates to it.
> * `GET /catalog/menu/availability` and `GET /catalog/menu/manage` include an optional `unorderable` object (`reason`, `group_id`, `group_name`) on each item, computed in bulk from `catalogSnapshot` via `orderability.CheckDetail` with effective groups ordered by `(normalized_name, id)`. `internal/catalog` maps `orderability.Reason` explicitly into its own DTO reason strings; `internal/orderability` reasons still never leak directly into error responses.
> * The web availability board reads `unorderable` from the API instead of re-implementing orderability rules in TypeScript.
> * Retiring a Modifier Group that is still required by active items remains allowed (`RetireModifierGroupHandler` does not refuse); the retirement confirmation dialog warns the Manager with the count of affected active items (by effective-group rules: category inheritance minus exclusions plus direct assignments) and up to three item names.
> * **Rejected:**
>   * *Refusing Modifier Group retirement while assigned:* forces managers to manually hunt down every category and item before retiring a discontinued group.
>   * *Returning a list of all failing groups per item:* duplicates `Check`'s rule walk for minimal gain; fixing the first deterministic blocker immediately surfaces any remaining one.
>   * *Adding effective-item impact queries to `GET /catalog/modifier-groups`:* `useCatalogModel` already fetches `GET /catalog/menu/manage` in bulk.
> * **Consequences:** Availability and catalog administration screens agree with the staff menu on why any item cannot be ordered, with zero extra database queries and one rule source. Managers can detach retired groups directly from item or category edit panels using the existing replace-set commands (ADR-059).

Also update ADR-096's Status in `spec/decisions.md` to `Accepted. Amended by ADR-099`.
