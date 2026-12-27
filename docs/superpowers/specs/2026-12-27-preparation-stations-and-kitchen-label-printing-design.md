# Design Specification: Preparation Stations (`BA-3`), Split Kitchen Tickets, and Cup Label Printing

**Status:** Draft (pending user review)
**Scope:** Spec 1 of 2 for Operational Printing — Preparation Stations (`BA-3`), split/combined Kitchen Tickets (80mm / 58mm), and Cup Label Stickers (50×30mm / 40×30mm) via `BrowserPrintTransport` (`window.print()`). Customer Bill / Receipt printing (pre-check & payment receipt) is scoped to Spec 2.
**Packages:**
- Backend: migration `000032_add_preparation_stations_and_print_routing.sql`, `apps/server/internal/catalog/` (stations CRUD/retire + category routing + management projection), `apps/server/internal/sales/` (immutable snapshot on Commit/Submit + `PreparationUnitResponse`), `apps/server/internal/preparation/` (preserve snapshot on Remake + `QueueUnitResponse` + `?station=` filter), `apps/server/sql/queries/` (`catalog.sql`, `sales.sql`, `preparation.sql`), `apps/server/internal/audit/areas.go` (verify `catalog.*` coverage), route & Swagger wiring
- Frontend: `apps/web/src/lib/printing/` (`PrintPaperSize`, `PrintDocument` routing metadata, `ticket-items` & `cup-label` AST blocks, `PrintTransport.printBatch`, `BrowserPrintTransport` multi-doc & label CSS, pure kitchen ticket & cup label builders), `apps/web/src/features/store-features/` (3 Store Features), `apps/web/src/features/catalog/` (Station management modal + Category routing fields in save-plan & dialog), `apps/web/src/features/settings/` (per-device print preferences + test print), `apps/web/src/features/pos/` (auto-print & quick print/reprint actions on Submit, active sessions, and Cancellation), `apps/web/src/features/kds/` (Station filter bar `BA-3` + reprint ticket/all-labels/single-label + Remake print)
- Docs: `spec/decisions.md` (`ADR-090`), `docs/backlog/backend-alignment.md` (reopen & assign `BA-3`), `ROADMAP.md`

---

## 1. Purpose

Today, Open POS provides a digital Preparation Queue (`/kds`) and a loose-coupled printing foundation (`PrintDocument` + `PrintTransport`, ADR-088) used only for shift handover slips and management reports. A single-POS cafe that relies on printed paper tickets for its kitchen/bar—or has different specialists making coffee, juices/teas, and food—cannot yet:

1. Group menu categories into named **Preparation Stations** (e.g., *Quầy Cà phê*, *Quầy Nước ép*, *Bếp đồ ăn*) to split one Order into separate station tickets or filter the KDS board (`BA-3`).
2. Print **Kitchen Tickets** (80mm / 58mm) when submitting orders, adding dine-in rounds, remaking wasted items, or cancelling items—splitting by station when enabled or printing a single combined ticket otherwise.
3. Print **Cup Labels / Stickers** (50×30mm / 40×30mm), one sticker per `Preparation Unit`, while skipping non-labeled categories such as food/pastries.
4. Independently turn Stations, Kitchen Ticket Printing, and Cup Label Printing on or off store-wide (like the Inventory Extension) and configure per-device `window.print()` behavior so mobile waiter devices are never interrupted by browser print dialogs.

### Goals

1. **Three independent Store Features** (`preparation_stations`, `kitchen_ticket_printing`, `cup_label_printing`) toggled store-wide by Managers under `/manage/settings`, preserving all data when switched off.
2. **Category-level routing** inside `internal/catalog`: each `MenuCategory` assigns an optional `PreparationStation`, a `skip_kitchen_ticket` flag (e.g., bottled water), and a `print_label` flag (e.g., off for banh mi / food).
3. **Immutable operational snapshots** at `Commit` → `Submit` → `Remake` so historical orders, active KDS queues, and reprints remain accurate even if a Manager later renames, moves, or retires a Station.
4. **Hardware-agnostic batch printing** extending `apps/web/src/lib/printing/` (ADR-088) with `printBatch`, thermal (`80mm` / `58mm`) and sticker (`label_50x30` / `label_40x30`) layouts, and `stationName`/`cutAfter` document metadata ready for future ESC/POS or printer-API transports.
5. **Non-blocking print UX** over `window.print()` with per-device auto-print configuration, instant manual print/reprint actions on POS and KDS, and clear `[IN LẠI]` / `GỌI THÊM` / `★ LÀM LẠI` / `✕ HỦY MÓN` labeling.

