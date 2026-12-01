package inventory

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/Mirai3103/open-pos/internal/platform/database/sqlc"
	"github.com/google/uuid"
)

// RecordProduction records a Batch Production: the prepared Ingredient's yield
// and every Batch Recipe input are snapshotted in Stock Units, so later recipe
// edits never change it.
func (c *Commands) RecordProduction(ctx context.Context, actor Actor, cmd RecordProductionCommand,
) (int, ProductionResponse, error) {
	batches, err := ValidateBatches(cmd.Batches)
	if err != nil {
		return 0, ProductionResponse{}, err
	}
	fp := map[string]any{"ingredient_id": cmd.IngredientID, "batches": batches}
	return executeMutationWith(ctx, c.runner, actor, cmd.RequestID, CapRecordBatches, OpRecordProduction, fp,
		func(mc MutationContext) (int, ProductionResponse, AuditRecord, error) {
			q := mc.Queries
			fail := func(err error) (int, ProductionResponse, AuditRecord, error) {
				return 0, ProductionResponse{}, AuditRecord{}, err
			}
			ing, err := lockIngredient(ctx, q, cmd.IngredientID)
			if err != nil {
				return fail(err)
			}
			// now is taken after the lock so timestamp order matches lock order.
			now := time.Now()
			if ing.Kind != KindPrepared {
				return fail(ErrBatchRecipeOnRaw)
			}
			if ing.RetiredAt.Valid {
				return fail(fmt.Errorf("%w: %s", ErrIngredientRetired, ing.ID))
			}
			book, err := LoadBook(ctx, q)
			if err != nil {
				return fail(err)
			}
			batch, ok := book.Batches[ing.ID]
			if !ok || len(batch.Lines) == 0 {
				return fail(fmt.Errorf("%w: %s", ErrNoBatchRecipe, ing.ID))
			}
			yield := Round3(batch.Yield * batches)
			if yield <= 0 {
				return fail(fmt.Errorf("%w: the yield of %v batches rounds to zero", ErrInvalidBatches, batches))
			}
			production, err := q.InventoryInsertProduction(ctx, sqlc.InventoryInsertProductionParams{
				IngredientID: ing.ID, Batches: batches,
				YieldStockQuantity:   yield,
				ActorStaffIdentityID: mc.Actor.StaffID, RecordedAt: now,
			})
			if err != nil {
				return fail(fmt.Errorf("insert production: %w", err))
			}
			for _, l := range batch.Lines {
				// A line that rounds to nothing deducts nothing and the table
				// requires a positive quantity, so skip it, as Book.Compose does.
				qty := Round3(l.StockQty * batches)
				if qty <= 0 {
					continue
				}
				if err := q.InventoryInsertProductionLine(ctx, sqlc.InventoryInsertProductionLineParams{
					ProductionID: production.ID, IngredientID: l.IngredientID,
					IngredientName: book.Ingredients[l.IngredientID].Name,
					StockQuantity:  qty,
				}); err != nil {
					return fail(fmt.Errorf("insert production line: %w", err))
				}
			}
			out, err := loadProductions(ctx, q, []sqlc.InventoryBatchProduction{production})
			if err != nil {
				return fail(err)
			}
			return http.StatusCreated, out[0], AuditRecord{EventType: EventBatchProduced, Details: map[string]any{
				"production_id": production.ID, "ingredient_id": ing.ID, "batches": batches,
				"yield_stock_quantity": production.YieldStockQuantity}}, nil
		})
}

// VoidProduction voids a whole Batch Production once, with a required reason.
// Its yield and inputs stop counting in stock.
func (c *Commands) VoidProduction(ctx context.Context, actor Actor, cmd VoidCommand,
) (int, ProductionResponse, error) {
	reason, err := NormalizeNote(&cmd.Reason, true)
	if err != nil {
		return 0, ProductionResponse{}, err
	}
	fp := map[string]any{"production_id": cmd.ID, "reason": *reason}
	return executeMutation(ctx, c.runner, actor, cmd.RequestID, OpVoidProduction, fp,
		func(mc MutationContext) (int, ProductionResponse, AuditRecord, error) {
			q := mc.Queries
			fail := func(err error) (int, ProductionResponse, AuditRecord, error) {
				return 0, ProductionResponse{}, AuditRecord{}, err
			}
			now := time.Now()
			locked, err := q.InventoryLockProduction(ctx, cmd.ID)
			if errors.Is(err, sql.ErrNoRows) {
				return fail(fmt.Errorf("%w: %s", ErrProductionNotFound, cmd.ID))
			}
			if err != nil {
				return fail(fmt.Errorf("lock production: %w", err))
			}
			if locked.VoidedAt.Valid {
				return fail(fmt.Errorf("%w: %s", ErrAlreadyVoided, cmd.ID))
			}
			row, err := q.InventoryVoidProduction(ctx, sqlc.InventoryVoidProductionParams{
				ID: cmd.ID, VoidedAt: sql.NullTime{Time: now, Valid: true},
				VoidedByStaffIdentityID: uuid.NullUUID{UUID: mc.Actor.StaffID, Valid: true},
				VoidReason:              nullString(reason),
			})
			if errors.Is(err, sql.ErrNoRows) {
				return fail(fmt.Errorf("%w: %s", ErrAlreadyVoided, cmd.ID))
			}
			if err != nil {
				return fail(fmt.Errorf("void production: %w", err))
			}
			out, err := loadProductions(ctx, q, []sqlc.InventoryBatchProduction{row})
			if err != nil {
				return fail(err)
			}
			return http.StatusOK, out[0], AuditRecord{EventType: EventBatchProductionVoided, Details: map[string]any{
				"production_id": row.ID, "reason": *reason}}, nil
		})
}

