// Package discount calculates Promotion discounts in whole VND and loads
// effective Promotions and Check lines. It writes nothing: internal/checkledger
// owns every discount write. Callers pass lines in (created_at, id) order,
// which breaks allocation ties.
package discount

import (
	"bytes"
	"errors"
	"math"
	"time"

	"github.com/google/uuid"
)

// Scope is what a Promotion discounts.
type Scope string

const (
	ScopeItem Scope = "ITEM"
	ScopeBill Scope = "BILL"
)

// Kind is how a Promotion's Value is read.
type Kind string

const (
	KindPercent Kind = "PERCENT"
	KindFixed   Kind = "FIXED"
)

// ManualItemName and ManualBillName are the stored and displayed names for
// manual line and bill discounts.
const (
	ManualItemName = "Giảm giá"
	ManualBillName = "Chiết khấu đơn"
)

// Manual is a staff-applied discount on one line or the whole bill.
type Manual struct {
	Kind      Kind
	Value     int64 // percent 1..100, or whole VND
	StaffID   uuid.UUID
	Reason    string
	EnteredAt time.Time
}

// ErrInvalidAmount reports a negative line amount or one that overflows int64.
var ErrInvalidAmount = errors.New("discount: amount is negative or overflows")

// Promotion is one effective discount rule. Callers pass only enabled,
// unarchived Promotions of enabled, unarchived Campaigns.
type Promotion struct {
	ID, CampaignID         uuid.UUID
	CampaignName, Name     string
	Scope                  Scope
	Kind                   Kind
	Value                  int64  // percent 1..100, or VND
	MaxDiscountVND         *int64 // BILL percent only
	MinBillVND, MaxBillVND *int64 // inclusive, tested on the Subtotal
	WholeMenu              bool
	CategoryIDs            map[uuid.UUID]struct{}
	MenuItemIDs            map[uuid.UUID]struct{}
	From                   Date // effective: Campaign dates narrowed by Promotion dates
	To                     *Date
	Windows                []Window
	CreatedAt              time.Time
}

// Line is one Charge Allocation as the engine sees it.
type Line struct {
	AllocationID, MenuItemID uuid.UUID
	CategoryID               uuid.NullUUID
	UnitPriceVND             int64
	Quantity                 int32 // charged units that may be discounted
	CompedQuantity           int32 // counts toward Subtotal only
	EligibleAt               time.Time
	Manual                   *Manual
}

// Share is the part of one discount that falls on one Charge Allocation.
type Share struct {
	AllocationID uuid.UUID
	AmountVND    int64
}

// Applied is one Promotion or manual discount and its allocation. For a manual
// entry Promotion holds only Scope, Kind, Value and Name.
type Applied struct {
	Promotion Promotion
	Manual    *Manual
	AmountVND int64
	Shares    []Share
}

// Result lists ITEM Promotions, manual line discounts (in line order), at most
// one BILL Promotion, then manual bill discounts in the given order.
type Result struct {
	SubtotalVND, DiscountVND int64
	Applied                  []Applied
}

// Evaluate picks the best ITEM Promotion for each line at its EligibleAt,
// applies manual line discounts on what remains per unit, picks the best BILL
// Promotion at billAt, then applies bills in order on what remains.
func Evaluate(lines []Line, promotions []Promotion, billAt time.Time, bills []Manual) (Result, error) {
	subtotal, err := Subtotal(lines)
	if err != nil {
		return Result{}, err
	}
	result := Result{SubtotalVND: subtotal}
	result.Applied = itemDiscounts(lines, promotions, subtotal)

	itemShares := make(map[uuid.UUID]int64, len(lines))
	for _, applied := range result.Applied {
		result.DiscountVND += applied.AmountVND
		for _, share := range applied.Shares {
			itemShares[share.AllocationID] += share.AmountVND
		}
	}

	var net int64
	nets := make([]int64, len(lines))
	for i, line := range lines {
		nets[i] = line.UnitPriceVND*int64(line.Quantity) - itemShares[line.AllocationID]
		net += nets[i]
	}

	if bill, amount, ok := best(promotions, ScopeBill, subtotal, func(p Promotion) int64 {
		if !p.ActiveAt(billAt) {
			return 0
		}
		return billAmount(p, net)
	}); ok {
		applied, nextNet := applyBill(lines, nets, net, bill, nil, amount)
		net = nextNet
		result.DiscountVND += amount
		result.Applied = append(result.Applied, applied)
	}

	for _, b := range bills {
		if net <= 0 {
			break
		}
		manual := b
		p := Promotion{Scope: ScopeBill, Kind: manual.Kind, Value: manual.Value, Name: ManualBillName}
		amount := unitAmount(p, net)
		if amount <= 0 {
			continue
		}
		applied, nextNet := applyBill(lines, nets, net, p, &manual, amount)
		net = nextNet
		result.DiscountVND += amount
		result.Applied = append(result.Applied, applied)
	}
	return result, nil
}

