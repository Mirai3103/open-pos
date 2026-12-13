# Design Specification: Sales history and Audit history (Phase 09a)

**Status:** delivered (2026-12-13)
**Ticket:** [Phase 09, post-Shift corrections and Audit history](../../backlog/phase-09-post-shift-corrections-and-audit.md)
**Packages:** `internal/sales` (list read), new read-only slice `internal/audit`, one
migration (audit link),
`sql/queries/sales.sql`, new `sql/queries/audit.sql`, `apps/web/src/features/history`,
`spec/decisions.md`, `ROADMAP.md`, the Phase 09 ticket

---

## 1. Purpose

Phase 09 is split. This spec, **09a**, delivers its two read surfaces. **09b**, the
Post-Shift Payment Correction (its record, reason catalog and Manager Approval), is
deferred by operator decision (2026-12-12) and keeps the ticket open.

Two things the cafe cannot do today.

1. **Look up a bill that has already been sold.** A customer comes back ("tôi trả rồi
   mà?"), or the Manager wants to see today's sales. The backend can only return one
   Completed Sale by id (`GET /sales/completed-sales/{id}`); nothing lists or searches
   them. The `/history` screen ("Lịch sử") is a placeholder with fake numbers
   (`features/history/components/history-view.tsx`).
2. **See who did what.** Every mutation already writes an Audit Event in its own
   transaction (ADR-048), about seventy business event types plus each slice's
   `*.authorization_denied`. The only read is
   `GET /catalog/audit-events`: catalog prefix only, newest 100, no filter by staff,
   time or bill, and no screen uses it. A Manager who wants to know "who cancelled the
   items on this bill" or "who refunded today" has no way to ask.

### Goals

1. **Đơn đã bán** tab: list and search Completed Sales; open one to see its whole
   detail. Cashier sees the current Shift's sales only; Manager sees any period.
2. **Nhật ký** tab, Manager only: browse Audit Events filtered by time, staff, area of
   work and event type, newest first, and open one to see its details.
3. From a sale's detail, a Manager can jump to **that bill's Nhật ký**: every Audit Event
   about its Service Session, including Sessions merged into it.

### Non-goals

- Post-Shift Payment Correction (09b).
- Void, Refund or Comp buttons on the history screen. The prototype
  (`docs/design-system/pos-cafe/pages/history.html`) has Void and Refund modals; Void
  after closure is exactly 09b, and post-sale Refund/Comp already have their own flows.
- K80 reprint. It waits on the receipt boundary in
  [`open-questions.md`](../../backlog/open-questions.md).
- Export (CSV, PDF), reports, charts, revenue totals by period. The closed-Shift reads
  (`/shifts/closed`) already own money-by-Shift.
- Closed-Shift browsing on the web. The backend serves it; it is a separate web slice.
- Barista history. The KDS already shows preparation history; Barista gets neither tab.
- Recording sign-in, sign-out or failed sign-in as Audit Events (operator, 2026-12-13: later).

### Anti-goals

- **A role-dependent leak.** A Cashier or Barista must never reach any Audit Event, and a
  Cashier must never list a sale outside the current Shift. A leak here is a privacy
  defect, not a bug.
- **A history that rewrites.** Both reads are read-only. Nothing in this phase updates a
  Completed Sale, a Payment or an existing Audit Event's meaning.

---

## 2. Decisions taken in the conversation

- Scope: history and audit now; correction later (operator, 2026-12-12).
- Two tabs on `/history`: "Đơn đã bán" (Cashier and Manager) and "Nhật ký" (Manager only).
- Cashier: current Shift only. Manager: any period, a window of at most 31 days at a
  time, like the closed-Shift list.
- Nhật ký filters: time range, staff member, area of work.
- A sale's detail has "Xem nhật ký của đơn này" for a Manager.

---

## 3. Approaches considered

### 3.1 Linking an Audit Event to a bill

`audit_events` has `event_type, actor_id, session_id (staff access session), details JSONB,
occurred_at` and no business target. Sales events put `service_session_id` in `details`;
payment events carry only `check_id`; preparation events carry unit ids.

| Approach | Trade-off |
| --- | --- |
| **A. A nullable `service_session_id` column on `audit_events`**, filled when the event concerns one Service Session (by a database trigger, §5.2), backfilled best-effort for existing rows, indexed. | One migration. Query is an index lookup. A guard test fails when a new event type cannot be resolved. |
| B. Resolve at read time: collect the Session's check, payment, unit, refund ids and match them against `details` keys. | No schema change, but slow (JSON scans over the whole table), and every future event type silently drops out of the bill view unless its details happen to use a recognised key. |
| C. No per-bill link. | Drops goal 3, which the operator approved. |

**Chosen: A.** It is the only one whose correctness does not depend on the shape of
free-form JSON, and it is the shape Phase 10 and 09b will want too.

### 3.2 Totals in the sales list

A Check's charge is derived, never stored (spec 5B): allocations × unit price minus
adjustments, with Payments, Voids and Refunds on top.

| Approach | Trade-off |
| --- | --- |
| **A. Aggregate in SQL at read time**, per listed sale, the way `GetShiftReconciliationTotals` already does. | One heavier query; a page is at most 50 sales, so cost is bounded. No new stored fact. |
| B. Store summary columns on `completed_sales` at closure. | Fast list, but duplicates derived money, needs a backfill, and post-sale Comp/Refund would have to update a row that ADR-041 says is immutable. |

**Chosen: A.**

### 3.3 Where the audit read lives

| Approach | Trade-off |
| --- | --- |
| **A. A new read-only slice `internal/audit`** that owns `GET /audit-events` and reads `audit_events` plus `staff_identities` for names. | Clean owner for a cross-cutting read; imports no other slice. |
| B. Generalise `GET /catalog/audit-events`. | Catalog would own every slice's history; wrong owner. |

**Chosen: A.** `GET /catalog/audit-events` is unused by the web and is removed in this
phase, with its handler, DTO and query (superseded by `/audit-events`).

### 3.4 Role-shaped audit projection

The ticket requires the spec to fix "one projection with fields elided, or distinct
per-role projections". **Neither: the audit read has exactly one caller role.** It
requires `audit.inspect`, which only Manager holds, and returns one projection. Cashier
and Barista operational history is the Completed Sales list (Cashier, current Shift) and
the KDS (Barista), both of which already exclude what those roles may not see. There is
no per-role field elision to get wrong. Recorded as a new ADR (§9).

---

## 4. Server: Completed Sales list

### 4.1 Route

`GET /sales/completed-sales` — requires `sales.operate`. Read-only, repeatable-read
transaction with authority reloaded inside it (ADR-048), like every read.

Query parameters:

| Param | Meaning |
| --- | --- |
| `completed_from`, `completed_to` | Half-open `[from, to)` window on `completed_at`, at most 31 days. Required for a Manager. |
| `q` | Optional. Matches a Service Number by prefix (case-insensitive) or a Table name (normalized, contains). |
| `method` | Optional. `CASH` or `MANUAL_QR`: sales with at least one non-voided Payment of that method. |
| `completed_by` | Optional staff identity id. |
| `limit` | 1–100, default 50. |
| `cursor` | Opaque keyset cursor on `(completed_at DESC, id DESC)`, bound to the window and filters it was minted for, same rules as the closed-Shift cursor (`internal/shift/history.go`). |

### 4.2 Scope by role

- Caller **holds `audit.inspect`** (Manager): the window applies as given.
- Caller **does not** (Cashier): results are restricted to sales whose Service Session
  belongs to the **active Sales Shift** (OPEN or CLOSING, `GetActiveSalesShift`). The
  window params are optional for this caller and, if given, narrow further. No active
  Shift → an empty page, not an error. The restriction is applied in SQL, not by
  filtering rows after the fact.

The response tells the client which scope it got (`scope: "ALL" | "CURRENT_SHIFT"`), so
the UI can say "Đơn trong ca hiện tại" without guessing from capabilities.

### 4.3 Row shape

One row per Completed Sale:

- `id`, `service_session_id`, `service_number`, `service_mode`
- `table_names`: names of the Tables the Session was assigned to (dine-in; empty for
  takeaway), in assignment order
- `completed_at`, `completed_by` `{id, display_name}`
- `sales_shift_id`
- `item_count`: committed quantity across the sale
- `charge_vnd`: final corrected charge across its Checks
- `paid_vnd`: valid (non-voided) Payments applied
- `refunded_vnd`: completed Refunds, live and post-sale
- `methods`: distinct methods of valid Payments
- `has_corrections`: true when the sale has any Payment Void, Refund, Comp or post-sale
  Charge Adjustment, so the list can mark it

The money terms must agree with `LoadCompletedSale` for the same sale; an integration
test asserts this on a sale with a split, a void, a comp and a refund.

### 4.4 Detail

`GET /sales/completed-sales/{id}` is unchanged in shape. Its authorization stays
`sales.operate` with no Shift restriction: a Cashier initiating a later-Shift Refund
with Manager approval must be able to open the old sale. *(Builder's call on whether
to tighten it is not open: leave it.)*

The response gains nothing; the "Xem nhật ký" link uses its `service_session_id`.

---

## 5. Server: audit link (migration)

### 5.1 Schema

One migration, `000025_add_audit_service_session.sql`:

- `ALTER TABLE audit_events ADD COLUMN service_session_id UUID NULL REFERENCES service_sessions(id) ON DELETE RESTRICT`
- Index `(service_session_id, occurred_at DESC, id DESC) WHERE service_session_id IS NOT NULL`
- Index `(actor_id, occurred_at DESC, id DESC)`
- Index `(occurred_at DESC, id DESC)` replacing `idx_audit_events_occurred_at` if the
  builder finds the tie-breaker needed for keyset paging.
- **Backfill**, best effort, in the same migration: one `UPDATE` through the resolver
  function of §5.2. Rows that resolve to nothing stay NULL; the migration never fails on
  a dangling id.

### 5.2 Write path

*Amended 2026-12-13 while planning:* setting the column from Go would touch about 280
`AuditRecord` construction sites in sales and preparation, plus three batch inserts, and a
missed site fails silently. The column is filled **in the database** instead:

- One SQL function, `audit_event_service_session(details jsonb) RETURNS uuid`, resolves
  the Session from the details, first match wins: `service_session_id`,
  `surviving_service_session_id`, `into_service_session_id`, then a Check
  (`check_id`, `surviving_check_id`, `source_check_id`) → `checks.service_session_id`,
  then `payment_id` → payment's Check, `refund_id` → refund's Check,
  `order_draft_id` → draft's Session, then a unit (`preparation_unit_id`, `unit_id`) →
  order item → Order → Session. Unknown or missing ids resolve to NULL, never an error.
  The builder confirms each key's table by reading the structs.
- A `BEFORE INSERT` trigger on `audit_events` sets `service_session_id` from that function
  when the inserted row leaves it NULL. The backfill (§5.1) is one `UPDATE` through the
  same function. No Go writer changes.
- A Session Merge event resolves to the **surviving** Session (its key comes first); the
  absorbed Session's earlier events keep the absorbed id. §6.1 handles the join.
- **Guard test:** an integration test drives one full dine-in sale (start, draft, commit,
  split, pay cash and QR, void a payment, submit, KDS transitions, comp, refund, close) and
  a Session Merge, and asserts every row the sales and preparation slices produced
  (the `sales` and `preparation` areas of §6.4), except an explicit allow-list, has
  `service_session_id` set to the right Session. A new event type whose details carry no
  recognised key fails this test, and the fix is to add the key to its details.

The column is a navigation aid, not a business fact: it is never used to authorise or
compute money.

---

## 6. Server: `internal/audit` slice

### 6.1 Route

`GET /audit-events` — requires `audit.inspect`. Read-only, repeatable-read, authority
reloaded inside the transaction. A read denial is audited the way other slices'
`ExecuteRead` policy does.

| Param | Meaning |
| --- | --- |
| `occurred_from`, `occurred_to` | Half-open window, at most 31 days. Required unless `service_session_id` is given. |
| `actor_id` | Optional staff identity id. |
| `area` | Optional, repeatable. One of `sales`, `shift`, `preparation`, `catalog`, `staff`, `inventory`, `tables`, `store`, `other`. Resolved to a list of event types through the area map (§6.4) and queried as `event_type = ANY(...)`. |
| `event_type` | Optional exact type. |
| `service_session_id` | Optional. Events of that Session and of every Session merged into it (`session_merges`), any time. |
| `limit`, `cursor` | 1–100, default 50; keyset on `(occurred_at DESC, id DESC)`, cursor bound to the filters. |

### 6.2 Row shape

- `id`, `event_type`, `area` (derived from the prefix), `occurred_at`
- `actor` `{id, display_name}` or null (`actor_id` is nullable in the schema; today every
  row has one, but the read must not assume it)
- `staff_session_id`
- `service_session_id` and, when set, `service_number` (joined) so a row can say which
  bill
- `details`: the stored JSON, verbatim

Plus a small facet so the filter can offer staff names: `GET /audit-events/actors`
returns the staff identities (id, display name) that appear as actors, all time. *(The
builder may instead reuse the staff list the Manager already loads; either is fine.)*

### 6.3 What may appear

Every Audit Event, including `*.authorization_denied` (a command refused, for example a
wrong Manager PIN on an approval). Sign-in, sign-out and failed sign-in are **not**
recorded today (`internal/auth` writes no Audit Event) and this phase does not add them.
Details are
returned verbatim because only a Manager can call this, and ADR-048 already guarantees
no PIN, no approver login code and no credential is ever written into `details`. A test
scans every event a full integration run produced and asserts no value matching a PIN
or a login code of the seeded staff appears in any `details`.

### 6.4 Areas

Event types are not prefixed by slice: most are upper-case business names
(`CASH_PAYMENT_RECORDED`, `PREPARATION_UNIT_ADVANCED`, `SALES_SHIFT_OPENED`), catalog
events are dotted (`catalog.item.repriced`), and each slice's denial is
`<slice>.authorization_denied`. Some types are written by more than one slice
(`CHECK_SETTLED`, `CHECK_CHARGE_ADJUSTED` also come from preparation). Stored types are
never renamed.

`internal/audit` owns a hand-kept map from event type to area, by **business meaning**,
not by the writing slice:

| Area | Label | Types |
| --- | --- | --- |
| `sales` | Bán hàng | Service Session, Order Draft, Order, Check, Payment, Payment Void, Refund, Comp, checkout recovery, round withdrawal, table assignment (`TABLE_ASSIGNMENT_*`), `CHECK_SETTLED` and `CHECK_CHARGE_ADJUSTED` whoever writes them; `sales.authorization_denied` |
| `shift` | Ca & quỹ | `SALES_SHIFT_*`, `SHIFT_*`, `CASH_MOVEMENT_RECORDED`; `shift.authorization_denied` |
| `preparation` | Pha chế | `PREPARATION_*`; `preparation.authorization_denied` |
| `catalog` | Thực đơn | `catalog.*` |
| `staff` | Nhân viên | `STAFF_*`; `staff.authorization_denied` |
| `inventory` | Kho | `INVENTORY_*`; `inventory.authorization_denied` |
| `tables` | Bàn | `TABLE_CREATED`, `TABLE_RENAMED`, `TABLE_AVAILABILITY_CHANGED`; `tables.authorization_denied` |
| `store` | Cửa hàng | `STORE_*`, `features.*`, `store.authorization_denied` |
| `other` | Khác | anything unmapped |

Each row in the response carries its `area`. A Go unit test asserts every event-type
constant the server declares (the builder chooses how to enumerate them; a registry
list in `internal/audit` that each slice's constants are checked against is fine) maps
to an area other than `other`. Test-only types (`PROBE_DONE`, `probe.*`) are exempt.

---

## 7. Web: `/history`

### 7.1 Layout

`/history` becomes two tabs, child routes like `/manage`:

- `/history` → **Đơn đã bán** (guard: `sales.operate`)
- `/history/audit` → **Nhật ký** (guard: `audit.inspect`; tab hidden without it)

The `/history` nav entry and route have no capability guard today, so Barista sees
them. Add `requireAnyCapability(["sales.operate"])` to the route and the same filter to
the nav item.

```
┌ Lịch sử ───────────────────────────────────────────────────────────┐
│ [ Đơn đã bán ] [ Nhật ký ]                                          │
│ Hôm nay ▾  [ Tìm mã đơn / bàn…      ]  Thanh toán: Tất cả ▾  NV ▾   │
│─────────────────────────────────────────────────────────────────────│
│ 16:45  K7Q2M9  Bàn 02        2 món  109.000đ  Tiền mặt   Lan        │
│ 16:31  P3X8A1  Mang về       1 món   45.000đ  VietQR     Lan   ↩    │
│ …                                              [ Xem thêm ]          │
└─────────────────────────────────────────────────────────────────────┘
```

### 7.2 Đơn đã bán

- Manager: period picker (Hôm nay, Hôm qua, 7 ngày, chọn ngày; max 31 days), search,
  method filter, staff filter. Cashier: a fixed "Ca hiện tại" label instead of the
  period picker (the server's `scope` drives it), search and method filter.
- Rows as sketched; a mark (↩) when `has_corrections`. "Xem thêm" pages with the
  cursor.
- Click a row → a side sheet with the sale's detail from the existing by-id read:
  header (number, tables, time, cashier), items with modifiers, per-Check charge,
  payments (method, amount, QR transaction reference), voids, comps, refunds, and the
  preparation timeline. A Manager sees **Xem nhật ký của đơn này**, which opens the
  Nhật ký tab filtered by that Session.
- Empty states: "Chưa có đơn nào trong ca này" / "Không có đơn phù hợp".

### 7.3 Nhật ký

- Filters: period (same picker), staff, area (chips from §6.4: Bán hàng, Ca & quỹ, Pha
  chế, Thực đơn, Nhân viên, Kho, Bàn, Cửa hàng), and, when arrived from a sale, a
  removable "Đơn K7Q2M9" chip.
- Row: time, staff name, Vietnamese label of the event, bill number when linked. Click →
  expands to show `details` as labelled key/value pairs: `*_vnd` formatted as money,
  timestamps local, ids shortened with copy, nested arrays as sub-lists.
- Labels: a Vietnamese label map keyed by event type in `features/history`. Every type
  in the server's area map (§6.4) in the areas Bán hàng, Ca & quỹ, Pha chế and Nhân viên
  gets a label; the others may fall back to the raw type. A web unit test fails if one of
  those lacks a label; the builder decides how the web gets the server's list (a
  checked-in list kept in step by the Go test is fine).

### 7.4 Placeholder removal

The placeholder `history-view.tsx` and its fake stats go. The generated client is
regenerated (orval) after the routes land.

---

## 8. Testing

- Integration (PostgreSQL template DB): list scope by role, including "Cashier with no
  active Shift → empty" and "Cashier cannot see a sale from a closed Shift"; window
  limit; cursor stability across equal `completed_at`; every filter; money terms equal
  `LoadCompletedSale`'s.
- Integration: audit read requires `audit.inspect` (Cashier and Barista get 403 and the
  denial is audited per policy); filters; merged-Session join; cursor; the PIN scan
  (§6.3); the write-path guard test (§5.2); the backfill on a seeded pre-migration row
  set.
- Web: component tests for both tabs' filter → query mapping, Cashier vs Manager
  rendering from `scope`, the label-coverage test.
- UAT: run one shift with a dine-in sale and a takeaway. The web has no button yet for
  Check split, Comp, Refund or Payment Void: make one of each on the dine-in sale through
  the API (Swagger or `curl`), so the history and Nhật ký show corrections. Then, as
  Cashier, find both by number; as Manager, open each bill's Nhật ký and confirm the
  whole story is there with the right names; sign in as Barista and confirm `/history`
  is unreachable.

---

## 9. Records to update

- **ADR-073** (new): Audit Events carry an optional Service Session link for navigation;
  the audit read is Manager-only with one projection; Cashier operational history is the
  current-Shift Completed Sales list.
- `CONTEXT.md`: no new term expected; if the builder finds "Nhật ký" needs one, add it.
- Phase 09 ticket: split into 09a (this, with its criteria ticked) and 09b (correction,
  still `ready-for-design`). Phase 10 stays blocked by 09b.
- `ROADMAP.md`: 09a delivered when merged; 09 row reads "09a done, 09b ready-for-design".
- `docs/backlog/backend-alignment.md`: none.

---

## 10. Left to the builder

- Exact SQL for the list aggregates and the backfill, as long as §4.3 agrees with
  `LoadCompletedSale` and §5.1's order of resolution holds.
- Component structure, query hooks and the detail-sheet layout, following existing
  `features/*` patterns and the design system.
- The `/audit-events/actors` facet vs reusing the staff list.
