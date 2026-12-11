package inventory

import (
	"time"

	"github.com/google/uuid"
)

// CreateIngredientCommand creates an Ingredient.
type CreateIngredientCommand struct {
	RequestID uuid.UUID `json:"request_id"`
	Name      string    `json:"name"`
	Kind      string    `json:"kind"`
	StockUnit string    `json:"stock_unit"`
}

// RenameIngredientCommand renames an Ingredient. IngredientID comes from the route.
type RenameIngredientCommand struct {
	RequestID    uuid.UUID `json:"request_id"`
	IngredientID uuid.UUID `json:"-"`
	Name         string    `json:"name"`
}

// RetireIngredientCommand retires an Ingredient. IngredientID comes from the route.
type RetireIngredientCommand struct {
	RequestID    uuid.UUID `json:"request_id"`
	IngredientID uuid.UUID `json:"-"`
}

// IngredientUnitInput is one Ingredient Unit in a replace-all set. ID is nil
// for a new unit.
type IngredientUnitInput struct {
	ID            *uuid.UUID `json:"id"`
	Name          string     `json:"name"`
	StockQuantity float64    `json:"stock_quantity"`
}

// SetIngredientUnitsCommand replaces an Ingredient's own units.
type SetIngredientUnitsCommand struct {
	RequestID    uuid.UUID             `json:"request_id"`
	IngredientID uuid.UUID             `json:"-"`
	Units        []IngredientUnitInput `json:"units"`
}

// RecordCostCommand appends a purchase-price entry to a raw Ingredient:
// AmountVND paid for Quantity of Unit.
type RecordCostCommand struct {
	RequestID    uuid.UUID `json:"request_id"`
	IngredientID uuid.UUID `json:"-"`
	AmountVND    int64     `json:"amount_vnd"`
	Quantity     float64   `json:"quantity"`
	Unit         UnitRef   `json:"unit"`
}

// IngredientUnitResponse is one Ingredient Unit.
type IngredientUnitResponse struct {
	ID            uuid.UUID `json:"id"`
	Name          string    `json:"name"`
	StockQuantity float64   `json:"stock_quantity"`
}

// IngredientResponse is one Ingredient. CostPerStockUnit is null when the
// caller lacks inventory.view_costs or the Ingredient has no cost.
type IngredientResponse struct {
	ID               uuid.UUID                `json:"id"`
	Name             string                   `json:"name"`
	Kind             string                   `json:"kind"`
	StockUnit        string                   `json:"stock_unit"`
	Retired          bool                     `json:"retired"`
	Units            []IngredientUnitResponse `json:"units"`
	CostPerStockUnit *float64                 `json:"cost_per_stock_unit"`
}

// CostEntryResponse is one recorded cost entry.
type CostEntryResponse struct {
	ID               uuid.UUID  `json:"id"`
	IngredientID     uuid.UUID  `json:"ingredient_id"`
	AmountVND        int64      `json:"amount_vnd"`
	Quantity         float64    `json:"quantity"`
	UnitCode         *string    `json:"unit_code"`
	IngredientUnitID *uuid.UUID `json:"ingredient_unit_id"`
	CostPerStockUnit float64    `json:"cost_per_stock_unit"`
	RecordedAt       time.Time  `json:"recorded_at"`
	// ReceiptID is set when the entry came from a Stock Receipt line.
	ReceiptID *uuid.UUID `json:"receipt_id"`
	// Voided is true when that receipt was voided: the entry no longer counts.
	Voided bool `json:"voided"`
}

// RecipeLineInput is one Recipe line as entered.
type RecipeLineInput struct {
	IngredientID uuid.UUID `json:"ingredient_id"`
	Quantity     float64   `json:"quantity"`
	Unit         UnitRef   `json:"unit"`
}

// SetRecipeCommand replaces a sale Recipe's lines; an empty list deletes it.
// OwnerKind and OwnerID come from the route.
type SetRecipeCommand struct {
	RequestID uuid.UUID         `json:"request_id"`
	OwnerKind string            `json:"-"`
	OwnerID   uuid.UUID         `json:"-"`
	Lines     []RecipeLineInput `json:"lines"`
}

