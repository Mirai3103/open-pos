# Design Specification: Guest QR Table Ordering (`apps/guest`, `internal/guestorder`, POS Inbox)

- **Date:** 2026-12-13
- **Status:** Draft, pending user review
- **Scope:**
  - Backend vertical slice: `apps/server/internal/guestorder` + migration `000027_create_guest_order_slice.sql` + narrow transactional port in `apps/server/internal/sales` + embedded SPA handler `apps/server/internal/guestui`
  - Guest web frontend: `apps/guest` (standalone mobile-first React + Vite app, served at `/guest/*`)
  - POS integration: `apps/web` (Store Feature toggle, "Yêu cầu từ bàn" inbox & confirm/reject drawer, Table QR code print/rotate dialog on `/tables`)
  - Build & tooling: `scripts/copy-web-dist.ts`, `Taskfile.yml`
- **Visual authority:** Stitch Canvas V2 project **`The MAY Coffee - Concept 2 Zen Specialty`** (`projects/14693426347614925333`, downloaded to [`.stitch/designs/zen-specialty/`](../../../.stitch/designs/zen-specialty/)) and [`.stitch/concepts/concept-2-zen-specialty.md`](../../../.stitch/concepts/concept-2-zen-specialty.md)
- **Domain authority:** [`CONTEXT.md`](../../../CONTEXT.md), [`spec/decisions.md`](../../../spec/decisions.md)
- **Proposed ADRs:** **ADR-074** (Guest Order Request confirmation gate outside Core Sales), **ADR-075** (Isolated Guest SPA under `/guest/*` and `/api/v1/guest/*`)

---

## 1. Purpose

Guests sitting at **The MAY Coffee** should be able to scan a fixed QR code printed on their table, browse a warm, serene specialty-coffee menu on their own phone (avoiding the dense, utilitarian aesthetic of the cashier POS), submit one or multiple ordering rounds before settling the bill, track what their table has ordered and its preparation progress, and request the bill with an optional offline VietQR preview.

At the same time, the café operates on a **staff-confirmed hospitality model**: a waiter or cashier confirms each guest ordering round at the table (and may adjust quantities or remove items if the guest changed their mind) before any commercial charge (`Check`) or kitchen/bar work (`Preparation Unit`) is created.

