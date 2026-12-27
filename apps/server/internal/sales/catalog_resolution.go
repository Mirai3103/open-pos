package sales

import (
	"context"
	"fmt"

	"github.com/Mirai3103/open-pos/apps/server/internal/orderability"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
)

// effectiveGroupIDs returns the Modifier Groups that apply to a Menu Item:
// those inherited from its Menu Category and not excluded by it, plus those
// attached directly.
func effectiveGroupIDs(ctx context.Context, q *sqlc.Queries, menuItemID uuid.UUID) (
	[]uuid.UUID, error,
) {
	ids, err := q.ListEffectiveModifierGroupIDs(ctx, menuItemID)
	if err != nil {
		return nil, fmt.Errorf("resolve effective modifier groups: %w", err)
	}
	return ids, nil
}

// loadAndRequireOrderableGroups loads the Menu Item's effective Modifier
// Groups and checks every required group through orderability.CheckDraftGroups.
// It returns all effective group IDs (for defaults and option validation) or
// refuses retired/unsatisfiable required groups with ErrModifierGroupRetired /
// ErrModifierGroupUnavailable. Unfinished selections stay allowed.
func loadAndRequireOrderableGroups(ctx context.Context, q *sqlc.Queries,
	menuItemID uuid.UUID, itemName string,
) ([]uuid.UUID, error) {
	effRows, err := q.ListEffectiveModifierGroupsForCommit(ctx, []uuid.UUID{menuItemID})
	if err != nil {
		return nil, fmt.Errorf("resolve effective modifier groups: %w", err)
	}

	groupIDs := make([]uuid.UUID, 0, len(effRows))
	groups := make([]orderability.Group, 0, len(effRows))
	var activeRequiredGroupIDs []uuid.UUID
	for _, row := range effRows {
		groupRetired, err := sqlBool(row.GroupRetired, "effective modifier group retirement")
		if err != nil {
			return nil, err
		}
		groupIDs = append(groupIDs, row.ModifierGroupID)
		groups = append(groups, orderability.Group{
			ID:            row.ModifierGroupID,
			MinSelections: row.MinSelections,
			MaxSelections: row.MaxSelections,
			Retired:       groupRetired,
		})
		if !groupRetired && row.MinSelections > 0 {
			activeRequiredGroupIDs = append(activeRequiredGroupIDs, row.ModifierGroupID)
		}
	}

	optionsByGroup, err := loadModifierOptionsByGroup(ctx, q, activeRequiredGroupIDs)
	if err != nil {
		return nil, err
	}

	switch reason := orderability.CheckDraftGroups(groups, optionsByGroup); reason {
	case orderability.OK:
		return groupIDs, nil
	case orderability.ReasonGroupRetired:
		return nil, fmt.Errorf("%w: %s", ErrModifierGroupRetired, itemName)
	case orderability.ReasonGroupUnsatisfiable:
		return nil, fmt.Errorf("%w: %s", ErrModifierGroupUnavailable, itemName)
	default:
		return nil, fmt.Errorf("unexpected modifier group orderability reason %q on %s", reason, itemName)
	}
}

// loadModifierOptionsByGroup loads raw Modifier Option flags for the given
// group IDs, returning nil without hitting the database when groupIDs is empty.
func loadModifierOptionsByGroup(ctx context.Context, q *sqlc.Queries, groupIDs []uuid.UUID) (
	map[uuid.UUID][]orderability.Option, error,
) {
	if len(groupIDs) == 0 {
		return nil, nil
	}
	groupOptRows, err := q.ListModifierOptionsByGroupIDs(ctx, groupIDs)
	if err != nil {
		return nil, fmt.Errorf("load modifier options for required groups: %w", err)
	}
	optionsByGroup := make(map[uuid.UUID][]orderability.Option, len(groupIDs))
	for _, row := range groupOptRows {
		optRetired, err := sqlBool(row.OptionRetired, "modifier group option retirement")
		if err != nil {
			return nil, err
		}
		optionsByGroup[row.ModifierGroupID] = append(optionsByGroup[row.ModifierGroupID],
			orderability.Option{
				ID:        row.ID,
				GroupID:   row.ModifierGroupID,
				Available: row.Available,
				Retired:   optRetired,
			})
	}
	return optionsByGroup, nil
}

// validateModifierOptions rejects any option that is not currently selectable
// for this Menu Item.
//
// An option belonging to a Group that is not effective for the Item returns
// ErrModifierOptionNotFound rather than a distinct code, matching the
// canonical source: from the caller's position the option is not selectable
// here, and the reason is not the caller's business.
//
// Note the check order. Retirement is permanent and unavailability is
// temporary, so a retired option must report retirement even though it is also
// unavailable; reporting "try again later" for something that will never
// return would be wrong.
func validateModifierOptions(ctx context.Context, q *sqlc.Queries,
	menuItemID uuid.UUID, optionIDs []uuid.UUID,
) error {
	groups, err := effectiveGroupIDs(ctx, q, menuItemID)
	if err != nil {
		return err
	}
	return validateModifierOptionsForGroups(ctx, q, groups, optionIDs)
}

// validateModifierOptionsForGroups is validateModifierOptions for a caller
// that has already resolved the Menu Item's effective Groups (AddDraftItemHandler's
// default-options path), so the resolution query does not run twice.
func validateModifierOptionsForGroups(ctx context.Context, q *sqlc.Queries,
	groups []uuid.UUID, optionIDs []uuid.UUID,
) error {
	if len(optionIDs) == 0 {
		return nil
	}
	if HasDuplicateUUIDs(optionIDs) {
		return fmt.Errorf("%w: the same modifier option was selected twice", ErrModifierOptionNotFound)
	}

	effective := make(map[uuid.UUID]struct{}, len(groups))
	for _, id := range groups {
		effective[id] = struct{}{}
	}

	rows, err := q.ListModifierOptionsForValidation(ctx, optionIDs)
	if err != nil {
		return fmt.Errorf("load modifier options: %w", err)
	}
	byID := make(map[uuid.UUID]sqlc.ListModifierOptionsForValidationRow, len(rows))
	for _, row := range rows {
		byID[row.ID] = row
	}

	for _, id := range optionIDs {
		row, ok := byID[id]
		if !ok {
			return fmt.Errorf("%w: %s", ErrModifierOptionNotFound, id)
		}
		if _, applies := effective[row.ModifierGroupID]; !applies {
			return fmt.Errorf("%w: %s is not offered for this menu item", ErrModifierOptionNotFound, id)
		}
		optionRetired, err := sqlBool(row.OptionRetired, "modifier option retirement")
		if err != nil {
			return err
		}
		groupRetired, err := sqlBool(row.GroupRetired, "modifier group retirement")
		if err != nil {
			return err
		}
		if optionRetired || groupRetired {
			return fmt.Errorf("%w: %s", ErrModifierOptionRetired, id)
		}
		if !row.Available {
			return fmt.Errorf("%w: %s", ErrModifierOptionUnavailable, id)
		}
	}
	return nil
}
