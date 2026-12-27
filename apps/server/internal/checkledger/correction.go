package checkledger

import (
	"context"
	"errors"
	"fmt"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

// The stored Charge Adjustment kinds and scopes.
const (
	KindCancellation = "CANCELLATION"
	KindComp         = "COMP"
	KindWithdrawal   = "WITHDRAWAL"

	ScopeLiveCheck = "LIVE_CHECK"
	ScopePostSale  = "POST_SALE"
)

// ErrAlreadyCorrected reports a unit that already carries an adjustment of the
// same kind. Each command maps it to its own conflict.
var ErrAlreadyCorrected = errors.New("the unit already carries this correction")

// Adjustment is one recorded correction. A post-sale one changes no stored
// charge and leaves both charges zero.
type Adjustment struct {
	ID              uuid.UUID
	AmountVND       int64
	ChargeBeforeVND int64
	ChargeAfterVND  int64
}

// WastedUnit is a charged unit whose Waste a Comp waives.
type WastedUnit struct {
	UnitID, WasteID, AllocationID uuid.UUID
}

// CancelUnit takes one cancelled unit off the Check.
func (c *Check) CancelUnit(ctx context.Context, unitID, allocationID uuid.UUID, by Evidence) (Adjustment, error) {
	return c.correct(ctx, false, sqlc.InsertChargeAdjustmentParams{
		Kind:               KindCancellation,
		PreparationUnitID:  uuid.NullUUID{UUID: unitID, Valid: true},
		ChargeAllocationID: allocationID,
	}, by)
}

// CompUnit waives one Wasted unit's charge.
func (c *Check) CompUnit(ctx context.Context, unit WastedUnit, by Evidence) (Adjustment, error) {
	return c.correct(ctx, false, unit.adjustment(), by)
}

// Withdraw takes every unit left on an unsubmitted Charge Allocation off the
// Check.
func (c *Check) Withdraw(ctx context.Context, allocationID uuid.UUID, by Evidence) (Adjustment, error) {
	return c.correct(ctx, true, sqlc.InsertChargeAdjustmentParams{
		Kind: KindWithdrawal, ChargeAllocationID: allocationID,
	}, by)
}

// CompSoldUnit records a Comp against a Completed Sale. The closed sale's Check
// is not rewritten.
func CompSoldUnit(ctx context.Context, q *sqlc.Queries, saleID uuid.UUID, unit WastedUnit, by Evidence) (Adjustment, error) {
	params := unit.adjustment()
	params.Scope = ScopePostSale
	params.CompletedSaleID = uuid.NullUUID{UUID: saleID, Valid: true}
	correction, err := priceCorrection(ctx, q, unit.AllocationID, false)
	if err != nil {
		return Adjustment{}, err
	}
	return record(ctx, q, correction, params, by)
}

func (u WastedUnit) adjustment() sqlc.InsertChargeAdjustmentParams {
	return sqlc.InsertChargeAdjustmentParams{
		Kind:               KindComp,
		PreparationUnitID:  uuid.NullUUID{UUID: u.UnitID, Valid: true},
		PreparationWasteID: uuid.NullUUID{UUID: u.WasteID, Valid: true},
		ChargeAllocationID: u.AllocationID,
	}
}

// correct records one live adjustment and reprices the Check.
func (c *Check) correct(ctx context.Context, all bool, params sqlc.InsertChargeAdjustmentParams,
	by Evidence,
) (Adjustment, error) {
	correction, err := priceCorrection(ctx, c.q, params.ChargeAllocationID, all)
	if err != nil {
		return Adjustment{}, err
	}
	if correction.checkID != c.id {
		return Adjustment{}, fmt.Errorf("%w: allocation %s belongs to check %s, not %s",
			ErrInvariant, params.ChargeAllocationID, correction.checkID, c.id)
	}
	params.Scope = ScopeLiveCheck
	adjustment, err := record(ctx, c.q, correction, params, by)
	if err != nil {
		return Adjustment{}, err
	}
	adjustment.ChargeBeforeVND = c.financials.ChargeVND
	if err := c.Reprice(ctx); err != nil {
		return Adjustment{}, err
	}
	adjustment.ChargeAfterVND = c.financials.ChargeVND
	c.adjustmentIDs = append(c.adjustmentIDs, adjustment.ID)
	return adjustment, nil
}

// record appends the adjustment and what it releases.
func record(ctx context.Context, q *sqlc.Queries, correction price,
	params sqlc.InsertChargeAdjustmentParams, by Evidence,
) (Adjustment, error) {
	params.CheckID = correction.checkID
	params.SalesShiftID = by.ShiftID
	params.AmountVnd = correction.netVND
	params.CreatedAt = by.At
	row, err := q.InsertChargeAdjustment(ctx, params)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" &&
			pgErr.ConstraintName == "charge_adjustment_kind_unit_unique" {
			return Adjustment{}, fmt.Errorf("%w: unit %s, %s",
				ErrAlreadyCorrected, params.PreparationUnitID.UUID, params.Kind)
		}
		return Adjustment{}, fmt.Errorf("insert charge adjustment: %w", err)
	}
	for _, r := range correction.releases {
		if err := q.InsertDiscountRelease(ctx, sqlc.InsertDiscountReleaseParams{
			ChargeAdjustmentID:        row.ID,
			CheckDiscountAllocationID: r.checkDiscountAllocationID,
			AmountVnd:                 r.amountVND,
		}); err != nil {
			return Adjustment{}, fmt.Errorf("record discount release of adjustment %s: %w", row.ID, err)
		}
	}
	return Adjustment{ID: row.ID, AmountVND: row.AmountVnd}, nil
}
