package inventory

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/Mirai3103/open-pos/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/internal/platform/features"
	"github.com/google/uuid"
)

// Stock card entry kinds (spec §6.2); the first five come from the ledger,
// SalesDay is summed per local day from Consumption Records.
const (
	EntryReceipt         = "RECEIPT"
	EntryProductionIn    = "PRODUCTION_IN"
	EntryProductionOut   = "PRODUCTION_OUT"
	EntryAdjustmentDelta = "ADJUSTMENT_DELTA"
	EntryAdjustmentSet   = "ADJUSTMENT_SET"
	EntrySalesDay        = "SALES_DAY"
)

// stockReadSlack makes "now" cover an entry stamped in the same instant the
// read starts: LoadStock treats its until as exclusive.
const stockReadSlack = time.Second

// stockRowInput is everything stockRows projects. Levels and Gaps are keyed
// by Ingredient id; a missing level is "no stock".
type stockRowInput struct {
	Ingredients []sqlc.InventoryIngredient
	Units       map[uuid.UUID][]sqlc.InventoryIngredientUnit
	Levels      map[uuid.UUID]StockLevel
	LastMoved   map[uuid.UUID]time.Time
	Gaps        map[uuid.UUID]bool
	Book        *Book
}

// stockRows projects Ingredients into stock rows, in the order given. With
// withCosts it also values every positive quantity that has a cost; the total
// then sums those values. Without it no row carries a value and the total is
// nil, so a caller that must not see costs cannot leak one.
func stockRows(in stockRowInput, withCosts bool) ([]StockRow, *float64) {
	rows := make([]StockRow, 0, len(in.Ingredients))
	var total float64
	for _, ing := range in.Ingredients {
		level := in.Levels[ing.ID]
		row := StockRow{
			IngredientID: ing.ID, Name: ing.Name, Kind: ing.Kind, StockUnit: ing.StockUnitCode,
			Retired: ing.RetiredAt.Valid, FeatureGap: in.Gaps[ing.ID],
			Units: make([]IngredientUnitResponse, 0, len(in.Units[ing.ID])),
		}
		for _, u := range in.Units[ing.ID] {
			row.Units = append(row.Units, IngredientUnitResponse{ID: u.ID, Name: u.Name, StockQuantity: u.StockQuantity})
		}
		if at, ok := in.LastMoved[ing.ID]; ok {
			row.LastMovementAt = &at
		}
		if level.Quantity != nil {
			qty := cleanZero(*level.Quantity)
			row.Quantity = &qty
			row.Negative = qty < 0
			if withCosts && qty > 0 && in.Book != nil {
				if cost, ok := in.Book.UnitCost(ing.ID); ok {
					v := cleanZero(Round2(qty * cost))
					row.ValueVND = &v
					total += v
				}
			}
		}
		rows = append(rows, row)
	}
	if !withCosts {
		return rows, nil
	}
	total = cleanZero(Round2(total))
	return rows, &total
}

// unitsByIngredient groups unit rows by their Ingredient.
func unitsByIngredient(rows []sqlc.InventoryIngredientUnit) map[uuid.UUID][]sqlc.InventoryIngredientUnit {
	out := make(map[uuid.UUID][]sqlc.InventoryIngredientUnit)
	for _, u := range rows {
		out[u.IngredientID] = append(out[u.IngredientID], u)
	}
	return out
}

