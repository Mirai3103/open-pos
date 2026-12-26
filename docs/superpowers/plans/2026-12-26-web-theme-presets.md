# Web POS Theme Presets Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Let staff pick a theme preset per terminal in "Cài đặt", and let developers add one with a CSS file and one list entry.

**Architecture:** Each preset is a CSS file scoped by `data-preset` on `<html>`; `index.css` keeps the Tailwind mapping plus defaults for tokens a shadcn block lacks. The chosen id lives in the existing `pos_preferences` store and is applied before the first render. next-themes keeps owning light/dark through the `.dark` class.

**Tech Stack:** React 19, Tailwind v4, Vite, zustand, next-themes, `bun test`; `culori` (new dev dependency, tests only).

**Spec:** `docs/superpowers/specs/2026-12-26-web-theme-presets-design.md`

## Global Constraints

- Only `apps/web` and `docs/` change (plus `bun.lock`). No server change.
- The MAY is the default and must look exactly as it does today, in light and dark.
- Preset and colour mode are independent; every preset has light and dark.
- Text/background pairs reach WCAG 4.5:1 in every preset and mode.
- QR codes and `--print-*` colours do not change with the preset.
- Touch targets stay at least 48px. UI copy is Vietnamese.
- No raw Tailwind palette classes (`no-raw-palette.test.ts`).
- One commit per task, with no `Co-Authored-By` trailer. Do not push or open a PR.

Run commands from `apps/web`. This worktree has no `node_modules`: run `bun install` first, then `bun run test` for a green baseline.

## Review Focus

1. Stored preset id no longer exists (preset removed): POS opens in The MAY, not unstyled. Task 2.
2. Existing `pos_preferences` saved before this feature: preset defaults, and the saved zoom and sound survive. Task 2.
3. A preset overrides an optional token only in light: its value must not leak unreadably into dark. Task 1, by resolving the full cascade.
4. A pasted `--radius: 0` has no unit, which makes every `calc()` radius invalid: a test tells the author to write `0rem`. Task 1.
5. A CSS file is added but not listed, or the reverse: a test names it. Task 1.

---

### Task 1: Preset files, list and guard tests

**Files:**
- Create: `src/themes/presets.ts`, `src/themes/the-may.css`, `src/themes/indigo.css`, `src/themes/presets.test.ts`
- Modify: `src/index.css`, `src/main.tsx`, `package.json`, `src/lib/theme-contrast.test.ts`

**Interfaces:**
- Produces, from `@/themes/presets`:
  - `THEME_PRESETS`: readonly `{ id: string; label: string; swatch: string }[]`, `as const`
  - `type ThemePresetId = (typeof THEME_PRESETS)[number]["id"]`
  - `DEFAULT_THEME_PRESET: ThemePresetId` = `"the-may"`
  - `resolveThemePreset(id: unknown): ThemePresetId`, returning the default for anything unlisted
  - `applyThemePreset(id: ThemePresetId, root?: { dataset: DOMStringMap }): void`, setting `dataset.preset`; `root` defaults to `document.documentElement`

- [ ] **Step 1: Add the colour library:** `bun add -d culori @types/culori`

- [ ] **Step 2: Write the failing list tests** in `src/themes/presets.test.ts`

```ts
expect(THEME_PRESETS.map((p) => p.id)).toEqual(["the-may", "indigo"]);
expect(resolveThemePreset("indigo")).toBe("indigo");
for (const bad of ["gone", "", null, undefined, 3]) expect(resolveThemePreset(bad)).toBe("the-may");

const root = { dataset: {} as DOMStringMap };
applyThemePreset("indigo", root);
expect(root.dataset.preset).toBe("indigo");

// files and list agree
expect(cssFileIdsInThemesDir.sort()).toEqual(THEME_PRESETS.map((p) => p.id).sort());
// per preset: swatch is its light --primary, and --radius (when set) has a unit
expect(preset.swatch).toBe(lightBlock.primary);
expect(radius).toMatch(/^[\d.]+(rem|px)$/); // message: "write 0rem, not 0"
```

- [ ] **Step 3: Rewrite `theme-contrast.test.ts` to cover every preset and mode**

Keep `PAIRS`, `REQUIRED` and the WCAG reference test. For each `THEME_PRESETS` entry build the token map by merging blocks in cascade order:

- light: `:root` in `index.css`, then `:root[data-preset="<id>"]`
- dark: `:root`, `.dark` in `index.css`, then the preset's `:root[...]`, then `.dark[data-preset="<id>"]`

