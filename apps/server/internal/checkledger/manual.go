package checkledger

import (
	"context"
	"fmt"
	"strings"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
)

// ManualInput is the staff-supplied manual discount to attach to a Check or
// one of its Committed Items. Reason is trimmed before storage.
type ManualInput struct {
	Kind   string
	Value  int64
	Reason string
}

// SetBillDiscount replaces every manual bill discount row on an unlocked Check
// and reprices it.
func (c *Check) SetBillDiscount(ctx context.Context, in ManualInput, by Evidence) error {
	if c.locked {
		return fmt.Errorf("%w: check %s", ErrDiscountsLocked, c.id)
	}
	if err := c.q.DeleteCheckManualDiscounts(ctx, c.id); err != nil {
		return fmt.Errorf("delete manual bill discounts of check %s: %w", c.id, err)
	}
	if err := c.q.InsertCheckManualDiscount(ctx, sqlc.InsertCheckManualDiscountParams{
		CheckID:              c.id,
		Kind:                 in.Kind,
		Value:                in.Value,
		Reason:               strings.TrimSpace(in.Reason),
		StaffIdentityID:      by.StaffID,
		StaffAccessSessionID: by.AccessSessionID,
		CreatedAt:            by.At,
	}); err != nil {
		return fmt.Errorf("insert manual bill discount of check %s: %w", c.id, err)
	}
	return c.Reprice(ctx)
}

// ClearBillDiscount removes every manual bill discount row on an unlocked Check
// and reprices it.
func (c *Check) ClearBillDiscount(ctx context.Context) error {
	if c.locked {
		return fmt.Errorf("%w: check %s", ErrDiscountsLocked, c.id)
	}
	if err := c.q.DeleteCheckManualDiscounts(ctx, c.id); err != nil {
		return fmt.Errorf("delete manual bill discounts of check %s: %w", c.id, err)
	}
	return c.Reprice(ctx)
}

// SetLineDiscount sets or replaces the manual discount of a Committed Item on
// an unlocked Check and reprices the Check.
func (c *Check) SetLineDiscount(ctx context.Context, committedItemID uuid.UUID, in ManualInput, by Evidence) error {
	if c.locked {
		return fmt.Errorf("%w: check %s", ErrDiscountsLocked, c.id)
	}
	if err := c.ensureCommittedItem(ctx, committedItemID); err != nil {
		return err
	}
	if err := c.q.UpsertLineManualDiscount(ctx, sqlc.UpsertLineManualDiscountParams{
		CommittedItemID:      committedItemID,
		Kind:                 in.Kind,
		Value:                in.Value,
		Reason:               strings.TrimSpace(in.Reason),
		StaffIdentityID:      by.StaffID,
		StaffAccessSessionID: by.AccessSessionID,
		CreatedAt:            by.At,
	}); err != nil {
		return fmt.Errorf("upsert manual line discount of item %s on check %s: %w", committedItemID, c.id, err)
	}
	return c.Reprice(ctx)
}

// ClearLineDiscount removes the manual discount of a Committed Item on an
// unlocked Check and reprices the Check.
func (c *Check) ClearLineDiscount(ctx context.Context, committedItemID uuid.UUID) error {
	if c.locked {
		return fmt.Errorf("%w: check %s", ErrDiscountsLocked, c.id)
	}
	if err := c.ensureCommittedItem(ctx, committedItemID); err != nil {
		return err
	}
	if err := c.q.DeleteLineManualDiscount(ctx, committedItemID); err != nil {
		return fmt.Errorf("delete manual line discount of item %s on check %s: %w", committedItemID, c.id, err)
	}
	return c.Reprice(ctx)
}

// AttachNewLineDiscount copies a manual discount from a draft line onto a
// newly inserted Committed Item before Check.AddLines prices it. Unlike
// SetLineDiscount it does not require the Check to be unlocked, because a new
// line committed onto a locked Check may still carry its own line discount.
func AttachNewLineDiscount(ctx context.Context, q *sqlc.Queries,
	committedItemID uuid.UUID, in ManualInput, by Evidence,
) error {
	if err := q.UpsertLineManualDiscount(ctx, sqlc.UpsertLineManualDiscountParams{
		CommittedItemID:      committedItemID,
		Kind:                 in.Kind,
		Value:                in.Value,
		Reason:               strings.TrimSpace(in.Reason),
		StaffIdentityID:      by.StaffID,
		StaffAccessSessionID: by.AccessSessionID,
		CreatedAt:            by.At,
	}); err != nil {
		return fmt.Errorf("attach manual line discount to item %s: %w", committedItemID, err)
	}
	return nil
}

func (c *Check) ensureCommittedItem(ctx context.Context, committedItemID uuid.UUID) error {
	belongs, err := c.q.CheckHasCommittedItem(ctx, sqlc.CheckHasCommittedItemParams{
		CheckID:         c.id,
		CommittedItemID: committedItemID,
	})
	if err != nil {
		return fmt.Errorf("check ownership of item %s on check %s: %w", committedItemID, c.id, err)
	}
	if !belongs {
		return fmt.Errorf("%w: committed item %s is not on check %s", ErrInvariant, committedItemID, c.id)
	}
	return nil
}