// SetBatchRecipeCommand replaces a prepared Ingredient's Batch Recipe.
// YieldQuantity is in the prepared Ingredient's Stock Units. An empty Lines
// deletes the Batch Recipe.
type SetBatchRecipeCommand struct {
	RequestID     uuid.UUID         `json:"request_id"`
	IngredientID  uuid.UUID         `json:"-"`
	YieldQuantity float64           `json:"yield_quantity"`
	Lines         []RecipeLineInput `json:"lines"`
}

// RecipeLineResponse is one stored line, in its entered unit.
type RecipeLineResponse struct {
	IngredientID       uuid.UUID  `json:"ingredient_id"`
	IngredientName     string     `json:"ingredient_name"`
	IngredientKind     string     `json:"ingredient_kind"`
	StockUnit          string     `json:"stock_unit"`
	Quantity           float64    `json:"quantity"`
	UnitCode           *string    `json:"unit_code"`
	IngredientUnitID   *uuid.UUID `json:"ingredient_unit_id"`
	IngredientUnitName *string    `json:"ingredient_unit_name"`
}

// RecipeResponse is one Recipe or Batch Recipe. Lines is empty when none exists.
type RecipeResponse struct {
	OwnerKind     string               `json:"owner_kind"`
	OwnerID       uuid.UUID            `json:"owner_id"`
	YieldQuantity *float64             `json:"yield_quantity"`
	Lines         []RecipeLineResponse `json:"lines"`
}

// IngredientDetailResponse is one Ingredient with its cost history (only with
// inventory.view_costs) and, for a prepared Ingredient, its Batch Recipe.
type IngredientDetailResponse struct {
	IngredientResponse
	CostHistory []CostEntryResponse `json:"cost_history"`
	BatchRecipe *RecipeResponse     `json:"batch_recipe"`
}

// ReceiptLineInput is one purchased Ingredient: AmountVND paid for Quantity of Unit.
type ReceiptLineInput struct {
	IngredientID uuid.UUID `json:"ingredient_id"`
	Quantity     float64   `json:"quantity"`
	Unit         UnitRef   `json:"unit"`
	AmountVND    int64     `json:"amount_vnd"`
}

// RecordReceiptCommand records a Stock Receipt. OccurredAt is the date bought
// (default now, at most 7 days back).
type RecordReceiptCommand struct {
	RequestID  uuid.UUID          `json:"request_id"`
	OccurredAt *time.Time         `json:"occurred_at"`
	Note       *string            `json:"note"`
	Lines      []ReceiptLineInput `json:"lines"`
}

// VoidCommand voids a Stock Receipt or Batch Production. ID comes from the route.
type VoidCommand struct {
	RequestID uuid.UUID `json:"request_id"`
	ID        uuid.UUID `json:"-"`
	Reason    string    `json:"reason"`
}

// ReceiptLineResponse is one receipt line. AmountVND is nil without view_costs.
type ReceiptLineResponse struct {
	ID                 uuid.UUID  `json:"id"`
	IngredientID       uuid.UUID  `json:"ingredient_id"`
	IngredientName     string     `json:"ingredient_name"`
	StockUnit          string     `json:"stock_unit"`
	Quantity           float64    `json:"quantity"`
	UnitCode           *string    `json:"unit_code"`
	IngredientUnitID   *uuid.UUID `json:"ingredient_unit_id"`
	IngredientUnitName *string    `json:"ingredient_unit_name"`
	StockQuantity      float64    `json:"stock_quantity"`
	AmountVND          *int64     `json:"amount_vnd"`
}