// Stock returns every Ingredient's Current Stock, active Ingredients first.
func (r *Reads) Stock(ctx context.Context, actor Actor) (StockResponse, error) {
	return executeRead(ctx, r.runner, actor, CapAdminister, func(rc ReadContext) (StockResponse, error) {
		q := rc.Queries
		now := time.Now()
		ings, err := q.InventoryListIngredients(ctx)
		if err != nil {
			return StockResponse{}, fmt.Errorf("list ingredients: %w", err)
		}
		ids := make([]uuid.UUID, len(ings))
		for i, ing := range ings {
			ids[i] = ing.ID
		}
		unitRows, err := q.InventoryListIngredientUnits(ctx, ids)
		if err != nil {
			return StockResponse{}, fmt.Errorf("list ingredient units: %w", err)
		}
		levels, err := LoadStock(ctx, q, ids, now.Add(stockReadSlack))
		if err != nil {
			return StockResponse{}, err
		}
		moved, err := q.InventoryLastMovementAt(ctx, ids)
		if err != nil {
			return StockResponse{}, fmt.Errorf("last movements: %w", err)
		}
		lastMoved := make(map[uuid.UUID]time.Time, len(moved))
		for _, m := range moved {
			lastMoved[m.IngredientID] = m.At
		}
		gaps, err := featureGaps(ctx, q, levels, now)
		if err != nil {
			return StockResponse{}, err
		}
		in := stockRowInput{
			Ingredients: ings, Units: unitsByIngredient(unitRows), Levels: levels,
			LastMoved: lastMoved, Gaps: gaps,
		}
		withCosts := canViewCosts(rc.Capabilities)
		if withCosts {
			if in.Book, err = LoadBook(ctx, q); err != nil {
				return StockResponse{}, err
			}
		}
		rows, total := stockRows(in, withCosts)
		return StockResponse{Rows: rows, TotalValueVND: total}, nil
	})
}

// featureGaps flags every Ingredient whose Stock Baseline lies before a time
// the feature was off (spec §3.5), with one read of the change history: the
// off intervals since the earliest baseline, then each baseline is checked
// against them. An Ingredient with no baseline has no gap.
func featureGaps(ctx context.Context, q *sqlc.Queries, levels map[uuid.UUID]StockLevel, now time.Time,
) (map[uuid.UUID]bool, error) {
	var earliest *time.Time
	for _, l := range levels {
		if l.BaseAt != nil && (earliest == nil || l.BaseAt.Before(*earliest)) {
			at := *l.BaseAt
			earliest = &at
		}
	}
	gaps := make(map[uuid.UUID]bool, len(levels))
	if earliest == nil || !earliest.Before(now) {
		return gaps, nil
	}
	off, err := features.OffIntervals(ctx, q, FeatureKey, *earliest, now)
	if err != nil {
		return nil, err
	}
	for id, l := range levels {
		if l.BaseAt == nil {
			continue
		}
		// [BaseAt, now) is off somewhere exactly when an interval ends after BaseAt.
		for _, iv := range off {
			if iv.To.After(*l.BaseAt) {
				gaps[id] = true
				break
			}
		}
	}
	return gaps, nil
}

// salesDayAt is the instant a local day starts, given the day's date.
func salesDayAt(day time.Time, tzOffsetMinutes int) time.Time {
	midnightUTC := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
	return midnightUTC.Add(-time.Duration(tzOffsetMinutes) * time.Minute)
}

// buildStockCard merges ledger entries and sales days in time order and
// computes each running balance. A sales day counts only while a baseline is
// in effect and it lies after that baseline (spec §3.1); otherwise it is
// listed with the balance unchanged. It returns the running closing balance.
func buildStockCard(opening StockLevel, ledger []sqlc.InventoryListStockEntriesRow,
	days []sqlc.InventoryListDailyConsumptionRow, tzOffsetMinutes int,
) ([]StockCardEntry, *float64) {
	entries := make([]StockCardEntry, 0, len(ledger)+len(days))
	for _, e := range ledger {
		entry := StockCardEntry{
			At: e.At, Kind: e.Kind, RefID: e.RefID, Quantity: cleanZero(Round3(e.Quantity)), Voided: e.Voided,
		}
		if e.Detail != "" {
			note := e.Detail
			entry.Note = &note
		}
		if e.ActorName != "" {
			name := e.ActorName
			entry.ActorName = &name
		}
		entries = append(entries, entry)
	}
	for _, d := range days {
		qty := cleanZero(-Round3(d.Quantity))
		if qty == 0 {
			continue
		}
		entries = append(entries, StockCardEntry{
			At: salesDayAt(d.Day, tzOffsetMinutes), Kind: EntrySalesDay, Quantity: qty,
		})
	}
	// Stable, so ledger entries keep their query order and precede a sales day at the same instant.
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].At.Before(entries[j].At) })

	baseAt, baseIsSet := opening.BaseAt, opening.BaseIsSet
	counted := make([]StockEntry, len(entries))
	for i, e := range entries {
		se := StockEntry{
			At: e.At, Kind: e.Kind, RefID: e.RefID, Quantity: e.Quantity, Voided: e.Voided,
			IsSet: e.Kind == EntryAdjustmentSet,
		}
		if e.Kind == EntrySalesDay {
			se.Voided = baseAt == nil || (baseIsSet && !e.At.After(*baseAt)) || (!baseIsSet && e.At.Before(*baseAt))
		} else if !e.Voided {
			switch {
			case se.IsSet:
				at := e.At
				baseAt, baseIsSet = &at, true
			case baseAt == nil:
				at := e.At
				baseAt, baseIsSet = &at, false
			}
		}
		counted[i] = se
	}
	balances, closing := RunningBalance(opening.Quantity, counted)
	for i := range entries {
		entries[i].Balance = balances[i]
	}
	if closing != nil {
		v := cleanZero(*closing)
		closing = &v
	}
	return entries, closing
}