func applyBill(lines []Line, nets []int64, net int64, p Promotion, manual *Manual, amount int64) (Applied, int64) {
	applied := Applied{Promotion: p, Manual: manual, AmountVND: amount}
	shares := allocate(amount, net, nets)
	for i, line := range lines {
		if shares[i] > 0 {
			nets[i] -= shares[i]
			applied.Shares = append(applied.Shares, Share{line.AllocationID, shares[i]})
		}
	}
	return applied, net - amount
}

// EvaluateItems applies ITEM Promotions followed by manual line discounts to
// lines, testing bill bounds on the given Subtotal. It serves lines added to a
// Check whose discounts are locked.
func EvaluateItems(lines []Line, promotions []Promotion, subtotalVND int64) ([]Applied, error) {
	if _, err := Subtotal(lines); err != nil {
		return nil, err
	}
	return itemDiscounts(lines, promotions, subtotalVND), nil
}

// Subtotal is the menu-price total including comped units. It bounds every
// later sum and product over the lines, so only it checks for overflow.
func Subtotal(lines []Line) (int64, error) {
	var total int64
	for _, line := range lines {
		if line.UnitPriceVND < 0 || line.Quantity < 0 || line.CompedQuantity < 0 {
			return 0, ErrInvalidAmount
		}
		units := int64(line.Quantity) + int64(line.CompedQuantity)
		if units > 0 && line.UnitPriceVND > (math.MaxInt64-total)/units {
			return 0, ErrInvalidAmount
		}
		total += line.UnitPriceVND * units
	}
	return total, nil
}

func itemDiscounts(lines []Line, promotions []Promotion, subtotal int64) []Applied {
	var result []Applied
	groups := make(map[uuid.UUID]int)
	promoAmounts := make([]int64, len(lines))
	for i, line := range lines {
		promotion, amount, ok := best(promotions, ScopeItem, subtotal, func(p Promotion) int64 {
			if !p.targets(line) || !p.ActiveAt(line.EligibleAt) {
				return 0
			}
			return unitAmount(p, line.UnitPriceVND) * int64(line.Quantity)
		})
		if !ok {
			continue
		}
		promoAmounts[i] = amount
		group, found := groups[promotion.ID]
		if !found {
			group = len(result)
			groups[promotion.ID] = group
			result = append(result, Applied{Promotion: promotion})
		}
		result[group].AmountVND += amount
		result[group].Shares = append(result[group].Shares, Share{line.AllocationID, amount})
	}
	for i, line := range lines {
		if line.Manual == nil || line.Quantity <= 0 {
			continue
		}
		promoUnit := promoAmounts[i] / int64(line.Quantity)
		remainingUnit := line.UnitPriceVND - promoUnit
		remainingLine := line.UnitPriceVND*int64(line.Quantity) - promoAmounts[i]
		if remainingUnit <= 0 || remainingLine <= 0 {
			continue
		}
		manual := *line.Manual
		p := Promotion{Scope: ScopeItem, Kind: manual.Kind, Value: manual.Value, Name: ManualItemName}
		amount := min(unitAmount(p, remainingUnit)*int64(line.Quantity), remainingLine)
		if amount <= 0 {
			continue
		}
		result = append(result, Applied{
			Promotion: p,
			Manual:    &manual,
			AmountVND: amount,
			Shares:    []Share{{line.AllocationID, amount}},
		})
	}
	return result
}

// best returns the Promotion of the scope giving the largest positive discount
// within its bill bounds. Ties go to the earliest created, then the lowest id.
func best(promotions []Promotion, scope Scope, subtotal int64, amountOf func(Promotion) int64) (Promotion, int64, bool) {
	var winner Promotion
	var largest int64
	for _, p := range promotions {
		if p.Scope != scope ||
			(p.MinBillVND != nil && subtotal < *p.MinBillVND) ||
			(p.MaxBillVND != nil && subtotal > *p.MaxBillVND) {
			continue
		}
		amount := amountOf(p)
		if amount <= 0 || amount < largest || (amount == largest && !p.precedes(winner)) {
			continue
		}
		winner, largest = p, amount
	}
	return winner, largest, largest > 0
}

func (p Promotion) precedes(other Promotion) bool {
	if order := p.CreatedAt.Compare(other.CreatedAt); order != 0 {
		return order < 0
	}
	return bytes.Compare(p.ID[:], other.ID[:]) < 0
}

func (p Promotion) targets(line Line) bool {
	if p.WholeMenu {
		return true
	}
	if _, ok := p.MenuItemIDs[line.MenuItemID]; ok {
		return true
	}
	if !line.CategoryID.Valid {
		return false
	}
	_, ok := p.CategoryIDs[line.CategoryID.UUID]
	return ok
}

func unitAmount(p Promotion, price int64) int64 {
	switch p.Kind {
	case KindPercent:
		return percentAmount(price, p.Value)
	case KindFixed:
		return min(p.Value, price)
	}
	return 0
}

func billAmount(p Promotion, net int64) int64 {
	amount := unitAmount(p, net)
	if p.Kind == KindPercent && p.MaxDiscountVND != nil {
		amount = min(amount, *p.MaxDiscountVND)
	}
	return amount
}
