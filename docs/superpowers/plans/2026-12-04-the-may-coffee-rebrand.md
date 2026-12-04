# The MAY Coffee Rebrand Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace the placeholder "Crisp Emerald" identity of the web app with The MAY Coffee brand (cream and coffee-brown light theme, espresso dark theme, flat circular logo, Cormorant Garamond for brand moments) while keeping the green / amber / red operational meaning of colour.

**Architecture:** All colour lives in CSS custom properties in `web/src/index.css`, exposed to Tailwind v4 through `@theme inline`. A new set of semantic tokens (`primary-hover`, `primary-soft`, `brand`, `scrim`, and `success` / `warning` / `info` / `destructive` with `-soft` and `-foreground`) replaces every hard-coded Tailwind palette class. A guard test rejects raw palette classes in `src/`; it starts with an allowlist of not-yet-migrated directories that each sweep task shrinks to empty. The logo is generated once from the owner's SVG into path data consumed by a `<BrandLogo>` component and by static SVG files.

**Tech Stack:** React 19, Tailwind CSS v4 (`@tailwindcss/vite`), shadcn (base-maia), next-themes (`class` attribute, key `pos_theme`), `bun test` with `react-dom/server` `renderToString`, oxlint, Vite 8, `@fontsource/*`. One-off logo script: Bun + `opentype.js` + `@resvg/resvg-js`, in the scratchpad, not committed.

**Spec:** [`docs/superpowers/specs/2026-12-04-the-may-coffee-rebrand-design.md`](../specs/2026-12-04-the-may-coffee-rebrand-design.md)

## Global Constraints

- All commands run from `web/` unless stated. Verification trio: `bun test`, `bun run lint`, `bun run build`.
- Branch: `feat/may-coffee-rebrand` for PR 1 (Tasks 1–4). Each later PR gets its own branch off `master` once the previous PR is merged: `feat/may-coffee-rebrand-shell` (Task 5), `-pos` (Task 6), `-kds-tables` (Task 7), `-catalog` (Task 8), `-manage` (Tasks 9–10). Do not push or open a PR without the user asking.
- Commit messages: Conventional Commits, scope `rebrand`. **No `Co-Authored-By` trailer.**
- Brand name literal: `The MAY Coffee`, only in `web/src/lib/brand.ts` and `web/index.html`.
- Display font: Cormorant Garamond 500/600 via `@fontsource/cormorant-garamond` (self-hosted, includes the `vietnamese` subset). Cinzel is never loaded by the app.
- Body font stays Be Vietnam Pro; money and codes stay JetBrains Mono; `--font-heading` stays Be Vietnam Pro.
- Logo is single-colour, `fill="currentColor"`; no texture, mask, filter, gradient, `<text>` or remote font.
- Every text/background token pair in the spec §3.4 list reaches WCAG 4.5:1 in both themes (enforced by `src/lib/theme-contrast.test.ts` from Task 1).
- The lucide `Coffee` icon stays where it is **content** (menu item image placeholder, catalog nav "Món & Định giá", category icons). It is replaced only where it is the logo.
- Opacity modifiers carry over unchanged (`bg-emerald-600/80` → `bg-success/80`).
- Where a class's role is genuinely ambiguous, pick the closest row of the mapping below and list the case in the task's commit body under `Ambiguous:`.

### Final token values

The spec's §3 values, with three light-theme status colours darkened because the spec values failed 4.5:1 (spec §3.4 allows this): `success` `#2f7d4f` → `#2a7348` (was 4.34:1 on its soft), `warning` `#b7791f` → `#8f5d12` (was 3.22:1), `info` `#3c6e8f` → `#376785` (was 4.49:1 on `muted`). One token is added beyond the spec: `--scrim` (`#1a110c` in both themes) for modal overlays, because the guard rejects `bg-black` and `bg-foreground` would turn cream in dark mode.

| Token | Light | Dark |
| --- | --- | --- |
| `background` | `#f7f2ea` | `#1a110c` |
| `foreground` | `#2b1810` | `#f3e9dc` |
| `card`, `popover` | `#fffdf9` | `#241811` |
| `card-foreground`, `popover-foreground` | `#2b1810` | `#f3e9dc` |
| `muted` | `#efe7dc` | `#2e2017` |
| `muted-foreground` | `#6f5a4b` | `#b9a593` |
| `border` | `#e2d6c6` | `#3a2a1f` |
| `input` | `#d8c9b6` | `#443225` |
| `primary` | `#6b3a1e` | `#d9a66b` |
| `primary-foreground` | `#fffaf2` | `#1a110c` |
| `primary-hover` | `#4a2310` | `#e6bb88` |
| `primary-soft` | `#f3e6d8` | `#3a2818` |
| `secondary`, `accent` | `#efe2d0` | `#33241a` |
| `secondary-foreground`, `accent-foreground` | `#4a2310` | `#f3e9dc` |
| `ring` | `#8c4f24` | `#d9a66b` |
| `brand` | `#4a2310` | `#f3e9dc` |
| `scrim` | `#1a110c` | `#1a110c` |
| `success` / `success-soft` / `success-foreground` | `#2a7348` / `#e5f1e8` / `#ffffff` | `#6fbf8a` / `#1d2e22` / `#1a110c` |
| `warning` / `warning-soft` / `warning-foreground` | `#8f5d12` / `#fbf0dc` / `#ffffff` | `#e0a84a` / `#33260f` / `#1a110c` |
| `info` / `info-soft` / `info-foreground` | `#376785` / `#e4eef4` / `#ffffff` | `#7fb1d1` / `#16252f` / `#1a110c` |
| `destructive` / `destructive-soft` / `destructive-foreground` | `#b42318` / `#fbe9e7` / `#ffffff` | `#f07167` / `#3a1714` / `#1a110c` |

### Class mapping (every sweep task applies this)

Map by **role**, never mechanically by colour name.

| Before | Role | After |
| --- | --- | --- |
| `bg-emerald-600 hover:bg-emerald-700 text-white` on main actions | Brand | `bg-primary hover:bg-primary-hover text-primary-foreground` |
| `emerald-50/100/200/300/500` on selected tiles, brand icon tiles, pressed toggles, dashed "add" buttons, focus | Brand | `bg-primary-soft`, `hover:bg-primary-soft`, `border-primary/30` (selected: `border-primary`), `text-primary`, `ring-primary/20`, `focus:border-ring focus:ring-ring/30` |
| `emerald-*` on paid / success / in stock / available / money amounts / "Mặc định" tags | Success | `text-success`, `bg-success-soft`, `border-success/30`, `bg-success text-success-foreground` |
| `from-emerald-500 via-teal-500 to-emerald-600` card top bar | Decoration | `bg-primary` |
| `slate-900/800/700` text | Text | `text-foreground` |
| `slate-600/500/400` text and icons | Secondary text | `text-muted-foreground` |
| `slate-300` icons (decorative, low emphasis) | Secondary text | `text-muted-foreground/60` |
| `slate-50/100` fills | Secondary surface | `bg-muted` (hover `hover:bg-muted`) |
| `slate-200/100` borders | Border | `border-border` |
| `slate-300` borders on inputs | Input border | `border-input` |
| `bg-white` surfaces | Surface | `bg-card` |
| `bg-slate-900 text-white` active pill / segmented control | Inverse | `bg-foreground text-background` (and `bg-background/15 text-background` for a counter inside it) |
| `bg-slate-900/40..60` and `bg-black/xx` overlays | Scrim | `bg-scrim/40..60`, `bg-scrim/80` |
| `amber-*` | Warning | `text-warning`, `bg-warning-soft`, `border-warning/30`, `bg-warning text-warning-foreground` |
| `rose-*`, `red-*` | Error / void / unavailable | `text-destructive`, `bg-destructive-soft`, `border-destructive/30`, `bg-destructive text-destructive-foreground` |
| `indigo-*`, `blue-*`, `sky-*` | Information | `text-info`, `bg-info-soft`, `border-info/30`, `bg-info text-info-foreground` |
| `text-white` on any coloured fill | Text on fill | that fill's `*-foreground` |
| `dark:` variants that only restate the light mapping (`dark:bg-emerald-950/40`, `dark:text-foreground`, `dark:border-border`, `dark:bg-card`, `dark:bg-muted`) | Redundant | delete |
| `dark:` variants that change role (rare) | | keep, using tokens |

---

## File Structure

