# Warn on a draft line whose required modifier group was retired: design

**Date:** 2026-12-27. **Issue:** #80. **Background:** sections 8.1 and 8.2 of `docs/superpowers/specs/2026-12-27-orderability-module-design.md`, ADR-012, ADR-015, ADR-096. **ADR:** 098 (draft in section 8), amends ADR-096.

## 1. Problem and goal

An item can sit on an open Order Draft when one of its **required** Modifier Groups is retired. Today:

- `ListDraftItemsByDraftIDs` computes `available` in SQL from only `menu_items` and the chosen `menu_item_sizes` row, so the draft line stays `available: true` with no warning until Commit refuses with `409 COMMIT_MODIFIER_GROUP_RETIRED`.
- Even when `available` is `false`, `DraftItemRow` always shows `"Tạm hết hàng"`, which misstates a permanent retirement as a temporary stockout and tells staff nothing about removing the line.
- `AddDraftItem` never checks effective Modifier Groups, so a stale POS screen can still add an item that Commit can never accept.

Goal:
1. Evaluate every draft line's live orderability in `internal/orderability` on both Service Session reads (single and batched list), with **no new copy of the effective-group algebra in SQL** and **O(1) constant query count** (never per line, never per session).
2. Return a stable Sales reason code (`unavailable_reason`) alongside `available` on `DraftItemResponse`, and show accurate Vietnamese warnings and removal guidance in the web POS.
3. Refuse `AddDraftItem` (and `AcceptGuestOrderRound`) when a required Modifier Group is retired (`409 MODIFIER_GROUP_RETIRED`) or has fewer orderable options than `min_selections` (`409 MODIFIER_GROUP_UNAVAILABLE`), while keeping unfinished selections legal and leaving retired-Category behaviour untouched (ADR-096).

## 2. Minimal, additive changes to `internal/orderability`

Branch #81 also consumes `internal/orderability` for catalog management reasons. To avoid merge conflicts or breaking existing callers (`catalog`, `guestorder`, `sales/commit.go`), all changes to `internal/orderability` are **strictly additive** and keep every existing type, `Reason` constant, `Check` rule order, and `Select` signature/order unchanged.

### 2.1 Extract `CheckGroups` in `orderability.go`

Move the existing group loop out of `Check` into an exported function and have `Check` call it:

```go
// CheckGroups reports whether any effective Modifier Group prevents an item
// from being ordered: a retired required group (ReasonGroupRetired) or an
// active required group with fewer orderable options than MinSelections
// (ReasonGroupUnsatisfiable). Optional groups never block. Groups are checked
// in the caller's order.
func CheckGroups(groups []Group, options map[uuid.UUID][]Option) Reason {
	for _, g := range groups {
		if g.Retired {
			if g.MinSelections > 0 {
				return ReasonGroupRetired
			}
			continue
		}
		if g.MinSelections > 0 {
			var orderableCount int
			for _, opt := range options[g.ID] {
				if opt.Orderable() {
					orderableCount++
				}
			}
			if orderableCount < int(g.MinSelections) {
				return ReasonGroupUnsatisfiable
			}
		}
	}
	return OK
}
```

`Check(m Menu)` calls `return CheckGroups(m.Groups, m.Options)` at the end. Its behaviour and `TestCheck` are bit-for-bit identical.

### 2.2 Add `DraftLine` and `CheckDraftLine` in `draft.go`

Add a new file `apps/server/internal/orderability/draft.go`:

```go
package orderability

import "github.com/google/uuid"

// DraftLine is one Order Draft line with the live catalog facts behind it.
// Size is nil when no Size has been chosen yet. Selected holds the line's
// chosen options in display order; Option.Retired is true when either the
// option itself or its group is retired. Groups are the item's effective
// groups (retired ones included). GroupOptions is keyed by group ID and may
// hold other items' groups, so one map serves a whole session list.
type DraftLine struct {
	Item         Item
	Size         *Size
	Selected     []Option
	Groups       []Group
	GroupOptions map[uuid.UUID][]Option
}

// CheckDraftLine reports why a draft line cannot be ordered as it currently
// stands, or OK. Completeness is intentionally not checked: an unchosen Size
// or an unfinished option selection is valid on a draft.
func CheckDraftLine(d DraftLine) Reason {
	if d.Item.CategoryRetired {
		return ReasonCategoryRetired
	}
	if d.Item.Retired {
		return ReasonItemRetired
	}
	if reason := checkRetiredGroups(d.Groups); reason != OK {
		return reason
	}
	if !d.Item.Available {
		return ReasonItemUnavailable
	}
	if d.Size != nil {
		if d.Size.Retired {
			return ReasonSizeRetired
		}
		if !d.Size.Available {
			return ReasonSizeUnavailable
		}
	}
	if reason := CheckGroups(d.Groups, d.GroupOptions); reason != OK {
		return reason
	}

	effective := make(map[uuid.UUID]Group, len(d.Groups))
	for _, g := range d.Groups {
		effective[g.ID] = g
	}
	for _, opt := range d.Selected {
		grp, offered := effective[opt.GroupID]
		if !offered {
			return ReasonOptionNotOffered
		}
		if opt.Retired || grp.Retired {
			return ReasonOptionRetired
		}
		if !opt.Available {
			return ReasonOptionUnavailable
		}
	}
	return OK
}
```

