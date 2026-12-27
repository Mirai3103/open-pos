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

// CheckDraftGroups is CheckGroups for a draft: a retired required group
// outranks one that is merely short of options, whatever order they arrive in.
// Waiting for a restock cannot make such a line orderable, so staff must be
// told to remove it.
func CheckDraftGroups(groups []Group, options map[uuid.UUID][]Option) Reason {
	if reason := checkRetiredGroups(groups); reason != OK {
		return reason
	}
	return CheckGroups(groups, options)
}

// checkRetiredGroups is CheckGroups over the retired groups alone.
func checkRetiredGroups(groups []Group) Reason {
	var retired []Group
	for _, g := range groups {
		if g.Retired {
			retired = append(retired, g)
		}
	}
	return CheckGroups(retired, nil)
}

// CheckDraftLine reports why a draft line cannot be ordered as it currently
// stands, or OK. Completeness is intentionally not checked: an unchosen Size
// or an unfinished option selection is valid on a draft.
//
// The causes that only removing the line can fix come first: a retired item,
// then a retired required group. Anything reported ahead of them would send
// staff to edit or wait for a line that can never be committed.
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
