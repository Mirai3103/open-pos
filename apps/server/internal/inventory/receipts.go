package inventory

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
)

// validateReceiptLines checks the request-shaped rules of a receipt and
// returns the lines with rounded quantities.
func validateReceiptLines(lines []ReceiptLineInput) ([]ReceiptLineInput, error) {
	if len(lines) == 0 || len(lines) > MaxReceiptLines {
		return nil, fmt.Errorf("%w: a receipt has 1 to %d lines", ErrTooManyReceiptLines, MaxReceiptLines)
	}
	seen := make(map[uuid.UUID]bool, len(lines))
	out := make([]ReceiptLineInput, len(lines))
	for i, l := range lines {
		if seen[l.IngredientID] {
			return nil, fmt.Errorf("%w: %s", ErrDuplicateReceiptIngredient, l.IngredientID)
		}
		seen[l.IngredientID] = true
		if l.AmountVND <= 0 {
			return nil, ErrInvalidAmount
		}
		l.Quantity = Round3(l.Quantity)
		if l.Quantity <= 0 || l.Quantity > MaxStockQuantity {
			return nil, fmt.Errorf("%w: must be more than 0 and at most %v", ErrInvalidQuantity, MaxStockQuantity)
		}
		if err := l.Unit.Validate(); err != nil {
			return nil, err
		}
		out[i] = l
	}
	return out, nil
}

// RecordReceipt records a Stock Receipt: each line adds stock and appends the
// Ingredient's newest cost, exactly as a manual cost entry would.
func (c *Commands) RecordReceipt(ctx context.Context, actor Actor, cmd RecordReceiptCommand,
) (int, ReceiptResponse, error) {
	lines, err := validateReceiptLines(cmd.Lines)
	if err != nil {
		return 0, ReceiptResponse{}, err
	}
	note, err := NormalizeNote(cmd.Note, false)
	if err != nil {
		return 0, ReceiptResponse{}, err
	}
	var occurredAt *time.Time
	if cmd.OccurredAt != nil {
		utc := cmd.OccurredAt.UTC()
		occurredAt = &utc
	}
	fp := map[string]any{"occurred_at": occurredAt, "note": note, "lines": lines}
	return executeMutation(ctx, c.runner, actor, cmd.RequestID, OpRecordReceipt, fp,
		func(mc MutationContext) (int, ReceiptResponse, AuditRecord, error) {
			q := mc.Queries
			fail := func(err error) (int, ReceiptResponse, AuditRecord, error) {
				return 0, ReceiptResponse{}, AuditRecord{}, err
			}
			withAmounts, err := actorCanViewCosts(ctx, q, mc.Actor)
			if err != nil {
				return fail(err)
			}
			// Lock in a stable order so two receipts sharing Ingredients cannot deadlock.
			ids := make([]uuid.UUID, len(lines))
			for i, l := range lines {
				ids[i] = l.IngredientID
			}
			slices.SortFunc(ids, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })
			locked := make(map[uuid.UUID]sqlc.InventoryIngredient, len(ids))
			for _, id := range ids {
				ing, err := lockIngredient(ctx, q, id)
				if err != nil {
					return fail(err)
				}
				locked[id] = ing
			}
			// now is taken after the locks so timestamp order matches lock order.
			now := time.Now()
			occurred, err := ValidateOccurredAt(cmd.OccurredAt, now)
			if err != nil {
				return fail(err)
			}
			receipt, err := q.InventoryInsertReceipt(ctx, sqlc.InventoryInsertReceiptParams{
				Note: nullString(note), OccurredAt: occurred,
				ActorStaffIdentityID: mc.Actor.StaffID, RecordedAt: now,
			})
			if err != nil {
				return fail(fmt.Errorf("insert receipt: %w", err))
			}
			var total int64
			for i, l := range lines {
				ing := locked[l.IngredientID]
				if ing.RetiredAt.Valid {
					return fail(fmt.Errorf("%w: %s", ErrIngredientRetired, ing.ID))
				}
				if ing.Kind != KindRaw {
					return fail(ErrCostOnPrepared)
				}
				factor, err := resolveFactor(ctx, q, ing, l.Unit)
				if err != nil {
					return fail(err)
				}
				stockQty := Round3(l.Quantity * factor)
				if stockQty <= 0 || stockQty > MaxStockQuantity {
					return fail(fmt.Errorf("%w: %v of that unit is not between 0.001 and %v Stock Units",
						ErrInvalidQuantity, l.Quantity, MaxStockQuantity))
				}
				perStock, err := costPerStockUnit(l.AmountVND, stockQty)
				if err != nil {
					return fail(err)
				}
				row, err := q.InventoryInsertReceiptLine(ctx, sqlc.InventoryInsertReceiptLineParams{
					ReceiptID: receipt.ID, IngredientID: ing.ID, Quantity: l.Quantity,
					UnitCode: nullString(l.Unit.UnitCode), IngredientUnitID: nullUUID(l.Unit.IngredientUnitID),
					StockQuantity: stockQty, AmountVnd: l.AmountVND, Position: int32(i),
				})
				if err != nil {
					return fail(fmt.Errorf("insert receipt line: %w", err))
				}
				if _, err := q.InventoryInsertIngredientCost(ctx, sqlc.InventoryInsertIngredientCostParams{
					IngredientID: ing.ID, AmountVnd: l.AmountVND, Quantity: l.Quantity,
					UnitCode: nullString(l.Unit.UnitCode), IngredientUnitID: nullUUID(l.Unit.IngredientUnitID),
					CostPerStockUnit: perStock, ActorStaffIdentityID: mc.Actor.StaffID,
					ReceiptLineID: uuid.NullUUID{UUID: row.ID, Valid: true}, RecordedAt: now,
				}); err != nil {
					return fail(fmt.Errorf("insert receipt cost: %w", err))
				}
				total += l.AmountVND
			}
			if err := InvalidateStockSnapshots(ctx, q, receipt.OccurredAt); err != nil {
				return fail(err)
			}
			out, err := loadReceipts(ctx, q, []sqlc.InventoryStockReceipt{receipt}, withAmounts)
			if err != nil {
				return fail(err)
			}
			return http.StatusCreated, out[0], AuditRecord{EventType: EventReceiptRecorded, Details: map[string]any{
				"receipt_id": receipt.ID, "line_count": len(lines), "total_vnd": total}}, nil
		})
}

