# Guest QR Table Ordering Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build the end-to-end Guest QR Table Ordering feature — backend vertical slice `internal/guestorder`, standalone mobile-first Zen Specialty guest web app `apps/guest` embedded at `/guest/*`, and POS staff confirmation inbox + table QR print/rotate UI in `apps/web`.

**Architecture:** `apps/server/internal/guestorder` stores unconfirmed `GuestOrderRequest` rounds and `GuestBillRequest` signals outside Core Sales, gated by Store Feature `guest_qr_order`. Staff confirmation bridges atomically into `internal/sales` via a narrow `RoundAcceptor` interface wired in `cmd/api/main.go` (preserving slice isolation), while `hooks.Bus` notifies `guestorder` when a session closes. `apps/guest` builds to a tiny standalone SPA embedded in `internal/guestui` at `/guest/*` so guest Wi-Fi / reverse proxies can expose only `/guest/*`, `/api/v1/guest/*`, and `/media/*`.

**Tech Stack:** Go 1.25+, Echo v4, PostgreSQL 16 + sqlc + embedded SQL migrations, React 19, Vite 8, Tailwind CSS v4, `@fontsource/playfair-display`, `@fontsource/be-vietnam-pro`, `lucide-react`, `qrcode.react`, Bun (`bun test`), Orval, Taskfile.

**Spec:** [`docs/superpowers/specs/2026-12-13-guest-qr-table-ordering-design.md`](../specs/2026-12-13-guest-qr-table-ordering-design.md)

## Global Constraints

- Money is whole VND stored as `BIGINT`; never use floating-point currency math.
- Every staff mutation carries `request_id`, is idempotent, reloads current authority inside its transaction, and writes its `Audit Event` in the same transaction (ADR-048).
- Vertical slices never import each other's Go packages; cross-slice calls go through narrow interfaces wired in `apps/server/cmd/api/main.go` or `internal/platform/hooks`.
- Public guest routes live strictly under `/api/v1/guest/t/:token/*` and `/guest/*`; never expose staff identities, PINs, costing, audit logs, or closed `Service Session`s.
- Guest UI strictly follows **Concept 2 — Zen Specialty** (`.stitch/designs/zen-specialty/`): `#FAF8F5` alabaster surface, `#FFFFFF` ceramic surface, `#F1EDE7` recessed stone, `#261710` espresso ink (no `#000000`), `#7A685B` muted taupe, `#E7DFD5` hairline dividers, `#6B3A1E` / `#4A2310` roast brown primary, self-hosted `Playfair Display` + `Be Vietnam Pro` (zero external CDN calls, works offline over LAN).
- VietQR is generated client-side offline via EMVCo CRC-16 + `qrcode.react` (ADR-069) and always states that staff will confirm receipt.
- `apps/guest` must NOT be embedded into `apps/desktop` (Wails).
- Every task follows TDD (write failing test → verify fail → minimal implementation → verify pass → commit).

---

## File Map

| Area | Files Created / Modified | Responsibility |
| :--- | :--- | :--- |
| DB & sqlc | `apps/server/internal/platform/database/migrations/000027_create_guest_order_slice.sql`, `apps/server/sql/queries/guestorder.sql` | Tables `table_qr_tokens`, `guest_order_requests`, `guest_order_request_items`, `guest_bill_requests`; seed `store_features('guest_qr_order', false)`; backfill tokens; sqlc CRUD |
| Hooks & Sales Bridge | `apps/server/internal/platform/hooks/hooks.go`, `apps/server/internal/sales/closure.go`, `apps/server/internal/sales/guest_round.go` | `ServiceSessionClosed` hook; transactional `AcceptGuestOrderRound` (start/append dine-in session, validate catalog, commit, submit KDS, publish inventory hooks) |
| Guest Order Slice | `apps/server/internal/guestorder/{domain,runner,guest_reads,guest_writes,staff_inbox,staff_actions,qr_admin,hooks,routes}.go` | Token gen, rate limiter, public guest APIs, staff confirm/reject/acknowledge/QR rotate APIs, Swagger annotations, audit events |
| Guest SPA Embed | `apps/server/internal/guestui/{embed,handler,handler_test}.go`, `apps/server/internal/webui/handler.go`, `apps/server/cmd/api/main.go` | Serve embedded `apps/guest/dist` under `/guest/*`; exclude `/guest` from `webui`; wire slice & hook bus |
| Build & Tooling | `scripts/copy-web-dist.ts`, `scripts/copy-web-dist.test.ts`, `Taskfile.yml`, `package.json`, `.gitignore`, `spec/decisions.md` | Add `guest` target, workspace, tasks, gitignore, ADR-074 & ADR-075 |
| Guest SPA | `apps/guest/{package.json,vite.config.ts,tsconfig.json,index.html,Taskfile.yml}`, `apps/guest/src/{main.tsx,index.css,App.tsx}`, `apps/guest/src/lib/{api,pricing,cart-store,vietqr,format}.ts`, `apps/guest/src/components/{guest-header,menu-view,item-customizer-sheet,cart-view,table-orders-view,vietqr-card,state-screen}.tsx` | Complete Zen Specialty mobile guest ordering app |
| POS Integration | `apps/web/src/features/store-features/lib/store-features.ts`, `apps/web/src/features/guest-orders/*`, `apps/web/src/components/layout/pos-header.tsx`, `apps/web/src/features/tables/components/{table-card,tables-view,table-qr-dialog,batch-qr-print-dialog}.tsx` | Store feature toggle, inbox polling + chime + drawer, floor card badges, single & batch QR print/PNG/rotate dialogs |

---

### Task 1: Database Migration, `guest_qr_order` Feature Seed, and sqlc Queries

**Files:**
- Create: `apps/server/internal/platform/database/migrations/000027_create_guest_order_slice.sql`
- Create: `apps/server/sql/queries/guestorder.sql`
- Test: `apps/server/internal/guestorder/schema_integration_test.go`

**Interfaces:**
- Produces: SQL schema (`table_qr_tokens`, `guest_order_requests`, `guest_order_request_items`, `guest_bill_requests`), seeded Store Feature key `guest_qr_order`, and generated sqlc methods in `apps/server/internal/platform/database/sqlc/guestorder.sql.go`.

- [ ] **Step 1: Write migration `000027_create_guest_order_slice.sql`**

Create `apps/server/internal/platform/database/migrations/000027_create_guest_order_slice.sql`:

