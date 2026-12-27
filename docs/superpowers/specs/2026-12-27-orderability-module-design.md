# One module decides whether an item can be ordered: design

**Date:** 2026-12-27. **Issue:** #65. **Base:** 5cb8801 (#63 and #69 merged). **ADR:** 096 (draft in section 9), amends ADR-012.

## 1. Problem and goal

Catalog, guest ordering and Sales each interpret Availability, Retirement and Modifier Group rules by hand. #63 was one resulting disagreement. A pure leaf package, `apps/server/internal/orderability`, will own the rules. Callers keep loading, locks, presentation and error codes.

**Constraint:** HTTP statuses, codes, bodies and error message texts do not change. Section 7 lists the exceptions (one, unreachable).

## 2. Inventory

Paths are under `apps/server/internal`.

| # | Place | What it decides |
|---|---|---|
| 1 | `catalog/domain.go` `EffectiveGroupIDs` | (inherited − excluded) + direct, deduplicated |
| 2 | `catalog/domain.go` `IsSellable`, `ItemState` | Whether anything about the item can be sold |
| 3 | `catalog/projection_sellable.go` `item`, `availableSizes`, `modifierGroups`, `modifierGroup` | Staff menu: active and available filters, orderable defaults |
| 4 | `catalog/projection_availability.go` | Availability board: hides retired rows, shows flags. Presentation; it does not decide orderability |
| 5 | `guestorder/guest_reads.go` `loadGuestMenuCategories` | Guest menu: its own copy of 2 and 3 |
| 6 | `guestorder/guest_reads.go` `resolveEffectiveGroupIDs` | Copy of 1 |
| 7 | `guestorder/guest_writes.go` `validateItemsAgainstCatalog`, `resolveGuestItemBasePrice`, `resolveGuestItemModifiers` | Validates and prices a guest's selection |
| 8 | `sales/commit.go` `resolveBasePrice`, `validateSelections`, `validateGroupRules`, pricing loop in `BuildSnapshot` | Validates and prices a draft line |
| 9 | `sales/commit.go` `assertCommitMenuItemsSellable` | Whole-draft pass: any retired item is reported before any unavailable one |
| 10 | `sales/draft_add.go` `requireSellableMenuItem`, `requireSizeForItem`; `sales/catalog_resolution.go` `validateModifierOptionsForGroups` | Draft edits and guest acceptance: each chosen entity is currently choosable. Completeness is not checked |
| 11 | `sql/queries/sales.sql` `ListEffectiveModifierGroupIDs`, `ListEffectiveModifierGroupsForCommit` | 1 in SQL (ADR-012). Guest submit already uses the second |
| 12 | `sales.sql` `ListDefaultModifierOptionIDs` | Orderable defaults in SQL |
| 13 | `sales.sql` `ListDraftItems`, `ListDraftItemsByDraftIDs` | Draft line `available`: item and Size only |

## 3. Truth table

"Refuse" means the item is absent, marked unavailable, or rejected. Expected behaviour comes from `CONTEXT.md` (Availability, Retirement, Modifier Group, Size) and `docs/domain-rationale/02`.

