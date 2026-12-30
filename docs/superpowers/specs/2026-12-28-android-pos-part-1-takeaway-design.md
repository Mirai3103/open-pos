# Android POS, part 1: connection, sign-in, and takeaway cash sales

Date: 2026-12-28
Status: delivered (Part 1 implemented; emulator acceptance passed, real-tablet sign-off pending)

Items marked **[call]** were decided by the author, not by the owner. Everything else was
stated or confirmed by the owner during brainstorming.

## 1. Intent

The cafe intends to use an Android tablet as its cashier POS machine. The web app already
covers the full POS and opens in a tablet browser, but the owner wants a native app because:

1. it should run more smoothly on Android devices with little RAM;
2. it should connect to peripherals (printers, cash drawer) more reliably.

The app is for the cashier. It is not a port of the whole web app.

No tablet or peripheral has been bought yet, and the cafe is not in production.

## 2. The whole app, and where this part fits

| Part | Scope |
| --- | --- |
| **1 (this document)** | Server connection, PIN sign-in and lock, takeaway orders, cash payment, pending orders |
| 2 | Dine-in: floor, extra rounds, table changes, merge, check split; VietQR |
| 3 | Sales Shift: open, close, cash count, cash movements |
| 4 | Peripherals: receipts, kitchen tickets, cup labels, cash drawer |

Each part gets its own design. Permanently on the web: menu, staff and promotion management,
inventory and recipes, reports, the KDS, sales history, and audit.

### Goals of part 1

- A cashier can sell a takeaway order for cash, from sign-in to completion, on the tablet.
- The owner can judge smoothness on a cheap tablet before spending money on peripherals.

### Non-goals of part 1

- Dine-in, VietQR, check split, refunds, payment voids, cancelling submitted items.
- Opening or closing a shift (done on the web for now).
- Any printing, and any printing abstraction prepared ahead of part 4.
- Guest QR orders, scanning a QR code to find the server, portrait or phone layouts, sounds.
- A custom visual theme.

### Anti-goals

- An offline register. The app never queues a write to send later.
- A sale state machine on the device that can disagree with the server.
- Recording one payment twice.
- A native app that is no lighter than the browser.

## 3. Constraints

- `apps/android/AGENTS.md` is binding: Kotlin, Compose only, minSdk 24, no Google services,
  the low-RAM budget, 48dp touch targets, Vietnamese copy in `strings.xml`, no remote fonts.
- Standard Material 3 through `MaterialTheme` tokens, with the existing `OpenPosTheme`.
- The Core POS server on the staff LAN is authoritative. A separate machine must run it.
- **No server change is needed.** Part 1 uses existing endpoints under `/api/v1`, plus `/health` and
  menu images under `/media/catalog/`, which are served from the root.
- `targetSdk` stays 37, which has two consequences on newer Android: LAN connections need a runtime
  permission (5.1), and tablets ignore an orientation lock (5.3).
- `CONTEXT.md` defines a Supported POS Client as "a browser device". Part 1 widens the term to
  include the native Android app and records an ADR (next free number). The rest of the
  definition stands: PIN per person, no device trust, no offline transaction queue. **[call]**

## 4. Approaches considered

**Native or wrapped web.** Wrapping the web app in a WebView would reuse every screen, but still
runs a browser engine on the low-RAM device, which defeats reason 1. Decided: fully native.

**What to do about peripherals while there are none:**

- **A. Sell first, print last (chosen by the owner).** Parts 1 to 3 need only a tablet or an
  emulator, so smoothness is proven before hardware is bought. The app cannot print until part 4.
- **B. Print first against an emulated printer.** Tackles the peripheral reason early, but an
  emulator does not reveal real faults (Vietnamese glyphs, cutting, dropped connections).
- **C. Target an all-in-one POS device (Sunmi, iMin).** Compact, but tied to a vendor library and
  requires buying hardware first.

**Layout.** Three layouts were mocked up: large photos with categories on top, text-only tiles, and
small photos beside names with categories on the left. The owner chose the third.

**Tapping an item.** Ask first then add (chosen), or add with defaults and fix in the cart. The
second saves a tap, but forgetting to change the size undercharges the customer.

## 5. Behaviour

### 5.1 Server address

- First launch shows one screen: server address (example `192.168.1.10:8080`) and "Kết nối".
- Normalisation: trim, drop trailing slashes, add `http://` when no scheme is given; scheme-less
  input without an explicit port defaults to `:8080` and any typed path/query is dropped. An
  `https://` address is accepted. **[call]**
- "Kết nối" calls `GET /health`. Only a successful answer in the expected shape is saved. Failures
  distinguish "no answer from this address", "this is not an Open POS server", and "the server is
  running but not ready". The typed text stays.
- On Android 17 and later the app must hold the `ACCESS_LOCAL_NETWORK` runtime permission before it can
  reach the server; without it a connection typically just times out. Ask when "Kết nối" is tapped, with
  a line saying why. If denied, say that the permission is missing (not that the address is wrong) and
  link to the app's settings. Check it again on every start. Older versions show nothing. **[call]**