### Non-goals

- **Hardware printer drivers / direct ESC-POS (USB, LAN TCP/IP port 9100, Bluetooth) or local print bridge APIs** — explicitly out of scope; this spec ships `BrowserPrintTransport` (`window.print()`) while preserving a clean `PrintTransport.printBatch` contract for future adapters.
- **Customer Bills / Receipts** (pre-check tạm tính, payment receipt, receipt reprint from sales history) — deferred to **Spec 2**.
- **Item-level routing overrides** — routing and print flags live at `MenuCategory` level for low administrative friction.
- **Per-station printer mapping UI** — belongs to the future hardware-transport phase once multiple physical printers are supported.

### Anti-goals

- **Blocking or rolling back sales/preparation mutations on print failure.** Canceling or closing `window.print()` must never undo or delay `SubmitOrder`, `Remake`, or `Cancel`.
- **Leaking financial data into `preparation_units` or `GET /preparation/queue`.** Respects ADR-024: the Preparation Queue stays completely free of monetary amounts. Optional price display on cup labels is resolved strictly on the POS from `Check.charge_allocations`.
- **Cross-slice Go imports.** Stations live inside `internal/catalog`; `internal/sales` and `internal/preparation` read only SQL tables/snapshots as already permitted by ADR-024.
- **Popup spam on secondary devices.** Auto-print defaults to OFF on every browser (`localStorage`), so staff phones on LAN never unexpectedly trigger `window.print()`.

---

## 2. Decisions Taken in Conversation

1. **Two-spec split:** Spec 1 covers Preparation Stations (`BA-3`), Kitchen Tickets, and Cup Labels; Spec 2 covers Customer Bills/Receipts.
2. **Three independent Store Features:** `preparation_stations`, `kitchen_ticket_printing`, and `cup_label_printing` — all default `false`, Manager-toggled via existing `PUT /features/{key}`. Turning `preparation_stations` off collapses kitchen tickets into 1 combined ticket; turning it on splits tickets by station and enables KDS station filtering.
3. **Category-level configuration:** Each `MenuCategory` stores `preparation_station_id` (nullable), `skip_kitchen_ticket` (default `false`), and `print_label` (default `true`). Works cleanly even when `preparation_stations` is OFF and only `cup_label_printing` or `kitchen_ticket_printing` is ON.
4. **Per-device trigger control:** Stored in `localStorage` under `/settings`. Defaults to manual print buttons; primary cashier terminals may opt into auto-opening `window.print()` on submit for either Kitchen Tickets or Cup Labels.
5. **Paper sizes & label price:** Kitchen Tickets support `80mm` (default) and `58mm`; Cup Labels support `50×30mm` (default) and `40×30mm` with optional price line (default OFF).
6. **Architecture (Approach 1):** Stations live in `internal/catalog`; routing metadata is snapshotted onto `committed_items` and `preparation_units`; grouping and rendering run purely in `apps/web/src/lib/printing/` with zero extra HTTP round-trips before printing.

---

## 3. Store Features

Seed three new keys into `store_features` via migration `000032`:

| Feature Key | Vietnamese Label | Default | Effect When ON | Effect When OFF |
| --- | --- | --- | --- | --- |
| `preparation_stations` | Phân quầy pha chế | `false` | Enables Station CRUD (`/catalog/stations`), Station dropdown on Category form, KDS Station filter (`BA-3`), and per-station kitchen ticket splitting. | Hides Station admin UI and KDS station filter; kitchen tickets print as 1 combined ticket. Existing stations and category mappings are preserved. |
| `kitchen_ticket_printing` | In phiếu bếp | `false` | Enables "Bỏ qua in phiếu bếp" on Category form, Kitchen Ticket device settings, and Kitchen Ticket print/reprint actions on POS & KDS. | Hides kitchen ticket settings & print buttons. `skip_kitchen_ticket` flags on categories are preserved. |
| `cup_label_printing` | In tem dán ly | `false` | Enables "In tem dán ly" toggle on Category form, Cup Label device settings, and Cup Label print/reprint actions on POS & KDS. | Hides cup label settings & print buttons. `print_label` flags on categories are preserved. |

Frontend constants and metadata are added to `STORE_FEATURES` in `apps/web/src/features/store-features/lib/store-features.ts` alongside `inventory` and `guest_qr_order`.

