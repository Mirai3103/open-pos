# Two service modes, with the Table optional

Status: approved by the owner in conversation on 2026-12-27.

## 1. Intent

Guests order at the counter, get their drinks, and pay later. When they order, nobody knows where they will sit. When the cafe is full, staff may put out a temporary table that does not exist in the app.

Today neither mode fits: a dine-in Session requires a Table, and a takeaway must be fully paid before it goes to the bar. Pressing "Tại bàn" on a takeaway that already has items leaves it in "Đơn chờ" and starts an empty order, so the items seem lost.

**Goal:** an order is either **Tại chỗ** or **Mang về**. A Table is optional information on a "Tại chỗ" order. Changing the mode never loses items.

**Failure would be:** staff picking a false Table to get past a screen, retyping an order, or the bar making a takeaway cup for a seated guest.

## 2. Approaches

| Approach | Trade-off |
|---|---|
| **A. Mode is a switch on the order, the Table is optional, with a reminder (chosen; the owner's idea)** | Fewest concepts and steps; temporary tables just work. Staff can ignore the reminder. |
| B. Separate "Khách chưa có bàn" button on the floor view, plus a dialog to convert a takeaway | Leaves today's switch alone, but adds two entry points for one idea. |
| C. Table required before payment, or a "temporary table" choice | Too late or an extra step per order; forces a false choice for a temporary table. |

The reminder matters when the guest sits at a real Table: until it is assigned, the floor shows that Table as free, and a guest QR order from it opens a second Session, so the party gets two bills.

## 3. Behavior

### Mode switch

```
[ Tại chỗ ●]  [ Mang về ]
[ Chọn bàn ▾ ]   #S00008          <- only for Tại chỗ
```

- With no order open, the switch only chooses the mode. The Session is still opened by the first item, in that mode, so no empty Sessions appear. The starting mode stays "Mang về".
- With an order being drafted, the switch changes that same Session, in either direction. Service Number, items, notes, quantities and discounts are kept. Prices are the same in both modes.
- Changing to "Mang về" releases the chosen Tables.
- The switch is locked once anything has been committed to a Check, paid, or sent to the bar. The server enforces this too.
- The switch no longer navigates to the floor view or starts another order.

### Table picker

- "Chọn bàn" opens the picker over the POS; it does not open by itself. After a choice it shows the Table names.
- With no order open, choosing Tables opens the "Tại chỗ" Session at them, as the floor view does.
- An occupied Table can be shared and shows the other Service Numbers. The bills stay separate; "Gộp bàn" joins them.
- Tables can be chosen or changed at any time while the Session is active, including after sending to the bar. The picker still needs at least one Table to save.
- With no Table, the button uses the warning color. Sending to the bar, further rounds, payment and closing all work without one.

### "Đơn mới"

- A new "Đơn mới" button sets the current order aside and starts an empty one. The order stays in "Đơn chờ". It replaces pressing "Mang đi" from a Table's order; where "Lưu chờ" already does this for a draft, it stays.

### Floor view

- Tapping a Table works as today.
- A strip lists active "Tại chỗ" Sessions with no Table, oldest first: `⚠ 2 đơn chưa có bàn: [#S00008 · 12 phút] [#S00011 · 3 phút]`. Tapping one opens it in the POS. It is hidden when there are none.

### Wording

- "Tại chỗ" and "Mang về" replace "Tại bàn", "Tại quán" and "Mang đi" as mode names everywhere: POS, bar display, tickets, labels, bills, history and reports.
- The bar display, kitchen tickets and cup labels show "Tại chỗ" for a dine-in Session with no Table, never "Mang về".
- Cancel and merge messages identify a Session with no Table by its Service Number, and cancelling it does not say a Table will be freed.

## 4. What changes

- **Sales API, start dine-in:** `table_ids` may be empty or omitted. Duplicate, unknown and unavailable Tables are still refused. Responses, audit details and fingerprints use `[]`, never null. `DINE_IN_TABLE_SELECTION_REQUIRED` is removed on both sides.
- **Sales API, new command:** set the service mode of a Session. In one transaction it locks the Session, checks that it is active, in the open Shift, and has no Check and no Order, changes the mode, releases Tables when it becomes takeaway, and writes the audit events. It needs `sales.operate` and is idempotent like the other commands.
- **Preparation API:** queue units gain `service_mode`; the bar display and its printing stop inferring the mode from Table names.
- **Web:** the switch, picker, "Đơn mới", strip and wording above.
- **Generated code:** OpenAPI, sqlc and the web client are regenerated.
- **Docs:** `CONTEXT.md` and the domain rationale state that a dine-in Session may have no Table and that the mode can change while drafting.
- **Database:** no schema change is expected.

## 5. Tests

- Dine-in start with no Table: success, audit, replay.
- Mode change both ways keeps the number and items; to takeaway releases Tables; refused after commit, payment or submit, and on an ended Session, leaving it unchanged.
- A Session with no Table goes through send unpaid, second round, payment and close; another gets a Table after sending.
- The queue returns `service_mode` for dine-in with and without a Table, and for takeaway.
- Web: switch before and after the first item, locked switch, picker, "Đơn mới", strip filter and order, and mode wording on cards, tickets, labels and bills.

## 6. Non-goals

- Changing the mode after an order is committed, paid or sent.
- A free-text location note. Staff find the guest by Service Number (assumed; asked twice, not answered).
- Temporary Tables as a concept, or linking a guest QR order to a Session with no Table.

## 7. Left to the builder

Component boundaries, exact styling within the design system, and refresh of the strip, reusing the existing active-Sessions read.