// StockCard returns one Ingredient's stock card for [From, To): opening stock,
// the entries with a running balance, and closing stock. Closing is Current
// Stock at To from LoadStock, so it stays right when a sales day straddles a
// baseline and the running balance cannot say so exactly.
func (r *Reads) StockCard(ctx context.Context, actor Actor, id uuid.UUID, query StockCardQuery) (StockCardResponse, error) {
	if err := ValidateGrossProfitQuery(GrossProfitQuery(query)); err != nil {
		return StockCardResponse{}, err
	}
	return executeRead(ctx, r.runner, actor, CapAdminister, func(rc ReadContext) (StockCardResponse, error) {
		q := rc.Queries
		row, err := q.InventoryGetIngredient(ctx, id)
		if errors.Is(err, sql.ErrNoRows) {
			return StockCardResponse{}, fmt.Errorf("%w: %s", ErrIngredientNotFound, id)
		}
		if err != nil {
			return StockCardResponse{}, fmt.Errorf("get ingredient: %w", err)
		}
		base, err := ingredientWithUnits(ctx, q, row)
		if err != nil {
			return StockCardResponse{}, err
		}
		opening, err := LoadStock(ctx, q, []uuid.UUID{id}, query.From)
		if err != nil {
			return StockCardResponse{}, err
		}
		closing, err := LoadStock(ctx, q, []uuid.UUID{id}, query.To)
		if err != nil {
			return StockCardResponse{}, err
		}
		ledger, err := q.InventoryListStockEntries(ctx, sqlc.InventoryListStockEntriesParams{
			IngredientID: id, FromAt: query.From, ToAt: query.To,
		})
		if err != nil {
			return StockCardResponse{}, fmt.Errorf("list stock entries: %w", err)
		}
		days, err := q.InventoryListDailyConsumption(ctx, sqlc.InventoryListDailyConsumptionParams{
			IngredientID: id, FromAt: query.From, ToAt: query.To, TzOffsetMinutes: int32(query.TZOffsetMinutes),
		})
		if err != nil {
			return StockCardResponse{}, fmt.Errorf("list daily consumption: %w", err)
		}
		entries, _ := buildStockCard(opening[id], ledger, days, query.TZOffsetMinutes)
		return StockCardResponse{
			IngredientID: id, Name: base.Name, StockUnit: base.StockUnit, Units: base.Units,
			Opening: opening[id].Quantity, Closing: closing[id].Quantity, Entries: entries,
		}, nil
	})
}

func validateListQuery(query ListQuery) error {
	return ValidateGrossProfitQuery(GrossProfitQuery{From: query.From, To: query.To})
}

// ListReceipts returns Stock Receipts by occurred_at, newest first, with
// amounts only for a reader holding view_costs.
func (r *Reads) ListReceipts(ctx context.Context, actor Actor, query ListQuery) ([]ReceiptResponse, error) {
	if err := validateListQuery(query); err != nil {
		return nil, err
	}
	return executeRead(ctx, r.runner, actor, CapAdminister, func(rc ReadContext) ([]ReceiptResponse, error) {
		q := rc.Queries
		rows, err := q.InventoryListReceipts(ctx, sqlc.InventoryListReceiptsParams{FromAt: query.From, ToAt: query.To})
		if err != nil {
			return nil, fmt.Errorf("list receipts: %w", err)
		}
		return loadReceipts(ctx, q, rows, canViewCosts(rc.Capabilities))
	})
}

