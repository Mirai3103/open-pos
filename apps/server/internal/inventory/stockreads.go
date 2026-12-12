package inventory

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/features"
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
		if level.BaseIsSet && level.BaseAt != nil {
			at := *level.BaseAt
			row.LastSetAt = &at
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

// cardCut is a point where a stock card's sales are split: the instant of a
// SET, or the first-entry baseline of an Ingredient with no stock at From.
type cardCut struct {
	at    time.Time
	first bool
}

// cardCuts finds the cuts inside a period (spec §3.1): every SET, and, when the
// Ingredient has no stock at From, the first non-voided entry unless that is
// itself a SET. It returns them sorted (a first-entry cut before a SET at the
// same instant), the SET instants and first-entry instant as the sales query
// takes them, and the instant of the first non-voided entry (nil when
// the Ingredient already has stock at From or nothing counts in the period).
func cardCuts(opening StockLevel, ledger []sqlc.InventoryListStockEntriesRow,
) (cuts []cardCut, sets []time.Time, first *time.Time, firstEntry *time.Time) {
	var earliest *sqlc.InventoryListStockEntriesRow
	for i, e := range ledger {
		if e.Voided {
			continue
		}
		if e.Kind == EntryAdjustmentSet {
			sets = append(sets, e.At)
			cuts = append(cuts, cardCut{at: e.At})
		}
		if earliest == nil || e.At.Before(earliest.At) {
			earliest = &ledger[i]
		}
	}
	if opening.BaseAt == nil && earliest != nil {
		at := earliest.At
		firstEntry = &at
		if earliest.Kind != EntryAdjustmentSet {
			first = &at
			cuts = append(cuts, cardCut{at: at, first: true})
		}
	}
	sort.SliceStable(cuts, func(i, j int) bool {
		if !cuts[i].at.Equal(cuts[j].at) {
			return cuts[i].at.Before(cuts[j].at)
		}
		return cuts[i].first && !cuts[j].first
	})
	return cuts, sets, first, firstEntry
}

// buildStockCard merges ledger entries and sales pieces in time order and
// computes each running balance. A sales piece is one local day's sales within
// one segment between cuts (cardCuts), placed at the end of that segment, so it
// follows the ledger entries it shares a segment with and precedes the next
// cut. Every piece counts, except those before the first stock entry of an
// Ingredient with no stock at from: they are listed with the balance unchanged.
// It returns the running closing balance.
func buildStockCard(opening StockLevel, ledger []sqlc.InventoryListStockEntriesRow,
	sales []sqlc.InventoryListDailyConsumptionRow, tzOffsetMinutes int, from, to time.Time,
) ([]StockCardEntry, *float64) {
	cuts, _, _, firstEntry := cardCuts(opening, ledger)
	entries := make([]StockCardEntry, 0, len(ledger)+len(sales))
	uncounted := map[int]bool{}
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
	for _, d := range sales {
		qty := cleanZero(-Round3(d.Quantity))
		if qty == 0 {
			continue
		}
		end := salesDayAt(d.Day, tzOffsetMinutes).Add(24 * time.Hour)
		var upper *time.Time
		if k := int(d.Segment); k < len(cuts) {
			upper = &cuts[k].at
			if upper.Before(end) {
				end = *upper
			}
		}
		if to.Before(end) {
			end = to
		}
		at := end.Add(-time.Microsecond)
		if at.Before(from) {
			// Only a sale exactly at a SET at from: the SET replaces it.
			continue
		}
		if opening.BaseAt == nil && (firstEntry == nil || (upper != nil && !upper.After(*firstEntry))) {
			uncounted[len(entries)] = true
		}
		entries = append(entries, StockCardEntry{At: at, Kind: EntrySalesDay, Quantity: qty})
	}
	// Stable, so a ledger entry precedes a sales piece at the same instant. The
	// permutation is tracked to carry the uncounted flags.
	order := make([]int, len(entries))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool { return entries[order[i]].At.Before(entries[order[j]].At) })
	sorted := make([]StockCardEntry, len(entries))
	counted := make([]StockEntry, len(entries))
	for i, src := range order {
		e := entries[src]
		sorted[i] = e
		counted[i] = StockEntry{
			At: e.At, Kind: e.Kind, RefID: e.RefID, Quantity: e.Quantity,
			Voided: e.Voided || uncounted[src], IsSet: e.Kind == EntryAdjustmentSet,
		}
	}
	balances, closing := RunningBalance(opening.Quantity, counted)
	for i := range sorted {
		sorted[i].Balance = balances[i]
	}
	if closing != nil {
		v := cleanZero(*closing)
		closing = &v
	}
	return sorted, closing
}

// StockCard returns one Ingredient's stock card for [From, To): opening stock,
// the entries with a running balance, and closing stock. Closing is Current
// Stock at To from LoadStock, so it stays right when a sales day straddles a
// baseline and the running balance cannot say so exactly.
func (r *Reads) StockCard(ctx context.Context, actor Actor, id uuid.UUID, query StockCardQuery) (StockCardResponse, error) {
	if err := validatePeriod(query.From, query.To, query.TZOffsetMinutes); err != nil {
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
		_, sets, first, _ := cardCuts(opening[id], ledger)
		params := sqlc.InventoryListDailyConsumptionParams{
			//nolint:gosec // G115: validatePeriod bounds the offset to -720..840 minutes
			IngredientID: id, FromAt: query.From, ToAt: query.To, TzOffsetMinutes: int32(query.TZOffsetMinutes),
			SetBoundaries: sets,
		}
		if first != nil {
			params.FirstBoundary = sql.NullTime{Time: *first, Valid: true}
		}
		days, err := q.InventoryListDailyConsumption(ctx, params)
		if err != nil {
			return StockCardResponse{}, fmt.Errorf("list daily consumption: %w", err)
		}
		entries, _ := buildStockCard(opening[id], ledger, days, query.TZOffsetMinutes, query.From, query.To)
		return StockCardResponse{
			IngredientID: id, Name: base.Name, StockUnit: base.StockUnit, Units: base.Units,
			Opening: opening[id].Quantity, Closing: closing[id].Quantity, Entries: entries,
		}, nil
	})
}

func validateListQuery(query ListQuery) error {
	return validatePeriod(query.From, query.To, 0)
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
