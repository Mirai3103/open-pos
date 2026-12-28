// Package checkledger owns what a live Check owes. It is the only code that
// writes its charge, its discounts, its Charge Adjustments and its settlement,
// and the only Go implementation of the Check equation. Sales still marks a Check
// MERGED or ABANDONED, which ends its ledger.
//
// It is a leaf: it imports internal/discount for the calculation and the sqlc
// adapter, and no slice. It takes no lock. Every function here requires the
// caller to hold the Check's row lock, taken by an earlier statement of the same
// transaction, so lock order stays the caller's (ADR-030, ADR-031).
package checkledger

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
)

// The Check states money can move in. A MERGED or ABANDONED Check has none.
const (
	StateOpen    = "OPEN"
	StateSettled = "SETTLED"
)

// ErrDiscountsLocked refuses to rearrange a Check whose discounts are fixed.
var ErrDiscountsLocked = errors.New("check discounts are locked")

// Evidence is who changes a Check, in which open Sales Shift, and when.
type Evidence struct {
	StaffID         uuid.UUID
	AccessSessionID uuid.UUID
	ShiftID         uuid.UUID
	At              time.Time
}

// Check is one locked Check, for the length of one command.
type Check struct {
	q          *sqlc.Queries
	id         uuid.UUID
	state      string
	locked     bool
	unpriced   bool
	financials Financials

	// What a settlement audit reports.
	openedChargeVND int64
	paymentID       *uuid.UUID
	adjustmentIDs   []uuid.UUID
}

// Open reads a locked Check's money and verifies its stored charge, so that no
// command builds on a drifted one.
func Open(ctx context.Context, q *sqlc.Queries, checkID uuid.UUID) (*Check, error) {
	c := &Check{q: q, id: checkID}
	storedVND, err := c.read(ctx)
	if err != nil {
		return nil, err
	}
	if c.state != StateOpen && c.state != StateSettled {
		return nil, fmt.Errorf("%w: check %s is %s", ErrInvariant, checkID, c.state)
	}
	if storedVND != c.financials.ChargeVND {
		slog.Error("check charge does not match its allocations, discounts and adjustments",
			"check_id", checkID, "stored_charge_vnd", storedVND,
			"computed_charge_vnd", c.financials.ChargeVND)
		return nil, fmt.Errorf("%w: check %s stored %d, computed %d",
			ErrInvariant, checkID, storedVND, c.financials.ChargeVND)
	}
	c.openedChargeVND = storedVND
	return c, nil
}

// ID returns the Check's id.
func (c *Check) ID() uuid.UUID { return c.id }

// Financials returns the Check's money after the last change.
func (c *Check) Financials() Financials { return c.financials }

// DiscountsLocked reports whether the Check's discounts are fixed.
func (c *Check) DiscountsLocked() bool { return c.locked }

// Covered reports whether SettleIfCovered would settle the Check.
func (c *Check) Covered() bool { return c.state == StateOpen && c.financials.Covered() }

// AddLines charges the Check for Charge Allocations the caller just inserted. A
// locked Check keeps its discounts and only the new lines are judged; any other
// is recalculated whole.
func (c *Check) AddLines(ctx context.Context, allocationIDs []uuid.UUID) error {
	if c.locked {
		if err := discountNewLines(ctx, c.q, c.id, allocationIDs); err != nil {
			return err
		}
	}
	return c.Reprice(ctx)
}

// Unprice removes the discounts of an unlocked Check so that the caller can
// rewrite its Charge Allocations. Reprice it afterwards, or mark it MERGED.
func (c *Check) Unprice(ctx context.Context) error {
	if c.locked {
		return fmt.Errorf("%w: check %s", ErrDiscountsLocked, c.id)
	}
	if err := c.q.DeleteCheckDiscounts(ctx, c.id); err != nil {
		return fmt.Errorf("delete discounts of check %s: %w", c.id, err)
	}
	c.unpriced = true
	return nil
}

// TakeDiscounts hands every discount of from to this Check unchanged, and locks
// this Check. The caller moves the Charge Allocations and live Charge Adjustments
// they fall on, then calls Reprice.
func (c *Check) TakeDiscounts(ctx context.Context, from *Check, at time.Time) error {
	if err := c.q.MoveCheckDiscounts(ctx, sqlc.MoveCheckDiscountsParams{
		FromCheckID: from.id, ToCheckID: c.id,
	}); err != nil {
		return fmt.Errorf("move discounts of check %s: %w", from.id, err)
	}
	if err := c.q.MoveCheckManualDiscounts(ctx, sqlc.MoveCheckManualDiscountsParams{
		FromCheckID: from.id, ToCheckID: c.id,
	}); err != nil {
		return fmt.Errorf("move manual discounts of check %s: %w", from.id, err)
	}
	if err := c.lockDiscounts(ctx, at); err != nil {
		return err
	}
	c.unpriced = true
	return nil
}

// Reprice recalculates the discounts of an unlocked Check, then derives and
// stores the charge from the Check's facts. The charge may rise.
func (c *Check) Reprice(ctx context.Context) error {
	if !c.locked {
		if err := replaceDiscounts(ctx, c.q, c.id); err != nil {
			return err
		}
	}
	if _, err := c.read(ctx); err != nil {
		return err
	}
	if err := c.q.SetCheckCharge(ctx, sqlc.SetCheckChargeParams{
		ID: c.id, ChargeVnd: c.financials.ChargeVND,
	}); err != nil {
		return fmt.Errorf("store charge of check %s: %w", c.id, err)
	}
	c.unpriced = false
	return nil
}

func (c *Check) lockDiscounts(ctx context.Context, at time.Time) error {
	if err := c.q.LockCheckDiscounts(ctx, sqlc.LockCheckDiscountsParams{ID: c.id, LockedAt: at}); err != nil {
		return fmt.Errorf("lock discounts of check %s: %w", c.id, err)
	}
	c.locked = true
	return nil
}

// read refreshes the Check from its facts and returns the stored charge.
func (c *Check) read(ctx context.Context) (int64, error) {
	row, err := c.q.GetCheckLedger(ctx, c.id)
	if err != nil {
		return 0, fmt.Errorf("read ledger of check %s: %w", c.id, err)
	}
	if row.MismatchedVoids != 0 {
		return 0, fmt.Errorf("%w: check %s has %d void(s) that differ from their payment",
			ErrInvariant, c.id, row.MismatchedVoids)
	}
	financials, err := Compute(Terms{
		BaseChargeVND:      row.BaseChargeVnd,
		DiscountVND:        row.DiscountVnd,
		LiveAdjustmentVND:  row.LiveAdjustmentVnd,
		OriginalPaymentVND: row.OriginalPaymentVnd,
		VoidedPaymentVND:   row.VoidedPaymentVnd,
		CompletedRefundVND: row.CompletedRefundVnd,
	})
	if err != nil {
		return 0, fmt.Errorf("check %s: %w", c.id, err)
	}
	c.state, c.locked, c.financials = row.State, row.DiscountsLocked, financials
	return row.ChargeVnd, nil
}
