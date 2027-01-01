---
name: The MAY Coffee POS
colors-light:
  background: '#f7f2ea'
  foreground: '#2b1810'
  card: '#fffdf9'
  card-foreground: '#2b1810'
  popover: '#fffdf9'
  popover-foreground: '#2b1810'
  primary: '#6b3a1e'
  primary-foreground: '#fffaf2'
  primary-hover: '#4a2310'
  primary-soft: '#f3e6d8'
  secondary: '#efe2d0'
  secondary-foreground: '#4a2310'
  muted: '#efe7dc'
  muted-foreground: '#6f5a4b'
  accent: '#efe2d0'
  accent-foreground: '#4a2310'
  destructive: '#b42318'
  destructive-foreground: '#ffffff'
  destructive-soft: '#fbe9e7'
  success: '#2a7348'
  success-foreground: '#ffffff'
  success-soft: '#e5f1e8'
  warning: '#8f5d12'
  warning-foreground: '#ffffff'
  warning-soft: '#fbf0dc'
  info: '#376785'
  info-foreground: '#ffffff'
  info-soft: '#e4eef4'
  border: '#e2d6c6'
  input: '#d8c9b6'
  ring: '#8c4f24'
  brand: '#4a2310'
  scrim: '#1a110c'
  sidebar: '#f7f2ea'
  sidebar-foreground: '#2b1810'
  sidebar-primary: '#6b3a1e'
  sidebar-primary-foreground: '#fffaf2'
  sidebar-accent: '#efe2d0'
  sidebar-accent-foreground: '#4a2310'
  sidebar-border: '#e2d6c6'
  sidebar-ring: '#8c4f24'
colors-dark:
  background: '#1a110c'
  foreground: '#f3e9dc'
  card: '#241811'
  card-foreground: '#f3e9dc'
  popover: '#241811'
  popover-foreground: '#f3e9dc'
  primary: '#d9a66b'
  primary-foreground: '#1a110c'
  primary-hover: '#e6bb88'
  primary-soft: '#3a2818'
  secondary: '#33241a'
  secondary-foreground: '#f3e9dc'
  muted: '#2e2017'
  muted-foreground: '#b9a593'
  accent: '#33241a'
  accent-foreground: '#f3e9dc'
  destructive: '#f07167'
  destructive-foreground: '#1a110c'
  destructive-soft: '#3a1714'
  success: '#6fbf8a'
  success-foreground: '#1a110c'
  success-soft: '#1d2e22'
  warning: '#f2c14e'
  warning-foreground: '#1a110c'
  warning-soft: '#332a10'
  info: '#7fb1d1'
  info-foreground: '#1a110c'
  info-soft: '#16252f'
  border: '#3a2a1f'
  input: '#443225'
  ring: '#d9a66b'
  brand: '#f3e9dc'
  scrim: '#1a110c'
  sidebar: '#241811'
  sidebar-foreground: '#f3e9dc'
  sidebar-primary: '#d9a66b'
  sidebar-primary-foreground: '#1a110c'
  sidebar-accent: '#33241a'
  sidebar-accent-foreground: '#f3e9dc'
  sidebar-border: '#3a2a1f'
  sidebar-ring: '#d9a66b'
typography:
  display-xl:
    fontFamily: Cormorant Garamond
    fontSize: 32px
    fontWeight: '600'
    lineHeight: 38px
    letterSpacing: -0.01em
  headline-xl:
    fontFamily: Be Vietnam Pro
    fontSize: 32px
    fontWeight: '700'
    lineHeight: 40px
    letterSpacing: -0.02em
  headline-lg:
    fontFamily: Be Vietnam Pro
    fontSize: 24px
    fontWeight: '700'
    lineHeight: 32px
    letterSpacing: -0.015em
  headline-sm:
    fontFamily: Be Vietnam Pro
    fontSize: 18px
    fontWeight: '600'
    lineHeight: 26px
    letterSpacing: -0.01em
  body-lg:
    fontFamily: Be Vietnam Pro
    fontSize: 16px
    fontWeight: '500'
    lineHeight: 24px
  body-md:
    fontFamily: Be Vietnam Pro
    fontSize: 14px
    fontWeight: '400'
    lineHeight: 22px
  body-sm:
    fontFamily: Be Vietnam Pro
    fontSize: 12px
    fontWeight: '400'
    lineHeight: 18px
  metric-display:
    fontFamily: JetBrains Mono
    fontSize: 28px
    fontWeight: '700'
    lineHeight: 32px
    letterSpacing: -0.03em
  metric-large:
    fontFamily: JetBrains Mono
    fontSize: 20px
    fontWeight: '600'
    lineHeight: 24px
    letterSpacing: -0.02em
  metric-base:
    fontFamily: JetBrains Mono
    fontSize: 14px
    fontWeight: '500'
    lineHeight: 20px
    letterSpacing: 0em
  label-code:
    fontFamily: JetBrains Mono
    fontSize: 11px
    fontWeight: '600'
    lineHeight: 14px
    letterSpacing: 0.06em