```sql
-- +goose Up

INSERT INTO store_features (key, enabled)
VALUES ('guest_qr_order', FALSE)
ON CONFLICT (key) DO NOTHING;

CREATE TABLE table_qr_tokens (
    table_id UUID PRIMARY KEY REFERENCES tables(id) ON DELETE CASCADE,
    token TEXT NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    rotated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    rotated_by_staff_id UUID NULL REFERENCES staff_identities(id)
);

-- Backfill opaque 16-char tokens for any pre-existing tables.
INSERT INTO table_qr_tokens (table_id, token)
SELECT id, substr(md5(id::text || random()::text || clock_timestamp()::text), 1, 16)
FROM tables
ON CONFLICT (table_id) DO NOTHING;

CREATE TABLE guest_order_requests (
    id UUID PRIMARY KEY,
    table_id UUID NOT NULL REFERENCES tables(id),
    client_request_id TEXT NOT NULL,
    state TEXT NOT NULL CHECK (state IN ('PENDING', 'CONFIRMED', 'REJECTED')),
    estimated_total_vnd BIGINT NOT NULL CHECK (estimated_total_vnd >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    resolved_at TIMESTAMPTZ NULL,
    resolved_by_staff_id UUID NULL REFERENCES staff_identities(id),
    rejection_reason_code TEXT NULL CHECK (
        rejection_reason_code IS NULL OR
        rejection_reason_code IN ('GUEST_CHANGED_MIND', 'ITEM_UNAVAILABLE', 'WRONG_TABLE', 'OTHER')
    ),
    rejection_note TEXT NULL,
    service_session_id UUID NULL REFERENCES service_sessions(id),
    order_id UUID NULL REFERENCES orders(id),
    CONSTRAINT uq_guest_order_table_client_req UNIQUE (table_id, client_request_id)
);

CREATE INDEX idx_guest_order_requests_table_state
    ON guest_order_requests (table_id, state, created_at);

CREATE INDEX idx_guest_order_requests_pending
    ON guest_order_requests (created_at)
    WHERE state = 'PENDING';

CREATE TABLE guest_order_request_items (
    id UUID PRIMARY KEY,
    guest_order_request_id UUID NOT NULL REFERENCES guest_order_requests(id) ON DELETE CASCADE,
    position INT NOT NULL,
    menu_item_id UUID NOT NULL,
    item_name_snapshot TEXT NOT NULL,
    size_id UUID NULL,
    size_name_snapshot TEXT NULL,
    modifier_option_ids UUID[] NOT NULL DEFAULT '{}',
    modifier_summary_snapshot JSONB NOT NULL DEFAULT '[]'::jsonb,
    quantity INT NOT NULL CHECK (quantity BETWEEN 1 AND 20),
    unit_price_vnd BIGINT NOT NULL CHECK (unit_price_vnd > 0),
    line_total_vnd BIGINT NOT NULL CHECK (line_total_vnd > 0),
    preparation_note TEXT NOT NULL DEFAULT ''
);

CREATE INDEX idx_guest_order_request_items_req
    ON guest_order_request_items (guest_order_request_id, position);

CREATE TABLE guest_bill_requests (
    id UUID PRIMARY KEY,
    table_id UUID NOT NULL REFERENCES tables(id),
    state TEXT NOT NULL CHECK (state IN ('OPEN', 'ACKNOWLEDGED')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    acknowledged_at TIMESTAMPTZ NULL,
    acknowledged_by_staff_id UUID NULL REFERENCES staff_identities(id)
);

CREATE UNIQUE INDEX uq_guest_bill_requests_open_table
    ON guest_bill_requests (table_id)
    WHERE state = 'OPEN';

-- +goose Down
DROP TABLE IF EXISTS guest_bill_requests;
DROP TABLE IF EXISTS guest_order_request_items;
DROP TABLE IF EXISTS guest_order_requests;
DROP TABLE IF EXISTS table_qr_tokens;
DELETE FROM store_features WHERE key = 'guest_qr_order';
```

- [ ] **Step 2: Write `apps/server/sql/queries/guestorder.sql`**

Create `apps/server/sql/queries/guestorder.sql` with all queries needed by Tasks 3 and 4:

```sql
-- name: GetTableByQRToken :one
SELECT t.id, t.name, t.available, q.token, q.rotated_at
FROM table_qr_tokens q
JOIN tables t ON t.id = q.table_id
WHERE q.token = $1;

-- name: GetTableQRToken :one
SELECT t.id AS table_id, t.name AS table_name, t.available, q.token, q.rotated_at
FROM tables t
LEFT JOIN table_qr_tokens q ON q.table_id = t.id
WHERE t.id = $1;

-- name: ListAllTableQRTokens :many
SELECT t.id AS table_id, t.name AS table_name, t.available, q.token, q.rotated_at
FROM tables t
LEFT JOIN table_qr_tokens q ON q.table_id = t.id
ORDER BY t.name ASC;

-- name: UpsertTableQRToken :one
INSERT INTO table_qr_tokens (table_id, token, rotated_at, rotated_by_staff_id)
VALUES ($1, $2, now(), $3)
ON CONFLICT (table_id) DO UPDATE
SET token = EXCLUDED.token,
    rotated_at = now(),
    rotated_by_staff_id = EXCLUDED.rotated_by_staff_id
RETURNING table_id, token, created_at, rotated_at, rotated_by_staff_id;

-- name: EnsureTableQRToken :one
INSERT INTO table_qr_tokens (table_id, token)
VALUES ($1, $2)
ON CONFLICT (table_id) DO NOTHING
RETURNING table_id, token, created_at, rotated_at;

-- name: CountPendingGuestOrderRequestsForTable :one
SELECT count(*)::bigint
FROM guest_order_requests
WHERE table_id = $1 AND state = 'PENDING';

-- name: GetGuestOrderRequestByClientRequestID :one
SELECT *
FROM guest_order_requests
WHERE table_id = $1 AND client_request_id = $2;

-- name: GetGuestOrderRequestForUpdate :one
SELECT *
FROM guest_order_requests
WHERE id = $1
FOR UPDATE;

-- name: InsertGuestOrderRequest :one
INSERT INTO guest_order_requests (
    id, table_id, client_request_id, state, estimated_total_vnd
)
VALUES ($1, $2, $3, 'PENDING', $4)
RETURNING *;

-- name: InsertGuestOrderRequestItem :one
INSERT INTO guest_order_request_items (
    id, guest_order_request_id, position, menu_item_id, item_name_snapshot,
    size_id, size_name_snapshot, modifier_option_ids, modifier_summary_snapshot,
    quantity, unit_price_vnd, line_total_vnd, preparation_note
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
RETURNING *;

-- name: ListGuestOrderRequestItems :many
SELECT *
FROM guest_order_request_items
WHERE guest_order_request_id = $1
ORDER BY position ASC;

-- name: ListGuestOrderRequestItemsByRequestIDs :many
SELECT *
FROM guest_order_request_items
WHERE guest_order_request_id = ANY($1::uuid[])
ORDER BY guest_order_request_id, position ASC;

-- name: ListPendingGuestOrderRequestsForTable :many
SELECT *
FROM guest_order_requests
WHERE table_id = $1 AND state = 'PENDING'
ORDER BY created_at ASC;

-- name: ListRecentRejectedGuestOrderRequestsForTable :many
SELECT *
FROM guest_order_requests
WHERE table_id = $1
  AND state = 'REJECTED'
  AND resolved_at >= $2
ORDER BY resolved_at DESC
LIMIT 10;

-- name: ListAllPendingGuestOrderRequests :many
SELECT r.*, t.name AS table_name
FROM guest_order_requests r
JOIN tables t ON t.id = r.table_id
WHERE r.state = 'PENDING'
ORDER BY r.created_at ASC;

-- name: MarkGuestOrderRequestConfirmed :one
UPDATE guest_order_requests
SET state = 'CONFIRMED',
    resolved_at = now(),
    resolved_by_staff_id = $2,
    service_session_id = $3,
    order_id = $4
WHERE id = $1
RETURNING *;

-- name: MarkGuestOrderRequestRejected :one
UPDATE guest_order_requests
SET state = 'REJECTED',
    resolved_at = now(),
    resolved_by_staff_id = $2,
    rejection_reason_code = $3,
    rejection_note = $4
WHERE id = $1
RETURNING *;

-- name: GetOpenGuestBillRequestForTable :one
SELECT *
FROM guest_bill_requests
WHERE table_id = $1 AND state = 'OPEN';

-- name: InsertOpenGuestBillRequest :one
INSERT INTO guest_bill_requests (id, table_id, state)
VALUES ($1, $2, 'OPEN')
ON CONFLICT (table_id) WHERE state = 'OPEN' DO NOTHING
RETURNING *;

-- name: ListAllOpenGuestBillRequests :many
SELECT b.*, t.name AS table_name
FROM guest_bill_requests b
JOIN tables t ON t.id = b.table_id
WHERE b.state = 'OPEN'
ORDER BY b.created_at ASC;

-- name: GetGuestBillRequestForUpdate :one
SELECT *
FROM guest_bill_requests
WHERE id = $1
FOR UPDATE;

-- name: AcknowledgeGuestBillRequest :one
UPDATE guest_bill_requests
SET state = 'ACKNOWLEDGED',
    acknowledged_at = now(),
    acknowledged_by_staff_id = $2
WHERE id = $1
RETURNING *;

-- name: AcknowledgeOpenBillRequestsForTable :exec
UPDATE guest_bill_requests
SET state = 'ACKNOWLEDGED',
    acknowledged_at = now(),
    acknowledged_by_staff_id = NULL
WHERE table_id = $1 AND state = 'OPEN';

-- name: ListOpenServiceSessionIDsForTable :many
SELECT s.id, s.service_number, s.created_at
FROM service_sessions s
JOIN service_session_tables sst ON sst.service_session_id = s.id
WHERE sst.table_id = $1
  AND sst.unassigned_at IS NULL
  AND s.state = 'OPEN'
ORDER BY s.created_at ASC;

-- name: HasOpenSalesShift :one
SELECT EXISTS (
    SELECT 1 FROM sales_shifts WHERE state = 'OPEN'
)::boolean;
```