---

## 4. Database Schema & Snapshot Semantics

### 4.1 Migration `000032_add_preparation_stations_and_print_routing.sql`

```sql
-- 1. Seed Store Features (disabled by default)
INSERT INTO store_features (key, enabled)
VALUES
    ('preparation_stations', FALSE),
    ('kitchen_ticket_printing', FALSE),
    ('cup_label_printing', FALSE)
ON CONFLICT (key) DO NOTHING;

-- 2. Preparation Stations (owned by internal/catalog)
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

-- 3. Category routing & print flags
ALTER TABLE menu_categories
    ADD COLUMN IF NOT EXISTS preparation_station_id UUID NULL REFERENCES preparation_stations(id),
    ADD COLUMN IF NOT EXISTS skip_kitchen_ticket BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS print_label BOOLEAN NOT NULL DEFAULT TRUE;

CREATE INDEX IF NOT EXISTS idx_menu_categories_station
    ON menu_categories (preparation_station_id)
    WHERE preparation_station_id IS NOT NULL;

-- 4. Immutable operational snapshots on committed_items and preparation_units
ALTER TABLE committed_items
    ADD COLUMN IF NOT EXISTS station_name TEXT NULL,
    ADD COLUMN IF NOT EXISTS skip_kitchen_ticket BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS print_label BOOLEAN NOT NULL DEFAULT TRUE;

ALTER TABLE preparation_units
    ADD COLUMN IF NOT EXISTS station_name TEXT NULL,
    ADD COLUMN IF NOT EXISTS skip_kitchen_ticket BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS print_label BOOLEAN NOT NULL DEFAULT TRUE;
```

### 4.2 Snapshot Lifecycle

1. **At `Commit` (`internal/sales/commit.go`)**:
   - When resolving each `order_draft_item`'s `menu_item` and `menu_category`, `LEFT JOIN preparation_stations ps ON ps.id = mc.preparation_station_id AND ps.retired_at IS NULL`.
   - Persist `station_name = ps.name` (nullable `TEXT`), `skip_kitchen_ticket = mc.skip_kitchen_ticket`, and `print_label = mc.print_label` into `committed_items`.
   - Because `guestorder` confirmation runs through the same sales commit/submit pipeline, confirmed guest QR orders automatically receive exact snapshots.
2. **At `Submit` (`internal/sales/submit.go`)**:
   - Copy `station_name`, `skip_kitchen_ticket`, and `print_label` verbatim from each `committed_items` row onto every generated `preparation_units` row.
3. **At `Remake` (`internal/preparation/remake.go`)**:
   - Copy `station_name`, `skip_kitchen_ticket`, and `print_label` verbatim from the wasted source `preparation_units` row onto the replacement unit.
4. **Immutability guarantee**:
   - Renaming, reordering, or retiring a `preparation_station`—or changing a category's routing—never mutates existing `committed_items` or `preparation_units`. Historical orders and active in-flight tickets stay consistent.
5. **Financial boundary guarantee (ADR-024)**:
   - `preparation_units` and `GET /preparation/queue` carry **zero** price or financial columns.
   - When printing cup labels on POS with "Hiện giá trên tem" enabled, the frontend resolves `unit_price_vnd` from `ServiceSession.checks[].charge_allocations` matched via `unit.order_item_id → orderItem.committed_item_id → allocation.unit_price_vnd`. Reprinting a cup label from KDS omits the price line cleanly.

---

## 5. Backend API Specification

All mutating endpoints follow `ADR-048` (idempotent `request_id`, authoritative in-transaction capability reload, single-transaction Audit Event).

### 5.1 Preparation Stations (`internal/catalog`)

| Method & Path | Capability | Feature Gate | Behavior |
| --- | --- | --- | --- |
| `GET /api/v1/catalog/stations` | Any authenticated staff | None (returns stations for POS/KDS/manage; active-only by default, `?include_retired=true` for management) | Lists stations ordered by `display_order ASC, lower(name) ASC, id ASC`. |
| `POST /api/v1/catalog/stations` | `catalog.administer_structure` | `preparation_stations` must be ON (`409 FEATURE_DISABLED` when OFF) | Creates a station (`request_id`, `name`, `display_order`). Rejects blank/duplicate active name (`409`). Audit: `catalog.station_created`. |
| `PATCH /api/v1/catalog/stations/{station_id}` | `catalog.administer_structure` | `preparation_stations` must be ON | Updates `name` and `display_order` of an active station. Rejects retired station (`409`) or duplicate active name (`409`). Audit: `catalog.station_updated`. |
| `POST /api/v1/catalog/stations/{station_id}/retirement` | `catalog.administer_structure` | `preparation_stations` must be ON | Retires station using catalog's standard `RetireRequest` + `validateRetirementInput` (`request_id`, `reason`, `note`). In the same transaction, sets `menu_categories.preparation_station_id = NULL` for every category pointing to that station and records affected category IDs in audit details. Audit: `catalog.station_retired`. |

