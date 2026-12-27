package checkledger

import (
	"errors"
	"fmt"
)

// ErrInvariant reports stored facts that cannot satisfy the Check equation, or
// a stored charge that disagrees with it. That is a defect, never a business
// state: callers do not map it, so it surfaces as a logged 500.
var ErrInvariant = errors.New("check financials do not satisfy their invariant")

// Terms are the stored sums the Check equation is derived from.
type Terms struct {
	BaseChargeVND      int64
	DiscountVND        int64
	LiveAdjustmentVND  int64
	OriginalPaymentVND int64
	VoidedPaymentVND   int64
	CompletedRefundVND int64
}

// Financials is the live financial truth of one Check.
type Financials struct {
	// DiscountVND is the discount term, unchanged.
	DiscountVND int64
	// ChargeVND is the base charge less discounts and live adjustments.
	ChargeVND int64
	// ValidPaymentVND is the original Payment sum less voided Payments.
	ValidPaymentVND int64
	// EffectiveReceivedVND is valid receipt less completed live Refunds. Money
	// that has not moved, a pending Manual QR Refund, is not subtracted.
	EffectiveReceivedVND int64
	// BalanceVND is what the customer still owes.
	BalanceVND int64
	// PendingRefundVND is valid receipt in excess of the charge.
	PendingRefundVND int64
}

// Covered reports whether nothing is left to pay. It holds for a zero charge and
// for a Check that carries a pending Refund: money owed back is a separate
// obligation that closure enforces (ADR-017, ADR-044).
func (f Financials) Covered() bool { return f.BalanceVND == 0 }

// Compute derives the Check equation:
//
//	charge             = base charge - discounts - live adjustments
//	valid payment      = original payments - voided payments
//	effective received = valid payment - completed live refunds
//	balance            = max(charge - effective received, 0)
//	pending refund     = max(effective received - charge, 0)
//
// A negative term or an underflow returns ErrInvariant.
func Compute(in Terms) (Financials, error) {
	for _, term := range []struct {
		name string
		vnd  int64
	}{
		{"base charge", in.BaseChargeVND},
		{"discounts", in.DiscountVND},
		{"live adjustments", in.LiveAdjustmentVND},
		{"original payments", in.OriginalPaymentVND},
		{"voided payments", in.VoidedPaymentVND},
		{"completed refunds", in.CompletedRefundVND},
	} {
		if term.vnd < 0 {
			return Financials{}, fmt.Errorf("%w: %s %d is negative", ErrInvariant, term.name, term.vnd)
		}
	}
	// Each subtraction starts from a non-negative value, so none can overflow.
	charge := in.BaseChargeVND - in.DiscountVND
	if charge >= 0 {
		charge -= in.LiveAdjustmentVND
	}
	if charge < 0 {
		return Financials{}, fmt.Errorf("%w: discounts %d and live adjustments %d exceed base charge %d",
			ErrInvariant, in.DiscountVND, in.LiveAdjustmentVND, in.BaseChargeVND)
	}
	valid := in.OriginalPaymentVND - in.VoidedPaymentVND
	if valid < 0 {
		return Financials{}, fmt.Errorf("%w: voided payments %d exceed original payments %d",
			ErrInvariant, in.VoidedPaymentVND, in.OriginalPaymentVND)
	}
	received := valid - in.CompletedRefundVND
	if received < 0 {
		return Financials{}, fmt.Errorf("%w: completed refunds %d exceed valid receipt %d",
			ErrInvariant, in.CompletedRefundVND, valid)
	}
	return Financials{
		DiscountVND:          in.DiscountVND,
		ChargeVND:            charge,
		ValidPaymentVND:      valid,
		EffectiveReceivedVND: received,
		BalanceVND:           max(charge-received, 0),
		PendingRefundVND:     max(received-charge, 0),
	}, nil
}
