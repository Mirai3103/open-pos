package orderability_test

import (
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/orderability"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

func TestCheckDraftLine(t *testing.T) {
	t.Parallel()

	itemID := uuid.New()
	sizeID := uuid.New()
	gReq := uuid.New()
	gOpt := uuid.New()
	gOther := uuid.New()
	opt1 := uuid.New()
	opt2 := uuid.New()

	baseItem := func() orderability.Item {
		return orderability.Item{
			ID:        itemID,
			Available: true,
			PriceVND:  int64Ptr(25000),
		}
	}

	activeSize := func() *orderability.Size {
		return &orderability.Size{ID: sizeID, ItemID: itemID, PriceVND: 30000, Available: true}
	}

	tests := []struct {
		name string
		line orderability.DraftLine
		want orderability.Reason
	}{
		{
			name: "available direct item no groups no selected options",
			line: orderability.DraftLine{Item: baseItem()},
			want: orderability.OK,
		},
		{
			name: "available sized item with nil size (incomplete draft)",
			line: orderability.DraftLine{
				Item: orderability.Item{ID: itemID, Available: true},
				Size: nil,
			},
			want: orderability.OK,
		},
		{
			name: "available item with active satisfiable required group and 0 selected (incomplete draft)",
			line: orderability.DraftLine{
				Item:   baseItem(),
				Groups: []orderability.Group{{ID: gReq, MinSelections: 1, MaxSelections: 1}},
				GroupOptions: map[uuid.UUID][]orderability.Option{
					gReq: {{ID: opt1, GroupID: gReq, Available: true}},
				},
			},
			want: orderability.OK,
		},
		{
			name: "category retired precedes item retired",
			line: orderability.DraftLine{
				Item: orderability.Item{
					ID:              itemID,
					CategoryRetired: true,
					Retired:         true,
					Available:       false,
					PriceVND:        int64Ptr(25000),
				},
			},
			want: orderability.ReasonCategoryRetired,
		},
		{
			name: "item retired precedes item unavailable",
			line: orderability.DraftLine{
				Item: orderability.Item{
					ID:        itemID,
					Retired:   true,
					Available: false,
					PriceVND:  int64Ptr(25000),
				},
			},
			want: orderability.ReasonItemRetired,
		},
		{
			name: "item unavailable precedes chosen size retired",
			line: orderability.DraftLine{
				Item: orderability.Item{
					ID:        itemID,
					Available: false,
					PriceVND:  int64Ptr(25000),
				},
				Size: &orderability.Size{ID: sizeID, ItemID: itemID, PriceVND: 30000, Available: false, Retired: true},
			},
			want: orderability.ReasonItemUnavailable,
		},
		{
			name: "chosen size retired precedes size unavailable",
			line: orderability.DraftLine{
				Item: orderability.Item{ID: itemID, Available: true},
				Size: &orderability.Size{ID: sizeID, ItemID: itemID, PriceVND: 30000, Available: false, Retired: true},
			},
			want: orderability.ReasonSizeRetired,
		},
		{
			name: "chosen size unavailable",
			line: orderability.DraftLine{
				Item: orderability.Item{ID: itemID, Available: true},
				Size: &orderability.Size{ID: sizeID, ItemID: itemID, PriceVND: 30000, Available: false},
			},
			want: orderability.ReasonSizeUnavailable,
		},
		{
			name: "required group retired no option selected",
			line: orderability.DraftLine{
				Item:   baseItem(),
				Groups: []orderability.Group{{ID: gReq, MinSelections: 1, MaxSelections: 1, Retired: true}},
			},
			want: orderability.ReasonGroupRetired,
		},
		{
			name: "required group retired with option from that group selected reports group not option",
			line: orderability.DraftLine{
				Item:   baseItem(),
				Groups: []orderability.Group{{ID: gReq, MinSelections: 1, MaxSelections: 1, Retired: true}},
				Selected: []orderability.Option{
					{ID: opt1, GroupID: gReq, Available: true, Retired: true},
				},
			},
			want: orderability.ReasonGroupRetired,
		},
		{
			name: "retired required group outranks one short of options listed first",
			line: orderability.DraftLine{
				Item: baseItem(),
				Groups: []orderability.Group{
					{ID: gReq, MinSelections: 1, MaxSelections: 1},
					{ID: gOther, MinSelections: 1, MaxSelections: 1, Retired: true},
				},
			},
			want: orderability.ReasonGroupRetired,
		},
		{
			name: "retired required group outranks a retired size",
			line: orderability.DraftLine{
				Item:   baseItem(),
				Size:   &orderability.Size{ID: sizeID, ItemID: itemID, Retired: true},
				Groups: []orderability.Group{{ID: gReq, MinSelections: 1, MaxSelections: 1, Retired: true}},
			},
			want: orderability.ReasonGroupRetired,
		},
		{
			name: "retired required group outranks an unavailable size",
			line: orderability.DraftLine{
				Item:   baseItem(),
				Size:   &orderability.Size{ID: sizeID, ItemID: itemID},
				Groups: []orderability.Group{{ID: gReq, MinSelections: 1, MaxSelections: 1, Retired: true}},
			},
			want: orderability.ReasonGroupRetired,
		},
		{
			name: "retired required group outranks an unavailable item",
			line: orderability.DraftLine{
				Item:   orderability.Item{ID: itemID, Available: false},
				Groups: []orderability.Group{{ID: gReq, MinSelections: 1, MaxSelections: 1, Retired: true}},
			},
			want: orderability.ReasonGroupRetired,
		},
		{
			name: "retired item outranks a retired required group",
			line: orderability.DraftLine{
				Item:   orderability.Item{ID: itemID, Retired: true, Available: true},
				Groups: []orderability.Group{{ID: gReq, MinSelections: 1, MaxSelections: 1, Retired: true}},
			},
			want: orderability.ReasonItemRetired,
		},
		{
			name: "active required group with all options unavailable and option selected",
			line: orderability.DraftLine{
				Item:   baseItem(),
				Groups: []orderability.Group{{ID: gReq, MinSelections: 1, MaxSelections: 1}},
				GroupOptions: map[uuid.UUID][]orderability.Option{
					gReq: {{ID: opt1, GroupID: gReq, Available: false}},
				},
				Selected: []orderability.Option{
					{ID: opt1, GroupID: gReq, Available: false},
				},
			},
			want: orderability.ReasonGroupUnsatisfiable,
		},
		{
			name: "optional group retired no option selected",
			line: orderability.DraftLine{
				Item:   baseItem(),
				Groups: []orderability.Group{{ID: gOpt, MinSelections: 0, MaxSelections: 1, Retired: true}},
			},
			want: orderability.OK,
		},
		{
			name: "optional group retired with option from that group selected",
			line: orderability.DraftLine{
				Item:   baseItem(),
				Groups: []orderability.Group{{ID: gOpt, MinSelections: 0, MaxSelections: 1, Retired: true}},
				Selected: []orderability.Option{
					{ID: opt1, GroupID: gOpt, Available: true, Retired: false},
				},
			},
			want: orderability.ReasonOptionRetired,
		},
		{
			name: "selected option belonging to group not in Groups",
			line: orderability.DraftLine{
				Item:   baseItem(),
				Groups: []orderability.Group{{ID: gOpt, MinSelections: 0, MaxSelections: 1}},
				Selected: []orderability.Option{
					{ID: opt1, GroupID: gOther, Available: true},
				},
			},
			want: orderability.ReasonOptionNotOffered,
		},
		{
			name: "selected option retired and unavailable in active group",
			line: orderability.DraftLine{
				Item:   baseItem(),
				Groups: []orderability.Group{{ID: gOpt, MinSelections: 0, MaxSelections: 2}},
				Selected: []orderability.Option{
					{ID: opt1, GroupID: gOpt, Available: false, Retired: true},
				},
			},
			want: orderability.ReasonOptionRetired,
		},
		{
			name: "selected option unavailable in active group with another orderable option",
			line: orderability.DraftLine{
				Item:   baseItem(),
				Groups: []orderability.Group{{ID: gReq, MinSelections: 1, MaxSelections: 1}},
				GroupOptions: map[uuid.UUID][]orderability.Option{
					gReq: {
						{ID: opt1, GroupID: gReq, Available: false},
						{ID: opt2, GroupID: gReq, Available: true},
					},
				},
				Selected: []orderability.Option{
					{ID: opt1, GroupID: gReq, Available: false},
				},
			},
			want: orderability.ReasonOptionUnavailable,
		},
		{
			name: "valid chosen size and valid selected option in active required group",
			line: orderability.DraftLine{
				Item:   orderability.Item{ID: itemID, Available: true},
				Size:   activeSize(),
				Groups: []orderability.Group{{ID: gReq, MinSelections: 1, MaxSelections: 1}},
				GroupOptions: map[uuid.UUID][]orderability.Option{
					gReq: {{ID: opt1, GroupID: gReq, Available: true}},
				},
				Selected: []orderability.Option{
					{ID: opt1, GroupID: gReq, Available: true},
				},
			},
			want: orderability.OK,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, orderability.CheckDraftLine(tt.line))
		})
	}
}