### 5.2 Category Routing (`internal/catalog`)

- **New endpoint `PATCH /api/v1/catalog/categories/{category_id}/routing`**:
  - Capability: `catalog.administer_structure`.
  - No single feature gate blocks the whole endpoint because `skip_kitchen_ticket`, `print_label`, and `preparation_station_id` correspond to three independent Store Features. Validation checks:
    - Category must exist and not be retired (`404` / `409`).
    - If `preparation_station_id != nil`, the referenced station must exist and not be retired (`404` / `409`).
    - Passing `preparation_station_id: null` explicitly unassigns the category (routes to default *"Quầy chung"*). When `preparation_stations` is OFF and the Category form hides the Station selector, the client preserves the category's existing `preparation_station_id` unchanged rather than overwriting it with `null`.
  - Request body: `{ request_id, preparation_station_id: uuid | null, skip_kitchen_ticket: bool, print_label: bool }`.
  - Response: `{ category_id, preparation_station_id, station_name, skip_kitchen_ticket, print_label }`.
  - Audit event: `catalog.category_routing_changed` (before/after values).
  - Existing `PATCH /catalog/categories/{category_id}/details` remains completely untouched (zero breaking change).
- **Updated Management Menu Projection (`GET /api/v1/catalog/management-menu`)**:
  - `ManagementCategoryResponse` adds `preparation_station_id` (`*uuid.UUID`), `station_name` (`*string`), `skip_kitchen_ticket` (`bool`), `print_label` (`bool`).

### 5.3 Sales & Preparation Projections

- **`PreparationUnitResponse`** (`internal/sales/dto.go`, used in `ServiceSessionResponse` and `CompletedSaleResponse`):
  - Adds `station_name` (`*string`), `skip_kitchen_ticket` (`bool`), `print_label` (`bool`).
- **`QueueUnitResponse`** (`internal/preparation/dto.go`, used in `GET /api/v1/preparation/queue`):
  - Adds `station_name` (`*string`), `skip_kitchen_ticket` (`bool`), `print_label` (`bool`).
- **Optional station filter on `GET /api/v1/preparation/queue`**:
  - Supports `?station=<station_name>` (exact trimmed match; special sentinel `?station=__unassigned__` returns units with `station_name IS NULL`). Omitting `station` returns all active units as today.
- **Audit area mapping**:
  - Verify `apps/server/internal/audit/areas.go` classifies all `catalog.station_*` and `catalog.category_routing_changed` events under the `catalog` audit area.

---

## 6. Printing Architecture (`apps/web/src/lib/printing/`, ADR-088 & ADR-090)

### 6.1 Extended Types & Transport Contract

```typescript
export type PrintPaperSize =
  | "80mm"
  | "58mm"
  | "a4"
  | "label_50x30"
  | "label_40x30";

export type PrintDocumentKind =
  | "report"
  | "handover"
  | "kitchen_ticket"
  | "cup_label";

export interface PrintDocument {
  id: string;
  title: string;
  defaultPaper: PrintPaperSize;
  kind?: PrintDocumentKind;
  /** Logical station target for future hardware/API routing (e.g., "Quầy Cà phê"). */
  stationName?: string | null;
  /** Hint for hardware ESC/POS transports to emit auto-cut (GS V) after this document. */
  cutAfter?: boolean;
  blocks: readonly PrintBlock[];
}
```

Two new `PrintBlock` variants join the existing union (all existing report/handover blocks remain unchanged):

1. **`PrintTicketItemsBlock`** (`type: "ticket-items"`):
   - Items: `{ quantity: number; itemName: string; sizeName?: string | null; modifiers: readonly string[]; note?: string | null; badge?: "REMAKE" | "CANCELLED" }[]`
   - Styled specifically for rapid kitchen/bar reading: large bold `2× Cà phê sữa (L)`, indented modifier line, boxed/highlighted preparation note, high-contrast `REMAKE` / `HỦY` tag.
