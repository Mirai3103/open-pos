package orderability_test

import (
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/orderability"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

func int64Ptr(v int64) *int64 { return &v }

func TestEffectiveGroupIDs(t *testing.T) {
	t.Parallel()

	g1 := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	g2 := uuid.MustParse("00000000-0000-0000-0000-000000000002")
	g3 := uuid.MustParse("00000000-0000-0000-0000-000000000003")
	g4 := uuid.MustParse("00000000-0000-0000-0000-000000000004")

	tests := []struct {
		name      string
		inherited []uuid.UUID
		excluded  []uuid.UUID
		direct    []uuid.UUID
		want      []uuid.UUID
	}{
		{
			name:      "direct only",
			inherited: nil,
			excluded:  nil,
			direct:    []uuid.UUID{g1, g2},
			want:      []uuid.UUID{g1, g2},
		},
		{
			name:      "inherited minus exclusion plus direct dedup",
			inherited: []uuid.UUID{g1, g2, g3},
			excluded:  []uuid.UUID{g2},
			direct:    []uuid.UUID{g3, g4},
			want:      []uuid.UUID{g1, g3, g4},
		},
		{
			name:      "exclusion does not suppress direct",
			inherited: []uuid.UUID{g1},
			excluded:  []uuid.UUID{g1},
			direct:    []uuid.UUID{g1},
			want:      []uuid.UUID{g1},
		},
		{
			name:      "all empty",
			inherited: nil,
			excluded:  nil,
			direct:    nil,
			want:      nil,
		},
		{
			name:      "sorted by id",
			inherited: []uuid.UUID{g4, g2},
			excluded:  nil,
			direct:    []uuid.UUID{g3, g1},
			want:      []uuid.UUID{g1, g2, g3, g4},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := orderability.EffectiveGroupIDs(tt.inherited, tt.excluded, tt.direct)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestOrderableDefaults(t *testing.T) {
	t.Parallel()

	o1 := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	o2 := uuid.MustParse("00000000-0000-0000-0000-000000000002")
	oRetired := uuid.MustParse("00000000-0000-0000-0000-000000000003")
	oUnavail := uuid.MustParse("00000000-0000-0000-0000-000000000004")
	oUnknown := uuid.MustParse("00000000-0000-0000-0000-000000000005")

	t.Run("drops retired unavailable and unknown ids and sorts", func(t *testing.T) {
		t.Parallel()
		opts := []orderability.Option{
			{ID: o1, Available: true},
			{ID: o2, Available: true},
			{ID: oRetired, Available: true, Retired: true},
			{ID: oUnavail, Available: false},
		}
		got := orderability.OrderableDefaults([]uuid.UUID{o2, oRetired, oUnavail, oUnknown, o1}, opts)
		assert.Equal(t, []uuid.UUID{o1, o2}, got)
	})

	t.Run("returns non-nil empty for nil input", func(t *testing.T) {
		t.Parallel()
		got := orderability.OrderableDefaults(nil, nil)
		assert.NotNil(t, got)
		assert.Empty(t, got)
	})
}

func TestCheck(t *testing.T) {
	t.Parallel()

	itemID := uuid.New()
	g1 := uuid.New()
	g2 := uuid.New()

	baseItem := func() orderability.Item {
		return orderability.Item{
			ID:        itemID,
			Available: true,
			PriceVND:  int64Ptr(25000),
		}
	}

	sizedItem := func() orderability.Item {
		return orderability.Item{
			ID:        itemID,
			Available: true,
		}
	}

	tests := []struct {
		name string
		menu orderability.Menu
		want orderability.Reason
	}{
		{
			name: "available direct priced item with no groups",
			menu: orderability.Menu{Item: baseItem()},
			want: orderability.OK,
		},
		{
			name: "category retired and item retired",
			menu: orderability.Menu{
				Item: orderability.Item{
					ID:              itemID,
					CategoryRetired: true,
					Retired:         true,
					Available:       true,
					PriceVND:        int64Ptr(25000),
				},
			},
			want: orderability.ReasonCategoryRetired,
		},
		{
			name: "item retired and unavailable",
			menu: orderability.Menu{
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
			name: "no price and no sizes",
			menu: orderability.Menu{Item: sizedItem()},
			want: orderability.ReasonPricingInvalid,
		},
		{
			name: "no price and only a retired size",
			menu: orderability.Menu{
				Item:  sizedItem(),
				Sizes: []orderability.Size{{ID: uuid.New(), ItemID: itemID, PriceVND: 30000, Available: true, Retired: true}},
			},
			want: orderability.ReasonPricingInvalid,
		},
		{
			name: "price plus an unavailable active size",
			menu: orderability.Menu{
				Item:  baseItem(),
				Sizes: []orderability.Size{{ID: uuid.New(), ItemID: itemID, PriceVND: 30000, Available: false, Retired: false}},
			},
			want: orderability.ReasonPricingInvalid,
		},
		{
			name: "price plus a retired size",
			menu: orderability.Menu{
				Item:  baseItem(),
				Sizes: []orderability.Size{{ID: uuid.New(), ItemID: itemID, PriceVND: 30000, Available: true, Retired: true}},
			},
			want: orderability.OK,
		},
		{
			name: "no price no sizes item unavailable",
			menu: orderability.Menu{
				Item: orderability.Item{ID: itemID, Available: false},
			},
			want: orderability.ReasonPricingInvalid,
		},
		{
			name: "item unavailable",
			menu: orderability.Menu{
				Item: orderability.Item{ID: itemID, Available: false, PriceVND: int64Ptr(25000)},
			},
			want: orderability.ReasonItemUnavailable,
		},
		{
			name: "no price one active unavailable size",
			menu: orderability.Menu{
				Item:  sizedItem(),
				Sizes: []orderability.Size{{ID: uuid.New(), ItemID: itemID, PriceVND: 30000, Available: false}},
			},
			want: orderability.ReasonNoSizeAvailable,
		},
		{
			name: "no price one orderable size",
			menu: orderability.Menu{
				Item:  sizedItem(),
				Sizes: []orderability.Size{{ID: uuid.New(), ItemID: itemID, PriceVND: 30000, Available: true}},
			},
			want: orderability.OK,
		},
		{
			name: "required group retired with orderable options",
			menu: orderability.Menu{
				Item:   baseItem(),
				Groups: []orderability.Group{{ID: g1, MinSelections: 1, MaxSelections: 1, Retired: true}},
				Options: map[uuid.UUID][]orderability.Option{
					g1: {{ID: uuid.New(), GroupID: g1, Available: true}},
				},
			},
			want: orderability.ReasonGroupRetired,
		},
		{
			name: "optional group retired",
			menu: orderability.Menu{
				Item:   baseItem(),
				Groups: []orderability.Group{{ID: g1, MinSelections: 0, MaxSelections: 1, Retired: true}},
			},
			want: orderability.OK,
		},
		{
			name: "min 2 one orderable and one unavailable option",
			menu: orderability.Menu{
				Item:   baseItem(),
				Groups: []orderability.Group{{ID: g1, MinSelections: 2, MaxSelections: 3}},
				Options: map[uuid.UUID][]orderability.Option{
					g1: {
						{ID: uuid.New(), GroupID: g1, Available: true},
						{ID: uuid.New(), GroupID: g1, Available: false},
					},
				},
			},
			want: orderability.ReasonGroupUnsatisfiable,
		},
		{
			name: "min 2 two orderable options",
			menu: orderability.Menu{
				Item:   baseItem(),
				Groups: []orderability.Group{{ID: g1, MinSelections: 2, MaxSelections: 3}},
				Options: map[uuid.UUID][]orderability.Option{
					g1: {
						{ID: uuid.New(), GroupID: g1, Available: true},
						{ID: uuid.New(), GroupID: g1, Available: true},
					},
				},
			},
			want: orderability.OK,
		},
		{
			name: "optional group with no options",
			menu: orderability.Menu{
				Item:   baseItem(),
				Groups: []orderability.Group{{ID: g1, MinSelections: 0, MaxSelections: 2}},
			},
			want: orderability.OK,
		},
		{
			name: "first group unsatisfiable second required and retired",
			menu: orderability.Menu{
				Item: baseItem(),
				Groups: []orderability.Group{
					{ID: g1, MinSelections: 1, MaxSelections: 1},
					{ID: g2, MinSelections: 1, MaxSelections: 1, Retired: true},
				},
				Options: map[uuid.UUID][]orderability.Option{
					g1: {{ID: uuid.New(), GroupID: g1, Available: false}},
				},
			},
			want: orderability.ReasonGroupUnsatisfiable,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, orderability.Check(tt.menu))
		})
	}
}

func TestCheckGroups(t *testing.T) {
	t.Parallel()

	g1 := uuid.New()
	g2 := uuid.New()

	tests := []struct {
		name    string
		groups  []orderability.Group
		options map[uuid.UUID][]orderability.Option
		want    orderability.Reason
	}{
		{
			name:   "empty groups",
			groups: nil,
			want:   orderability.OK,
		},
		{
			name:   "retired optional group",
			groups: []orderability.Group{{ID: g1, MinSelections: 0, MaxSelections: 1, Retired: true}},
			want:   orderability.OK,
		},
		{
			name:   "active optional group with no options",
			groups: []orderability.Group{{ID: g1, MinSelections: 0, MaxSelections: 2}},
			want:   orderability.OK,
		},
		{
			name:   "retired required group even with orderable options",
			groups: []orderability.Group{{ID: g1, MinSelections: 1, MaxSelections: 1, Retired: true}},
			options: map[uuid.UUID][]orderability.Option{
				g1: {{ID: uuid.New(), GroupID: g1, Available: true}},
			},
			want: orderability.ReasonGroupRetired,
		},
		{
			name:   "active required group with fewer orderable options than min",
			groups: []orderability.Group{{ID: g1, MinSelections: 2, MaxSelections: 3}},
			options: map[uuid.UUID][]orderability.Option{
				g1: {
					{ID: uuid.New(), GroupID: g1, Available: true},
					{ID: uuid.New(), GroupID: g1, Available: false},
				},
			},
			want: orderability.ReasonGroupUnsatisfiable,
		},
		{
			name:   "active required group with retired plus available below min",
			groups: []orderability.Group{{ID: g1, MinSelections: 2, MaxSelections: 3}},
			options: map[uuid.UUID][]orderability.Option{
				g1: {
					{ID: uuid.New(), GroupID: g1, Available: true},
					{ID: uuid.New(), GroupID: g1, Available: true, Retired: true},
				},
			},
			want: orderability.ReasonGroupUnsatisfiable,
		},
		{
			name:   "active required group satisfied",
			groups: []orderability.Group{{ID: g1, MinSelections: 2, MaxSelections: 3}},
			options: map[uuid.UUID][]orderability.Option{
				g1: {
					{ID: uuid.New(), GroupID: g1, Available: true},
					{ID: uuid.New(), GroupID: g1, Available: true},
				},
			},
			want: orderability.OK,
		},
		{
			name: "caller order precedence unsatisfiable before retired",
			groups: []orderability.Group{
				{ID: g1, MinSelections: 1, MaxSelections: 1},
				{ID: g2, MinSelections: 1, MaxSelections: 1, Retired: true},
			},
			options: map[uuid.UUID][]orderability.Option{
				g1: {{ID: uuid.New(), GroupID: g1, Available: false}},
			},
			want: orderability.ReasonGroupUnsatisfiable,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, orderability.CheckGroups(tt.groups, tt.options))
		})
	}
}

func TestCheckDetail(t *testing.T) {
	t.Parallel()

	itemID := uuid.New()
	g0 := uuid.New()
	g1 := uuid.New()
	g2 := uuid.New()

	baseItem := func() orderability.Item {
		return orderability.Item{
			ID:        itemID,
			Available: true,
			PriceVND:  int64Ptr(25000),
		}
	}

	sizedItem := func() orderability.Item {
		return orderability.Item{
			ID:        itemID,
			Available: true,
		}
	}

	tests := []struct {
		name string
		menu orderability.Menu
		want orderability.CheckResult
	}{
		{
			name: "orderable item",
			menu: orderability.Menu{Item: baseItem()},
			want: orderability.CheckResult{Reason: orderability.OK},
		},
		{
			name: "category retired",
			menu: orderability.Menu{
				Item: orderability.Item{
					ID:              itemID,
					CategoryRetired: true,
					Available:       true,
					PriceVND:        int64Ptr(25000),
				},
			},
			want: orderability.CheckResult{Reason: orderability.ReasonCategoryRetired},
		},
		{
			name: "item retired",
			menu: orderability.Menu{
				Item: orderability.Item{
					ID:        itemID,
					Retired:   true,
					Available: true,
					PriceVND:  int64Ptr(25000),
				},
			},
			want: orderability.CheckResult{Reason: orderability.ReasonItemRetired},
		},
		{
			name: "pricing invalid",
			menu: orderability.Menu{Item: sizedItem()},
			want: orderability.CheckResult{Reason: orderability.ReasonPricingInvalid},
		},
		{
			name: "item unavailable",
			menu: orderability.Menu{
				Item: orderability.Item{ID: itemID, Available: false, PriceVND: int64Ptr(25000)},
			},
			want: orderability.CheckResult{Reason: orderability.ReasonItemUnavailable},
		},
		{
			name: "no size available",
			menu: orderability.Menu{
				Item:  sizedItem(),
				Sizes: []orderability.Size{{ID: uuid.New(), ItemID: itemID, PriceVND: 30000, Available: false}},
			},
			want: orderability.CheckResult{Reason: orderability.ReasonNoSizeAvailable},
		},
		{
			name: "required group retired returns group id",
			menu: orderability.Menu{
				Item:   baseItem(),
				Groups: []orderability.Group{{ID: g1, MinSelections: 1, MaxSelections: 1, Retired: true}},
			},
			want: orderability.CheckResult{Reason: orderability.ReasonGroupRetired, GroupID: g1},
		},
		{
			name: "required group unsatisfiable returns group id",
			menu: orderability.Menu{
				Item:   baseItem(),
				Groups: []orderability.Group{{ID: g2, MinSelections: 2, MaxSelections: 3}},
				Options: map[uuid.UUID][]orderability.Option{
					g2: {{ID: uuid.New(), GroupID: g2, Available: true}},
				},
			},
			want: orderability.CheckResult{Reason: orderability.ReasonGroupUnsatisfiable, GroupID: g2},
		},
		{
			name: "optional retired group skipped before required unsatisfiable group",
			menu: orderability.Menu{
				Item: baseItem(),
				Groups: []orderability.Group{
					{ID: g0, MinSelections: 0, MaxSelections: 1, Retired: true},
					{ID: g2, MinSelections: 2, MaxSelections: 3},
				},
				Options: map[uuid.UUID][]orderability.Option{
					g2: {{ID: uuid.New(), GroupID: g2, Available: true}},
				},
			},
			want: orderability.CheckResult{Reason: orderability.ReasonGroupUnsatisfiable, GroupID: g2},
		},
		{
			name: "two broken required groups returns first in caller order",
			menu: orderability.Menu{
				Item: baseItem(),
				Groups: []orderability.Group{
					{ID: g1, MinSelections: 1, MaxSelections: 1},
					{ID: g2, MinSelections: 1, MaxSelections: 1, Retired: true},
				},
				Options: map[uuid.UUID][]orderability.Option{
					g1: {{ID: uuid.New(), GroupID: g1, Available: false}},
				},
			},
			want: orderability.CheckResult{Reason: orderability.ReasonGroupUnsatisfiable, GroupID: g1},
		},
		{
			name: "item unavailable precedes retired required group",
			menu: orderability.Menu{
				Item:   orderability.Item{ID: itemID, Available: false, PriceVND: int64Ptr(25000)},
				Groups: []orderability.Group{{ID: g1, MinSelections: 1, MaxSelections: 1, Retired: true}},
			},
			want: orderability.CheckResult{Reason: orderability.ReasonItemUnavailable, GroupID: uuid.Nil},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := orderability.CheckDetail(tt.menu)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, got.Reason, orderability.Check(tt.menu))
		})
	}
}