// VoidReceipt voids a whole Stock Receipt once, with a required reason. Its
// lines stop counting in stock and its cost rows stop being the current cost.
func (c *Commands) VoidReceipt(ctx context.Context, actor Actor, cmd VoidCommand,
) (int, ReceiptResponse, error) {
	reason, err := NormalizeNote(&cmd.Reason, true)
	if err != nil {
		return 0, ReceiptResponse{}, err
	}
	fp := map[string]any{"receipt_id": cmd.ID, "reason": *reason}
	return executeMutation(ctx, c.runner, actor, cmd.RequestID, OpVoidReceipt, fp,
		func(mc MutationContext) (int, ReceiptResponse, AuditRecord, error) {
			q := mc.Queries
			fail := func(err error) (int, ReceiptResponse, AuditRecord, error) {
				return 0, ReceiptResponse{}, AuditRecord{}, err
			}
			now := time.Now()
			withAmounts, err := actorCanViewCosts(ctx, q, mc.Actor)
			if err != nil {
				return fail(err)
			}
			locked, err := q.InventoryLockReceipt(ctx, cmd.ID)
			if errors.Is(err, sql.ErrNoRows) {
				return fail(fmt.Errorf("%w: %s", ErrReceiptNotFound, cmd.ID))
			}
			if err != nil {
				return fail(fmt.Errorf("lock receipt: %w", err))
			}
			if locked.VoidedAt.Valid {
				return fail(fmt.Errorf("%w: %s", ErrAlreadyVoided, cmd.ID))
			}
			row, err := q.InventoryVoidReceipt(ctx, sqlc.InventoryVoidReceiptParams{
				ID: cmd.ID, VoidedAt: sql.NullTime{Time: now, Valid: true},
				VoidedByStaffIdentityID: uuid.NullUUID{UUID: mc.Actor.StaffID, Valid: true},
				VoidReason:              nullString(reason),
			})
			if errors.Is(err, sql.ErrNoRows) {
				return fail(fmt.Errorf("%w: %s", ErrAlreadyVoided, cmd.ID))
			}
			if err != nil {
				return fail(fmt.Errorf("void receipt: %w", err))
			}
			if err := InvalidateStockSnapshots(ctx, q, row.OccurredAt); err != nil {
				return fail(err)
			}
			out, err := loadReceipts(ctx, q, []sqlc.InventoryStockReceipt{row}, withAmounts)
			if err != nil {
				return fail(err)
			}
			return http.StatusOK, out[0], AuditRecord{EventType: EventReceiptVoided, Details: map[string]any{
				"receipt_id": row.ID, "reason": *reason}}, nil
		})
}

