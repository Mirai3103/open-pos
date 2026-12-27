package promotions_test

import (
	"strings"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/promotions"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func ptr[T any](v T) *T { return &v }

func itemFields() promotions.PromotionFields {
	return promotions.PromotionFields{
		Name: "Cà phê -20%", Enabled: true, Scope: "ITEM", Kind: "PERCENT", Value: 20, WholeMenu: true,
	}
}

func billFields() promotions.PromotionFields {
	return promotions.PromotionFields{
		Name: "Bill lớn -10%", Enabled: true, Scope: "BILL", Kind: "PERCENT", Value: 10,
		MaxDiscountVND: ptr[int64](50000), MinBillVND: ptr[int64](150000), MaxBillVND: ptr[int64](500000),
	}
}

func window(day, start, end int) promotions.Window {
	return promotions.Window{Weekday: day, StartMinute: start, EndMinute: end}
}

func TestNormalizePromotionRejects(t *testing.T) {
	cases := []struct {
		name   string
		base   func() promotions.PromotionFields
		mutate func(*promotions.PromotionFields)
		want   error
	}{
		{"blank name", itemFields, func(f *promotions.PromotionFields) { f.Name = "  " }, promotions.ErrNameInvalid},
		{"long name", itemFields, func(f *promotions.PromotionFields) { f.Name = strings.Repeat("ă", 81) }, promotions.ErrNameInvalid},
		{"unknown scope", itemFields, func(f *promotions.PromotionFields) { f.Scope = "X" }, promotions.ErrValueInvalid},
		{"unknown kind", itemFields, func(f *promotions.PromotionFields) { f.Kind = "X" }, promotions.ErrValueInvalid},
		{"percent over 100", itemFields, func(f *promotions.PromotionFields) { f.Value = 101 }, promotions.ErrValueInvalid},
		{"zero fixed", itemFields, func(f *promotions.PromotionFields) { f.Kind, f.Value = "FIXED", 0 }, promotions.ErrValueInvalid},
		{"cap on item", itemFields, func(f *promotions.PromotionFields) { f.MaxDiscountVND = ptr[int64](1000) }, promotions.ErrValueInvalid},
		{"cap on fixed bill", billFields, func(f *promotions.PromotionFields) { f.Kind = "FIXED" }, promotions.ErrValueInvalid},
		{"zero cap", billFields, func(f *promotions.PromotionFields) { f.MaxDiscountVND = ptr[int64](0) }, promotions.ErrValueInvalid},
		{"no target", itemFields, func(f *promotions.PromotionFields) { f.WholeMenu = false }, promotions.ErrTargetRequired},
		{"negative minimum", billFields, func(f *promotions.PromotionFields) { f.MinBillVND = ptr[int64](-1) }, promotions.ErrBillRangeInvalid},
		{"negative maximum", billFields, func(f *promotions.PromotionFields) { f.MinBillVND, f.MaxBillVND = nil, ptr[int64](-1) }, promotions.ErrBillRangeInvalid},
		{"inverted range", billFields, func(f *promotions.PromotionFields) { f.MaxBillVND = ptr[int64](1) }, promotions.ErrBillRangeInvalid},
		{"malformed date", itemFields, func(f *promotions.PromotionFields) { f.StartsOn = "01/01/2027" }, promotions.ErrDatesInvalid},
		{"inverted dates", itemFields, func(f *promotions.PromotionFields) { f.StartsOn, f.EndsOn = "2027-02-02", "2027-02-01" }, promotions.ErrDatesInvalid},
		{"weekday", itemFields, func(f *promotions.PromotionFields) { f.Windows = []promotions.Window{window(8, 0, 60)} }, promotions.ErrWindowInvalid},
		{"crosses midnight", itemFields, func(f *promotions.PromotionFields) { f.Windows = []promotions.Window{window(1, 1320, 60)} }, promotions.ErrWindowInvalid},
		{"end past 24:00", itemFields, func(f *promotions.PromotionFields) { f.Windows = []promotions.Window{window(1, 0, 1441)} }, promotions.ErrWindowInvalid},
		{"overlap", itemFields, func(f *promotions.PromotionFields) {
			f.Windows = []promotions.Window{window(3, 840, 960), window(3, 660, 900)}
		}, promotions.ErrWindowInvalid},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := tc.base()
			tc.mutate(&f)
			_, err := promotions.NormalizePromotion(f)
			require.ErrorIs(t, err, tc.want)
		})
	}
}

