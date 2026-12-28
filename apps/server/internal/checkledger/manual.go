package checkledger

import (
	"context"
	"fmt"
	"math"
	"math/bits"
	"slices"
	"strings"
	"time"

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

// AttachNewBillDiscount copies a draft's bill discount onto a Check before
// Check.AddLines prices it. The caller has established that the Check is
// unlocked and has no bill discount of its own.
func AttachNewBillDiscount(ctx context.Context, q *sqlc.Queries,
	checkID uuid.UUID, in ManualInput, by Evidence,
) error {
	if err := q.InsertCheckManualDiscount(ctx, sqlc.InsertCheckManualDiscountParams{
		CheckID:              checkID,
		Kind:                 in.Kind,
		Value:                in.Value,
		Reason:               strings.TrimSpace(in.Reason),
		StaffIdentityID:      by.StaffID,
		StaffAccessSessionID: by.AccessSessionID,
		CreatedAt:            by.At,
	}); err != nil {
		return fmt.Errorf("attach manual bill discount to check %s: %w", checkID, err)
	}
	return nil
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

type billDiscountRow struct {
	kind                 string
	value                int64
	reason               string
	staffIdentityID      uuid.UUID
	staffAccessSessionID uuid.UUID
	createdAt            time.Time
	amountVND            int64
}

// ShareBillDiscounts carries c's manual bill discounts across a split onto to.
// Call before Unprice and before Reprice so current applied amounts are read
// intact.
//
// When toIsNew is true, PERCENT rows are copied verbatim to both Checks. In
// every other case (FIXED rows, or splitting into an existing Check), every
// affected row is converted to FIXED using its pre-split applied VND amount:
// source rows are split in proportion to what the discount applies to on each
// side (the moved units' value after every other discount), so that neither
// side's share can exceed what it has left, and pre-existing rows on an existing destination are
// frozen at their pre-split applied amount so added items cannot inflate them.
// Zero-valued rows are dropped rather than written.
// movedUnits counts the units leaving c by Committed Item.
func (c *Check) ShareBillDiscounts(ctx context.Context, to *Check,
	movedUnits map[uuid.UUID]int32, toIsNew bool,
) error {
	if c.locked {
		return fmt.Errorf("%w: check %s", ErrDiscountsLocked, c.id)
	}
	if to.locked {
		return fmt.Errorf("%w: check %s", ErrDiscountsLocked, to.id)
	}
	// An unpriced Check no longer says what its discounts applied.
	if c.unpriced || to.unpriced {
		return fmt.Errorf("%w: share bill discounts of unpriced check %s", ErrInvariant, c.id)
	}
	srcRows, err := c.billDiscountsWithApplied(ctx)
	if err != nil {
		return err
	}
	var dstRows []billDiscountRow
	if !toIsNew {
		dstRows, err = to.billDiscountsWithApplied(ctx)
		if err != nil {
			return err
		}
	}
	if len(srcRows) == 0 && len(dstRows) == 0 {
		return nil
	}

	movedVND, totalVND, err := c.billDiscountBase(ctx, movedUnits)
	if err != nil {
		return err
	}

	var srcKeep, toInserts []billDiscountRow
	srcChanged := false
	// Shares are taken from a running total so that several rows cannot add up
	// to more than either side holds.
	var running, runningMoved int64
	for _, row := range srcRows {
		if toIsNew && row.kind == "PERCENT" {
			srcKeep = append(srcKeep, row)
			toInserts = append(toInserts, row)
			continue
		}
		srcChanged = true
		running += row.amountVND
		moved := shareAmount(running, movedVND, totalVND) - runningMoved
		runningMoved += moved
		remaining := row.amountVND - moved
		if remaining > 0 {
			r := row
			r.kind, r.value = "FIXED", remaining
			srcKeep = append(srcKeep, r)
		}
		if moved > 0 {
			r := row
			r.kind, r.value = "FIXED", moved
			toInserts = append(toInserts, r)
		}
	}

	if srcChanged {
		if err := c.q.DeleteCheckManualDiscounts(ctx, c.id); err != nil {
			return fmt.Errorf("delete manual bill discounts of check %s: %w", c.id, err)
		}
		for _, row := range srcKeep {
			if err := c.insertBillRow(ctx, row); err != nil {
				return err
			}
		}
	}

	if !toIsNew && len(dstRows) > 0 {
		if err := to.q.DeleteCheckManualDiscounts(ctx, to.id); err != nil {
			return fmt.Errorf("delete manual bill discounts of check %s: %w", to.id, err)
		}
		frozen := make([]billDiscountRow, 0, len(dstRows)+len(toInserts))
		for _, row := range dstRows {
			if row.amountVND <= 0 {
				continue
			}
			r := row
			r.kind, r.value = "FIXED", row.amountVND
			frozen = append(frozen, r)
		}
		toInserts = append(frozen, toInserts...)
		slices.SortStableFunc(toInserts, func(a, b billDiscountRow) int {
			return a.createdAt.Compare(b.createdAt)
		})
	}

	for _, row := range toInserts {
		if err := to.insertBillRow(ctx, row); err != nil {
			return err
		}
	}
	return nil
}

// billDiscountBase returns what c's bill discounts apply to, on the moved units
// and in all. Read it before Unprice.
func (c *Check) billDiscountBase(ctx context.Context, movedUnits map[uuid.UUID]int32,
) (movedVND, totalVND int64, err error) {
	rows, err := c.q.ListCheckBillDiscountBase(ctx, c.id)
	if err != nil {
		return 0, 0, fmt.Errorf("list bill discount base of check %s: %w", c.id, err)
	}
	for _, row := range rows {
		totalVND += row.NetVnd
		movedVND += shareAmount(row.NetVnd, int64(movedUnits[row.CommittedItemID]), int64(row.Quantity))
	}
	return movedVND, totalVND, nil
}

// AbsorbBillDiscounts keeps every manual bill discount row from c and all from
// Checks as FIXED rows equal to their pre-merge applied VND amounts, dropping
// rows that currently apply 0 VND. Original reason, staff, session and
// created_at are preserved. Call before Unprice and before Reprice.
func (c *Check) AbsorbBillDiscounts(ctx context.Context, from ...*Check) error {
	if len(from) == 0 {
		return nil
	}
	if c.locked {
		return fmt.Errorf("%w: check %s", ErrDiscountsLocked, c.id)
	}
	for _, src := range from {
		if src.locked {
			return fmt.Errorf("%w: check %s", ErrDiscountsLocked, src.id)
		}
		if src.unpriced || c.unpriced {
			return fmt.Errorf("%w: absorb bill discounts of unpriced check %s", ErrInvariant, src.id)
		}
	}

	checks := make([]*Check, 0, len(from)+1)
	checks = append(checks, c)
	checks = append(checks, from...)

	var all []billDiscountRow
	for _, chk := range checks {
		rows, err := chk.billDiscountsWithApplied(ctx)
		if err != nil {
			return err
		}
		all = append(all, rows...)
	}
	if len(all) == 0 {
		return nil
	}

	for _, chk := range checks {
		if err := chk.q.DeleteCheckManualDiscounts(ctx, chk.id); err != nil {
			return fmt.Errorf("delete manual bill discounts of check %s: %w", chk.id, err)
		}
	}

	slices.SortStableFunc(all, func(a, b billDiscountRow) int {
		return a.createdAt.Compare(b.createdAt)
	})
	for _, row := range all {
		if row.amountVND <= 0 {
			continue
		}
		r := row
		r.kind, r.value = "FIXED", row.amountVND
		if err := c.insertBillRow(ctx, r); err != nil {
			return err
		}
	}
	return nil
}

func (c *Check) billDiscountsWithApplied(ctx context.Context) ([]billDiscountRow, error) {
	manualRows, err := c.q.ListCheckManualBillRows(ctx, c.id)
	if err != nil {
		return nil, fmt.Errorf("list manual bill discounts of check %s: %w", c.id, err)
	}
	if len(manualRows) == 0 {
		return nil, nil
	}
	appliedRows, err := c.q.ListCheckAppliedManualBillDiscounts(ctx, c.id)
	if err != nil {
		return nil, fmt.Errorf("list applied manual bill discounts of check %s: %w", c.id, err)
	}
	used := make([]bool, len(appliedRows))
	out := make([]billDiscountRow, len(manualRows))
	for i, m := range manualRows {
		row := billDiscountRow{
			kind:                 m.Kind,
			value:                m.Value,
			reason:               m.Reason,
			staffIdentityID:      m.StaffIdentityID,
			staffAccessSessionID: m.StaffAccessSessionID,
			createdAt:            m.CreatedAt,
		}
		for j, a := range appliedRows {
			if used[j] {
				continue
			}
			if a.Kind == m.Kind &&
				a.Value == m.Value &&
				a.Reason.Valid && a.Reason.String == m.Reason &&
				a.StaffIdentityID.Valid && a.StaffIdentityID.UUID == m.StaffIdentityID &&
				a.EnteredAt.Valid && a.EnteredAt.Time.Equal(m.CreatedAt) {
				used[j] = true
				row.amountVND = a.AmountVnd
				break
			}
		}
		out[i] = row
	}
	return out, nil
}

func (c *Check) insertBillRow(ctx context.Context, row billDiscountRow) error {
	if err := c.q.InsertCheckManualDiscount(ctx, sqlc.InsertCheckManualDiscountParams{
		CheckID:              c.id,
		Kind:                 row.kind,
		Value:                row.value,
		Reason:               row.reason,
		StaffIdentityID:      row.staffIdentityID,
		StaffAccessSessionID: row.staffAccessSessionID,
		CreatedAt:            row.createdAt,
	}); err != nil {
		return fmt.Errorf("insert manual bill discount of check %s: %w", c.id, err)
	}
	return nil
}

func shareAmount(amount, movedVND, totalVND int64) int64 {
	if amount <= 0 || movedVND <= 0 || totalVND <= 0 {
		return 0
	}
	if movedVND >= totalVND {
		return amount
	}
	high, low := bits.Mul64(uint64(amount), uint64(movedVND))
	quotient, _ := bits.Div64(high, low, uint64(totalVND))
	if quotient > math.MaxInt64 {
		return amount
	}
	return int64(quotient)
}