// actorCanViewCosts reports whether the actor currently holds view_costs, read
// in the mutation transaction the same way the command pipeline derives
// capabilities. The route gate is administer; amounts need view_costs too.
func actorCanViewCosts(ctx context.Context, q *sqlc.Queries, actor Actor) (bool, error) {
	roles, err := q.GetSessionRoles(ctx, actor.StaffID)
	if err != nil {
		return false, fmt.Errorf("load actor roles: %w", err)
	}
	return canViewCosts(auth.DeriveCapabilities(roles)), nil
}

// loadReceipts builds receipt responses, in the order of rows, with their
// lines in position order and the recording staff member's display name.
// withAmounts is false for readers without view_costs: line amounts and the
// total are then nil.
func loadReceipts(ctx context.Context, q *sqlc.Queries, rows []sqlc.InventoryStockReceipt, withAmounts bool,
) ([]ReceiptResponse, error) {
	out := make([]ReceiptResponse, 0, len(rows))
	if len(rows) == 0 {
		return out, nil
	}
	receiptIDs := make([]uuid.UUID, len(rows))
	staffSet := make(map[uuid.UUID]struct{}, len(rows))
	for i, r := range rows {
		receiptIDs[i] = r.ID
		staffSet[r.ActorStaffIdentityID] = struct{}{}
	}
	staffIDs := make([]uuid.UUID, 0, len(staffSet))
	for id := range staffSet {
		staffIDs = append(staffIDs, id)
	}
	lineRows, err := q.InventoryListReceiptLines(ctx, receiptIDs)
	if err != nil {
		return nil, fmt.Errorf("list receipt lines: %w", err)
	}
	names, err := q.InventoryListStaffNames(ctx, staffIDs)
	if err != nil {
		return nil, fmt.Errorf("list staff names: %w", err)
	}
	actorName := make(map[uuid.UUID]string, len(names))
	for _, n := range names {
		actorName[n.ID] = n.DisplayName
	}
	byReceipt := make(map[uuid.UUID][]ReceiptLineResponse, len(rows))
	totals := make(map[uuid.UUID]int64, len(rows))
	for _, l := range lineRows {
		line := ReceiptLineResponse{
			ID: l.ID, IngredientID: l.IngredientID, IngredientName: l.IngredientName,
			StockUnit: l.StockUnitCode, Quantity: l.Quantity, StockQuantity: l.StockQuantity,
		}
		if l.UnitCode.Valid {
			code := l.UnitCode.String
			line.UnitCode = &code
		}
		if l.IngredientUnitID.Valid {
			id := l.IngredientUnitID.UUID
			line.IngredientUnitID = &id
		}
		if l.IngredientUnitName.Valid {
			name := l.IngredientUnitName.String
			line.IngredientUnitName = &name
		}
		if withAmounts {
			amount := l.AmountVnd
			line.AmountVND = &amount
		}
		totals[l.ReceiptID] += l.AmountVnd
		byReceipt[l.ReceiptID] = append(byReceipt[l.ReceiptID], line)
	}
	for _, r := range rows {
		res := ReceiptResponse{
			ID: r.ID, OccurredAt: r.OccurredAt, RecordedAt: r.RecordedAt,
			ActorName: actorName[r.ActorStaffIdentityID], Voided: r.VoidedAt.Valid,
			Lines: byReceipt[r.ID],
		}
		if res.Lines == nil {
			res.Lines = []ReceiptLineResponse{}
		}
		if r.Note.Valid {
			note := r.Note.String
			res.Note = &note
		}
		if r.VoidedAt.Valid {
			at := r.VoidedAt.Time
			res.VoidedAt = &at
		}
		if r.VoidReason.Valid {
			reason := r.VoidReason.String
			res.VoidReason = &reason
		}
		if withAmounts {
			total := totals[r.ID]
			res.TotalVND = &total
		}
		out = append(out, res)
	}
	return out, nil
}