| File | Responsibility | Task |
| --- | --- | --- |
| `web/src/index.css` | Theme tokens (light, dark), font imports, `@theme inline` registration | 1 |
| `web/src/lib/theme-contrast.test.ts` | Parses `index.css`, asserts WCAG 4.5:1 for every required pair | 1 |
| `web/package.json`, `web/bun.lock` | `@fontsource/cormorant-garamond` | 1 |
| `web/src/lib/brand.ts` | `BRAND_NAME` | 2 |
| `web/index.html` | `<title>` | 2 |
| `web/src/components/brand/logo-paths.ts` | Generated logo geometry (`LOGO_FULL`, `LOGO_MARK`) | 2 |
| `web/src/components/brand/brand-logo.tsx` | `<BrandLogo variant>` | 2 |
| `web/src/components/brand/brand-logo.test.tsx` | Component and asset tests | 2 |
| `web/src/assets/brand/logo-full.svg`, `logo-mark.svg` | Static logo files (receipts, docs) | 2 |
| `web/public/favicon.svg` | Mark with light/dark colour | 2 |
| `web/src/lib/no-raw-palette.test.ts` | Guard test and migration allowlist | 3 |
| `web/src/components/ui/{dialog,drawer,sheet}.tsx` | Overlay scrim | 3 |
| `design-system/pos-cafe/DESIGN.md` | Design system documentation | 4 |
| `web/src/features/**`, `web/src/components/{layout,feedback}/**` | Class sweep | 5–10 |

---

### Task 1: Theme tokens, display font and contrast test

**Files:**
- Create: `web/src/lib/theme-contrast.test.ts`
- Modify: `web/src/index.css:1-140` (imports, `@theme inline`, `:root`, `.dark`)
- Modify: `web/package.json`, `web/bun.lock`

**Interfaces:**
- Consumes: nothing.
- Produces: Tailwind utilities `bg-primary-hover`, `bg-primary-soft`, `text-brand`, `bg-scrim`, `{bg,text,border}-{success,warning,info,destructive}`, `bg-{success,warning,info,destructive}-soft`, `text-{success,warning,info,destructive}-foreground`, `font-display`. CSS custom properties named exactly as in "Final token values" above, each declared as a 6-digit hex in `:root` and `.dark`.

- [ ] **Step 1: Write the failing contrast test**

Create `web/src/lib/theme-contrast.test.ts`:

