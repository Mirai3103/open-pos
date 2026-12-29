# Open POS Roadmap

Phases 0 through 6C are complete. The TypeScript-to-Go migration is **closed**
(ADR-047): this repository has passed its source, and every phase from 07 onward is
designed from [`CONTEXT.md`](CONTEXT.md) rather than ported from TypeScript code.

Phase **09b** is unblocked and is the next backend work to pick up. Phase **11**'s
LAN serving, single-binary packaging, Windows desktop setup, and CI/CD release half
is delivered (see [the Phase 11 packaging spec](docs/superpowers/specs/2026-12-14-phase-11-lan-packaging-and-cicd-design.md)),
and its UI half is in design/delivery as nine reviewable slices; see
[the slice sequence](docs/superpowers/specs/2026-09-21-web-frontend-slice-sequence-design.md).

---

## Where the authority lives

| Document | Job |
| --- | --- |
| [`CONTEXT.md`](CONTEXT.md) | Domain language. What a term means in the business. Binding. |
| [`spec/decisions.md`](spec/decisions.md) | Architecture decisions, including every deviation from canonical behavior. Append-only. |
| [`docs/superpowers/specs/`](docs/superpowers/specs/) | Per-phase approved designs. Frozen once approved. |
| [`docs/backlog/`](docs/backlog/) | Work not yet designed. Superseded by a spec when its phase begins. |
| [`docs/domain-rationale/`](docs/domain-rationale/) | Why `CONTEXT.md` says what it says. Historical reasoning, not authority. |
| `ROADMAP.md` | This file. Current status. The only one updated as work lands. |
| [`docs/history/MIGRATE_PLAN.md`](docs/history/MIGRATE_PLAN.md) | Historical record of the migration. Frozen. |

When `CONTEXT.md` and an implementation disagree, `CONTEXT.md` states the intent and
`spec/decisions.md` states why Go differs. An unrecorded divergence is a defect.

---

## Delivered

| Phase | Scope | Design |
| :--- | :--- | :--- |
| **0** | Echo, pgx, embedded migrations, sqlc, Watermill, validation, error envelope, Swagger | — |
| **1** | Auth and staff management | [spec](docs/superpowers/specs/2026-09-09-auth-slice-design.md) |
| **2** | Catalog, menu projections | [spec](docs/superpowers/specs/2026-09-10-catalog-slice-design.md) |
| **3** | Tables and floor layout | [spec](docs/superpowers/specs/2026-09-12-tables-slice-design.md) |
| **4** | Sales Shift, Cash Movements, Expected Cash | [spec](docs/superpowers/specs/2026-09-13-shift-slice-design.md) |
| **5A** | Service Session, table assignment, Order Draft | [spec](docs/superpowers/specs/2026-09-13-sales-session-draft-design.md) |
| **5B** | Commit, Committed Items, Checks, Charge Allocations | [spec](docs/superpowers/specs/2026-09-14-sales-commit-checks-design.md) |
| **5C** | Cash and Manual QR Payments, check split and merge, settlement | [spec](docs/superpowers/specs/2026-09-14-sales-payments-settlement-design.md) |
| **5D** | Submit, Orders, Preparation Units, Session closure, Completed Sale | [spec](docs/superpowers/specs/2026-09-15-sales-submission-closure-design.md) |
| **6A** | Preparation Queue reads and bulk transitions | [spec](docs/superpowers/specs/2026-09-16-preparation-queue-transitions-design.md) |
| **6B** | Alerts, Waste, Remake, priority, state correction | [spec](docs/superpowers/specs/2026-09-17-preparation-corrections-design.md) |
| **6C** | Cancellation, Comp, Refund, Payment Void, Shift reconciliation terms | [spec](docs/superpowers/specs/2026-09-18-preparation-financial-corrections-design.md) |
| **07** | Close and reconcile a Sales Shift | [spec](docs/superpowers/specs/2026-09-18-shift-closure-reconciliation-design.md) |
| **08** | Recover a failed or abandoned checkout | [spec](docs/superpowers/specs/2026-10-02-phase-08-checkout-recovery-design.md) |

Phase 09a, sales and audit history (delivered in `724819c`, UAT passed 2026-12-13 —
[report](docs/reports/phase-09a-uat-report.md)):
[spec](docs/superpowers/specs/2026-12-13-phase-09a-sales-history-and-audit-design.md).