2. **`PrintLabelBlock`** (`type: "cup-label"`):
   - Fields: `{ serviceBadge: string; indexText: string; timeText: string; itemName: string; sizeName?: string | null; modifiersText?: string | null; note?: string | null; priceText?: string | null; isRemake?: boolean }`
   - Fixed-dimension sticker box with strict overflow protection (`overflow: hidden`, line-clamped details) so one sticker can never bleed onto a second physical label.

`PrintTransport` and `PrintService` gain batch printing:

```typescript
export interface PrintTransport {
  readonly id: string;
  readonly supportedPapers: readonly PrintPaperSize[];
  print(doc: PrintDocument, options: PrintOptions): Promise<void>;
  printBatch(docs: readonly PrintDocument[], options: PrintOptions): Promise<void>;
}
```

- `print(doc, options)` delegates to `printBatch([doc], options)` (or keeps single-doc fast path).
- **Future hardware transport compatibility**: an ESC/POS or printer-API transport simply iterates `docs`, looks up the target printer from `doc.stationName`, sends bytes, and emits `GS V` when `doc.cutAfter` is true.

### 6.2 `BrowserPrintTransport` Behavior for Multi-Document Jobs

- **Supported papers**: `["80mm", "58mm", "a4", "label_50x30", "label_40x30"]`.
- **Empty batch**: `printBatch([])` resolves immediately as a no-op without calling `window.print()`.
- **Thermal batch (`80mm`, `58mm`)**:
  - Renders all `docs` sequentially inside `#open-pos-print-root` within **one** `window.print()` call.
  - Between consecutive documents (`i < docs.length - 1`), renders a visual thermal cut line (`✂ - - - - - - - - - -`) and CSS `break-after: page` / `page-break-after: always`.
  - `@page` width is `80mm` (printable content `72mm`, `margin: 4mm`) or `58mm` (printable content `50mm`, `margin: 3mm`). Height measures the rendered document(s) cleanly so Chrome does not clip multi-ticket batches.
- **Cup Label batch (`label_50x30`, `label_40x30`)**:
  - `@page { size: 50mm 30mm; margin: 0; }` (or `40mm 30mm; margin: 0;`).
  - Each `PrintDocument` renders as an exact `50mm × 30mm` (or `40mm × 30mm`) page box with `break-after: page` (omitted on the final sticker to prevent a trailing blank sticker!).

### 6.3 Pure Kitchen Ticket Builder (`apps/web/src/lib/printing/builders/kitchen-ticket.ts`)

`buildKitchenTicketDocuments(input: KitchenTicketBuildInput): PrintDocument[]`

- **Inputs**:
  - `units`: list of preparation units (from an `Order`, a `Remake`, a `Cancellation`, or a KDS ticket).
  - `context`: `"NEW_ORDER" | "ADD_ON" | "REMAKE" | "CANCELLATION"`.
  - `isReprint`: `boolean` (appends `[IN LẠI]` badge when `true`).
  - `splitByStation`: `boolean` (driven by Store Feature `preparation_stations`).
  - `stationOrder`: optional ordered list of active station names by `display_order` (used to sort tickets deterministically; unassigned `"Quầy chung"` always sorts last).
  - `serviceMode`: `"DINE_IN" | "TAKEAWAY"`, `serviceNumber`, `tableNames`, `actorName`, `occurredAt`, optional `reasonLabel` (for `REMAKE` / `CANCELLATION`), `paper`: `"80mm" | "58mm"`.
- **Rules**:
  1. Filter out every unit where `skipKitchenTicket === true`. If 0 remain, return `[]`.
  2. Partition units:
     - If `splitByStation === true`: group by `unit.stationName?.trim() || "Quầy chung"`. Sort groups by `stationOrder`, then alphabetically (`vi`), with `"Quầy chung"` last.
     - If `splitByStation === false`: single group with `stationName = null`.
  3. Within each group, consolidate identical units sharing `(itemName, sizeName, sortedModifiersKey, preparationNote, priority)` into `{ quantity, ... }` while preserving first-seen order. Units differing in any modifier or note remain distinct lines.
  4. Build 1 `PrintDocument` per group (`kind: "kitchen_ticket"`, `stationName`, `cutAfter: true`):
     - **Banner/Title**:
       - `NEW_ORDER`: `PHIẾU BẾP`
       - `ADD_ON`: `GỌI THÊM`
       - `REMAKE`: `★ LÀM LẠI (ƯU TIÊN)`
       - `CANCELLATION`: `✕ HỦY MÓN`
       - Prefix/tag `[IN LẠI]` when `isReprint === true`.
       - High-contrast Station banner (inverted black background / white bold text) when `splitByStation === true` (e.g., `QUẦY CÀ PHÊ`) + ticket counter `1/3`, `2/3`, `3/3` whenever `groups.length > 1`.
     - **Service header**: Prominent **`BÀN 05 · #12`** (or **`MANG ĐI · #12`**), time `HH:mm`, staff name, and reason note (for `REMAKE` / `CANCELLATION`).
     - **Body**: `ticket-items` block + summary footer `Tổng: X món`.

