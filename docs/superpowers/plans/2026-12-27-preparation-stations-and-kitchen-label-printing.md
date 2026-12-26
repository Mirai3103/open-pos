# Preparation Stations (`BA-3`), Split Kitchen Tickets & Cup Label Printing Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Deliver store-wide toggleable Preparation Stations (`BA-3`), split/combined Kitchen Ticket printing (`80mm`/`58mm`), and Cup Label Sticker printing (`50×30mm`/`40×30mm`) through the existing loose-coupled `PrintDocument` + `PrintTransport` module (`window.print()`).

**Architecture:** Preparation Stations live in `internal/catalog` alongside category routing flags (`preparation_station_id`, `skip_kitchen_ticket`, `print_label`). `internal/sales` snapshots those three values onto `committed_items` at `Commit` and onto `preparation_units` at `Submit`; `internal/preparation` copies them on `Remake` and exposes them (without any financial data) on `GET /preparation/queue`. On the frontend, `apps/web/src/lib/printing/` gains `printBatch`, routing metadata (`kind`, `stationName`, `cutAfter`), thermal/label AST blocks, and pure builders for kitchen tickets and cup labels consumed by POS and KDS with zero extra HTTP round-trips.

**Tech Stack:** Go 1.24 (Echo, pgx/v5, sqlc, Swaggo), PostgreSQL 17, React 19 + TypeScript (TanStack Query/Router, Zustand, Orval, Vitest, Testing Library), Taskfile.

**Spec:** [docs/superpowers/specs/2026-12-27-preparation-stations-and-kitchen-label-printing-design.md](../specs/2026-12-27-preparation-stations-and-kitchen-label-printing-design.md)

## Global Constraints

- **No hardware printer drivers or ESC-POS networking in this plan:** Only `BrowserPrintTransport` (`window.print()`) is implemented; `PrintDocument` carries JSON-serializable `kind`, `stationName`, and `cutAfter` metadata so future Wails/Android/ESC-POS transports plug in without modifying POS/KDS callers.
- **No cross-slice Go imports (ADR-024):** `internal/catalog` owns `preparation_stations`; `internal/sales` and `internal/preparation` read SQL tables/snapshots only.
- **No financial data in Preparation (ADR-024):** `preparation_units` and `GET /preparation/queue` must never include prices. Optional cup-label prices are resolved on POS from `ServiceSession.checks[].charge_allocations` and omitted when reprinting from KDS.
- **ADR-048 mutation compliance:** Every Go mutation reloads capabilities inside its transaction, enforces idempotency via `request_id`, and persists its Audit Event in the same transaction.
- **Audit event naming & registry:** New catalog events use dot-separated names (`catalog.station.created`, `catalog.station.updated`, `catalog.station.retired`, `catalog.category.routing_changed`) and must be added to `catalogEventTypes` in `apps/server/internal/audit/areas.go`.
- **Non-blocking print UX:** Print failures or canceling `window.print()` must never roll back or block `SubmitOrder`, `Remake`, or `Cancel`. Per-device auto-print defaults to `"off"` in `localStorage`.
- **Whole VND & Vietnamese UI copy:** All user-facing labels/messages are Vietnamese; money is exact integer VND.

---

## File Structure

### Backend (`apps/server/`)
- Create: `internal/platform/database/migrations/000032_add_preparation_stations_and_print_routing.sql`
- Modify: `sql/queries/catalog.sql`, `sql/queries/sales.sql`, `sql/queries/preparation.sql` (and regenerated `internal/platform/database/sqlc/*`)
- Create: `internal/catalog/stations.go`, `internal/catalog/routing.go`, `internal/catalog/http_stations.go`, `internal/catalog/stations_integration_test.go`
- Modify: `internal/catalog/domain.go`, `internal/catalog/errors.go`, `internal/catalog/dto.go`, `internal/catalog/projections.go`, `internal/catalog/projection_management.go`, `internal/catalog/http_categories.go`, `internal/catalog/routes.go`
- Modify: `internal/audit/areas.go`
- Modify: `internal/sales/commit.go`, `internal/sales/submit.go`, `internal/sales/projection.go`, `internal/sales/dto.go`, `internal/sales/submit_integration_test.go` (or dedicated `internal/sales/print_routing_integration_test.go`)
- Modify: `internal/preparation/remake.go`, `internal/preparation/queue.go`, `internal/preparation/http.go`, `internal/preparation/dto.go`, `internal/preparation/queue_integration_test.go`

### Frontend (`apps/web/`)
- Modify: `src/lib/printing/types.ts`, `src/lib/printing/service.ts`, `src/lib/printing/transports/browser-print.ts`, `src/lib/printing/print.css`, `src/lib/printing/printing.test.ts`
- Create: `src/lib/printing/builders/kitchen-ticket.ts`, `src/lib/printing/builders/cup-label.ts`, `src/lib/printing/builders/kitchen-ticket.test.ts`, `src/lib/printing/builders/cup-label.test.ts`
- Modify: `src/features/store-features/lib/store-features.ts`, `src/features/store-features/lib/store-features.test.ts`
- Modify: `src/stores/use-preferences-store.ts`, `src/stores/use-preferences-store.test.ts`
- Modify: `src/features/settings/components/settings-view.tsx`, `src/features/settings/components/settings-view.test.tsx`
- Create: `src/features/catalog/api/use-stations.ts`, `src/features/catalog/components/station-manager-modal.tsx`, `src/features/catalog/components/station-manager-modal.test.tsx`
- Modify: `src/features/catalog/lib/catalog-model.ts`, `src/features/catalog/lib/forms.ts`, `src/features/catalog/lib/save-plan.ts`, `src/features/catalog/lib/save-plan.test.ts`, `src/features/catalog/api/use-catalog-mutations.ts`, `src/features/catalog/components/category-dialog.tsx` (exact category form component), `src/features/catalog/components/menu-manage-view.tsx` (exact menu manage view)
- Create: `src/features/printing/use-operational-print.ts`, `src/features/printing/use-operational-print.test.ts`, `src/features/printing/components/print-action-menu.tsx`
- Modify: `src/features/pos/` (checkout/dine-in submit & active session reprint/cancel hooks/views)
- Modify: `src/features/kds/lib/board.ts`, `src/features/kds/lib/board.test.ts`, `src/features/kds/components/kds-view.tsx`, `src/features/kds/components/kds-view.test.tsx`, `src/features/kds/components/ticket-card.tsx` (exact KDS ticket card component)

### Docs
- Modify: `spec/decisions.md` (`ADR-090`), `docs/backlog/backend-alignment.md`, `ROADMAP.md`

---

### Task 1: Database Migration `000032` & SQL Queries (`sqlc` regen)

**Files:**
- Create: `apps/server/internal/platform/database/migrations/000032_add_preparation_stations_and_print_routing.sql`
- Modify: `apps/server/sql/queries/catalog.sql`
- Modify: `apps/server/sql/queries/sales.sql`
- Modify: `apps/server/sql/queries/preparation.sql`
- Regenerate: `apps/server/internal/platform/database/sqlc/*`
- Test: `apps/server/internal/catalog/schema_integration_test.go` (add migration assertion)