Inventory Extension, outside the Core POS boundary:

| Phase | Scope | Design |
| :--- | :--- | :--- |
| **INV-1** | Ingredients, Ingredient Units, Recipes, Batch Recipes, costing, Consumption Records | [spec](docs/superpowers/specs/2026-11-25-inv-1-ingredients-recipes-costing-design.md) |
| **INV-2** | Stock ledger: Stock Receipts, Batch Productions, Stock Adjustments, Current Stock, stock card; Kho tab and KDS Nấu mẻ | [spec](docs/superpowers/specs/2026-12-01-inv-2-stock-ledger-design.md) |
| **Reports (Wave 2)** | Inventory Reports inside `internal/inventory` (`stock-movement`, `gross-profit`, `purchasing`, `shrinkage`), 5-sheet `.xlsx` export on `internal/platform/xlsx` (decimal styles), `/manage/reports/*` feature-gated tabs, `/manage/recipes?view=report` redirect, and A4 `PrintDocument` builders (ADR-089) | [spec](docs/superpowers/specs/2026-12-26-reports-inventory-design.md) |

Supporting: [PostgreSQL template integration tests](docs/superpowers/specs/2026-09-15-postgres-template-integration-tests-design.md),
[roadmap migration and closure](docs/superpowers/specs/2026-09-18-roadmap-migration-design.md).

Backend alignment BA-2, Store Profile and VietQR (delivered in `d26821c`, UAT passed 2026-12-11): [spec](docs/superpowers/specs/2026-12-08-ba-2-store-profile-vietqr-design.md).

Backend alignment BA-3, Preparation Stations, and Operational Printing Spec 1 (Kitchen Ticket Printing & Cup Label Printing, ADR-090): `preparation_stations` and category print routing inside `internal/catalog`, immutable operational snapshots across `Commit` → `Submit` → `Remake` (preserving ADR-024), `GET /preparation/queue?station=` and KDS station filtering, three independent Store Features (`preparation_stations`, `kitchen_ticket_printing`, `cup_label_printing`), per-device print preferences under `/settings`, and `ADR-088` batch printing extension (`PrintTransport.printBatch`, `58mm`, `label_50x30`, `label_40x30`, pure kitchen ticket & cup label builders): [spec](docs/superpowers/specs/2026-12-27-preparation-stations-and-kitchen-label-printing-design.md).

Operational Printing Spec 2 (Customer Bills & Payment Receipts, ADR-091): non-fiscal client-derived Pre-check (*Phiếu tạm tính*, optional offline VietQR via `qrcode.react`) and Payment Receipt (*Phiếu thanh toán*, with `[IN LẠI]` reprints on POS and `/history`) over `ADR-088` (`80mm`/`58mm`, `receipt-items` and `qr` AST blocks), Takeaway single-batch coordination alongside Spec 1 kitchen tickets, per-device receipt preferences under `/settings`, and `StoreProfile` `wifi_info` & `receipt_footer` customization (migration `000033`, excluded from `GET /store/public-profile`): [spec](docs/superpowers/specs/2026-12-27-customer-bills-and-receipt-printing-design.md).

Backend alignment BA-5, Service Session operations (delivered in `aa2355f`, UAT passed 2026-12-12): [spec](docs/superpowers/specs/2026-12-12-ba-5-service-session-operations-design.md).

Core POS Reports (Wave 1, Phase R1): read-only `reports` vertical slice with `reports.view` capability and dual-path Cashier/Manager shift handover authorization (ADR-086), zero-dependency pure-Go `internal/platform/xlsx` multi-sheet `.xlsx` export (ADR-087), `/manage/reports*` UI (Overview & Cashflow, Products & Menu, Shifts & Reconciliation, Operations & Losses), and loose-coupled `PrintDocument` + `PrintTransport` 80mm/A4 printing (ADR-088, including handover slip printing from `/shift`): [spec](docs/superpowers/specs/2026-12-26-reports-core-pos-design.md).

Open POS Launcher L2, backup and restore (`.opbak` manual/scheduled/pre-stop backups, tiered retention, secondary destination, journaled in-place restore with rollback; server `--schema-version`, ADR-078): [spec](docs/superpowers/specs/2026-12-16-launcher-l2-backup-restore-design.md).

