package orderability

import (
	"math"

	"github.com/google/uuid"
)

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
func Select(item Item, groups []Group, sel Selection) (unitPriceVND int64, refusal *Refusal) {
	if item.CategoryRetired {
		return 0, &Refusal{Reason: ReasonCategoryRetired}
	}
	if item.Retired {
		return 0, &Refusal{Reason: ReasonItemRetired}
	}
	if !item.Available {
		return 0, &Refusal{Reason: ReasonItemUnavailable}
	}

	var unit int64
	if item.PriceVND != nil {
		if sel.SizeID != nil {
			return 0, &Refusal{Reason: ReasonSizeNotAccepted}
		}
		unit = *item.PriceVND
	} else {
		if sel.SizeID == nil {
			return 0, &Refusal{Reason: ReasonSizeRequired}
		}
		if sel.Size == nil || sel.Size.ItemID != item.ID {
			return 0, &Refusal{Reason: ReasonSizeInvalid}
		}
		if sel.Size.Retired {
			return 0, &Refusal{Reason: ReasonSizeRetired}
		}
		if !sel.Size.Available {
			return 0, &Refusal{Reason: ReasonSizeUnavailable}
		}
		unit = sel.Size.PriceVND
	}

	optByID := make(map[uuid.UUID]Option, len(sel.Options))
	for _, opt := range sel.Options {
		optByID[opt.ID] = opt
	}
	for _, id := range sel.OptionIDs {
		if _, ok := optByID[id]; !ok {
			return 0, &Refusal{Reason: ReasonOptionUnknown, OptionID: id}
		}
	}

	groupByID := make(map[uuid.UUID]Group, len(groups))
	for _, g := range groups {
		groupByID[g.ID] = g
	}

	seen := make(map[uuid.UUID]bool, len(sel.OptionIDs))
	counts := make(map[uuid.UUID]int32, len(groups))
	for _, id := range sel.OptionIDs {
		if seen[id] {
			return 0, &Refusal{Reason: ReasonOptionDuplicate, OptionID: id}
		}
		seen[id] = true

		opt := optByID[id]
		grp, offered := groupByID[opt.GroupID]
		if !offered {
			return 0, &Refusal{Reason: ReasonOptionNotOffered, OptionID: opt.ID, GroupID: opt.GroupID}
		}
		if opt.Retired || grp.Retired {
			return 0, &Refusal{Reason: ReasonOptionRetired, OptionID: opt.ID, GroupID: opt.GroupID}
		}
		if !opt.Available {
			return 0, &Refusal{Reason: ReasonOptionUnavailable, OptionID: opt.ID, GroupID: opt.GroupID}
		}
		counts[opt.GroupID]++
	}

	for _, g := range groups {
		if g.Retired {
			if g.MinSelections > 0 {
				return 0, &Refusal{Reason: ReasonGroupRetired, GroupID: g.ID}
			}
			continue
		}
		n := counts[g.ID]
		if n < g.MinSelections || n > g.MaxSelections {
			return 0, &Refusal{Reason: ReasonGroupCount, GroupID: g.ID, Selected: n}
		}
	}

	if unit < 0 {
		return 0, &Refusal{Reason: ReasonPriceOutOfRange}
	}
	for _, id := range sel.OptionIDs {
		surcharge := optByID[id].SurchargeVND
		if surcharge < 0 || surcharge > math.MaxInt64-unit {
			return 0, &Refusal{Reason: ReasonPriceOutOfRange}
		}
		unit += surcharge
	}

	return unit, nil
}