### 6.4 Pure Cup Label Builder (`apps/web/src/lib/printing/builders/cup-label.ts`)

`buildCupLabelDocuments(input: CupLabelBuildInput): PrintDocument[]`

- **Inputs**:
  - `units`: list of preparation units (each carrying optional `unitPriceVnd?: number | null`, populated on POS from `Check.charge_allocations` and omitted on KDS).
  - `serviceMode`, `serviceNumber`, `tableNames`, `occurredAt`, `paper`: `"label_50x30" | "label_40x30"`, `showPrice`: `boolean`, `includeTerminalStates`: `boolean` (default `false` so cancelled/wasted units are skipped when printing an order).
- **Rules**:
  1. Filter to `unit.printLabel === true` (and exclude `CANCELLED`/`WASTED` unless explicitly printing a single targeted unit). If 0 remain, return `[]`.
  2. **1 `PreparationUnit` = 1 `PrintDocument`** (`kind: "cup_label"`, `stationName: unit.stationName ?? null`, `cutAfter: true`). No quantity grouping.
  3. Number sequentially `1/N` .. `N/N` over the filtered label list (non-labeled food items do not inflate `N`).
  4. Layout per sticker:
     - Top row: `#12 · Bàn 05` (or `#12 · Mang đi`) on left; **`1/3 · 14:05`** on right (plus `LÀM LẠI` badge if `priority === "REMAKE"`).
     - Main line (bold, largest): `ItemName (SizeName)` (omits parentheses if no size).
     - Detail block (compact, max 2–3 lines with ellipsis): comma-joined modifier option names + `Ghi chú: ...` if present.
     - Bottom line (only when `showPrice === true && unitPriceVnd != null`): formatted VND price (e.g., `35.000₫`).

---

## 7. Frontend UI Flows

### 7.1 Store Features (`/manage/settings`)
- `StoreFeaturesSection` renders the 3 new toggles with clear Vietnamese descriptions and safe off-warnings explaining that configuration and historical data are preserved.

### 7.2 Catalog Management (`/manage/menu`)
- **Station Manager Modal** (visible only when `preparation_stations` is ON):
  - Triggered by a **"Quầy pha chế"** button in the Menu Management toolbar.
  - Lists active stations ordered by `display_order`, allows creating a station (`name`, `display_order`), editing name/order inline or in sub-form, and retiring a station (confirm dialog warns how many categories will move back to *"Quầy chung"*).
- **Category Create/Edit Dialog**:
  - Adds a **"Chế biến & In ấn"** section showing only controls whose Store Feature is ON:
    - `preparation_stations` ON → Select **"Quầy chế biến"** (`Quầy chung (chưa gán)` + active stations).
    - `kitchen_ticket_printing` ON → Switch **"Bỏ qua in phiếu bếp"** (default OFF, helper text: *"Bật cho nước đóng chai, đồ lấy sẵn ở quầy"*).
    - `cup_label_printing` ON → Switch **"In tem dán ly"** (default ON, helper text: *"Tắt cho đồ ăn như bánh mì, bánh ngọt"*).
  - Integrated into `save-plan.ts` as a `category.routing` step calling `PATCH /catalog/categories/{id}/routing`.

### 7.3 Per-Device Print Preferences (`/settings`, `localStorage`)
- Stored in `localStorage` via `usePreferencesStore` / `PrintService` (independent per device):
  - `kitchenAutoPrint`: `"off" | "kitchen" | "label"` (default `"off"`).
  - `kitchenPaper`: `"80mm" | "58mm"` (default `"80mm"`).
  - `labelPaper`: `"label_50x30" | "label_40x30"` (default `"label_50x30"`).
  - `labelShowPrice`: `boolean` (default `false`).