**Interfaces:**
- Produces SQL tables/columns:
  - `store_features` rows: `'preparation_stations'`, `'kitchen_ticket_printing'`, `'cup_label_printing'` (all `FALSE`)
  - `preparation_stations` (`id`, `name`, `display_order`, `retired_at`, `retirement_reason`, `retirement_note`, `created_at`, `updated_at`)
  - `menu_categories`: `preparation_station_id`, `skip_kitchen_ticket`, `print_label`
  - `committed_items`: `station_name`, `skip_kitchen_ticket`, `print_label`
  - `preparation_units`: `station_name`, `skip_kitchen_ticket`, `print_label`
- Produces `sqlc.Queries` methods: `ListPreparationStations`, `ListActivePreparationStations`, `GetPreparationStationForUpdate`, `CreatePreparationStation`, `UpdatePreparationStation`, `RetirePreparationStation`, `ClearCategoryStationByStationID`, `UpdateMenuCategoryRouting`, and updated `InsertCommittedItem`, `InsertPreparationUnit`, `InsertPreparationRemakeUnit`, `ListActivePreparationUnits`, `ListPreparationUnitsBySessionIDs`.

- [ ] **Step 1: Write migration `000032_add_preparation_stations_and_print_routing.sql`**

Create `apps/server/internal/platform/database/migrations/000032_add_preparation_stations_and_print_routing.sql`:

```sql
-- 000032: Preparation Stations (BA-3) and kitchen ticket / cup label print routing.

INSERT INTO store_features (key, enabled)
VALUES
    ('preparation_stations', FALSE),
    ('kitchen_ticket_printing', FALSE),
    ('cup_label_printing', FALSE)
ON CONFLICT (key) DO NOTHING;

CREATE TABLE IF NOT EXISTS preparation_stations (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    name TEXT NOT NULL CHECK (char_length(btrim(name)) BETWEEN 1 AND 60),
    display_order INT NOT NULL DEFAULT 0 CHECK (display_order BETWEEN 0 AND 9999),
    retired_at TIMESTAMPTZ NULL,
    retirement_reason TEXT NULL,
    retirement_note TEXT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT chk_preparation_stations_retirement CHECK (
        (retired_at IS NULL AND retirement_reason IS NULL AND retirement_note IS NULL)
        OR (retired_at IS NOT NULL AND retirement_reason IS NOT NULL)
    )
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_preparation_stations_active_name
    ON preparation_stations (lower(btrim(name)))
    WHERE retired_at IS NULL;

ALTER TABLE menu_categories
    ADD COLUMN IF NOT EXISTS preparation_station_id UUID NULL REFERENCES preparation_stations(id),
    ADD COLUMN IF NOT EXISTS skip_kitchen_ticket BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS print_label BOOLEAN NOT NULL DEFAULT TRUE;

CREATE INDEX IF NOT EXISTS idx_menu_categories_station
    ON menu_categories (preparation_station_id)
    WHERE preparation_station_id IS NOT NULL;

ALTER TABLE committed_items
    ADD COLUMN IF NOT EXISTS station_name TEXT NULL,
    ADD COLUMN IF NOT EXISTS skip_kitchen_ticket BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS print_label BOOLEAN NOT NULL DEFAULT TRUE;

ALTER TABLE preparation_units
    ADD COLUMN IF NOT EXISTS station_name TEXT NULL,
    ADD COLUMN IF NOT EXISTS skip_kitchen_ticket BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS print_label BOOLEAN NOT NULL DEFAULT TRUE;
```

- [ ] **Step 2: Add station & routing queries to `apps/server/sql/queries/catalog.sql`**

Append to `apps/server/sql/queries/catalog.sql`:

```sql
-- name: ListPreparationStations :many
SELECT id, name, display_order, retired_at, retirement_reason, retirement_note, created_at, updated_at
FROM preparation_stations
ORDER BY display_order ASC, lower(name) ASC, id ASC;

-- name: ListActivePreparationStations :many
SELECT id, name, display_order, retired_at, retirement_reason, retirement_note, created_at, updated_at
FROM preparation_stations
WHERE retired_at IS NULL
ORDER BY display_order ASC, lower(name) ASC, id ASC;

-- name: GetPreparationStationForUpdate :one
SELECT id, name, display_order, retired_at, retirement_reason, retirement_note, created_at, updated_at
FROM preparation_stations
WHERE id = $1
FOR UPDATE;

-- name: CreatePreparationStation :one
INSERT INTO preparation_stations (name, display_order)
VALUES ($1, $2)
RETURNING id, name, display_order, retired_at, retirement_reason, retirement_note, created_at, updated_at;

-- name: UpdatePreparationStation :one
UPDATE preparation_stations
SET name = $2,
    display_order = $3,
    updated_at = now()
WHERE id = $1
RETURNING id, name, display_order, retired_at, retirement_reason, retirement_note, created_at, updated_at;

-- name: RetirePreparationStation :one
UPDATE preparation_stations
SET retired_at = now(),
    retirement_reason = $2,
    retirement_note = $3,
    updated_at = now()
WHERE id = $1
RETURNING id, name, display_order, retired_at, retirement_reason, retirement_note, created_at, updated_at;

-- name: ClearCategoryStationByStationID :many
UPDATE menu_categories
SET preparation_station_id = NULL,
    updated_at = now()
WHERE preparation_station_id = $1
RETURNING id;

-- name: UpdateMenuCategoryRouting :one
UPDATE menu_categories
SET preparation_station_id = $2,
    skip_kitchen_ticket = $3,
    print_label = $4,
    updated_at = now()
WHERE id = $1
RETURNING id, name, icon, display_order, preparation_station_id, skip_kitchen_ticket, print_label,
          retired_at, retirement_reason, retirement_note, created_at, updated_at;
```

Also inspect existing `SELECT` lists on `menu_categories` in `apps/server/sql/queries/catalog.sql` (`ListAllMenuCategories`, `GetMenuCategoryForUpdate`, `CreateMenuCategory`, etc.) and include `preparation_station_id, skip_kitchen_ticket, print_label` where full `menu_categories` rows are returned.

- [ ] **Step 3: Update `apps/server/sql/queries/sales.sql` and `apps/server/sql/queries/preparation.sql`**

1. In `apps/server/sql/queries/sales.sql`:
   - In the category lookup query used during Commit (check `GetMenuCategoryByID` or `GetMenuItemWithCategory` in `sales.sql`), `LEFT JOIN preparation_stations ps ON ps.id = mc.preparation_station_id AND ps.retired_at IS NULL` to select `ps.name AS station_name, mc.skip_kitchen_ticket, mc.print_label`.
   - In `InsertCommittedItem` and all `SELECT` queries reading `committed_items`, add `station_name, skip_kitchen_ticket, print_label`.
   - In `InsertPreparationUnit` and `ListPreparationUnitsBySessionIDs`, add `station_name, skip_kitchen_ticket, print_label`.
2. In `apps/server/sql/queries/preparation.sql`:
   - In `GetPreparationUnit`, `LockPreparationUnit`, `InsertPreparationRemakeUnit`, `ListActivePreparationUnits`, and any other `preparation_units` `SELECT` queries, add `station_name, skip_kitchen_ticket, print_label`.

- [ ] **Step 4: Regenerate sqlc and fix any existing struct literal callers so Go compiles**

