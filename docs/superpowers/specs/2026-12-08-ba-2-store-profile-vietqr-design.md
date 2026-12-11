# Design Specification: Store Profile and VietQR (`internal/store`, BA-2)

**Status:** approved (2026-12-08); implemented; UAT passed (2026-12-11)
**Ticket:** [Backend alignment, BA-2](../../backlog/backend-alignment.md)
**Packages:** `internal/store` (new slice), `internal/sales` (Transfer Reference),
`web/src/features/manage`, `web/src/features/pos`, `web/src/lib`

---

## 1. Purpose

The cafe cannot take a bank transfer through the POS today. The VietQR tab on the
payment sheet and the Quản lý tab "Thông tin Quán & VietQR" are disabled because no
endpoint stores the cafe's profile or its bank beneficiary, and the store name is a
constant in `web/src/lib/brand.ts`. BA-2 is close to mandatory before opening day:
most customers pay by scanning a QR code.

BA-2 makes three things true:

1. A Manager stores the cafe's **Store Profile** (name, address, hotline, Transfer
   Reference prefix) and its **VietQR beneficiary** (bank, account number, account
   holder), and every client reads them.
2. Every Check carries a **Transfer Reference**: a short, unique code put in the
   transfer content, so that the cashier, and later a bank webhook, can tell which
   Check a transfer pays.
3. The cashier takes a VietQR payment from the POS: a QR code with the exact Check
   balance and the Transfer Reference, generated on the device without Internet,
   then "Đã nhận tiền" records the existing Manual QR Payment.

### Goals

1. `store_profile`, a single-row table, seeded with the current brand.
2. A public read of the store name for the sign-in and lock screens; an
   authenticated read of the full profile; a Manager-only full-replace write with
   an Audit Event.
3. A static, embedded bank list (name and BIN) served to the web.
4. `checks.transfer_reference`, generated when a Check is created.
5. Web: the store name from the backend, the Quản lý tab with a live QR preview,
   and the VietQR tab of the POS payment dialog for takeaway and dine-in.

### Non-Goals

- **Bank webhooks and automatic payment confirmation.** The Transfer Reference
  exists so a later webhook can match a transfer to a Check, but recording a
  Payment without a staff attestation contradicts ADR-019 and needs its own design.
- **Receipt fields** (tagline, Wi-Fi SSID and password). They have no screen until
  the receipt boundary in [`open-questions.md`](../../backlog/open-questions.md) is
  decided; adding columns then is one small migration.
- **Partial payment by QR.** The QR always carries the whole Check balance, as cash
  does today.
- **Bank logos.** They are Internet URLs; the product runs on a LAN (Phase 11).
- **Refreshing the bank list at runtime.** NAPAS BINs change rarely; the list is
  updated by replacing the embedded file.

### Anti-goals

- **No call to `api.vietqr.io` or any other service** to draw a QR code or validate
  an account. The QR must appear when the cafe's Internet is down, and account
  numbers and amounts must not leave the LAN on every payment.
- **No configurable transfer-content template.** The content is the Transfer
  Reference and nothing else; the system, not the Manager, owns its shape, because
  a webhook parser depends on it.

---

## 2. Terminology

Added to `CONTEXT.md`:

- **Store Profile**: the cafe's single identity record: Store Name, address,
  hotline, Transfer Reference prefix, and optionally its VietQR Beneficiary. There
  is exactly one.
- **VietQR Beneficiary**: the bank account that receives Manual QR Payments: the
  bank (by its NAPAS BIN), the account number, and the account holder's name as
  the bank shows it (uppercase, no diacritics). Either complete or absent; when
  absent, the POS cannot offer VietQR.
- **Transfer Reference**: a code unique across all Checks, fixed when the Check is
  created, that a customer's bank transfer carries in its content so the transfer
  can be matched to the Check. A Check paid by several transfers uses the same
  Transfer Reference for each.

