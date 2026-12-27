package guestorder

import (
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/orderability"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestSelectionError(t *testing.T) {
	t.Parallel()

	groupID := uuid.New()
	optionID := uuid.New()
	sizeRow := &sqlc.MenuItemSize{Name: "Lớn"}

	baseRows := guestSelectionRows{
		itemName: "Trà sữa",
		size:     sizeRow,
		groups: []sqlc.ListEffectiveModifierGroupsForCommitRow{
			{
				ModifierGroupID: groupID,
				GroupName:       "Đường",
				MinSelections:   1,
				MaxSelections:   2,
			},
		},
		options: []sqlc.ListGuestModifierOptionsByIDsRow{
			{
				ID:              optionID,
				ModifierGroupID: groupID,
				Name:            "Ít đường",
			},
		},
	}

	rowsWithoutSize := baseRows
	rowsWithoutSize.size = nil

	tests := []struct {
		name     string
		rows     guestSelectionRows
		refusal  orderability.Refusal
		wantErr  error
		wantText string
	}{
		{
			name:     "category retired",
			rows:     baseRows,
			refusal:  orderability.Refusal{Reason: orderability.ReasonCategoryRetired},
			wantErr:  ErrItemUnavailable,
			wantText: ErrItemUnavailable.Error() + ": Trà sữa",
		},
		{
			name:     "item retired",
			rows:     baseRows,
			refusal:  orderability.Refusal{Reason: orderability.ReasonItemRetired},
			wantErr:  ErrItemUnavailable,
			wantText: ErrItemUnavailable.Error() + ": Trà sữa",
		},
		{
			name:     "item unavailable",
			rows:     baseRows,
			refusal:  orderability.Refusal{Reason: orderability.ReasonItemUnavailable},
			wantErr:  ErrItemUnavailable,
			wantText: ErrItemUnavailable.Error() + ": Trà sữa",
		},
		{
			name:     "size not accepted",
			rows:     rowsWithoutSize,
			refusal:  orderability.Refusal{Reason: orderability.ReasonSizeNotAccepted},
			wantErr:  ErrInvalidSelection,
			wantText: ErrInvalidSelection.Error() + ": Trà sữa does not accept a size",
		},
		{
			name:     "size required",
			rows:     rowsWithoutSize,
			refusal:  orderability.Refusal{Reason: orderability.ReasonSizeRequired},
			wantErr:  ErrInvalidSelection,
			wantText: ErrInvalidSelection.Error() + ": Trà sữa requires a size",
		},
		{
			name:     "size invalid row missing",
			rows:     rowsWithoutSize,
			refusal:  orderability.Refusal{Reason: orderability.ReasonSizeInvalid},
			wantErr:  ErrInvalidSelection,
			wantText: ErrInvalidSelection.Error() + ": size not found for Trà sữa",
		},
		{
			name:     "size invalid another item's",
			rows:     baseRows,
			refusal:  orderability.Refusal{Reason: orderability.ReasonSizeInvalid},
			wantErr:  ErrInvalidSelection,
			wantText: ErrInvalidSelection.Error() + ": size does not belong to Trà sữa",
		},
		{
			name:     "size retired",
			rows:     baseRows,
			refusal:  orderability.Refusal{Reason: orderability.ReasonSizeRetired},
			wantErr:  ErrItemUnavailable,
			wantText: ErrItemUnavailable.Error() + ": size Lớn for Trà sữa",
		},
		{
			name:     "size unavailable",
			rows:     baseRows,
			refusal:  orderability.Refusal{Reason: orderability.ReasonSizeUnavailable},
			wantErr:  ErrItemUnavailable,
			wantText: ErrItemUnavailable.Error() + ": size Lớn for Trà sữa",
		},
		{
			name:     "option unknown",
			rows:     baseRows,
			refusal:  orderability.Refusal{Reason: orderability.ReasonOptionUnknown, OptionID: uuid.New()},
			wantErr:  ErrInvalidSelection,
			wantText: ErrInvalidSelection.Error() + ": unknown modifier option on Trà sữa",
		},
		{
			name:     "option not offered",
			rows:     baseRows,
			refusal:  orderability.Refusal{Reason: orderability.ReasonOptionNotOffered, OptionID: optionID, GroupID: groupID},
			wantErr:  ErrInvalidSelection,
			wantText: ErrInvalidSelection.Error() + ": modifier option Ít đường not offered for Trà sữa",
		},
		{
			name:     "option retired",
			rows:     baseRows,
			refusal:  orderability.Refusal{Reason: orderability.ReasonOptionRetired, OptionID: optionID, GroupID: groupID},
			wantErr:  ErrItemUnavailable,
			wantText: ErrItemUnavailable.Error() + ": modifier option Ít đường on Trà sữa",
		},
		{
			name:     "option unavailable",
			rows:     baseRows,
			refusal:  orderability.Refusal{Reason: orderability.ReasonOptionUnavailable, OptionID: optionID, GroupID: groupID},
			wantErr:  ErrItemUnavailable,
			wantText: ErrItemUnavailable.Error() + ": modifier option Ít đường on Trà sữa",
		},
		{
			name:     "group retired",
			rows:     baseRows,
			refusal:  orderability.Refusal{Reason: orderability.ReasonGroupRetired, GroupID: groupID},
			wantErr:  ErrItemUnavailable,
			wantText: ErrItemUnavailable.Error() + ": required modifier group Đường retired on Trà sữa",
		},
		{
			name:     "group count",
			rows:     baseRows,
			refusal:  orderability.Refusal{Reason: orderability.ReasonGroupCount, GroupID: groupID, Selected: 0},
			wantErr:  ErrInvalidSelection,
			wantText: ErrInvalidSelection.Error() + ": modifier group Đường requires 1..2 selections on Trà sữa (got 0)",
		},
		{
			name:     "price out of range",
			rows:     baseRows,
			refusal:  orderability.Refusal{Reason: orderability.ReasonPriceOutOfRange},
			wantErr:  ErrInvalidSelection,
			wantText: ErrInvalidSelection.Error() + ": currency sum overflow",
		},
		{
			name:     "unexpected duplicate reason returns plain error",
			rows:     baseRows,
			refusal:  orderability.Refusal{Reason: orderability.ReasonOptionDuplicate, OptionID: optionID},
			wantText: "unexpected selection refusal OPTION_DUPLICATE on Trà sữa",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := tt.rows.selectionError(tt.refusal)
			require.EqualError(t, err, tt.wantText)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
			} else {
				require.NotErrorIs(t, err, ErrInvalidSelection)
				require.NotErrorIs(t, err, ErrItemUnavailable)
			}
		})
	}
}
