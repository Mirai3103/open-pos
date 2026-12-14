# apps/guest — agent guide

Mobile-first QR table-ordering SPA for **The MAY Coffee** (`/guest/t/:token`). Read this before changing UI or behavior here.

## What this app is

A standalone React 19 + Vite + Tailwind CSS v4 guest web app designed for customers scanning a table QR code on LAN/Wi-Fi. It runs offline-friendly for assets (self-hosted `@fontsource/playfair-display` and `@fontsource/be-vietnam-pro` fonts, local `qrcode.react` VietQR SVG rendering) while keeping all order and bill mutations strictly online-only (never queues writes offline).

## UI primitives & Base UI

- **https://base-ui.com/llms.txt** — official LLM-friendly documentation index for **`@base-ui/react`** (pinned `^1.8.0`). Check it before adding or modifying interactive components.
- Prefer `@base-ui/react` sub-path imports over DIY overlays, focus traps, scroll locks, tab keyboard handlers, or toast timers:
  - `@base-ui/react/drawer` (`Drawer.Root`, `Drawer.VirtualKeyboardProvider`, `Drawer.Portal`, `Drawer.Backdrop`, `Drawer.Viewport`, `Drawer.Popup`, `Drawer.Content`, `Drawer.Title`, `Drawer.Description`, `Drawer.Close`) — swipe-to-dismiss bottom sheets (`ItemCustomizerSheet`).
  - `@base-ui/react/tabs` (`Tabs.Root`, `Tabs.List`, `Tabs.Tab`, `Tabs.Indicator`, `Tabs.Panel`) — top navigation (`Thực đơn` / `Đơn của bàn`) and horizontal menu category tabs.
  - `@base-ui/react/toast` (`Toast.createToastManager`, `Toast.Provider`, `Toast.Portal`, `Toast.Viewport`, `Toast.Root`, `Toast.Content`, `Toast.Title`) — swipe-dismissible status notifications via `src/lib/toast.ts`.
  - `@base-ui/react/radio-group` + `@base-ui/react/radio` — required single-select options (sizes, required modifier groups).
  - `@base-ui/react/toggle-group` + `@base-ui/react/toggle` — optional single-select modifier groups (tap active chip to deselect).
  - `@base-ui/react/checkbox-group` + `@base-ui/react/checkbox` — multi-select modifier groups.
  - `@base-ui/react/number-field`, `@base-ui/react/field`, `@base-ui/react/button` — quantity steppers, labeled form controls, and buttons.
- Exact TypeScript prop/CSS-var/data-attribute definitions for the installed version are in `node_modules/@base-ui/react/*` (or `apps/web/node_modules/@base-ui/react/*` in this workspace).

## Layout

| Path | What |
| --- | --- |
| `src/index.css` | Zen Specialty Tailwind v4 `@theme` tokens, self-hosted font imports, `#root { isolation: isolate; }` for Base UI portals, `scroll-padding-*` for sticky bars, and `prefers-reduced-motion` guard. |
| `src/App.tsx` | Guest token parsing, initial load & 6s visibility-aware polling, cart/order/bill handlers, `Tabs.Root`, and `Toast.Provider` + `GuestToastViewport`. |
| `src/components/guest-header.tsx` | Sticky store/table header and Base UI `Tabs.List` + animated `Tabs.Indicator`. |
| `src/components/menu-view.tsx` | Paused-order banner, category `Tabs`, editorial item list with quick-add `+`, and floating cart bar. |
| `src/components/item-customizer-sheet.tsx` | Swipeable Base UI `Drawer` for item sizes, modifiers, preparation note, and quantity (`1..20`). |
| `src/components/cart-view.tsx` | Cart review, inline quantity stepper (`44×44px` targets), server-confirmation notice, and idempotent order submit. |
| `src/components/table-orders-view.tsx` | Pending rounds, recent rejected rounds, confirmed item preparation statuses, totals, and bill request. |
| `src/components/vietqr-card.tsx` | Local EMVCo/NAPAS VietQR SVG card (`buildVietQrPayload`) with clipboard copy fallback. |
| `src/components/state-screen.tsx` | Full-page states (`loading`, `invalid_token`, `feature_disabled`, `table_unavailable`, `network_error`). |
| `src/lib/` | `api.ts`, `cart-store.ts`, `format.ts`, `guest-helpers.ts`, `pricing.ts`, `vietqr.ts`, `toast.ts`, and unit tests. |

## Commands

Run from `apps/guest/` (or via `task guest:<name>` if wired in the root Taskfile):

```powershell
bun install          # install/link workspace dependencies
bun run dev          # Vite dev server
bun run test         # bun test (unit/helper suites)
bun run lint         # oxlint
bun run build        # tsc -b && vite build -> dist/
```

## Rules

- **Use Base UI primitives for interactive UI.** Do not replace `Drawer`, `Tabs`, `Toast`, `RadioGroup`, `CheckboxGroup`, `ToggleGroup`, `NumberField`, or `Field` with custom focus traps, keydown-only tabs, or manual `setTimeout` toast state.
- **Preserve exit animations on `Drawer`.** Keep `ItemCustomizerSheet` target data mounted while `open` transitions to `false`, and clear it inside `Drawer.Root`'s `onOpenChangeComplete`.
- **Keep CSS transitions consistent with Base UI data attributes.** When styling `data-starting-style`, `data-ending-style`, `data-swiping`, or `--drawer-swipe-*` / `--toast-swipe-*`, keep animated properties aligned with `transition-*` (e.g. `transform` with `transition-[transform,opacity]`, not mixing `translate` and `transform`).
- **Keep assets offline-capable and writes online-only.** Never load external Google Fonts, external QR image APIs, or emoji icons, and never queue failed order/bill requests offline — preserve cart state and `client_request_id` for idempotent retry.
- **Keep touch & WCAG AA ergonomics intact.** Maintain `>= 44×44px` touch targets on mobile controls, visible `focus-visible` rings, `4.5:1` text contrast / `3:1` UI control contrast, and Vietnamese UI copy.