spacing:
  touch-target: 48px
  gutter: 0.75rem
  margin: 1rem
  space-xs: 0.25rem
  space-sm: 0.5rem
  space-md: 0.75rem
  space-lg: 1rem
  space-xl: 1.5rem
---

# Design System: The MAY Coffee POS

> Supersedes the "Crisp Emerald" edition. The HTML mockups in `pages/` and `index.html` still show the emerald palette and are kept as historical layout references only.

**Skill:** stitch-design-taste  
**Source of truth for tokens:** `apps/web/src/themes/the-may-rounded.css` (`:root` for light, `.dark` for dark); shared defaults and the Tailwind mapping are in `apps/web/src/index.css`  
**Reference Architecture:** Light and dark POS touchscreen terminal  

---

## Configuration: Style Dials

| Dial | Level | Description |
|---|---|---|
| **Creativity** | `7` | High-agency tactile UI, smart defaults, Vietnamese acronym search, Placewaifu media integration, thermal receipt simulator. |
| **Density** | `8` | Cockpit-dense layout optimized for rapid cashier throughput during peak cafe morning rush. |
| **Variance** | `6` | Asymmetric 62/38 split screen with dynamic catalog vs. dine-in floor layout switching. |
| **Motion Intent** | `6` | Tactile key depression, Web Audio API chirps, 150ms spring dialogs, hardware-accelerated transforms. |

---

## Visual Theme & Atmosphere

The interface is the till of **The MAY Coffee**, a high-velocity coffee shop in Vietnam. It balances ergonomic operational utility with the warmth of a coffee house:
- **Cream and Roast:** The light theme sets espresso ink (`#2b1810`) on cream (`#f7f2ea`) and warm paper cards (`#fffdf9`); the dark theme inverts to cream text (`#f3e9dc`) on espresso (`#1a110c`). Both stay readable under glare and through 8-hour cashier shifts.
- **Physical Tactile Feedback:** Every button and card depresses slightly on tap (`translateY(1px)` or `active:scale-[0.98]`), backed by real-time Web Audio API sound synthesis (gentle click chirps and cash register chimes).
- **Extreme Speed & Low Friction:** Pre-selected smart defaults (Size M, 100% sugar, 100% ice) allow one-touch order submission. Vietnamese acronym search (`cfsd` for *Cà phê sữa đá*, `bx` for *Bạc xỉu*, `tdcs` for *Trà đào cam sả*) enables finding items in under 2 seconds.

---

## Brand

**Brief:** coffee brown for warmth, cream for lightness; minimal and elegant. The brand lives in the roast-brown `primary`, the cream surfaces and the logo; everything else stays quiet.

**Logo anatomy** (one flat shape, single colour):
- **Ring:** an open circle framing the wordmark.
- **"The":** small lettering above the name.
- **"MAY":** the name, with the tail of the **Y** drawn as a falling coffee drop.
- **"COFFEE":** small spaced capitals below the name.

The logo is rendered by `<BrandLogo variant="full" | "mark" className?>` from `apps/web/src/components/brand/brand-logo.tsx`. Its accessible name is `BRAND_NAME` from `apps/web/src/lib/brand.ts`. In code, the literal `The MAY Coffee` is defined only there and in `apps/web/index.html`; elsewhere it appears only in the logo SVGs' `aria-label`s (`apps/web/src/assets/brand/`), in comments and in tests. Size it through `className` (e.g. `size-9`).

| Variant | Contains | Use for |
|---|---|---|
| `full` | Ring, "The", "MAY", "COFFEE" | Sign-in, lock screen, workspace picker, receipts |
| `mark` | Ring and "MAY" (no small lettering) | Headers, favicon, anything under ~48px |

