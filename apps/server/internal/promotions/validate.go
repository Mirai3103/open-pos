package promotions

import (
	"bytes"
	"cmp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Mirai3103/open-pos/apps/server/internal/discount"
	"github.com/google/uuid"
)

const (
	maxNameRunes = 80
	minutesInDay = 24 * 60
)

// CampaignFields is the editable part of a Campaign. Dates are YYYY-MM-DD; a
// blank EndsOn leaves the Campaign open-ended.
type CampaignFields struct {
	Name     string `json:"name"`
	StartsOn string `json:"starts_on"`
	EndsOn   string `json:"ends_on,omitempty"`
	Enabled  bool   `json:"enabled"`
}

// Window is one weekly time window. Weekday is the ISO weekday (1 is Monday).
// Minutes count from midnight; the end is excluded and may be 1440.
type Window struct {
	Weekday     int `json:"weekday"`
	StartMinute int `json:"start_minute"`
	EndMinute   int `json:"end_minute"`
}

// PromotionFields is the editable part of a Promotion. Blank dates follow the
// Campaign; no windows means all day, every day.
type PromotionFields struct {
	Name           string      `json:"name"`
	Enabled        bool        `json:"enabled"`
	Scope          string      `json:"scope" enums:"ITEM,BILL"`
	Kind           string      `json:"kind" enums:"PERCENT,FIXED"`
	Value          int64       `json:"value"`
	MaxDiscountVND *int64      `json:"max_discount_vnd,omitempty"`
	WholeMenu      bool        `json:"whole_menu"`
	CategoryIDs    []uuid.UUID `json:"category_ids"`
	MenuItemIDs    []uuid.UUID `json:"menu_item_ids"`
	MinBillVND     *int64      `json:"min_bill_vnd,omitempty"`
	MaxBillVND     *int64      `json:"max_bill_vnd,omitempty"`
	StartsOn       string      `json:"starts_on,omitempty"`
	EndsOn         string      `json:"ends_on,omitempty"`
	Windows        []Window    `json:"windows"`
}

// CampaignInput creates or replaces a Campaign.
type CampaignInput struct {
	RequestID uuid.UUID `json:"request_id"`
	CampaignFields
}

// PromotionInput creates or replaces a Promotion.
type PromotionInput struct {
	RequestID uuid.UUID `json:"request_id"`
	PromotionFields
}

// ArchiveInput archives a Campaign or a Promotion.
type ArchiveInput struct {
	RequestID uuid.UUID `json:"request_id"`
}

// SetEnabledInput switches a Campaign or a Promotion on or off and changes
// nothing else. Enabled is a pointer so an omitted value is refused, not read
// as "off".
type SetEnabledInput struct {
	RequestID uuid.UUID `json:"request_id"`
	Enabled   *bool     `json:"enabled" validate:"required"`
}

// IdempotencyKey implements httpx.CommandBody.
func (i SetEnabledInput) IdempotencyKey() uuid.UUID { return i.RequestID }

// IdempotencyKey implements httpx.CommandBody.
func (i CampaignInput) IdempotencyKey() uuid.UUID { return i.RequestID }

// IdempotencyKey implements httpx.CommandBody.
func (i PromotionInput) IdempotencyKey() uuid.UUID { return i.RequestID }

// IdempotencyKey implements httpx.CommandBody.
func (i ArchiveInput) IdempotencyKey() uuid.UUID { return i.RequestID }

// NormalizeCampaign trims and validates a Campaign.
func NormalizeCampaign(f CampaignFields) (CampaignFields, error) {
	f.Name = strings.TrimSpace(f.Name)
	if !validName(f.Name) {
		return f, ErrNameInvalid
	}
	// Dates in YYYY-MM-DD order as strings.
	if !validDate(f.StartsOn) || (f.EndsOn != "" && (!validDate(f.EndsOn) || f.EndsOn < f.StartsOn)) {
		return f, ErrDatesInvalid
	}
	return f, nil
}