- [ ] **Step 3: Regenerate sqlc and verify migration compiles**

Run: `task server:sqlc`
Expected: `apps/server/internal/platform/database/sqlc/guestorder.sql.go` generated with zero errors.

- [ ] **Step 4: Write schema integration test `apps/server/internal/guestorder/schema_integration_test.go`**

```go
package guestorder_test

import (
	"context"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/features"
	"github.com/Mirai3103/open-pos/apps/server/internal/testdb"
	"github.com/stretchr/testify/require"
)

func TestMain(m *testing.M) {
	testdb.Run(m)
}

func TestGuestOrderMigrationSeedsFeatureAndConstraints(t *testing.T) {
	db := testdb.Open(t)
	q := sqlc.New(db)
	ctx := context.Background()

	on, err := features.Enabled(ctx, q, "guest_qr_order")
	require.NoError(t, err)
	require.False(t, on, "guest_qr_order must default to disabled")

	var tableCount int
	err = db.QueryRowContext(ctx, `
		SELECT count(*) FROM information_schema.tables
		WHERE table_schema = 'public'
		  AND table_name IN ('table_qr_tokens', 'guest_order_requests', 'guest_order_request_items', 'guest_bill_requests')
	`).Scan(&tableCount)
	require.NoError(t, err)
	require.Equal(t, 4, tableCount)
}
```

- [ ] **Step 5: Run schema integration test**

Run: `cd apps/server; go test ./internal/guestorder/... -v`
Expected: PASS.

- [ ] **Step 6: Commit Task 1**

```bash
git add apps/server/internal/platform/database/migrations/000027_create_guest_order_slice.sql apps/server/sql/queries/guestorder.sql apps/server/internal/platform/database/sqlc/ apps/server/internal/guestorder/schema_integration_test.go
git commit -m "feat(guestorder): add database schema, feature seed, and sqlc queries"
```

---

### Task 2: `hooks.Bus` Session-Closed Event & `sales.AcceptGuestOrderRound` Transactional Bridge

**Files:**
- Modify: `apps/server/internal/platform/hooks/hooks.go`
- Modify: `apps/server/internal/sales/closure.go`
- Create: `apps/server/internal/sales/guest_round.go`
- Test: `apps/server/internal/sales/guest_round_integration_test.go`

**Interfaces:**
- Produces in `hooks`:
  ```go
  type ServiceSessionClosed struct {
      ServiceSessionID uuid.UUID
      TableIDs         []uuid.UUID
  }
  type SessionClosedHandler func(context.Context, *sqlc.Queries, ServiceSessionClosed) error
  func (b *Bus) OnServiceSessionClosed(fn SessionClosedHandler)
  func (b *Bus) PublishServiceSessionClosed(ctx context.Context, q *sqlc.Queries, ev ServiceSessionClosed) error
  ```
- Produces in `sales`:
  ```go
  type GuestRoundItemInput struct {
      MenuItemID        uuid.UUID
      SizeID            *uuid.UUID
      ModifierOptionIDs []uuid.UUID
      Quantity          int
      PreparationNote   string
  }
  type AcceptGuestRoundInput struct {
      TableID                uuid.UUID
      TargetServiceSessionID *uuid.UUID
      CreateNewSession       bool
      Items                  []GuestRoundItemInput
  }
  type AcceptGuestRoundResult struct {
      ServiceSessionID uuid.UUID
      OrderID          uuid.UUID
      CheckID          uuid.UUID
      CreatedSession   bool
  }
  var ErrAmbiguousTableSession = errors.New("table has multiple open service sessions")
  func (s *Slices) AcceptGuestOrderRound(ctx context.Context, q *sqlc.Queries, actor Actor, in AcceptGuestRoundInput) (AcceptGuestRoundResult, error)
  ```

- [ ] **Step 1: Write failing test `apps/server/internal/sales/guest_round_integration_test.go`**

Test 4 scenarios inside real PostgreSQL transactions:
1. Empty table → creates dine-in `ServiceSession`, commits items into its `Check`, submits `Order` + `Preparation Units` (KDS).
2. Table with 1 active `ServiceSession` → appends a second `Order` round into the SAME `ServiceSession` and `Check`.
3. Table with 2 active `ServiceSession`s and no `TargetServiceSessionID` → returns `sales.ErrAmbiguousTableSession`; passing `TargetServiceSessionID` succeeds.
4. Closing the last active `ServiceSession` on a table publishes `hooks.ServiceSessionClosed` with `TableIDs` containing that table.

- [ ] **Step 2: Run test to verify it fails**

Run: `cd apps/server; go test ./internal/sales -run TestAcceptGuestOrderRound -v`
Expected: FAIL (undefined `AcceptGuestOrderRound`, `OnServiceSessionClosed`).

- [ ] **Step 3: Add `ServiceSessionClosed` to `apps/server/internal/platform/hooks/hooks.go` and publish in `apps/server/internal/sales/closure.go`**

In `hooks.go`, add `ServiceSessionClosed`, `SessionClosedHandler`, `sessionClosed []SessionClosedHandler` field on `Bus`, `OnServiceSessionClosed`, and `PublishServiceSessionClosed`.
In `sales/closure.go` inside the session-close transaction (after persisting `CLOSED`), collect the session's active `TableIDs` and call `h.runner.Hooks().PublishServiceSessionClosed(ctx, mc.Queries, ...)`.

- [ ] **Step 4: Implement `apps/server/internal/sales/guest_round.go`**

Implement `(s *Slices) AcceptGuestOrderRound(ctx, q, actor, in)`:
1. Verify open `Sales Shift` via `lockOpenSalesShiftForStart(ctx, q)`.
2. Query active `OPEN` sessions for `in.TableID` (`q.ListOpenServiceSessionIDsForTable(ctx, in.TableID)`).
3. Select/create target session:
   - If `len(openSessions) == 0` or `in.CreateNewSession`: verify table is `available`, allocate service number, insert dine-in session + assign `in.TableID` (reusing the exact same helpers as `StartDineInSessionHandler`).
   - Else if `in.TargetServiceSessionID != nil`: verify it belongs to `openSessions` (else `ErrSessionNotFound`).
   - Else if `len(openSessions) == 1`: use `openSessions[0].ID`.
   - Else: return `ErrAmbiguousTableSession`.
4. Ensure session has an editable `Order Draft` (start a fresh draft if none exists — reusing `startNewDraft` helper), add each `GuestRoundItemInput` through the exact same live-catalog pricing & modifier-rule validation used by `AddDraftItemHandler`, commit the draft into the session's open `Check`, and submit the newly committed items into an `Order` + `Preparation Units` (publishing `PreparationUnitsCreated` on `s.Runner.Hooks()` so `inventory` Consumption Records fire automatically!).
5. Return `AcceptGuestRoundResult`.

- [ ] **Step 5: Run sales integration tests**

Run: `cd apps/server; go test ./internal/sales/... -v`
Expected: PASS (both new tests and all existing sales tests).

- [ ] **Step 6: Commit Task 2**

