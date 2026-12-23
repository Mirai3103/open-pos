# POS sales screen layout

- **Date:** 2026-12-23
- **Status:** Approved in conversation
- **Scope:** `apps/web` only

## Intent

Rearrange the sales screen so the cashier picks items faster and reads the order more easily, following a rough black-and-white wireframe supplied by the user.

The wireframe shows layout only. **A control missing from it is not a removal:** every function the app has today stays.

## Goals

- Categories in a vertical rail, leaving more height for the item grid.
- Each item card shows its shortcut code and how many are already in the order.
- One consistent order panel across takeaway draft, dine-in and committed check.
- A "Lưu chờ" button to set the current takeaway aside.

## Non-goals

- Discounts (excluded by the domain rules; the wireframe line is dropped).
- Picking a table from inside the sales screen.
- Backend or API changes.
- New colours or typography: keep the current theme tokens.
- Redesigning other screens (the header is shared, so they see its change).

## Constraints

- Usable at 1366×768 with a manager's full set of navigation tabs, and still stacked below 960px.
- Touch targets stay at least 44px.
- F9, F4 and `/` keep their current meaning. "Lưu chờ" has no hotkey.

## Design

### Header

Brand, navigation tabs, then: shift status ("Đã mở ca" / "Chưa mở ca" / "Đang chốt ca"), "Từ bàn", "Đơn chờ (N)" with its ready badge and F4 hint, clock, sound, and a user-name menu holding "Khóa màn hình" and "Đăng xuất".

- "Đơn chờ" moves from the menu toolbar to the header and appears on the sales screen only.
- Shift status appears only for sessions that can sell.
- When width is short, right-side controls shrink to icons and counts and the user name to initials; if still short, inactive tabs show icons only. Nothing disappears.

### Menu area

- Left rail "Danh mục": "Tất cả" first, each category with its item count, scrolling on its own. When the menu area is too narrow for a rail, fall back to today's horizontal pills.
- Search bar above the grid, same matching as today.
- Card: image, name, price ("Từ …" when sized), category label as today, plus:
  - "N cỡ" badge, top right.
  - Quantity already in the order, top left: the sum of editable draft lines for that item. Hidden when zero.
  - Shortcut code, bottom right: the upper-cased acronym search already computes.
  - A shorter image well when the item has no image.

### Order panel

Takeaway draft, top to bottom:

1. Segmented "Tại bàn | Mang đi" (the app's wording, not the wireframe's "Mang về") and an icon button for "Hủy đơn" (same enablement and refund-first hint as today). "Tại bàn" goes to the floor plan.
2. Order number and item count.
3. Item rows: name and line total; size and modifiers on one line; preparation note; unit price "/món", quantity stepper and the delete button. Tapping the name still edits.
4. Subtotal, total, payment method toggle (cash / VietQR).
5. "Lưu chờ" beside "Thanh toán (F9)".

"Lưu chờ" is enabled when the draft has items. It only clears the screen for the next customer: the draft is already saved and appears under "Đơn chờ".

Dine-in uses the same frame: segmented control with "Tại bàn" active, then a table chip that opens the existing change-table dialog, with "Gộp bàn" beside it. "Mang đi" steps away to a new takeaway and leaves the table's session open. Rounds, "Đã gửi bếp", balance, warnings and all action buttons (including "Về sơ đồ bàn") stay.

The committed check panel takes the same header, row and footer styling. Its content and actions are unchanged.

## Approaches

**Table selection**
- *Keep the floor plan (chosen):* "Tại bàn" goes there; the chip changes tables. Reuses existing flows.
- *Picker inside the sales screen:* one screen switch fewer, but needs a new picker and a new way to open a dine-in session.

**Layout change**
- *Restyle the existing components (chosen):* flows, hooks and tests keep working.
- *New sales screen from the wireframe:* rebuilds checkout, dine-in and recovery flows for no functional gain.

## Testing

Update component tests where structure or labels move. Add tests for the category rail filtering, the in-order quantity badge, the shortcut code, and "Lưu chờ". Check the result in the running app at 1366×768 and 1920×1080.

## Left to the builder

Breakpoints, rail width, how the header and sales screen share the pending-orders drawer state, and whether shared pieces of the order panel become their own components.