**Causes that only removal can fix come first:** a retired Menu Item, then a retired required group. A retired required group therefore outranks an unavailable item, a retired or unavailable Size, and every other group or option cause, so a line that can never be committed never tells staff to edit it or to wait. `checkRetiredGroups` is `CheckGroups` over the retired groups alone. `CheckDraftGroups(groups, options)`, also in `draft.go`, runs it before `CheckGroups` over all groups, so group order never decides the reason; `AddDraftItem` and `AcceptGuestOrderRound` use it.

**Design notes on `CheckDraftLine`:**

1. **Retired Category (ADR-096):** `CheckDraftLine` honours `d.Item.CategoryRetired` if set so the leaf stays uniform across `Check`, `Select`, and `CheckDraftLine`. Sales leaves `Item.CategoryRetired: false` with a comment citing ADR-096, so items of a retired Category receive no warning and no blocking.
2. **Required groups checked before selected options:** When a required group `G` is retired, nearly every draft line created from the POS picker already has an option from `G` selected (because the picker requires one). Running `CheckGroups` before the `d.Selected` loop reports `ReasonGroupRetired` (unfixable — remove the line) instead of `ReasonOptionRetired` (which would falsely suggest swapping options). For a retired **optional** group (`min_selections == 0`), `CheckGroups` skips it; if the line still has an option selected from it, `d.Selected` reports `ReasonOptionRetired` (which Commit would refuse with `COMMIT_MODIFIER_OPTION_RETIRED`), whereas if no option is selected from it, `CheckDraftLine` returns `OK`.
3. **Comparison with `Select` (Commit):** `Select` checks selected options before groups and is left untouched (preserving `sales/commit_test.go` and `guestorder` error precedence). On a retired required group with a selected option, the draft line shows `"Nhóm tùy chọn ngừng bán"` and advises removing the line; if staff still attempts Commit without removing it, Commit refuses with `COMMIT_MODIFIER_OPTION_RETIRED` or `COMMIT_MODIFIER_GROUP_RETIRED` — nothing can be committed or charged.
4. **Unselected Sizes:** `CheckDraftLine` checks `d.Size` only when chosen (`d.Size != nil`). It does not load all Sizes of an unsized draft line: the POS picker always requires a Size before adding a sized item, so an unsized line only arises from raw incomplete API drafts, and avoiding a `menu_item_sizes` batch query keeps the read path leaner.

## 3. Service Session reads and query counts

Both `GetServiceSessionHandler` (`LoadServiceSession`) and `ListActiveSessionsHandler` share `loadSessionFacts` -> `loadEditableDrafts` -> `loadDraftItems` in `apps/server/internal/sales/projection.go`. All orderability loading happens once inside `loadDraftItems(ctx, q, draftIDs)`.

### 3.1 SQL queries (zero new copies of the group rule)

1. **`ListDraftItemsByDraftIDs` (`sql/queries/sales.sql`):** Remove the SQL `available` boolean expression. Select the raw live flags from the tables already joined:
   - `mi.available AS item_available`
   - `(mi.retired_at IS NOT NULL) AS item_retired`
   - `s.available AS size_available` (nullable via `LEFT JOIN`; read only when `di.size_id IS NOT NULL`)
   - `(s.retired_at IS NOT NULL) AS size_retired`
   - **Extra queries:** 0.
2. **`ListDraftItemModifierOptionsByDraftIDs` (`sql/queries/sales.sql`):** Select the raw live flags from the tables already joined:
   - `o.available AS option_available`
   - `(o.retired_at IS NOT NULL) AS option_retired`
   - `(g.retired_at IS NOT NULL) AS group_retired`
   - **Extra queries:** 0.
3. **Reuse `ListEffectiveModifierGroupsForCommit` (`sql/queries/sales.sql`):** Already takes `menu_item_ids uuid[]`, is read-only (no `FOR UPDATE`/`FOR SHARE`), returns `(menu_item_id, modifier_group_id, group_name, min_selections, max_selections, group_retired)`, and is pinned to `orderability.EffectiveGroupIDs` by `TestSalesResolutionMatchesCatalog` and `TestBatchedResolutionDoesNotLeakGroupsAcrossItems` (ADR-012, ADR-096). `loadDraftItems` collects the deduplicated `menu_item_id`s across all loaded draft items and calls it once.
   - **Extra queries:** +1 when there is at least one draft item; 0 when all open drafts are empty.
   - **New SQL copies of the group rule:** 0.
4. **Add `ListModifierOptionsByGroupIDs` (`sql/queries/sales.sql`):**
   ```sql
   -- name: ListModifierOptionsByGroupIDs :many
   -- Live option flags for a set of Modifier Groups so internal/orderability
   -- can decide whether active required groups still have enough orderable
   -- options. Deliberately unfiltered so the orderability rule stays in Go.
   SELECT id, modifier_group_id, available,
          (retired_at IS NOT NULL) AS option_retired
   FROM modifier_options
   WHERE modifier_group_id = ANY(sqlc.arg(group_ids)::uuid[])
   ORDER BY modifier_group_id ASC, id ASC;
   ```
   `loadDraftItems` collects deduplicated `modifier_group_id`s whose `group_retired == false && min_selections > 0`. Only when that slice is non-empty does it run this one batched query.
   - **Extra queries:** +1 when at least one draft item has an active required Modifier Group; 0 otherwise.
   - **Orderability rules in SQL:** 0 (raw flags only; `Option.Orderable()` runs in Go).