- Always single colour via `currentColor`; the default colour is `text-brand`.
- `--brand` is fixed to The MAY's logo colours in `apps/web/src/index.css` (`#4a2310` light, `#f3e9dc` dark); presets never override it, so the logo keeps the same colour in every theme.
- Never textured: no mask, filter, gradient, pattern, `<text>` element or remote font.
- Never recoloured outside `brand`, `foreground` or `primary-foreground` (the last only when the logo sits on a `primary` fill).
- The lucide `Coffee` icon is content (menu item placeholder, catalog nav, category icons), never a stand-in for the logo.

---

## Colour roles

Every colour in the app comes from a semantic token. Values below are the default preset, The May Rounded: the light / dark pairs from `apps/web/src/themes/the-may-rounded.css`; the full maps are `colors-light` and `colors-dark` in the frontmatter. (`--radius`, `0.75rem`, lives in the same blocks but is not a colour. The May Sharp uses the same colours with `0rem` corners and the sans display face.)

| Token | Light | Dark |
|---|---|---|
| `primary` | `#6b3a1e` | `#d9a66b` |
| `primary-foreground` | `#fffaf2` | `#1a110c` |
| `primary-hover` | `#4a2310` | `#e6bb88` |
| `primary-soft` | `#f3e6d8` | `#3a2818` |
| `brand` | `#4a2310` | `#f3e9dc` |
| `scrim` | `#1a110c` | `#1a110c` |
| `success` / `success-soft` / `success-foreground` | `#2a7348` / `#e5f1e8` / `#ffffff` | `#6fbf8a` / `#1d2e22` / `#1a110c` |
| `warning` / `warning-soft` / `warning-foreground` | `#8f5d12` / `#fbf0dc` / `#ffffff` | `#f2c14e` / `#332a10` / `#1a110c` |
| `info` / `info-soft` / `info-foreground` | `#376785` / `#e4eef4` / `#ffffff` | `#7fb1d1` / `#16252f` / `#1a110c` |
| `destructive` / `destructive-soft` / `destructive-foreground` | `#b42318` / `#fbe9e7` / `#ffffff` | `#f07167` / `#3a1714` / `#1a110c` |

Map by **role**, never by colour name. When to use each:

- **Brand (main actions):** `bg-primary hover:bg-primary-hover text-primary-foreground` on the primary action of a screen (checkout, save, add).
- **Brand (soft):** selected tiles, brand icon tiles, pressed toggles, dashed "add" buttons and focus use `bg-primary-soft`, `hover:bg-primary-soft`, `border-primary/30` (selected: `border-primary`), `text-primary`, `ring-primary/20`, `focus:border-ring focus:ring-ring/30`.
- **Logo:** `text-brand` (see Brand).
- **Decoration:** a card's top accent bar is `bg-primary`.
- **Success:** paid, success, in stock, available, money amounts and "Mặc định" tags use `text-success`, `bg-success-soft`, `border-success/30`, `bg-success text-success-foreground`.
- **Warning:** holds, pending settlement and low stock use `text-warning`, `bg-warning-soft`, `border-warning/30`, `bg-warning text-warning-foreground`.
- **Error / void / unavailable:** `text-destructive`, `bg-destructive-soft`, `border-destructive/30`, `bg-destructive text-destructive-foreground`.
- **Information:** in-progress states (KDS `IN_PREPARATION`, the POS phase chip) and the "Mang đi" (takeaway) chips use `text-info`, `bg-info-soft`, `border-info/30`, `bg-info text-info-foreground`.
- **Text:** `text-foreground` for headings, product names and totals.
- **Secondary text:** `text-muted-foreground` for subtitles, captions and icons; `text-muted-foreground/60` for decorative, low-emphasis icons.
- **Surface:** `bg-card` for cards, bill paper and dialogs; `bg-background` for the page.
- **Secondary surface:** `bg-muted` (hover `hover:bg-muted`) for inactive pills, image wells and table card headers.
- **Border:** `border-border`; inputs use `border-input`.
- **Selected:** the active state of back-office tabs, segmented controls and filter chips is `bg-selected text-selected-foreground` (a counter inside it: `bg-selected-foreground/15 text-selected-foreground`). Both The May presets set it to their ink colour; other presets default to `primary`. Used by manage tabs, catalog nav, the recipes segment, the gross-profit range chip, the POS mode switch and the KDS category filter. The POS top nav and the POS category rail are the exception: their active state is Brand, `bg-primary text-primary-foreground`.
- **Scrim:** modal overlays are `bg-scrim/40..60` or `bg-scrim/80`. `scrim` is espresso in both themes, so overlays never turn cream in dark mode.
- **Text on fill:** text on any coloured fill uses that fill's `*-foreground`.
- **Dark mode:** tokens switch themselves. Do not add `dark:` variants that restate the light mapping; keep a `dark:` variant only where the role genuinely changes, and then only with tokens. This rule applies to feature code: the shadcn primitives in `apps/web/src/components/ui` keep their own token-based `dark:` variants.
- **Opacity modifiers** work on every token (`bg-success/80`, `border-primary/30`).
- **Soft status fills** use `bg-<status>-soft`, never `bg-<status>/10`: in dark, a `/10` mix over the espresso surfaces reads as brand brown. A status chip is `bg-<status>-soft text-<status> border-<status>/30`.