Run: `task server:sqlc`
Run: `cd apps/server && go test ./internal/platform/database/... ./internal/platform/features/...`
Expected: `sqlc generate` succeeds cleanly; database migration & features tests pass (note: callers in `sales`/`preparation`/`catalog` with positional/named params will be updated in Tasks 2–3; update minimal compile sites in `sales`/`preparation` with existing defaults if needed so Task 1 compiles cleanly).

- [ ] **Step 5: Write schema & seed integration test for migration `000032`**

Add to `apps/server/internal/platform/features/features_integration_test.go` (alongside `TestInventoryFeatureIsSeededOff`):

```go
func TestPreparationAndPrintingFeaturesSeededOff(t *testing.T) {
	env := openFeatureTestEnv(t)
	ctx := context.Background()
	for _, key := range []string{"preparation_stations", "kitchen_ticket_printing", "cup_label_printing"} {
		on, err := features.Enabled(ctx, env.queries, key)
		require.NoError(t, err)
		assert.False(t, on, "feature %s should be seeded off", key)
	}
}
```

Run: `cd apps/server && go test -v ./internal/platform/features -run TestPreparationAndPrintingFeaturesSeededOff`
Expected: PASS.

- [ ] **Step 6: Commit Task 1**

```bash
git add apps/server/internal/platform/database/migrations/000032_add_preparation_stations_and_print_routing.sql apps/server/sql/queries/ apps/server/internal/platform/database/sqlc/ apps/server/internal/platform/features/features_integration_test.go
git commit -m "feat(db): add preparation_stations table and print routing snapshot columns"
```

---

### Task 2: Backend Catalog — Preparation Stations CRUD/Retire, Category Routing & Audit Registry

**Files:**
- Modify: `apps/server/internal/catalog/domain.go`
- Modify: `apps/server/internal/catalog/errors.go`
- Modify: `apps/server/internal/catalog/dto.go`
- Modify: `apps/server/internal/catalog/projections.go`
- Modify: `apps/server/internal/catalog/projection_management.go`
- Create: `apps/server/internal/catalog/stations.go`
- Create: `apps/server/internal/catalog/routing.go`
- Create: `apps/server/internal/catalog/http_stations.go`
- Modify: `apps/server/internal/catalog/http_categories.go`
- Modify: `apps/server/internal/catalog/routes.go`
- Modify: `apps/server/internal/audit/areas.go`
- Create: `apps/server/internal/catalog/stations_integration_test.go`

**Interfaces:**
- Consumes: `sqlc` queries from Task 1; `features.Enabled`, `features.ErrFeatureDisabled` from `internal/platform/features`.
- Produces HTTP endpoints:
  - `GET /api/v1/catalog/stations` (`?include_retired=true`) → `{ stations: StationResponse[] }`
  - `POST /api/v1/catalog/stations` (`CreateStationRequest`) → `201 StationResponse`
  - `PATCH /api/v1/catalog/stations/:station_id` (`UpdateStationRequest`) → `200 StationResponse`
  - `POST /api/v1/catalog/stations/:station_id/retirement` (`RetireRequest`) → `200 StationResponse`
  - `PATCH /api/v1/catalog/categories/:category_id/routing` (`SetCategoryRoutingRequest`) → `200 CategoryRoutingResponse`
- Extends `ManagementCategoryResponse` with `preparation_station_id`, `station_name`, `skip_kitchen_ticket`, `print_label`.

- [ ] **Step 1: Write failing integration tests in `apps/server/internal/catalog/stations_integration_test.go`**

Create `apps/server/internal/catalog/stations_integration_test.go` covering:
1. `TestStationCRUDAndFeatureGate`:
   - Creating a station while `preparation_stations` is OFF returns `features.ErrFeatureDisabled` (`409 FEATURE_DISABLED` via `MapHTTPError`).
   - Enabling `preparation_stations`, creating `"Quầy Cà phê"` (`display_order: 10`) succeeds (`201`), replay with same `request_id` is idempotent, duplicate case-insensitive `"quầy cà phê"` returns `ErrNameConflict` (`409`), Cashier without `catalog.administer_structure` gets `ErrForbidden` (`403`).
   - Updating station name & `display_order` succeeds (`200`) and records `catalog.station.updated` audit event.
2. `TestRetireStationClearsAssignedCategories`:
   - Assign a category via `SetCategoryRoutingHandler` (`preparation_station_id = &station.ID`, `skip_kitchen_ticket: false`, `print_label: true`).
   - Retire station with `Reason: "MENU_RESTRUCTURE"` → returns retired `StationResponse`, clears `menu_categories.preparation_station_id` to `NULL` in same transaction, writes `catalog.station.retired` audit event, allows creating a new active station with the retired station's name, and rejects updating the retired station with `ErrEntityRetired`.
3. `TestSetCategoryRoutingValidationAndProjection`:
   - Assigning a retired or unknown `station_id` returns `ErrEntityRetired` / `ErrNotFound`.
   - Updating `skip_kitchen_ticket: true, print_label: false, preparation_station_id: nil` succeeds even when `preparation_stations` is OFF, writes `catalog.category.routing_changed`, and reflects in `ManagementMenuHandler`.

- [ ] **Step 2: Run failing tests to verify TDD red state**

Run: `cd apps/server && go test ./internal/catalog -run "TestStation|TestRetireStation|TestSetCategoryRouting"`
Expected: FAIL (undefined handlers/types).

- [ ] **Step 3: Add domain constants, error mapping, and DTOs**

1. In `apps/server/internal/catalog/domain.go`:
   - Add feature key constant `FeaturePreparationStations = "preparation_stations"`.
   - Add operations:
     ```go
     OpStationCreate        = "catalog.station.create"
     OpStationUpdate        = "catalog.station.update"
     OpStationRetire        = "catalog.station.retire"
     OpCategorySetRouting   = "catalog.category.set_routing"
     ```
   - Add audit event types:
     ```go
     EventStationCreated         = "catalog.station.created"
     EventStationUpdated         = "catalog.station.updated"
     EventStationRetired         = "catalog.station.retired"
     EventCategoryRoutingChanged = "catalog.category.routing_changed"
     ```
   - Add `ValidateStationName(raw string) (string, error)` (trimmed length 1..60 runes).
2. In `apps/server/internal/catalog/errors.go`:
   - Import `github.com/Mirai3103/open-pos/apps/server/internal/platform/features`.
   - Add `{Target: features.ErrFeatureDisabled, Spec: response.ErrorSpec{Status: http.StatusConflict, Code: "FEATURE_DISABLED"}}` to `httpErrors`.
3. In `apps/server/internal/audit/areas.go`:
   - Append `"catalog.station.created"`, `"catalog.station.updated"`, `"catalog.station.retired"`, `"catalog.category.routing_changed"` to `catalogEventTypes`.
   - Check if an audit event-types JSON snapshot test exists (`cd apps/server && go test ./internal/audit/...`); if it checks a checked-in web JSON file, update it via its generator/command.
4. In `apps/server/internal/catalog/dto.go`:
   - Add `StationResponse`, `StationsListResponse`, `CreateStationRequest`, `CreateStationCommand`, `UpdateStationRequest`, `UpdateStationCommand`, `RetireStationCommand`, `SetCategoryRoutingRequest`, `SetCategoryRoutingCommand`, `CategoryRoutingResponse` (with `IdempotencyKey()` methods).
   - Add `PreparationStationID *uuid.UUID`, `StationName *string`, `SkipKitchenTicket bool`, `PrintLabel bool` to `ManagementCategoryResponse`.