5. **Eliminate the remaining SQL `available` copy in `ListDraftItems`:** The single-draft query `ListDraftItems` is called in only one place in the repository (`sales/guest_round.go` line 214, solely to check `len(existingItems) > 0`). Replace `ListDraftItems` with `HasDraftItems` (`SELECT EXISTS (SELECT 1 FROM order_draft_items WHERE order_draft_id = $1) AS has_items`) so zero copies of the draft availability expression remain in SQL.
6. **Early return on empty drafts:** In `loadDraftItems`, if `len(itemRows) == 0`, return the empty map immediately without calling `ListDraftItemModifierOptionsByDraftIDs`, `ListEffectiveModifierGroupsForCommit`, or `ListModifierOptionsByGroupIDs`.

### 3.2 Query counts before and after

Every query runs inside `ExecuteRead`'s single `REPEATABLE READ` read-only transaction (so all catalog flags and draft rows observe one consistent snapshot). `ExecuteRead` itself runs `BEGIN`, `GetSessionAuthority`, `GetSessionRoles`, and `COMMIT` (2 SQL queries, 4 pgx-traced statements).

#### `loadDraftItems` alone (for `D` editable drafts holding `L` total draft lines)

| Scenario | Before | After | Delta |
|---|---:|---:|---:|
| `D == 0` (no editable drafts) | 0 | 0 | 0 |
| `D >= 1`, `L == 0` (all editable drafts empty) | 2 | 1 | **−1** |
| `D >= 1`, `L >= 1`, no active required groups | 2 | 3 | **+1** |
| `D >= 1`, `L >= 1`, ≥ 1 active required group | 2 | 4 | **+2** |

#### Single Service Session read (`GetServiceSession`, domain `SELECT` queries excluding auth + `BEGIN`/`COMMIT`)

| Session shape | Before | After | Delta |
|---|---:|---:|---:|
| Fresh takeaway (empty draft, no checks/orders) | 9 | 8 | **−1** |
| Drafting session (`L` lines, no checks/orders, no active required groups) | 9 + estimate* | 10 + estimate* | **+1** |
| Drafting session (`L` lines, no checks/orders, ≥ 1 active required group) | 9 + estimate* | 11 + estimate* | **+2** |
| Committed session (no editable draft) | 7 + checks/orders | 7 + checks/orders | **0** |

*\*`estimateDraft` runs only on single-session reads when `len(draft.Items) > 0` and is unchanged by this design.*

#### Batched Service Session list (`ListActiveSessions`, `N` active sessions, `L` total draft lines)

Measured on the full varied fixture in `TestListActiveSessionsQueryCountIsConstant` (every collection populated: tables, drafts, checks, allocations, modifiers, submitted items, discounts, adjustments, payments, refunds, orders, units, abandoned):

| Fixture | Before (SELECTs / pgx traced*) | After (SELECTs / pgx traced*) | Delta | Scaling in `N` and `L` |
|---|---:|---:|---:|---|
| Varied sessions, no active required group in drafts | 23 / 25 | 24 / 26 | **+1** | **O(1)** constant |
| Varied sessions, ≥ 1 active required group in drafts | 23 / 25 | 25 / 27 | **+2** | **O(1)** constant |

*\*pgx traced statements = SELECTs + `BEGIN` + `COMMIT` (what `openCountingDB` counts in `TestListActiveSessionsQueryCountIsConstant`).*

`TestListActiveSessionsQueryCountIsConstant` will add a drafting session with an active required Modifier Group to `seedVariedSessions` so the test exercises and pins the full +2 constant-query path across 1× vs 3× sessions.

## 4. Response shape and explicit meaning of `available`

Add `UnavailableReason` to `DraftItemResponse` in `apps/server/internal/sales/dto.go`:

```go
const (
	DraftItemUnavailableMenuItemRetired           = "MENU_ITEM_RETIRED"
	DraftItemUnavailableMenuItemUnavailable       = "MENU_ITEM_UNAVAILABLE"
	DraftItemUnavailableSizeRetired               = "SIZE_RETIRED"
	DraftItemUnavailableSizeUnavailable           = "SIZE_UNAVAILABLE"
	DraftItemUnavailableModifierGroupRetired      = "MODIFIER_GROUP_RETIRED"
	DraftItemUnavailableModifierGroupUnavailable  = "MODIFIER_GROUP_UNAVAILABLE"
	DraftItemUnavailableModifierOptionInvalid     = "MODIFIER_OPTION_INVALID"
	DraftItemUnavailableModifierOptionRetired     = "MODIFIER_OPTION_RETIRED"
	DraftItemUnavailableModifierOptionUnavailable = "MODIFIER_OPTION_UNAVAILABLE"
)

type DraftItemResponse struct {
	ID                      uuid.UUID                        `json:"id"`
	MenuItemID              uuid.UUID                        `json:"menu_item_id"`
	Name                    string                           `json:"name"`
	PriceVND                *int64                           `json:"price_vnd"`
	SizeID                  *uuid.UUID                       `json:"size_id"`
	SizeName                *string                          `json:"size_name"`
	Quantity                int32                            `json:"quantity"`
	Available               bool                             `json:"available"`
	UnavailableReason       *string                          `json:"unavailable_reason" enums:"MENU_ITEM_RETIRED,MENU_ITEM_UNAVAILABLE,SIZE_RETIRED,SIZE_UNAVAILABLE,MODIFIER_GROUP_RETIRED,MODIFIER_GROUP_UNAVAILABLE,MODIFIER_OPTION_INVALID,MODIFIER_OPTION_RETIRED,MODIFIER_OPTION_UNAVAILABLE" extensions:"x-nullable"`
	PreparationNote         *string                          `json:"preparation_note"`
	SelectedModifierOptions []SelectedModifierOptionResponse `json:"selected_modifier_options"`

	categoryID uuid.UUID
}
```

