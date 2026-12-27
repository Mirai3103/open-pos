package inventory

import (
	"context"
	"fmt"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
)

// StockLevel is one Ingredient's Current Stock in its Stock Unit. Quantity is
// nil when the Ingredient has no stock entry yet ("no stock", not zero).
type StockLevel struct {
	IngredientID uuid.UUID
	BaseAt       *time.Time
	BaseIsSet    bool
	Quantity     *float64
	// LastMovedAt is the latest non-voided movement of any kind, sales and SETs
	// included; nil when there is none.
	LastMovedAt *time.Time
}

// cleanZero turns a negative zero into 0, so JSON never shows "-0".
func cleanZero(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

// LoadStock returns Current Stock at until (exclusive) for every requested
// Ingredient, per spec §3.1. Every id has an entry; ids are deduplicated
// before the query because repeated ids would multiply the moved sum.
func LoadStock(ctx context.Context, q *sqlc.Queries, ids []uuid.UUID, until time.Time) (map[uuid.UUID]StockLevel, error) {
	out := make(map[uuid.UUID]StockLevel, len(ids))
	unique := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if _, seen := out[id]; seen {
			continue
		}
		out[id] = StockLevel{IngredientID: id}
		unique = append(unique, id)
	}
	if len(unique) == 0 {
		return out, nil
	}
	rows, err := q.InventoryStockAsOf(ctx, sqlc.InventoryStockAsOfParams{IngredientIds: unique, Until: until})
	if err != nil {
		return nil, fmt.Errorf("load stock: %w", err)
	}
	for _, r := range rows {
		level := StockLevel{IngredientID: r.IngredientID, BaseIsSet: r.BaseIsSet, LastMovedAt: &r.LastMovedAt}
		if r.HasBase {
			level.BaseAt = &r.BaseAt
			qty := cleanZero(Round3(r.BaseQuantity + r.Moved))
			level.Quantity = &qty
		}
		out[r.IngredientID] = level
	}
	return out, nil
}