- [ ] **Step 4: Implement `stations.go`, `routing.go`, projections, HTTP handlers, and routes**

1. Create `apps/server/internal/catalog/stations.go`:
   - `ListStationsHandler`: uses `ExecuteRead` (no extra capability beyond authenticated staff), calls `ListActivePreparationStations` or `ListPreparationStations` based on `includeRetired`.
   - `CreateStationHandler`: validates name & `ValidateDisplayOrder`; inside `ExecuteMutation` checks `features.Enabled(ctx, q, FeaturePreparationStations)` (returning `features.ErrFeatureDisabled` if false), inserts station, returns `201`, `EventStationCreated`.
   - `UpdateStationHandler`: validates name & `ValidateDisplayOrder`; inside `ExecuteMutation` checks `features.Enabled`, locks station (`GetPreparationStationForUpdate`), rejects if retired (`ErrEntityRetired`), updates, emits `EventStationUpdated` with before/after.
   - `RetireStationHandler`: validates `validateRetirementInput(cmd.Reason, cmd.Note)`; inside `ExecuteMutation` checks `features.Enabled`, locks station, rejects if already retired, calls `RetirePreparationStation` + `ClearCategoryStationByStationID`, emits `EventStationRetired` with `cleared_category_ids`.
2. Create `apps/server/internal/catalog/routing.go`:
   - `SetCategoryRoutingHandler`: inside `ExecuteMutation` (`OpCategorySetRouting`, `CapAdministerStructure`), locks category (`GetMenuCategoryForUpdate`), rejects if retired. If `cmd.PreparationStationID != nil`, locks station (`GetPreparationStationForUpdate`) and rejects if not found (`ErrNotFound`) or retired (`ErrEntityRetired`). Calls `UpdateMenuCategoryRouting` and emits `EventCategoryRoutingChanged` with before/after values.
3. Update `apps/server/internal/catalog/projections.go` & `projection_management.go`:
   - Load stations into `catalogSnapshot.stations` (`ListPreparationStations`) and map active station names onto `ManagementCategoryResponse` (`PreparationStationID`, `StationName`, `SkipKitchenTicket`, `PrintLabel`).
4. Create `apps/server/internal/catalog/http_stations.go` with full Swaggo godoc annotations (`@Router /catalog/stations [get]`, `[post]`, `/catalog/stations/{station_id} [patch]`, `/catalog/stations/{station_id}/retirement [post]`).
5. Add `handleSetCategoryRouting` (`@Router /catalog/categories/{category_id}/routing [patch]`) to `apps/server/internal/catalog/http_categories.go`.
6. Wire all 5 handlers in `apps/server/internal/catalog/routes.go` (`Slices`, `NewSlices`, `RegisterRoutes`).

- [ ] **Step 5: Run tests to verify green**

Run: `cd apps/server && go test -v ./internal/catalog -run "TestStation|TestRetireStation|TestSetCategoryRouting"`
Run: `cd apps/server && go test ./internal/catalog/... ./internal/audit/...`
Expected: All PASS.

- [ ] **Step 6: Commit Task 2**

```bash
git add apps/server/internal/catalog/ apps/server/internal/audit/
git commit -m "feat(catalog): add preparation stations CRUD/retire and category print routing"
```

---

### Task 3: Backend Sales & Preparation — Immutable Snapshots & Queue Station Filter

**Files:**
- Modify: `apps/server/internal/sales/commit.go`
- Modify: `apps/server/internal/sales/submit.go`
- Modify: `apps/server/internal/sales/projection.go`
- Modify: `apps/server/internal/sales/dto.go`
- Create: `apps/server/internal/sales/print_routing_integration_test.go`
- Modify: `apps/server/internal/preparation/remake.go`
- Modify: `apps/server/internal/preparation/queue.go`
- Modify: `apps/server/internal/preparation/http.go`
- Modify: `apps/server/internal/preparation/dto.go`
- Modify: `apps/server/internal/preparation/queue_integration_test.go`

**Interfaces:**
- Consumes: updated `sqlc` queries from Task 1 and `preparation_stations` + category routing from Task 2.
- Produces:
  - `sales.PreparationUnitResponse`: adds `StationName *string`, `SkipKitchenTicket bool`, `PrintLabel bool` (`json:"station_name"`, `json:"skip_kitchen_ticket"`, `json:"print_label"`).
  - `preparation.QueueUnitResponse`: adds `StationName *string`, `SkipKitchenTicket bool`, `PrintLabel bool` (zero financial fields).
  - `GET /api/v1/preparation/queue?station=<name|__unassigned__>` optional query filter.

- [ ] **Step 1: Write failing integration tests in `sales` and `preparation`**

1. Create `apps/server/internal/sales/print_routing_integration_test.go`:
   - `TestCommitAndSubmitSnapshotStationAndPrintRouting`:
     - Seed 3 stations (*Quầy Cà phê*, *Quầy Nước ép*, *Bếp đồ ăn*) and 4 categories (including *Nước đóng chai* with `skip_kitchen_ticket=true, print_label=false`, and *Bánh mì* with `skip_kitchen_ticket=false, print_label=false`).
     - Start session, add items from each category, `Commit`, `Submit`.
     - Assert returned `ServiceSessionResponse.PreparationUnits` carry exact `StationName`, `SkipKitchenTicket`, `PrintLabel`.
     - Rename & retire *Quầy Cà phê* and flip `print_label` on *Cà phê* category, then re-read `LoadServiceSession`: assert previously submitted units **did not change** (immutability).
2. Add tests to `apps/server/internal/preparation/queue_integration_test.go`:
   - `TestRemakePreservesStationAndPrintFlags`: waste a unit with `station_name="Quầy Cà phê", skip_kitchen_ticket=false, print_label=true`, call `Remake`, assert replacement unit keeps identical snapshot fields.
   - `TestActiveQueueStationFilter`: submit units across 2 stations + 1 unassigned category; assert `Handle(ctx, actor, "")` returns all, `Handle(ctx, actor, "Quầy Cà phê")` returns only coffee units, and `Handle(ctx, actor, "__unassigned__")` returns only `station_name == nil` units.

- [ ] **Step 2: Run failing tests to verify TDD red state**

Run: `cd apps/server && go test ./internal/sales -run TestCommitAndSubmitSnapshotStationAndPrintRouting; go test ./internal/preparation -run "TestRemakePreservesStationAndPrintFlags|TestActiveQueueStationFilter"`
Expected: FAIL.

- [ ] **Step 3: Implement snapshots in `internal/sales`**

1. `apps/server/internal/sales/commit.go`: populate `StationName`, `SkipKitchenTicket`, `PrintLabel` on `InsertCommittedItemParams` from the resolved category + active station lookup.
2. `apps/server/internal/sales/submit.go`: copy `ci.StationName`, `ci.SkipKitchenTicket`, `ci.PrintLabel` onto `InsertPreparationUnitParams`.
3. `apps/server/internal/sales/dto.go` & `projection.go`: add `StationName *string`, `SkipKitchenTicket bool`, `PrintLabel bool` to `PreparationUnitResponse` and populate in `preparationUnitResponses`.