func TestNormalizePromotionCanonicalizes(t *testing.T) {
	a, b := uuid.MustParse("00000000-0000-0000-0000-00000000000a"), uuid.MustParse("00000000-0000-0000-0000-00000000000b")
	f := itemFields()
	f.Name = "  Giờ vàng "
	f.WholeMenu = false
	f.CategoryIDs = []uuid.UUID{b, a, b}
	f.Windows = []promotions.Window{window(3, 900, 1440), window(3, 660, 900), window(1, 0, 60)}
	got, err := promotions.NormalizePromotion(f)
	require.NoError(t, err)
	assert.Equal(t, "Giờ vàng", got.Name)
	assert.Equal(t, []uuid.UUID{a, b}, got.CategoryIDs)
	assert.Equal(t, []uuid.UUID{}, got.MenuItemIDs)
	assert.Equal(t, []promotions.Window{window(1, 0, 60), window(3, 660, 900), window(3, 900, 1440)}, got.Windows)

	// Targets mean nothing on a BILL Promotion or beside the whole menu.
	bill := billFields()
	bill.WholeMenu, bill.CategoryIDs, bill.MenuItemIDs = true, []uuid.UUID{a}, []uuid.UUID{b}
	got, err = promotions.NormalizePromotion(bill)
	require.NoError(t, err)
	assert.False(t, got.WholeMenu)
	assert.Empty(t, got.CategoryIDs)
	assert.Empty(t, got.MenuItemIDs)
}

func TestNormalizeCampaign(t *testing.T) {
	ok := promotions.CampaignFields{Name: " Khai trương ", StartsOn: "2027-01-01", EndsOn: "2027-01-01", Enabled: true}
	got, err := promotions.NormalizeCampaign(ok)
	require.NoError(t, err)
	assert.Equal(t, "Khai trương", got.Name)

	for name, tc := range map[string]struct {
		in   promotions.CampaignFields
		want error
	}{
		"blank name":     {promotions.CampaignFields{StartsOn: "2027-01-01"}, promotions.ErrNameInvalid},
		"no start":       {promotions.CampaignFields{Name: "a"}, promotions.ErrDatesInvalid},
		"end before":     {promotions.CampaignFields{Name: "a", StartsOn: "2027-01-02", EndsOn: "2027-01-01"}, promotions.ErrDatesInvalid},
		"not a real day": {promotions.CampaignFields{Name: "a", StartsOn: "2027-02-30"}, promotions.ErrDatesInvalid},
	} {
		_, err := promotions.NormalizeCampaign(tc.in)
		assert.ErrorIs(t, err, tc.want, name)
	}
}

func TestCampaignStatus(t *testing.T) {
	const today = "2027-01-15"
	f := func(enabled bool, start, end string) promotions.CampaignFields {
		return promotions.CampaignFields{Enabled: enabled, StartsOn: start, EndsOn: end}
	}
	assert.Equal(t, "ARCHIVED", promotions.CampaignStatus(f(false, today, ""), true, today))
	assert.Equal(t, "DISABLED", promotions.CampaignStatus(f(false, "2027-02-01", ""), false, today))
	assert.Equal(t, "UPCOMING", promotions.CampaignStatus(f(true, "2027-01-16", ""), false, today))
	assert.Equal(t, "ENDED", promotions.CampaignStatus(f(true, "2027-01-01", "2027-01-14"), false, today))
	assert.Equal(t, "RUNNING", promotions.CampaignStatus(f(true, today, today), false, today))
	assert.Equal(t, "RUNNING", promotions.CampaignStatus(f(true, "2027-01-01", ""), false, today))
}