// ListProductions returns Batch Productions by recorded_at, newest first.
func (r *Reads) ListProductions(ctx context.Context, actor Actor, query ListQuery) ([]ProductionResponse, error) {
	if err := validateListQuery(query); err != nil {
		return nil, err
	}
	return executeRead(ctx, r.runner, actor, CapAdminister, func(rc ReadContext) ([]ProductionResponse, error) {
		q := rc.Queries
		rows, err := q.InventoryListProductions(ctx, sqlc.InventoryListProductionsParams{FromAt: query.From, ToAt: query.To})
		if err != nil {
			return nil, fmt.Errorf("list productions: %w", err)
		}
		productions := make([]sqlc.InventoryBatchProduction, len(rows))
		for i, p := range rows {
			productions[i] = sqlc.InventoryBatchProduction{
				ID: p.ID, IngredientID: p.IngredientID, Batches: p.Batches, YieldStockQuantity: p.YieldStockQuantity,
				ActorStaffIdentityID: p.ActorStaffIdentityID, RecordedAt: p.RecordedAt, VoidedAt: p.VoidedAt,
				VoidedByStaffIdentityID: p.VoidedByStaffIdentityID, VoidReason: p.VoidReason,
			}
		}
		return loadProductions(ctx, q, productions)
	})
}

// BatchOptions returns the prepared Ingredients a Barista can produce: not
// retired and with a Batch Recipe, sorted by name. It never carries a cost.
func (r *Reads) BatchOptions(ctx context.Context, actor Actor) ([]BatchOption, error) {
	return executeRead(ctx, r.runner, actor, CapRecordBatches, func(rc ReadContext) ([]BatchOption, error) {
		q := rc.Queries
		book, err := LoadBook(ctx, q)
		if err != nil {
			return nil, err
		}
		var ids []uuid.UUID
		for id, ing := range book.Ingredients {
			batch, ok := book.Batches[id]
			if ing.Kind == KindPrepared && !ing.Retired && ok && len(batch.Lines) > 0 {
				ids = append(ids, id)
			}
		}
		out := make([]BatchOption, 0, len(ids))
		if len(ids) == 0 {
			return out, nil
		}
		unitRows, err := q.InventoryListIngredientUnits(ctx, ids)
		if err != nil {
			return nil, fmt.Errorf("list ingredient units: %w", err)
		}
		units := unitsByIngredient(unitRows)
		levels, err := LoadStock(ctx, q, ids, time.Now().Add(stockReadSlack))
		if err != nil {
			return nil, err
		}
		for _, id := range ids {
			ing, batch := book.Ingredients[id], book.Batches[id]
			opt := BatchOption{
				IngredientID: id, Name: ing.Name, StockUnit: ing.StockUnit,
				Units:              make([]IngredientUnitResponse, 0, len(units[id])),
				YieldStockQuantity: batch.Yield, Lines: make([]ProductionLineResponse, 0, len(batch.Lines)),
				Stock: levels[id].Quantity,
			}
			for _, u := range units[id] {
				opt.Units = append(opt.Units, IngredientUnitResponse{ID: u.ID, Name: u.Name, StockQuantity: u.StockQuantity})
			}
			for _, l := range batch.Lines {
				input := book.Ingredients[l.IngredientID]
				opt.Lines = append(opt.Lines, ProductionLineResponse{
					IngredientID: l.IngredientID, IngredientName: input.Name,
					StockUnit: input.StockUnit, StockQuantity: l.StockQty,
				})
			}
			out = append(out, opt)
		}
		sort.Slice(out, func(i, j int) bool {
			a, b := strings.ToLower(out[i].Name), strings.ToLower(out[j].Name)
			if a != b {
				return a < b
			}
			return out[i].IngredientID.String() < out[j].IngredientID.String()
		})
		return out, nil
	})
}