- [ ] **Step 4: Implement Remake preservation & station filter in `internal/preparation`**

1. `apps/server/internal/preparation/remake.go`: copy `sourceUnit.StationName`, `sourceUnit.SkipKitchenTicket`, `sourceUnit.PrintLabel` onto `InsertPreparationRemakeUnitParams`.
2. `apps/server/internal/preparation/dto.go`: add `StationName *string`, `SkipKitchenTicket bool`, `PrintLabel bool` to `QueueUnitResponse` and `UnitResponse` (keep zero financial fields).
3. `apps/server/internal/preparation/queue.go` & `http.go`:
   - Add `const StationFilterUnassigned = "__unassigned__"`.
   - Update `ActiveQueueHandler.Handle(ctx context.Context, actor Actor, stationFilter string) (QueueResponse, error)` (or add `HandleWithFilter` + keep default `""`) to filter `units` cleanly when `stationFilter != ""` (`__unassigned__` matches `unit.StationName == nil`, otherwise matches trimmed `unit.StationName`).
   - Update `handleGetQueue` in `http.go` to read `strings.TrimSpace(c.QueryParam("station"))` and add `@Param station query string false "Lọc theo tên quầy (hoặc __unassigned__)"` to Swaggo doc.

- [ ] **Step 5: Run tests to verify green**

Run: `cd apps/server && go test ./internal/sales/... ./internal/preparation/...`
Expected: All PASS.

- [ ] **Step 6: Commit Task 3**

```bash
git add apps/server/internal/sales/ apps/server/internal/preparation/
git commit -m "feat(sales,preparation): snapshot station and print routing flags and add KDS station filter"
```

---

### Task 4: OpenAPI Swagger & Frontend Orval Client Codegen

**Files:**
- Regenerate: `apps/server/docs/*` (Swagger), `apps/web/src/api/generated/*` (Orval)

**Interfaces:**
- Produces TypeScript API functions & models: `useGetCatalogStations`, `usePostCatalogStations`, `usePatchCatalogStationsStationId`, `usePostCatalogStationsStationIdRetirement`, `usePatchCatalogCategoriesCategoryIdRouting`, updated `CatalogManagementCategoryResponse`, `SalesPreparationUnitResponse`, `PreparationQueueUnitResponse`.

- [ ] **Step 1: Run full codegen**

Run: `task codegen`
Expected: `server:sqlc`, `server:swagger`, and `web:codegen` exit 0 with generated station/routing endpoints and models in `apps/web/src/api/generated/`.

- [ ] **Step 2: Verify Swagger tests and web TypeScript check**

Run: `cd apps/server && go test ./internal/preparation -run TestSwagger`
Run: `cd apps/web && bun run typecheck` (or `task web:lint`)
Expected: PASS with zero type errors.

- [ ] **Step 3: Commit Task 4**

```bash
git add apps/server/docs/ apps/web/src/api/generated/
git commit -m "chore(codegen): regenerate swagger and orval client for stations and print routing"
```

---

### Task 5: Frontend Printing Core (`lib/printing`) — Paper Sizes, `printBatch`, New Blocks & `BrowserPrintTransport`

**Files:**
- Modify: `apps/web/src/lib/printing/types.ts`
- Modify: `apps/web/src/lib/printing/service.ts`
- Modify: `apps/web/src/lib/printing/transports/browser-print.ts`
- Modify: `apps/web/src/lib/printing/print.css`
- Modify: `apps/web/src/lib/printing/printing.test.ts`

**Interfaces:**
- Produces in `apps/web/src/lib/printing/types.ts`:
  - `PrintPaperSize = "80mm" | "58mm" | "a4" | "label_50x30" | "label_40x30"`
  - `PrintDocumentKind = "report" | "handover" | "kitchen_ticket" | "cup_label"`
  - `PrintDocument` with optional `kind?: PrintDocumentKind`, `stationName?: string | null`, `cutAfter?: boolean`
  - `PrintTicketItemRow`, `PrintTicketItemsBlock` (`type: "ticket-items"`), `PrintCupLabelBlock` (`type: "cup-label"`)
  - `PrintBannerBlock` (`type: "banner"`, inverted high-contrast station/alert banner for kitchen tickets)
  - `PrintTransport.printBatch(docs: readonly PrintDocument[], options: PrintOptions): Promise<void>`
- Produces in `apps/web/src/lib/printing/service.ts`:
  - `PrintService.printBatch(docs: readonly PrintDocument[], paper?: PrintPaperSize): Promise<void>`

- [ ] **Step 1: Write failing tests in `apps/web/src/lib/printing/printing.test.ts`**

Add tests for:
1. `renderPrintBatchHTML` with 3 kitchen tickets (`80mm` and `58mm`) renders cut dividers (`open-pos-print-cut-divider`) between docs `0→1` and `1→2`, none after doc `2`, escapes untrusted `<script>` in `banner`, `ticket-items`, and `cup-label` blocks.
2. `BrowserPrintTransport.printBatch` sets `@page` rules accurately:
   - `"58mm"` → `@page { size: 58mm ...; margin: 3mm; }`
   - `"label_50x30"` → `@page { size: 50mm 30mm; margin: 0; }`
   - `"label_40x30"` → `@page { size: 40mm 30mm; margin: 0; }`
3. `BrowserPrintTransport.printBatch([])` is a clean no-op and does NOT invoke `window.print()`.
4. `printService.printBatch(docs, "label_50x30")` routes to active transport's `printBatch` and validates paper support.

- [ ] **Step 2: Run failing tests**

Run: `cd apps/web && bun run test src/lib/printing/printing.test.ts`
Expected: FAIL.

- [ ] **Step 3: Implement `types.ts`, `service.ts`, `browser-print.ts`, and `print.css`**

1. `apps/web/src/lib/printing/types.ts`:
   - Extend `PrintPaperSize`, add `PrintDocumentKind`, `PrintBannerBlock`, `PrintTicketItemRow`, `PrintTicketItemsBlock`, `PrintCupLabelBlock`, add optional `kind`, `stationName`, `cutAfter` to `PrintDocument`, add `printBatch` to `PrintTransport`.
2. `apps/web/src/lib/printing/service.ts`:
   - Implement `printBatch(docs, paper)` on `PrintService` (early return when `docs.length === 0`; default paper from `docs[0].defaultPaper`; validate against `transport.supportedPapers`).
3. `apps/web/src/lib/printing/transports/browser-print.ts`:
   - Extend `supportedPapers` to `["80mm", "58mm", "a4", "label_50x30", "label_40x30"]`.
   - Render `"banner"`, `"ticket-items"`, and `"cup-label"` in `renderBlockHTML` with strict `escapeHTML`.
   - Export `renderPrintBatchHTML(docs, paper)`: for thermal papers (`80mm`/`58mm`) emit cut divider `<div class="open-pos-print-cut-divider">✂ - - - - - - - - - -</div>` between consecutive docs and `data-batch-last="true"` on the final doc; for label papers emit each doc cleanly without extra divider elements (pure `break-after: page` except on final sticker).
   - Update `pageRuleForPaper` and thermal height measurement for `80mm` (`72mm` width, `4mm` margin) and `58mm` (`50mm` width, `3mm` margin); for `label_50x30` return `@page { size: 50mm 30mm; margin: 0; }`; for `label_40x30` return `@page { size: 40mm 30mm; margin: 0; }`.
   - Implement `printBatch` and have `print(doc, options)` delegate to `printBatch([doc], options)`.