Two more facts let the POS word a choice it has to drop from a reopened line, because the sellable menu omits retired and switched-off choices alike:

- `SelectedModifierOptionResponse.temporarily_unavailable`: the option is switched off, and neither it nor its group is retired.
- `DraftItemResponse.size_temporarily_unavailable`: the same for the chosen Size.

Both come from flags the two draft queries already load.

### 4.1 Explicit meaning of `available`

- **Invariant:** `available` is `true` **if and only if** `unavailable_reason` is `null`.
- **`available: true` (`unavailable_reason: null`):** No live catalog dependency of this draft line currently blocks it — its Menu Item is active and available (ignoring Category retirement per ADR-096), its chosen Size (if any) is active and available, every effective required Modifier Group is active and has at least `min_selections` orderable options, and every currently selected Modifier Option belongs to an effective group and is active and available.
- **What `available: true` does NOT mean:** It does **not** mean the draft line is complete for Commit. An incomplete draft line (no Size chosen yet on a sized item, or fewer selected options than a required group's `min_selections`) stays `available: true` and `unavailable_reason: null`, because staff can still finish configuring it before Commit.
- **`available: false` (`unavailable_reason != null`):** At least one live catalog rule on the line is broken, `unavailable_reason` names the highest-precedence cause, and Commit will refuse the draft until resolved.

### 4.2 Translation from `orderability.Reason` to Sales wire codes

Per ADR-096, `internal/orderability.Reason` never leaks directly onto the wire. `sales` owns an explicit `draftLineUnavailableReason(orderability.Reason) (*string, error)` translator in `projection.go`:

| `orderability.Reason` | `unavailable_reason` |
|---|---|
| `orderability.OK` | `nil` (`null`) |
| `orderability.ReasonItemRetired` | `"MENU_ITEM_RETIRED"` |
| `orderability.ReasonItemUnavailable` | `"MENU_ITEM_UNAVAILABLE"` |
| `orderability.ReasonSizeRetired` | `"SIZE_RETIRED"` |
| `orderability.ReasonSizeUnavailable` | `"SIZE_UNAVAILABLE"` |
| `orderability.ReasonGroupRetired` | `"MODIFIER_GROUP_RETIRED"` |
| `orderability.ReasonGroupUnsatisfiable` | `"MODIFIER_GROUP_UNAVAILABLE"` |
| `orderability.ReasonOptionNotOffered` | `"MODIFIER_OPTION_INVALID"` |
| `orderability.ReasonOptionRetired` | `"MODIFIER_OPTION_RETIRED"` |
| `orderability.ReasonOptionUnavailable` | `"MODIFIER_OPTION_UNAVAILABLE"` |
| any other reason | unmapped internal error (500) — fails loud if `CheckDraftLine` ever grows an unhandled reason |

`unavailable_reason` is always present in JSON (no `omitempty`), matching `price_vnd`, `size_id`, `size_name`, and `preparation_note` on `DraftItemResponse`. With `enums:` and `extensions:"x-nullable"`, Orval generates a typed union `SalesDraftItemResponseUnavailableReason | null`.

## 5. `AddDraftItem` and temporarily unavailable required groups

### 5.1 New error sentinels and HTTP codes (`apps/server/internal/sales/errors.go`)

Following Sales' existing entity-prefixed error code style (`MENU_ITEM_RETIRED`/`MENU_ITEM_UNAVAILABLE`, `SIZE_RETIRED`/`SIZE_UNAVAILABLE`, `MODIFIER_OPTION_RETIRED`/`MODIFIER_OPTION_UNAVAILABLE`):

| Sentinel | HTTP Status | Code | Client Message (sentinel text) |
|---|---:|---|---|
| `ErrModifierGroupRetired` | `409` | `MODIFIER_GROUP_RETIRED` | `"a required modifier group is retired"` |
| `ErrModifierGroupUnavailable` | `409` | `MODIFIER_GROUP_UNAVAILABLE` | `"a required modifier group has no valid available selection"` |

Both use `sentinelMessage(...)` in `httpErrors`, so wrapped item names stay in server logs and never leak internal detail.

### 5.2 Decision for a required group whose options are all temporarily unavailable

**Decision: `AddDraftItem` refuses it with `409 MODIFIER_GROUP_UNAVAILABLE`, and existing draft lines mark it `available: false`, `unavailable_reason: "MODIFIER_GROUP_UNAVAILABLE"`.**

**Reason (consistent with how `available` is treated today):**
1. **`CONTEXT.md` (Availability):** *"The temporary eligibility of a Menu Item, Size, or Modifier Option for new work; an item is not sellable while any required Modifier Group has no valid available selection."*
2. **Existing `AddDraftItem` rule:** Today `AddDraftItem` already refuses temporary unavailability (`!available`) for the Menu Item (`409 MENU_ITEM_UNAVAILABLE`), for a chosen Size (`409 SIZE_UNAVAILABLE`), and for a chosen Modifier Option (`409 MODIFIER_OPTION_UNAVAILABLE`), even though temporary unavailability might be toggled back before Commit. Refusing `ReasonGroupUnsatisfiable` on `AddDraftItem` treats required-group unavailability identically to item, size, and option unavailability.
3. **Staff menu alignment:** `catalog/projection_sellable.go` already hides items where `orderability.Check` returns `ReasonGroupUnsatisfiable` (including when all options of a required group are temporarily unavailable, or fewer than `min_selections` options are orderable). A fresh POS screen cannot select such an item; this 409 only catches stale screens, exactly like `MENU_ITEM_UNAVAILABLE`.
4. **Unfinished selections stay allowed:** Checking `orderability.CheckGroups(groups, optionsByGroup)` inspects only whether the item's effective required groups *can* be satisfied — never whether the request's `ModifierOptionIDs` satisfies `min_selections..max_selections`. Sending `ModifierOptionIDs: &[]uuid.UUID{}` (or `nil` with no defaults) for an item whose required group is active and has ≥ `min_selections` orderable options continues to succeed (`TestAddAcceptsIncompleteConfiguration` and `commit_integration_test.go`'s `"unsatisfied required group"` case stay green).

### 5.3 Execution order and locking in `AddDraftItem`

In `AddDraftItemHandler.Handle`:
1. `lockEditableDraft` (`FOR NO KEY UPDATE OF d, s`)
2. `requireSellableMenuItem` (`FOR UPDATE` on `menu_items`) -> `MENU_ITEM_NOT_FOUND`, `MENU_ITEM_RETIRED`, `MENU_ITEM_UNAVAILABLE`
3. If `cmd.SizeID != nil`: `requireSizeForItem` (`FOR UPDATE` on `menu_item_sizes`) -> `SIZE_NOT_FOUND`, `SIZE_RETIRED`, `SIZE_UNAVAILABLE`
4. Load effective groups once via `q.ListEffectiveModifierGroupsForCommit(ctx, []uuid.UUID{item.ID})` (replacing `ListEffectiveModifierGroupIDs` — same 1 query, no lock churn per ADR-015; Commit remains the `FOR SHARE` authoritative lock at settlement/commit time).
5. `requireOrderableModifierGroups(ctx, q, item.Name, effGroups)`:
   - Convert to `[]orderability.Group`.
   - Collect active required group IDs (`!g.Retired && g.MinSelections > 0`).
   - Only if non-empty, call `q.ListModifierOptionsByGroupIDs(ctx, activeRequiredGroupIDs)` (0 extra queries for items with no active required groups; 1 indexed query otherwise).
   - Call `orderability.CheckDraftGroups(groups, optionsByGroup)`:
     - `ReasonGroupRetired` -> `ErrModifierGroupRetired` (`409 MODIFIER_GROUP_RETIRED`)
     - `ReasonGroupUnsatisfiable` -> `ErrModifierGroupUnavailable` (`409 MODIFIER_GROUP_UNAVAILABLE`)
6. Resolve defaults (if `cmd.ModifierOptionIDs == nil`) and run `validateModifierOptionsForGroups(ctx, q, effGroupIDs, optionIDs)` using the already-loaded `effGroupIDs` -> `MODIFIER_OPTION_NOT_FOUND`, `MODIFIER_OPTION_RETIRED`, `MODIFIER_OPTION_UNAVAILABLE`.
7. Normalize note and `upsertDraftItem` (so a stale screen cannot increment an existing line's quantity via `AddDraftItem` either).

The add path keeps the order Item → Size → Required Groups → Selected Options. It differs from `CheckDraftLine`, where a retired required group outranks an unavailable item and the Size: an add that is refused leaves no line behind for staff to remove.

## 6. Adjacent flows verified

### 6.1 Retired Category (ADR-096 owner decision)
- `loadDraftItems` does **not** join `menu_categories` and passes `CategoryRetired: false` to `orderability.CheckDraftLine`.
- `AddDraftItem` and `addGuestRoundItem` do **not** read `menu_categories.retired_at`.
- `Commit` continues to omit Category retirement (`TestCommitAcceptsItemInRetiredCategory`).
- Result: items of a retired Category get **no warning and no new blocking** on open drafts, draft edits, `AddDraftItem`, Commit, or guest round acceptance. Menus and new guest submits continue to refuse them.

### 6.2 Draft edits
- **`RemoveDraftItem` (`DELETE /draft/items/{item_id}`)** and **`ClearOrderDraft` (`POST /draft/clear`)**: No catalog checks; always succeed so staff can remove broken lines.
- **`SetDraftItemQuantity`**, **`SetDraftItemNote`**, **`SetDraftItemSize`**, **`SetDraftItemModifiers`**: Keep their existing shallow behaviour (ADR-096) and do not add required-group blocking. `SetDraftItemModifiers` still rejects any *chosen* option belonging to a retired group (`409 MODIFIER_OPTION_RETIRED`) via `validateModifierOptions` and keeps using `ListEffectiveModifierGroupIDs`. Every edit returns the reloaded `ServiceSessionResponse`, which carries live `available` and `unavailable_reason`.

### 6.3 Guest rounds waiting for staff acceptance
- **Staff inbox read (`GET /guest-orders/inbox`):** `internal/guestorder/staff_inbox.go` reads frozen `guest_order_requests` / `guest_order_request_items` snapshots and does not compute live catalog availability for any entity (not even retired/unavailable Menu Items). Extending the guest inbox projection with live catalog orderability belongs to `internal/guestorder` and is out of scope for #80.
- **Staff acceptance (`POST /guest-orders/{id}/confirm` -> `guestsales.RoundAcceptor` -> `sales.Slices.AcceptGuestOrderRound` -> `addGuestRoundItem` + `commitOrderDraftCore`):**
  - Update `addGuestRoundItem` in `apps/server/internal/sales/guest_round.go` to load effective groups with `ListEffectiveModifierGroupsForCommit` and call the same `requireOrderableModifierGroups` helper before `validateModifierOptionsForGroups`.
  - Why: when a required group is retired while a guest round sits pending, the guest's item already carries a selected option from that group. Without this step, `validateModifierOptions` would report `409 MODIFIER_OPTION_RETIRED` ("Tùy chọn topping này đã ngừng phục vụ.") rather than `409 MODIFIER_GROUP_RETIRED` ("Nhóm tùy chọn bắt buộc của món này đã ngừng bán."). With it, `AcceptGuestOrderRound` returns `ErrModifierGroupRetired` / `ErrModifierGroupUnavailable` consistently with `AddDraftItem`.
  - `guestsales/round_acceptor.go` already forwards unmapped Sales errors through `sales.MapHTTPError(err)`, so `409 MODIFIER_GROUP_RETIRED` and `409 MODIFIER_GROUP_UNAVAILABLE` reach the client automatically.
  - `PendingOrderCard` (`apps/web/src/features/guest-orders/components/pending-order-card.tsx`) calls `guestOrderErrorMessage(err)` -> falls back to `messageForError(err)` -> displays the Vietnamese message inline in the card's alert banner, where staff can remove the offending item (`Xóa`) or reject the round (`Từ chối`).
  - Category retirement is still not checked in `addGuestRoundItem` or `commitOrderDraftCore`, preserving ADR-096 for pending guest rounds.

### 6.4 Realtime refresh
**Yes — an open POS screen already refetches the session when a Modifier Group is retired.** Verified end-to-end:
1. `catalog.RetireModifierGroupHandler.Handle` (`apps/server/internal/catalog/retirement.go`) executes through `catalog.ExecuteMutation` on `catalogSlices.Runner`.
2. `wireChanges` (`apps/server/cmd/api/main.go`) binds `catalogSlices.Runner.SetChanges(hub, changes.TopicCatalog)`, so retiring any Modifier Group (or Option, Size, Item, or changing availability/assignments) publishes `changes.TopicCatalog` on commit (pinned by `cmd/api/changes_integration_test.go`).
3. On the web client, `change-topics.ts` maps `catalog: [SELLABLE_MENU, AVAILABILITY, SESSIONS]`, where `SESSIONS = /^\/sales\/service-sessions(\/[^/]+)?$/` (pinned by `change-topics.test.ts`). Receiving `catalog` immediately invalidates both `/catalog/menu/sellable` and the open `/sales/service-sessions/{id}` and `/sales/service-sessions` queries.
4. **One client gap to close:** Add `"MODIFIER_GROUP_RETIRED"` and `"MODIFIER_GROUP_UNAVAILABLE"` to `MENU_STALE_CODES` in `apps/web/src/lib/menu-staleness.ts`. If change signals are temporarily disconnected and a stale terminal hits `AddDraftItem`, `queryClient.mutationCache.onError` already invalidates the Session via `staleSessionId` (matches `postSalesServiceSessionsIdDraftItems` on any 409) and will now also invalidate `/catalog/menu/sellable` immediately.

## 7. Web POS presentation and exact Vietnamese texts

### 7.1 Where it appears
`DraftItemRow` (`apps/web/src/features/pos/components/draft-item-row.tsx`) is the sole component rendering draft lines across the entire web POS — mounted by both:
- `DraftPanel` (`apps/web/src/features/pos/components/draft-panel.tsx`) — Takeaway draft
- `DineInPanel` (`apps/web/src/features/pos/components/dine-in-panel.tsx`) — Dine-in `"Lượt đang gọi"`

### 7.2 Pure status helper (`apps/web/src/features/pos/lib/draft-item-status.ts`)

Map `(available, unavailable_reason)` to a structured status object:
```ts
export interface DraftItemWarning {
  badge: string;
  hint: string | null;
  tone: "destructive" | "warning";
  /** True when the item itself cannot be fixed by editing — staff must remove the line. */
  mustRemove: boolean;
}
```
Returns `null` when `available !== false` and `!unavailable_reason`. Otherwise:

| `unavailable_reason` | `badge` | `tone` | `mustRemove` | `hint` |
|---|---|---|---|---|
| `MODIFIER_GROUP_RETIRED` | `Nhóm tùy chọn ngừng bán` | `destructive` | `true` | `Nhóm tùy chọn bắt buộc đã ngừng bán. Xóa món khỏi đơn.` |
| `MODIFIER_GROUP_UNAVAILABLE` | `Hết tùy chọn bắt buộc` | `warning` | `false` | `Không đủ tùy chọn bắt buộc còn hàng. Xóa món hoặc chờ mở bán lại.` |
| `MENU_ITEM_RETIRED` | `Món đã ngừng bán` | `destructive` | `true` | `Món này đã ngừng bán. Xóa món khỏi đơn.` |
| `MENU_ITEM_UNAVAILABLE` | `Tạm hết hàng` | `warning` | `false` | `null` |
| `SIZE_RETIRED` | `Kích cỡ ngừng bán` | `destructive` | `false` | `Kích cỡ đã chọn đã ngừng bán. Chọn kích cỡ khác hoặc xóa món.` |
| `SIZE_UNAVAILABLE` | `Kích cỡ tạm hết` | `warning` | `false` | `Kích cỡ đã chọn đang tạm hết. Chọn kích cỡ khác hoặc xóa món.` |
| `MODIFIER_OPTION_RETIRED` | `Tùy chọn ngừng bán` | `destructive` | `false` | `Tùy chọn đã chọn đã ngừng bán. Chạm vào món để sửa hoặc xóa món.` |
| `MODIFIER_OPTION_UNAVAILABLE` | `Tùy chọn tạm hết` | `warning` | `false` | `Tùy chọn đã chọn đang tạm hết. Chạm vào món để sửa hoặc xóa món.` |
| `MODIFIER_OPTION_INVALID` | `Tùy chọn không còn áp dụng` | `destructive` | `false` | `Tùy chọn đã chọn không còn áp dụng cho món này. Chạm vào món để sửa hoặc xóa món.` |
| `null` / unknown (when `available === false`) | `Tạm hết hàng` | `warning` | `false` | `null` |

### 7.3 Behaviour inside `DraftItemRow`
1. **Badge:** Replaces the hardcoded `"Tạm hết hàng"` span. Uses destructive tokens (`bg-destructive-soft text-destructive border-destructive/30`) when `tone === "destructive"` and warning tokens (`bg-warning-soft text-warning border-warning/30`) when `tone === "warning"`.
2. **Inline action hint:** When `warning.hint` is non-null, render a compact `<p role="status">` line beneath the options/note in the matching tone (`text-destructive` or `text-warning`, `text-2xs font-medium`) so staff immediately see *why* and *what to do*.
3. **What staff can do (remove the line):**
   - When `warning.mustRemove` is `true` (`MODIFIER_GROUP_RETIRED` or `MENU_ITEM_RETIRED`):
     - The row cannot be edited because the sellable menu hides the item (`useDraftEditor.editDraftItem` finds no catalog item). Render the top info block as non-interactive (no `role="button"`, no `cursor-pointer`, no `onClick`), and disable the `+`/`-` stepper buttons so staff are not led into useless edits.
     - Style the delete button prominently in destructive soft fill with a visible `"Xóa món"` label alongside the `Trash2` icon (`min-h-[44px] px-3 bg-destructive-soft text-destructive border border-destructive/30 hover:bg-destructive/20`), keeping `aria-label="Xóa món"` and always enabled (unless `disabled` is true).
   - For all other warnings (temporary stockout or editable size/option problems), keep the existing edit tap, stepper, and icon delete button unchanged.
4. **Reopening a line in the picker** (`lib/draft-edit.ts`, used by the one draft editor behind both panels):
   - A stored Size or option the live sellable menu does not offer for the item is left out of the picker's selection, and a dropped Size is not replaced by the default one. Sending a retired or switched-off option back is refused, and the picker cannot show it to be unticked.
   - The picker names what it dropped, from the line's stored names: `“100% đường” không còn bán. Vui lòng chọn lại.` for a choice no longer sold, `“Kem phô mai” tạm hết. Vui lòng chọn lại.` for one only switched off.
   - Edits are diffed against what the line stores, so confirming sends the cleaned selection even when staff change nothing else. Required-group minimums still apply. A stored Size on an item no longer sold by Size is cleared.
   - A choice that disappears while the picker is open is still handled by `findLostSelection`.
   - A line whose item the sellable menu hides cannot be reopened.
5. **Checkout / Send-to-bar buttons:** Stay server-gated (unchanged). Commit remains the sole authority (so a temporary stockout that was just re-enabled on another terminal is never falsely blocked by a stale tab), and a Commit refusal returns to the draft with the Vietnamese toast and triggers both session and menu refetches.
6. **Open `ItemPickerDialog`:** Already renders `"Món này vừa hết hoặc ngừng bán."` and disables confirm when the item drops out of `/catalog/menu/sellable` via realtime invalidation; no change needed.

### 7.4 `ERROR_MESSAGES` (`apps/web/src/lib/error-messages.ts`)

| Code | Exact Vietnamese text |
|---|---|
| `MODIFIER_GROUP_RETIRED` (new) | `"Nhóm tùy chọn bắt buộc của món này đã ngừng bán."` |
| `MODIFIER_GROUP_UNAVAILABLE` (new) | `"Nhóm tùy chọn bắt buộc của món này hiện tạm hết."` |
| `COMMIT_MODIFIER_GROUP_RETIRED` (updated) | `"Một món trong đơn có nhóm tùy chọn bắt buộc đã ngừng bán. Vui lòng xóa món đó khỏi đơn."` |

Plain Vietnamese throughout; replaces the old `"nhóm topping"` wording on `COMMIT_MODIFIER_GROUP_RETIRED` because required groups include sugar/ice/milk choices, not only toppings.

## 8. Draft ADR-098

> ## ADR-098: Draft line orderability and required-group add guards come from `internal/orderability`
>
> * **Decision Date:** 2026-12-27
> * **Status:** Accepted. Amends ADR-096.
> * **Context:** ADR-096 left draft-line `available` computed in SQL (item and chosen Size only) and left `AddDraftItem` without Modifier Group checks. Retiring a required Modifier Group left open draft lines with no warning until Commit refused them with `COMMIT_MODIFIER_GROUP_RETIRED`, and allowed stale POS screens to add an uncommittable item (#80).
> * **Decision:**
> * `internal/orderability` exports `CheckGroups` and `CheckDraftLine` as pure, additive functions alongside `Check` and `Select`.
> * Service Session reads (single and batched list) load raw item, size, and selected-option flags in their existing queries, reuse ADR-012's batched `ListEffectiveModifierGroupsForCommit`, and run one conditional batched `ListModifierOptionsByGroupIDs` query when any active required group is present. `loadDraftItems` evaluates `CheckDraftLine` in Go, sets `available = (reason == OK)`, and translates `reason` into Sales' own stable `unavailable_reason` wire codes (never exposing `orderability.Reason` directly). Query count stays O(1) across sessions and lines, and the SQL `available` copies are removed.
> * `AddDraftItem` and `AcceptGuestOrderRound` check effective required groups through `CheckGroups` and refuse retired required groups with `409 MODIFIER_GROUP_RETIRED` and unsatisfiable active required groups (fewer orderable options than `min_selections`) with `409 MODIFIER_GROUP_UNAVAILABLE`, consistent with `CONTEXT.md`'s Availability rule and existing `*_UNAVAILABLE` add refusals. Unfinished selections stay allowed; draft edits (`quantity`, `size`, `note`, `modifiers`) keep their shallow checks; items of a retired Category keep ADR-096's no-blocking rule.
> * **Rejected:**
>   * *Extending SQL `available` with a third copy of the group algebra:* duplicates ADR-012's SQL and still cannot distinguish retirement from temporary unavailability.
>   * *Allowing `AddDraftItem` when all options of a required group are temporarily unavailable:* contradicts `CONTEXT.md` (an item is not sellable when a required group has no valid available selection) and disagrees with how `AddDraftItem` already refuses `MENU_ITEM_UNAVAILABLE`, `SIZE_UNAVAILABLE`, and `MODIFIER_OPTION_UNAVAILABLE`.
>   * *Exposing `orderability.Reason` directly in JSON:* breaks ADR-096's boundary between the leaf module and slice contracts.
> * **Consequences:** Single and list Session reads add +1 query when drafts hold items (+2 when any active required group is present) and −1 when drafts are empty, independent of session or line count. The POS warns staff immediately on realtime `catalog` refresh with the exact reason and a prominent remove action.

Also update ADR-096's Status in `spec/decisions.md` to `Accepted. Amended by ADR-098.`

## 9. Testing and affected packages

| Layer | Package / Test File | Direct or Indirect | Why affected |
|---|---|---|---|
| Go unit | `internal/orderability` (`orderability_test.go`, `draft_test.go`) | Direct | New `CheckGroups` and `CheckDraftLine` table tests; existing `TestCheck` / `TestSelect` stay green |
| Go unit | `internal/sales` (`dto_test.go`, `errors_test.go`, `draft_orderability_test.go`, `commit_test.go`, `session_lock_mode_test.go`) | Direct + Indirect | New `unavailable_reason` JSON & translator tests, new HTTP error codes, SQL lock guard over `sales.sql`, unchanged `commit_test.go` |
| Go integration | `internal/sales` (`projection_integration_test.go`, `list_sessions_batch_integration_test.go`, `draft_add_integration_test.go`, `guest_round_integration_test.go`, `catalog_resolution_integration_test.go`, `commit_integration_test.go`, etc.) | Direct + Indirect | Live `unavailable_reason` cases, constant O(1) query count with required group, `AddDraftItem` & `AcceptGuestOrderRound` 409s, retired-Category non-regression |
| Go unit | `internal/guestsales` (`round_acceptor_test.go`) | Indirect | Forwards new Sales 409s via `sales.MapHTTPError` |
| Go integration | `internal/guestorder` (`staff_integration_test.go`, `guest_integration_test.go`) | Indirect | Uses `ListEffectiveModifierGroupsForCommit` and `AcceptGuestOrderRound` |
| Go unit + int | `internal/catalog` | Indirect | Imports `internal/orderability` |
| Go integration | `internal/preparation`, `internal/inventory`, `internal/reports`, `internal/shift` | Indirect | Fixtures call `sales.NewAddDraftItemHandler` |
| Go integration | `cmd/api` (`changes_integration_test.go`) | Indirect | Pins `TopicCatalog` realtime signal |
| Web unit | `src/lib/menu-staleness.test.ts` | **Indirect break** | Asserts `MENU_STALE_CODES.size === 13` (becomes `15`) |
| Web unit | `src/lib/error-messages.test.ts` | Direct | New error code texts and updated `COMMIT_MODIFIER_GROUP_RETIRED` |
| Web unit | `src/features/pos/lib/draft-item-status.test.ts` | Direct | Maps every `unavailable_reason` to Vietnamese badge/hint/tone/`mustRemove` |
| Web unit | `src/features/pos/components/draft-panel.test.tsx`, `dine-in-panel.test.tsx` | Direct | Renders retired-group warning, hint, non-editable row, and prominent remove button |
| Web unit + build | `src/features/pos/components/pos-view.test.tsx`, `src/features/pos/api/use-checkout.test.ts`, `src/features/guest-orders/lib/inbox-helpers.test.ts`, `src/features/realtime/lib/change-topics.test.ts`, `bun run build` | Indirect | Generated `SalesDraftItemResponse` type, error fallback, realtime topic mapping |