Frontend, all under Phase 11's UI half:
[web architecture and placeholders](docs/superpowers/specs/2026-09-20-web-architecture-design.md) (delivered in `8bf00a9`),
[cashier screen prototype](docs/superpowers/specs/2026-09-20-cashier-screen-design.md),
[multi-screen suite prototype](docs/superpowers/specs/2026-09-20-pos-screens-suite-design.md),
[admin menu and topping forms](docs/superpowers/specs/2026-09-20-admin-menu-topping-forms-design.md),
[slice sequence](docs/superpowers/specs/2026-09-21-web-frontend-slice-sequence-design.md) (in review).
The first four produced the static prototype in `docs/design-system/pos-cafe/` and the
placeholder React shell. The fifth orders their replacement by API-backed screens.
[Slice 7, tables and dine-in](docs/superpowers/specs/2026-09-27-web-slice-7-tables-dine-in-design.md)
adds table sessions and dine-in ordering to the POS terminal.
[Slice 9a, availability](docs/superpowers/specs/2026-09-28-web-slice-9a-availability-design.md)
splits slice 9 into 9a (availability), 9b (catalog structure), and 9c (staff), and
ships the "Món tạm hết" tab with an atomic batch availability command (ADR-055)
and per-tab settings guards (ADR-056).
[Slice 9b, catalog structure](docs/superpowers/specs/2026-09-30-web-slice-9b-catalog-structure-design.md)
ships the "Quản lý Thực đơn & Topping" tab on the BA-1 commands, with a planned,
re-plannable multi-command form save (ADR-062).
[Slice 9c, staff administration](docs/superpowers/specs/2026-10-01-web-slice-9c-staff-administration-design.md)
ships the "Nhân viên" tab and one Go command, `PATCH /staff/{id}`, that changes a
Staff Identity's name, login code, and roles atomically (ADR-063). It records the
missing staff Audit Events as backlog BA-6.
The admin area those three slices built is now "Quản lý" at `/manage`; `/settings`
("Cài đặt") holds per-device preferences (theme, zoom, sound, the KDS new-order
chime, operational kitchen-ticket, cup-label, and customer receipt print settings,
build and server status) kept in localStorage.

Ten vertical slices ship: `auth`, `catalog`, `tables`, `shift`, `sales`,
`preparation`, `staff`, `store`, `audit` and `reports`, plus the `inventory` extension.
One hundred and three architecture decisions are recorded.

### Native Android POS Client (`apps/android`)

Cashier-only native Android client (Kotlin, Compose, Material 3, `minSdk 24`, `targetSdk 37`,
no Google Play Services; ADR-103). The web app permanently keeps admin, inventory, reports,
KDS, sales history, and audit.

| Part | Scope | Status | Design |
| :--- | :--- | :--- | :--- |
| **1** | Server connection, PIN sign-in and lock, takeaway orders, cash payment, pending takeaway orders | Delivered | [spec](docs/superpowers/specs/2026-12-28-android-pos-part-1-takeaway-design.md) |
| **2** | Dine-in: floor, extra rounds, table changes, merge, queued unit cancel; offline VietQR | Delivered (manual device UAT pending) | [spec](docs/superpowers/specs/2026-12-28-android-pos-part-2-dine-in-vietqr-design.md) |
| **3** | Sales Shift: open, close, cash count, cash movements | Delivered (manual device UAT pending) | [spec](docs/superpowers/specs/2026-12-28-android-pos-part-3-sales-shift-design.md) |
| **3A** | Store features (`kds`, `features` realtime topic), dedicated Pending Orders screen with full line items, direct counter fulfillment ("Đã giao khách" / "Giao hết món") and direct close when KDS is OFF | Delivered (manual device UAT pending) | [spec](docs/superpowers/specs/2026-12-28-android-pos-part-3a-kds-pending-orders-design.md) |
| **3B** | Manual line and bill discounts (mandatory reason, zero-bill confirmation), Service Session Order Note (`order_note`), and dine-in unsent draft total parity | Delivered (manual device UAT pending) | [spec](docs/superpowers/specs/2026-12-29-android-pos-part-3b-manual-discount-order-note-design.md) |
| **3C** | Configurable blind shift count (`blind_shift_count = false`), live Shift Detail view (sales, orders, cash movements), and guided closing reconciliation ("Điền theo dự kiến") | Delivered (manual device UAT pending) | [spec](docs/superpowers/specs/2026-12-29-android-pos-part-3c-shift-detail-blind-count-design.md) |
| **4** | Peripherals: customer bills & receipts (with manual discount labels, excluding internal reasons & order notes), kitchen tickets (including order notes), cup labels, upgraded shift handover slip (payment counts, categories/items, service modes, promotions & manual discounts), cash drawer | Remaining | not yet designed |