4. `apps/web/src/lib/printing/print.css`:
   - Add `@media print` rules for `[data-paper="58mm"]`, `[data-paper="label_50x30"]` (`width: 50mm; height: 30mm; padding: 2mm; overflow: hidden; box-sizing: border-box;`), `[data-paper="label_40x30"]` (`width: 40mm; height: 30mm; padding: 1.5mm; overflow: hidden; box-sizing: border-box;`), `.open-pos-print-banner` (inverted black background `#111111`, white bold text), `.open-pos-print-ticket-items` (bold large item row, indented modifiers, bordered note), `.open-pos-print-cup-label` (flex column, header/body/footer, `-webkit-line-clamp: 2` on details), `.open-pos-print-cut-divider`, and `.open-pos-print-doc:not([data-batch-last="true"]) { break-after: page; page-break-after: always; }`.

- [ ] **Step 4: Run tests to verify green**

Run: `cd apps/web && bun run test src/lib/printing/`
Expected: All PASS.

- [ ] **Step 5: Commit Task 5**

```bash
git add apps/web/src/lib/printing/
git commit -m "feat(printing): add printBatch, thermal 58mm, cup label paper sizes and AST blocks"
```

---

### Task 6: Frontend Pure Document Builders — Kitchen Tickets & Cup Labels

**Files:**
- Create: `apps/web/src/lib/printing/builders/kitchen-ticket.ts`
- Create: `apps/web/src/lib/printing/builders/cup-label.ts`
- Create: `apps/web/src/lib/printing/builders/kitchen-ticket.test.ts`
- Create: `apps/web/src/lib/printing/builders/cup-label.test.ts`

**Interfaces:**
- Consumes: `PrintDocument`, `PrintBlock`, `formatDateTime`, `formatServiceModeLabel`, `formatVND` from `apps/web/src/lib/printing/`.
- Produces:
  - `PrintablePreparationUnit`: `{ id: string; itemName: string; sizeName?: string | null; modifiers: readonly string[]; preparationNote?: string | null; stationName?: string | null; skipKitchenTicket: boolean; printLabel: boolean; priority?: string; state?: string; unitPriceVnd?: number | null }`
  - `KitchenTicketContext = "NEW_ORDER" | "ADD_ON" | "REMAKE" | "CANCELLATION"`
  - `buildKitchenTicketDocuments(input: KitchenTicketBuildInput): PrintDocument[]`
  - `buildSampleKitchenTicketDocuments(splitByStation: boolean, paper: "80mm" | "58mm"): PrintDocument[]`
  - `buildCupLabelDocuments(input: CupLabelBuildInput): PrintDocument[]`
  - `buildSampleCupLabelDocuments(paper: "label_50x30" | "label_40x30", showPrice: boolean): PrintDocument[]`

- [ ] **Step 1: Write failing unit tests (`kitchen-ticket.test.ts` & `cup-label.test.ts`)**

1. `kitchen-ticket.test.ts`:
   - 4-item order (*Cà phê sữa*, *Nước cam*, *Bánh mì*, *Cà phê đen*) with `splitByStation: true` and `stationOrder: ["Quầy Cà phê", "Quầy Nước ép", "Bếp đồ ăn"]` → returns 3 `PrintDocument`s (`kind: "kitchen_ticket"`, `cutAfter: true`) in exact station order with `stationName` set, ticket counters `1/3`, `2/3`, `3/3`, and 2 coffee items in ticket 1.
   - Same order with `splitByStation: false` → returns 1 combined `PrintDocument` (`stationName: null`, no `1/1` counter).
   - Identical units (same item, size, modifiers regardless of order, note, priority) consolidate into `quantity: 2`; different note or modifier splits into 2 rows.
   - Units with `skipKitchenTicket: true` are excluded; returns `[]` if all units are skipped.
   - Unassigned units (`stationName: null`) group into `"Quầy chung"` sorted last.
   - Verifies headers for `NEW_ORDER`, `ADD_ON` (`GỌI THÊM`), `REMAKE` (`★ LÀM LẠI (ƯU TIÊN)`), `CANCELLATION` (`✕ HỦY MÓN` + reason), and `isReprint: true` (`[IN LẠI]`).
   - `stationFilter` option builds only the single selected station's ticket.
2. `cup-label.test.ts`:
   - 4-item order where 2 coffees + 1 juice have `printLabel: true` and 1 banh mi has `printLabel: false` → returns 3 `PrintDocument`s (`kind: "cup_label"`, `cutAfter: true`), numbered `1/3`, `2/3`, `3/3` (even if 2 coffees are identical — never consolidated).
   - Skips `CANCELLED` and `WASTED` units by default; returns `[]` if none eligible.
   - Shows formatted VND price only when `showPrice: true` AND `unitPriceVnd != null`; omits price when `unitPriceVnd == null` (KDS reprint case) or `showPrice: false`.
   - Includes `isRemake: true` badge on remake units.

- [ ] **Step 2: Run failing tests**

Run: `cd apps/web && bun run test src/lib/printing/builders/kitchen-ticket.test.ts src/lib/printing/builders/cup-label.test.ts`
Expected: FAIL.

- [ ] **Step 3: Implement `kitchen-ticket.ts` and `cup-label.ts`**

Write pure, side-effect-free builders implementing every rule verified in Step 1, plus `buildSampleKitchenTicketDocuments` and `buildSampleCupLabelDocuments` for the `/settings` test-print buttons.

- [ ] **Step 4: Run tests to verify green**

Run: `cd apps/web && bun run test src/lib/printing/`
Expected: All PASS.

- [ ] **Step 5: Commit Task 6**

```bash
git add apps/web/src/lib/printing/builders/
git commit -m "feat(printing): add pure kitchen ticket and cup label document builders"
```

---

### Task 7: Frontend Store Features & Per-Device Print Settings (`/manage/settings` & `/settings`)

**Files:**
- Modify: `apps/web/src/features/store-features/lib/store-features.ts`
- Modify: `apps/web/src/features/store-features/lib/store-features.test.ts`
- Modify: `apps/web/src/stores/use-preferences-store.ts`
- Modify: `apps/web/src/stores/use-preferences-store.test.ts`
- Modify: `apps/web/src/features/settings/components/settings-view.tsx`
- Modify: `apps/web/src/features/settings/components/settings-view.test.tsx`

**Interfaces:**
- Produces in `store-features.ts`:
  - `PREPARATION_STATIONS_FEATURE = "preparation_stations"`
  - `KITCHEN_TICKET_PRINTING_FEATURE = "kitchen_ticket_printing"`
  - `CUP_LABEL_PRINTING_FEATURE = "cup_label_printing"`
- Produces in `use-preferences-store.ts`:
  - `KitchenAutoPrintMode = "off" | "kitchen" | "label"`
  - `KitchenPaperSize = "80mm" | "58mm"`
  - `LabelPaperSize = "label_50x30" | "label_40x30"`
  - Store state & setters: `kitchenAutoPrint`, `kitchenPaper`, `labelPaper`, `labelShowPrice`, `setKitchenAutoPrint`, `setKitchenPaper`, `setLabelPaper`, `setLabelShowPrice`.