// ReceiptResponse is one Stock Receipt. TotalVND is nil without view_costs.
type ReceiptResponse struct {
	ID         uuid.UUID             `json:"id"`
	Note       *string               `json:"note"`
	OccurredAt time.Time             `json:"occurred_at"`
	RecordedAt time.Time             `json:"recorded_at"`
	ActorName  string                `json:"actor_name"`
	Voided     bool                  `json:"voided"`
	VoidedAt   *time.Time            `json:"voided_at"`
	VoidReason *string               `json:"void_reason"`
	TotalVND   *int64                `json:"total_vnd"`
	Lines      []ReceiptLineResponse `json:"lines"`
}

// RecordProductionCommand records a Batch Production of a prepared Ingredient.
type RecordProductionCommand struct {
	RequestID    uuid.UUID `json:"request_id"`
	IngredientID uuid.UUID `json:"ingredient_id"`
	Batches      float64   `json:"batches"`
}

// ProductionLineResponse is one raw input a production took, snapshotted in
// Stock Units with the input's name at recording.
type ProductionLineResponse struct {
	IngredientID   uuid.UUID `json:"ingredient_id"`
	IngredientName string    `json:"ingredient_name"`
	StockUnit      string    `json:"stock_unit"`
	StockQuantity  float64   `json:"stock_quantity"`
}

// ProductionResponse is one Batch Production. It carries no cost: a Barista
// receives it.
type ProductionResponse struct {
	ID                 uuid.UUID                `json:"id"`
	IngredientID       uuid.UUID                `json:"ingredient_id"`
	IngredientName     string                   `json:"ingredient_name"`
	StockUnit          string                   `json:"stock_unit"`
	Batches            float64                  `json:"batches"`
	YieldStockQuantity float64                  `json:"yield_stock_quantity"`
	RecordedAt         time.Time                `json:"recorded_at"`
	ActorName          string                   `json:"actor_name"`
	Voided             bool                     `json:"voided"`
	VoidedAt           *time.Time               `json:"voided_at"`
	VoidReason         *string                  `json:"void_reason"`
	Lines              []ProductionLineResponse `json:"lines"`
}

// RecordAdjustmentCommand records a Stock Adjustment. IngredientID comes from
// the route. DELTA takes a signed non-zero Quantity; SET takes the counted
// Quantity (>= 0).
type RecordAdjustmentCommand struct {
	RequestID    uuid.UUID `json:"request_id"`
	IngredientID uuid.UUID `json:"-"`
	Mode         string    `json:"mode"`
	Quantity     float64   `json:"quantity"`
	Unit         UnitRef   `json:"unit"`
	Reason       string    `json:"reason"`
	Note         *string   `json:"note"`
}

// AdjustmentResponse is one Stock Adjustment. StockBefore and StockDelta of a
// SET are null when the Ingredient had no stock yet. StockAfter is Current
// Stock right after the adjustment.
type AdjustmentResponse struct {
	ID                  uuid.UUID  `json:"id"`
	IngredientID        uuid.UUID  `json:"ingredient_id"`
	Mode                string     `json:"mode"`
	Quantity            float64    `json:"quantity"`
	UnitCode            *string    `json:"unit_code"`
	IngredientUnitID    *uuid.UUID `json:"ingredient_unit_id"`
	StockDelta          *float64   `json:"stock_delta"`
	TargetStockQuantity *float64   `json:"target_stock_quantity"`
	StockBefore         *float64   `json:"stock_before"`
	StockAfter          *float64   `json:"stock_after"`
	Reason              string     `json:"reason"`
	Note                *string    `json:"note"`
	RecordedAt          time.Time  `json:"recorded_at"`
}

// StockRow is one Ingredient's Current Stock. Quantity is nil when it has no
// stock entry yet. ValueVND is nil without view_costs, and unless the quantity
// is positive and the Ingredient has a cost. LastSetAt is the instant of its
// latest SET adjustment (its Stock Baseline), nil before any; entries dated
// before it do not move Current Stock (spec §3.1).
type StockRow struct {
	IngredientID   uuid.UUID                `json:"ingredient_id"`
	Name           string                   `json:"name"`
	Kind           string                   `json:"kind"`
	StockUnit      string                   `json:"stock_unit"`
	Retired        bool                     `json:"retired"`
	Quantity       *float64                 `json:"quantity"`
	Negative       bool                     `json:"negative"`
	LastMovementAt *time.Time               `json:"last_movement_at"`
	LastSetAt      *time.Time               `json:"last_set_at"`
	FeatureGap     bool                     `json:"feature_gap"`
	Units          []IngredientUnitResponse `json:"units"`
	ValueVND       *float64                 `json:"value_vnd"`
}