- The sign-in screen shows the saved address with "Đổi máy chủ". Changing it discards the token.

### 5.2 Sign-in and lock

- Fields: Staff Login Code (uppercased) and a 4 to 8 digit PIN on an on-screen pad.
- `POST /auth/sign-in`, then `POST /auth/workspace` with `cashier`, then the sales screen. There is
  no workspace picker. When the server refuses the workspace, the app signs out and says that this
  account has no cashier permission.
- The bearer token is kept in app-private storage so an app restart does not force a new sign-in
  **[call]**. The last login code is prefilled **[call]**. The PIN is never stored.
- On start and on return to the foreground, `GET /auth/session` decides: authenticated, locked, or
  signed out. If the answer is authenticated without the `cashier` workspace, declare it again.
- The server owns the lock policy (5 minutes for a cashier) and the 12-hour session. The app sends
  `POST /auth/activity` on real touches, at most once every 30 seconds, and never for background work.
- "Khóa máy" calls `POST /auth/lock`. The lock screen covers everything, shows who is signed in, and
  offers PIN unlock (`POST /auth/unlock`) and sign-out.
- A `401` leads to sign-in, **except from unlock**, where the server also answers `401` for a wrong PIN.
  After a failed unlock, read `GET /auth/session`: still locked means a wrong PIN, signed out means
  sign-in. This deliberately differs from the web, which clears its session on any `401`. **[call]**
- The server refuses `/auth/sign-out` for a locked session, so signing out from the lock screen discards
  the token on the device, as the web does. That server session stays locked until it expires.
- A `403` triggers a session read: locked shows the lock screen, otherwise
  the refusal is a permission message.
- The current order survives lock, sign-out, and restart because it lives on the server. The app
  stores only the active Service Session id and re-reads it.

### 5.3 Sales screen

Landscape only. Designed at 1280x800dp and must stay usable from 960x600dp **[call]**. Recent Android
versions let a tablet rotate regardless of the app's lock, so portrait shows a "Xoay ngang máy để bán
hàng" screen and keeps the state underneath, including an open payment. **[call]**

> **Superseded for phones (2026-12-30):** this expanded landscape layout remains the
> `>= 600dp` layout, but the orientation lock and portrait cover were removed and
> compact widths (`< 600dp`) use a phone portrait layout. See
> [`2026-12-30-android-pos-phone-portrait-design.md`](2026-12-30-android-pos-phone-portrait-design.md).

```
+--------------------------------------------------------------------------------+
| Open POS                              Đơn chờ (2)   Thu ngân 01   Khóa máy     |
+--------------+----------------------------------------------+------------------+
| Cà phê Việt  | Tìm món theo tên hoặc chữ cái đầu            | Đơn mang về  Hủy |
| Cà phê Âu    | [ảnh] Cà phê đen đá    [ảnh] Cà phê đen nóng | Cà phê sữa đá    |
| Trà sữa      |       Từ 25.000 đ            25.000 đ        |  Size M  - 2 +   |
| Đá xay       | [ảnh] Cà phê sữa đá 2  [ảnh] Cà phê sữa nóng |                  |
| ...          |       Từ 29.000 đ            29.000 đ        | Tổng   166.000 đ |
|              |                                              | [Lưu chờ][Thu tiền]
+--------------+----------------------------------------------+------------------+
```

- Categories are a scrolling column on the left. Items are two columns with a small photo, name,
  price ("Từ" plus the lowest size price when sized), and the quantity already in the order.
- Search uses the web's matching rules (name, acronym, category name, diacritics removed;
  `apps/web/src/lib/search.ts`) but always covers the whole menu. The web searches only inside the
  selected category. While there is search text no category is highlighted; tapping one clears the
  search. There is no "Tất cả" entry. **[call]**
- "Tại chỗ", "Bàn" and "Ca làm" appear in the mockups to show the final layout. They are **not**
  shown in part 1, because a control that does nothing misleads the cashier. **[call]**
- Without an open Sales Shift the menu stays visible, the order panel explains that a shift must be
  opened on the web, and selling is disabled. It enables itself when a shift opens.

### 5.4 Building an order

- Tapping an item with no sizes and no modifier groups adds it at once. Any other item opens the
  picker: size, modifier groups with their rules, preparation note (200 characters), quantity, and a
  confirm button carrying the line total.
- The first size and the default options are preselected, as on the web.
- Tapping an order line reopens the picker with its current choices. Minus, plus, and remove act on
  the line directly; minus at quantity 1 removes the line. **[call]**
- Choices that sold out or were retired are named in the picker and block confirmation until the
  cashier picks again. Nothing is dropped or replaced silently.
- The first item opens a takeaway Service Session. Every edit goes to the server and the screen shows
  the returned projection.
- Discount lines and totals come from the server estimate. The app never computes a discount.
- "Lưu chờ" leaves the draft on the server and clears the panel.
- "Hủy đơn" asks for confirmation, then calls `abandon`. It is available only when the order holds no
  money and has no Order, following the web's `canAbandon`.

### 5.5 Cash payment