| Case | Staff menu | Guest menu | Guest submit | Draft add | Commit | Right |
|---|---|---|---|---|---|---|
| Item retired | refuse (absent) | refuse (absent) | refuse | refuse | refuse | refuse |
| Item unavailable | refuse (absent) | refuse (shown sold out) | refuse | refuse | refuse | refuse; the two menus present it differently on purpose |
| **Category retired** | refuse | refuse | refuse | **accept** | **accept** | **Undecided**, see 8.3 |
| Sized, every Size retired | absent | absent | refuse | accept without Size | refuse | refuse; a draft may be incomplete |
| Sized, no Size available | absent | shown sold out | refuse | accept without Size | refuse | refuse |
| Direct price plus only unavailable Sizes | **offer** | **absent** | accept direct price | accept | accept direct price | Invalid data. Catalog commands cannot create it (`structure.go` add size, `item_create.go`). The module refuses it in menus |
| Required group retired | refuse (since #63) | refuse | refuse | accept | refuse | refuse; draft gap in 8.2 |
| Optional group retired | group skipped | skipped | skipped | skipped | skipped | skipped |
| Required group with fewer orderable options than its minimum | refuse | refuse | refuse | accept | refuse | refuse |
| Chosen option retired and unavailable | n/a | n/a | refuse (one code) | "retired" | "retired" | Retirement reported first |
| Chosen option outside the effective groups | n/a | n/a | refuse | refuse (not found) | refuse | refuse |
| Count outside min..max | n/a | n/a | refuse | accept | refuse | refuse at Commit |
| Same option twice | n/a | n/a | refuse (request shape) | refuse | unrepresentable (primary key) | refuse |
| Size on a directly priced item | n/a | n/a | refuse | accept if the Size is the item's own | refuse | refuse |

Two rows are real disagreements between the callers: the retired Category, and the unreachable mixed pricing. Everything else is agreement written three times.

## 4. Interface

Imports: standard library and `google/uuid` only. No `context`, `database/sql` or `sqlc`.

```go
// Package orderability decides whether a Menu Item can be ordered, and
// validates and prices one selection. Callers load and lock the facts.
package orderability

type Reason string

const (
    // The item as a whole. OK is the zero value.
    OK                       Reason = ""
    ReasonCategoryRetired    Reason = "CATEGORY_RETIRED"
    ReasonItemRetired        Reason = "ITEM_RETIRED"
    ReasonPricingInvalid     Reason = "PRICING_INVALID"     // neither or both pricing forms
    ReasonItemUnavailable    Reason = "ITEM_UNAVAILABLE"
    ReasonNoSizeAvailable    Reason = "NO_SIZE_AVAILABLE"
    ReasonGroupRetired       Reason = "GROUP_RETIRED"       // a required one
    ReasonGroupUnsatisfiable Reason = "GROUP_UNSATISFIABLE" // too few orderable options

    // One selection.
    ReasonSizeNotAccepted   Reason = "SIZE_NOT_ACCEPTED" // item has a direct price
    ReasonSizeRequired      Reason = "SIZE_REQUIRED"
    ReasonSizeInvalid       Reason = "SIZE_INVALID"      // unknown or another item's
    ReasonSizeRetired       Reason = "SIZE_RETIRED"
    ReasonSizeUnavailable   Reason = "SIZE_UNAVAILABLE"
    ReasonOptionUnknown     Reason = "OPTION_UNKNOWN"
    ReasonOptionDuplicate   Reason = "OPTION_DUPLICATE"
    ReasonOptionNotOffered  Reason = "OPTION_NOT_OFFERED"
    ReasonOptionRetired     Reason = "OPTION_RETIRED"
    ReasonOptionUnavailable Reason = "OPTION_UNAVAILABLE"
    ReasonGroupCount        Reason = "GROUP_COUNT"       // outside min..max
    ReasonPriceOutOfRange   Reason = "PRICE_OUT_OF_RANGE"
)

// Item's PriceVND is nil exactly when it is priced through its Sizes.
type Item struct {
    ID              uuid.UUID
    CategoryRetired bool
    Retired         bool
    Available       bool
    PriceVND        *int64
}

type Size struct {
    ID, ItemID uuid.UUID
    PriceVND   int64
    Available  bool
    Retired    bool
}

type Group struct {
    ID                           uuid.UUID
    MinSelections, MaxSelections int32
    Retired                      bool
}

type Option struct {
    ID, GroupID  uuid.UUID
    SurchargeVND int64
    Available    bool
    Retired      bool // the Option's own, or its Group's
}

func (s Size) Orderable() bool   // Available && !Retired
func (o Option) Orderable() bool // Available && !Retired

func EffectiveGroupIDs(inherited, excluded, direct []uuid.UUID) []uuid.UUID

// OrderableDefaults keeps the defaults that can be ordered, sorted; never nil.
func OrderableDefaults(defaults []uuid.UUID, options []Option) []uuid.UUID

// Menu is everything the catalog offers for one item. Groups are its effective
// groups, retired ones included. Options is keyed by group and may hold other
// items' groups, so one map serves a whole menu.
type Menu struct {
    Item    Item
    Sizes   []Size
    Groups  []Group
    Options map[uuid.UUID][]Option
}

// Check reports why nothing about the item can be ordered, or OK.
func Check(m Menu) Reason

// Selection is one configured item. Size is the row SizeID names, nil if none
// was found. Options are the rows OptionIDs name, in the caller's order.
type Selection struct {
    SizeID    *uuid.UUID
    Size      *Size
    OptionIDs []uuid.UUID
    Options   []Option
}

// Refusal says which rule a selection broke. OptionID, GroupID and Selected
// are set when the rule concerns an option or a group.
type Refusal struct {
    Reason   Reason
    OptionID uuid.UUID
    GroupID  uuid.UUID
    Selected int32
}

// Select validates a selection against the item and its effective groups and
// returns the Menu Price of one unit. The Refusal is nil when it is valid.
func Select(item Item, groups []Group, sel Selection) (unitPriceVND int64, refusal *Refusal)
```

`Select` returns a concrete `*Refusal`, not `error`, so every caller has to translate it into its own error and no internal reason can leak to HTTP. Names stay with the callers, which already hold the rows.

**Rule order (observable through the error returned):**

- `Check`: category retired, item retired, pricing invalid, item unavailable, no Size available, then groups in the given order. Pricing precedes availability because the guest menu omits a mispriced item but lists an unavailable one. "Both forms" means a direct price plus any non-retired Size. "Neither" means no direct price and no non-retired Size.
- `Select`: category retired, item retired, item unavailable; Size (not accepted, required, invalid, retired, unavailable); option unknown; then per option in the given order: duplicate, not offered, retired, unavailable; then per group in the given order: required and retired, skip if retired, count; then the price sum with an overflow guard.

`Select` does not repeat `Check`'s pricing-form test: with a direct price the caller does not load Sizes. It treats an option as retired if its own flag or its effective Group's flag says so.

Quantity, line totals, round totals, notes and request-shape limits are not catalog facts and stay with the callers.

## 5. Callers

- **Staff menu** (`projection_sellable.go`): builds `Menu` from the snapshot and keeps an item when `Check` is `OK`. `catalog.EffectiveGroupIDs`, `IsSellable`, `ItemState` and `EffectiveGroup` are deleted, not aliased. The projection still filters what it displays, through `Orderable()` and `OrderableDefaults`.
- **Availability board**: only its call to `EffectiveGroupIDs` moves.
- **Guest menu** (`guest_reads.go`): omits the item on category retired, item retired or pricing invalid; otherwise lists it with `Available = (reason == OK)`. `resolveEffectiveGroupIDs` is deleted. It keeps showing unavailable Sizes and options with their flags.
- **Guest submit** (`guest_writes.go`): loads the item, category, Size and option rows, calls `Select`, and translates the refusal. `resolveGuestItemBasePrice` and `resolveGuestItemModifiers` are deleted. It keeps `ListEffectiveModifierGroupsForCommit`, `addWholeVND` and `multiplyWholeVND` (line and round totals), and still takes no Catalog locks.
- **Commit** (`commit.go`): section 6.

Guest messages reach the phone (`INVALID_SELECTION` and `ITEM_UNAVAILABLE` send the error's own text), so the translation reproduces them exactly:

| Reason | Sentinel | Text after the sentinel |
|---|---|---|
| category retired, item retired, item unavailable | `ErrItemUnavailable` | `<item>` |
| size not accepted | `ErrInvalidSelection` | `<item> does not accept a size` |
| size required | `ErrInvalidSelection` | `<item> requires a size` |
| size invalid, row missing | `ErrInvalidSelection` | `size not found for <item>` |
| size invalid, another item's | `ErrInvalidSelection` | `size does not belong to <item>` |
| size retired, size unavailable | `ErrItemUnavailable` | `size <size> for <item>` |
| option unknown | `ErrInvalidSelection` | `unknown modifier option on <item>` |
| option not offered | `ErrInvalidSelection` | `modifier option <option> not offered for <item>` |
| option retired, option unavailable | `ErrItemUnavailable` | `modifier option <option> on <item>` |
| group retired | `ErrItemUnavailable` | `required modifier group <group> retired on <item>` |
| group count | `ErrInvalidSelection` | `modifier group <group> requires <min>..<max> selections on <item> (got <n>)` |
| price out of range | `ErrInvalidSelection` | `currency sum overflow` |

A duplicate is still refused earlier by `validateSubmitGuestOrderShape`.

## 6. Does Commit move?

**Yes for the pure validation and unit price; no for everything else.**

`BuildSnapshot` keeps its signature. Its three private validators and its pricing loop are replaced by one `Select` call and a translation to the existing `ErrCommit*` sentinels. Staying in Sales unchanged: both SQL group resolutions, `FOR UPDATE`/`FOR SHARE` locks and their order (ADR-015), the whole-draft item pass (row 9), `LineTotal`, `AddCharge`, and all error codes.

Reasons:

1. Commit is where money is fixed. A rule changed in menus and guest submit but not in Commit is exactly the #63 failure.
2. ADR-012 rejected importing another slice. A leaf is not a slice; ADR-092 set that precedent with `internal/discount`.
3. ADR-012's SQL loads only the needed rows, under lock, in one query per draft. Moving the group algebra to Go would add queries on the busiest path and gain nothing. `TestSalesResolutionMatchesCatalog` keeps pinning the SQL, now to `orderability.EffectiveGroupIDs`.
4. `sales/commit_test.go` covers `BuildSnapshot` and must pass unedited, which proves the move.

Commit's item flags are checked before `BuildSnapshot`, across the whole draft, so it passes `Available: true` to `Select` with a comment saying so. It does not load Category retirement (8.3).

**Draft-edit checks (row 10) stay.** They answer a different question ("may this be put on a draft?"), interleave with row locks, name the offending id, and have their own codes.

**#64 overlap.** That design edits `commitOrderDraftCore` and Check charge code. This one touches only `BuildSnapshot` and its validators, plus an import. The conflict surface is the import block.

## 7. Behaviour exceptions

One, unreachable through any Catalog command: an item with both a direct price and only unavailable, non-retired Sizes disappears from the staff menu, as it already does from the guest menu.

## 8. Gaps assessed

### 8.1 Draft line whose required group was retired shows no warning

Deferred. Row 13 computes `available` in SQL. Extending that would add a fourth copy of the group rule in SQL; doing it in Go adds queries to every Service Session read, including the batched session list. It would also change a response value, and the row's badge says "Tạm hết hàng" (temporarily out), which is wrong for a retired group. A follow-up should return a reason computed by this module. Commit still refuses, and nothing is charged.

### 8.2 `AddDraftItem` does not check Modifier Groups

Deferred. Drafts may be incomplete by rule (`docs/domain-rationale/02`; `TestAddAcceptsIncompleteConfiguration`). Refusing only the impossible case needs a new 409 on that route, so it belongs with 8.1. The staff menu already hides such an item, so this needs a stale screen.

### 8.3 Retired Category on an existing draft line (decided)

Commit and staff acceptance of a guest round accept an active item whose Category was retired after it was added.

**Owner decision (2026-12-27):** keep today's behaviour. When a Category is retired, items already on open drafts and pending guest rounds may still go through; menus and new guest submits keep refusing them. No code change is needed; `TestCommitAcceptsItemInRetiredCategory` pins Commit's behaviour.

## 9. Draft ADR-096

> ## ADR-096: One pure leaf decides whether an item can be ordered
>
> * **Decision Date:** 2026-12-27
> * **Status:** Accepted. Amends ADR-012.
> * **Context:** Catalog, guest ordering and Sales each interpreted Availability, Retirement and Modifier Group rules. The copies drifted: the staff menu offered items whose required Modifier Group was retired while the guest menu hid them and Commit refused them (#63). ADR-012 avoided importing another slice by expressing group resolution in SQL, but the rules applied to the resolved groups were still written by hand in each slice.
> * **Decision:**
> * `internal/orderability` is a leaf importing only the standard library and `uuid`. It resolves effective groups, reports whether an item can be ordered and why not, and validates and prices one selection. It reads no database and takes no locks.
> * The staff menu, guest menu, guest submission and Commit use it. Each caller loads and locks its own facts and translates the module's reasons into its own error codes; reasons never appear in a response.
> * ADR-012 stands for loading: Sales resolves effective groups in its own SQL, under ADR-015's locks, and a test pins that SQL to `orderability.EffectiveGroupIDs`. What changes is that Commit's validation and unit price come from the leaf.
> * Draft edits keep their own shallower checks, because a draft may be incomplete.
> * **Retired Category rule (owner decision, 2026-12-27):** When a Category is retired, items already on open drafts and pending guest rounds may still go through (Commit and draft acceptance continue to accept them). Staff and guest menus and new guest submits keep refusing them.
> * **Rejected:**
>   * *Sales or guest ordering importing `internal/catalog`:* breaks slice isolation.
>   * *Moving Sales' group resolution to Go:* more queries on the Commit path for no gain.
>   * *Leaving Commit out:* keeps two copies of the rule that fixes money.
>   * *A module that loads its own facts:* callers need different locks and row sets.
> * **Consequences:** A rule change is made once and tested without a database. Two menus may still present the same refusal differently (absent, or shown as sold out). The SQL group resolution remains a second expression of one function, held by its test.

Also set ADR-012's Status to `Accepted. Amended by ADR-096`.

## 10. Testing

Table tests in `internal/orderability` cover every reason, the rule order, and the skip of retired optional groups, with no database. A guest translation unit test pins every message in section 5. Existing integration tests for both menus, guest submit and Commit pass unedited except where they name a deleted `catalog` symbol.