// StockResponse is every Ingredient's stock. TotalValueVND is nil without view_costs.
type StockResponse struct {
	Rows          []StockRow `json:"rows"`
	TotalValueVND *float64   `json:"total_value_vnd"`
}

// StockCardQuery is the stock card period [From, To) and the client's UTC
// offset, used only to bucket sales days.
type StockCardQuery struct {
	From            time.Time
	To              time.Time
	TZOffsetMinutes int
}

// StockCardEntry is one line of a stock card. Quantity is signed; for an
// ADJUSTMENT_SET it is the counted target. Balance is the running stock after
// the entry, nil while the Ingredient has no stock. ActorName is nil for
// SALES_DAY.
type StockCardEntry struct {
	At        time.Time `json:"at"`
	Kind      string    `json:"kind"`
	RefID     uuid.UUID `json:"ref_id"`
	Quantity  float64   `json:"quantity"`
	Voided    bool      `json:"voided"`
	Balance   *float64  `json:"balance"`
	Note      *string   `json:"note"`
	ActorName *string   `json:"actor_name"`
}

// StockCardResponse is one Ingredient's stock card. Closing is Current Stock at
// the end of the period and is authoritative over the entries' running balance.
type StockCardResponse struct {
	IngredientID uuid.UUID                `json:"ingredient_id"`
	Name         string                   `json:"name"`
	StockUnit    string                   `json:"stock_unit"`
	Units        []IngredientUnitResponse `json:"units"`
	Opening      *float64                 `json:"opening"`
	Closing      *float64                 `json:"closing"`
	Entries      []StockCardEntry         `json:"entries"`
}

// ListQuery is a period [From, To) for the receipt and production lists.
type ListQuery struct {
	From time.Time
	To   time.Time
}

// BatchOption is one prepared Ingredient a Barista can produce. It carries no
// cost or amount. Lines are the inputs of one batch, in Stock Units.
type BatchOption struct {
	IngredientID       uuid.UUID                `json:"ingredient_id"`
	Name               string                   `json:"name"`
	StockUnit          string                   `json:"stock_unit"`
	Units              []IngredientUnitResponse `json:"units"`
	YieldStockQuantity float64                  `json:"yield_stock_quantity"`
	Lines              []ProductionLineResponse `json:"lines"`
	Stock              *float64                 `json:"stock"`
}

// IdempotencyKey is the request id the command pipeline keys on; it makes each
// JSON command DTO an httpx.CommandBody.
func (b CreateIngredientCommand) IdempotencyKey() uuid.UUID   { return b.RequestID }
func (b RenameIngredientCommand) IdempotencyKey() uuid.UUID   { return b.RequestID }
func (b RetireIngredientCommand) IdempotencyKey() uuid.UUID   { return b.RequestID }
func (b SetIngredientUnitsCommand) IdempotencyKey() uuid.UUID { return b.RequestID }
func (b RecordCostCommand) IdempotencyKey() uuid.UUID         { return b.RequestID }
func (b SetBatchRecipeCommand) IdempotencyKey() uuid.UUID     { return b.RequestID }
func (b RecordReceiptCommand) IdempotencyKey() uuid.UUID      { return b.RequestID }
func (b VoidCommand) IdempotencyKey() uuid.UUID               { return b.RequestID }
func (b RecordProductionCommand) IdempotencyKey() uuid.UUID   { return b.RequestID }
func (b RecordAdjustmentCommand) IdempotencyKey() uuid.UUID   { return b.RequestID }