- [ ] **Step 1: Write failing tests**

1. `store-features.test.ts`: assert `STORE_FEATURES` contains `preparation_stations`, `kitchen_ticket_printing`, `cup_label_printing` with non-empty Vietnamese `label`, `hint`, `offWarning`.
2. `use-preferences-store.test.ts`: assert defaults (`kitchenAutoPrint: "off"`, `kitchenPaper: "80mm"`, `labelPaper: "label_50x30"`, `labelShowPrice: false`), setter persistence, and safe fallback on corrupt localStorage values.
3. `settings-view.test.tsx`: assert "In phiếu bếp & Tem" section is hidden when both printing Store Features are OFF, appears when either is ON, only renders options for enabled features, and clicking "In thử phiếu bếp" / "In thử tem" invokes `printService.printBatch`.

- [ ] **Step 2: Run failing tests**

Run: `cd apps/web && bun run test src/features/store-features/ src/stores/use-preferences-store.test.ts src/features/settings/components/settings-view.test.tsx`
Expected: FAIL.

- [ ] **Step 3: Implement Store Features, Preferences Store & SettingsView print section**

1. Add the 3 constants and `STORE_FEATURES` entries in `apps/web/src/features/store-features/lib/store-features.ts`.
2. Extend `PreferencesState` + `mergePreferences` validation in `apps/web/src/stores/use-preferences-store.ts`.
3. In `apps/web/src/features/settings/components/settings-view.tsx`:
   - Read `useFeatureEnabled(PREPARATION_STATIONS_FEATURE)`, `useFeatureEnabled(KITCHEN_TICKET_PRINTING_FEATURE)`, `useFeatureEnabled(CUP_LABEL_PRINTING_FEATURE)`.
   - Render `<Section icon={<Printer ... />} title="In phiếu bếp & Tem" scope="device">` when either printing feature is enabled, with:
     - Segmented control for `kitchenAutoPrint` (only showing enabled print modes)
     - Segmented control for `kitchenPaper` (`80mm` / `58mm`) when `kitchen_ticket_printing` is ON
     - Segmented control for `labelPaper` (`50×30mm` / `40×30mm`) + Switch for `labelShowPrice` when `cup_label_printing` is ON
     - Test-print buttons (`In thử phiếu bếp`, `In thử tem`) calling `printService.printBatch(buildSample...())`.

- [ ] **Step 4: Run tests to verify green**

Run: `cd apps/web && bun run test src/features/store-features/ src/stores/use-preferences-store.test.ts src/features/settings/`
Expected: All PASS.

- [ ] **Step 5: Commit Task 7**

```bash
git add apps/web/src/features/store-features/ apps/web/src/stores/use-preferences-store* apps/web/src/features/settings/
git commit -m "feat(web): add printing store features and per-device kitchen/label print settings"
```

---

### Task 8: Frontend Catalog Management — Station Manager Modal & Category Routing Controls (`/manage/menu`)

**Files:**
- Create: `apps/web/src/features/catalog/api/use-stations.ts`
- Create: `apps/web/src/features/catalog/components/station-manager-modal.tsx`
- Create: `apps/web/src/features/catalog/components/station-manager-modal.test.tsx`
- Modify: `apps/web/src/features/catalog/lib/catalog-model.ts`
- Modify: `apps/web/src/features/catalog/lib/forms.ts`
- Modify: `apps/web/src/features/catalog/lib/save-plan.ts`
- Modify: `apps/web/src/features/catalog/lib/save-plan.test.ts`
- Modify: `apps/web/src/features/catalog/api/use-catalog-mutations.ts` (or executor file running `save-plan` steps)
- Modify: Category form dialog & Menu Management view under `apps/web/src/features/catalog/components/`

**Interfaces:**
- Consumes: Orval hooks from Task 4 (`useGetCatalogStations`, `usePostCatalogStations`, `usePatchCatalogStationsStationId`, `usePostCatalogStationsStationIdRetirement`, `usePatchCatalogCategoriesCategoryIdRouting`) and Store Feature keys from Task 7.
- Produces:
  - `useActiveStations()` hook returning sorted active stations for catalog/POS/KDS.
  - `StationManagerModal` component for creating, renaming/reordering, and retiring stations.
  - `category.routing` command in `save-plan.ts` that preserves existing `preparationStationId` when `preparation_stations` is OFF.

- [ ] **Step 1: Write failing tests (`save-plan.test.ts` & `station-manager-modal.test.tsx`)**

1. `save-plan.test.ts`:
   - Creating a category with non-default routing (`preparationStationId`, `skipKitchenTicket: true`, `printLabel: false`) emits a `category.routing` step after `category.create` targeting `NEW_ID`.
   - Editing a category's routing emits `category.routing` only when one of the 3 fields changed; no-op save emits 0 routing steps.
   - Editing a category when `preparation_stations` is OFF preserves the existing `preparationStationId` (never silently sends `null`).
2. `station-manager-modal.test.tsx`:
   - Lists active stations, creates a new station, edits name/displayOrder, and opens retire confirmation warning how many categories are currently assigned to that station.

- [ ] **Step 2: Run failing tests**

Run: `cd apps/web && bun run test src/features/catalog/lib/save-plan.test.ts src/features/catalog/components/station-manager-modal.test.tsx`
Expected: FAIL.

- [ ] **Step 3: Implement Station hooks, Station Manager Modal & Category Routing form/save-plan**

1. `use-stations.ts`: wrap Orval `useGetCatalogStations` + mutation hooks invalidating `["/catalog/stations"]` and `["/catalog/menu/manage"]`.
2. `catalog-model.ts` & `forms.ts`: add `preparationStationId: string | null`, `stationName: string | null`, `skipKitchenTicket: boolean`, `printLabel: boolean` to `CatCategory` and `CategoryForm` (defaults: `null`, `false`, `true`).
3. `save-plan.ts` + command runner: add `{ type: "category.routing"; categoryId: string; preparationStationId: string | null; skipKitchenTicket: boolean; printLabel: boolean }` to `Command` and emit it in `planCategorySave`.
4. `station-manager-modal.tsx`: compact modal accessible via "Quầy pha chế" button on Menu Management toolbar (only rendered when `preparation_stations` is ON).
5. Category Form dialog: add "Chế biến & In ấn" section rendering only the fields whose corresponding Store Feature is ON, keeping hidden fields untouched in form state.

- [ ] **Step 4: Run tests to verify green**

Run: `cd apps/web && bun run test src/features/catalog/`
Expected: All PASS.

- [ ] **Step 5: Commit Task 8**

```bash
git add apps/web/src/features/catalog/
git commit -m "feat(catalog-ui): add preparation station manager and category print routing controls"
```

---

### Task 9: Frontend POS & KDS Operational Print Integration + KDS Station Filter (`BA-3`)