### Banned Colors
- AI purple/violet neon gradients are strictly forbidden.
- Pure black (`#000000`) is strictly forbidden: text uses `foreground` (`#2b1810` light), overlays use `scrim` (`#1a110c`).
- Oversaturated accents (> 80% saturation) that induce eye fatigue.

---

## Rules

- No raw Tailwind palette classes (`emerald-500`, `slate-200`, `bg-white`…) in `apps/web/src`; `src/lib/no-raw-palette.test.ts` enforces it.
- Every text/background pair reaches 4.5:1 in every preset, light and dark; `src/lib/theme-contrast.test.ts` enforces it.
- Corners use the `rounded-*` scale (never bare `rounded` or `rounded-[6px]`) and shadows the `shadow-*` scale, so presets can change them; `src/lib/theme-shape.test.ts` enforces it.

### Thêm preset

Staff pick a preset per terminal in Cài đặt → Giao diện. To add one:

1. Create `apps/web/src/themes/<id>.css` and paste a shadcn theme block into it.
2. Change `:root` to `:root[data-preset="<id>"]` and `.dark` to `.dark[data-preset="<id>"]`. Write `--radius: 0rem`, not `0`.
3. Add `{ id, label, swatch }` to `THEME_PRESETS` in `apps/web/src/themes/presets.ts`. `swatch` is the light `--primary`.
4. Run `bun run test` in `apps/web`. It names every colour pair that is too hard to read.

Tokens a shadcn block does not have get defaults in `index.css`. A preset may set any of them, in both blocks when the colour differs between light and dark:

- `--primary-hover`, `--primary-soft`, `--selected`, `--selected-foreground`, `--scrim` — never `--brand`: the logo keeps The MAY's colours
- `--success`, `--warning`, `--info`, each with `-foreground` and `-soft`; `--destructive-foreground`, `--destructive-soft`
- `--shadow-ink`, `--shadow-ink-surface` (cards and modals): shadow tint; `transparent` removes shadows
- `--preset-font-sans`, `--preset-font-heading`, `--preset-font-display`, `--preset-font-mono` (import the font files in `index.css`)

---

## Typography roles

The typographic hierarchy strictly segregates operational text from financial/numerical metrics and keeps the display face rare:

- **All UI text:** `Be Vietnam Pro` (`font-sans`; `--font-heading` is also Be Vietnam Pro), weights 400 to 800.
  - Designed for Vietnamese, so diacritics (`ẩ`, `ễ`, `ớ`, `ự`, `đ`) stay crisp at small sizes.
  - Leading: tight on headlines (`1.15`), comfortable on descriptions (`1.4`).
- **Money and codes:** `JetBrains Mono` (`font-mono`), weights 400 to 700.
  - All currency values formatted in whole Vietnamese Dong with dot thousand-separators (e.g., `35.000 đ`, `105.000 đ`).
  - Real-time digital clock (`HH:mm:ss`), table session timers (`01:24:10`), order and item codes, keyboard shortcuts (`[F1]`, `[Enter]`).
  - Strict tabular figures prevent visual jitter when totals update during multi-item ordering.
