package checkledger

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
)

// EventSettled is the audit event every settlement writes.
const EventSettled = "CHECK_SETTLED"

// settledAudit is the one CHECK_SETTLED payload. check_id is what links the
// event to its Service Session (ADR-073). The charge before is the one the
// command found; a Payment changes no charge, so both are then equal.
type settledAudit struct {
	CheckID             uuid.UUID   `json:"check_id"`
	SalesShiftID        uuid.UUID   `json:"sales_shift_id"`
	ChargeBeforeVND     int64       `json:"charge_before_vnd"`
	ChargeAfterVND      int64       `json:"charge_after_vnd"`
	PaymentID           *uuid.UUID  `json:"payment_id,omitempty"`
	ChargeAdjustmentIDs []uuid.UUID `json:"charge_adjustment_ids,omitempty"`
}

// PaymentRecorded tells the ledger the caller inserted a Payment. It fixes the
// Check's discounts and never recalculates them: the amount shown is the amount
// collected.
func (c *Check) PaymentRecorded(ctx context.Context, paymentID uuid.UUID, at time.Time) error {
	if err := c.lockDiscounts(ctx, at); err != nil {
		return err
	}
	if _, err := c.read(ctx); err != nil {
		return err
	}
	c.paymentID = &paymentID
	return nil
}

// PaymentVoided tells the ledger the caller inserted a Payment Void. A SETTLED
// Check left with a balance reopens, and PaymentVoided reports it. Its discounts
// stay locked.
func (c *Check) PaymentVoided(ctx context.Context) (reopened bool, err error) {
	if _, err := c.read(ctx); err != nil {
		return false, err
	}
	if c.state != StateSettled || c.financials.Covered() {
		return false, nil
	}
	if err := c.q.ReopenCheckAfterPaymentVoid(ctx, c.id); err != nil {
		return false, fmt.Errorf("reopen check %s: %w", c.id, err)
	}
	c.state = StateOpen
	return true, nil
}

// SettleIfCovered settles an OPEN Check with nothing left to pay, which locks
// its discounts, and writes CHECK_SETTLED. Any other Check is left alone: a
// SETTLED one keeps its first evidence. Call it once, after the command's last
// change to the Check.
func (c *Check) SettleIfCovered(ctx context.Context, by Evidence) error {
	if c.unpriced {
		return fmt.Errorf("%w: check %s was not repriced", ErrInvariant, c.id)
	}
	if !c.Covered() {
		return nil
	}
	if by.ShiftID == uuid.Nil {
		return fmt.Errorf("settle check %s: no sales shift given", c.id)
	}
	valid := func(id uuid.UUID) uuid.NullUUID { return uuid.NullUUID{UUID: id, Valid: true} }
	if err := c.q.SettleCheck(ctx, sqlc.SettleCheckParams{
		ID:                          c.id,
		SettledAt:                   sql.NullTime{Time: by.At, Valid: true},
		SettledByStaffIdentityID:    valid(by.StaffID),
		SettledDuringSalesShiftID:   valid(by.ShiftID),
		SettledStaffAccessSessionID: valid(by.AccessSessionID),
	}); err != nil {
		return fmt.Errorf("settle check %s: %w", c.id, err)
	}
	c.state, c.locked = StateSettled, true

	details, err := json.Marshal(settledAudit{
		CheckID:             c.id,
		SalesShiftID:        by.ShiftID,
		ChargeBeforeVND:     c.openedChargeVND,
		ChargeAfterVND:      c.financials.ChargeVND,
		PaymentID:           c.paymentID,
		ChargeAdjustmentIDs: c.adjustmentIDs,
	})
	if err != nil {
		return fmt.Errorf("marshal %s audit details: %w", EventSettled, err)
	}
	if _, err := c.q.InsertAuditEvent(ctx, sqlc.InsertAuditEventParams{
		EventType:  EventSettled,
		ActorID:    valid(by.StaffID),
		SessionID:  valid(by.AccessSessionID),
		Details:    details,
		OccurredAt: by.At,
	}); err != nil {
		return fmt.Errorf("insert %s audit event: %w", EventSettled, err)
	}
	return nil
}