**Files:**
- Create: `apps/web/src/features/printing/use-operational-print.ts`
- Create: `apps/web/src/features/printing/use-operational-print.test.ts`
- Create: `apps/web/src/features/printing/components/print-action-menu.tsx`
- Modify: `apps/web/src/features/pos/` (submit flow in `use-checkout.ts`, `use-dine-in.ts`, post-submit banner/toast & active session/pending order reprint + cancel print)
- Modify: `apps/web/src/features/kds/lib/board.ts`
- Modify: `apps/web/src/features/kds/lib/board.test.ts`
- Modify: `apps/web/src/features/kds/components/kds-view.tsx`
- Modify: `apps/web/src/features/kds/components/kds-view.test.tsx`
- Modify: KDS ticket card component under `apps/web/src/features/kds/components/`

**Interfaces:**
- Consumes: `printService` (Task 5), `buildKitchenTicketDocuments`, `buildCupLabelDocuments` (Task 6), Store Features & `usePreferencesStore` (Task 7), `useActiveStations` (Task 8).
- Produces:
  - `useOperationalPrint()` returning:
    - `canPrintKitchen: boolean`, `canPrintLabels: boolean`, `splitByStation: boolean`
    - `autoPrintAfterSubmit(session, submittedOrderId, actorName)` — fire-and-forget safe wrapper respecting `kitchenAutoPrint`
    - `printOrderKitchenTickets(session, orderId, opts?: { isReprint?: boolean; stationFilter?: string | null; actorName?: string })`
    - `printOrderCupLabels(session, orderId)` (resolves `unitPriceVnd` from `session.checks[].charge_allocations`)
    - `printCancellationTicket(input)`
    - `printKdsTicket(ticket, opts?)`, `printKdsLabels(ticket)`, `printSingleKdsLabel(ticket, unit)`
    - `printRemakeDocuments(unit, meta)`
  - `distinctStations(units)` and `buildBoard(units, categoryFilter, stationFilter)` in `apps/web/src/features/kds/lib/board.ts`.

- [ ] **Step 1: Write failing tests**

1. `use-operational-print.test.ts`:
   - `autoPrintAfterSubmit` calls `printService.printBatch` with kitchen tickets when `kitchenAutoPrint === "kitchen"` and `kitchen_ticket_printing` is ON; labels when `"label"` and `cup_label_printing` is ON; does nothing when `"off"` or feature OFF.
   - Distinguishes `NEW_ORDER` (`session.orders.length === 1`) vs `ADD_ON` (`session.orders.length > 1`) and includes ONLY units of `submittedOrderId`.
   - Resolves `unitPriceVnd` from `session.checks[].charge_allocations` via `order.items[].committed_item_id`.
   - Catches `printBatch` errors gracefully without throwing (never breaks Submit/Remake/Cancel).
2. `board.test.ts`:
   - `distinctStations` returns sorted unique stations + `"__unassigned__"` sentinel when unassigned units exist.
   - `buildBoard(units, categoryFilter, stationFilter)` filters accurately by station, `"__unassigned__"`, and combined station + category.
3. `kds-view.test.tsx`:
   - Renders Station filter bar when `preparation_stations` is ON and hides it when OFF.
   - Renders "In phiếu", "In tem", and per-unit "In 1 tem" buttons only when corresponding Store Features are ON, invoking `printService.printBatch`.

- [ ] **Step 2: Run failing tests**

Run: `cd apps/web && bun run test src/features/printing/ src/features/kds/`
Expected: FAIL.

- [ ] **Step 3: Implement `use-operational-print.ts`, `print-action-menu.tsx`, POS & KDS integrations**

1. Create `apps/web/src/features/printing/use-operational-print.ts` and `print-action-menu.tsx` (compact split button / popover offering "In tất cả quầy" + per-station items when `splitByStation` is ON and an order spans > 1 station).
2. **POS integration**:
   - After takeaway checkout submit & dine-in "Gửi bếp" succeed, identify newly created `Order` (last order in returned `ServiceSessionResponse`), call `autoPrintAfterSubmit(...)` (non-blocking), and surface quick print buttons ("In phiếu bếp" / "In tem (N)") in the post-submit confirmation banner/toast.
   - In active dine-in orders list & pending takeaway orders drawer, show "In lại phiếu bếp" (`isReprint: true`, with per-station picker when split) and "In lại tem" per `Order`.
   - After unit `Cancellation` succeeds, offer 1-tap "In phiếu hủy bếp" (and auto-print when `kitchenAutoPrint === "kitchen"`).
3. **KDS integration**:
   - Update `board.ts` (`BoardUnit.stationName`, `BoardUnit.skipKitchenTicket`, `BoardUnit.printLabel`, `distinctStations`, `buildBoard` with `stationFilter`).
   - Add `StationFilterBar` to `KdsView` (visible when `preparation_stations` is ON).
   - Add card-level "In phiếu" (`[IN LẠI]`), "In tem", and unit-level "In 1 tem" buttons (price omitted per ADR-024).
   - After `Remake` succeeds, auto-print `REMAKE` ticket when `kitchenAutoPrint === "kitchen"` and show quick toast buttons "In phiếu làm lại" / "In tem làm lại".

- [ ] **Step 4: Run tests to verify green**

Run: `cd apps/web && bun run test src/features/printing/ src/features/kds/ src/features/pos/`
Expected: All PASS.

- [ ] **Step 5: Commit Task 9**

```bash
git add apps/web/src/features/printing/ apps/web/src/features/pos/ apps/web/src/features/kds/
git commit -m "feat(pos,kds): wire split kitchen ticket and cup label printing and KDS station filter"
```

---

### Task 10: ADR-090, Backlog/Roadmap Updates & Full Verification (`task check`)

**Files:**
- Modify: `spec/decisions.md`
- Modify: `docs/backlog/backend-alignment.md`
- Modify: `ROADMAP.md`

- [ ] **Step 1: Append `ADR-090` to `spec/decisions.md`**

Document:
- Preparation Stations (`BA-3`) owned by `internal/catalog` (`preparation_stations` + category routing columns), gated by 3 independent Store Features (`preparation_stations`, `kitchen_ticket_printing`, `cup_label_printing`).
- Immutable operational snapshots (`station_name`, `skip_kitchen_ticket`, `print_label`) copied at `Commit` → `Submit` → `Remake` with zero financial fields in `preparation_units` (`ADR-024`).
- `PrintTransport.printBatch` + JSON-serializable `PrintDocument` routing metadata (`kind`, `stationName`, `cutAfter`) and `58mm`/`label_50x30`/`label_40x30` paper sizes (`ADR-088` extension), keeping `BrowserPrintTransport` (`window.print()`) cleanly decoupled from future Wails/Android/ESC-POS transports.

- [ ] **Step 2: Update `docs/backlog/backend-alignment.md` and `ROADMAP.md`**

- Mark `BA-3` as delivered in `docs/backlog/backend-alignment.md` (linking the design spec).
- Update `ROADMAP.md` delivered summary to record Preparation Stations (`BA-3`), Kitchen Ticket Printing, Cup Label Printing, and `ADR-090`.

- [ ] **Step 3: Run full repository verification**

Run: `task check`
Expected: `server:check` (Go vet, lint, unit & integration tests), `web:lint`, `web:test`, `guest:lint`, `guest:test`, `bun test scripts/`, and `brand:check` ALL PASS with zero errors.

- [ ] **Step 4: Commit Task 10**

```bash
git add spec/decisions.md docs/backlog/backend-alignment.md ROADMAP.md
git commit -m "docs: record ADR-090 and mark BA-3 preparation stations and operational printing delivered"
```