- In `SettingsView`, a **"In phiếu bếp & Tem (Thiết bị này)"** section appears whenever `kitchen_ticket_printing` OR `cup_label_printing` is ON:
  - Only shows options relevant to enabled Store Features.
  - Includes **"In thử phiếu bếp"** (prints a 2-station sample batch when `preparation_stations` is ON, or 1 combined sample when OFF) and **"In thử tem"** (prints 2 sample labels `1/2`, `2/2`) so cashiers can calibrate browser printer settings once.
  - Note: If the active auto-print feature is later turned off store-wide, the client silently falls back to `"off"` without clearing the saved preference.

### 7.4 POS Terminal (`/pos` — Takeaway & Dine-in)
- **On `SubmitOrder` success** (both takeaway checkout submit and dine-in "Gửi bếp"):
  - Identify the newly submitted `Order` (distinguishing `NEW_ORDER` when `session.orders.length === 1` vs `ADD_ON` when `session.orders.length > 1`) and its units.
  - If `kitchenAutoPrint === "kitchen"` and `kitchen_ticket_printing` is ON → automatically invoke `printService.printBatch(kitchenDocs, kitchenPaper)` (no-op if 0 printable units).
  - If `kitchenAutoPrint === "label"` and `cup_label_printing` is ON → automatically invoke `printService.printBatch(labelDocs, labelPaper)` (no-op if 0 printable units).
  - Show a non-blocking **post-submit action bar/toast** with 1-tap buttons for enabled print types:
    - **"In phiếu bếp"** (when split into multiple stations, provides quick trigger to print all + optional station picker to print 1 specific station).
    - **"In tem (N)"** (disabled/hidden if `N === 0`).
- **Active Session / Pending Orders panel**:
  - Each submitted `Order` displays **"In lại phiếu bếp"** (`isReprint: true`, supports all stations or a single station) and **"In lại tem"** buttons when the corresponding Store Feature is ON.
- **On `Cancellation`** (POS or KDS):
  - When `kitchen_ticket_printing` is ON, offers a 1-tap **"In phiếu hủy bếp"** button (and auto-prints if `kitchenAutoPrint === "kitchen"`), producing a `CANCELLATION` ticket routed to the cancelled unit's snapshotted `station_name`.

### 7.5 Preparation Queue (`/kds`)
- **Station Filter Bar (`BA-3`)** (when `preparation_stations` is ON):
  - Appears above the board columns: **"Tất cả quầy"** + each active station (plus *"Quầy chung"* when unassigned units exist in the queue), showing live active unit counts per station.
  - Works smoothly alongside the existing `CategoryFilterBar` (or scopes categories to the selected station).