Expand `var(--x)` recursively, parse with culori, evaluate `color-mix(in oklab, A p%, B)` with culori's `interpolate([B, A], "oklab")(p / 100)`, and clamp to sRGB before `wcagContrast`. Throw on an unparseable or undefined value, naming preset, mode and token. Test titles read `"<id> dark: primary on background reaches 4.5:1"`. Both preset blocks must exist. Add a check that the resolver itself works:

```ts
expect(resolveHex("color-mix(in oklab, #000000 50%, #000000)")).toBe("#000000");
expect(resolveHex("oklch(1 0 0)")).toBe("#ffffff");
```

- [ ] **Step 4: Run** `bun test src/themes src/lib/theme-contrast.test.ts`. Expected: FAIL, `presets` module not found.

- [ ] **Step 5: Create `presets.ts`** with the interface above. Labels and swatches: `The MAY` / `#6b3a1e`; `Indigo` / `oklch(0.457 0.24 277.023)`.

- [ ] **Step 6: Create `the-may.css`** by moving every declaration of today's `:root` and `.dark` blocks, values unchanged, into `:root[data-preset="the-may"]` and `.dark[data-preset="the-may"]`.

- [ ] **Step 7: Replace those two blocks in `index.css`** with the shared defaults

| Token | `:root` | `.dark` |
|---|---|---|
| `--primary-hover` | `color-mix(in oklab, var(--primary) 85%, black)` | `color-mix(in oklab, var(--primary) 85%, white)` |
| `--primary-soft` | `color-mix(in oklab, var(--primary) 12%, var(--background))` | inherited |
| `--brand` | `var(--primary)` | `var(--foreground)` |
| `--scrim` | `#0a0a0a` | inherited |
| `--destructive`, `--success`, `--warning`, `--info` and their `-soft` | today's `:root` values | today's `.dark` values |
| the four status `-foreground` | `#ffffff` | `#0a0a0a` |
| `--radius` | `0.75rem` | inherited |

- [ ] **Step 8: Create `indigo.css`** from the shadcn block below, under the two `[data-preset="indigo"]` selectors. It already contains the contrast fixes: light `muted-foreground` and `destructive` darkened, dark `primary` lightened with a dark `primary-foreground`, and the matching sidebar pair. `--chart-*` is dropped because the POS does not use it.

```css
:root[data-preset="indigo"] {
  --background: oklch(1 0 0);
  --foreground: oklch(0.145 0 0);
  --card: oklch(1 0 0);
  --card-foreground: oklch(0.145 0 0);
  --popover: oklch(1 0 0);
  --popover-foreground: oklch(0.145 0 0);
  --primary: oklch(0.457 0.24 277.023);
  --primary-foreground: oklch(0.962 0.018 272.314);
  --secondary: oklch(0.967 0.001 286.375);
  --secondary-foreground: oklch(0.21 0.006 285.885);
  --muted: oklch(0.97 0 0);
  --muted-foreground: oklch(0.52 0 0);
  --accent: oklch(0.97 0 0);
  --accent-foreground: oklch(0.205 0 0);
  --destructive: oklch(0.52 0.21 27.325);
  --border: oklch(0.922 0 0);
  --input: oklch(0.922 0 0);
  --ring: oklch(0.708 0 0);
  --radius: 0rem;
  --sidebar: oklch(0.985 0 0);
  --sidebar-foreground: oklch(0.145 0 0);
  --sidebar-primary: oklch(0.457 0.24 277.023);
  --sidebar-primary-foreground: oklch(0.962 0.018 272.314);
  --sidebar-accent: oklch(0.97 0 0);
  --sidebar-accent-foreground: oklch(0.205 0 0);
  --sidebar-border: oklch(0.922 0 0);
  --sidebar-ring: oklch(0.708 0 0);
}

.dark[data-preset="indigo"] {
  --background: oklch(0.145 0 0);
  --foreground: oklch(0.985 0 0);
  --card: oklch(0.205 0 0);
  --card-foreground: oklch(0.985 0 0);
  --popover: oklch(0.205 0 0);
  --popover-foreground: oklch(0.985 0 0);
  --primary: oklch(0.7 0.16 277);
  --primary-foreground: oklch(0.145 0 0);
  --secondary: oklch(0.274 0.006 286.033);
  --secondary-foreground: oklch(0.985 0 0);
  --muted: oklch(0.269 0 0);
  --muted-foreground: oklch(0.708 0 0);
  --accent: oklch(0.269 0 0);
  --accent-foreground: oklch(0.985 0 0);
  --destructive: oklch(0.704 0.191 22.216);
  --border: oklch(1 0 0 / 10%);
  --input: oklch(1 0 0 / 15%);
  --ring: oklch(0.556 0 0);
  --sidebar: oklch(0.205 0 0);
  --sidebar-foreground: oklch(0.985 0 0);
  --sidebar-primary: oklch(0.7 0.16 277);
  --sidebar-primary-foreground: oklch(0.145 0 0);
  --sidebar-accent: oklch(0.269 0 0);
  --sidebar-accent-foreground: oklch(0.985 0 0);
  --sidebar-border: oklch(1 0 0 / 10%);
  --sidebar-ring: oklch(0.556 0 0);
}
```