### Goals
1. **Zero friction for guests, full control for staff:** Fixed per-table QR codes work immediately without staff pre-opening a table, while every order enters `sales` and `KDS` only after an identified staff member confirms it.
2. **Multi-round, multi-phone table ordering:** A group of friends at one table can scan the same QR code, submit an initial round, and submit additional rounds later (or concurrently from different phones) before paying; every phone at that table sees all pending and confirmed items of the current visit — never prior customers' closed sales.
3. **Warm Zen Specialty visual identity:** Deliver the approved Stitch **Zen Specialty** aesthetic (`#FAF8F5` alabaster canvas, hairline-separated editorial rows, crisp right-aligned photography, `Playfair Display` + `Be Vietnam Pro`, and The MAY Coffee's `#6B3A1E` Roast Brown primary) as a lightweight mobile app that runs 100% locally with no public Internet dependency.
4. **Clean security & network boundary:** Isolate all guest assets and endpoints under `/guest/*`, `/api/v1/guest/*`, and `/media/*` so a café guest Wi-Fi firewall, reverse proxy, or tunnel can expose the guest experience without ever exposing the POS SPA or staff APIs.
5. **Store-wide Manager switch:** Gate the entire extension behind a `Store Feature` switch (`guest_qr_order`), matching `CONTEXT.md` and the `inventory` extension pattern.

### Non-Goals
- Automatic order submission straight to KDS without staff confirmation.
- Online/gateway payment or automatic bank transfer confirmation (VietQR remains `Manual QR Payment` verified by staff).
- Customer accounts, login, or loyalty points (`Loyalty Program` remains out of Core POS).
- WebSockets / SSE push notifications (consistent with the rest of the codebase, both `apps/guest` and POS inbox use lightweight polling).
- Printing customer receipts or fiscal e-invoices (still owned by `docs/backlog/open-questions.md`).

---

## 2. Domain Model & Invariants (ADR-074)

### 2.1 Store Feature Gate
- Register a new Store Feature key: **`guest_qr_order`** (*"Gọi món QR tại bàn"*), default **disabled** on fresh databases until a Manager enables it in `/settings` → *Tính năng cửa hàng*.
- When `guest_qr_order` is **off**:
  - `GET /api/v1/guest/t/:token/menu` still responds `200` with `feature_enabled: false` and `store_name` / `table_name` so the guest phone renders a polite Vietnamese notice (*"Gọi món qua QR hiện đang tạm đóng, vui lòng gọi trực tiếp với nhân viên"*) rather than a broken error page.
  - `POST /api/v1/guest/t/:token/orders` and `POST /api/v1/guest/t/:token/bill-request` return `403` (`GUEST_ORDER_DISABLED`).
  - POS hides the "Yêu cầu từ bàn" inbox badge and table badges; existing confirmed orders/sessions remain completely unaffected.

### 2.2 Fixed Table QR Identity (`table_qr_tokens`)
- Each `Table` has at most one active opaque QR token stored in `table_qr_tokens`:
  - `table_id UUID PRIMARY KEY REFERENCES tables(id) ON DELETE CASCADE`
  - `token TEXT NOT NULL UNIQUE` — cryptographically random 16-character URL-safe base62 string (`crypto/rand`, ~95 bits of entropy). Never derived from `table_id` or sequential table numbers, preventing URL enumeration across tables.
  - `created_at TIMESTAMPTZ NOT NULL DEFAULT now()`
  - `rotated_at TIMESTAMPTZ NOT NULL DEFAULT now()`
  - `rotated_by_staff_id UUID NULL REFERENCES staff_identities(id)`
- Tokens are lazily provisioned on first read (`GET /api/v1/tables/:id/qr`) or backfilled during migration for all existing tables so every table immediately has a stable QR token.
- `POST /api/v1/tables/:id/qr/rotate` (`tables.administer`, `request_id` idempotent, writes `Audit Event`) replaces `token` atomically, immediately invalidating any old printed QR sticker or bookmarked URL (`404 GUEST_TABLE_NOT_FOUND`).

### 2.3 Guest Order Request (`guest_order_requests` & `guest_order_request_items`)
A **`GuestOrderRequest`** represents one unconfirmed round submitted by a guest at a table. It is **not** an `Order Draft`, `Committed Item`, `Check`, or `Order`.

- **Table `guest_order_requests`:**
  - `id UUID PRIMARY KEY`
  - `table_id UUID NOT NULL REFERENCES tables(id)`
  - `client_request_id TEXT NOT NULL` — client-generated idempotency key per submit intent; unique index on `(table_id, client_request_id)` prevents double-tap duplicates.
  - `state TEXT NOT NULL CHECK (state IN ('PENDING', 'CONFIRMED', 'REJECTED'))`
  - `estimated_total_vnd BIGINT NOT NULL CHECK (estimated_total_vnd >= 0)`
  - `created_at TIMESTAMPTZ NOT NULL DEFAULT now()`
  - `resolved_at TIMESTAMPTZ NULL`
  - `resolved_by_staff_id UUID NULL REFERENCES staff_identities(id)`
  - `rejection_reason_code TEXT NULL CHECK (rejection_reason_code IN ('GUEST_CHANGED_MIND', 'ITEM_UNAVAILABLE', 'WRONG_TABLE', 'OTHER'))`
  - `rejection_note TEXT NULL`
  - `service_session_id UUID NULL REFERENCES service_sessions(id)` — populated on `CONFIRMED`
  - `order_id UUID NULL REFERENCES orders(id)` — populated on `CONFIRMED`
- **Table `guest_order_request_items`:**
  - `id UUID PRIMARY KEY`
  - `guest_order_request_id UUID NOT NULL REFERENCES guest_order_requests(id) ON DELETE CASCADE`
  - `position INT NOT NULL`
  - `menu_item_id UUID NOT NULL`
  - `item_name_snapshot TEXT NOT NULL`
  - `size_id UUID NULL`
  - `size_name_snapshot TEXT NULL`
  - `modifier_option_ids UUID[] NOT NULL DEFAULT '{}'`
  - `modifier_summary_snapshot JSONB NOT NULL DEFAULT '[]'` — array of `{option_id, name, surcharge_vnd}` for display even if catalog names change later
  - `quantity INT NOT NULL CHECK (quantity BETWEEN 1 AND 20)`
  - `unit_price_vnd BIGINT NOT NULL CHECK (unit_price_vnd > 0)`
  - `line_total_vnd BIGINT NOT NULL CHECK (line_total_vnd > 0)`
  - `preparation_note TEXT NOT NULL DEFAULT ''`
- **Multi-round invariant:**
  - A table may have **up to 5 concurrent `PENDING` requests** at once (supporting multiple friends ordering back-to-back or new rounds arriving while earlier rounds await confirmation).
  - There is **no limit on the number of `CONFIRMED` rounds** over the life of a visit; each confirmed round appends a new `Order` and `Preparation Units` to the table's active `Service Session` and its `Check`.

### 2.4 Guest Bill Request (`guest_bill_requests`)
- **Table `guest_bill_requests`:**
  - `id UUID PRIMARY KEY`
  - `table_id UUID NOT NULL REFERENCES tables(id)`
  - `state TEXT NOT NULL CHECK (state IN ('OPEN', 'ACKNOWLEDGED'))`
  - `created_at TIMESTAMPTZ NOT NULL DEFAULT now()`
  - `acknowledged_at TIMESTAMPTZ NULL`
  - `acknowledged_by_staff_id UUID NULL REFERENCES staff_identities(id)`
- Partial unique index `UNIQUE (table_id) WHERE state = 'OPEN'` guarantees at most one active bill call per table at a time. Calling the endpoint again while `OPEN` is a harmless idempotent no-op returning the existing open request.
- An open `GuestBillRequest` transitions to `ACKNOWLEDGED` either when staff clicks *"Mở bàn tính tiền"* / *"Đã tiếp nhận"* in POS, or automatically via a `hooks.Bus` subscription when the table's last active `Service Session` closes (keeping `internal/guestorder` decoupled from `internal/sales`, mirroring `inventory.Subscribe(bus)`).

### 2.5 Confirming a Guest Order Request (Cross-Slice Transactional Bridge)
To preserve strict vertical-slice isolation (slices never import each other's packages):
- `internal/sales` exposes a narrow transactional helper method (wired via a `RoundAcceptor` interface in `apps/server/cmd/api/main.go`):
  `AcceptGuestOrderRound(ctx, qtx, actor, AcceptGuestOrderInput) (AcceptGuestOrderResult, error)`
- When staff calls `POST /api/v1/guest-orders/:id/confirm`, `internal/guestorder` executes inside a single `command.Runner` transaction (idempotent on `request_id`, with `Audit Event` persisted in the same transaction per ADR-048):
  1. Locks the `guest_order_requests` row `FOR UPDATE`; verifies `state == 'PENDING'` (otherwise `409 GUEST_ORDER_ALREADY_RESOLVED`).
  2. Verifies an open `Sales Shift` exists (otherwise `409 SHIFT_NOT_OPEN`) and the table is `available == true` (or already has an active session).
  3. Applies staff's optional item adjustments from the confirm payload (each item references its `guest_order_request_item_id` with updated `quantity >= 1`, or is omitted to remove it; at least 1 item must remain — removing all items requires `reject` instead).
  4. Resolves the target dine-in `Service Session` for `table_id`:
     - **0 active sessions on this table:** `AcceptGuestOrderRound` creates a new dine-in `Service Session` assigned to `table_id` (actor = confirming staff).
     - **1 active session on this table:** `AcceptGuestOrderRound` appends the round into that active `Service Session`.
     - **2+ active sessions on this table:** requires `target_service_session_id` (an active session on `table_id`) or `create_new_session: true`; if neither is supplied, returns `409 AMBIGUOUS_TABLE_SESSION` with the candidate sessions so POS prompts staff to choose.
  5. Inside the same transaction, `AcceptGuestOrderRound` re-validates every item against live Catalog authority (sellability, required Size/Modifier rules, current whole-VND prices), commits the items into the Session's active `Check`, submits them into an `Order` + `Preparation Units` (KDS), and fires the existing `hooks.Bus` so `inventory` Consumption Records are recorded identically to POS orders.
  6. Updates `guest_order_requests` to `CONFIRMED` with `resolved_by_staff_id`, `resolved_at`, `service_session_id`, `order_id`, and persists the `Audit Event` (`guest_order.confirmed`, recording actor, table, `service_session_id`, `order_id`, and any staff edits vs original guest quantities).

---

## 3. API Specification & Security Boundaries

All responses use the standard Open POS envelope `{success, data, error:{code, message}}`.

### 3.1 Public Guest Endpoints (`/api/v1/guest/t/:token/*`)
No staff authentication. Scoped strictly to the single table matching `:token`. Never returns staff identities, PINs, costing, audit logs, or any closed `Service Session`.

| Method & Path | Purpose | Key Rules & Response Shape |
| :--- | :--- | :--- |
| `GET /api/v1/guest/t/:token/menu` | Load store, table & live menu | Returns `store_name`, `table_name`, `feature_enabled`, `accepting_orders` (`feature_enabled && shift_open && table_available`), `unavailable_reason` (`FEATURE_DISABLED` / `SHIFT_CLOSED` / `TABLE_UNAVAILABLE` / `null`), and `categories[]` with items (`id`, `name`, `description`, `badge`, `image_url`, `available`, `direct_price_vnd`, `sizes[]`, `modifier_groups[]` with `min_selections`, `max_selections`, `options[]`). Includes unavailable items with `available: false` so guests see *"Tạm hết"* cleanly without surprise. |
| `GET /api/v1/guest/t/:token/status` | Poll table's pending & confirmed orders + bill/VietQR state | Returns:<br>• `pending_requests[]`: all `PENDING` `GuestOrderRequest`s for this table (`id`, `created_at`, `estimated_total_vnd`, `items[]`)<br>• `recent_rejected_requests[]`: `REJECTED` requests for this table created within the last 30 minutes (or since current session opened) with `rejection_reason_code` & `rejection_note` so guests see why a round was declined<br>• `active_sessions[]`: all currently `OPEN` `Service Session`s assigned to this table (0, 1, or rarely 2+), each containing `service_number`, `orders[]` with item summaries and per-unit preparation states mapped to guest labels (`QUEUED` → *Chờ pha chế*, `IN_PREPARATION` → *Đang pha chế*, `READY` → *Sẵn sàng*, `FULFILLED` → *Đã phục vụ*; `CANCELLED`/`WASTED` excluded from active count unless remade)<br>• `totals`: `{confirmed_total_vnd, pending_total_vnd, paid_vnd, unpaid_balance_vnd}`<br>• `bill_request`: `{open, created_at}`<br>• `vietqr`: `null` or `{bank_bin, bank_short_name, account_number, account_name, transfer_reference, amount_vnd}` (only populated when Store Profile has a complete `VietQR Beneficiary` **and** there is a single unsettled Check with `unpaid_balance_vnd > 0`). |
| `POST /api/v1/guest/t/:token/orders` | Submit a new guest ordering round | Body: `{client_request_id, items: [{menu_item_id, size_id?, modifier_option_ids[], quantity, preparation_note?}]}`. Server re-validates sellability, modifier rules, max 30 total units per round, max 5 concurrent `PENDING` rounds per table. Idempotent on `(table_id, client_request_id)`. Returns `201` with created `GuestOrderRequest` (or `200` on idempotent replay). |
| `POST /api/v1/guest/t/:token/bill-request` | Signal staff that the table wants to pay | Idempotent: opens a `GuestBillRequest` (or returns the existing `OPEN` one). Returns `200` `{id, state, created_at}`. |

### 3.2 Staff POS Endpoints (`/api/v1/guest-orders/*` & `/api/v1/tables/:id/qr*`)
All require `authn.RequireAuth()`. All mutations carry `request_id`, are idempotent, and write an `Audit Event` in the same transaction.

| Method & Path | Capability | Purpose |
| :--- | :--- | :--- |
| `GET /api/v1/guest-orders/inbox` | `sales.operate` | Lists all `PENDING` `GuestOrderRequest`s (oldest first, including `table_id`, `table_name`, active sessions on that table, items, `estimated_total_vnd`) and all `OPEN` `GuestBillRequest`s (with `table_id`, `table_name`, `unpaid_balance_vnd`, `active_session_id`). |
| `POST /api/v1/guest-orders/:id/confirm` | `sales.operate` | Body: `{request_id, items?: [{item_id, quantity}], target_service_session_id?, create_new_session?}`. Confirms round into `sales` + `KDS` atomically. Returns `{guest_order_request, service_session_id, order_id}`. |
| `POST /api/v1/guest-orders/:id/reject` | `sales.operate` | Body: `{request_id, reason_code, note?}` (`OTHER` requires `note`). Marks request `REJECTED` + `Audit Event`. |
| `POST /api/v1/guest-orders/bill-requests/:id/acknowledge` | `sales.operate` | Body: `{request_id}`. Marks `GuestBillRequest` `ACKNOWLEDGED` + `Audit Event`. |
| `GET /api/v1/tables/:id/qr` | `sales.operate` | Returns `{table_id, table_name, token, relative_path: "/guest/t/<token>", rotated_at}` (auto-provisions token if absent). |
| `GET /api/v1/tables/qr-codes` | `sales.operate` | Bulk list of all tables' QR tokens for batch printing on `/tables`. |
| `POST /api/v1/tables/:id/qr/rotate` | `tables.administer` | Body: `{request_id}`. Rotates table QR token atomically + `Audit Event`. |

### 3.3 Anti-Abuse & Network Isolation (ADR-075)
- **Token secrecy:** 16-char base62 random token per table; invalid tokens return generic `404 GUEST_TABLE_NOT_FOUND` without disclosing table existence.
- **In-memory rate limiting:** Scoped to `/api/v1/guest/*` write endpoints (`POST .../orders`, `POST .../bill-request`): token-bucket per client IP (20 writes/min, burst 5) returning `429 RATE_LIMITED` with a calm Vietnamese message. No external Redis dependency.
- **Pending cap:** Max 5 `PENDING` `GuestOrderRequest`s per table (`429 TOO_MANY_PENDING_REQUESTS`), preventing an unattended table QR from flooding the POS inbox.
- **Reverse-proxy / Guest-Wi-Fi readiness:** Because all guest routes live strictly under `/guest/*`, `/api/v1/guest/*`, and `/media/*`, an operator deploying behind Nginx / Caddy / Cloudflare Tunnel / VLAN firewall only needs to whitelist those three prefixes. Staff POS assets (`/`), `/api/v1/auth/*`, `/api/v1/sales/*`, `/api/v1/staff/*`, and `/swagger/*` remain completely unreachable from the guest network.

---

## 4. POS Staff UX (`apps/web`)

Visible only when `isFeatureOn(features, "guest_qr_order")` is true (plus the toggle itself in `/settings` → *Tính năng cửa hàng*).

1. **Header Inbox Pill (`apps/web/src/components/layout/pos-header.tsx`):**
   - Polls `GET /api/v1/guest-orders/inbox` every 5 seconds when the feature is enabled and the staff member holds `sales.operate`.
   - Displays a compact pill button **"Từ bàn"** with an amber count badge whenever `pending_orders.length + bill_requests.length > 0`. Plays the existing subtle chime (respecting device sound preference) when the count increases.
2. **Table Floor Badges (`apps/web/src/features/tables/`):**
   - Each `TableCard` in `/tables` displays an amber badge (*"X chờ duyệt"* or *"Gọi thanh toán"*) when that table has an item in the inbox; clicking the badge opens the inbox drawer pre-filtered to that table.
3. **"Yêu cầu từ bàn" Drawer (`apps/web/src/features/guest-orders/`):**
   - Accessible from the header pill on desktop POS or a waiter's phone (via Local Access QR).
   - **Pending Order Cards:** Shows table name, relative time (*"2 phút trước"*), item list with modifiers & preparation notes, and inline `- / + / Xóa` controls so staff can adjust quantities right at the table. If the table already has 2+ active sessions, shows a session picker before confirming.
   - Primary CTA **"Xác nhận gửi pha chế"** (shows clear inline error if an item just went out of stock or no shift is open, without losing edits) and secondary **"Từ chối"** (opens quick reason selector: *Khách đổi ý*, *Hết nguyên liệu*, *Đặt nhầm bàn*, *Khác*).
   - **Bill Call Cards:** Shows table name, waiting time, and `unpaid_balance_vnd`; offers **"Mở bàn tính tiền"** (acknowledges the bill call and navigates straight to `/pos` with that table's active session selected) and **"Đã tiếp nhận"**.
4. **Table QR Print & Rotate Dialog (`apps/web/src/features/tables/`):**
   - Added to each table's `...` menu (*"Mã QR gọi món"*) plus a toolbar button **"In tất cả QR bàn"** on `/tables`.
   - Renders print-ready table tent cards using `qrcode.react` (already installed in `apps/web`) featuring the **The MAY Coffee** `BrandLogo`, table name, QR code pointing to `<baseUrl>/guest/t/<token>`, and *"Quét mã để xem thực đơn & gọi món"*.
   - Includes a configurable **Base URL** input (saved in `localStorage`, defaults to `window.location.origin`, e.g. `http://192.168.1.50:8080`) so Managers can print QR stickers targeting the exact LAN IP or domain reachable by customer phones.
   - Provides **In thẻ QR** (`window.print()` with clean `@media print` card layout), **Tải ảnh PNG**, and **Đổi mã QR mới** (`tables.administer`, with destructive confirmation warning that previously printed stickers will stop working immediately).

---

## 5. Guest Frontend (`apps/guest`) — Zen Specialty Design

Built as a standalone, ultra-lightweight Vite + React + TypeScript + Tailwind v4 SPA in `apps/guest/`, using `base: "/guest/"` and zero POS dependencies.

### 5.1 Design Fidelity to Stitch (`projects/14693426347614925333`)
Faithfully implements every visual decision from `.stitch/designs/zen-specialty/`:
- **Tokens:** Surface `#FAF8F5` (Alabaster Paper), Pure Ceramic `#FFFFFF`, Recessed `#F1EDE7`, Ink `#261710`, Muted `#7A685B`, Hairline `#E7DFD5`, Outline `#C9BDB0`, Primary `#6B3A1E` / Pressed `#4A2310` / On-Primary `#FFFDF9`, Primary Container `#F5ECE2`, Dark Cart Bar `#261710`, Status (`#2F7D4F` / `#E7F2EA`, `#B7791F` / `#FBF2DF`, `#B42318` / `#FBECEB`).
- **Self-hosted offline typography:** `@fontsource/playfair-display` (400, 500, 600, Vietnamese subset) for brand mark, editorial headlines, and section titles; `@fontsource/be-vietnam-pro` (400, 500, 600, Vietnamese subset) with `tabular-nums` for menu items, descriptions, prices, and labels. Zero Google Fonts CDN calls so local Wi-Fi without Internet renders identically.
- **Iconography:** `lucide-react` minimalist line icons (`strokeWidth={1.5}`) matching the Zen Specialty hairline discipline; inline SVG **The MAY Coffee** mark reused cleanly.

### 5.2 Screens & User Flow (`/guest/t/:token`)
Centered single-column mobile shell (`max-w-md mx-auto min-h-[100dvh]`) with sticky top header (brand mark + `Bàn XX` + architectural underline tabs **`Thực đơn`** and **`Đơn của bàn (n)`**):

1. **Thực đơn (Menu View):**
   - Quiet editorial greeting (`The MAY Coffee · Bàn 04` / *"Hương vị hôm nay"* / *"Chọn món bạn thích, phục vụ sẽ lại bàn xác nhận trước khi pha chế."*).
   - **Tuyển chọn (Featured Spotlight):** Shows up to 3 featured items (items that have a non-empty Catalog `badge` such as *"Best Seller"*, *"Signature"*, *"Mới"*; omitted cleanly if no items have badges) with index `01`, `4:3` photo, serif title, tasting description, price, and `+` action.
   - **Sticky Underline Category Tabs:** Horizontally scrollable (`Tất cả` + categories with active items) with `2px` `#6B3A1E` active underline.
   - **Hairline Editorial Menu List:** Flat rows separated by `1px` `#E7DFD5` rules — name, short description, VND price on the left; `96×96` rounded (`10px`) photo on the right (real `/media/...` image or warm stone-linen cup placeholder) with a `44×44` `+` corner button. Unavailable items (`available: false`) render gently muted with a terracotta *"Tạm hết"* pill and no `+` button.
   - **Floating Bottom Cart Bar:** Edge-inset `#261710` bar (`12px` radius) appearing whenever cart has ≥ 1 item (`2 món · 94.000đ →`).

2. **Tùy chỉnh món (Item Customizer Bottom Sheet):**
   - Triggered when tapping any menu row or `+` on an item with Sizes or Modifier Groups (items with zero Sizes and zero Modifier Groups can either quick-add 1 tap from `+` or open the sheet when tapping the row!).
   - Wide `16:10` photo, serif title + base price, hairline-separated sections for **Kích cỡ** (required when item has sizes), each **Modifier Group** (respecting `min_selections` / `max_selections` and default selections from Catalog), underline input **Ghi chú cho pha chế**, quantity stepper, and flat primary button **`Thêm vào giỏ · XX.000đ`** disabled with clear inline hint until all required selections are valid.

3. **Giỏ hàng (Cart View / Overlay):**
   - Cart persisted in `localStorage` keyed by `may-guest-cart:<token>` so accidental browser refreshes don't lose selections.
   - Calm hairline notice: *"Phục vụ sẽ lại Bàn 04 xác nhận cùng bạn trước khi gửi pha chế."*
   - Hairline-divided rows showing modifiers summary, preparation note, *Chỉnh sửa* link (re-opens Customizer pre-filled), inline quantity stepper (0 removes item), and line total.
   - Primary CTA **`Gửi yêu cầu gọi món`** generates a stable `client_request_id` per submission attempt (retried safely on flaky Wi-Fi without creating duplicate orders). On success, clears the cart, shows a subtle confirmation toast, and switches to **Đơn của bàn**.
   - If the server reports an item just went out of stock, highlights the affected cart row inline without wiping the rest of the cart.

4. **Đơn của bàn & Thanh toán (Table Orders & Bill View):**
   - Polls `GET /api/v1/guest/t/:token/status` every 6 seconds while active (pauses when tab is hidden via `document.visibilityState`).
   - **Chờ phục vụ xác nhận:** Lists every `PENDING` round with its time pill (*"Lượt 14:28"*), items, round subtotal, and calm note (*"Phục vụ đang trên đường tới xác nhận"*). Also shows any recently `REJECTED` round in a muted terracotta notice with the staff's reason so guests aren't left guessing.
   - **Đã xác nhận tại Bàn:** Lists confirmed items from the table's open `Service Session`, each with a soft status pill (*Chờ pha chế*, *Đang pha chế*, *Sẵn sàng*, *Đã phục vụ*).
   - **Tạm tính & Gọi thanh toán:** Shows breakdown (`Đã xác nhận`, `Chờ xác nhận`, `Tổng tạm tính`), primary button **`Gọi nhân viên thanh toán`** (switches to *"Đã báo nhân viên thanh toán — vui lòng chờ trong giây lát"* while `bill_request.open == true`), and — whenever `vietqr` is present — renders the clean **VietQR** block built offline via EMVCo CRC-16 + `qrcode.react` (ADR-069) with bank name, account number (with copy button), transfer reference (with copy button), confirmed unpaid amount, and *"Vui lòng giữ màn hình chuyển khoản để nhân viên xác nhận"*.
   - **Empty / Error States:** Calm editorial empty state (*"Bàn chưa có món nào — xem thực đơn để bắt đầu gọi món"*) with button back to *Thực đơn*; friendly full-page states for invalid/rotated QR token, feature turned off, or offline server (never queuing offline orders, per `CONTEXT.md`).

---

## 6. Monorepo Packaging & Routing (`internal/guestui`)

- **New embed package `apps/server/internal/guestui/`:**
  - Mirrors `apps/server/internal/webui/` (`embed.go`, `handler.go`, `handler_test.go`, `dist/.gitkeep`).
  - Registered on Echo **before** `webui.RegisterHandlers(e)` in `apps/server/cmd/api/main.go`:
    - Serves `/guest` (redirects or serves `index.html`) and `/guest/*` from `guestui/dist`, with immutable caching for `/guest/assets/*` and `no-cache` SPA fallback to `guestui/dist/index.html` for `/guest/t/:token` deep links.
    - Returns `404` for missing static asset extensions under `/guest/assets/*`.
  - `apps/server/internal/webui/handler.go` adds `strings.HasPrefix(reqPath, "/guest")` to its exclusion list alongside `/api`, `/swagger`, `/media`, `/health` so POS never intercepts guest URLs.
- **Build pipeline:**
  - Extend `scripts/copy-web-dist.ts` to support a `guest` target (`apps/guest/dist` → `apps/server/internal/guestui/dist`).
  - Add `guest:dev`, `guest:build`, `guest:test`, `guest:lint` tasks in `Taskfile.yml`, and include `guest:build` in the server single-binary build pipeline.
  - `apps/guest/vite.config.ts` proxies `/api` and `/media` to `http://localhost:8080` in dev mode (e.g. Vite dev server on port `5174`, separate from POS `5173`).
  - `apps/desktop` (Wails) does **not** embed `apps/guest`.

---

## 7. Verification & Testing Strategy

1. **Backend (`apps/server`):**
   - **Unit tests (`internal/guestorder/*_test.go`):** Base62 token generation & entropy, rate-limiter window behavior, item price & modifier validation, guest status label mapping.
   - **PostgreSQL template integration tests (`internal/guestorder/*_integration_test.go`):**
     - Guest menu read (feature on vs off, shift open vs closed, unavailable items marked `available: false`).
     - Multi-round submit: 2+ sequential and concurrent `PENDING` rounds on one table; `client_request_id` idempotent replay; rejection above 5 `PENDING` rounds; rejection of unavailable item or missing required Size/Modifier.
     - Staff confirmation: confirm on empty table (opens dine-in `Service Session`, commits `Check`, submits `Order` + `Preparation Units`, writes `Audit Event`), confirm second round on same table (appends new `Order` into same Session & Check), confirm with staff quantity edits/removals, confirm on table with 2 open sessions (`409 AMBIGUOUS_TABLE_SESSION` then explicit `target_service_session_id`), double-confirm idempotency (`request_id`) and conflict (`409 GUEST_ORDER_ALREADY_RESOLVED`).
     - Staff rejection with reason + `Audit Event`, visible in guest `recent_rejected_requests`.
     - Bill request open (idempotent), acknowledge, and VietQR projection (present when configured + unpaid Check; absent when VietQR unconfigured or Check settled).
     - Privacy check: closed `Service Session` items never leak into `/status` for the next group at the same table.
     - QR token rotation invalidates old token (`404`) and enables new token (`200`).
     - `guestui` handler unit tests (`/guest/t/abc` serves guest `index.html`, `/guest/assets/missing.js` returns `404`, `webui` rejects `/guest/*`).
2. **Frontend (`apps/guest` & `apps/web`):**
   - `apps/guest`: Unit tests for live modifier/size pricing, required-group validation, `localStorage` cart persistence & updates, EMVCo VietQR payload builder, and status label mapping; `bun run lint` and `bun run build` clean.
   - `apps/web`: Unit tests for inbox badge counts, confirm edit payload mapping, and table QR URL builder; `bun test`, `bun run lint`, `bun run build` clean.
3. **End-to-End UAT Gate (Operator Sign-Off on Real Phone over LAN):**
   - Manager turns on `guest_qr_order` in `/settings`, opens a `Sales Shift`, opens `/tables` → *Mã QR gọi món* for `Bàn 04`, sets LAN IP origin, scans QR with a real smartphone.
   - Phone loads **The MAY Coffee** Zen Specialty menu cleanly (fast, warm, Vietnamese typography crisp, no horizontal overflow).
   - Guest customizes *Cà Phê Muối* (Size + Đường + Đá + Topping + Ghi chú) and submits Round 1 → POS inbox chimes & shows `Bàn 04`; guest immediately submits Round 2 (*Trà Đào Cam Sả*) → phone shows both pending rounds.
   - Staff adjusts a quantity on Round 1 and confirms both rounds → KDS receives Preparation Units, phone's *Đơn của bàn* updates live as Barista moves units through *Đang pha chế* → *Sẵn sàng* → *Đã phục vụ*.
   - Guest taps **Gọi nhân viên thanh toán** → POS shows bill call; guest inspects VietQR and scans with a real banking app to verify beneficiary & amount; staff settles and closes the session → phone scanning the same QR next sees a fresh empty table with zero leakage from the closed visit.
   - Manager rotates `Bàn 04`'s QR → old URL immediately returns "Mã QR không còn hiệu lực".