// loadProductions builds production responses, in the order of rows, with
// their snapshotted lines, the produced Ingredient's name and Stock Unit, and
// the recording staff member's display name. No response carries a cost.
func loadProductions(ctx context.Context, q *sqlc.Queries, rows []sqlc.InventoryBatchProduction,
) ([]ProductionResponse, error) {
	out := make([]ProductionResponse, 0, len(rows))
	if len(rows) == 0 {
		return out, nil
	}
	productionIDs := make([]uuid.UUID, len(rows))
	staffSet := make(map[uuid.UUID]struct{}, len(rows))
	ingredients := make(map[uuid.UUID]sqlc.InventoryIngredient, len(rows))
	for i, r := range rows {
		productionIDs[i] = r.ID
		staffSet[r.ActorStaffIdentityID] = struct{}{}
		if _, seen := ingredients[r.IngredientID]; !seen {
			ing, err := q.InventoryGetIngredient(ctx, r.IngredientID)
			if err != nil {
				return nil, fmt.Errorf("get produced ingredient: %w", err)
			}
			ingredients[r.IngredientID] = ing
		}
	}
	staffIDs := make([]uuid.UUID, 0, len(staffSet))
	for id := range staffSet {
		staffIDs = append(staffIDs, id)
	}
	lineRows, err := q.InventoryListProductionLines(ctx, productionIDs)
	if err != nil {
		return nil, fmt.Errorf("list production lines: %w", err)
	}
	names, err := q.InventoryListStaffNames(ctx, staffIDs)
	if err != nil {
		return nil, fmt.Errorf("list staff names: %w", err)
	}
	actorName := make(map[uuid.UUID]string, len(names))
	for _, n := range names {
		actorName[n.ID] = n.DisplayName
	}
	// Each input line shows the Stock Unit of the Ingredient it names.
	unitOf := make(map[uuid.UUID]string, len(lineRows))
	for _, l := range lineRows {
		if _, seen := unitOf[l.IngredientID]; seen {
			continue
		}
		ing, err := q.InventoryGetIngredient(ctx, l.IngredientID)
		if err != nil {
			return nil, fmt.Errorf("get input ingredient: %w", err)
		}
		unitOf[l.IngredientID] = ing.StockUnitCode
	}
	byProduction := make(map[uuid.UUID][]ProductionLineResponse, len(rows))
	for _, l := range lineRows {
		byProduction[l.ProductionID] = append(byProduction[l.ProductionID], ProductionLineResponse{
			IngredientID: l.IngredientID, IngredientName: l.IngredientName,
			StockUnit: unitOf[l.IngredientID], StockQuantity: l.StockQuantity,
		})
	}
	for _, r := range rows {
		ing := ingredients[r.IngredientID]
		res := ProductionResponse{
			ID: r.ID, IngredientID: r.IngredientID, IngredientName: ing.Name,
			StockUnit: ing.StockUnitCode, Batches: r.Batches, YieldStockQuantity: r.YieldStockQuantity,
			RecordedAt: r.RecordedAt, ActorName: actorName[r.ActorStaffIdentityID],
			Voided: r.VoidedAt.Valid, Lines: byProduction[r.ID],
		}
		if res.Lines == nil {
			res.Lines = []ProductionLineResponse{}
		}
		if r.VoidedAt.Valid {
			at := r.VoidedAt.Time
			res.VoidedAt = &at
		}
		if r.VoidReason.Valid {
			reason := r.VoidReason.String
			res.VoidReason = &reason
		}
		out = append(out, res)
	}
	return out, nil
}