- "Thu tiền" opens a dialog: total, customer tender, change, quick tenders (the exact amount and up
  to three larger notes), a number pad with `000` and backspace, and a confirm button. There is no
  VietQR tab in part 1.
- Confirming runs three server steps: **commit** the draft, **pay** the committed Check balance in
  cash, **submit** to the bar.
  - If the committed balance differs from the total on screen, stop before paying, clear the tender,
    and ask the cashier to confirm the new amount.
  - If commit settles the bill at 0 đ, skip payment and submit.
  - If commit is refused because of an item, return to the order with the reason.
  - Change shown after payment is the server's figure.
- The result screen shows the change in large type and whether the bar has the order. A failed submit
  never reads as a failed payment: it says the money is recorded and offers "Gửi bếp lại".
- "Khách tiếp theo" clears the panel for a new order.

### 5.6 Pending orders

- "Đơn chờ (n)" opens a list of active **takeaway** sessions. Dine-in sessions are left out until
  part 2 **[call]**.
- Each row has the number, state, item summary, total, age, and preparation progress. States, labels
  and order follow the web: Sẵn sàng hoàn tất, Chờ gửi bếp, then Đang soạn, Chờ thu tiền and Đang pha
  chế by age.
- The session list carries no discount estimate, so a draft's row shows its undiscounted subtotal labelled
  "Tạm tính". Opening the order shows the real figure. Committed orders show what their Checks charge.
  **[call]**
- Tapping a row opens the order in the right panel with the one action its state allows: edit, collect
  cash, send to the bar, wait, or "Hoàn tất" (`close`) once every item is done.
- After closing, a short confirmation shows the sale number and total. **[call]**

### 5.7 Live updates and lost connection

- While signed in and in the foreground, long-poll `GET /changes` and refetch what the topics name.
  This is how a sold-out item, an opened shift, or finished drinks appear without a manual refresh.
- The server holds this request for up to 10 seconds, but the existing client reads for 5 and
  caps a whole call at 10, so the long poll needs both limits raised.
- When the server cannot be reached: a persistent banner, selling controls disabled, what is on screen
  stays readable, automatic retry with backoff, and a full refetch on recovery.

## 6. Correctness rules

- **The server projection decides the phase.** Port the derivation in
  `apps/web/src/features/pos/lib/phase.ts` with its test cases. Hold no separate sale state.
- **One request id per intent.** Each command carries a UUIDv7 `request_id`. Commit, pay, and submit
  each keep their id across retries of the same intent, and a different session starts fresh
  (`checkout-ids.ts`). This is what prevents a double charge when a response is lost.
- After a `409`, or an unknown outcome followed by an app restart, re-read the session before offering
  any action.
- Only one command runs per order at a time. Controls that would conflict are disabled meanwhile.
- A refetch that began before a command must not overwrite that command's result.
- Money is whole VND in `Long`.
- Known server error codes use the wording in `apps/web/src/lib/error-messages.ts`. Unknown codes get a
  generic message, never raw server text.

## 7. Low-RAM rules

- Server images are originals (sample photos are 115 to 150 KB each), so the app decodes them at
  thumbnail size with a bounded memory cache and a disk cache. A missing image shows a placeholder.
- Lists are lazy with stable keys. No background work continues when the app is not visible.

## 8. Testing and acceptance

- JVM unit tests for the pure rules: phase, request ids, selection, pricing display, search, tender
  suggestions, pending order sorting, address normalisation.
- API client tests against a fake HTTP server, including: a wrong unlock PIN that does not sign out, a lost response to pay followed by a retry
  that sends the same id, `401`, locked `403`, and `409`.
- Instrumented/Compose UI tests are not used (policy changed 2026-12-28, see `apps/android/AGENTS.md`):
  the picker, payment dialog, no-shift state, fullscreen and orientation are verified manually on an
  emulator/device; automated coverage stays in JVM unit tests.
- Manual run against a real seeded server, using a **release** build on an emulator with 2 GB RAM:
  1. connect, sign in, sell a sized item with a topping for cash, finish it after the KDS marks it done;
  2. hold an order, serve another customer, reopen the first and collect;
  3. cut the network during payment, restore it, retry, and confirm exactly one payment;
  4. lock mid-order, unlock, and find the order intact;
  5. mark an item sold out on the web while its picker is open;
  6. on an Android 17 emulator, deny then grant local network access, and rotate during payment.
- Install and launch on an Android 7 (API 24) emulator and complete step 1.
- Smoothness **[call]**: menu scrolling has no visible stutter on that emulator, and total memory (PSS)
  stays under 250 MB after 15 minutes of use without steady growth. An emulator is only an early
  signal; the owner's judgement on a real tablet closes this part.

## 9. Left to the builder

- Package and class structure, navigation, state holders, and how API models are produced (by hand for
  the endpoints used, or generated), within the AGENTS.md limits on DI and libraries.
- The image library or a small in-house loader, checked against minSdk 24 and no Google services.
- Exact spacing, component variants, and motion within Material 3.
- Updating `apps/android/AGENTS.md`, `ROADMAP.md`, and the glossary alongside the code.
