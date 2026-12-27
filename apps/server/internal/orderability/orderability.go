// Package orderability decides whether a Menu Item can be ordered, and
// validates and prices one selection. Callers load and lock the facts.
package orderability

import (
	"sort"

	"github.com/google/uuid"
)

// Reason identifies why an item cannot be ordered or why a selection was refused.
type Reason string

const (
	// OK means the item can be ordered. It is the zero value.
	OK Reason = ""

	// Whole-item reasons returned by Check (and item-level checks in Select).
	ReasonCategoryRetired    Reason = "CATEGORY_RETIRED"
	ReasonItemRetired        Reason = "ITEM_RETIRED"
	ReasonPricingInvalid     Reason = "PRICING_INVALID" // neither or both pricing forms
	ReasonItemUnavailable    Reason = "ITEM_UNAVAILABLE"
	ReasonNoSizeAvailable    Reason = "NO_SIZE_AVAILABLE"
	ReasonGroupRetired       Reason = "GROUP_RETIRED"       // a required one
	ReasonGroupUnsatisfiable Reason = "GROUP_UNSATISFIABLE" // too few orderable options

	// Selection reasons returned by Select.
	ReasonSizeNotAccepted   Reason = "SIZE_NOT_ACCEPTED" // item has a direct price
	ReasonSizeRequired      Reason = "SIZE_REQUIRED"
	ReasonSizeInvalid       Reason = "SIZE_INVALID" // unknown or another item's
	ReasonSizeRetired       Reason = "SIZE_RETIRED"
	ReasonSizeUnavailable   Reason = "SIZE_UNAVAILABLE"
	ReasonOptionUnknown     Reason = "OPTION_UNKNOWN"
	ReasonOptionDuplicate   Reason = "OPTION_DUPLICATE"
	ReasonOptionNotOffered  Reason = "OPTION_NOT_OFFERED"
	ReasonOptionRetired     Reason = "OPTION_RETIRED"
	ReasonOptionUnavailable Reason = "OPTION_UNAVAILABLE"
	ReasonGroupCount        Reason = "GROUP_COUNT" // outside min..max
	ReasonPriceOutOfRange   Reason = "PRICE_OUT_OF_RANGE"
)

// Item holds the catalog facts for one Menu Item.
// PriceVND is nil exactly when the item is priced through its Sizes.
type Item struct {
	ID              uuid.UUID
	CategoryRetired bool
	Retired         bool
	Available       bool
	PriceVND        *int64
}

// Size holds the catalog facts for one Menu Item Size.
type Size struct {
	ID, ItemID uuid.UUID
	PriceVND   int64
	Available  bool
	Retired    bool
}

// Group holds the catalog facts for one effective Modifier Group.
type Group struct {
	ID                           uuid.UUID
	MinSelections, MaxSelections int32
	Retired                      bool
}

// Option holds the catalog facts for one Modifier Option.
// Retired is true when the Option itself or its Group is retired.
type Option struct {
	ID, GroupID  uuid.UUID
	SurchargeVND int64
	Available    bool
	Retired      bool // the Option's own, or its Group's
}

// Orderable reports whether the size can currently be chosen.
func (s Size) Orderable() bool { return s.Available && !s.Retired }

// Orderable reports whether the option can currently be chosen.
func (o Option) Orderable() bool { return o.Available && !o.Retired }

// EffectiveGroupIDs computes the effective set of modifier groups as
// (inherited - excluded) + direct, deduplicated and sorted by ID.
func EffectiveGroupIDs(inherited, excluded, direct []uuid.UUID) []uuid.UUID {
	excludedSet := make(map[uuid.UUID]bool, len(excluded))
	for _, id := range excluded {
		excludedSet[id] = true
	}

	seen := make(map[uuid.UUID]bool, len(inherited)+len(direct))
	var result []uuid.UUID

	for _, id := range inherited {
		if excludedSet[id] {
			continue
		}
		if !seen[id] {
			seen[id] = true
			result = append(result, id)
		}
	}

	for _, id := range direct {
		if !seen[id] {
			seen[id] = true
			result = append(result, id)
		}
	}

	sort.Slice(result, func(i, j int) bool {
		return result[i].String() < result[j].String()
	})

	return result
}

// OrderableDefaults keeps the defaults that can be ordered, sorted; never nil.
func OrderableDefaults(defaults []uuid.UUID, options []Option) []uuid.UUID {
	orderable := make(map[uuid.UUID]bool, len(options))
	for _, opt := range options {
		if opt.Orderable() {
			orderable[opt.ID] = true
		}
	}

	out := make([]uuid.UUID, 0, len(defaults))
	for _, id := range defaults {
		if orderable[id] {
			out = append(out, id)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].String() < out[j].String()
	})
	return out
}

// Menu is everything the catalog offers for one item. Groups are its effective
// groups, retired ones included. Options is keyed by group and may hold other
// items' groups, so one map serves a whole menu.
type Menu struct {
	Item    Item
	Sizes   []Size
	Groups  []Group
	Options map[uuid.UUID][]Option
}

// CheckResult reports why an item cannot be ordered. When Reason is
// ReasonGroupRetired or ReasonGroupUnsatisfiable, GroupID names the first
// offending group in the caller's order.
type CheckResult struct {
	Reason  Reason
	GroupID uuid.UUID
}

// CheckGroups reports whether any effective Modifier Group prevents an item
// from being ordered: a retired required group (ReasonGroupRetired) or an
// active required group with fewer orderable options than MinSelections
// (ReasonGroupUnsatisfiable). Optional groups never block. Groups are checked
// in the caller's order.
func CheckGroups(groups []Group, options map[uuid.UUID][]Option) Reason {
	return checkGroups(groups, options).Reason
}

// checkGroups is the one walk behind CheckGroups and CheckDetail.
func checkGroups(groups []Group, options map[uuid.UUID][]Option) CheckResult {
	for _, g := range groups {
		if g.Retired {
			if g.MinSelections > 0 {
				return CheckResult{Reason: ReasonGroupRetired, GroupID: g.ID}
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
				return CheckResult{Reason: ReasonGroupUnsatisfiable, GroupID: g.ID}
			}
		}
	}

	return CheckResult{Reason: OK}
}

// CheckDetail reports why nothing about the item can be ordered, together
// with the offending Modifier Group ID when a group caused it.
func CheckDetail(m Menu) CheckResult {
	if m.Item.CategoryRetired {
		return CheckResult{Reason: ReasonCategoryRetired}
	}
	if m.Item.Retired {
		return CheckResult{Reason: ReasonItemRetired}
	}

	var activeSizes, orderableSizes int
	for _, s := range m.Sizes {
		if !s.Retired {
			activeSizes++
			if s.Available {
				orderableSizes++
			}
		}
	}

	hasDirect := m.Item.PriceVND != nil
	if (hasDirect && activeSizes > 0) || (!hasDirect && activeSizes == 0) {
		return CheckResult{Reason: ReasonPricingInvalid}
	}

	if !m.Item.Available {
		return CheckResult{Reason: ReasonItemUnavailable}
	}

	if !hasDirect && orderableSizes == 0 {
		return CheckResult{Reason: ReasonNoSizeAvailable}
	}

	return checkGroups(m.Groups, m.Options)
}

// Check reports why nothing about the item can be ordered, or OK.
func Check(m Menu) Reason {
	return CheckDetail(m).Reason
}