```bash
git add apps/server/internal/platform/hooks/hooks.go apps/server/internal/sales/closure.go apps/server/internal/sales/guest_round.go apps/server/internal/sales/guest_round_integration_test.go
git commit -m "feat(sales): add AcceptGuestOrderRound transactional bridge and session-closed hook"
```

---

### Task 3: `internal/guestorder` Domain Logic, Rate Limiter, Public Guest Read/Write Endpoints & Hook Subscriber

**Files:**
- Create: `apps/server/internal/guestorder/domain.go`
- Create: `apps/server/internal/guestorder/domain_test.go`
- Create: `apps/server/internal/guestorder/runner.go`
- Create: `apps/server/internal/guestorder/hooks.go`
- Create: `apps/server/internal/guestorder/dto.go`
- Create: `apps/server/internal/guestorder/guest_reads.go`
- Create: `apps/server/internal/guestorder/guest_writes.go`
- Test: `apps/server/internal/guestorder/guest_integration_test.go`

**Interfaces:**
- Consumes: `sqlc.Queries`, `features.Enabled`, `hooks.Bus`.
- Produces:
  - `FeatureKey = "guest_qr_order"`
  - `GenerateToken() (string, error)` (16-char base62 via `crypto/rand`)
  - `NewWriteRateLimiter(limit int, window time.Duration) *WriteRateLimiter`
  - `Subscribe(bus *hooks.Bus)`
  - `GetGuestMenu(ctx, token)` → `GuestMenuResponse`
  - `GetGuestTableStatus(ctx, token)` → `GuestTableStatusResponse`
  - `SubmitGuestOrder(ctx, token, SubmitGuestOrderInput)` → `(int, GuestOrderRequestResponse, error)`
  - `RequestGuestBill(ctx, token)` → `(GuestBillRequestResponse, error)`

- [ ] **Step 1: Write failing unit tests `apps/server/internal/guestorder/domain_test.go`**

Test:
- `GenerateToken()` produces 16 base62 chars (`[0-9A-Za-z]{16}`) and 100 calls produce 100 distinct values.
- `WriteRateLimiter.Allow("192.168.1.10")` allows up to 20 writes in 1 minute, rejects the 21st, and refills after window expires.
- `MapUnitStateToGuestLabel` maps `QUEUED` → `"QUEUED"`, `IN_PREPARATION` → `"IN_PREPARATION"`, `READY` → `"READY"`, `FULFILLED` → `"FULFILLED"`, and excludes `CANCELLED`/`WASTED`.

- [ ] **Step 2: Run unit tests to verify failure**

Run: `cd apps/server; go test ./internal/guestorder -run "TestGenerateToken|TestWriteRateLimiter|TestMapUnitState" -v`
Expected: FAIL.

- [ ] **Step 3: Implement `domain.go`, `runner.go`, `hooks.go`, `dto.go`**

- `domain.go`: `FeatureKey = "guest_qr_order"`, `MaxPendingRequestsPerTable = 5`, `MaxUnitsPerRound = 30`, sentinel errors (`ErrTableNotFound`, `ErrFeatureDisabled`, `ErrTableUnavailable`, `ErrShiftClosed`, `ErrTooManyPendingRequests`, `ErrTooManyItems`, `ErrInvalidSelection`, `ErrItemUnavailable`, `ErrRequestAlreadyResolved`, `ErrAmbiguousTableSession`, `ErrEmptyItems`, `ErrReasonRequired`, `ErrRateLimited`), `GenerateToken()`, `WriteRateLimiter` (mutex-protected per-IP token bucket with lazy eviction), `MapUnitStateToGuestLabel`.
- `runner.go`: `command.Policy` with `DenialEventType: "guest_order.authorization_denied"`, `LogScope: "guestorder"`, `AttributeActorIfConfirmed`, `ReturnAuditError`.
- `hooks.go`: `Subscribe(bus *hooks.Bus)` registers an `OnServiceSessionClosed` handler that checks for each `tableID` in `ev.TableIDs` whether any other `OPEN` session remains on that table; if 0 remain, calls `q.AcknowledgeOpenBillRequestsForTable(ctx, tableID)`.
- `dto.go`: Clean JSON structs for guest menu, guest status (pending rounds, recent rejected rounds, active session orders + unit states, totals, bill request, optional `GuestVietQRResponse`), staff inbox, confirm/reject commands, and QR responses.

- [ ] **Step 4: Implement `guest_reads.go` and `guest_writes.go`**

