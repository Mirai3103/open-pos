package orderability_test

import (
	"math"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/orderability"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestSelect(t *testing.T) {
	t.Parallel()

	itemID := uuid.New()
	otherItemID := uuid.New()
	sizeID := uuid.New()
	g1 := uuid.New()
	g2 := uuid.New()
	nonEffectiveGroup := uuid.New()
	o1 := uuid.New()
	o2 := uuid.New()
	oUnknown := uuid.New()

	directItem := func() orderability.Item {
		return orderability.Item{ID: itemID, Available: true, PriceVND: int64Ptr(25000)}
	}
	sizedItem := func() orderability.Item {
		return orderability.Item{ID: itemID, Available: true}
	}

	tests := []struct {
		name      string
		item      orderability.Item
		groups    []orderability.Group
		sel       orderability.Selection
		wantPrice int64
		want      *orderability.Refusal
	}{
		{
			name:      "direct price 25000",
			item:      directItem(),
			wantPrice: 25000,
		},
		{
			name:   "direct 25000 options 5000 and 3000 group 0..2",
			item:   directItem(),
			groups: []orderability.Group{{ID: g1, MinSelections: 0, MaxSelections: 2}},
			sel: orderability.Selection{
				OptionIDs: []uuid.UUID{o1, o2},
				Options: []orderability.Option{
					{ID: o1, GroupID: g1, SurchargeVND: 5000, Available: true},
					{ID: o2, GroupID: g1, SurchargeVND: 3000, Available: true},
				},
			},
			wantPrice: 33000,
		},
		{
			name: "size 30000",
			item: sizedItem(),
			sel: orderability.Selection{
				SizeID: &sizeID,
				Size:   &orderability.Size{ID: sizeID, ItemID: itemID, PriceVND: 30000, Available: true},
			},
			wantPrice: 30000,
		},
		{
			name: "category retired",
			item: orderability.Item{ID: itemID, CategoryRetired: true, Available: true, PriceVND: int64Ptr(25000)},
			want: &orderability.Refusal{Reason: orderability.ReasonCategoryRetired},
		},
		{
			name: "item retired and unavailable",
			item: orderability.Item{ID: itemID, Retired: true, Available: false, PriceVND: int64Ptr(25000)},
			want: &orderability.Refusal{Reason: orderability.ReasonItemRetired},
		},
		{
			name: "item unavailable size missing",
			item: orderability.Item{ID: itemID, Available: false},
			want: &orderability.Refusal{Reason: orderability.ReasonItemUnavailable},
		},
		{
			name: "direct price sizeID set size nil",
			item: directItem(),
			sel:  orderability.Selection{SizeID: &sizeID, Size: nil},
			want: &orderability.Refusal{Reason: orderability.ReasonSizeNotAccepted},
		},
		{
			name: "sized no sizeID",
			item: sizedItem(),
			want: &orderability.Refusal{Reason: orderability.ReasonSizeRequired},
		},
		{
			name: "sized sizeID set size nil",
			item: sizedItem(),
			sel:  orderability.Selection{SizeID: &sizeID, Size: nil},
			want: &orderability.Refusal{Reason: orderability.ReasonSizeInvalid},
		},
		{
			name: "size with another itemID",
			item: sizedItem(),
			sel: orderability.Selection{
				SizeID: &sizeID,
				Size:   &orderability.Size{ID: sizeID, ItemID: otherItemID, PriceVND: 30000, Available: true},
			},
			want: &orderability.Refusal{Reason: orderability.ReasonSizeInvalid},
		},
		{
			name: "size retired and unavailable",
			item: sizedItem(),
			sel: orderability.Selection{
				SizeID: &sizeID,
				Size:   &orderability.Size{ID: sizeID, ItemID: itemID, PriceVND: 30000, Available: false, Retired: true},
			},
			want: &orderability.Refusal{Reason: orderability.ReasonSizeRetired},
		},
		{
			name: "size unavailable",
			item: sizedItem(),
			sel: orderability.Selection{
				SizeID: &sizeID,
				Size:   &orderability.Size{ID: sizeID, ItemID: itemID, PriceVND: 30000, Available: false},
			},
			want: &orderability.Refusal{Reason: orderability.ReasonSizeUnavailable},
		},
		{
			name: "size missing and unknown option",
			item: sizedItem(),
			sel:  orderability.Selection{OptionIDs: []uuid.UUID{oUnknown}},
			want: &orderability.Refusal{Reason: orderability.ReasonSizeRequired},
		},
		{
			name: "optionIDs has an id with no row",
			item: directItem(),
			sel:  orderability.Selection{OptionIDs: []uuid.UUID{oUnknown}},
			want: &orderability.Refusal{Reason: orderability.ReasonOptionUnknown, OptionID: oUnknown},
		},
		{
			name:   "same option twice in both lists",
			item:   directItem(),
			groups: []orderability.Group{{ID: g1, MinSelections: 0, MaxSelections: 2}},
			sel: orderability.Selection{
				OptionIDs: []uuid.UUID{o1, o1},
				Options: []orderability.Option{
					{ID: o1, GroupID: g1, Available: true},
					{ID: o1, GroupID: g1, Available: true},
				},
			},
			want: &orderability.Refusal{Reason: orderability.ReasonOptionDuplicate, OptionID: o1},
		},
		{
			name: "option of non-effective group",
			item: directItem(),
			sel: orderability.Selection{
				OptionIDs: []uuid.UUID{o1},
				Options:   []orderability.Option{{ID: o1, GroupID: nonEffectiveGroup, Available: true}},
			},
			want: &orderability.Refusal{Reason: orderability.ReasonOptionNotOffered, OptionID: o1, GroupID: nonEffectiveGroup},
		},
		{
			name:   "option retired and unavailable",
			item:   directItem(),
			groups: []orderability.Group{{ID: g1, MinSelections: 0, MaxSelections: 2}},
			sel: orderability.Selection{
				OptionIDs: []uuid.UUID{o1},
				Options:   []orderability.Option{{ID: o1, GroupID: g1, Available: false, Retired: true}},
			},
			want: &orderability.Refusal{Reason: orderability.ReasonOptionRetired, OptionID: o1, GroupID: g1},
		},
		{
			name:   "option active its optional group retired",
			item:   directItem(),
			groups: []orderability.Group{{ID: g1, MinSelections: 0, MaxSelections: 2, Retired: true}},
			sel: orderability.Selection{
				OptionIDs: []uuid.UUID{o1},
				Options:   []orderability.Option{{ID: o1, GroupID: g1, Available: true, Retired: false}},
			},
			want: &orderability.Refusal{Reason: orderability.ReasonOptionRetired, OptionID: o1, GroupID: g1},
		},
		{
			name:   "option unavailable",
			item:   directItem(),
			groups: []orderability.Group{{ID: g1, MinSelections: 0, MaxSelections: 2}},
			sel: orderability.Selection{
				OptionIDs: []uuid.UUID{o1},
				Options:   []orderability.Option{{ID: o1, GroupID: g1, Available: false}},
			},
			want: &orderability.Refusal{Reason: orderability.ReasonOptionUnavailable, OptionID: o1, GroupID: g1},
		},
		{
			name:   "required group retired nothing selected",
			item:   directItem(),
			groups: []orderability.Group{{ID: g1, MinSelections: 1, MaxSelections: 1, Retired: true}},
			want:   &orderability.Refusal{Reason: orderability.ReasonGroupRetired, GroupID: g1},
		},
		{
			name:      "optional group retired nothing selected",
			item:      directItem(),
			groups:    []orderability.Group{{ID: g1, MinSelections: 0, MaxSelections: 1, Retired: true}},
			wantPrice: 25000,
		},
		{
			name:   "group 1..1 none selected",
			item:   directItem(),
			groups: []orderability.Group{{ID: g1, MinSelections: 1, MaxSelections: 1}},
			want:   &orderability.Refusal{Reason: orderability.ReasonGroupCount, GroupID: g1, Selected: 0},
		},
		{
			name:   "group 0..1 two selected",
			item:   directItem(),
			groups: []orderability.Group{{ID: g1, MinSelections: 0, MaxSelections: 1}},
			sel: orderability.Selection{
				OptionIDs: []uuid.UUID{o1, o2},
				Options: []orderability.Option{
					{ID: o1, GroupID: g1, Available: true},
					{ID: o2, GroupID: g1, Available: true},
				},
			},
			want: &orderability.Refusal{Reason: orderability.ReasonGroupCount, GroupID: g1, Selected: 2},
		},
		{
			name: "two groups 1..1 none selected",
			item: directItem(),
			groups: []orderability.Group{
				{ID: g1, MinSelections: 1, MaxSelections: 1},
				{ID: g2, MinSelections: 1, MaxSelections: 1},
			},
			want: &orderability.Refusal{Reason: orderability.ReasonGroupCount, GroupID: g1, Selected: 0},
		},
		{
			name:   "price MaxInt64 surcharge 1",
			item:   orderability.Item{ID: itemID, Available: true, PriceVND: int64Ptr(math.MaxInt64)},
			groups: []orderability.Group{{ID: g1, MinSelections: 0, MaxSelections: 1}},
			sel: orderability.Selection{
				OptionIDs: []uuid.UUID{o1},
				Options:   []orderability.Option{{ID: o1, GroupID: g1, SurchargeVND: 1, Available: true}},
			},
			want: &orderability.Refusal{Reason: orderability.ReasonPriceOutOfRange},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			gotPrice, gotRefusal := orderability.Select(tt.item, tt.groups, tt.sel)
			require.Equal(t, tt.want, gotRefusal)
			require.Equal(t, tt.wantPrice, gotPrice)
		})
	}
}