```ts
import { describe, expect, it } from "bun:test";
import { readFileSync } from "node:fs";
import { join } from "node:path";

const css = readFileSync(join(import.meta.dir, "..", "index.css"), "utf8");

/** Reads `--name: #rrggbb;` declarations from the first block opened by `selector {`. */
function tokens(selector: string): Record<string, string> {
  const start = css.indexOf(`${selector} {`);
  if (start < 0) throw new Error(`no ${selector} block in index.css`);
  const body = css.slice(start, css.indexOf("}", start));
  const out: Record<string, string> = {};
  for (const m of body.matchAll(/--([\w-]+):\s*(#[0-9a-fA-F]{6})\b/g)) out[m[1]] = m[2].toLowerCase();
  return out;
}

function luminance(hex: string): number {
  const [r, g, b] = [1, 3, 5].map((i) => {
    const c = parseInt(hex.slice(i, i + 2), 16) / 255;
    return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

function contrast(a: string, b: string): number {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (hi + 0.05) / (lo + 0.05);
}

const STATUS = ["success", "warning", "info", "destructive"] as const;

/** [text token, background token] pairs that the UI renders together (spec §3.4). */
const PAIRS: [string, string][] = [
  ["foreground", "background"],
  ["foreground", "muted"],
  ["card-foreground", "card"],
  ["popover-foreground", "popover"],
  ["muted-foreground", "background"],
  ["muted-foreground", "card"],
  ["muted-foreground", "muted"],
  ["primary-foreground", "primary"],
  ["primary-foreground", "primary-hover"],
  ["primary", "primary-soft"],
  ["primary", "background"],
  ["primary", "card"],
  ["secondary-foreground", "secondary"],
  ["accent-foreground", "accent"],
  ...STATUS.flatMap((s): [string, string][] => [
    [s, `${s}-soft`],
    [s, "background"],
    [s, "card"],
    [s, "muted"],
    [`${s}-foreground`, s],
  ]),
];

const REQUIRED = [...new Set([...PAIRS.flat(), "border", "input", "ring", "brand", "scrim"])];

describe.each([":root", ".dark"])("%s theme", (selector) => {
  const t = tokens(selector);

  it("declares every brand token as a hex colour", () => {
    expect(REQUIRED.filter((name) => !t[name])).toEqual([]);
  });

  it.each(PAIRS)("%s on %s reaches 4.5:1", (fg, bg) => {
    expect(t[fg]).toBeDefined();
    expect(t[bg]).toBeDefined();
    expect(contrast(t[fg], t[bg])).toBeGreaterThanOrEqual(4.5);
  });
});

describe("contrast", () => {
  it("matches the WCAG reference values", () => {
    expect(contrast("#000000", "#ffffff")).toBeCloseTo(21, 5);
    expect(contrast("#777777", "#ffffff")).toBeCloseTo(4.48, 2);
  });
});
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `bun test src/lib/theme-contrast.test.ts`
Expected: FAIL. "declares every brand token as a hex colour" lists every token (the current values are `oklch(...)`), and every pair fails with `expect(received).toBeDefined()`. The `contrast` reference test passes.

- [ ] **Step 3: Install the display font**

Run: `bun add @fontsource/cormorant-garamond`
Expected: `package.json` gains `"@fontsource/cormorant-garamond": "^5.x"` under `dependencies`.

- [ ] **Step 4: Rewrite the theme in `index.css`**

Replace lines 1–140 of `web/src/index.css` (from `@import "tailwindcss";` through the closing `}` of `.dark`) with the block below. Keep everything after `.dark { … }` (`@layer base`, keyframes, reduced-motion) unchanged.

```css
@import "tailwindcss";
@import "tw-animate-css";
@import "shadcn/tailwind.css";
@import "@fontsource/be-vietnam-pro/400.css";
@import "@fontsource/be-vietnam-pro/500.css";
@import "@fontsource/be-vietnam-pro/600.css";
@import "@fontsource/be-vietnam-pro/700.css";
@import "@fontsource/be-vietnam-pro/800.css";
@import "@fontsource/jetbrains-mono/400.css";
@import "@fontsource/jetbrains-mono/500.css";
@import "@fontsource/jetbrains-mono/600.css";
@import "@fontsource/jetbrains-mono/700.css";
@import "@fontsource/cormorant-garamond/500.css";
@import "@fontsource/cormorant-garamond/600.css";

@custom-variant dark (&:is(.dark *));

@theme inline {
  --font-sans: 'Be Vietnam Pro', -apple-system, BlinkMacSystemFont, sans-serif;
  --font-heading: 'Be Vietnam Pro', -apple-system, BlinkMacSystemFont, sans-serif;
  --font-display: 'Cormorant Garamond', Georgia, 'Times New Roman', serif;
  --font-mono: 'JetBrains Mono', monospace;

  --text-3xs: 0.6875rem;
  --text-3xs--line-height: 0.9375rem;
  --text-2xs: 0.75rem;
  --text-2xs--line-height: 1rem;

  --spacing-touch: 3rem;

  /* Card elevations (The MAY Coffee): shadows tinted with espresso ink. */
  --shadow-card: 0 1px 3px 0 rgb(43 24 16 / 0.07), 0 1px 2px -1px rgb(43 24 16 / 0.07);
  --shadow-card-hover: 0 4px 6px -1px rgb(43 24 16 / 0.08), 0 2px 4px -2px rgb(43 24 16 / 0.06);
  --shadow-modal: 0 20px 25px -5px rgb(43 24 16 / 0.12), 0 10px 10px -5px rgb(43 24 16 / 0.05);

  --color-background: var(--background);
  --color-foreground: var(--foreground);
  --color-card: var(--card);
  --color-card-foreground: var(--card-foreground);
  --color-popover: var(--popover);
  --color-popover-foreground: var(--popover-foreground);
  --color-primary: var(--primary);
  --color-primary-foreground: var(--primary-foreground);
  --color-primary-hover: var(--primary-hover);
  --color-primary-soft: var(--primary-soft);
  --color-secondary: var(--secondary);
  --color-secondary-foreground: var(--secondary-foreground);
  --color-muted: var(--muted);
  --color-muted-foreground: var(--muted-foreground);
  --color-accent: var(--accent);
  --color-accent-foreground: var(--accent-foreground);
  --color-destructive: var(--destructive);
  --color-destructive-foreground: var(--destructive-foreground);
  --color-destructive-soft: var(--destructive-soft);
  --color-success: var(--success);
  --color-success-foreground: var(--success-foreground);
  --color-success-soft: var(--success-soft);
  --color-warning: var(--warning);
  --color-warning-foreground: var(--warning-foreground);
  --color-warning-soft: var(--warning-soft);
  --color-info: var(--info);
  --color-info-foreground: var(--info-foreground);
  --color-info-soft: var(--info-soft);
  --color-border: var(--border);
  --color-input: var(--input);
  --color-ring: var(--ring);
  --color-brand: var(--brand);
  --color-scrim: var(--scrim);

  --color-sidebar: var(--sidebar);
  --color-sidebar-foreground: var(--sidebar-foreground);
  --color-sidebar-primary: var(--sidebar-primary);
  --color-sidebar-primary-foreground: var(--sidebar-primary-foreground);
  --color-sidebar-accent: var(--sidebar-accent);
  --color-sidebar-accent-foreground: var(--sidebar-accent-foreground);
  --color-sidebar-border: var(--sidebar-border);
  --color-sidebar-ring: var(--sidebar-ring);

  --radius-sm: calc(var(--radius) * 0.6);
  --radius-md: calc(var(--radius) * 0.8);
  --radius-lg: var(--radius);
  --radius-xl: calc(var(--radius) * 1.33);
  --radius-2xl: calc(var(--radius) * 1.7);
  --radius-3xl: calc(var(--radius) * 2.2);
}

/* The MAY Coffee: cream and roast. Values are checked by src/lib/theme-contrast.test.ts. */
:root {
  --background: #f7f2ea;
  --foreground: #2b1810;
  --card: #fffdf9;
  --card-foreground: #2b1810;
  --popover: #fffdf9;
  --popover-foreground: #2b1810;
  --primary: #6b3a1e;
  --primary-foreground: #fffaf2;
  --primary-hover: #4a2310;
  --primary-soft: #f3e6d8;
  --secondary: #efe2d0;
  --secondary-foreground: #4a2310;
  --muted: #efe7dc;
  --muted-foreground: #6f5a4b;
  --accent: #efe2d0;
  --accent-foreground: #4a2310;
  --destructive: #b42318;
  --destructive-foreground: #ffffff;
  --destructive-soft: #fbe9e7;
  --success: #2a7348;
  --success-foreground: #ffffff;
  --success-soft: #e5f1e8;
  --warning: #8f5d12;
  --warning-foreground: #ffffff;
  --warning-soft: #fbf0dc;
  --info: #376785;
  --info-foreground: #ffffff;
  --info-soft: #e4eef4;
  --border: #e2d6c6;
  --input: #d8c9b6;
  --ring: #8c4f24;
  --brand: #4a2310;
  --scrim: #1a110c;
  --radius: 0.75rem;

  --sidebar: #f7f2ea;
  --sidebar-foreground: #2b1810;
  --sidebar-primary: #6b3a1e;
  --sidebar-primary-foreground: #fffaf2;
  --sidebar-accent: #efe2d0;
  --sidebar-accent-foreground: #4a2310;
  --sidebar-border: #e2d6c6;
  --sidebar-ring: #8c4f24;
}

/* The MAY Coffee: espresso. */
.dark {
  --background: #1a110c;
  --foreground: #f3e9dc;
  --card: #241811;
  --card-foreground: #f3e9dc;
  --popover: #241811;
  --popover-foreground: #f3e9dc;
  --primary: #d9a66b;
  --primary-foreground: #1a110c;
  --primary-hover: #e6bb88;
  --primary-soft: #3a2818;
  --secondary: #33241a;
  --secondary-foreground: #f3e9dc;
  --muted: #2e2017;
  --muted-foreground: #b9a593;
  --accent: #33241a;
  --accent-foreground: #f3e9dc;
  --destructive: #f07167;
  --destructive-foreground: #1a110c;
  --destructive-soft: #3a1714;
  --success: #6fbf8a;
  --success-foreground: #1a110c;
  --success-soft: #1d2e22;
  --warning: #e0a84a;
  --warning-foreground: #1a110c;
  --warning-soft: #33260f;
  --info: #7fb1d1;
  --info-foreground: #1a110c;
  --info-soft: #16252f;
  --border: #3a2a1f;
  --input: #443225;
  --ring: #d9a66b;
  --brand: #f3e9dc;
  --scrim: #1a110c;

  --sidebar: #241811;
  --sidebar-foreground: #f3e9dc;
  --sidebar-primary: #d9a66b;
  --sidebar-primary-foreground: #1a110c;
  --sidebar-accent: #33241a;
  --sidebar-accent-foreground: #f3e9dc;
  --sidebar-border: #3a2a1f;
  --sidebar-ring: #d9a66b;
}
```

- [ ] **Step 5: Run the contrast test to verify it passes**

Run: `bun test src/lib/theme-contrast.test.ts`
Expected: PASS for both themes (all pairs ≥ 4.5). If a pair fails, darken (light) or lighten (dark) the **text** token of that pair in small steps until it passes, and record the changed value in the commit body.

- [ ] **Step 6: Run the verification trio**

Run: `bun test && bun run lint && bun run build`
Expected: all pass. The build log shows `cormorant-garamond-*` font files emitted.

- [ ] **Step 7: Commit**

```bash
git add web/src/index.css web/src/lib/theme-contrast.test.ts web/package.json web/bun.lock
git commit -m "feat(rebrand): The MAY Coffee theme tokens, display font and contrast test"
```

---

### Task 2: Logo, brand name and favicon

**Files:**
- Create (generated, then committed): `web/src/components/brand/logo-paths.ts`, `web/src/assets/brand/logo-full.svg`, `web/src/assets/brand/logo-mark.svg`
- Modify (generated): `web/public/favicon.svg`
- Create: `web/src/lib/brand.ts`, `web/src/components/brand/brand-logo.tsx`, `web/src/components/brand/brand-logo.test.tsx`
- Modify: `web/index.html:7`
- Scratch only (not committed): `<scratchpad>/logo-build/build-logo.mjs`, `<scratchpad>/logo-build/render.mjs`

**Interfaces:**
- Consumes: `text-brand` utility (Task 1); `cn` from `@/lib/utils`.
- Produces:
  - `web/src/lib/brand.ts`: `export const BRAND_NAME = "The MAY Coffee";`
  - `web/src/components/brand/logo-paths.ts`: `interface LogoPath { readonly d: string; readonly fillRule?: "evenodd"; readonly transform?: string }`, `interface LogoGeometry { readonly viewBox: string; readonly paths: readonly LogoPath[] }`, `export const LOGO_FULL: LogoGeometry`, `export const LOGO_MARK: LogoGeometry`.
  - `web/src/components/brand/brand-logo.tsx`: `export type BrandLogoVariant = "full" | "mark"`, `export function BrandLogo(props: { variant?: BrandLogoVariant; className?: string }): JSX.Element` (default variant `"full"`).

Source logo: `C:\Users\Laffy\Downloads\the-may-coffee-logo.svg` (600×600). It contains three ring paths `id="arc-upper|arc-lower-right|arc-coffee-wave"`, a `<text>` "The" (Cormorant Garamond 500, x=286, y=220, size 88, letter-spacing −0.02em, anchor middle), four letter paths `fill="#FFFFFF"` in the order M, A (with `fill-rule="evenodd"`), Y, drop, and a `<text>` "COFFEE" (Cinzel 500, x=304, y=406, size 22, letter-spacing 0.42em, anchor middle), all inside a mask over a textured rect.

- [ ] **Step 1: Write the failing component and asset tests**

Create `web/src/lib/brand.ts`:

```ts
/** The store's display name. Replaced by the store profile once backend-alignment BA-2 lands. */
export const BRAND_NAME = "The MAY Coffee";
```

Create `web/src/components/brand/brand-logo.test.tsx`:

```tsx
import { describe, expect, it } from "bun:test";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { renderToString } from "react-dom/server";
import { BrandLogo } from "./brand-logo";
import { LOGO_FULL, LOGO_MARK } from "./logo-paths";

const WEB = join(import.meta.dir, "..", "..", "..");
const count = (html: string, needle: string) => html.split(needle).length - 1;

describe("BrandLogo", () => {
  it("renders the full logo as an accessible single-colour image", () => {
    const html = renderToString(<BrandLogo />);
    expect(html).toContain('role="img"');
    expect(html).toContain('aria-label="The MAY Coffee"');
    expect(html).toContain(`viewBox="${LOGO_FULL.viewBox}"`);
    expect(html).toContain('fill="currentColor"');
    expect(html).toContain("text-brand");
    expect(count(html, "<path")).toBe(LOGO_FULL.paths.length);
  });

  it("renders the mark with fewer shapes than the full logo", () => {
    const html = renderToString(<BrandLogo variant="mark" className="size-9" />);
    expect(html).toContain(`viewBox="${LOGO_MARK.viewBox}"`);
    expect(html).toContain("size-9");
    expect(count(html, "<path")).toBe(LOGO_MARK.paths.length);
    // "The" (3 glyphs) and "COFFEE" (6 glyphs) are dropped from the mark.
    expect(LOGO_FULL.paths.length - LOGO_MARK.paths.length).toBe(9);
  });

  it("keeps the A counter open with even-odd filling", () => {
    expect(LOGO_FULL.paths.some((p) => p.fillRule === "evenodd")).toBe(true);
    expect(renderToString(<BrandLogo />)).toContain('fill-rule="evenodd"');
  });
});

describe("logo files", () => {
  const files = ["src/assets/brand/logo-full.svg", "src/assets/brand/logo-mark.svg", "public/favicon.svg"];

  it.each(files)("%s needs no network, font, mask or filter", (file) => {
    const svg = readFileSync(join(WEB, file), "utf8");
    expect(svg).toContain("<path");
    for (const banned of ["<text", "@import", "googleapis", "<filter", "<mask", "Gradient"]) {
      expect(svg).not.toContain(banned);
    }
  });

  it("colours the favicon for light and dark tab bars", () => {
    const svg = readFileSync(join(WEB, "public/favicon.svg"), "utf8");
    expect(svg).toContain("#4a2310");
    expect(svg).toContain("prefers-color-scheme:dark");
    expect(svg).toContain("#f3e9dc");
  });
});
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `bun test src/components/brand/brand-logo.test.tsx`
Expected: FAIL with `Cannot find module './brand-logo'`.

- [ ] **Step 3: Set up the scratch logo workspace**

The scratchpad path is the session's scratchpad directory (absolute). Run from Git Bash:

```bash
SCRATCH="<scratchpad>/logo-build"
mkdir -p "$SCRATCH" && cd "$SCRATCH"
bun init -y >/dev/null
bun add opentype.js @fontsource/cormorant-garamond @fontsource/cinzel @resvg/resvg-js
ls node_modules/@fontsource/cormorant-garamond/files/cormorant-garamond-latin-500-normal.woff node_modules/@fontsource/cinzel/files/cinzel-latin-500-normal.woff
```

Expected: both `.woff` paths are listed.

- [ ] **Step 4: Write the logo build script**

Create `<scratchpad>/logo-build/build-logo.mjs`:

```js
// One-off: converts the owner's textured, font-dependent logo into flat path data.
// Usage: bun build-logo.mjs <source.svg> <web dir>
import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import opentype from "opentype.js";

const [src, web] = process.argv.slice(2);
if (!src || !web) throw new Error("usage: bun build-logo.mjs <source.svg> <web dir>");
const svg = readFileSync(src, "utf8");

const r1 = (n) => Math.round(n * 10) / 10;
const clean = (d) => d.replace(/&#10;/g, " ").replace(/\s+/g, " ").trim();
const round = (d) => d.replace(/-?\d+\.\d+/g, (n) => String(r1(Number(n))));

const arcs = [...svg.matchAll(/<path id="arc-[^"]+" d="([^"]+)"/g)].map((m) => ({ d: round(clean(m[1])) }));
const letters = [...svg.matchAll(/<path fill="#FFFFFF"((?: fill-rule="evenodd")?) d="([^"]+)"/g)].map((m) => ({
  d: round(clean(m[2])),
  ...(m[1] ? { fillRule: "evenodd" } : {}),
}));
if (arcs.length !== 3) throw new Error(`expected 3 ring paths, got ${arcs.length}`);
if (letters.length !== 4) throw new Error(`expected M, A, Y and drop, got ${letters.length}`);

/** Bounding box from the comma-separated coordinate pairs the source uses. */
function bbox(paths) {
  const b = { x0: Infinity, y0: Infinity, x1: -Infinity, y1: -Infinity };
  for (const { d } of paths) {
    for (const m of d.matchAll(/(-?\d+(?:\.\d+)?),(-?\d+(?:\.\d+)?)/g)) {
      const x = Number(m[1]);
      const y = Number(m[2]);
      b.x0 = Math.min(b.x0, x); b.y0 = Math.min(b.y0, y);
      b.x1 = Math.max(b.x1, x); b.y1 = Math.max(b.y1, y);
    }
  }
  return b;
}

function loadFont(pkg, file) {
  const buf = readFileSync(join(import.meta.dir, "node_modules", "@fontsource", pkg, "files", file));
  return opentype.parse(buf.buffer.slice(buf.byteOffset, buf.byteOffset + buf.byteLength));
}

/**
 * Lays out `text` like SVG `<text text-anchor="middle" letter-spacing=…>`:
 * browsers add the tracking after every glyph, the last one included, and
 * centre the whole advance on `cx`.
 */
function textPaths(font, text, cx, baseline, size, trackingEm) {
  const scale = size / font.unitsPerEm;
  const track = trackingEm * size;
  const glyphs = font.stringToGlyphs(text);
  const adv = glyphs.map(
    (g, i) => g.advanceWidth * scale + (i < glyphs.length - 1 ? font.getKerningValue(g, glyphs[i + 1]) * scale : 0),
  );
  const width = adv.reduce((a, b) => a + b, 0) + track * glyphs.length;
  let x = cx - width / 2;
  const out = [];
  glyphs.forEach((g, i) => {
    const d = g.getPath(x, baseline, size).toPathData(1);
    if (d) out.push({ d });
    x += adv[i] + track;
  });
  return out;
}

const cormorant = loadFont("cormorant-garamond", "cormorant-garamond-latin-500-normal.woff");
const cinzel = loadFont("cinzel", "cinzel-latin-500-normal.woff");
const the = textPaths(cormorant, "The", 286, 220, 88, -0.02);
const coffee = textPaths(cinzel, "COFFEE", 304, 406, 22, 0.42);
if (the.length !== 3 || coffee.length !== 6) throw new Error(`glyphs: The=${the.length} COFFEE=${coffee.length}`);

const ring = bbox(arcs);
const may = bbox(letters);
const margin = 8;
const viewBox = [ring.x0 - margin, ring.y0 - margin, ring.x1 - ring.x0 + 2 * margin, ring.y1 - ring.y0 + 2 * margin]
  .map(r1)
  .join(" ");
const dx = r1((ring.x0 + ring.x1) / 2 - (may.x0 + may.x1) / 2);
const dy = r1((ring.y0 + ring.y1) / 2 - (may.y0 + may.y1) / 2);

const full = { viewBox, paths: [...arcs, ...the, ...letters, ...coffee] };
const mark = { viewBox, paths: [...arcs, ...letters.map((l) => ({ ...l, transform: `translate(${dx} ${dy})` }))] };

const pathTag = (p) =>
  `<path d="${p.d}"${p.fillRule ? ` fill-rule="${p.fillRule}"` : ""}${p.transform ? ` transform="${p.transform}"` : ""}/>`;
const toSvg = (g, style) =>
  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="${g.viewBox}" role="img" aria-label="The MAY Coffee"${
    style ? "" : ' fill="currentColor"'
  }>${style ?? ""}${g.paths.map(pathTag).join("")}</svg>\n`;
const faviconStyle = "<style>path{fill:#4a2310}@media (prefers-color-scheme:dark){path{fill:#f3e9dc}}</style>";

const ts = `// Generated from the owner's the-may-coffee-logo.svg by the one-off script in
// docs/superpowers/plans/2026-12-04-the-may-coffee-rebrand.md (Task 2). Do not edit by hand.

export interface LogoPath {
  readonly d: string;
  readonly fillRule?: "evenodd";
  readonly transform?: string;
}

export interface LogoGeometry {
  readonly viewBox: string;
  readonly paths: readonly LogoPath[];
}

export const LOGO_FULL: LogoGeometry = ${JSON.stringify(full, null, 2)};

export const LOGO_MARK: LogoGeometry = ${JSON.stringify(mark, null, 2)};
`;

mkdirSync(join(web, "src/assets/brand"), { recursive: true });
mkdirSync(join(web, "src/components/brand"), { recursive: true });
writeFileSync(join(web, "src/assets/brand/logo-full.svg"), toSvg(full));
writeFileSync(join(web, "src/assets/brand/logo-mark.svg"), toSvg(mark));
writeFileSync(join(web, "public/favicon.svg"), toSvg(mark, faviconStyle));
writeFileSync(join(web, "src/components/brand/logo-paths.ts"), ts);
console.log(JSON.stringify({ ring, may, dx, dy, viewBox, full: full.paths.length, mark: mark.paths.length }));
```

- [ ] **Step 5: Run the script**

```bash
cd "<scratchpad>/logo-build"
bun build-logo.mjs "C:/Users/Laffy/Downloads/the-may-coffee-logo.svg" "E:/Code/pos-cafe/web"
```

Expected: one JSON line with `"full":16,"mark":7` and a `viewBox` roughly `64 66 472 472` (the ring spans about x 72–528). Files written: `web/src/assets/brand/logo-full.svg`, `logo-mark.svg`, `web/public/favicon.svg`, `web/src/components/brand/logo-paths.ts`.

- [ ] **Step 6: Render the outputs and inspect them**

Create `<scratchpad>/logo-build/render.mjs`:

```js
// Usage: bun render.mjs <web dir> <out dir>
import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { Resvg } from "@resvg/resvg-js";

const [web, out] = process.argv.slice(2);
mkdirSync(out, { recursive: true });
const jobs = [
  ["src/assets/brand/logo-full.svg", "full-512.png", 512],
  ["src/assets/brand/logo-mark.svg", "mark-512.png", 512],
  ["src/assets/brand/logo-mark.svg", "mark-32.png", 32],
  ["public/favicon.svg", "favicon-16.png", 16],
];
for (const [file, name, width] of jobs) {
  const svg = readFileSync(join(web, file), "utf8").replace('fill="currentColor"', 'fill="#4a2310"');
  const png = new Resvg(svg, { fitTo: { mode: "width", value: width }, background: "#f7f2ea" }).render().asPng();
  writeFileSync(join(out, name), png);
}
console.log("rendered", jobs.length);
```

Run: `bun render.mjs "E:/Code/pos-cafe/web" "<scratchpad>/logo-build/out"`

Then open `full-512.png` and `mark-512.png` with the Read tool and compare against the owner's brand sheet:
- "The" sits centred above MAY, in a light serif; "COFFEE" is wide-tracked uppercase below MAY.
- The A's counter is open (not filled).
- The drop hangs under the Y's V-point.
- In the mark, MAY sits visually centred in the ring.

If "The" or "COFFEE" is visibly off-centre, the kerning or tracking assumption is wrong: rerun Step 5 with `trackingEm` applied only between glyphs (change `track * glyphs.length` to `track * (glyphs.length - 1)`) and compare again. If MAY looks too high or low in the mark, adjust `dy` by hand in `logo-paths.ts`, `logo-mark.svg` and `favicon.svg` together and note it in the commit body.

- [ ] **Step 7: Write `BrandLogo`**

Create `web/src/components/brand/brand-logo.tsx`:

```tsx
import { BRAND_NAME } from "@/lib/brand";
import { cn } from "@/lib/utils";
import { LOGO_FULL, LOGO_MARK } from "./logo-paths";

export type BrandLogoVariant = "full" | "mark";

/**
 * The MAY Coffee logo, single colour (`currentColor`, default `text-brand`).
 * `full` carries "The" and "COFFEE"; use `mark` under ~48px, where they are illegible.
 * Size it with `className` (e.g. `size-9`).
 */
export function BrandLogo({ variant = "full", className }: { variant?: BrandLogoVariant; className?: string }) {
  const logo = variant === "full" ? LOGO_FULL : LOGO_MARK;
  return (
    <svg
      xmlns="http://www.w3.org/2000/svg"
      viewBox={logo.viewBox}
      role="img"
      aria-label={BRAND_NAME}
      fill="currentColor"
      className={cn("shrink-0 text-brand", className)}
    >
      {logo.paths.map((p, i) => (
        <path key={i} d={p.d} fillRule={p.fillRule} transform={p.transform} />
      ))}
    </svg>
  );
}
```

- [ ] **Step 8: Set the document title**

In `web/index.html` replace `<title>web</title>` with `<title>The MAY Coffee</title>`.

- [ ] **Step 9: Run the tests to verify they pass**

Run: `bun test src/components/brand/brand-logo.test.tsx`
Expected: PASS (7 tests).

- [ ] **Step 10: Run the verification trio**

Run: `bun test && bun run lint && bun run build`
Expected: all pass.

- [ ] **Step 11: Commit**

```bash
git add web/src/lib/brand.ts web/src/components/brand web/src/assets/brand web/public/favicon.svg web/index.html
git commit -m "feat(rebrand): flat The MAY Coffee logo, BrandLogo component and favicon"
```

---

### Task 3: Raw-palette guard and shared UI overlays

**Files:**
- Create: `web/src/lib/no-raw-palette.test.ts`
- Modify: `web/src/components/ui/dialog.tsx:32`, `web/src/components/ui/drawer.tsx:72`, `web/src/components/ui/sheet.tsx:29`

**Interfaces:**
- Consumes: `bg-scrim` utility (Task 1).
- Produces: `ALLOWLIST` in `web/src/lib/no-raw-palette.test.ts`, a `const` array of directory prefixes relative to `web/src` using `/`. Tasks 5–10 delete entries from it; Task 10 deletes the array and its test.

- [ ] **Step 1: Write the guard test**

Create `web/src/lib/no-raw-palette.test.ts`:

```ts
import { describe, expect, it } from "bun:test";
import { readdirSync, readFileSync, statSync } from "node:fs";
import { join, relative, sep } from "node:path";

/**
 * Colour comes from theme tokens (src/index.css), never from Tailwind's raw
 * palette, so the brand can change in one file and success / warning / error
 * keep their meaning. See docs/superpowers/specs/2026-12-04-the-may-coffee-rebrand-design.md §6.2.
 */
const SRC = join(import.meta.dir, "..");

const RAW =
  /\b(?:(?:bg|text|border|ring|ring-offset|from|via|to|fill|stroke|outline|divide|placeholder|caret|accent|decoration|shadow)-(?:slate|gray|zinc|neutral|stone|red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose)-\d{2,3}|bg-white|text-white|bg-black)\b/g;

const IGNORED = [/\.test\.tsx?$/, /^routeTree\.gen\.ts$/, /^api\/generated\//];

/** Directories still on the old emerald/slate palette. Each sweep task removes its entries. */
const ALLOWLIST: readonly string[] = [
  "components/feedback/",
  "components/layout/",
  "features/auth/",
  "features/catalog/",
  "features/inventory/",
  "features/kds/",
  "features/manage/",
  "features/pos/",
  "features/settings/",
  "features/shift/",
  "features/staff/",
  "features/store-features/",
  "features/tables/",
];

function sourceFiles(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const full = join(dir, name);
    if (statSync(full).isDirectory()) return sourceFiles(full);
    return /\.tsx?$/.test(name) ? [full] : [];
  });
}

interface Hit {
  file: string;
  line: number;
  match: string;
}

function hits(): Hit[] {
  const out: Hit[] = [];
  for (const full of sourceFiles(SRC)) {
    const file = relative(SRC, full).split(sep).join("/");
    if (IGNORED.some((re) => re.test(file))) continue;
    readFileSync(full, "utf8")
      .split("\n")
      .forEach((text, i) => {
        for (const m of text.matchAll(RAW)) out.push({ file, line: i + 1, match: m[0] });
      });
  }
  return out;
}

describe("raw Tailwind palette classes", () => {
  const all = hits();

  it("are not used outside directories still being migrated", () => {
    const outside = all
      .filter((h) => !ALLOWLIST.some((prefix) => h.file.startsWith(prefix)))
      .map((h) => `${h.file}:${h.line} ${h.match}`);
    expect(outside).toEqual([]);
  });

  it("allowlist names only directories that still need migrating", () => {
    const done = ALLOWLIST.filter((prefix) => !all.some((h) => h.file.startsWith(prefix)));
    expect(done).toEqual([]);
  });
});
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `bun test src/lib/no-raw-palette.test.ts`
Expected: FAIL in "are not used outside directories still being migrated" with exactly:

```
components/ui/dialog.tsx:32 bg-black
components/ui/drawer.tsx:72 bg-black
components/ui/sheet.tsx:29 bg-slate-900
```

If other files appear (for example under `routes/`), add their directory prefix to `ALLOWLIST` and note in the commit body which later task owns it (default: Task 10).

- [ ] **Step 3: Fix the shared overlays**

- `web/src/components/ui/dialog.tsx:32`: `bg-black/80` → `bg-scrim/80`
- `web/src/components/ui/drawer.tsx:72`: `bg-black/80` → `bg-scrim/80`
- `web/src/components/ui/sheet.tsx:29`: `bg-slate-900/40` → `bg-scrim/40`

- [ ] **Step 4: Run the test to verify it passes**

Run: `bun test src/lib/no-raw-palette.test.ts`
Expected: PASS (2 tests).

- [ ] **Step 5: Run the verification trio**

Run: `bun test && bun run lint && bun run build`
Expected: all pass.

- [ ] **Step 6: Commit**

```bash
git add web/src/lib/no-raw-palette.test.ts web/src/components/ui/dialog.tsx web/src/components/ui/drawer.tsx web/src/components/ui/sheet.tsx
git commit -m "test(rebrand): reject raw Tailwind palette classes outside an allowlist"
```

---

### Task 4: DESIGN.md for The MAY Coffee (closes PR 1)

**Files:**
- Modify: `design-system/pos-cafe/DESIGN.md` (frontmatter lines 1–~100 and the body)

**Interfaces:**
- Consumes: final token values from `web/src/index.css` (Task 1; use the file, not this plan, if Task 1 adjusted any value), `BrandLogo` API (Task 2), the guard rule (Task 3).
- Produces: documentation only.

- [ ] **Step 1: Rewrite the frontmatter**

Set `name: The MAY Coffee POS`. Replace the `colors:` map with two maps, `colors-light:` and `colors-dark:`, each listing every token from `web/src/index.css` `:root` / `.dark` with its hex value (same names, without `--`). In `typography:`, add:

```yaml
  display-xl:
    fontFamily: Cormorant Garamond
    fontSize: 32px
    fontWeight: '600'
    lineHeight: 38px
    letterSpacing: -0.01em
```

and change every `fontFamily: Outfit` to `fontFamily: Be Vietnam Pro` (the app has used Be Vietnam Pro since the web slices; Outfit was never shipped).

- [ ] **Step 2: Rewrite the body header and add the brand sections**

- Title: `# Design System: The MAY Coffee POS`. Directly under it add:
  > Supersedes the "Crisp Emerald" edition. The HTML mockups in `pages/` and `index.html` still show the emerald palette and are kept as historical layout references only.
- Add `## Brand` with: the brief (coffee brown for warmth, cream for lightness, minimal and elegant), the logo anatomy (ring, "The", "MAY" with the coffee-drop Y, "COFFEE"), and a table of variants: `full` for sign-in, lock, workspace picker and receipts; `mark` for headers, favicon and anything under ~48px; always single colour via `currentColor`, default `text-brand`; never textured, never recoloured outside `brand`, `foreground` or `primary-foreground`.
- Add `## Colour roles` with the semantic token table (primary, primary-hover, primary-soft, brand, scrim, success, warning, info, destructive, each with its `-soft` / `-foreground`) and one line per role saying when to use it, copied from the Class mapping in this plan.
- Add `## Rules` with: "No raw Tailwind palette classes (`emerald-500`, `slate-200`, `bg-white`…) in `web/src`; `src/lib/no-raw-palette.test.ts` enforces it." and "Every text/background pair reaches 4.5:1 in both themes; `src/lib/theme-contrast.test.ts` enforces it."
- Add `## Typography roles`: Be Vietnam Pro for all UI text, JetBrains Mono for money and codes, Cormorant Garamond (`font-display`) only for the store name and greeting on sign-in, lock and workspace picker and for page-level titles; never in POS order panes, KDS tickets, dialogs, cards or buttons.
- Remove every remaining sentence that names emerald, indigo or "Crisp Emerald" as current.

- [ ] **Step 3: Check for leftovers**

Run (from repo root): `grep -n -i "emerald\|indigo\|outfit" design-system/pos-cafe/DESIGN.md`
Expected: only the supersession note line mentions emerald.

- [ ] **Step 4: Commit**

```bash
git add design-system/pos-cafe/DESIGN.md
git commit -m "docs(rebrand): rewrite DESIGN.md as The MAY Coffee design system"
```

- [ ] **Step 5: PR boundary**

Stop. Report to the user that PR 1 (Tasks 1–4) is ready on `feat/may-coffee-rebrand` and ask whether to push and open it. Token-driven parts of the app (shadcn components, `bg-background`, `text-foreground`) now render brown; hard-coded screens stay emerald until their task.

---

### Task 5: Auth screens and app shell (PR 2)

**Files:**
- Modify: `web/src/features/auth/components/login-view.tsx`, `lock-overlay.tsx`, `workspace-picker.tsx`, `auth-header.tsx`, `pin-pad.tsx`, and any other `features/auth/**` file the guard lists
- Modify: `web/src/components/layout/pos-header.tsx`, `web/src/components/feedback/stock-toast.tsx`, `manager-approval-dialog.tsx`, and any other file the guard lists under `components/layout/` or `components/feedback/`
- Modify: `web/src/lib/no-raw-palette.test.ts` (`ALLOWLIST`)

**Interfaces:**
- Consumes: `BrandLogo` from `@/components/brand/brand-logo`, `BRAND_NAME` from `@/lib/brand`, tokens from Task 1.
- Produces: no new exports.

- [ ] **Step 1: Branch**

```bash
git checkout master && git pull && git checkout -b feat/may-coffee-rebrand-shell
```

- [ ] **Step 2: Shrink the allowlist and watch the guard fail**

In `web/src/lib/no-raw-palette.test.ts` delete `"components/feedback/"`, `"components/layout/"` and `"features/auth/"` from `ALLOWLIST`.
Run: `bun test src/lib/no-raw-palette.test.ts`
Expected: FAIL listing every raw class in those directories (about 100 hits). Keep this list; it is the work queue.

- [ ] **Step 3: Replace the logo and the store name**

- `login-view.tsx` (lines ~79–90): delete the gradient bar's gradient classes and use `bg-primary` on the same `h-1.5` bar. Replace the tile holding `<Coffee className="size-7" />` and the "The Coffee Workshop" heading with:

  ```tsx
  <BrandLogo variant="full" className="size-28" />
  <h1 className="sr-only" id="auth-title">{BRAND_NAME}</h1>
  ```

  (The logo already shows the name visually; the screen-reader-only `h1` keeps the page's heading and its `id`.) Remove the now-unused `Coffee` import.
- `workspace-picker.tsx` (lines ~75–90): same bar change; replace the `<Coffee className="size-7" />` tile with `<BrandLogo variant="full" className="size-24" />`. Keep the existing `h1` greeting text and add `font-display text-3xl font-semibold` to it (replacing `text-2xl font-bold tracking-tight`). Keep the `Coffee` import only if it is still used as a workspace icon.
- `lock-overlay.tsx` (lines ~66–75): same bar change; replace the amber lock tile with `<BrandLogo variant="full" className="size-24" />` followed by the existing `h2` "Khóa phiên trạm", whose classes become `font-display text-3xl font-semibold text-foreground`.
- `auth-header.tsx:47`: replace `<span className="text-xs font-semibold text-foreground">The Coffee Workshop</span>` with:

  ```tsx
  <BrandLogo variant="mark" className="size-7" />
  <span className="text-xs font-semibold text-foreground">{BRAND_NAME}</span>
  ```

- `pos-header.tsx:66-71`: replace the `bg-primary` tile with `<Coffee className="h-5 w-5" />` by `<BrandLogo variant="mark" className="size-9" />`, and `POS Cafe` by `{BRAND_NAME}`. In the sheet header (lines ~103–106) replace the small tile with `<BrandLogo variant="mark" className="size-8" />` and `<span>POS Cafe</span>` by `<span>{BRAND_NAME}</span>`. Remove the `Coffee` import. ("POS Cafe" was a third placeholder name the spec missed; it goes with the other two.)

- [ ] **Step 4: Sweep the remaining classes**

Apply the Class mapping (Global Constraints) to every hit from Step 2. Worked examples from these files:

| File:line | Before | After |
| --- | --- | --- |
| `pos-header.tsx:141`, `auth-header.tsx:59` (sound on) | `border-emerald-200 bg-emerald-50/70 text-emerald-700 hover:bg-emerald-100/70 focus:ring-emerald-500/20 dark:border-emerald-800 dark:bg-emerald-950/40 dark:text-emerald-400` | `border-primary/30 bg-primary-soft text-primary hover:bg-primary-soft/80 focus:ring-ring/30` |
| `login-view.tsx:131`, `lock-overlay.tsx:99` (PIN dot slot filled) | `border-emerald-500 bg-emerald-50/70 dark:border-emerald-700 dark:bg-emerald-950/40` | `border-primary bg-primary-soft` |
| `login-view.tsx:141`, `lock-overlay.tsx:109` (PIN dot) | `bg-emerald-600 ring-4 ring-emerald-200/80 … dark:bg-emerald-500 dark:ring-emerald-900/50` | `bg-primary ring-4 ring-primary/20 …` |
| `login-view.tsx:153`, `lock-overlay.tsx:121` | `text-emerald-600 dark:text-emerald-400` | `text-primary` |
| `login-view.tsx:176`, `lock-overlay.tsx:144`, `workspace-picker.tsx:151` (submit) | `bg-emerald-600 … text-white … hover:bg-emerald-700` | `bg-primary … text-primary-foreground … hover:bg-primary-hover` |
| `workspace-picker.tsx:110` (selected workspace) | `border-emerald-500 bg-emerald-50/90 text-emerald-950 ring-2 ring-emerald-500/20 … dark:bg-emerald-950/40 dark:text-emerald-200` | `border-primary bg-primary-soft text-foreground ring-2 ring-primary/20 …` |
| `workspace-picker.tsx:119` | `bg-emerald-600 text-white` | `bg-primary text-primary-foreground` |
| `workspace-picker.tsx:134` | `bg-emerald-200/70 text-emerald-800 dark:bg-emerald-900 dark:text-emerald-300` | `bg-primary/15 text-primary` |
| `stock-toast.tsx:25` | `border-slate-700/80 bg-slate-900 … text-white` | `border-border bg-card … text-card-foreground` (a light card toast: the status icons below need a background they contrast with in both themes) |
| `stock-toast.tsx:29` | `bg-rose-500/20 text-rose-400` / `bg-emerald-500/20 text-emerald-400` | `bg-destructive-soft text-destructive` / `bg-success-soft text-success` |
| `stock-toast.tsx:34` | `text-slate-100` | delete (inherits `text-card-foreground`) |
| `manager-approval-dialog.tsx:92` | `bg-slate-900/60` | `bg-scrim/60` |

- [ ] **Step 5: Run the guard to verify it passes**

Run: `bun test src/lib/no-raw-palette.test.ts`
Expected: PASS.

- [ ] **Step 6: Run the verification trio**

Run: `bun test && bun run lint && bun run build`
Expected: all pass. If an existing test asserted "The Coffee Workshop", "POS Cafe" or a raw class in these directories, update it to `BRAND_NAME` / the token class and list it in the commit body.

- [ ] **Step 7: Visual check in both themes**

Use the `run` skill to launch the backend and `bun run dev`. Screenshot, in light then dark theme (toggle in Cài đặt, or set `localStorage.pos_theme` to `"dark"`): sign-in, workspace picker, lock overlay, POS header with the compact nav sheet open, a stock toast (success and error), the manager approval dialog. Check: logo legible and centred; no emerald or slate left; PIN dots and selected workspace read as selected; success toast green, error toast red. With the network disconnected (backend on localhost only), reload sign-in and confirm the logo still renders correctly.

- [ ] **Step 8: Commit**

```bash
git add web/src
git commit -m "feat(rebrand): The MAY Coffee logo and palette on auth screens and app shell"
```

Then stop at the PR boundary and ask the user whether to push and open PR 2.

---

### Task 6: POS and shift (PR 3)

**Files:**
- Modify: every file the guard lists under `web/src/features/pos/` and `web/src/features/shift/` (`features/history/` has no hits today; include it only if the guard lists it)
- Modify: `web/src/lib/no-raw-palette.test.ts` (`ALLOWLIST`)

**Interfaces:**
- Consumes: tokens from Task 1.
- Produces: no new exports.

- [ ] **Step 1: Branch**

```bash
git checkout master && git pull && git checkout -b feat/may-coffee-rebrand-pos
```

- [ ] **Step 2: Shrink the allowlist and watch the guard fail**

Delete `"features/pos/"` and `"features/shift/"` from `ALLOWLIST`.
Run: `bun test src/lib/no-raw-palette.test.ts`
Expected: FAIL listing about 115 hits in those directories.

- [ ] **Step 3: Sweep the classes**

Apply the Class mapping to every hit. Role guidance specific to these screens:
- Money totals, "Đã thanh toán", change due, paid tender rows, shift reconciliation "khớp" (matches): **Success**.
- Cash over/short variance and "chưa thanh toán" pending states: **Warning**; a shortage that blocks closing: **Destructive**.
- Void, cancel, refund actions and their confirmations: **Destructive**.
- Order type or channel chips (dine-in, take-away) that used indigo/sky: **Info**.
- The main "Thanh toán", "Gửi bếp", "Mở ca", "Đóng ca" buttons and the selected menu category / selected cart line: **Brand**.
- Menu item tiles: `bg-white` → `bg-card`, `border-slate-200` → `border-border`, prices in `text-emerald-*` → `text-success` only if they were emerald; otherwise `text-foreground`.

Delete `dark:` variants that only restate the light mapping.

- [ ] **Step 4: Run the guard to verify it passes**

Run: `bun test src/lib/no-raw-palette.test.ts`
Expected: PASS.

- [ ] **Step 5: Run the verification trio**

Run: `bun test && bun run lint && bun run build`
Expected: all pass. Update any test in these directories that asserted a raw class to the token class it now renders, and list them in the commit body.

- [ ] **Step 6: Visual check in both themes**

Using the `run` skill, screenshot in light and dark: POS terminal with a draft order, checkout with cash and transfer tenders, payment success, submit/close, change-tables dialog, no-active-shift view, open shift, close shift with a variance, shift reconciliation summary. Check: paid and matched states green, variance amber, void red, main actions brown, no emerald or slate.

- [ ] **Step 7: Commit**

```bash
git add web/src
git commit -m "feat(rebrand): The MAY Coffee palette on POS and shift screens"
```

Then stop at the PR boundary and ask the user whether to push and open PR 3.

---

### Task 7: KDS and tables (PR 4)

**Files:**
- Modify: every file the guard lists under `web/src/features/kds/` and `web/src/features/tables/`
- Modify: `web/src/features/kds/components/queue-column.test.tsx:48`
- Modify: `web/src/lib/no-raw-palette.test.ts` (`ALLOWLIST`)

**Interfaces:**
- Consumes: tokens from Task 1.
- Produces: no new exports.

- [ ] **Step 1: Branch**

```bash
git checkout master && git pull && git checkout -b feat/may-coffee-rebrand-kds-tables
```

- [ ] **Step 2: Shrink the allowlist and watch the guard fail**

Delete `"features/kds/"` and `"features/tables/"` from `ALLOWLIST`.
Run: `bun test src/lib/no-raw-palette.test.ts`
Expected: FAIL listing about 230 hits.

- [ ] **Step 3: Update the KDS test that pins a raw class**

`web/src/features/kds/components/queue-column.test.tsx:48` asserts `expect(html).toContain("bg-amber-50 text-amber-800");`. Change it to `expect(html).toContain("bg-warning-soft text-warning");`.
Run: `bun test src/features/kds/components/queue-column.test.tsx`
Expected: FAIL (component still renders amber).

- [ ] **Step 4: Sweep the classes**

Apply the Class mapping. Role guidance specific to these screens:
- KDS queue columns: "Chờ" / waiting and overdue-soon tickets: **Warning**; overdue / late: **Destructive**; "Sẵn sàng" / ready and done: **Success**; in progress: **Info**. The column whose header used amber `bg-amber-50 text-amber-800` becomes `bg-warning-soft text-warning` (the test from Step 3 pins this).
- KDS title `kds-view.tsx:139` `text-slate-900` → `text-foreground`.
- Table map: free table **Success**, occupied **Brand** (`bg-primary-soft border-primary/30 text-primary`), needs attention / bill requested **Warning**, merged or unavailable **muted**.
- Table dialogs' confirm buttons: **Brand**; close/release table: **Destructive** only if it was rose/red.

- [ ] **Step 5: Run the tests to verify they pass**

Run: `bun test src/lib/no-raw-palette.test.ts src/features/kds src/features/tables`
Expected: PASS.

- [ ] **Step 6: Run the verification trio**

Run: `bun test && bun run lint && bun run build`
Expected: all pass.

- [ ] **Step 7: Visual check in both themes**

Using the `run` skill, screenshot in light and dark: KDS with tickets in every column including an overdue one, a ticket correction, the table map with free / occupied / attention tables, open-table dialog, session picker, table-name dialog. Dark theme matters most here (kitchen use): check ticket text and timers are comfortably legible.

- [ ] **Step 8: Commit**

```bash
git add web/src
git commit -m "feat(rebrand): The MAY Coffee palette on KDS and tables"
```

Then stop at the PR boundary and ask the user whether to push and open PR 4.

---

### Task 8: Catalog (PR 5)

**Files:**
- Modify: every file the guard lists under `web/src/features/catalog/` (13 files today, including `form-bits.tsx`, `catalog-nav.tsx`, `categories-view.tsx`, `groups-view.tsx`, `items-view.tsx`, `item-card.tsx`, `item-form-panel.tsx`, `group-form-panel.tsx`, `linker-view.tsx`, `retire-dialog.tsx`)
- Modify: `web/src/lib/no-raw-palette.test.ts` (`ALLOWLIST`)

**Interfaces:**
- Consumes: tokens from Task 1. `INPUT_CLASS` and `MONEY_INPUT_CLASS` in `form-bits.tsx` are imported by other catalog files; keep their names and exports.
- Produces: no new exports.

- [ ] **Step 1: Branch**

```bash
git checkout master && git pull && git checkout -b feat/may-coffee-rebrand-catalog
```

- [ ] **Step 2: Shrink the allowlist and watch the guard fail**

Delete `"features/catalog/"` from `ALLOWLIST`.
Run: `bun test src/lib/no-raw-palette.test.ts`
Expected: FAIL listing about 300 hits.

- [ ] **Step 3: Sweep the shared form classes first**

In `form-bits.tsx`:

```ts
// line 8
"h-12 min-h-[48px] w-full rounded-xl border border-input bg-card px-4 text-xs font-semibold text-foreground outline-none transition focus:border-ring focus:ring-2 focus:ring-ring/30 sm:text-sm";
// line 10
export const MONEY_INPUT_CLASS = cn(INPUT_CLASS, "font-mono text-base font-bold text-success");
```

Line 67 icon tile → `border-primary/30 bg-primary-soft text-primary`; line 142 selected option → `border-primary bg-primary-soft text-foreground ring-2 ring-primary/20`; line 189 save button → `bg-primary … text-primary-foreground … hover:bg-primary-hover`.

- [ ] **Step 4: Sweep the remaining catalog files**

Apply the Class mapping. Worked examples:

| File:line | Before | After |
| --- | --- | --- |
| `catalog-nav.tsx:23`, `categories-view.tsx:54` | `border-emerald-200 bg-emerald-50 text-emerald-600 dark:border-emerald-900 dark:bg-emerald-950/40` | `border-primary/30 bg-primary-soft text-primary` |
| `catalog-nav.tsx:27` (page title) | `text-base leading-tight font-bold text-slate-900 sm:text-lg dark:text-foreground` | `font-display text-xl leading-tight font-semibold text-foreground sm:text-2xl` |
| `catalog-nav.tsx:40`, `categories-view.tsx:36`, `groups-view.tsx:35`, `items-view.tsx:65` | `bg-emerald-600 … text-white … hover:bg-emerald-700` | `bg-primary … text-primary-foreground … hover:bg-primary-hover` |
| `catalog-nav.tsx:72` | `bg-slate-900 font-bold text-white shadow-xs dark:bg-foreground dark:text-background` | `bg-foreground font-bold text-background shadow-xs` |
| `catalog-nav.tsx:76` | `text-white dark:text-background` / `text-slate-400` | `text-background` / `text-muted-foreground` |
| `catalog-nav.tsx:82` | `bg-white/15 text-white` / `bg-slate-100 text-slate-600 dark:bg-muted` | `bg-background/15 text-background` / `bg-muted text-muted-foreground` |
| `group-form-panel.tsx:161`, `item-form-panel.tsx:182` (dashed add) | `border-dashed border-emerald-300 bg-white … text-emerald-700 hover:bg-emerald-50 … dark:bg-card` | `border-dashed border-primary/40 bg-card … text-primary hover:bg-primary-soft` |
| `groups-view.tsx:81` "Mặc định" | `text-emerald-600` | `text-success` |
| `item-card.tsx:21` | `border-slate-200 bg-card … hover:border-emerald-300 … dark:border-border` | `border-border bg-card … hover:border-primary/40` |
| `item-card.tsx:36` (badge) | `bg-amber-100 … text-amber-800 dark:bg-amber-950/40 dark:text-amber-300` | `bg-warning-soft … text-warning` |
| `item-card.tsx:43` (price) | `text-emerald-700 dark:text-emerald-400` | `text-success` |
| `item-card.tsx:45` | `text-slate-300 group-hover:text-emerald-600` | `text-muted-foreground/60 group-hover:text-primary` |
| `item-form-panel.tsx:87` (SKU) | `text-emerald-700` | `text-primary` |
| `linker-view.tsx:79` | `bg-amber-50 text-amber-600 dark:bg-amber-950/40` | `bg-warning-soft text-warning` |
| `linker-view.tsx:101` (selected) | `border-emerald-600 bg-emerald-50 font-bold text-emerald-900 dark:bg-emerald-950/40 dark:text-emerald-300` | `border-primary bg-primary-soft font-bold text-foreground` |

- [ ] **Step 5: Run the guard and catalog tests**

Run: `bun test src/lib/no-raw-palette.test.ts src/features/catalog`
Expected: PASS. If a catalog test asserted a raw class, update it to the token class and list it in the commit body.

- [ ] **Step 6: Run the verification trio**

Run: `bun test && bun run lint && bun run build`
Expected: all pass.

- [ ] **Step 7: Visual check in both themes**

Using the `run` skill, screenshot in light and dark: catalog items grid, item form (with sizes and an image), categories, topping groups and group form, batch linker with a selection, retire dialog, save progress.

- [ ] **Step 8: Commit**

```bash
git add web/src
git commit -m "feat(rebrand): The MAY Coffee palette on catalog"
```

Then stop at the PR boundary and ask the user whether to push and open PR 5.

---

### Task 9: Manage, settings and store features (PR 6, part 1)

**Files:**
- Modify: every file the guard lists under `web/src/features/manage/`, `web/src/features/settings/`, `web/src/features/store-features/`
- Modify: `web/src/features/manage/components/availability-item-card.test.tsx:46`, `web/src/features/manage/components/availability-stats.test.tsx:33-36`
- Modify: `web/src/features/settings/components/settings-view.tsx:33`
- Modify: `web/src/lib/no-raw-palette.test.ts` (`ALLOWLIST`)

**Interfaces:**
- Consumes: tokens from Task 1.
- Produces: no new exports.

- [ ] **Step 1: Branch**

```bash
git checkout master && git pull && git checkout -b feat/may-coffee-rebrand-manage
```

- [ ] **Step 2: Shrink the allowlist and watch the guard fail**

Delete `"features/manage/"`, `"features/settings/"` and `"features/store-features/"` from `ALLOWLIST`.
Run: `bun test src/lib/no-raw-palette.test.ts`
Expected: FAIL listing about 225 hits.

- [ ] **Step 3: Update the tests that pin raw classes**

- `availability-item-card.test.tsx:46`: `expect(html).toContain("border-rose-300");` → `expect(html).toContain("border-destructive/40");`
- `availability-stats.test.tsx:33`: `expect(two).toContain("bg-rose-600");` → `expect(two).toContain("bg-destructive");`
- `availability-stats.test.tsx:36`: `expect(zero).toContain("bg-emerald-600/80");` → `expect(zero).toContain("bg-success/80");`
- Rename the test title on line 30 from `"shows the unavailable count in rose, and zero in emerald"` to `"shows the unavailable count as destructive, and zero as success"`.

Run: `bun test src/features/manage`
Expected: FAIL on those three assertions.

- [ ] **Step 4: Sweep the classes**

Apply the Class mapping. Role guidance:
- Availability: available / "Còn hàng": **Success**; unavailable / "Tạm hết": **Destructive** (the card that used `border-rose-300` becomes `border-destructive/40`, pinned by Step 3; the counter badge `bg-rose-600` becomes `bg-destructive text-destructive-foreground`, zero-count `bg-emerald-600/80` becomes `bg-success/80 text-success-foreground`).
- "Khôi phục tất cả Còn hàng" and other main actions: **Brand**.
- Manage tab bar active tab: **Inverse** if it was `bg-slate-900`, **Brand** if it was emerald.
- Store feature toggles: on **Brand**, the "feature off" warning **Warning**.
- `settings-view.tsx:33` page title: `text-xl font-bold text-foreground` → `font-display text-3xl font-semibold text-foreground`.

- [ ] **Step 5: Run the tests to verify they pass**

Run: `bun test src/lib/no-raw-palette.test.ts src/features/manage src/features/settings src/features/store-features`
Expected: PASS.

- [ ] **Step 6: Run the verification trio**

Run: `bun test && bun run lint && bun run build`
Expected: all pass.

- [ ] **Step 7: Visual check in both themes**

Using the `run` skill, screenshot in light and dark: availability board with some items off, restore dialog, settings (including the theme toggle itself and the build id), store features section with a feature turned off.

- [ ] **Step 8: Commit**

```bash
git add web/src
git commit -m "feat(rebrand): The MAY Coffee palette on manage, settings and store features"
```

---

### Task 10: Inventory and staff, remove the allowlist (PR 6, part 2)

**Files:**
- Modify: every file the guard lists under `web/src/features/inventory/` and `web/src/features/staff/`
- Modify: `web/src/lib/no-raw-palette.test.ts` (delete `ALLOWLIST` and its test)
- Modify: any directory Task 3 Step 2 added to the allowlist and assigned to Task 10

**Interfaces:**
- Consumes: tokens from Task 1.
- Produces: the final guard, with no allowlist.

- [ ] **Step 1: Shrink the allowlist and watch the guard fail**

On the same branch as Task 9 (`feat/may-coffee-rebrand-manage`), delete `"features/inventory/"`, `"features/staff/"` and any remaining entry from `ALLOWLIST`.
Run: `bun test src/lib/no-raw-palette.test.ts`
Expected: FAIL listing about 295 hits.

- [ ] **Step 2: Sweep the classes**

Apply the Class mapping. Role guidance:
- Inventory costing and gross-profit: healthy margin **Success**, thin margin **Warning**, negative margin or missing recipe **Destructive**; cost and price amounts **foreground** unless they were emerald (then **Success**).
- Gross-profit chart series: use `var(--primary)`, `var(--success)`, `var(--warning)`, `var(--info)` (via `fill-primary`, `stroke-success` etc. or `style={{ fill: "var(--primary)" }}`) instead of raw palette colours.
- Retire / delete ingredient or recipe: **Destructive**.
- Staff table: active staff **Success**, disabled **muted**, the role badges that used indigo **Info**; reset-PIN and toggle-enabled confirmations: **Brand** for confirm, **Destructive** for disable.

- [ ] **Step 3: Remove the allowlist machinery**

In `web/src/lib/no-raw-palette.test.ts`:
- Delete the `ALLOWLIST` constant and its doc comment.
- Delete the test `"allowlist names only directories that still need migrating"`.
- Replace the first test with:

```ts
  it("are not used anywhere in src", () => {
    expect(all.map((h) => `${h.file}:${h.line} ${h.match}`)).toEqual([]);
  });
```

- [ ] **Step 4: Run the guard to verify it passes**

Run: `bun test src/lib/no-raw-palette.test.ts`
Expected: PASS (1 test).

- [ ] **Step 5: Run the verification trio**

Run: `bun test && bun run lint && bun run build`
Expected: all pass. Update any inventory or staff test that asserted a raw class and list it in the commit body.

- [ ] **Step 6: Visual check in both themes**

Using the `run` skill, screenshot in light and dark: ingredients list and ingredient sheet, recipe sheet with lines, batch recipe section, menu costing table, option costing, gross-profit report and chart, staff table, staff form, reset-PIN modal, toggle-enabled dialog.

- [ ] **Step 7: Final sweep check**

Run: `grep -rnE "emerald|Coffee Workshop|POS Cafe" web/src --include=*.ts --include=*.tsx | grep -v "\.test\."`
Expected: no output.

- [ ] **Step 8: Commit**

```bash
git add web/src
git commit -m "feat(rebrand): The MAY Coffee palette on inventory and staff; guard has no allowlist"
```

Then stop at the PR boundary and ask the user whether to push and open PR 6 (Tasks 9–10).