---

## Remaining

Every phase below still holds design work: 09's remaining half is
`ready-for-design`, and the others have no approved Go design yet, so each begins
with brainstorming rather than implementation. Acceptance criteria live in the
ticket, not here.

| Phase | Scope | Blocked by | Ticket |
| :--- | :--- | :--- | :--- |
| **09** | Post-Shift corrections and Audit history — 09a done, 09b ready-for-design | none | [ticket](docs/backlog/phase-09-post-shift-corrections-and-audit.md) |
| **10** | Recover numbered-paper outage Sales | 09b | [ticket](docs/backlog/phase-10-recover-numbered-paper-outage-sales.md) |
| **11** | Serve clients over LAN, single-binary packaging, frontend (packaging/LAN/desktop/CI done; UI slices 1–7, 9a–9c shipped, slice 8 remaining) | none | [ticket](docs/backlog/phase-11-clients-over-lan-and-single-binary.md) · [spec](docs/superpowers/specs/2026-12-14-phase-11-lan-packaging-and-cicd-design.md) |
| **12** | Back up, restore, update, verify readiness | 10, 11 | [ticket](docs/backlog/phase-12-backup-restore-update-readiness.md) |
| **BA** | Backend alignment: close the gaps the web slices recorded (BA-1 catalog, BA-2 store profile and VietQR, BA-3 preparation station, BA-4 tables and floor, BA-5 Service Session operations, BA-6 staff audit) — **BA-1, BA-2, BA-3, BA-5 and BA-6 done, BA-4 ready-for-design** | none | [ticket](docs/backlog/backend-alignment.md) |

The Inventory Extension continues in the table below.

| Phase | Scope | Blocked by | Design |
| :--- | :--- | :--- | :--- |
| **INV-3** | Stock counts and variance against Current Stock | none | not yet designed |
| **INV-4** | Minimum levels, low-stock alerts, automatic Availability changes | none | not yet designed |

Phase 11 has approved designs for both halves: its UI slice sequence covers
Sign-in, Cashier, Preparation Queue, Tables/dine-in, and Settings/Admin, while its
[LAN, packaging, Windows desktop, and CI/CD spec](docs/superpowers/specs/2026-12-14-phase-11-lan-packaging-and-cicd-design.md)
covers explicit `BIND_HOST`, production hardening, `buildinfo` (`--version` and
`/health`), Local Access QR, offline-queue-free connection-lost banner, Windows Desktop
`/_desktop/*` setup & NSIS installer, and GitHub Actions release workflows.
Wait for manual LAN & Windows installer UAT on target hardware before closing the
Phase 11 ticket completely.

```
07 ─┐
    ├─> 09 ──> 10 ──┐
08 ─┘              ├─> 12
11 ────────────────┘
```

Phase 11 is unblocked but order-sensitive: its packaging and LAN half can be proven
at any time, while its generated TypeScript client goes stale if produced before
Phases 07 through 10 add their routes.

Design questions that gate this work but are not themselves implementable — receipt
boundary, opening-day readiness, fiscal identity, fiscal invoice path — live in
[`docs/backlog/open-questions.md`](docs/backlog/open-questions.md). The fiscal
invoice path is not covered by any phase above; if the cafe needs registered
e-invoices at opening, a phase must be added.

---

## Conventions

Money is whole VND stored as `BIGINT`. Every mutation reloads current authority
inside its own transaction, carries a request identifier, is idempotent, and persists
its Audit Event in the same transaction (ADR-048). Financial and commercial facts are
append-only; corrections are new linked records, never edits. Slices do not import
each other's packages — ADR-024 fixes the Sales/Preparation boundary and ADR-040
records its one deliberate exception.