- **Display:** `Cormorant Garamond` in The May Rounded; The May Sharp and other presets use the sans face (`font-display`, weights 500 and 600, self-hosted with the Vietnamese subset; token `display-xl`). Use it only for:
  - the store name and greeting on sign-in, lock and workspace picker;
  - the page-level title, where a page has one (catalog, settings).
  - Never in POS order panes, KDS tickets, dialogs, cards or buttons.
- **Banned Fonts:** `Inter` is banned for lack of character; Cinzel is never loaded. Generic system serifs (`Times New Roman`, `Georgia`) appear only as fallbacks in the `font-display` stack, never as chosen faces.

---

## Screen Layout & Zoning (1024px+ POS Landscape Standard)

The viewport is locked to a 100dvh desktop/tablet workspace divided into three functional zones:

```
+-------------------------------------------------------------------------------+
| Top Bar (h-16): Brand | Shift Badge | Realtime Clock | Mode Switcher | Search |
+---------------------------------------------+---------------------------------+
| Zone 1: Catalog & Floor Matrix (62% Width)  | Zone 2: Order Bill (38% Width)  |
|                                             |                                 |
| Mode A: Catalog Matrix                      | - Bill Header & Order #         |
| - Horizontal Category Filter Pills (>=48px) | - Scrollable Itemized Cart      |
| - Product Card Grid (2-4 columns)           |   - Name, Size, Modifiers       |
|   - Image Header (Placewaifu + Fallback)    |   - Touch Stepper [-] [Qty] [+] |
|   - Item Name, Category, Price in VND       | - Financial Summary (Grand Total|
|                                             | - Quick Cash Smart Denominations|
| Mode B: Dine-In Floor Plan                  |   or Dynamic VietQR Generator   |
| - Zone Pills: Tầng 1, Tầng 2, Sân vườn      | - 1-Tap Checkout CTA (>=56px)   |
| - Interactive Table Cards with Round Status |                                 |
+---------------------------------------------+---------------------------------+
| Bottom Status Bar: Version | Active Cashier | Item Counter | Sound Toggle     |
+-------------------------------------------------------------------------------+
```

The top bar's Brand slot carries `<BrandLogo variant="mark">`.

---

## Component Behaviors & Specifications

### Product Cards
- **Geometry:** `rounded-2xl`, `border border-border`, `bg-card`, `min-h-[210px]`.
- **Top Media Container (`h-28 sm:h-32`):**
  - Integrated with Placewaifu mock images (`https://placewaifu.com/image/300/200?id=X`).
  - Hover zoom effect (`group-hover:scale-105` in 300ms).
  - Offline fallback: smooth auto-hide of broken `img` and display of category Lucide icon on a `bg-muted` bed.
  - Floating badge (e.g., "Bán chạy", "Món hot") anchored with glassmorphism `backdrop-blur-xs`.
  - Size indicator badge (`3 cỡ`) anchored bottom-right on media.
- **Card Body:** Product name (line-clamp-2), no category (the rail shows it, and the room goes to the picture), large VND price in JetBrains Mono, `bg-primary` quick-add button.
- **Touch Ergonomics:** Entire card surface is clickable with immediate tactile depression (`active:scale-[0.98]`).

### Category Filter Pills (POS category rail)
- **Geometry:** Horizontal scrolling flex rail, pill height minimum `48px`, padding `px-4`.
- **States:**
  - Inactive: `bg-card`, `border border-border`, `text-foreground`.
  - Active: Brand, `bg-primary text-primary-foreground`, shadow-xs, as in the POS top nav. (Back-office tabs and filter chips use Selected instead; see Colour roles.)
  - Count badge indicates total items per category.

### Modifier Popover Modal
- **Smart Defaults:** Pre-selects Size M, 100% Sugar, 100% Ice. Cashier can immediately press `Enter` or `Space` to add uncustomized drinks in under 1 second.
- **Touch Chips:** All radio chips (Size, Sugar, Ice, Toppings) have `>= 48px` touch target height; the selected chip is `bg-primary-soft border-primary text-primary`.
- **Quick Preparation Tags:** Chips for common bar requests (`[Ít sữa]`, `[Pha đậm]`, `[Để đá riêng]`) + freeform notes.
- **Live Footer:** Displays real-time recalculated price with large commit button.

### Order Bill & Cart Management
- **Thermal Manifest Aesthetics:** Clean `bg-card` column structured like an authentic thermal receipt roll.
- **Quantity Steppers:** Circular `[-]` and `[+]` buttons with `min-w-[48px] min-h-[48px]` touch targets.
- **Item Summary:** Lists size, custom sugar/ice percentages, toppings surcharge, and round tags for dine-in.

