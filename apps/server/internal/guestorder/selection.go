package guestorder

import (
	"fmt"

	"github.com/Mirai3103/open-pos/apps/server/internal/orderability"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
)

// guestSelectionRows are the catalog rows behind one guest item, kept so a
// refusal can name what it is about. size is nil when none was found.
type guestSelectionRows struct {
	itemName string
	size     *sqlc.MenuItemSize
	groups   []sqlc.ListEffectiveModifierGroupsForCommitRow
	options  []sqlc.ListGuestModifierOptionsByIDsRow
}

// selectionError translates a refusal into guest ordering's own errors.
func (r guestSelectionRows) selectionError(refusal orderability.Refusal) error {
	switch refusal.Reason {
	case orderability.ReasonCategoryRetired, orderability.ReasonItemRetired, orderability.ReasonItemUnavailable:
		return fmt.Errorf("%w: %s", ErrItemUnavailable, r.itemName)
	case orderability.ReasonSizeNotAccepted:
		return fmt.Errorf("%w: %s does not accept a size", ErrInvalidSelection, r.itemName)
	case orderability.ReasonSizeRequired:
		return fmt.Errorf("%w: %s requires a size", ErrInvalidSelection, r.itemName)
	case orderability.ReasonSizeInvalid:
		if r.size == nil {
			return fmt.Errorf("%w: size not found for %s", ErrInvalidSelection, r.itemName)
		}
		return fmt.Errorf("%w: size does not belong to %s", ErrInvalidSelection, r.itemName)
	case orderability.ReasonSizeRetired, orderability.ReasonSizeUnavailable:
		sizeName := ""
		if r.size != nil {
			sizeName = r.size.Name
		}
		return fmt.Errorf("%w: size %s for %s", ErrItemUnavailable, sizeName, r.itemName)
	case orderability.ReasonOptionUnknown:
		return fmt.Errorf("%w: unknown modifier option on %s", ErrInvalidSelection, r.itemName)
	case orderability.ReasonOptionNotOffered:
		return fmt.Errorf("%w: modifier option %s not offered for %s", ErrInvalidSelection, r.optionName(refusal.OptionID), r.itemName)
	case orderability.ReasonOptionRetired, orderability.ReasonOptionUnavailable:
		return fmt.Errorf("%w: modifier option %s on %s", ErrItemUnavailable, r.optionName(refusal.OptionID), r.itemName)
	case orderability.ReasonGroupRetired:
		return fmt.Errorf("%w: required modifier group %s retired on %s", ErrItemUnavailable, r.groupName(refusal.GroupID), r.itemName)
	case orderability.ReasonGroupCount:
		grp, found := r.groupByID(refusal.GroupID)
		if !found {
			return fmt.Errorf("unexpected selection refusal %s on %s", refusal.Reason, r.itemName)
		}
		return fmt.Errorf("%w: modifier group %s requires %d..%d selections on %s (got %d)",
			ErrInvalidSelection, grp.GroupName, grp.MinSelections, grp.MaxSelections, r.itemName, refusal.Selected)
	case orderability.ReasonPriceOutOfRange:
		return fmt.Errorf("%w: currency sum overflow", ErrInvalidSelection)
	default:
		return fmt.Errorf("unexpected selection refusal %s on %s", refusal.Reason, r.itemName)
	}
}

func (r guestSelectionRows) optionName(id uuid.UUID) string {
	for _, opt := range r.options {
		if opt.ID == id {
			return opt.Name
		}
	}
	return id.String()
}

func (r guestSelectionRows) groupByID(id uuid.UUID) (sqlc.ListEffectiveModifierGroupsForCommitRow, bool) {
	for _, grp := range r.groups {
		if grp.ModifierGroupID == id {
			return grp, true
		}
	}
	return sqlc.ListEffectiveModifierGroupsForCommitRow{}, false
}

func (r guestSelectionRows) groupName(id uuid.UUID) string {
	if grp, ok := r.groupByID(id); ok {
		return grp.GroupName
	}
	return id.String()
}