- **Ticket & Unit Reprint Controls**:
  - When `kitchen_ticket_printing` is ON: each KDS ticket card gets a compact **"In phiếu"** button (`isReprint: true`, printing the ticket's units respecting the current station filter or full ticket).
  - When `cup_label_printing` is ON: each KDS ticket card gets **"In tem"** (all printable units on that ticket) and each unit row gets a small **"In 1 tem"** icon button for replacing a torn/damaged sticker (price omitted per ADR-024).
- **On `Remake` success**:
  - When `kitchen_ticket_printing` is ON: offers 1-tap **"In phiếu làm lại"** (or auto-prints if `kitchenAutoPrint === "kitchen"`) with `context: "REMAKE"`.
  - When `cup_label_printing` is ON: offers 1-tap **"In tem làm lại"** for the newly created replacement unit.

---

## 8. Error Handling & Edge Cases

1. **All items in an order skip kitchen ticket** (e.g., customer orders only 2 bottled waters): auto-print silently does nothing; clicking manual "In phiếu bếp" shows an informative toast *"Đơn này không có món cần in phiếu bếp"*.
2. **All items in an order disable cup labels** (e.g., customer orders only banh mi): auto-print silently does nothing; clicking manual "In tem" shows *"Đơn này không có món cần in tem"*.
3. **Browser print failure or user clicks Cancel in print dialog**: caught gracefully around `printService.printBatch`, never reverts `SubmitOrder` / `Remake` / `Cancel`, and cleans up `#open-pos-print-root` via `afterprint` + fallback timer.
4. **Station retired while orders are active**: existing `preparation_units` retain their snapshotted `station_name` for active KDS tickets and reprints; categories previously assigned to that station have `preparation_station_id` cleared to `NULL` so future orders route cleanly to *"Quầy chung"*.
5. **Multi-round dine-in orders**: submitting round 2 prints ONLY the units belonging to the newly created `Order` (labeled `GỌI THÊM`), never reprinting round 1.
6. **Guest QR orders confirmed by staff**: go through `Commit` + `Submit` on the POS, so station/print snapshots and printing triggers work identically to staff-entered dine-in orders.

---

## 9. Testing & Verification Plan

### Backend (Go Integration & Unit Tests)
1. **Migration & Store Features**: verify `000032` seeds all 3 Store Features as `false`, enforces active-name uniqueness on `preparation_stations`, and backfills defaults on existing `menu_categories`, `committed_items`, `preparation_units`.
2. **Stations CRUD & Retire (`internal/catalog`)**:
   - Create, update, retire idempotency (`request_id`), duplicate active name rejection (`409`), creating a new station with the same name as a retired station succeeds, RBAC (`catalog.administer_structure` required), `preparation_stations` feature gate (`409 FEATURE_DISABLED` when OFF), and Audit Events recorded in the same transaction.
   - Retiring a station clears `preparation_station_id` on assigned categories atomically.
3. **Category Routing (`internal/catalog`)**:
   - `PATCH /catalog/categories/{id}/routing` updates `preparation_station_id`, `skip_kitchen_ticket`, `print_label`; rejects retired/unknown station; allows `null` to unassign; writes `catalog.category_routing_changed` audit event; returns updated fields in `GET /catalog/management-menu`.
4. **Snapshots & Preparation Queue (`internal/sales`, `internal/preparation`)**:
   - `Commit` → `Submit` snapshots `station_name`, `skip_kitchen_ticket`, `print_label` onto `committed_items` and `preparation_units`.
   - Subsequent station rename/retire or category routing edit does **not** alter previously submitted units.
   - `Remake` preserves `station_name`, `skip_kitchen_ticket`, `print_label` from the wasted unit.
   - `GET /preparation/queue?station=<name>` and `?station=__unassigned__` filter accurately; response contains zero financial fields.

### Frontend (Vitest Unit & Component Tests)
1. **`buildKitchenTicketDocuments`**:
   - Splits 4-item order (*Cà phê sữa*, *Nước cam*, *Bánh mì*, *Cà phê đen*) into 3 tickets (`1/3`, `2/3`, `3/3`) ordered by station `display_order`, consolidating identical items and keeping items with different modifiers/notes separate.
   - Produces 1 combined ticket when `splitByStation: false`.
   - Skips `skipKitchenTicket: true` units; returns `[]` when all skipped.
   - Formats `NEW_ORDER`, `ADD_ON`, `REMAKE`, `CANCELLATION`, and `[IN LẠI]` headers accurately.
2. **`buildCupLabelDocuments`**:
   - Emits 1 doc per `PreparationUnit` with `printLabel: true`, skips `printLabel: false` and `CANCELLED`/`WASTED` units, numbers `1/N`..`N/N`.
   - Includes price only when `showPrice: true` AND `unitPriceVnd != null`.
3. **`BrowserPrintTransport.printBatch`**:
   - Generates correct `@page` rules for `80mm`, `58mm`, `label_50x30`, `label_40x30`.
   - Inserts cut dividers + `page-break` between tickets, avoids trailing blank page on labels, escapes untrusted HTML, and cleans up DOM/styles after `afterprint`.
4. **UI Component Tests**:
   - `StoreFeaturesSection` renders and toggles the 3 new features.
   - `SettingsView` persists `kitchenAutoPrint`, `kitchenPaper`, `labelPaper`, `labelShowPrice` to `localStorage` and respects enabled Store Features.
   - `KdsView` filters tickets by Station when `preparation_stations` is ON and invokes print callbacks for ticket / order labels / single-unit label.

---

## 10. Architecture Decision Record (`ADR-090`)

Record **ADR-090** in `spec/decisions.md` during implementation:
- Preparation Stations belong to `internal/catalog` (no separate `stations` slice), while `committed_items` and `preparation_units` snapshot `station_name`, `skip_kitchen_ticket`, and `print_label` at `Commit` / `Submit` / `Remake` without introducing any monetary columns into Preparation (`ADR-024`).
- `apps/web/src/lib/printing/` (`ADR-088`) extends `PrintTransport` with `printBatch` and `PrintDocument` routing hints (`stationName`, `cutAfter`) plus `58mm`, `label_50x30`, and `label_40x30` paper sizes so `BrowserPrintTransport` (`window.print()`) serves today's single-POS workflow while future ESC/POS or printer-API transports plug in without modifying POS/KDS callers.
