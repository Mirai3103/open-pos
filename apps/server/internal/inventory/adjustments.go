package inventory

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"net/http"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
)

func nullFloat(v *float64) sql.NullFloat64 {
	if v == nil {
		return sql.NullFloat64{}
	}
	return sql.NullFloat64{Float64: *v, Valid: true}
}

func floatPtr(v sql.NullFloat64) *float64 {
	if !v.Valid {
		return nil
	}
	return &v.Float64
}

func stringPtr(v sql.NullString) *string {
	if !v.Valid {
		return nil
	}
	return &v.String
}

func uuidPtr(v uuid.NullUUID) *uuid.UUID {
	if !v.Valid {
		return nil
	}
	return &v.UUID
}

// RecordAdjustment records a Stock Adjustment of any Ingredient, retired
// included. A DELTA moves stock by a signed amount; a SET states the whole
// truth and becomes the new Stock Baseline (spec §3.1, §3.4).
func (c *Commands) RecordAdjustment(ctx context.Context, actor Actor, cmd RecordAdjustmentCommand,
) (int, AdjustmentResponse, error) {
	if err := ValidateAdjustmentInput(cmd.Mode, cmd.Reason, cmd.Quantity); err != nil {
		return 0, AdjustmentResponse{}, err
	}
	note, err := NormalizeNote(cmd.Note, NoteRequired(cmd.Reason))
	if err != nil {
		return 0, AdjustmentResponse{}, err
	}
	qty := Round3(cmd.Quantity)
	fp := map[string]any{"ingredient_id": cmd.IngredientID, "mode": cmd.Mode, "quantity": qty,
		"unit": cmd.Unit, "reason": cmd.Reason, "note": note}
	return executeMutation(ctx, c.runner, actor, cmd.RequestID, OpRecordAdjustment, fp,
		func(mc MutationContext) (int, AdjustmentResponse, AuditRecord, error) {
			q := mc.Queries
			fail := func(err error) (int, AdjustmentResponse, AuditRecord, error) {
				return 0, AdjustmentResponse{}, AuditRecord{}, err
			}
			ing, err := lockIngredient(ctx, q, cmd.IngredientID)
			if err != nil {
				return fail(err)
			}
			// now is taken after the lock so timestamp order matches lock order.
			// Microsecond precision is what the column stores, so the instant a
			// SET reads at is exactly the instant it is recorded at.
			now := time.Now().Truncate(time.Microsecond)
			factor, err := resolveFactor(ctx, q, ing, cmd.Unit)
			if err != nil {
				return fail(err)
			}
			stockQty := cleanZero(Round3(qty * factor))
			if math.Abs(stockQty) > MaxStockQuantity {
				return fail(fmt.Errorf("%w: at most %v Stock Units", ErrInvalidQuantity, MaxStockQuantity))
			}
			params := sqlc.InventoryInsertAdjustmentParams{
				IngredientID: ing.ID, Mode: cmd.Mode, Quantity: qty,
				UnitCode: nullString(cmd.Unit.UnitCode), IngredientUnitID: nullUUID(cmd.Unit.IngredientUnitID),
				Reason: cmd.Reason, Note: nullString(note),
				ActorStaffIdentityID: mc.Actor.StaffID, RecordedAt: now,
			}
			if cmd.Mode == ModeDelta {
				if stockQty == 0 {
					return fail(fmt.Errorf("%w: a change must not be zero in Stock Units", ErrInvalidQuantity))
				}
				params.StockDelta = nullFloat(&stockQty)
			} else {
				params.TargetStockQuantity = nullFloat(&stockQty)
				before, err := LoadStock(ctx, q, []uuid.UUID{ing.ID}, now)
				if err != nil {
					return fail(err)
				}
				if b := before[ing.ID].Quantity; b != nil {
					delta := cleanZero(Round3(stockQty - *b))
					params.StockBefore = nullFloat(b)
					params.StockDelta = nullFloat(&delta)
				}
			}
			row, err := q.InventoryInsertAdjustment(ctx, params)
			if err != nil {
				return fail(fmt.Errorf("insert adjustment: %w", err))
			}
			if err := InvalidateStockSnapshots(ctx, q, row.RecordedAt); err != nil {
				return fail(err)
			}
			after, err := LoadStock(ctx, q, []uuid.UUID{ing.ID}, now.Add(time.Microsecond))
			if err != nil {
				return fail(err)
			}
			res := AdjustmentResponse{
				ID: row.ID, IngredientID: row.IngredientID, Mode: row.Mode, Quantity: row.Quantity,
				UnitCode: stringPtr(row.UnitCode), IngredientUnitID: uuidPtr(row.IngredientUnitID),
				StockDelta: floatPtr(row.StockDelta), TargetStockQuantity: floatPtr(row.TargetStockQuantity),
				StockBefore: floatPtr(row.StockBefore), StockAfter: after[ing.ID].Quantity,
				Reason: row.Reason, Note: stringPtr(row.Note), RecordedAt: row.RecordedAt,
			}
			return http.StatusCreated, res, AuditRecord{EventType: EventStockAdjusted, Details: map[string]any{
				"ingredient_id": ing.ID, "mode": cmd.Mode, "reason": cmd.Reason,
				"stock_delta": res.StockDelta, "target_stock_quantity": res.TargetStockQuantity}}, nil
		})
}
