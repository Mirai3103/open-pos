# Design Specification: The MAY Coffee Rebrand (`web/`, design system)

- **Date:** 2026-12-04
- **Status:** Approved (brainstorming), pending spec review
- **Scope:** `web/src` (tokens, every feature's class names), `web/public`, `web/index.html`, `design-system/pos-cafe/DESIGN.md`
- **Predecessors:** [web architecture](2026-09-20-web-architecture-design.md), [POS screens suite](2026-09-20-pos-screens-suite-design.md)

---

## 1. Purpose

The web app still wears the placeholder "Crisp Emerald" identity: emerald
primary, slate neutrals, a lucide `Coffee` icon in an emerald tile as the logo,
and the invented name "The Coffee Workshop". The cafe now has its own brand,
**The MAY Coffee**: a circular serif logo whose "Y" ends in a coffee drop,
coffee brown on cream, styled "minimal, elegant, easy to apply on signage, cups,
packaging and printed matter".

This rebrand makes the app look like that cafe, in both light and dark theme,
without losing the operational meaning colour carries in a POS (green = paid or
in stock, amber = attention, red = error or void).

### 1.1 Why not just change `--primary`

Measured on 2026-12-04 in `web/src`:

| Hard-coded Tailwind palette | Occurrences | Files |
| --- | --- | --- |
| `emerald-*` | ~300 | 51 |
| `slate-*` | ~530 | 78 |
| `rose-*` | ~210 | |
| `amber-*` | ~140 | |
| `indigo-*` | ~40 | |
| `dark:` variants | ~570 | |

Most screens bypass the shadcn tokens in `index.css`. Changing `--primary`
alone leaves the app half brown, half emerald. Emerald also plays two roles at
once: brand (primary buttons, focus, selected tiles, logo tile) and success
(paid badges, success toasts, in-stock, money amounts). Remapping
`--color-emerald-*` to brown would turn every success signal brown, so that
shortcut is rejected (§9).

## 2. Decisions

| # | Decision |
| --- | --- |
| D1 | Full rebrand: tokens, logo, name, and a sweep of every hard-coded palette class onto semantic tokens. |
| D2 | Dark theme is kept and redesigned as "espresso". The existing preferences toggle stays. |
| D3 | Serif (Cormorant Garamond) only for brand moments; Be Vietnam Pro stays the body font, JetBrains Mono stays for money. Cinzel is not used in UI. |
| D4 | The logo is single-colour flat (`currentColor`) everywhere. The marbled texture and gold gradient of the source SVG are dropped. |
| D5 | Semantic tokens + per-area sweep, guarded by a test that rejects raw palette classes. |

## 3. Palette

Brown values come from the logo's own texture ramp
(`#261207 → #4a2310 → #763e1c → #8c4f24`); cream from the brand mockups.

### 3.1 Light: cream and roast

| Token | Value | Use |
| --- | --- | --- |
| `--background` | `#f7f2ea` | Page background (cream) |
| `--card`, `--popover` | `#fffdf9` | Cards, dialogs (warm white) |
| `--foreground` | `#2b1810` | Body text (espresso ink) |
| `--muted` | `#efe7dc` | Secondary surfaces, zebra rows |
| `--muted-foreground` | `#6f5a4b` | Secondary text |
| `--border` | `#e2d6c6` | Borders |
| `--input` | `#d8c9b6` | Input borders |
| `--primary` | `#6b3a1e` | Primary buttons |
| `--primary-foreground` | `#fffaf2` | Text on primary |
| `--primary-hover` | `#4a2310` | Primary hover / pressed (the logo brown) |
| `--primary-soft` | `#f3e6d8` | Selected state, brand icon tiles |
| `--secondary`, `--accent` | `#efe2d0` | Secondary buttons, menu hover (latte) |
| `--secondary-foreground`, `--accent-foreground` | `#4a2310` | |
| `--ring` | `#8c4f24` | Focus ring |
| `--brand` | `#4a2310` | Logo colour |

### 3.2 Dark: espresso

| Token | Value | Use |
| --- | --- | --- |
| `--background` | `#1a110c` | |
| `--card`, `--popover` | `#241811` | |
| `--foreground` | `#f3e9dc` | Cream text |
| `--muted` | `#2e2017` | |
| `--muted-foreground` | `#b9a593` | |
| `--border` | `#3a2a1f` | |
| `--input` | `#443225` | |
| `--primary` | `#d9a66b` | Caramel; light button |
| `--primary-foreground` | `#1a110c` | |
| `--primary-hover` | `#e6bb88` | |
| `--primary-soft` | `#3a2818` | |
| `--secondary`, `--accent` | `#33241a` | |
| `--secondary-foreground`, `--accent-foreground` | `#f3e9dc` | |
| `--ring` | `#d9a66b` | |
| `--brand` | `#f3e9dc` | Logo in cream |

### 3.3 Status colours

Warmed and desaturated to sit beside brown, meaning unchanged.

| Token | Light text / soft | Dark text / soft | Replaces |
| --- | --- | --- | --- |
| `success` | `#2f7d4f` / `#e5f1e8` | `#6fbf8a` / `#1d2e22` | emerald in its "OK" role |
| `warning` | `#b7791f` / `#fbf0dc` | `#e0a84a` / `#33260f` | amber |
| `info` | `#3c6e8f` / `#e4eef4` | `#7fb1d1` / `#16252f` | indigo |
| `destructive` | `#b42318` / `#fbe9e7` | `#f07167` / `#3a1714` | rose, red |

Each status colour exposes `--<name>`, `--<name>-soft` and
`--<name>-foreground` (text on a solid `bg-<name>` fill: `#ffffff` in light,
`#1a110c` in dark). Borders use `border-<name>/30`; no separate border token.

All tokens are registered in `@theme inline` as `--color-<name>` so Tailwind
utilities (`bg-success-soft`, `text-warning`, `bg-primary-hover`) exist.
Sidebar tokens follow the same values as their non-sidebar counterparts.

**Amendment (2026-12-05):** dark `--warning` is `#f2c14e` and dark
`--warning-soft` is `#332a10`. This changes the hue so warning reads apart from
the brand caramel; it is not an AA fix.

### 3.4 Contrast requirement

Every text/background pair used together (each `*-foreground` on its fill,
each status text on its soft and on `background`/`card`, `muted-foreground` on
`background`, `card` and `muted`) must reach WCAG 4.5:1 in both themes. A
one-off script computes the ratios during implementation; any pair below 4.5:1
is adjusted, and the final values replace those in §3 in `DESIGN.md`. The
gold `#d4af37` in the source SVG is not used.

## 4. Logo

### 4.1 Assets

Source: `the-may-coffee-logo.svg` supplied by the owner (600×600, mask-based,
`<text>` elements loading Google Fonts via `@import`, `feTurbulence` texture).

The source is not usable as is: the POS runs on a LAN without internet, so
the `@import` fails and "The"/"COFFEE" fall back to a different font; the
texture smears at icon sizes; dark brown disappears on espresso.

Two static SVGs are produced and committed under `web/src/assets/brand/`:

| File | Content | Use |
| --- | --- | --- |
| `logo-full.svg` | Ring arcs, "The", "MAY" with drop, "COFFEE" | Sign-in, lock, workspace picker; receipts later |
| `logo-mark.svg` | Ring arcs, "MAY" with drop | Headers, favicon, any size under ~48px |

Production rules:

- "The" (Cormorant Garamond 500) and "COFFEE" (Cinzel 500, tracking 0.42em)
  are converted to outlined paths by a one-off script (opentype.js or
  fonttools). The script is not committed; the resulting SVG is.
- The mask, filter and gradient are removed. Every shape is a path with
  `fill="currentColor"`.
- Arc polyline coordinates are rounded to one decimal place to cut file size.
- `viewBox` is cropped to the ring's bounds plus a small even margin.
  `logo-mark.svg` gets its own `viewBox` and re-centres MAY in the ring.

### 4.2 Component

`web/src/components/brand/brand-logo.tsx`:

```tsx
<BrandLogo variant="full" | "mark" className? />
```

- Renders the SVG inline (imported as a React component or inlined markup),
  `role="img"`, `aria-label` = `BRAND_NAME`.
- Default colour `text-brand`; size from `className`.

### 4.3 Placement

| Where | Before | After |
| --- | --- | --- |
| `features/auth/components/login-view.tsx` | lucide `Coffee` in emerald tile + "The Coffee Workshop" | `BrandLogo variant="full"` |
| `features/auth/components/lock-overlay.tsx` | emerald gradient bar, amber tile | `BrandLogo variant="full"`, flat `bg-primary` bar |
| `features/auth/components/workspace-picker.tsx` | lucide `Coffee` in emerald tile | `BrandLogo variant="full"` |
| `features/auth/components/auth-header.tsx` | "The Coffee Workshop" text | `BrandLogo variant="mark"` + `BRAND_NAME` |
| `components/layout/pos-header.tsx` | lucide `Coffee` | `BrandLogo variant="mark"` |

The lucide `Coffee` icon used as **content** (menu item image placeholder,
catalog nav "Món & Định giá") stays: it is not the logo.

### 4.4 Favicon

`web/public/favicon.svg` is the mark, coloured `#4a2310`, with an embedded
`@media (prefers-color-scheme: dark)` rule switching to `#f3e9dc`.

## 5. Name and typography

### 5.1 Name

`web/src/lib/brand.ts` exports `BRAND_NAME = "The MAY Coffee"`. It replaces the
two "The Coffee Workshop" literals. `web/index.html` `<title>` becomes
`The MAY Coffee`. When backend-alignment BA-2 (store profile) lands, the name
comes from the backend and only this module changes.

### 5.2 Display font

- Add `@fontsource/cormorant-garamond`, weights 500 and 600, including the
  `vietnamese` subset. Self-hosted, no network at runtime.
- `@theme inline` gains `--font-display: 'Cormorant Garamond', Georgia, serif;`,
  used through `font-display`.
- Used only for: the store name and greeting on sign-in, lock and workspace
  picker; the top-level `h1` of management pages (catalog, inventory, staff,
  settings, store features, manage).
- Not used in POS order panes, KDS tickets, tables, dialogs, cards or buttons.
- `--font-heading` stays Be Vietnam Pro.

## 6. Class sweep

### 6.1 Mapping

Each occurrence is mapped by its **role**, not mechanically by colour name.

| Before | Role | After |
| --- | --- | --- |
| `bg-emerald-600 hover:bg-emerald-700 text-white` on main actions | Brand | `bg-primary hover:bg-primary-hover text-primary-foreground` |
| `emerald-50/100/200/500` on selected tiles, brand icon tiles, focus | Brand | `bg-primary-soft`, `border-primary/30`, `text-primary`, `ring-ring` |
| `emerald-*` on paid / success / in stock / money amount | Success | `text-success`, `bg-success-soft`, `border-success/30`, `bg-success` |
| `from-emerald-500 via-teal-500 to-emerald-600` card top bar | Decoration | flat `bg-primary` |
| `slate-900/800/700` text | Text | `text-foreground` |
| `slate-600/500/400` text | Secondary text | `text-muted-foreground` |
| `slate-50/100` fills | Secondary surface | `bg-muted` |
| `slate-200/300` borders | Border | `border-border` / `border-input` |
| `bg-white` surfaces | Surface | `bg-card` |
| `bg-slate-900 text-white` (stock toast, active nav pill) | Inverse | `bg-foreground text-background` |
| `amber-*` | Warning | `warning` family |
| `rose-*`, `red-*` | Error / void | `destructive` family |
| `indigo-*` | Information | `info` family |
| `dark:` variants made redundant by tokens | | removed |

Where a role is genuinely ambiguous, the implementer picks the closest role
and lists the case in the PR description rather than guessing silently.
Opacity modifiers carry over (`bg-emerald-600/80` → `bg-success/80`).

### 6.2 Guard test

`web/src/lib/no-raw-palette.test.ts` (run by `bun test`):

- Walks `web/src/**/*.{ts,tsx}`, excluding `*.test.*` and generated files
  (`routeTree.gen.ts`, `src/api/` generated client).
- Fails on any match of
  `\b(bg|text|border|ring|ring-offset|from|via|to|fill|stroke|outline|divide|placeholder|caret|accent|decoration|shadow)-(slate|gray|zinc|neutral|stone|red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose)-\d{2,3}\b`,
  reporting file and line.
- `bg-white`, `text-white`, `bg-black` are also rejected; `text-white` on a
  coloured fill becomes the matching `*-foreground`.
- Holds an `ALLOWLIST` of directory prefixes still to migrate. Each sweep PR
  removes its prefixes; the last PR leaves it empty, and the allowlist is
  then deleted.

Existing tests asserting raw palette classes are updated to the token classes
they now render:

- `features/kds/components/queue-column.test.tsx` (`bg-amber-50 text-amber-800`)
- `features/manage/components/availability-item-card.test.tsx` (`border-rose-300`)
- `features/manage/components/availability-stats.test.tsx` (`bg-rose-600`, `bg-emerald-600/80`)

## 7. Delivery

Six PRs, each independently shippable and each leaving the app working.

| # | PR | Contents | Allowlist after |
| --- | --- | --- | --- |
| 1 | Foundation | §3 tokens (light + dark), `--font-display`, `@fontsource/cormorant-garamond`, `logo-*.svg`, `BrandLogo`, favicon, `lib/brand.ts`, `<title>`, guard test, `components/ui/sheet.tsx`, `DESIGN.md` | seeded with exactly the prefixes that still fail (expected: every `features/*` dir, `components/layout`, `components/feedback`; any other failing prefix, such as `routes/`, joins the PR that owns it or PR 6) |
| 2 | Auth and shell | `features/auth`, `components/layout`, `components/feedback`, §4.3 placements | minus those |
| 3 | POS and shift | `features/pos`, `features/shift`, `features/history` | minus those |
| 4 | KDS and tables | `features/kds`, `features/tables` | minus those |
| 5 | Catalog | `features/catalog` | minus that |
| 6 | Remaining | `features/manage`, `features/inventory`, `features/staff`, `features/settings`, `features/store-features`, any stragglers | empty; allowlist removed |

After PR 1 the token-driven parts (shadcn components, `bg-background`,
`text-foreground`) are already brown; the hard-coded areas turn brown as their
PR lands.

## 8. Design documentation

- `design-system/pos-cafe/DESIGN.md` is rewritten as **The MAY Coffee**:
  frontmatter colours become the §3 tokens, typography gains the display
  role, and new sections cover status tokens, the logo variants and their
  placement, and the "no raw palette classes" rule.
- The HTML mockups in `design-system/pos-cafe/pages/` and `index.html` stay
  as historical references; a one-line note at the top of `DESIGN.md` says
  their emerald palette is superseded. They are not redrawn.
- `docs/superpowers/specs/2026-09-20-web-architecture-design.md` names
  "Crisp Emerald POS" as the design reference; it is a frozen spec and is not
  edited. This spec supersedes that reference.

## 9. Rejected alternatives

- **Token change only.** Leaves ~800 hard-coded classes emerald and slate.
- **Remap Tailwind's emerald and slate scales.** Zero file changes, but
  `emerald` would render brown, so every success signal turns brown and code
  stops saying what it shows. No guard against new raw classes.
- **Remap first, sweep later.** Double work and success colour wrong in the
  meantime.
- **Drop dark mode.** Halves the work but removes a setting staff use; KDS and
  evening service benefit from a dark theme.
- **Textured logo on large surfaces.** Inconsistent with dark mode and thermal
  printing; the flat logo matches the brief's "easy to apply" goal.
- **Serif for all headings / Cinzel in UI.** Hurts density and legibility on
  POS and KDS; Cinzel has no Vietnamese diacritics.

## 10. Verification

For every PR:

- `bun test`, `bun run lint`, `bun run build` pass in `web/`.
- The app is run and each changed screen is screenshotted in light and dark.
- No regression in meaning: paid, in-stock and success states still read
  green; warnings amber; errors and voids red.

For PR 1 additionally:

- The contrast script reports every §3.4 pair at ≥ 4.5:1 in both themes.
- Sign-in renders the logo correctly with the network disconnected (no
  Google Fonts dependency).
- The favicon is legible in a light and a dark browser tab bar.