- [ ] **Step 9: Load presets in `main.tsx`** with `import.meta.glob("./themes/*.css", { eager: true })`, so a new file needs no import, and call `applyThemePreset(DEFAULT_THEME_PRESET)` before `createRoot`. Keep the glob out of `presets.ts`, which `bun test` imports.

- [ ] **Step 10: Verify.** `bun run test` passes; `bun run lint` and `bun run build` succeed; `grep -l 'data-preset' dist/assets/*.css` finds a file containing both ids.

- [ ] **Step 11: Commit:** `feat(web): define theme presets as token files`

### Task 2: Remember and apply the choice

**Files:**
- Modify: `src/stores/use-preferences-store.ts`, `src/main.tsx`
- Test: `src/stores/use-preferences-store.test.ts`

**Interfaces:**
- Consumes: `ThemePresetId`, `DEFAULT_THEME_PRESET`, `resolveThemePreset`, `applyThemePreset`
- Produces: `PreferencesState.themePreset: ThemePresetId`, `setThemePreset(preset: ThemePresetId): void`, and exported `mergePreferences(persisted: unknown, current: PreferencesState): PreferencesState`

- [ ] **Step 1: Write the failing tests**

```ts
expect(usePreferencesStore.getInitialState().themePreset).toBe("the-may");
usePreferencesStore.getState().setThemePreset("indigo");
expect(usePreferencesStore.getState().themePreset).toBe("indigo");

const current = usePreferencesStore.getInitialState();
expect(mergePreferences({ zoom: 125, soundEnabled: false }, current)).toMatchObject({ zoom: 125, soundEnabled: false, themePreset: "the-may" });
expect(mergePreferences({ zoom: 125, themePreset: "gone" }, current)).toMatchObject({ zoom: 125, themePreset: "the-may" });
expect(mergePreferences({ themePreset: "indigo" }, current).themePreset).toBe("indigo");
expect(mergePreferences(undefined, current).themePreset).toBe("the-may");
```

- [ ] **Step 2: Run** `bun test src/stores/use-preferences-store.test.ts`. Expected: FAIL.
- [ ] **Step 3: Implement**, passing `mergePreferences` as persist's `merge`. Update the store's doc comment: the preset lives here, light/dark stays with next-themes.
- [ ] **Step 4: Wire `main.tsx`:** apply `usePreferencesStore.getState().themePreset` before `createRoot` (localStorage hydrates synchronously, so there is no flash), then `subscribe` to apply later changes. This replaces the default call from Task 1.
- [ ] **Step 5: Verify** `bun run test` and `bun run build` pass.
- [ ] **Step 6: Commit:** `feat(web): remember the theme preset per terminal`

### Task 3: Choose the preset in Cài đặt

**Files:**
- Modify: `src/features/settings/components/settings-view.tsx`
- Test: `src/features/settings/components/settings-view.test.tsx`

**Interfaces:** Consumes `THEME_PRESETS`, `resolveThemePreset`, `themePreset`, `setThemePreset`.

- [ ] **Step 1: Write the failing test**

```ts
it("offers every theme preset, above the colour mode, to all staff", () => {
  withSession({ state: "authenticated", capabilities: ["sales.operate"] });
  for (const html of [render(false), render(true)]) {
    for (const p of THEME_PRESETS) expect(html).toContain(p.label);
    expect(html.indexOf("Bộ giao diện")).toBeGreaterThan(-1);
    expect(html.indexOf("Bộ giao diện")).toBeLessThan(html.indexOf("Chế độ màu"));
  }
});
```

- [ ] **Step 2: Run** `bun test src/features/settings`. Expected: FAIL.
- [ ] **Step 3: Implement** a `Row` labelled `Bộ giao diện`, first in "Giao diện", reusing `Segmented`. The option icon is an `aria-hidden` 16px round span with `border border-border` and inline `backgroundColor: preset.swatch`. Pass the value through `resolveThemePreset` in `onChange`.
- [ ] **Step 4: Verify** `bun run test` and `bun run lint` pass.
- [ ] **Step 5: Commit:** `feat(web): pick a theme preset in Cài đặt`

### Task 4: Make radius, shadow and font follow the preset