// NormalizePromotion trims, validates and canonicalizes a Promotion: targets
// are deduplicated and sorted, windows sorted, and targets that cannot apply
// (on a BILL Promotion, or beside the whole menu) are dropped. It does not
// check that targets exist or that dates lie within the Campaign.
func NormalizePromotion(f PromotionFields) (PromotionFields, error) {
	f.Name = strings.TrimSpace(f.Name)
	if !validName(f.Name) {
		return f, ErrNameInvalid
	}
	if !validValue(f) {
		return f, ErrValueInvalid
	}

	if f.Scope == string(discount.ScopeBill) {
		f.WholeMenu = false
	}
	if f.Scope == string(discount.ScopeBill) || f.WholeMenu {
		f.CategoryIDs, f.MenuItemIDs = nil, nil
	}
	f.CategoryIDs, f.MenuItemIDs = sortedIDs(f.CategoryIDs), sortedIDs(f.MenuItemIDs)
	if f.Scope == string(discount.ScopeItem) && !f.WholeMenu &&
		len(f.CategoryIDs) == 0 && len(f.MenuItemIDs) == 0 {
		return f, ErrTargetRequired
	}

	if (f.MinBillVND != nil && *f.MinBillVND < 0) || (f.MaxBillVND != nil && *f.MaxBillVND < 0) ||
		(f.MinBillVND != nil && f.MaxBillVND != nil && *f.MinBillVND > *f.MaxBillVND) {
		return f, ErrBillRangeInvalid
	}
	if (f.StartsOn != "" && !validDate(f.StartsOn)) || (f.EndsOn != "" && !validDate(f.EndsOn)) ||
		(f.StartsOn != "" && f.EndsOn != "" && f.EndsOn < f.StartsOn) {
		return f, ErrDatesInvalid
	}

	windows := append([]Window{}, f.Windows...)
	slices.SortFunc(windows, func(a, b Window) int {
		return cmp.Or(cmp.Compare(a.Weekday, b.Weekday), cmp.Compare(a.StartMinute, b.StartMinute))
	})
	for i, w := range windows {
		if w.Weekday < 1 || w.Weekday > 7 ||
			w.StartMinute < 0 || w.EndMinute > minutesInDay || w.EndMinute <= w.StartMinute ||
			(i > 0 && windows[i-1].Weekday == w.Weekday && w.StartMinute < windows[i-1].EndMinute) {
			return f, ErrWindowInvalid
		}
	}
	f.Windows = windows
	return f, nil
}

// withinCampaign reports whether a Promotion's own dates lie inside the
// Campaign's. Blank dates follow the Campaign.
func withinCampaign(p PromotionFields, c CampaignFields) bool {
	for _, date := range []string{p.StartsOn, p.EndsOn} {
		if date != "" && (date < c.StartsOn || (c.EndsOn != "" && date > c.EndsOn)) {
			return false
		}
	}
	return true
}

func validName(name string) bool {
	n := utf8.RuneCountInString(name)
	return n >= 1 && n <= maxNameRunes
}

func validDate(value string) bool {
	_, err := time.Parse(time.DateOnly, value)
	return err == nil
}

func validValue(f PromotionFields) bool {
	if f.Scope != string(discount.ScopeItem) && f.Scope != string(discount.ScopeBill) {
		return false
	}
	switch discount.Kind(f.Kind) {
	case discount.KindPercent:
		if f.Value < 1 || f.Value > 100 {
			return false
		}
	case discount.KindFixed:
		if f.Value < 1 {
			return false
		}
	default:
		return false
	}
	if f.MaxDiscountVND == nil {
		return true
	}
	return *f.MaxDiscountVND > 0 && f.Scope == string(discount.ScopeBill) &&
		f.Kind == string(discount.KindPercent)
}

// sortedIDs returns the distinct ids in order, never nil.
func sortedIDs(ids []uuid.UUID) []uuid.UUID {
	out := append([]uuid.UUID{}, ids...)
	slices.SortFunc(out, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
	return slices.Compact(out)
}