- `guest_reads.go`:
  - `GetGuestMenu`: resolves `token` via `GetTableByQRToken`; reads `features.Enabled(ctx, q, FeatureKey)`, `HasOpenSalesShift`, store name (`GetStoreName`), and live catalog (categories, non-retired items with `available` flag, sizes, effective modifier groups & options, `/media/...` image URLs). When `feature_enabled == false`, sets `accepting_orders = false`, `unavailable_reason = "FEATURE_DISABLED"` and returns empty categories.
  - `GetGuestTableStatus`: resolves `token`; loads `PENDING` requests + items, `REJECTED` requests resolved within the last 30 minutes (or after the earliest active session's `created_at`), currently `OPEN` `Service Session`s on this table (strictly `state = 'OPEN'`, NEVER closed sessions!), their submitted `Orders` + `Committed Items` + `Preparation Units`, active `Check` totals (`confirmed_total_vnd`, `paid_vnd`, `unpaid_balance_vnd`), open `GuestBillRequest`, and `vietqr` (only when Store Profile has a complete `VietQR Beneficiary` AND there is exactly 1 unsettled Check with `unpaid_balance_vnd > 0`).
- `guest_writes.go`:
  - `SubmitGuestOrder`: executes inside a DB transaction taking a table-scoped advisory lock (`pg_advisory_xact_lock` on `"guestorder:table:" + tableID`):
    1. Verifies `feature_enabled`, `table.Available`, `HasOpenSalesShift`.
    2. Checks idempotency via `GetGuestOrderRequestByClientRequestID(tableID, clientRequestID)` → if found, returns `200` with existing request + items.
    3. Checks `CountPendingGuestOrderRequestsForTable < MaxPendingRequestsPerTable` → else `ErrTooManyPendingRequests`.
    4. Validates total quantity `1..30` and validates every item against live catalog (item exists, not retired, `available == true`, size required iff item has sizes and size is available, every required modifier group satisfied with available options respecting min/max, calculates whole-VND `unit_price_vnd` and `line_total_vnd` on server).
    5. Inserts `guest_order_requests` + `guest_order_request_items` and commits (`201`).
  - `RequestGuestBill`: verifies `feature_enabled`, `table.Available`, calls `InsertOpenGuestBillRequest` (idempotent on unique partial index), returns existing or newly created `OPEN` bill request.

- [ ] **Step 5: Write integration tests `apps/server/internal/guestorder/guest_integration_test.go`**

Cover:
- Menu returns `feature_enabled: false` when switch off; returns categories & unavailable items (`available: false`) when switch on.
- Submitting 2 consecutive `PENDING` rounds on one table succeeds; replaying the same `client_request_id` returns `200` without duplicating; 6th concurrent `PENDING` round returns `ErrTooManyPendingRequests`.
- Submitting an unavailable item or missing required Size returns `ErrItemUnavailable` / `ErrInvalidSelection`.
- `GetGuestTableStatus` returns both pending rounds, active session confirmed items + unit statuses, bill request, and VietQR when Store Profile has beneficiary + unpaid Check; omits closed session history completely.

- [ ] **Step 6: Run tests**

Run: `cd apps/server; go test ./internal/guestorder/... -v`
Expected: PASS.

- [ ] **Step 7: Commit Task 3**

```bash
git add apps/server/internal/guestorder/
git commit -m "feat(guestorder): implement domain rules, rate limiter, and guest menu/order/status handlers"
```

---

### Task 4: `internal/guestorder` Staff Confirmation, Rejection, Bill Acknowledge, QR Admin, Main Wiring & ADRs

**Files:**
- Create: `apps/server/internal/guestorder/staff_inbox.go`
- Create: `apps/server/internal/guestorder/staff_actions.go`
- Create: `apps/server/internal/guestorder/qr_admin.go`
- Create: `apps/server/internal/guestorder/routes.go`
- Modify: `apps/server/cmd/api/main.go`
- Modify: `spec/decisions.md`
- Test: `apps/server/internal/guestorder/staff_integration_test.go`

**Interfaces:**
- Consumes: `RoundAcceptor` interface implemented via thin adapter over `salesSlices.AcceptGuestOrderRound` in `cmd/api/main.go`.
- Produces: HTTP routes registered on `/api/v1`:
  - Public: `GET /guest/t/:token/menu`, `GET /guest/t/:token/status`, `POST /guest/t/:token/orders`, `POST /guest/t/:token/bill-request`
  - Staff: `GET /guest-orders/inbox`, `POST /guest-orders/:id/confirm`, `POST /guest-orders/:id/reject`, `POST /guest-orders/bill-requests/:id/acknowledge`, `GET /tables/:id/qr`, `GET /tables/qr-codes`, `POST /tables/:id/qr/rotate`

- [ ] **Step 1: Write failing integration tests `apps/server/internal/guestorder/staff_integration_test.go`**

Test end-to-end HTTP + PostgreSQL flows:
1. `GET /api/v1/guest-orders/inbox` requires auth + `sales.operate`; returns pending orders and open bill calls.
2. `POST /api/v1/guest-orders/:id/confirm` on empty table → opens dine-in session, commits Check, submits KDS units, marks request `CONFIRMED`, writes `guest_order.confirmed` Audit Event.
3. Confirming a second round on the same table (with staff lowering quantity from 2 to 1 and removing 1 item) appends a new `Order` to the SAME active `Service Session` and records the edit in the Audit Event.
4. Confirming when table has 2 open sessions without `target_service_session_id` returns `409 AMBIGUOUS_TABLE_SESSION`; supplying `target_service_session_id` succeeds.
5. Replaying confirm with same `request_id` is idempotent; confirming with a new `request_id` returns `409 GUEST_ORDER_ALREADY_RESOLVED`.
6. `POST /api/v1/guest-orders/:id/reject` with `OTHER` and empty note returns `400`; with valid reason marks `REJECTED`, writes `guest_order.rejected` Audit Event, and shows up in guest `/status` `recent_rejected_requests`.
7. `POST /api/v1/guest-orders/bill-requests/:id/acknowledge` marks `ACKNOWLEDGED` + writes Audit Event; closing the table's last active session also auto-acknowledges open bill requests via `hooks.Bus`.
8. `GET /api/v1/tables/:id/qr` returns stable token; `POST /api/v1/tables/:id/qr/rotate` (`tables.administer`) invalidates old token (`404`) and serves new token (`200`) + writes `table_qr.rotated` Audit Event.

- [ ] **Step 2: Run test to verify it fails**

Run: `cd apps/server; go test ./internal/guestorder -run TestStaff -v`
Expected: FAIL.

- [ ] **Step 3: Implement `staff_inbox.go`, `staff_actions.go`, `qr_admin.go`, `routes.go`**

- Every staff mutation uses `command.ExecuteMutation` (`request_id`, deterministic fingerprint, capability check, single transaction, `Audit Event`).
- Annotate all new HTTP handlers with Swagger (`swaggo/swag`) comments so `task server:swagger` outputs complete OpenAPI definitions for Orval in `apps/web`.
- Map domain errors cleanly to HTTP status codes (`400`, `403`, `404`, `409`, `429`) using `internal/response`.

- [ ] **Step 4: Wire `guestorder` into `apps/server/cmd/api/main.go` and append ADR-074 & ADR-075 to `spec/decisions.md`**

In `cmd/api/main.go`, define a 10-line adapter `salesRoundAdapter{s: salesSlices}` implementing `guestorder.RoundAcceptor`, construct `guestOrderSlices := guestorder.NewSlices(db, queries, salesRoundAdapter{s: salesSlices})`, call `guestOrderSlices.RegisterRoutes(v1, authSlices.Middleware)`, and `guestorder.Subscribe(bus)`.
Append `## ADR-074` and `## ADR-075` to `spec/decisions.md`.

- [ ] **Step 5: Run server tests and linter**

Run: `cd apps/server; go test ./internal/guestorder/... ./internal/sales/... -v`
Expected: PASS.

- [ ] **Step 6: Commit Task 4**

```bash
git add apps/server/internal/guestorder/ apps/server/cmd/api/main.go spec/decisions.md
git commit -m "feat(guestorder): add staff inbox, confirm/reject/QR admin endpoints, and wire server"
```

---

### Task 5: Embedded Guest SPA Handler (`internal/guestui`), `webui` Exclusion & Build Pipeline

**Files:**
- Create: `apps/server/internal/guestui/dist/.gitkeep`
- Create: `apps/server/internal/guestui/embed.go`
- Create: `apps/server/internal/guestui/handler.go`
- Create: `apps/server/internal/guestui/handler_test.go`
- Modify: `apps/server/internal/webui/handler.go`
- Modify: `apps/server/internal/webui/handler_test.go`
- Modify: `apps/server/cmd/api/main.go`
- Modify: `scripts/copy-web-dist.ts`
- Modify: `scripts/copy-web-dist.test.ts`
- Modify: `.gitignore`

**Interfaces:**
- Produces: `guestui.RegisterHandlers(e *echo.Echo) error`, `guestui.RegisterFS(e *echo.Echo, fsys fs.FS) error`, and `bun scripts/copy-web-dist.ts guest`.

- [ ] **Step 1: Write failing tests (`apps/server/internal/guestui/handler_test.go`, `webui/handler_test.go` case, `scripts/copy-web-dist.test.ts` case)**

Verify:
- `GET /guest/t/abc1234567890123` returns `200` with `guestui`'s `index.html` and `Cache-Control: no-cache, no-store, must-revalidate`.
- `GET /guest/assets/app.js` returns `200` with `Cache-Control: public, max-age=31536000, immutable`.
- `GET /guest/assets/missing.js` returns `404`.
- `webui.RegisterFS` returns `404` for `/guest/t/abc` so POS never hijacks guest paths.
- `scripts/copy-web-dist.ts` resolves target `guest` from `apps/guest/dist` → `apps/server/internal/guestui/dist`.

- [ ] **Step 2: Run tests to verify failure**

Run: `cd apps/server; go test ./internal/guestui/... ./internal/webui/... -v` and `bun test scripts/copy-web-dist.test.ts`
Expected: FAIL.

- [ ] **Step 3: Implement `guestui`, update `webui`, `cmd/api/main.go`, `copy-web-dist.ts`, and `.gitignore`**

- `guestui/embed.go`: `//go:embed all:dist` + `DistFS()`.
- `guestui/handler.go`: mount `e.GET("/guest", handler)`, `e.GET("/guest/*", handler)`, `e.HEAD("/guest", handler)`, `e.HEAD("/guest/*", handler)` stripping `/guest` prefix before looking up in `fsys`, serving `index.html` for extensionless paths and `404` for missing assets.
- `webui/handler.go`: add `strings.HasPrefix(reqPath, "/guest")` to exclusion list.
- `cmd/api/main.go`: call `guestui.RegisterHandlers(e)` **before** `webui.RegisterHandlers(e)`.
- `scripts/copy-web-dist.ts`: map each target to `{src, dest}` (`server` from `apps/web/dist`, `desktop` from `apps/web/dist`, `guest` from `apps/guest/dist` → `apps/server/internal/guestui/dist`).
- `.gitignore`: ignore `apps/server/internal/guestui/dist/*` with `!apps/server/internal/guestui/dist/.gitkeep`.

- [ ] **Step 4: Run tests to verify pass**

Run: `cd apps/server; go test ./internal/guestui/... ./internal/webui/... -v` and `bun test scripts/copy-web-dist.test.ts`
Expected: PASS.

- [ ] **Step 5: Commit Task 5**

```bash
git add apps/server/internal/guestui/ apps/server/internal/webui/ apps/server/cmd/api/main.go scripts/copy-web-dist.ts scripts/copy-web-dist.test.ts .gitignore
git commit -m "feat(guestui): embed /guest SPA handler and add guest dist copy target"
```

---

### Task 6: Scaffold `apps/guest` Workspace (Zen Specialty Tokens, Offline Fonts & Pure Helpers)

**Files:**
- Modify: `package.json` (add `"apps/guest"` to `workspaces`)
- Modify: `Taskfile.yml` (include `guest` and add `guest:build` + `bun scripts/copy-web-dist.ts guest` to `build` and `guest:lint`/`guest:test` to `check`)
- Create: `apps/guest/package.json`
- Create: `apps/guest/Taskfile.yml`
- Create: `apps/guest/vite.config.ts`
- Create: `apps/guest/tsconfig.json`
- Create: `apps/guest/index.html`
- Create: `apps/guest/src/index.css`
- Create: `apps/guest/src/lib/format.ts`
- Create: `apps/guest/src/lib/pricing.ts`
- Create: `apps/guest/src/lib/pricing.test.ts`
- Create: `apps/guest/src/lib/cart-store.ts`
- Create: `apps/guest/src/lib/cart-store.test.ts`
- Create: `apps/guest/src/lib/vietqr.ts`
- Create: `apps/guest/src/lib/vietqr.test.ts`
- Create: `apps/guest/src/lib/api.ts`

**Interfaces:**
- Produces:
  - `calculateLineUnitPrice(item, sizeId, modifierOptionIds): number`
  - `validateItemSelection(item, sizeId, modifierOptionIds): SelectionValidation`
  - `createCartStorage(token)` (add/update/remove/clear persisted to `localStorage` under `may-guest-cart:<token>`)
  - `buildVietQrPayload(input: VietQrInput): string` (matches ADR-069 EMVCo CRC-16)
  - Typed fetch helpers `fetchGuestMenu(token)`, `fetchGuestStatus(token)`, `submitGuestOrder(token, body)`, `requestGuestBill(token)`

- [ ] **Step 1: Scaffold `apps/guest` config files & install dependencies**

- `apps/guest/package.json`: React 19, Tailwind CSS v4 (`@tailwindcss/vite`), `@fontsource/playfair-display`, `@fontsource/be-vietnam-pro`, `lucide-react`, `qrcode.react`, `oxlint`, `typescript`, `vite`.
- `apps/guest/vite.config.ts`: `base: "/guest/"`, `server.port: 5174`, proxy `/api` & `/media` to `http://localhost:8080`.
- `apps/guest/src/index.css`: import `@fontsource/playfair-display/{400,500,600}.css`, `@fontsource/be-vietnam-pro/{400,500,600}.css`, `@import "tailwindcss";`, and register the exact Zen Specialty `@theme` tokens from `.stitch/designs/zen-specialty/tailwind.config.js` (`--color-surface: #FAF8F5`, `--color-on-surface: #261710`, `--color-on-surface-variant: #7A685B`, `--color-surface-container-lowest: #FFFFFF`, `--color-surface-container: #F1EDE7`, `--color-primary: #6B3A1E`, `--color-primary-pressed: #4A2310`, `--color-on-primary: #FFFDF9`, `--color-primary-container: #F5ECE2`, `--color-espresso-dark: #261710`, `--color-outline: #C9BDB0`, `--color-outline-variant: #E7DFD5`, status colors, font families).
- Run `bun install` at repo root.

- [ ] **Step 2: Write failing unit tests (`pricing.test.ts`, `cart-store.test.ts`, `vietqr.test.ts`)**

Test:
- Base price + selected Size price + Modifier Option surcharges × quantity.
- Required Size missing → invalid; required Modifier Group (`min_selections = 1`) unsatisfied → invalid; exceeding `max_selections` → invalid; default selections pre-populated properly.
- Cart merges identical item+size+modifiers+note configurations, keeps distinct notes separate, persists & reloads per table token, ignores corrupted JSON gracefully.
- `buildVietQrPayload` matches known EMVCo CRC-16 test vector from `apps/web/src/lib/vietqr.test.ts`.

- [ ] **Step 3: Run tests to verify failure**

Run: `cd apps/guest; bun test`
Expected: FAIL.

- [ ] **Step 4: Implement `format.ts`, `pricing.ts`, `cart-store.ts`, `vietqr.ts`, `api.ts`**

Write clean, zero-dependency pure modules matching the API contracts in §3.1 of the spec.

- [ ] **Step 5: Run tests to verify pass**

Run: `cd apps/guest; bun test`
Expected: PASS.

- [ ] **Step 6: Commit Task 6**

```bash
git add package.json bun.lock Taskfile.yml apps/guest/
git commit -m "feat(guest): scaffold apps/guest with Zen Specialty tokens, offline fonts, and domain helpers"
```

---

### Task 7: `apps/guest` — Zen Specialty Menu View & Item Customizer Bottom Sheet

**Files:**
- Create: `apps/guest/src/components/guest-header.tsx`
- Create: `apps/guest/src/components/menu-view.tsx`
- Create: `apps/guest/src/components/item-customizer-sheet.tsx`
- Create: `apps/guest/src/components/state-screen.tsx`

**Interfaces:**
- Consumes: `GuestMenuResponse`, `CartItem`, `calculateLineUnitPrice`, `validateItemSelection` from Task 6.
- Produces: `<GuestHeader />`, `<MenuView />`, `<ItemCustomizerSheet />`, `<StateScreen />` faithful to `.stitch/designs/zen-specialty/{menu-tai-ban,tuy-chinh-mon}.html`.

- [ ] **Step 1: Build `<GuestHeader />` and `<StateScreen />`**

- `<GuestHeader />`: Sticky `#FAF8F5` bar with inline **The MAY Coffee** mark + `Playfair Display` store name on the left, `tableName` (`Bàn 04`) on the right, and architectural underline tabs (`Thực đơn` / `Đơn của bàn (n)`) with `2px` `#6B3A1E` active indicator.
- `<StateScreen />`: Calm editorial Zen Specialty full-page states for `invalid_token`, `feature_disabled`, `table_unavailable`, `network_error` (with Retry button; never queues offline writes).

- [ ] **Step 2: Build `<MenuView />`**

Match `.stitch/designs/zen-specialty/menu-tai-ban.html` closely:
- Quiet editorial header (`The MAY Coffee · Bàn 04`, `Hương vị hôm nay`, hospitality subtitle; if `shift_closed`, show a calm inline amber banner explaining ordering is currently paused while keeping menu browsable).
- *Tuyển chọn* featured spotlight block for items with a Catalog `badge` (index `01`, `4:3` image, serif title, description, price, `+` button).
- Sticky architectural underline category tabs (`Tất cả` + categories).
- Hairline-divided flat menu list (`divide-y divide-outline-variant`): name, description, `tabular-nums` VND price on left; `96×96` rounded (`10px`) photo on right with `44×44` `+` corner button (items with `available: false` render muted with terracotta *"Tạm hết"* chip and no `+` button).
- Edge-inset floating `#261710` bottom cart bar (`2 món · 94.000đ →`) when cart has ≥ 1 item.

- [ ] **Step 3: Build `<ItemCustomizerSheet />`**

Match `.stitch/designs/zen-specialty/tuy-chinh-mon.html`:
- Rounded top (`20px`) `#FFFFFF` sheet over `#261710/45` scrim with drag handle and close button.
- `16:10` hero photo, `Playfair Display` title + base price, description.
- Hairline-separated choice sections: **Kích cỡ** (`Bắt buộc`), each **Modifier Group** (single-select radio chips when `max_selections === 1`, multi-select toggle rows when `max_selections > 1`, showing `+X.000đ` surcharges and disabling unavailable options).
- Minimalist underline input **Ghi chú cho pha chế**.
- Flat sticky footer with quantity stepper (`1..20`) and solid `#6B3A1E` CTA **`Thêm vào giỏ · XX.000đ`** (or **`Cập nhật · XX.000đ`** when editing an existing cart line).

- [ ] **Step 4: Verify TypeScript & lint**

Run: `cd apps/guest; bun run lint; bun run build`
Expected: PASS with zero warnings/errors.

- [ ] **Step 5: Commit Task 7**

```bash
git add apps/guest/src/components/
git commit -m "feat(guest): implement Zen Specialty menu view and item customizer sheet"
```

---

### Task 8: `apps/guest` — Cart View, Multi-Round Submit, Table Orders Tracker & VietQR

**Files:**
- Create: `apps/guest/src/components/cart-view.tsx`
- Create: `apps/guest/src/components/vietqr-card.tsx`
- Create: `apps/guest/src/components/table-orders-view.tsx`
- Create: `apps/guest/src/App.tsx`
- Create: `apps/guest/src/main.tsx`

**Interfaces:**
- Consumes: `api.ts`, `cart-store.ts`, `vietqr.ts`, and Task 7 components.
- Produces: Complete working SPA at `/guest/t/:token` ready for embedding.

- [ ] **Step 1: Build `<CartView />`**

Match `.stitch/designs/zen-specialty/gio-hang.html`:
- Airy header `Giỏ hàng · Bàn 04` with back arrow and item count.
- Hairline-framed calm notice: *"Phục vụ sẽ lại Bàn 04 xác nhận cùng bạn trước khi gửi pha chế."*
- Flat hairline-divided rows showing item name, modifier summary, preparation note, line price, *Chỉnh sửa* link (re-opens `ItemCustomizerSheet`), and inline stepper.
- *+ Chọn thêm món khác* link.
- Footer showing `Tạm tính lượt này` and primary CTA **`Gửi yêu cầu gọi món`** generating/reusing a `client_request_id` per attempt; displays inline item-unavailable error without losing the cart; clears cart and switches to `Đơn của bàn` on success.

- [ ] **Step 2: Build `<VietQrCard />` and `<TableOrdersView />`**

Match `.stitch/designs/zen-specialty/don-cua-ban.html`:
- Polls `GET /api/v1/guest/t/:token/status` every 6 seconds while active and tab visible (`document.visibilityState === "visible"`).
- **Chờ phục vụ xác nhận:** Renders every `PENDING` round (each with its timestamp pill `Lượt HH:MM`, items, round subtotal, calm note *"Phục vụ đang trên đường tới xác nhận"*). Also displays any `recent_rejected_requests` with a calm terracotta notice and Vietnamese reason label.
- **Đã xác nhận tại Bàn:** Lists confirmed items grouped cleanly with soft status pills (*Chờ pha chế*, *Đang pha chế*, *Sẵn sàng*, *Đã phục vụ*).
- **Tạm tính & Thanh toán:** Shows `Đã xác nhận`, `Chờ xác nhận` (if > 0), `Tổng tạm tính`, button **`Gọi nhân viên thanh toán`** (switches to calm confirmed notice when `bill_request.open` is true), and `<VietQrCard />` when `status.vietqr != null` (rendered offline via `QRCodeSVG` from `qrcode.react` + `buildVietQrPayload`, bank short name, account number with 1-tap copy, transfer reference with 1-tap copy, confirmed unpaid amount, and *"Vui lòng giữ màn hình chuyển khoản để nhân viên xác nhận"*).

- [ ] **Step 3: Wire `App.tsx` and `main.tsx`**

Parse `/guest/t/:token` cleanly from `window.location.pathname` (handles trailing slash or missing token → `<StateScreen kind="invalid_token" />`), coordinate tab switching (`menu` / `orders`), `CartView` overlay, and `ItemCustomizerSheet`.

- [ ] **Step 4: Build `apps/guest`, copy into `internal/guestui/dist`, and test**

Run: `task guest:test; task guest:lint; task guest:build; bun scripts/copy-web-dist.ts guest`
Expected: All pass and `apps/server/internal/guestui/dist/index.html` exists.

- [ ] **Step 5: Commit Task 8**

```bash
git add apps/guest/src/
git commit -m "feat(guest): implement cart, multi-round submission, table orders tracker, and offline VietQR"
```

---

### Task 9: POS (`apps/web`) — Regenerate API Client & Add `guest_qr_order` Store Feature Toggle

**Files:**
- Modify: `apps/server/api/openapi/*` (generated by `task server:swagger`)
- Modify: `apps/web/src/api/generated/*` (generated by `task web:codegen`)
- Modify: `apps/web/src/features/store-features/lib/store-features.ts`
- Modify: `apps/web/src/features/store-features/lib/store-features.test.ts`

**Interfaces:**
- Produces: Generated React Query hooks in `apps/web/src/api/generated/endpoints/guest-orders/` (and `tables`), plus `GUEST_QR_ORDER_FEATURE = "guest_qr_order"` in `STORE_FEATURES`.

- [ ] **Step 1: Run `task codegen`**

Run: `task codegen`
Expected: `sqlc`, `swagger`, and `orval` complete cleanly with hooks for `/guest-orders/*` and `/tables/*/qr*`.

- [ ] **Step 2: Add failing test in `store-features.test.ts` asserting `guest_qr_order` exists in `STORE_FEATURES`**

- [ ] **Step 3: Add `GUEST_QR_ORDER_FEATURE` entry to `apps/web/src/features/store-features/lib/store-features.ts`**

```ts
export const GUEST_QR_ORDER_FEATURE = "guest_qr_order";
```
Add its `StoreFeatureDef` to `STORE_FEATURES`:
- `label`: `"Gọi món QR tại bàn"`
- `hint`: `"Áp dụng cho toàn cửa hàng. Khi bật: khách quét QR tại bàn để gửi yêu cầu gọi món và gọi thanh toán; phục vụ xác nhận trên POS trước khi gửi pha chế."`
- `offWarning`: `"Khách quét QR tại bàn sẽ không gửi được yêu cầu mới. Các đơn đã xác nhận và phiên bàn đang mở vẫn hoạt động bình thường."`

- [ ] **Step 4: Run web tests & lint**

Run: `task web:test; task web:lint`
Expected: PASS.

- [ ] **Step 5: Commit Task 9**

```bash
git add apps/server/api/openapi/ apps/web/src/api/generated/ apps/web/src/features/store-features/
git commit -m "feat(web): regenerate OpenAPI client and add guest_qr_order store feature toggle"
```

---

### Task 10: POS (`apps/web`) — "Yêu cầu từ bàn" Inbox Badge, Confirm/Edit/Reject Drawer & Floor Badges

**Files:**
- Create: `apps/web/src/features/guest-orders/api/use-guest-inbox.ts`
- Create: `apps/web/src/features/guest-orders/lib/inbox-helpers.ts`
- Create: `apps/web/src/features/guest-orders/lib/inbox-helpers.test.ts`
- Create: `apps/web/src/features/guest-orders/components/pending-order-card.tsx`
- Create: `apps/web/src/features/guest-orders/components/bill-call-card.tsx`
- Create: `apps/web/src/features/guest-orders/components/guest-inbox-drawer.tsx`
- Modify: `apps/web/src/components/layout/pos-header.tsx`
- Modify: `apps/web/src/features/tables/components/table-card.tsx`
- Modify: `apps/web/src/features/tables/components/tables-view.tsx`

**Interfaces:**
- Consumes: `useStoreFeatures`, `GUEST_QR_ORDER_FEATURE`, generated `/guest-orders/*` hooks, device sound preference (`useDevicePreferences`).
- Produces: Header pill + slide-over drawer `<GuestInboxDrawer />` + per-table badges on `/tables`.

- [ ] **Step 1: Write failing unit tests `inbox-helpers.test.ts`**

Test:
- `countInboxItems(inbox)` sums pending orders + open bill calls.
- `inboxBadgeForTable(inbox, tableId)` returns `{pendingOrders: number, billCallOpen: boolean}`.
- `buildConfirmPayload(requestId, originalItems, editedQuantities, targetSessionId)` omits zero-quantity items, disables confirm if 0 items remain, and passes `target_service_session_id` only when chosen.

- [ ] **Step 2: Run test to verify failure**

Run: `cd apps/web; bun test src/features/guest-orders/lib/inbox-helpers.test.ts`
Expected: FAIL.

- [ ] **Step 3: Implement `inbox-helpers.ts`, `use-guest-inbox.ts`, `pending-order-card.tsx`, `bill-call-card.tsx`, `guest-inbox-drawer.tsx`**

- `use-guest-inbox.ts`: Polls `GET /api/v1/guest-orders/inbox` every 5 seconds when `guest_qr_order` is on and user has `sales.operate`. Triggers existing subtle audio chime when total inbox count increases (respecting device sound setting). Invalidates `tables/overview` and `sales/service-sessions` on confirm/acknowledge.
- `pending-order-card.tsx`: Shows table name, relative time, items + modifiers + preparation note, inline `- / + / Xóa` controls, session selector when `active_sessions.length > 1`, **"Xác nhận gửi pha chế"** CTA, and **"Từ chối"** reason popover (*Khách đổi ý*, *Hết nguyên liệu*, *Đặt nhầm bàn*, *Khác*).
- `bill-call-card.tsx`: Shows table name, waiting duration, `unpaid_balance_vnd`, **"Mở bàn tính tiền"** (acknowledges & navigates to `/pos` with active session selected) and **"Đã tiếp nhận"**.
- Strictly use **The MAY Coffee** semantic tokens (no raw Tailwind color classes — verify `no-raw-palette.test.ts` passes!).

- [ ] **Step 4: Wire inbox pill into `pos-header.tsx` and floor badges into `table-card.tsx` & `tables-view.tsx`**

- `pos-header.tsx`: Render **"Từ bàn"** pill with amber badge when `guest_qr_order` is enabled; clicking opens `<GuestInboxDrawer />`.
- `table-card.tsx` & `tables-view.tsx`: Show compact amber status chip (*"X chờ duyệt"* / *"Gọi thanh toán"*) on cards with active inbox items; clicking opens the drawer filtered to that table.

- [ ] **Step 5: Run web tests, `no-raw-palette`, and lint**

Run: `task web:test; task web:lint; task web:build`
Expected: PASS.

- [ ] **Step 6: Commit Task 10**

```bash
git add apps/web/src/features/guest-orders/ apps/web/src/components/layout/pos-header.tsx apps/web/src/features/tables/
git commit -m "feat(web): add POS guest order inbox drawer, header badge, and table floor alerts"
```

---

### Task 11: POS (`apps/web`) — Table QR Code Print, Batch Print, PNG Download & Rotate Dialog + Full Verification

**Files:**
- Create: `apps/web/src/features/tables/lib/table-qr.ts`
- Create: `apps/web/src/features/tables/lib/table-qr.test.ts`
- Create: `apps/web/src/features/tables/components/table-qr-dialog.tsx`
- Create: `apps/web/src/features/tables/components/batch-qr-print-dialog.tsx`
- Modify: `apps/web/src/features/tables/components/table-card.tsx`
- Modify: `apps/web/src/features/tables/components/tables-view.tsx`

**Interfaces:**
- Consumes: `GET /api/v1/tables/:id/qr`, `GET /api/v1/tables/qr-codes`, `POST /api/v1/tables/:id/qr/rotate`, `BrandLogo`, `QRCodeCanvas` / `QRCodeSVG` from `qrcode.react`.
- Produces: Print-ready single & batch table tent QR dialogs with configurable Base URL and Manager-only token rotation.

- [ ] **Step 1: Write failing unit tests `table-qr.test.ts`**

Test:
- `buildGuestTableUrl("http://192.168.1.50:8080/", "abc123")` → `"http://192.168.1.50:8080/guest/t/abc123"` (strips trailing slashes).
- `normalizeBaseUrl("192.168.1.50:8080")` → `"http://192.168.1.50:8080"`; rejects invalid empty string.

- [ ] **Step 2: Run test to verify failure**

Run: `cd apps/web; bun test src/features/tables/lib/table-qr.test.ts`
Expected: FAIL.

- [ ] **Step 3: Implement `table-qr.ts`, `table-qr-dialog.tsx`, `batch-qr-print-dialog.tsx` and wire into `/tables`**

- `table-qr-dialog.tsx`: Shows clean printable tent card preview (`BrandLogo`, `tableName`, `QRCodeCanvas`, *"Quét mã để xem thực đơn & gọi món"*), editable **Địa chỉ gốc (Base URL)** persisted to `localStorage` (`may-guest-qr-base-url`, defaults to `window.location.origin`), **In thẻ QR** (`window.print()` with `@media print` styles), **Tải PNG** (canvas export), and Manager-only **Đổi mã QR mới** (with explicit confirmation dialog warning that old stickers will stop working immediately).
- `batch-qr-print-dialog.tsx`: Fetches `GET /api/v1/tables/qr-codes`, renders a clean 2×2-per-page print grid of all active tables' QR cards with shared Base URL input and **In tất cả**.
- Wire **"Mã QR gọi món"** into `TableCard`'s `...` menu (visible to `sales.operate` when `guest_qr_order` is on) and **"In tất cả QR bàn"** button into `TablesView` toolbar.

- [ ] **Step 4: Run full cross-repo verification (`task check` and `task build`)**

Run:
- `task check`
- `task build`
Expected: All Go unit + integration tests, golangci-lint, `apps/web` lint + tests + build, `apps/guest` lint + tests + build, `scripts/` tests, and single-binary `build/open-pos` build succeed with zero errors.

- [ ] **Step 5: Commit Task 11**

```bash
git add apps/web/src/features/tables/
git commit -m "feat(web): add table QR print, batch print, PNG export, and rotate dialogs"
```

---

## UAT Handoff Checklist (After Task 11)

Before calling the feature done, stop at the operator UAT gate and verify on a real smartphone over LAN:
1. Manager enables **Gọi món QR tại bàn** (`guest_qr_order`) in `/settings` → *Tính năng cửa hàng*, opens a `Sales Shift`.
2. Manager opens `/tables` → `Bàn 04` → **Mã QR gọi món**, sets the machine's LAN IP (`http://<LAN-IP>:8080`), and scans the QR on a real smartphone.
3. Smartphone loads the **Zen Specialty** menu cleanly (crisp `Playfair Display` + `Be Vietnam Pro`, real menu images, zero horizontal overflow).
4. Guest customizes a drink (Size + Sugar + Ice + Topping + Note) and submits **Round 1**; POS header pill chimes and shows `1`, `Bàn 04` card shows amber badge.
5. Guest submits **Round 2** while Round 1 is still pending → phone's *Đơn của bàn* displays both pending rounds with timestamps.
6. Waiter opens *Yêu cầu từ bàn*, adjusts quantity on Round 1, confirms both rounds → KDS receives Preparation Units; as Barista advances units, phone updates from *Chờ pha chế* → *Đang pha chế* → *Sẵn sàng* → *Đã phục vụ*.
7. Guest taps **Gọi nhân viên thanh toán** → POS shows bill call; guest scans displayed **VietQR** with a real banking app to confirm recipient & confirmed balance; staff settles and closes the session → next scan on `Bàn 04` shows a clean empty table.
8. Manager rotates `Bàn 04`'s QR → old URL immediately shows *"Mã QR không còn hiệu lực"*.