**Files:**
- Modify: `src/index.css`, `src/components/ui/checkbox.tsx`, and the bare-`rounded` sites: `features/kds/components/ticket-card.tsx` (137, 171, 179, 186), `features/manage/components/availability-item-card.tsx` (60), `features/manage/components/manage-sidebar.tsx` (81), `features/pos/components/draft-item-row.tsx` (62), `features/pos/components/menu-grid.tsx` (102), `features/settings/components/local-access-qr-section.tsx` (50, 52, 56), `features/tables/components/table-card.tsx` (131)
- Test: Create `src/lib/theme-shape.test.ts`

**Interfaces:** Produces optional preset tokens `--shadow-ink`, `--shadow-ink-surface`, `--preset-font-sans`, `--preset-font-heading`, `--preset-font-display`, `--preset-font-mono`.

- [ ] **Step 1: Write the failing test.** Scan non-test `.tsx` files under `src` as `no-raw-palette.test.ts` does, and read `index.css`:

```ts
// fixed corners: bare `rounded` / `rounded-t`... and `rounded-[Npx|Nrem]`
const FIXED = /(?<![\w-])rounded(?:-(?:[trblse]|[tb][lr]|[se][se]))?(?=[\s"'`])|\brounded(?:-[a-z]+)*-\[[\d.]+(?:px|rem)\]/g;
expect(hits).toEqual([]);
for (const k of ["xs", "sm", "md", "lg", "xl", "2xl", "3xl", "4xl"]) expect(css).toMatch(new RegExp(`--radius-${k}:[^;]*var\\(--radius\\)`));
for (const k of ["2xs", "xs", "sm", "md", "lg", "xl", "2xl"]) expect(css).toMatch(new RegExp(`--shadow-${k}:[^;]*var\\(--shadow-ink\\)`));
for (const k of ["card", "card-hover", "modal"]) expect(css).toMatch(new RegExp(`--shadow-${k}:[^;]*var\\(--shadow-ink-surface\\)`));
```

Match `FIXED` only inside string literals, so the word in comments or identifiers is not a hit.

- [ ] **Step 2: Run** `bun test src/lib/theme-shape.test.ts`. Expected: FAIL, listing the sites above.
- [ ] **Step 3: Radius.** In `@theme inline` add `--radius-xs: calc(var(--radius) / 3)` (0.25rem in The MAY) and `--radius-4xl: calc(var(--radius) * 8 / 3)` (2rem, so its buttons stay pills). Replace bare `rounded` with `rounded-xs`, and the checkbox's `rounded-[6px]` with `rounded-[calc(var(--radius)/2)]`. The MAY's pixels do not change; `rounded-full` stays.
- [ ] **Step 4: Shadow.** In `@theme inline` redeclare Tailwind's seven default shadows with the geometry from the installed `tailwindcss/theme.css`, replacing each `rgb(0 0 0 / P)` with `color-mix(in srgb, var(--shadow-ink) P%, transparent)`. Do the same for card, card-hover and modal, using `--shadow-ink-surface` for `rgb(43 24 16 / P)`. Defaults in `:root`: `--shadow-ink: #000000`, `--shadow-ink-surface: var(--shadow-ink)`; The MAY sets `--shadow-ink-surface: #2b1810`. A preset gets a flat look with `--shadow-ink: transparent`.
- [ ] **Step 5: Font.** Move the four font stacks to `--preset-font-*` in `:root`, and map `--font-sans: var(--preset-font-sans)` and so on in `@theme inline`.
- [ ] **Step 6: Verify** `bun run test`, `bun run lint` and `bun run build` pass.
- [ ] **Step 7: Commit:** `refactor(web): let radius, shadow and font follow the preset`

### Task 5: Check on screen and document

**Files:**
- Modify: `docs/design-system/pos-cafe/DESIGN.md` (lines 167, 218 and 264-265)
- Modify if a defect is found: the owning file

- [ ] **Step 1: Look at the running app** (`bun run dev`, with the server up) at 1366x768: login, POS with an open dialog, tables, KDS, Quản lý and Cài đặt, for both presets in light and dark. Take screenshots. Confirm:
  - The MAY matches the same screens on `master`.
  - Indigo has square buttons, inputs, badges and dialogs, no brown, and readable status badges.
  - Switching applies at once; a reload keeps the preset with no brown flash.
  - The table QR is black on white in all four combinations.

  If the app cannot be run, report this step as not done.
- [ ] **Step 2: Update `DESIGN.md`:** token values live in `apps/web/src/themes/<id>.css`, shared defaults in `index.css`; the contrast test covers all presets. Add a short "Thêm preset" section: copy a shadcn block into `src/themes/<id>.css`, change the two selectors, write `0rem` instead of `0`, add an entry to `THEME_PRESETS`, run `bun run test`; then list the optional tokens.
- [ ] **Step 3: Commit:** `docs: explain how to add a theme preset`