### Quick Cash & VietQR Settlement Flow
- **Dynamic Cash Denominations:** Automatically calculated based on grand total:
  - Exact total button: `[Đúng tiền: XX.000 đ]`
  - Rounded up button: nearest 10.000 or 50.000 note
  - Higher standard notes: 100k, 200k, 500k
- **Live Change Due Container:** Prominent `bg-success-soft text-success` readout displaying change owed in extra-bold monospace.
- **VietQR Transfer Generator:** Dynamic MB Bank QR code with embedded bill amount and syntax `POS<number>`, fallback SVG pattern.
- **1-Tap Commit CTA:** Minimum `56px` height, full width, `bg-primary hover:bg-primary-hover text-primary-foreground`, triggers audio cash chime and auto-increments order sequence.

### Dine-In Floor Plan & Table Management
- **Table Card Visual States:**
  - Available (*Trống*): `bg-card`, dashed border, "+ Chọn bàn" prompt.
  - Occupied (*Đang phục vụ*): Brand, `border-primary/30` card with a `bg-primary-soft text-primary border-primary/30` chip, service numbers and a "Thao tác" action. An occupied table that has been switched off also shows the Warning "Tạm ngưng" chip (`bg-warning-soft text-warning border-warning/30`).
  - Free tables use Success (`bg-success-soft text-success border-success/30` "Trống" chip); merged-order badges and unavailable (*Tạm ngưng*) tables are muted (`bg-muted text-muted-foreground`).
- **Multi-Round Ordering:** Adding drinks to an occupied table marks them as "Lượt 2" (Round 2) with "Gửi bếp thêm món" action.

### K80 Thermal Receipt Modal
- **Format:** 80mm continuous thermal paper layout with dashed cut lines, store header (`<BrandLogo variant="full">`), order metadata, itemized grid, financial breakdown, QR code verification.
- **Print Optimization:** Dedicated `@media print` stylesheet strips the entire web application UI, printing strictly the receipt container.

---

## Interaction & Motion Rules

- **Spring-like Dialog Transitions:** Modals enter with `fade-in zoom-in-95 duration-150` for instant responsiveness without sluggishness.
- **Hardware Acceleration:** Animations strictly utilize `transform` and `opacity`. Never animate `top`, `left`, `width`, or `height`.
- **Tactile Audio Engine:**
  - Tap click: 800Hz sine chirp for 30ms.
  - Checkout complete: Two-tone arpeggio (523.25Hz -> 1046.5Hz) simulating a mechanical cash drawer chime.
  - User can toggle audio mute on/off via the top bar sound button.
- **Keyboard Navigation Shortcuts:**
  - `F1`: Switch to Takeaway mode.
  - `F2`: Switch to Dine-In floor plan.
  - `/` or `Ctrl+K`: Jump directly to search bar.
  - `Space` / `Enter`: Quick add in modifier popover, confirm payment.
  - `Esc`: Dismiss modals and search focus.
  - `Delete` / `Backspace`: Remove selected cart item.

---

## Anti-Patterns & Strict Exclusions

- **NO Emojis:** Prohibited across all UI text, labels, badges, and alerts. Use SVG icons (Lucide) exclusively.
- **NO Em-Dashes:** Banned across the entire codebase and documentation. Use hyphens (-), colons, or parentheses. Two uses are pinned and exempt: the non-fiscal disclaimer "Phiếu nội bộ — Không có giá trị thay thế hóa đơn GTGT" (PRODUCT.md product truth) and `—` as the empty-value placeholder in tables and fields.
- **NO AI-Purple/Neon Aesthetics:** No purple button glows, no dark-purple gradients, no cyber neon highlights.
- **NO Sub-48px Touch Targets:** All touchable elements (buttons, chips, steppers, inputs) must maintain `>= 48px` minimum dimensions.
- **NO Fractional VND Formatting:** Vietnamese currency has no decimal points. Never format as `35.00 đ`; always format as whole integer `35.000 đ`.
- **NO Broken Image Placeholders:** When an image fails or is unavailable, immediately hide the image tag and reveal the clean category SVG fallback.
- **NO Full-Screen Page Reloads:** Single-page reactive state transitions in `< 100ms`.
