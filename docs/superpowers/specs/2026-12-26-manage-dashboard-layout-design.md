# Quản lý: dashboard layout with a left sidebar

## Intent

The Quản lý area stacks two horizontal bars: the sales header and a row of up to
seven tabs. The tabs no longer fit and scroll sideways. Quản lý becomes a
full-screen dashboard with one navigation layer: a left sidebar.

## Approaches

- **A. Full-screen dashboard (chosen).** The sales header is not rendered on
  `/manage/*`. More room and one menu. Reaching Bàn or Pha chế goes through the
  counter first.
- **B. Keep the sales header, sidebar below it.** Less work and faster switching,
  but two menus and less height.

## Design

Sidebar, top to bottom:

- Brand mark and store name.
- **Thực đơn:** Món tạm hết (`/manage/availability`), Thực đơn & Topping (`/manage/catalog`).
- **Kho:** Nguyên liệu (`/manage/ingredients`), Tồn kho (`/manage/stock`), Công thức & Giá vốn (`/manage/recipes`).
- **Quán:** Nhân viên (`/manage/staff`), Thông tin Quán & VietQR (`/manage/store`), Cài đặt (`/manage/settings`, `features.administer`).
- "Về Quầy thu ngân" with the F1 hint, for `sales.operate`; F1 keeps working.
  Without it, a session with `preparation.operate` gets "Về Bếp KDS" instead: a
  barista can open Quản lý and would otherwise have no way out.
- The user menu.

Rules:

- An item is hidden under the same capability and Store Feature rules as today
  (`permittedTabs`). A group with no items is hidden.
- The existing counters (tạm hết, món, nhân viên) stay beside their items.
- The content area has its own header: page title on the left, and on the right
  the header controls that must not be lost: guest-request bell, clock, sound
  toggle, and whatever shift and pending-order controls the sales header shows on
  `/manage/*` today.
- Guest-request chime and drawer keep working while in Quản lý.
- Below the `lg` breakpoint the sidebar becomes a drawer opened from the content
  header.
- The lock overlay and Manager approval dialog are unchanged.

## Cài đặt (added after review of the first build)

- `/manage/settings` has every section of Cài đặt, device and store-wide.
- `/settings` keeps only the device sections: Store Features and the LAN QR move
  to Quản lý. A cashier or barista no longer sees the LAN QR.

## Non-goals

- Redesigning the content of the individual pages. They only get adjusted where
  the narrower width breaks them.
- Changing capabilities, or the existing routes and guards.
- Changing the layout outside `/manage/*`.
- A sidebar that collapses to icons.

## Left to the builder

Component boundaries, how the header controls are shared between the sales header
and the dashboard, sidebar width, and visual detail within the existing design
tokens.