_Avoid_: "memo syntax", "payment code" (ambiguous with a bank's own transaction
reference, which is a Payment's `transaction_reference`).

---

## 3. Domain Rules

### 3.1 Store Profile

| Field | Rule after normalization |
| --- | --- |
| `store_name` | trimmed, 1–80 characters |
| `address` | trimmed, 0–200 characters |
| `hotline` | trimmed, 0–20 characters, only digits, spaces, `.`, `+`, `-` |
| `transfer_prefix` | uppercased, `^[A-Z]{2,5}$` |
| `vietqr.bank_bin` | `^[0-9]{6}$` and present in the embedded bank list |
| `vietqr.account_number` | spaces removed, uppercased, `^[0-9A-Z]{6,19}$` |
| `vietqr.account_name` | diacritics removed (`đ`→`D`), uppercased, inner whitespace collapsed, `^[A-Z ]{2,50}$` |

`vietqr` is either a complete object or `null`. A Manager typing "Nguyễn Thu Ngân"
stores `NGUYEN THU NGAN`.

Changing `transfer_prefix` affects Checks created after the save. A Check's
Transfer Reference never changes.

### 3.2 Transfer Reference

- Shape: the prefix, then 6 characters of the Crockford base32 alphabet
  `0123456789ABCDEFGHJKMNPQRSTVWXYZ` (no I, L, O, U). Example `MAY7K3QX9`.
- One contiguous uppercase alphanumeric token, so it survives banks that strip
  diacritics, spaces and punctuation, add their own prefix, or truncate content
  (the reference is at most 11 characters, well under the ~25 most banks keep). A
  future parser finds it with `<PREFIX>[0-9A-HJKMNP-TV-Z]{6}` anywhere in the
  content.
- Generated by the database: the column's `DEFAULT` is the function
  `generate_transfer_reference()`, which reads the prefix from `store_profile` and
  draws 6 characters from `gen_random_uuid()`'s random bytes. The prefix is frozen
  into the stored value. One generator serves both Check inserts, the backfill,
  and every test that inserts a Check with raw SQL.
- Unique across all Checks. With 32⁶ ≈ 1.07 × 10⁹ codes, a collision is about
  1 in 10 000 per insert after 100 000 Checks; the insert retries (§4.2).
- Every Check gets one when it is created, whether or not it is ever paid by QR:
  at Commit (new Check) and at Split (new destination Check). A merged-away Check
  keeps its reference; it is never reused.

### 3.3 VietQR payload

Built on the client by a pure function, from data the client already holds:

| Tag | Value |
| --- | --- |
| `00` | `01` |
| `01` | `12` (dynamic: carries an amount) |
| `38` | `00` `A000000727`; `01` { `00` BIN, `01` account number }; `02` `QRIBFTTA` |
| `53` | `704` |
| `54` | the Check balance in whole VND |
| `58` | `VN` |
| `62` | `08` the Transfer Reference |
| `63` | CRC16/CCITT-FALSE (poly `0x1021`, init `0xFFFF`) over everything up to and including `6304`, 4 uppercase hex digits |

Each field is `ID + two-digit length + value`. The account holder's name is not part
of the payload; the customer's bank app shows the name the bank holds, which is why
the Quản lý tab asks the Manager to scan the preview once.

### 3.4 Manual QR Payment

Unchanged (ADR-019). "Đã nhận tiền" sends `applied_amount_vnd` = the Check balance
and `receipt_observed_in_bank_app: true`. The Transfer Reference is **not** copied
into `transaction_reference`: that field is for the bank's own transaction id, and
the Payment already reaches the Transfer Reference through its Check.

---

## 4. Database

### 4.1 Migration `000021_create_store_profile.sql`

```sql
CREATE TABLE IF NOT EXISTS store_profile (
    id SMALLINT PRIMARY KEY DEFAULT 1,
    store_name TEXT NOT NULL,
    address TEXT NOT NULL DEFAULT '',
    hotline TEXT NOT NULL DEFAULT '',
    transfer_prefix TEXT NOT NULL,
    vietqr_bank_bin TEXT,
    vietqr_account_number TEXT,
    vietqr_account_name TEXT,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by_staff_identity_id UUID REFERENCES staff_identities(id) ON DELETE RESTRICT,
    CONSTRAINT store_profile_single_row CHECK (id = 1),
    CONSTRAINT store_profile_name_valid CHECK (char_length(store_name) BETWEEN 1 AND 80),
    CONSTRAINT store_profile_address_valid CHECK (char_length(address) <= 200),
    CONSTRAINT store_profile_hotline_valid CHECK (hotline ~ '^[0-9 .+-]{0,20}$'),
    CONSTRAINT store_profile_prefix_valid CHECK (transfer_prefix ~ '^[A-Z]{2,5}$'),
    CONSTRAINT store_profile_bin_valid CHECK (vietqr_bank_bin ~ '^[0-9]{6}$'),
    CONSTRAINT store_profile_account_number_valid
        CHECK (vietqr_account_number ~ '^[0-9A-Z]{6,19}$'),
    CONSTRAINT store_profile_account_name_valid
        CHECK (vietqr_account_name ~ '^[A-Z ]{2,50}$'),
    CONSTRAINT store_profile_vietqr_complete CHECK (
        num_nulls(vietqr_bank_bin, vietqr_account_number, vietqr_account_name) IN (0, 3))
);

INSERT INTO store_profile (id, store_name, transfer_prefix)
VALUES (1, 'The MAY Coffee', 'MAY')
ON CONFLICT (id) DO NOTHING;
```

The seed matches today's `BRAND_NAME`, so the product reads a profile from the
first boot. VietQR starts unconfigured.

No change-history table: `STORE_PROFILE_UPDATED` Audit Events carry `before` and
`after`, and nothing reports over profile history.

### 4.2 `checks.transfer_reference`

Same migration:

1. `CREATE FUNCTION generate_transfer_reference() RETURNS TEXT` (PL/pgSQL,
   `VOLATILE`): the `store_profile` prefix followed by 6 characters, each
   `substr(alphabet, get_byte(uuid_send(gen_random_uuid()), i) % 32 + 1, 1)` for
   bytes 0–5 (fully random in a v4 UUID; 256 is a multiple of 32, so unbiased).
2. `ALTER TABLE checks ADD COLUMN transfer_reference TEXT;`
3. Backfill every existing Check in a PL/pgSQL loop, one row at a time, retrying a
   row whose generated code is already taken.
4. `SET DEFAULT generate_transfer_reference()`, `SET NOT NULL`,
   `UNIQUE (transfer_reference)`, and
   `CHECK (transfer_reference ~ '^[A-Z]{2,5}[0-9A-HJKMNP-TV-Z]{6}$')`.

`InsertCheck` relies on the default and skips a colliding row:

```sql
INSERT INTO checks (service_session_id, created_at)
VALUES ($1, $2)
ON CONFLICT (transfer_reference) DO NOTHING
RETURNING id, charge_vnd, transfer_reference;
```

No row returned means a collision: Go runs the insert again (the default draws a
new code), at most 5 times, then fails with an internal error. `ON CONFLICT DO
NOTHING` keeps the surrounding transaction usable, so no savepoint is needed.
`sales` never reads `store_profile` and does not import `internal/store`.

Both call sites (`commit.go` for a new Check, `check_restructuring.go`
`splitDestinationID`) go through one helper, `insertCheckWithReference`.

---

## 5. Capabilities

New capability **`store.administer`**, held by Manager only. It guards
`PUT /store/profile` and the Quản lý tab. It is separate from `staff.administer`,
which is about Staff Identities, and from `features.administer`.

The web's planned tab entry, which used `staff.administer` as a placeholder,
becomes a real tab guarded by `store.administer`.

---

## 6. Commands and Reads

All in `internal/store`, outside feature gating.

| Route | Guard | Response `data` |
| --- | --- | --- |
| `GET /store/public-profile` | none | `{ store_name }` |
| `GET /store/profile` | authenticated | `StoreProfileResponse` |
| `PUT /store/profile` | authenticated + `store.administer` | `StoreProfileResponse` |
| `GET /store/banks` | authenticated | `[{ bin, code, short_name, name }]` (§6.2) |

`StoreProfileResponse`:

```json
{
  "store_name": "The MAY Coffee",
  "address": "",
  "hotline": "",
  "transfer_prefix": "MAY",
  "vietqr": {
    "bank_bin": "970422",
    "bank_short_name": "MBBank",
    "account_number": "0987654321",
    "account_name": "NGUYEN THU NGAN"
  },
  "updated_at": "2026-12-08T09:00:00+07:00"
}
```

`vietqr` is `null` when unconfigured. `bank_short_name` is resolved from the
embedded list at read time.

The public read returns only the name: the sign-in screen needs nothing else, and
there is no reason for any LAN device to read the bank account unauthenticated.

### 6.1 `PUT /store/profile`

Body: `request_id`, `store_name`, `address`, `hotline`, `transfer_prefix`,
`vietqr` (object or `null`). A full replace.

1. Normalize (§3.1), then validate. Each field has its own error code (§8), the
   codebase's convention, so the web can put the message under the right input.
2. Run on the shared mutation pipeline: idempotency by `request_id` (ADR-005),
   authority reloaded in the transaction, `store.administer` required.
3. `SELECT … FOR UPDATE` the row, write the new values, `updated_at`,
   `updated_by_staff_identity_id`.
4. When anything changed, persist one `STORE_PROFILE_UPDATED` Audit Event in the
   same transaction (ADR-048) with `{ before, after }`. An unchanged save returns
   200 and writes no event.

Last write wins; there is no version check. Two Managers editing at once is not a
real case for one cafe, and the audit keeps both writes.

### 6.2 Bank list

`internal/store/banks.json`, embedded with `go:embed`, built once from
`https://api.vietqr.io/v2/banks` (78 entries on 2026-12-08), keeping `bin`, `code`,
`shortName`, `name`. Every entry is kept, not only `transferSupported = 1`: that
flag is about vietqr.io's own transfer API, and filtering on it would drop banks a
cafe may use (HSBC, Citibank, Standard Chartered, GPBank and others). One BIN,
`971022`, is listed twice (BaoKim, ViCasso); the first entry in API order is kept,
so the list has 77 unique BINs. `GET /store/banks` returns it sorted by
`short_name`. The file records its source and date in a sibling `banks.README.md`.

### 6.3 Sales

`CheckResponse` gains `transfer_reference`. No route changes. Swagger and orval
regenerate.

---

## 7. Web

### 7.1 Store name

`useStoreName()` in `web/src/lib/` reads `GET /store/public-profile` through React
Query. The last value is kept in localStorage and used as `initialData`, so screens
do not flash; `BRAND_NAME` is the fallback before the first answer. The three
places that show the name as text (POS header, auth header, sign-in view) switch
to the hook. `BrandLogo` keeps `BRAND_NAME` as its `aria-label`: it labels the
MAY Coffee artwork, which does not change with the profile.

After a successful profile save, the Quản lý tab updates the cached value.

### 7.2 Quản lý → "Thông tin Quán & VietQR" (`/manage/store`)

Removed from `PLANNED_MANAGE_TABS`; a real tab and route guarded by
`store.administer`.

Two columns, the form on the left and a preview on the right, as in
`design-system/pos-cafe/pages/settings.html`.

- **Hồ sơ quán:** Tên quán, Địa chỉ, Hotline, Tiền tố mã chuyển khoản, with the hint
  "Áp dụng cho đơn tạo sau khi lưu".
- **VietQR:** a switch "Nhận chuyển khoản VietQR". Off saves `vietqr: null`. On
  shows a searchable bank picker (short name, full name or code), Số tài khoản, and
  Tên chủ tài khoản, which shows the normalized uppercase form under the input as
  the Manager types.
- **Xem trước:** a real QR for a sample 45.000 đ and the reference
  `<prefix>XXXXXX`, drawn with the same builder the POS uses, with the note "Quét
  thử bằng app ngân hàng để kiểm tra tên người nhận trước khi dùng." Shown only
  while the VietQR section is complete and valid.
- Lưu uses one `request_id` per save intent and toasts on success. Server field
  errors map onto the inputs. Leaving the tab with unsaved changes asks
  "Bỏ các thay đổi chưa lưu?" through TanStack Router's `useBlocker`, the same
  confirm the catalog linker uses for a dirty group.

### 7.3 POS payment dialog

The draft panel's "Tiền mặt / VietQR" switch becomes live and chooses which tab
the payment dialog opens on. `PaymentDialog` gains the two tabs; it is used for
takeaway and dine-in through `pos-payment-dialog.tsx`, so both get VietQR.

VietQR tab states:

1. **Not configured** (`vietqr` is `null`): "Chưa cấu hình VietQR", with a link to
   the Quản lý tab when the session holds `store.administer`.
2. **Draft not committed:** the dialog shows the draft subtotal and a button
   **"Chốt đơn & tạo mã QR"**. Commit is explicit: the QR needs the authoritative
   balance and the Transfer Reference, which exist only after Commit. A customer
   who then walks away leaves a committed, unpaid Session that Phase 08's abandon
   flow already handles.
3. **Committed:** the QR (`qrcode.react`, SVG) for the open Check's balance and its
   Transfer Reference; bank short name, account number, account holder; the
   Transfer Reference in large monospace; "Đơn #14" or the table name beside it.
   **"Đã nhận tiền (Enter)"** calls the existing Manual QR command, then the same
   automatic submit and result screen as cash ("Đã nhận chuyển khoản").

Request ids follow the cash flow: one per intent, kept across retries. Errors from
the Manual QR command use the existing messages (`error-messages.ts`).

### 7.4 VietQR builder

`web/src/lib/vietqr.ts`: `buildVietQrPayload({ bin, accountNumber, amountVnd,
reference }): string` and `crc16Ccitt(input): string`, pure, implementing §3.3.

---

## 8. Errors

| Code | When |
| --- | --- |
| `STORE_NAME_INVALID` | `store_name` empty or over 80 characters |
| `STORE_ADDRESS_INVALID` | `address` over 200 characters |
| `STORE_HOTLINE_INVALID` | `hotline` over 20 characters or with other characters |
| `TRANSFER_PREFIX_INVALID` | `transfer_prefix` not 2–5 letters A–Z |
| `VIETQR_BANK_UNKNOWN` | `vietqr.bank_bin` is not in the embedded list |
| `VIETQR_ACCOUNT_NUMBER_INVALID` | `vietqr.account_number` not 6–19 letters or digits |
| `VIETQR_ACCOUNT_NAME_INVALID` | `vietqr.account_name` not 2–50 letters and spaces |
| `INVALID_INPUT` (existing) | malformed body or missing `request_id` |
| `FORBIDDEN` (existing) | `PUT /store/profile` without `store.administer` |

Vietnamese messages are added to `web/src/lib/error-messages.ts`.

---

## 9. Testing

Backend:

- Unit: normalization (diacritics, `đ`, spaces, case), each field rule, complete
  vs absent VietQR, bank list loads and has unique BINs, the insert retry loop
  (a fake insert that collides first).
- Integration (PostgreSQL template): seeded profile readable; public read returns
  only the name; save, idempotent replay, unchanged save writes no Audit Event,
  changed save writes one with `before`/`after`; Cashier is refused; unknown BIN
  refused; database constraints reject a half-configured VietQR.
- Sales integration: Commit and Split produce Checks with references carrying the
  current prefix; a prefix change does not alter existing Checks; `CheckResponse`
  carries the reference.
- Schema: `generate_transfer_reference()` output matches the pattern; a raw
  `INSERT INTO checks` gets a reference; a duplicate reference is rejected.

Web:

- `vietqr.ts`: CRC16 against known vectors; full payloads compared with
  known-good VietQR strings; amount and reference encoding; length prefixes.
- Manage tab: loads the profile; name normalization preview; VietQR switch off
  sends `null`; field errors land on inputs; guard on unsaved changes.
- Payment dialog: VietQR not configured, not committed (commit button), committed
  (QR, reference, confirm calls Manual QR with the balance), result screen;
  default tab from the draft panel switch.
- `useStoreName`: fallback, cached value, updated after a save.

Manual UAT: scan the preview and a real POS QR with at least two bank apps;
confirm the amount, the account holder name and the content arrive as expected.

---

## 10. Approaches Considered

1. **New `internal/store` slice with a typed single-row table** (chosen). Business
   data gets its own slice; the database enforces every rule.
2. **Inside `internal/platform` next to Store Features.** Fewer packages, but
   `platform` is shared infrastructure, and the profile is business data.
3. **Generic `store_settings` key/value table.** Ready for future print settings,
   but loses types and database constraints and needs per-key validation code.

QR generation on the server (`GET /sales/checks/{id}/vietqr`) was considered and
rejected: one more endpoint, the amount would still travel from the client for a
partial payment later, and the client already holds every input.

Using `api.vietqr.io` images, as the prototype does, was rejected (§1 Anti-goals).

A lazily created Transfer Reference, generated when the cashier opens the VietQR
tab, was rejected: it needs a separate idempotent command for no real saving.

---

## 11. Decisions

Recorded in `spec/decisions.md`:

- **ADR-067: The Store Profile is one typed row, with a public read of the name
  only.** The sign-in screen needs the name before authentication; nothing else is
  public.
- **ADR-068: Every Check carries a Transfer Reference fixed at creation.** Prefix
  plus 6 Crockford characters, unique, generated by the column default in the
  inserting transaction with retry on conflict; the prefix is frozen per Check. It is the hook for a future
  bank webhook; it is not a Payment's `transaction_reference`.
- **ADR-069: The VietQR payload is built on the client, offline, from an embedded
  bank list.** No third-party QR or bank-list service at runtime.

---

## 12. Left to the builder

- sqlc query shapes beyond `InsertCheck`, Go type names, the handler layout of
  `internal/store` (following `internal/platform/features` and `internal/tables`).
- The PL/pgSQL backfill's exact form.
- Component structure of the Quản lý tab and the dialog tabs, and microcopy beyond
  the labels above.
- Swagger annotations and orval regeneration.

## 13. Delivery

One branch, `feat/ba-2-store-profile-vietqr`, one commit per step, one pull request
at the end. Two plans: backend, then web.

Backend:

1. Migration `000021`, sqlc queries.
2. `internal/store` domain: normalization, validation, bank list, with unit tests.
3. `internal/store` commands, reads, routes, `store.administer`, errors, swagger;
   integration tests.
4. `sales`: `insertCheckWithReference`, both call sites, `CheckResponse`;
   integration tests.
5. `CONTEXT.md` terms (§2), ADR-067 to ADR-069, `ROADMAP.md` and the BA ticket.

Web:

6. orval regeneration, `vietqr.ts` with tests, `qrcode.react`.
7. `useStoreName` replacing `BRAND_NAME` uses.
8. Quản lý tab "Thông tin Quán & VietQR".
9. POS payment dialog VietQR tab, draft-panel switch, dine-in.
