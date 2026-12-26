# Report Charts Upgrade & Chart/Table View Toggle Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a URL-synced 2-state `[Biểu đồ | Bảng]` view toggle to `ReportsToolbar` and upgrade all 8 report tabs (4 Business + 4 Inventory) with theme-aware Recharts visualizations wrapped in `shadcn/ui` Chart primitives.

**Architecture:** Install `recharts@3.8.0` and the official `shadcn/ui` `chart.tsx` component (`base-maia` style) plus 5 WCAG-checked `--chart-1..5` theme tokens in `apps/web/src/index.css`. Extend `ReportSearchParams` with `view?: "chart" | "table"` (default `"chart"`) and build 5 reusable chart primitives under `apps/web/src/features/reports/components/charts/` so all 8 report views share formatting, empty states, negative baselines, SSR safety, and responsive behavior with zero backend API changes.

**Tech Stack:** React 19.3, TypeScript, Vite 8, Tailwind CSS v4, TanStack Router, `shadcn/ui` (`base-maia`), `recharts@3.8.0`, `lucide-react`, `bun test`, `oxlint`.

**Spec:** `docs/superpowers/specs/2026-12-26-report-charts-and-view-toggle-design.md`

## Global Constraints

- Scope is strictly frontend (`apps/web`): zero Go server, SQL, or OpenAPI changes.
- Recharts must be imported only under `/manage/reports/*` feature code so Vite keeps it out of the POS, KDS, Shift, and Guest entry chunks.
- Every `--chart-1..5` color must be declared as a 6-digit hex token in both `:root` and `.dark` in `apps/web/src/index.css` and achieve `>= 3.0:1` contrast against `--card`.
- `view` defaults to `"chart"` when omitted or invalid; switching to `"chart"` omits `view` from URL search params (`view: undefined`), while `"table"` sets `view: "table"` while preserving `preset`, `from`, and `to`.
- KPI cards, active-session/shift banners, and inventory/costing warnings stay visible in both `view="chart"` and `view="table"` modes; print and XLSX export always output full data regardless of active `view`.
- Touch targets on toolbar controls stay `h-12 min-h-[48px]`.
- Keep `apps/web/src/features/inventory/components/gross-profit-chart.tsx` and `bar-geometry.ts` intact because `gross-profit-report.tsx` and `gross-profit-components.test.tsx` still import them. Delete `apps/web/src/features/reports/components/bar-chart.tsx` once `OverviewPanel` and `PurchasingPanel` migrate off it.
- All report panel tests run under `bun test` via `react-dom/server` (`renderToStaticMarkup` / `renderToString`); every chart component must render cleanly in SSR without warnings or `NaN`.

---

## File Structure Map

- **Modify:** `apps/web/package.json` — add `recharts` dependency (installed via `shadcn` / `bun`).
- **Create:** `apps/web/src/components/ui/chart.tsx` — official `shadcn/ui` Chart wrapper (`ChartContainer`, `ChartTooltip`, `ChartTooltipContent`, `ChartLegend`, `ChartLegendContent`, `ChartStyle`, `ChartConfig`).
- **Modify:** `apps/web/src/index.css` — add `--chart-1..5` in `:root`, `.dark`, and `@theme inline`.
- **Modify:** `apps/web/src/lib/theme-contrast.test.ts` — enforce `>= 3.0:1` contrast for `--chart-1..5` against `--card`.
- **Modify:** `apps/web/src/features/reports/lib/period.ts` & `period.test.ts` — add `ReportViewMode`, `view` validation, and `resolveReportView`.
- **Modify:** `apps/web/src/features/reports/components/reports-toolbar.tsx` — add `[Biểu đồ | Bảng]` segmented radiogroup toggle.
- **Create:** `apps/web/src/features/reports/components/charts/chart-format.ts` & `chart-format.test.ts` — pure formatting, Top-N rollup, tick interval, and finite guards.
- **Create:** `apps/web/src/features/reports/components/charts/chart-card.tsx` — unified card wrapper with metric switcher slot and empty state.
- **Create:** `apps/web/src/features/reports/components/charts/time-series-chart.tsx` — Bar, Area, Stacked Bar, Diverging Bar, and Composed (Bar/Area + secondary Line) primitive.
- **Create:** `apps/web/src/features/reports/components/charts/donut-share-chart.tsx` — Donut ring with centered KPI + accessible side legend.
- **Create:** `apps/web/src/features/reports/components/charts/horizontal-rank-chart.tsx` — Top-N horizontal bar & diverging horizontal bar primitive.
- **Create:** `apps/web/src/features/reports/components/charts/kds-stage-chart.tsx` — KDS prep stage stacked breakdown bar with P90 indicator.
- **Create:** `apps/web/src/features/reports/components/charts/index.ts` & `charts.test.tsx` — barrel exports & primitive SSR tests.
- **Modify:** `apps/web/src/features/reports/components/overview-view.tsx` & `overview-view.test.tsx`
- **Modify:** `apps/web/src/features/reports/components/products-view.tsx`
- **Modify:** `apps/web/src/features/reports/components/shifts-view.tsx`
- **Modify:** `apps/web/src/features/reports/components/operations-view.tsx`
- **Modify:** `apps/web/src/features/reports/components/reports-views.test.tsx`
- **Modify:** `apps/web/src/features/inventory-reports/components/stock-movement-view.tsx`
- **Modify:** `apps/web/src/features/inventory-reports/components/gross-profit-report-view.tsx`
- **Modify:** `apps/web/src/features/inventory-reports/components/purchasing-view.tsx`
- **Modify:** `apps/web/src/features/inventory-reports/components/shrinkage-view.tsx`
- **Modify:** `apps/web/src/features/inventory-reports/components/inventory-reports-views.test.tsx`
- **Delete:** `apps/web/src/features/reports/components/bar-chart.tsx`

---

### Task 1: Install Recharts + `shadcn/ui` Chart + Theme Chart Tokens

**Files:**
- Modify: `apps/web/src/lib/theme-contrast.test.ts`
- Modify: `apps/web/src/index.css`
- Create: `apps/web/src/components/ui/chart.tsx`
- Modify: `apps/web/package.json` (and root `bun.lock`)

**Interfaces:**
- Consumes: `apps/web/components.json` (`base-maia`), `apps/web/src/lib/utils.ts` (`cn`).
- Produces:
  - CSS variables `--chart-1`, `--chart-2`, `--chart-3`, `--chart-4`, `--chart-5` in `:root` and `.dark`, mapped to `--color-chart-1..5` in `@theme inline`.
  - Exports from `@/components/ui/chart`: `ChartContainer`, `ChartTooltip`, `ChartTooltipContent`, `ChartLegend`, `ChartLegendContent`, `ChartStyle`, `type ChartConfig`.

- [ ] **Step 1: Add failing chart contrast tests to `apps/web/src/lib/theme-contrast.test.ts`**

Edit `apps/web/src/lib/theme-contrast.test.ts` to add `CHART_TOKENS` checks inside `describe.each([":root", ".dark"])`:

```ts
const CHART_TOKENS = ["chart-1", "chart-2", "chart-3", "chart-4", "chart-5"] as const;
```

Add `...CHART_TOKENS` to `REQUIRED` and add a new test inside `describe.each([":root", ".dark"])`:

```ts
  it.each(CHART_TOKENS)("%s on card reaches 3.0:1 for graphics contrast", (token) => {
    expect(t[token]).toBeDefined();
    expect(t.card).toBeDefined();
    expect(contrast(t[token], t.card)).toBeGreaterThanOrEqual(3.0);
  });
```

- [ ] **Step 2: Run contrast test to verify it fails**

Run (from `apps/web`): `bun test src/lib/theme-contrast.test.ts`
Expected: FAIL because `--chart-1..5` are missing from `:root` and `.dark`.

- [ ] **Step 3: Add `--chart-1..5` tokens to `apps/web/src/index.css`**

In `@theme inline` (right after `--color-sidebar-ring: var(--sidebar-ring);`):
```css
  --color-chart-1: var(--chart-1);
  --color-chart-2: var(--chart-2);
  --color-chart-3: var(--chart-3);
  --color-chart-4: var(--chart-4);
  --color-chart-5: var(--chart-5);
```

In `:root` (right after `--sidebar-ring: #8c4f24;`):
```css
  --chart-1: #6b3a1e;
  --chart-2: #2a7348;
  --chart-3: #376785;
  --chart-4: #b87619;
  --chart-5: #b42318;
```

In `.dark` (right after `--sidebar-ring: #d9a66b;`):
```css
  --chart-1: #d9a66b;
  --chart-2: #6fbf8a;
  --chart-3: #79b4d9;
  --chart-4: #f2c14e;
  --chart-5: #f07167;
```

- [ ] **Step 4: Re-run contrast test to verify it passes**

Run (from `apps/web`): `bun test src/lib/theme-contrast.test.ts`
Expected: PASS (all light & dark pairs pass; `--chart-1..5` >= 3.0:1).

- [ ] **Step 5: Install `shadcn/ui` Chart component & `recharts`**

Preview first:
Run (from `apps/web`): `bunx --bun shadcn@latest add chart --dry-run`
Then install (making sure `index.css` custom tokens are not overwritten):
Run (from `apps/web`): `bunx --bun shadcn@latest add chart --yes`

Verify `apps/web/src/components/ui/chart.tsx`:
- Confirm `cn` is imported cleanly from `@/lib/utils` (replace `import { cn } from "cn"` with `import { cn } from "@/lib/utils"` if generated with `"cn"` so it matches the rest of `apps/web/src/components/ui/*`).
- Confirm `ChartContainer` forwards `initialDimension = { width: 320, height: 200 }` to `RechartsPrimitive.ResponsiveContainer`.
- Check `git diff apps/web/src/index.css` to ensure the shadcn CLI did not clobber our `--chart-1..5` values.

- [ ] **Step 6: Verify tests & typecheck pass**

Run (from `apps/web`): `bun test src/lib/theme-contrast.test.ts` and `bun run lint`
Expected: PASS with 0 errors.

- [ ] **Step 7: Commit**

```bash
git add apps/web/package.json bun.lock apps/web/src/index.css apps/web/src/lib/theme-contrast.test.ts apps/web/src/components/ui/chart.tsx
git commit -m "feat(reports): install shadcn chart with Recharts and add theme chart tokens"
```

---

### Task 2: URL View Mode (`view?: "chart" | "table"`) & `ReportsToolbar` Segmented Toggle

**Files:**
- Modify: `apps/web/src/features/reports/lib/period.ts`
- Modify: `apps/web/src/features/reports/lib/period.test.ts`
- Modify: `apps/web/src/features/reports/components/reports-toolbar.tsx`
- Modify: `apps/web/src/features/reports/components/reports-views.test.tsx`

**Interfaces:**
- Consumes: `ReportSearchParams`, `validateReportSearch`, `ReportsToolbarProps`.
- Produces:
  - `export type ReportViewMode = "chart" | "table";` in `period.ts`
  - `ReportSearchParams.view?: ReportViewMode;`
  - `export function resolveReportView(search: ReportSearchParams): ReportViewMode;` in `period.ts`
  - `ReportsToolbar` renders `role="radiogroup"` (`aria-label="Chế độ hiển thị báo cáo"`) with two `role="radio"` buttons (`Biểu đồ` and `Bảng`) driven by `resolveReportView(search)` and updating via `onSearchChange({ ...search, view: next === "chart" ? undefined : "table" })`.

- [ ] **Step 1: Write failing tests in `period.test.ts` and `reports-views.test.tsx`**

In `apps/web/src/features/reports/lib/period.test.ts`, import `resolveReportView` and add:

```ts
describe("report view mode search params", () => {
  it("validates chart and table view values and strips unknown ones", () => {
    expect(validateReportSearch({ preset: "7d", view: "table" })).toEqual({
      preset: "7d",
      view: "table",
    });
    expect(validateReportSearch({ preset: "7d", view: "chart" })).toEqual({
      preset: "7d",
      view: "chart",
    });
    expect(validateReportSearch({ preset: "7d", view: "grid" })).toEqual({
      preset: "7d",
    });
  });

  it("resolves view mode to chart by default and table when requested", () => {
    expect(resolveReportView({})).toBe("chart");
    expect(resolveReportView({ view: "chart" })).toBe("chart");
    expect(resolveReportView({ view: "table" })).toBe("table");
  });
});
```

In `apps/web/src/features/reports/components/reports-views.test.tsx`, import `ReportsToolbar` and add:

```tsx
describe("ReportsToolbar view toggle", () => {
  it("renders chart/table radiogroup defaulting to chart and reflecting table mode", () => {
    const chartHtml = renderToStaticMarkup(
      <ReportsToolbar
        section="overview"
        range={makeRange("7d")}
        search={{ preset: "7d" }}
        onSearchChange={() => {}}
        rangeError={null}
        isFetching={false}
        onRefresh={() => {}}
      />,
    );
    expect(chartHtml).toContain('role="radiogroup"');
    expect(chartHtml).toContain("Biểu đồ");
    expect(chartHtml).toContain("Bảng");
    expect(chartHtml).toMatch(/aria-checked="true"[^>]*>.*Biểu đồ/);

    const tableHtml = renderToStaticMarkup(
      <ReportsToolbar
        section="overview"
        range={makeRange("7d")}
        search={{ preset: "7d", view: "table" }}
        onSearchChange={() => {}}
        rangeError={null}
        isFetching={false}
        onRefresh={() => {}}
      />,
    );
    expect(tableHtml).toMatch(/aria-checked="true"[^>]*>.*Bảng/);
  });
});
```

- [ ] **Step 2: Run tests to verify they fail**

Run (from `apps/web`): `bun test src/features/reports/lib/period.test.ts src/features/reports/components/reports-views.test.tsx`
Expected: FAIL (`resolveReportView` not exported; radiogroup missing from `ReportsToolbar`).

- [ ] **Step 3: Implement `ReportViewMode` & `resolveReportView` in `period.ts`**

In `apps/web/src/features/reports/lib/period.ts`:
```ts
export type ReportViewMode = "chart" | "table";

export interface ReportSearchParams {
  preset?: ReportPreset;
  from?: string;
  to?: string;
  view?: ReportViewMode;
}
```

In `validateReportSearch`:
```ts
  if (search.view === "chart" || search.view === "table") {
    out.view = search.view;
  }
```

Add helper:
```ts
export function resolveReportView(search: ReportSearchParams): ReportViewMode {
  return search.view === "table" ? "table" : "chart";
}
```

- [ ] **Step 4: Add `[Biểu đồ | Bảng]` segmented toggle to `reports-toolbar.tsx` and preserve `view` when changing date presets**

In `apps/web/src/features/reports/components/reports-toolbar.tsx`:
- Import `BarChart3`, `Table2` from `lucide-react`, and `resolveReportView`, `type ReportViewMode` from `../lib/period`.
- Compute `const activeView = resolveReportView(search);` and `const preservedView = search.view === "table" ? ("table" as const) : undefined;`.
- Update `handlePreset`, `commitCustomDates`, `handleDraftFromChange`, and `handleDraftToChange` so every `onSearchChange(...)` call includes `...(preservedView ? { view: preservedView } : {})` (changing dates never resets the user's selected `Bảng` mode!).
- Add `handleViewChange`:
```ts
  const handleViewChange = (next: ReportViewMode) => {
    if (next === activeView) return;
    const { view: _prev, ...rest } = search;
    onSearchChange(next === "table" ? { ...rest, view: "table" } : rest);
  };
```
- Render the segmented toggle as the first item inside `<div className="flex flex-wrap items-center gap-2 shrink-0">` (before `Làm mới`):
```tsx
          <div
            role="radiogroup"
            aria-label="Chế độ hiển thị báo cáo"
            className="inline-flex h-12 min-h-[48px] items-center rounded-xl border border-border bg-muted p-1"
          >
            <button
              type="button"
              role="radio"
              aria-checked={activeView === "chart"}
              onClick={() => handleViewChange("chart")}
              className={cn(
                "inline-flex h-full items-center gap-1.5 rounded-lg px-3 text-xs font-bold transition outline-none focus-visible:ring-2 focus-visible:ring-ring sm:text-sm",
                activeView === "chart"
                  ? "bg-card text-foreground shadow-2xs"
                  : "text-muted-foreground hover:text-foreground",
              )}
            >
              <BarChart3 aria-hidden className="h-4 w-4" />
              <span>Biểu đồ</span>
            </button>
            <button
              type="button"
              role="radio"
              aria-checked={activeView === "table"}
              onClick={() => handleViewChange("table")}
              className={cn(
                "inline-flex h-full items-center gap-1.5 rounded-lg px-3 text-xs font-bold transition outline-none focus-visible:ring-2 focus-visible:ring-ring sm:text-sm",
                activeView === "table"
                  ? "bg-card text-foreground shadow-2xs"
                  : "text-muted-foreground hover:text-foreground",
              )}
            >
              <Table2 aria-hidden className="h-4 w-4" />
              <span>Bảng</span>
            </button>
          </div>
```

- [ ] **Step 5: Run tests to verify they pass**

Run (from `apps/web`): `bun test src/features/reports/lib/period.test.ts src/features/reports/components/reports-views.test.tsx src/features/inventory-reports/components/inventory-reports-views.test.tsx`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add apps/web/src/features/reports/lib/period.ts apps/web/src/features/reports/lib/period.test.ts apps/web/src/features/reports/components/reports-toolbar.tsx apps/web/src/features/reports/components/reports-views.test.tsx
git commit -m "feat(reports): add URL-synced chart/table view toggle to ReportsToolbar"
```

---

### Task 3: Pure Chart Formatting & Data Shaping Helpers (`chart-format.ts`)

**Files:**
- Create: `apps/web/src/features/reports/components/charts/chart-format.ts`
- Create: `apps/web/src/features/reports/components/charts/chart-format.test.ts`

**Interfaces:**
- Consumes: none (pure TypeScript utilities).
- Produces:
  - `safeFinite(value: number | null | undefined, fallback?: number): number`
  - `formatCompactVND(value: number): string`
  - `formatCompactNumber(value: number): string`
  - `xAxisTickInterval(pointCount: number, maxTicks?: number): number`
  - `shouldAnimate(pointCount: number): boolean`
  - `truncateLabel(label: string, maxChars?: number): string`
  - `export interface DonutSliceInput { key: string; label: string; value: number; detail?: string; }`
  - `export interface DonutSlice extends DonutSliceInput { sharePct: number; color: string; }`
  - `rollupTopSlices(slices: readonly DonutSliceInput[], options?: { limit?: number; otherLabel?: string; palette?: readonly string[] }): DonutSlice[]`
  - `CHART_PALETTE: readonly string[]` (`["var(--chart-1)", "var(--chart-2)", "var(--chart-3)", "var(--chart-4)", "var(--chart-5)"]`)

- [ ] **Step 1: Write failing unit tests in `chart-format.test.ts`**

Create `apps/web/src/features/reports/components/charts/chart-format.test.ts`:

```ts
import { describe, expect, it } from "bun:test";
import {
  CHART_PALETTE,
  formatCompactNumber,
  formatCompactVND,
  rollupTopSlices,
  safeFinite,
  shouldAnimate,
  truncateLabel,
  xAxisTickInterval,
} from "./chart-format";

describe("safeFinite", () => {
  it("returns finite numbers and falls back on nullish/NaN/Infinity", () => {
    expect(safeFinite(120)).toBe(120);
    expect(safeFinite(-50)).toBe(-50);
    expect(safeFinite(undefined)).toBe(0);
    expect(safeFinite(null, 5)).toBe(5);
    expect(safeFinite(Number.NaN)).toBe(0);
    expect(safeFinite(Number.POSITIVE_INFINITY)).toBe(0);
  });
});

describe("formatCompactVND", () => {
  it("formats zero, thousands, millions, billions, and negative values compactly", () => {
    expect(formatCompactVND(0)).toBe("0");
    expect(formatCompactVND(850)).toBe("850");
    expect(formatCompactVND(500_000)).toBe("500k");
    expect(formatCompactVND(1_250_000)).toBe("1,3tr");
    expect(formatCompactVND(2_000_000)).toBe("2tr");
    expect(formatCompactVND(1_500_000_000)).toBe("1,5tỷ");
    expect(formatCompactVND(-250_000)).toBe("-250k");
  });
});

describe("formatCompactNumber", () => {
  it("formats small counts verbatim and large counts compactly", () => {
    expect(formatCompactNumber(0)).toBe("0");
    expect(formatCompactNumber(42)).toBe("42");
    expect(formatCompactNumber(1_500)).toBe("1,5k");
  });
});

describe("rollupTopSlices", () => {
  it("ignores non-positive slices, sorts descending, groups tail beyond limit into Khác, and sums to ~100%", () => {
    const result = rollupTopSlices(
      [
        { key: "a", label: "Cà phê", value: 500 },
        { key: "b", label: "Trà", value: 300 },
        { key: "c", label: "Đá xay", value: 100 },
        { key: "d", label: "Bánh", value: 60 },
        { key: "e", label: "Topping", value: 40 },
        { key: "neg", label: "Âm", value: -20 },
        { key: "zero", label: "Không", value: 0 },
      ],
      { limit: 3 },
    );

    expect(result.map((s) => ({ key: s.key, label: s.label, value: s.value }))).toEqual([
      { key: "a", label: "Cà phê", value: 500 },
      { key: "b", label: "Trà", value: 300 },
      { key: "c", label: "Đá xay", value: 100 },
      { key: "__other__", label: "Khác", value: 100 },
    ]);
    expect(result[0]?.sharePct).toBeCloseTo(50, 2);
    expect(result[3]?.sharePct).toBeCloseTo(10, 2);
    expect(result[0]?.color).toBe(CHART_PALETTE[0]);
  });

  it("returns empty array when all values are zero or negative", () => {
    expect(rollupTopSlices([{ key: "a", label: "A", value: 0 }, { key: "b", label: "B", value: -5 }])).toEqual([]);
  });
});

describe("xAxisTickInterval & shouldAnimate & truncateLabel", () => {
  it("calculates Recharts interval (number of ticks skipped between labels)", () => {
    expect(xAxisTickInterval(7, 8)).toBe(0);
    expect(xAxisTickInterval(24, 8)).toBe(2);
    expect(xAxisTickInterval(366, 8)).toBe(45);
  });

  it("disables animation above 90 points", () => {
    expect(shouldAnimate(30)).toBe(true);
    expect(shouldAnimate(90)).toBe(true);
    expect(shouldAnimate(91)).toBe(false);
  });

  it("truncates long labels with ellipsis", () => {
    expect(truncateLabel("Cà phê sữa", 20)).toBe("Cà phê sữa");
    expect(truncateLabel("Trà sữa trân châu đường đen kem cheese", 18)).toBe("Trà sữa trân châu…");
  });
});
```

- [ ] **Step 2: Run test to verify it fails**

Run (from `apps/web`): `bun test src/features/reports/components/charts/chart-format.test.ts`
Expected: FAIL (`chart-format.ts` does not exist).

- [ ] **Step 3: Implement `chart-format.ts`**

Create `apps/web/src/features/reports/components/charts/chart-format.ts`:

```ts
export const CHART_PALETTE = [
  "var(--chart-1)",
  "var(--chart-2)",
  "var(--chart-3)",
  "var(--chart-4)",
  "var(--chart-5)",
] as const;

const compactDecimal = new Intl.NumberFormat("vi-VN", {
  maximumFractionDigits: 1,
  minimumFractionDigits: 0,
});

export function safeFinite(value: number | null | undefined, fallback = 0): number {
  return value != null && Number.isFinite(value) ? value : fallback;
}

export function formatCompactVND(value: number): string {
  const n = safeFinite(value);
  const abs = Math.abs(n);
  const sign = n < 0 ? "-" : "";
  if (abs === 0) return "0";
  if (abs >= 1_000_000_000) return `${sign}${compactDecimal.format(abs / 1_000_000_000)}tỷ`;
  if (abs >= 1_000_000) return `${sign}${compactDecimal.format(abs / 1_000_000)}tr`;
  if (abs >= 1_000) return `${sign}${compactDecimal.format(abs / 1_000)}k`;
  return `${sign}${Math.round(abs)}`;
}

export function formatCompactNumber(value: number): string {
  const n = safeFinite(value);
  const abs = Math.abs(n);
  const sign = n < 0 ? "-" : "";
  if (abs >= 1_000_000) return `${sign}${compactDecimal.format(abs / 1_000_000)}tr`;
  if (abs >= 1_000) return `${sign}${compactDecimal.format(abs / 1_000)}k`;
  return `${sign}${compactDecimal.format(abs)}`;
}

/** Returns Recharts XAxis `interval` (how many ticks to skip between shown ticks). */
export function xAxisTickInterval(pointCount: number, maxTicks = 8): number {
  if (pointCount <= maxTicks) return 0;
  return Math.max(0, Math.ceil(pointCount / maxTicks) - 1);
}

export function shouldAnimate(pointCount: number): boolean {
  return pointCount <= 90;
}

export function truncateLabel(label: string, maxChars = 22): string {
  const trimmed = label.trim();
  if (trimmed.length <= maxChars) return trimmed;
  return `${trimmed.slice(0, Math.max(1, maxChars - 1)).trimEnd()}…`;
}

export interface DonutSliceInput {
  key: string;
  label: string;
  value: number;
  detail?: string;
}

export interface DonutSlice extends DonutSliceInput {
  sharePct: number;
  color: string;
}

export function rollupTopSlices(
  slices: readonly DonutSliceInput[],
  options: {
    limit?: number;
    otherLabel?: string;
    palette?: readonly string[];
  } = {},
): DonutSlice[] {
  const { limit = 5, otherLabel = "Khác", palette = CHART_PALETTE } = options;
  const positive = slices
    .map((s) => ({ ...s, value: safeFinite(s.value) }))
    .filter((s) => s.value > 0)
    .sort((a, b) => b.value - a.value);

  if (positive.length === 0) return [];

  const total = positive.reduce((sum, s) => sum + s.value, 0);
  if (total <= 0) return [];

  const head = positive.slice(0, limit);
  const tail = positive.slice(limit);
  const combined: DonutSliceInput[] =
    tail.length > 1
      ? [
          ...head,
          {
            key: "__other__",
            label: otherLabel,
            value: tail.reduce((sum, s) => sum + s.value, 0),
          },
        ]
      : positive;

  return combined.map((slice, index) => ({
    ...slice,
    sharePct: (slice.value / total) * 100,
    color: palette[index % palette.length] ?? "var(--chart-1)",
  }));
}
```

- [ ] **Step 4: Run test to verify it passes**

Run (from `apps/web`): `bun test src/features/reports/components/charts/chart-format.test.ts`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add apps/web/src/features/reports/components/charts/chart-format.ts apps/web/src/features/reports/components/charts/chart-format.test.ts
git commit -m "feat(reports): add pure chart formatting and rollup helpers"
```

---

### Task 4: Shared Chart Primitives (`ChartCard`, `TimeSeriesChart`, `DonutShareChart`, `HorizontalRankChart`, `KdsStageChart`)

**Files:**
- Create: `apps/web/src/features/reports/components/charts/chart-card.tsx`
- Create: `apps/web/src/features/reports/components/charts/time-series-chart.tsx`
- Create: `apps/web/src/features/reports/components/charts/donut-share-chart.tsx`
- Create: `apps/web/src/features/reports/components/charts/horizontal-rank-chart.tsx`
- Create: `apps/web/src/features/reports/components/charts/kds-stage-chart.tsx`
- Create: `apps/web/src/features/reports/components/charts/index.ts`
- Create: `apps/web/src/features/reports/components/charts/charts.test.tsx`

**Interfaces:**
- Consumes: `@/components/ui/chart` (`ChartContainer`, `ChartTooltip`, `ChartLegend`, `ChartLegendContent`, `type ChartConfig`), `recharts`, `./chart-format`, `@/lib/utils` (`cn`, `formatVND`), `@/features/reports/lib/period` (`formatDurationSeconds`, `formatPercent`).
- Produces (exported from `@/features/reports/components/charts`):
  - `ChartCard` (`title`, `subtitle?`, `action?`, `isEmpty?`, `emptyMessage?`, `footer?`, `children`)
  - `ChartMetricSwitch` (`ariaLabel`, `options: readonly { key: T; label: string }[]`, `value: T`, `onChange: (next: T) => void`)
  - `TimeSeriesChart` (supports `series: readonly TimeSeriesSeries[]` with `kind: "bar" | "area" | "line"`, `stackId?`, `yAxis?: "left" | "right"`, `color`, `negativeColor?`; `data: readonly TimeSeriesDatum[]` where each row has `key`, `label`, `tooltipTitle?`, `tooltipExtras?: readonly { label: string; value: string; tone?: "default" | "positive" | "negative" }[]`, plus numeric series fields; optional `onPointClick?: (datum: TimeSeriesDatum) => void`; `heightClassName?`)
  - `DonutShareChart` (`title`, `subtitle?`, `slices: readonly DonutSliceInput[]`, `centerLabel`, `centerValue`, `formatValue?`, `emptyMessage?`, `limit?`, `palette?`)
  - `HorizontalRankChart` (`title`, `subtitle?`, `action?`, `items: readonly HorizontalRankItem[]`, `valueLabel`, `formatValue?`, `formatAxis?`, `emptyMessage?`, `diverging?`, `invertTone?`, `barColor?`)
  - `KdsStageChart` (`title`, `subtitle?`, `waitSeconds?`, `prepSeconds?`, `handoffSeconds?`, `totalSeconds?`, `p90Seconds?`, `wasteRatePct?`, `totalUnits?`, `fulfilledUnits?`)

- [ ] **Step 1: Write failing SSR tests for all 5 primitives in `charts.test.tsx`**

Create `apps/web/src/features/reports/components/charts/charts.test.tsx`:

```tsx
import { describe, expect, it } from "bun:test";
import { renderToStaticMarkup } from "react-dom/server";
import { formatVND } from "@/lib/utils";
import {
  DonutShareChart,
  HorizontalRankChart,
  KdsStageChart,
  TimeSeriesChart,
} from "./index";

describe("shared chart primitives (SSR)", () => {
  it("renders TimeSeriesChart with data and shows empty message when all values are zero", () => {
    const html = renderToStaticMarkup(
      <TimeSeriesChart
        title="Doanh thu theo ngày"
        subtitle="7 ngày qua"
        data={[
          { key: "2026-12-25", label: "25/12", revenue: 500_000, orders: 10 },
          { key: "2026-12-26", label: "26/12", revenue: -50_000, orders: 2 },
        ]}
        series={[
          { dataKey: "revenue", label: "Doanh thu thuần", kind: "area", color: "var(--chart-1)" },
          { dataKey: "orders", label: "Số đơn", kind: "line", yAxis: "right", color: "var(--chart-3)" },
        ]}
      />,
    );
    expect(html).toContain("Doanh thu theo ngày");
    expect(html).toContain("7 ngày qua");
    expect(html).not.toContain("NaN");

    const emptyHtml = renderToStaticMarkup(
      <TimeSeriesChart
        title="Doanh thu theo ngày"
        emptyMessage="Không có dữ liệu."
        data={[{ key: "1", label: "26/12", revenue: 0 }]}
        series={[{ dataKey: "revenue", label: "Doanh thu", kind: "bar", color: "var(--chart-1)" }]}
      />,
    );
    expect(emptyHtml).toContain("Không có dữ liệu.");
  });

  it("renders DonutShareChart center KPI, side legend, and empty state on zero/negative slices", () => {
    const html = renderToStaticMarkup(
      <DonutShareChart
        title="Phương thức thanh toán"
        centerLabel="Thực thu"
        centerValue={formatVND(1_000_000)}
        slices={[
          { key: "cash", label: "Tiền mặt", value: 600_000 },
          { key: "qr", label: "VietQR", value: 400_000 },
        ]}
      />,
    );
    expect(html).toContain("Phương thức thanh toán");
    expect(html).toContain("Tiền mặt");
    expect(html).toContain("VietQR");
    expect(html).toContain("60%");
    expect(html).toContain("40%");
    expect(html).toContain(formatVND(1_000_000));

    const emptyHtml = renderToStaticMarkup(
      <DonutShareChart
        title="Phương thức thanh toán"
        centerLabel="Thực thu"
        centerValue="0 ₫"
        emptyMessage="Chưa có giao dịch."
        slices={[{ key: "cash", label: "Tiền mặt", value: -100 }]}
      />,
    );
    expect(emptyHtml).toContain("Chưa có giao dịch.");
  });

  it("renders HorizontalRankChart for rankings and diverging values", () => {
    const html = renderToStaticMarkup(
      <HorizontalRankChart
        title="Biến động giá nhập"
        diverging
        invertTone
        valueLabel="Biến động"
        formatValue={(v) => `${v > 0 ? "+" : ""}${v}%`}
        items={[
          { key: "milk", label: "Sữa tươi", value: 12.5 },
          { key: "beans", label: "Hạt cà phê", value: -4.2 },
        ]}
      />,
    );
    expect(html).toContain("Biến động giá nhập");
    expect(html).not.toContain("NaN");
  });

  it("renders KdsStageChart stages and P90 marker, or empty state when no timing data", () => {
    const html = renderToStaticMarkup(
      <KdsStageChart
        title="Cấu trúc thời gian pha chế (KDS)"
        waitSeconds={30}
        prepSeconds={90}
        handoffSeconds={20}
        totalSeconds={140}
        p90Seconds={210}
        wasteRatePct={1.5}
        totalUnits={40}
        fulfilledUnits={38}
      />,
    );
    expect(html).toContain("Chờ bắt đầu");
    expect(html).toContain("Pha chế");
    expect(html).toContain("Chờ giao");
    expect(html).toContain("P90");
    expect(html).toContain("03:30");

    const emptyHtml = renderToStaticMarkup(
      <KdsStageChart title="Cấu trúc thời gian pha chế (KDS)" emptyMessage="Chưa có dữ liệu KDS." />,
    );
    expect(emptyHtml).toContain("Chưa có dữ liệu KDS.");
  });
});
```

- [ ] **Step 2: Run test to verify it fails**

Run (from `apps/web`): `bun test src/features/reports/components/charts/charts.test.tsx`
Expected: FAIL (`./index` does not exist).

- [ ] **Step 3: Create `chart-card.tsx`**

Create `apps/web/src/features/reports/components/charts/chart-card.tsx`:

```tsx
import type { ReactElement, ReactNode } from "react";
import { cn } from "@/lib/utils";

export interface ChartCardProps {
  title: string;
  subtitle?: string;
  action?: ReactNode;
  isEmpty?: boolean;
  emptyMessage?: string;
  footer?: ReactNode;
  className?: string;
  children: ReactNode;
}

export function ChartCard({
  title,
  subtitle,
  action,
  isEmpty = false,
  emptyMessage = "Không có dữ liệu trong khoảng thời gian này.",
  footer,
  className,
  children,
}: ChartCardProps): ReactElement {
  return (
    <section
      className={cn(
        "flex flex-col gap-3 rounded-2xl border border-border bg-card p-4 shadow-2xs",
        className,
      )}
    >
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div className="min-w-0 flex flex-col gap-0.5">
          <h3 className="text-sm font-bold text-foreground">{title}</h3>
          {subtitle && <p className="text-xs text-muted-foreground">{subtitle}</p>}
        </div>
        {action && <div className="shrink-0">{action}</div>}
      </div>

      {isEmpty ? (
        <p className="rounded-xl border border-dashed border-border p-8 text-center text-sm text-muted-foreground">
          {emptyMessage}
        </p>
      ) : (
        children
      )}

      {!isEmpty && footer}
    </section>
  );
}

export interface ChartMetricOption<T extends string> {
  key: T;
  label: string;
}

export interface ChartMetricSwitchProps<T extends string> {
  ariaLabel: string;
  options: readonly ChartMetricOption<T>[];
  value: T;
  onChange: (next: T) => void;
}

export function ChartMetricSwitch<T extends string>({
  ariaLabel,
  options,
  value,
  onChange,
}: ChartMetricSwitchProps<T>): ReactElement {
  return (
    <div
      role="radiogroup"
      aria-label={ariaLabel}
      className="inline-flex items-center rounded-lg border border-border bg-muted p-0.5"
    >
      {options.map((opt) => {
        const active = opt.key === value;
        return (
          <button
            key={opt.key}
            type="button"
            role="radio"
            aria-checked={active}
            onClick={() => onChange(opt.key)}
            className={cn(
              "min-h-[32px] rounded-md px-2.5 text-2xs font-bold transition outline-none focus-visible:ring-2 focus-visible:ring-ring",
              active
                ? "bg-card text-foreground shadow-2xs"
                : "text-muted-foreground hover:text-foreground",
            )}
          >
            {opt.label}
          </button>
        );
      })}
    </div>
  );
}
```

- [ ] **Step 4: Create `time-series-chart.tsx`**

Create `apps/web/src/features/reports/components/charts/time-series-chart.tsx`:

```tsx
import { useId, type ReactElement, type ReactNode } from "react";
import {
  Area,
  Bar,
  CartesianGrid,
  Cell,
  ComposedChart,
  Line,
  ReferenceLine,
  XAxis,
  YAxis,
} from "recharts";
import {
  ChartContainer,
  ChartLegend,
  ChartLegendContent,
  ChartTooltip,
  type ChartConfig,
} from "@/components/ui/chart";
import { cn, formatVND } from "@/lib/utils";
import { ChartCard } from "./chart-card";
import {
  formatCompactNumber,
  formatCompactVND,
  safeFinite,
  shouldAnimate,
  xAxisTickInterval,
} from "./chart-format";

export interface ChartTooltipExtraRow {
  label: string;
  value: string;
  tone?: "default" | "positive" | "negative";
  strong?: boolean;
}

export interface TimeSeriesDatum {
  key: string;
  label: string;
  tooltipTitle?: string;
  tooltipExtras?: readonly ChartTooltipExtraRow[];
  [field: string]: unknown;
}

export interface TimeSeriesSeries {
  dataKey: string;
  label: string;
  kind: "bar" | "area" | "line";
  color: string;
  negativeColor?: string;
  stackId?: string;
  yAxis?: "left" | "right";
  formatValue?: (value: number) => string;
}

export interface TimeSeriesChartProps {
  title: string;
  subtitle?: string;
  action?: ReactNode;
  data: readonly TimeSeriesDatum[];
  series: readonly TimeSeriesSeries[];
  emptyMessage?: string;
  formatLeftAxis?: (value: number) => string;
  formatRightAxis?: (value: number) => string;
  showLegend?: boolean;
  heightClassName?: string;
  onPointClick?: (datum: TimeSeriesDatum) => void;
  footer?: ReactNode;
}

export function TimeSeriesChart({
  title,
  subtitle,
  action,
  data,
  series,
  emptyMessage = "Không có dữ liệu trong khoảng thời gian này.",
  formatLeftAxis = formatCompactVND,
  formatRightAxis = formatCompactNumber,
  showLegend = series.length > 1,
  heightClassName = "h-64",
  onPointClick,
  footer,
}: TimeSeriesChartProps): ReactElement {
  const gradientPrefix = useId().replace(/:/g, "");
  const sanitized = data.map((row) => {
    const next: TimeSeriesDatum = { ...row };
    for (const s of series) {
      next[s.dataKey] = safeFinite(row[s.dataKey] as number | null | undefined);
    }
    return next;
  });

  const hasAnyData =
    sanitized.length > 0 &&
    sanitized.some((row) => series.some((s) => safeFinite(row[s.dataKey] as number) !== 0));

  const hasRightAxis = series.some((s) => s.yAxis === "right");
  const hasNegativeLeft = sanitized.some((row) =>
    series.some((s) => (s.yAxis ?? "left") === "left" && safeFinite(row[s.dataKey] as number) < 0),
  );

  const config: ChartConfig = {};
  for (const s of series) {
    config[s.dataKey] = { label: s.label, color: s.color };
  }

  const animate = shouldAnimate(sanitized.length);
  const tickInterval = xAxisTickInterval(sanitized.length);

  return (
    <ChartCard
      title={title}
      subtitle={subtitle}
      action={action}
      isEmpty={!hasAnyData}
      emptyMessage={emptyMessage}
      footer={footer}
    >
      <ChartContainer
        config={config}
        initialDimension={{ width: 640, height: 256 }}
        className={cn("aspect-auto w-full", heightClassName)}
      >
        <ComposedChart
          data={sanitized}
          margin={{ top: 8, right: hasRightAxis ? 12 : 8, left: 4, bottom: 0 }}
          onClick={(state) => {
            if (!onPointClick) return;
            const idx = typeof state?.activeTooltipIndex === "number" ? state.activeTooltipIndex : -1;
            const datum = idx >= 0 ? sanitized[idx] : undefined;
            if (datum) onPointClick(datum);
          }}
          className={onPointClick ? "cursor-pointer" : undefined}
        >
          <defs>
            {series
              .filter((s) => s.kind === "area")
              .map((s) => (
                <linearGradient
                  key={s.dataKey}
                  id={`${gradientPrefix}-${s.dataKey}`}
                  x1="0"
                  y1="0"
                  x2="0"
                  y2="1"
                >
                  <stop offset="5%" stopColor={s.color} stopOpacity={0.32} />
                  <stop offset="95%" stopColor={s.color} stopOpacity={0.02} />
                </linearGradient>
              ))}
          </defs>

          <CartesianGrid vertical={false} strokeDasharray="3 3" stroke="var(--border)" />
          <XAxis
            dataKey="label"
            tickLine={false}
            axisLine={false}
            tickMargin={8}
            interval={tickInterval}
            tick={{ fontSize: 11, fill: "var(--muted-foreground)" }}
          />
          <YAxis
            yAxisId="left"
            tickLine={false}
            axisLine={false}
            width={56}
            tickFormatter={formatLeftAxis}
            tick={{ fontSize: 11, fill: "var(--muted-foreground)" }}
          />
          {hasRightAxis && (
            <YAxis
              yAxisId="right"
              orientation="right"
              tickLine={false}
              axisLine={false}
              width={40}
              allowDecimals={false}
              tickFormatter={formatRightAxis}
              tick={{ fontSize: 11, fill: "var(--muted-foreground)" }}
            />
          )}

          {hasNegativeLeft && (
            <ReferenceLine yAxisId="left" y={0} stroke="var(--muted-foreground)" strokeOpacity={0.6} />
          )}

          <ChartTooltip
            cursor={{ fill: "var(--muted)", fillOpacity: 0.45 }}
            content={({ active, payload }) => {
              if (!active || !payload?.length) return null;
              const datum = payload[0]?.payload as TimeSeriesDatum | undefined;
              if (!datum) return null;
              return (
                <div className="min-w-48 rounded-xl border border-border bg-card p-2.5 text-xs shadow-lg">
                  <div className="mb-1.5 font-bold text-foreground">
                    {datum.tooltipTitle ?? datum.label}
                  </div>
                  <div className="flex flex-col gap-1">
                    {series.map((s) => {
                      const raw = safeFinite(datum[s.dataKey] as number);
                      const formatter =
                        s.formatValue ?? ((s.yAxis ?? "left") === "left" ? formatVND : (v: number) => String(v));
                      const dotColor = raw < 0 && s.negativeColor ? s.negativeColor : s.color;
                      return (
                        <div key={s.dataKey} className="flex items-center justify-between gap-3">
                          <span className="inline-flex items-center gap-1.5 text-muted-foreground">
                            <span
                              className="size-2 shrink-0 rounded-[2px]"
                              style={{ backgroundColor: dotColor }}
                            />
                            {s.label}
                          </span>
                          <span
                            className={cn(
                              "font-mono font-semibold tabular-nums",
                              raw < 0 ? "text-destructive" : "text-foreground",
                            )}
                          >
                            {formatter(raw)}
                          </span>
                        </div>
                      );
                    })}
                    {datum.tooltipExtras && datum.tooltipExtras.length > 0 && (
                      <div className="mt-1 flex flex-col gap-1 border-t border-border pt-1.5">
                        {datum.tooltipExtras.map((extra) => (
                          <div key={extra.label} className="flex items-center justify-between gap-3">
                            <span className="text-muted-foreground">{extra.label}</span>
                            <span
                              className={cn(
                                "font-mono tabular-nums",
                                extra.tone === "negative"
                                  ? "text-destructive"
                                  : extra.tone === "positive"
                                    ? "text-success"
                                    : "text-foreground",
                                extra.strong && "font-bold",
                              )}
                            >
                              {extra.value}
                            </span>
                          </div>
                        ))}
                      </div>
                    )}
                  </div>
                </div>
              );
            }}
          />

          {showLegend && <ChartLegend content={<ChartLegendContent />} />}

          {series.map((s) => {
            const yAxisId = s.yAxis ?? "left";
            if (s.kind === "area") {
              return (
                <Area
                  key={s.dataKey}
                  type="monotone"
                  yAxisId={yAxisId}
                  dataKey={s.dataKey}
                  name={s.label}
                  stroke={s.color}
                  strokeWidth={2}
                  fill={`url(#${gradientPrefix}-${s.dataKey})`}
                  dot={sanitized.length <= 14 ? { r: 2.5, fill: s.color } : false}
                  activeDot={{ r: 4 }}
                  isAnimationActive={animate}
                />
              );
            }
            if (s.kind === "line") {
              return (
                <Line
                  key={s.dataKey}
                  type="monotone"
                  yAxisId={yAxisId}
                  dataKey={s.dataKey}
                  name={s.label}
                  stroke={s.color}
                  strokeWidth={2}
                  dot={sanitized.length <= 14 ? { r: 2.5, fill: s.color } : false}
                  activeDot={{ r: 4 }}
                  isAnimationActive={animate}
                />
              );
            }
            return (
              <Bar
                key={s.dataKey}
                yAxisId={yAxisId}
                dataKey={s.dataKey}
                name={s.label}
                stackId={s.stackId}
                fill={s.color}
                radius={s.stackId ? [0, 0, 0, 0] : [4, 4, 0, 0]}
                maxBarSize={44}
                isAnimationActive={animate}
              >
                {s.negativeColor &&
                  sanitized.map((row) => {
                    const val = safeFinite(row[s.dataKey] as number);
                    return (
                      <Cell
                        key={row.key}
                        fill={val < 0 ? s.negativeColor : s.color}
                      />
                    );
                  })}
              </Bar>
            );
          })}
        </ComposedChart>
      </ChartContainer>
    </ChartCard>
  );
}
```

- [ ] **Step 5: Create `donut-share-chart.tsx`**

Create `apps/web/src/features/reports/components/charts/donut-share-chart.tsx`:

```tsx
import type { ReactElement } from "react";
import { Cell, Pie, PieChart } from "recharts";
import { ChartContainer, ChartTooltip, type ChartConfig } from "@/components/ui/chart";
import { formatPercent } from "@/features/reports/lib/period";
import { formatVND } from "@/lib/utils";
import { ChartCard } from "./chart-card";
import {
  CHART_PALETTE,
  rollupTopSlices,
  type DonutSliceInput,
} from "./chart-format";

export interface DonutShareChartProps {
  title: string;
  subtitle?: string;
  slices: readonly DonutSliceInput[];
  centerLabel: string;
  centerValue: string;
  formatValue?: (value: number) => string;
  emptyMessage?: string;
  limit?: number;
  palette?: readonly string[];
}

export function DonutShareChart({
  title,
  subtitle,
  slices,
  centerLabel,
  centerValue,
  formatValue = formatVND,
  emptyMessage = "Không có dữ liệu trong khoảng thời gian này.",
  limit = 5,
  palette = CHART_PALETTE,
}: DonutShareChartProps): ReactElement {
  const data = rollupTopSlices(slices, { limit, palette });

  const config: ChartConfig = {};
  for (const slice of data) {
    config[slice.key] = { label: slice.label, color: slice.color };
  }

  return (
    <ChartCard
      title={title}
      subtitle={subtitle}
      isEmpty={data.length === 0}
      emptyMessage={emptyMessage}
    >
      <div className="grid grid-cols-1 items-center gap-4 @xl/manage:grid-cols-[200px_1fr]">
        <div className="relative mx-auto size-48 shrink-0">
          <ChartContainer
            config={config}
            initialDimension={{ width: 192, height: 192 }}
            className="aspect-square size-full"
          >
            <PieChart>
              <ChartTooltip
                content={({ active, payload }) => {
                  if (!active || !payload?.length) return null;
                  const item = payload[0]?.payload as (typeof data)[number] | undefined;
                  if (!item) return null;
                  return (
                    <div className="rounded-xl border border-border bg-card p-2.5 text-xs shadow-lg">
                      <div className="font-bold text-foreground">{item.label}</div>
                      <div className="mt-1 flex items-center justify-between gap-3">
                        <span className="font-mono font-semibold text-foreground tabular-nums">
                          {formatValue(item.value)}
                        </span>
                        <span className="font-mono text-muted-foreground tabular-nums">
                          {formatPercent(item.sharePct)}
                        </span>
                      </div>
                      {item.detail && (
                        <div className="mt-0.5 text-2xs text-muted-foreground">{item.detail}</div>
                      )}
                    </div>
                  );
                }}
              />
              <Pie
                data={data}
                dataKey="value"
                nameKey="label"
                cx="50%"
                cy="50%"
                innerRadius={58}
                outerRadius={84}
                paddingAngle={2}
                strokeWidth={0}
              >
                {data.map((slice) => (
                  <Cell key={slice.key} fill={slice.color} />
                ))}
              </Pie>
            </PieChart>
          </ChartContainer>
          <div className="pointer-events-none absolute inset-0 flex flex-col items-center justify-center px-4 text-center">
            <span className="text-2xs font-semibold text-muted-foreground">{centerLabel}</span>
            <span className="mt-0.5 max-w-full truncate font-mono text-xs font-bold text-foreground tabular-nums">
              {centerValue}
            </span>
          </div>
        </div>

        <ul className="flex min-w-0 flex-col gap-2">
          {data.map((slice) => (
            <li
              key={slice.key}
              className="flex items-center justify-between gap-3 rounded-xl border border-border/60 px-3 py-2 text-xs"
            >
              <div className="flex min-w-0 items-center gap-2">
                <span
                  aria-hidden
                  className="size-2.5 shrink-0 rounded-full"
                  style={{ backgroundColor: slice.color }}
                />
                <div className="min-w-0">
                  <div className="truncate font-semibold text-foreground">{slice.label}</div>
                  {slice.detail && (
                    <div className="truncate text-2xs text-muted-foreground">{slice.detail}</div>
                  )}
                </div>
              </div>
              <div className="shrink-0 text-right font-mono tabular-nums">
                <div className="font-bold text-foreground">{formatValue(slice.value)}</div>
                <div className="text-2xs text-muted-foreground">{formatPercent(slice.sharePct)}</div>
              </div>
            </li>
          ))}
        </ul>
      </div>
    </ChartCard>
  );
}
```

- [ ] **Step 6: Create `horizontal-rank-chart.tsx`**

Create `apps/web/src/features/reports/components/charts/horizontal-rank-chart.tsx`:

```tsx
import type { ReactElement, ReactNode } from "react";
import { Bar, BarChart, CartesianGrid, Cell, ReferenceLine, XAxis, YAxis } from "recharts";
import { ChartContainer, ChartTooltip, type ChartConfig } from "@/components/ui/chart";
import { cn, formatVND } from "@/lib/utils";
import { ChartCard } from "./chart-card";
import {
  formatCompactVND,
  safeFinite,
  truncateLabel,
} from "./chart-format";
import type { ChartTooltipExtraRow } from "./time-series-chart";

export interface HorizontalRankItem {
  key: string;
  label: string;
  value: number;
  tooltipExtras?: readonly ChartTooltipExtraRow[];
}

export interface HorizontalRankChartProps {
  title: string;
  subtitle?: string;
  action?: ReactNode;
  items: readonly HorizontalRankItem[];
  valueLabel: string;
  formatValue?: (value: number) => string;
  formatAxis?: (value: number) => string;
  emptyMessage?: string;
  diverging?: boolean;
  /** When true (e.g. price increases), positive values use destructive (--chart-5) and negative use success (--chart-2). */
  invertTone?: boolean;
  barColor?: string;
}

export function HorizontalRankChart({
  title,
  subtitle,
  action,
  items,
  valueLabel,
  formatValue = formatVND,
  formatAxis = formatCompactVND,
  emptyMessage = "Không có dữ liệu trong khoảng thời gian này.",
  diverging = false,
  invertTone = false,
  barColor = "var(--chart-1)",
}: HorizontalRankChartProps): ReactElement {
  const data = items.map((item) => ({
    ...item,
    shortLabel: truncateLabel(item.label, 22),
    value: safeFinite(item.value),
  }));

  const hasAnyData = data.length > 0 && data.some((d) => d.value !== 0);
  const hasNegative = data.some((d) => d.value < 0);
  const chartHeight = Math.max(200, data.length * 36 + 24);

  const positiveColor = diverging
    ? invertTone
      ? "var(--chart-5)"
      : "var(--chart-2)"
    : barColor;
  const negativeColor = diverging
    ? invertTone
      ? "var(--chart-2)"
      : "var(--chart-5)"
    : "var(--chart-5)";

  const config: ChartConfig = {
    value: { label: valueLabel, color: positiveColor },
  };

  return (
    <ChartCard
      title={title}
      subtitle={subtitle}
      action={action}
      isEmpty={!hasAnyData}
      emptyMessage={emptyMessage}
    >
      <ChartContainer
        config={config}
        initialDimension={{ width: 640, height: chartHeight }}
        className="aspect-auto w-full"
        style={{ height: chartHeight }}
      >
        <BarChart
          data={data}
          layout="vertical"
          margin={{ top: 4, right: 16, left: 4, bottom: 4 }}
        >
          <CartesianGrid horizontal={false} strokeDasharray="3 3" stroke="var(--border)" />
          <XAxis
            type="number"
            tickLine={false}
            axisLine={false}
            tickFormatter={formatAxis}
            tick={{ fontSize: 11, fill: "var(--muted-foreground)" }}
          />
          <YAxis
            type="category"
            dataKey="shortLabel"
            width={136}
            tickLine={false}
            axisLine={false}
            tick={{ fontSize: 11, fill: "var(--foreground)" }}
          />
          {(diverging || hasNegative) && (
            <ReferenceLine x={0} stroke="var(--muted-foreground)" strokeOpacity={0.65} />
          )}
          <ChartTooltip
            cursor={{ fill: "var(--muted)", fillOpacity: 0.45 }}
            content={({ active, payload }) => {
              if (!active || !payload?.length) return null;
              const item = payload[0]?.payload as (typeof data)[number] | undefined;
              if (!item) return null;
              const toneNegative = invertTone ? item.value > 0 : item.value < 0;
              const tonePositive = diverging && (invertTone ? item.value < 0 : item.value > 0);
              return (
                <div className="min-w-44 rounded-xl border border-border bg-card p-2.5 text-xs shadow-lg">
                  <div className="mb-1 font-bold text-foreground">{item.label}</div>
                  <div className="flex items-center justify-between gap-3">
                    <span className="text-muted-foreground">{valueLabel}</span>
                    <span
                      className={cn(
                        "font-mono font-bold tabular-nums",
                        toneNegative
                          ? "text-destructive"
                          : tonePositive
                            ? "text-success"
                            : "text-foreground",
                      )}
                    >
                      {formatValue(item.value)}
                    </span>
                  </div>
                  {item.tooltipExtras && item.tooltipExtras.length > 0 && (
                    <div className="mt-1 flex flex-col gap-1 border-t border-border pt-1.5">
                      {item.tooltipExtras.map((extra) => (
                        <div key={extra.label} className="flex items-center justify-between gap-3">
                          <span className="text-muted-foreground">{extra.label}</span>
                          <span className="font-mono text-foreground tabular-nums">{extra.value}</span>
                        </div>
                      ))}
                    </div>
                  )}
                </div>
              );
            }}
          />
          <Bar dataKey="value" name={valueLabel} radius={[0, 4, 4, 0]} maxBarSize={24}>
            {data.map((item) => (
              <Cell
                key={item.key}
                fill={item.value < 0 ? negativeColor : positiveColor}
              />
            ))}
          </Bar>
        </BarChart>
      </ChartContainer>
    </ChartCard>
  );
}
```

- [ ] **Step 7: Create `kds-stage-chart.tsx` and `index.ts`**

Create `apps/web/src/features/reports/components/charts/kds-stage-chart.tsx`:

```tsx
import type { ReactElement } from "react";
import { formatDurationSeconds, formatPercent } from "@/features/reports/lib/period";
import { ChartCard } from "./chart-card";
import { safeFinite } from "./chart-format";

export interface KdsStageChartProps {
  title: string;
  subtitle?: string;
  waitSeconds?: number | null;
  prepSeconds?: number | null;
  handoffSeconds?: number | null;
  totalSeconds?: number | null;
  p90Seconds?: number | null;
  wasteRatePct?: number | null;
  totalUnits?: number;
  fulfilledUnits?: number;
  emptyMessage?: string;
}

export function KdsStageChart({
  title,
  subtitle,
  waitSeconds,
  prepSeconds,
  handoffSeconds,
  totalSeconds,
  p90Seconds,
  wasteRatePct,
  totalUnits = 0,
  fulfilledUnits = 0,
  emptyMessage = "Chưa có dữ liệu tốc độ pha chế trong kỳ.",
}: KdsStageChartProps): ReactElement {
  const wait = Math.max(0, safeFinite(waitSeconds));
  const prep = Math.max(0, safeFinite(prepSeconds));
  const handoff = Math.max(0, safeFinite(handoffSeconds));
  const stagesSum = wait + prep + handoff;
  const total = Math.max(0, safeFinite(totalSeconds));
  const hasTiming = stagesSum > 0 || total > 0;

  const stages = [
    { key: "wait", label: "Chờ bắt đầu", seconds: wait, color: "var(--chart-4)" },
    { key: "prep", label: "Pha chế", seconds: prep, color: "var(--chart-1)" },
    { key: "handoff", label: "Chờ giao", seconds: handoff, color: "var(--chart-3)" },
  ];
  const barBase = stagesSum > 0 ? stagesSum : 1;

  return (
    <ChartCard
      title={title}
      subtitle={subtitle}
      isEmpty={!hasTiming}
      emptyMessage={emptyMessage}
    >
      <div className="flex flex-col gap-4">
        <div className="flex flex-wrap items-baseline justify-between gap-2">
          <div>
            <div className="text-2xs font-semibold text-muted-foreground">Tổng thời gian ra món TB</div>
            <div className="font-mono text-2xl font-bold text-foreground tabular-nums">
              {formatDurationSeconds(totalSeconds)}
            </div>
          </div>
          <div className="flex flex-wrap items-center gap-3 text-xs">
            <div className="rounded-xl border border-border/70 bg-muted/40 px-3 py-1.5">
              <span className="text-muted-foreground">P90: </span>
              <span className="font-mono font-bold text-foreground tabular-nums">
                {formatDurationSeconds(p90Seconds)}
              </span>
            </div>
            <div className="rounded-xl border border-border/70 bg-muted/40 px-3 py-1.5">
              <span className="text-muted-foreground">Tỷ lệ hỏng: </span>
              <span className="font-mono font-bold text-foreground tabular-nums">
                {formatPercent(wasteRatePct)}
              </span>
            </div>
          </div>
        </div>

        <div
          aria-label="Phân rã thời gian pha chế theo chặng"
          className="flex h-8 w-full overflow-hidden rounded-xl bg-muted"
        >
          {stages.map((stage) => {
            const pct = (stage.seconds / barBase) * 100;
            if (pct <= 0) return null;
            return (
              <div
                key={stage.key}
                title={`${stage.label}: ${formatDurationSeconds(stage.seconds)}`}
                style={{ width: `${pct}%`, backgroundColor: stage.color }}
                className="h-full transition-all"
              />
            );
          })}
        </div>

        <div className="grid grid-cols-3 gap-2">
          {stages.map((stage) => (
            <div
              key={stage.key}
              className="rounded-xl border border-border/70 bg-muted/25 px-3 py-2 text-xs"
            >
              <div className="flex items-center gap-1.5 text-2xs font-semibold text-muted-foreground">
                <span
                  aria-hidden
                  className="size-2 shrink-0 rounded-full"
                  style={{ backgroundColor: stage.color }}
                />
                <span>{stage.label}</span>
              </div>
              <div className="mt-1 font-mono text-sm font-bold text-foreground tabular-nums">
                {formatDurationSeconds(stage.seconds)}
              </div>
            </div>
          ))}
        </div>

        <p className="text-2xs text-muted-foreground">
          Hoàn thành <span className="font-mono font-semibold text-foreground">{fulfilledUnits}</span> /{" "}
          <span className="font-mono font-semibold text-foreground">{totalUnits}</span> ly trong kỳ.
        </p>
      </div>
    </ChartCard>
  );
}
```

Create `apps/web/src/features/reports/components/charts/index.ts`:

```ts
export { ChartCard, ChartMetricSwitch, type ChartCardProps, type ChartMetricOption } from "./chart-card";
export {
  CHART_PALETTE,
  formatCompactNumber,
  formatCompactVND,
  rollupTopSlices,
  safeFinite,
  shouldAnimate,
  truncateLabel,
  xAxisTickInterval,
  type DonutSlice,
  type DonutSliceInput,
} from "./chart-format";
export { DonutShareChart, type DonutShareChartProps } from "./donut-share-chart";
export {
  HorizontalRankChart,
  type HorizontalRankChartProps,
  type HorizontalRankItem,
} from "./horizontal-rank-chart";
export { KdsStageChart, type KdsStageChartProps } from "./kds-stage-chart";
export {
  TimeSeriesChart,
  type ChartTooltipExtraRow,
  type TimeSeriesChartProps,
  type TimeSeriesDatum,
  type TimeSeriesSeries,
} from "./time-series-chart";
```

- [ ] **Step 8: Run chart primitive tests to verify they pass**

Run (from `apps/web`): `bun test src/features/reports/components/charts/`
Expected: PASS.

- [ ] **Step 9: Commit**

```bash
git add apps/web/src/features/reports/components/charts/
git commit -m "feat(reports): add reusable Recharts report chart primitives"
```

---

### Task 5: Overview & Products Views (`overview-view.tsx`, `products-view.tsx`)

**Files:**
- Modify: `apps/web/src/features/reports/components/overview-view.tsx`
- Modify: `apps/web/src/features/reports/components/products-view.tsx`
- Modify: `apps/web/src/features/reports/components/overview-view.test.tsx`
- Modify: `apps/web/src/features/reports/components/reports-views.test.tsx`

**Interfaces:**
- Consumes: `resolveReportView`, `type ReportViewMode` from `../lib/period`; `TimeSeriesChart`, `DonutShareChart`, `HorizontalRankChart`, `ChartMetricSwitch`, `formatCompactNumber` from `./charts`.
- Produces:
  - `OverviewPanelProps.view?: ReportViewMode` (default `"chart"`).
  - `ProductsPanelProps.view?: ReportViewMode` (default `"chart"`).
  - `OverviewView` and `ProductsView` pass `view={resolveReportView(search)}` to their panels.

- [ ] **Step 1: Update `overview-view.test.tsx` and `reports-views.test.tsx` with tests for both `view="chart"` and `view="table"`**

In `apps/web/src/features/reports/components/overview-view.test.tsx`:
- Keep the existing deductions & subtitle assertions on `view="chart"` (default).
- Pass `view="table"` in the second test (`splits Comp and Hoàn tiền into separate daily breakdown columns and footer totals`) and also assert `Chi tiết theo giờ` is rendered in `view="table"` while `DailyBreakdownTable` is hidden in `view="chart"`.

In `apps/web/src/features/reports/components/reports-views.test.tsx`:
- Update `OverviewPanel` test to verify:
  - Default (`view="chart"`): renders `Doanh thu & số đơn theo giờ` (single day), `Phương thức thanh toán`, `Hình thức phục vụ`, KPIs, live banner, and no `NaN`.
  - `view="table"`: renders `Chi tiết theo ngày` and `Chi tiết theo giờ` tables.
- Update `ProductsPanel` tests to verify:
  - Default (`view="chart"`): renders `Tỷ trọng doanh thu theo nhóm món`, `Top 10 món bán chạy`, `Top 10 Topping & Tùy chọn` plus KPIs.
  - `view="table"`: renders `Xếp hạng món bán`, expanded size rows (`Cỡ M`, `Cỡ L`), zero-mover badge (`Chưa bán`), and `Topping & Tùy chọn đã bán` table.

- [ ] **Step 2: Run tests to verify they fail**

Run (from `apps/web`): `bun test src/features/reports/components/overview-view.test.tsx src/features/reports/components/reports-views.test.tsx`
Expected: FAIL (panels do not yet support `view` or new chart sections).

- [ ] **Step 3: Refactor `overview-view.tsx` to use Recharts primitives and support `view="chart" | "table"`**

In `apps/web/src/features/reports/components/overview-view.tsx`:
- Remove `import { ReportBarChart, type ReportBarPoint } from "./bar-chart";`.
- Import `DonutShareChart`, `TimeSeriesChart`, `type TimeSeriesDatum` from `./charts` and `resolveReportView`, `type ReportViewMode` from `../lib/period`.
- Build `dailySeriesData: TimeSeriesDatum[]` (`key`, `label: dayLabel(key)`, `tooltipTitle: formatFullDateKey(key)`, `netRevenue`, `salesCount`, `tooltipExtras` with Số món, Tiền mặt ròng, VietQR ròng) and `hourlySeriesData: TimeSeriesDatum[]` (24 hours `00h`..`23h` with `netRevenue`, `salesCount`, `tooltipExtras` with Số món).
- Add `HourlyBreakdownTable({ hours })` (24-row table: Giờ, Số đơn, Số món, Doanh thu thuần, with footer totals) for `view="table"`.
- In `OverviewPanel({ range, report, isFetching = false, view = "chart" })`:
  - Always render the `liveActive` banner and 6 `KpiCard`s.
  - When `view === "chart"`:
    - If `isSingleDay`: render `TimeSeriesChart` titled `"Doanh thu & số đơn theo giờ"` (Bar `netRevenue` in `var(--chart-1)` with `negativeColor="var(--chart-5)"` + Line `salesCount` on right Y-axis in `var(--chart-3)`).
    - Else: render `TimeSeriesChart` titled `"Doanh thu theo ngày"` with subtitle `"Doanh thu thuần (doanh thu gộp sau comp)."` (Area `netRevenue` in `var(--chart-1)` + Line `salesCount` on right Y-axis in `var(--chart-3)`) AND `TimeSeriesChart` titled `"Khung giờ cao điểm"` (Bar `netRevenue` in `var(--chart-2)` with `negativeColor="var(--chart-5)"`).
    - Below: 2-column grid (`grid-cols-1 gap-4 @3xl/manage:grid-cols-2`) with:
      - `DonutShareChart` `"Phương thức thanh toán"` (`centerLabel="Thực thu ròng"`, `centerValue={formatVND(totals.total_net_collected_vnd ?? 0)}`, slices from `paymentMethods` using `net_collected_vnd`).
      - `DonutShareChart` `"Hình thức phục vụ"` (`centerLabel="Đơn hoàn thành"`, `centerValue={String(totals.completed_sales_count ?? 0)}`, slices from `serviceModes` using `net_revenue_vnd` and `detail: "${sm.sales_count ?? 0} đơn · ${sm.units_sold ?? 0} món"`).
  - When `view === "table"`:
    - Render `<div className="grid grid-cols-1 gap-4 @3xl/manage:grid-cols-2"><PaymentMethodsCard rows={paymentMethods} /><ServiceModesCard rows={serviceModes} /></div>`, `<DailyBreakdownTable days={days} />`, and `<HourlyBreakdownTable hours={hours} />`.
- In `OverviewView`: pass `view={resolveReportView(search)}` to `<OverviewPanel />`.

- [ ] **Step 4: Refactor `products-view.tsx` to use Recharts primitives and support `view="chart" | "table"`**

In `apps/web/src/features/reports/components/products-view.tsx`:
- Import `ChartMetricSwitch`, `DonutShareChart`, `HorizontalRankChart`, `formatCompactNumber` from `./charts`, and `resolveReportView`, `type ReportViewMode` from `../lib/period`.
- Add `view?: ReportViewMode` (default `"chart"`) to `ProductsPanelProps`.
- Add local state `const [rankMetric, setRankMetric] = useState<"revenue" | "units">("revenue");` for the Top 10 Items chart switcher.
- Always render the 3 summary KPI cards.
- When `view === "chart"`:
  - 2-column row (`grid-cols-1 gap-4 @4xl/manage:grid-cols-2`):
    - `DonutShareChart` `"Tỷ trọng doanh thu theo nhóm món"` (`centerLabel="Doanh thu thuần"`, `centerValue={formatVND(report.total_net_revenue_vnd ?? 0)}`, slices from `categories`, `limit={5}`).
    - `HorizontalRankChart` `"Top 10 món bán chạy"` with `action={<ChartMetricSwitch ariaLabel="Chỉ số xếp hạng món" options={[{ key: "revenue", label: "Doanh thu" }, { key: "units", label: "Số lượng" }]} value={rankMetric} onChange={setRankMetric} />}`, top 10 sold items sorted by selected metric.
  - Full-width below: `HorizontalRankChart` `"Top 10 Topping & Tùy chọn"` (top 10 modifiers by `selection_count`, `formatValue={(v) => "${v} lượt"}`, `formatAxis={formatCompactNumber}`, `barColor="var(--chart-3)"`, tooltip extra showing `Tổng phụ thu`).
- When `view === "table"`:
  - Render `<CategoriesSummary rows={categories} />`, the existing searchable/filterable/sortable/expandable `"Xếp hạng món bán"` section, and `<ModifiersTable rows={modifiers} />`.
- In `ProductsView`: pass `view={resolveReportView(search)}` to `<ProductsPanel />`.

- [ ] **Step 5: Run tests to verify they pass**

Run (from `apps/web`): `bun test src/features/reports/components/overview-view.test.tsx src/features/reports/components/reports-views.test.tsx`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add apps/web/src/features/reports/components/overview-view.tsx apps/web/src/features/reports/components/products-view.tsx apps/web/src/features/reports/components/overview-view.test.tsx apps/web/src/features/reports/components/reports-views.test.tsx
git commit -m "feat(reports): upgrade Overview and Products tabs with Recharts and view toggle"
```

---

### Task 6: Shifts & Operations Views (`shifts-view.tsx`, `operations-view.tsx`)

**Files:**
- Modify: `apps/web/src/features/reports/components/shifts-view.tsx`
- Modify: `apps/web/src/features/reports/components/operations-view.tsx`
- Modify: `apps/web/src/features/reports/components/reports-views.test.tsx`

**Interfaces:**
- Consumes: `resolveReportView`, `type ReportViewMode` from `../lib/period`; `TimeSeriesChart`, `DonutShareChart`, `HorizontalRankChart`, `KdsStageChart`, `ChartMetricSwitch`, `formatCompactNumber`, `safeFinite` from `./charts`.
- Produces:
  - `ShiftsPanelProps.view?: ReportViewMode` (default `"chart"`).
  - `OperationsPanelProps.view?: ReportViewMode` (default `"chart"`).
  - `ShiftsView` and `OperationsView` pass `view={resolveReportView(search)}` to their panels.

- [ ] **Step 1: Update `reports-views.test.tsx` to cover `ShiftsPanel` and `OperationsPanel` in both `view="chart"` and `view="table"`**

In `apps/web/src/features/reports/components/reports-views.test.tsx`:
- For `ShiftsPanel`:
  - `view="chart"` (default): renders active shift banner, 6 KPI cards, `"Thực thu theo từng ca"`, and `"Chênh lệch đối soát theo ca"`.
  - `view="table"`: renders `"Danh sách ca đã đóng"` table with existing shift rows and discrepancy badges.
- For `OperationsPanel`:
  - `view="chart"` (default): renders 6 loss KPI cards, `"Cơ cấu giá trị thất thoát theo loại"`, `"Top lý do thất thoát"`, `"Cấu trúc thời gian pha chế (KDS)"`, and `"Hiệu suất nhân viên"`.
  - `view="table"`: renders `"Thất thoát theo lý do"`, `"Tốc độ pha chế (KDS)"`, `"Hoạt động nhân viên"`, and `"Sự cố gần đây"` (with `/history/audit?session=` link when `canInspectAudit` is true).

- [ ] **Step 2: Run tests to verify they fail**

Run (from `apps/web`): `bun test src/features/reports/components/reports-views.test.tsx`
Expected: FAIL.

- [ ] **Step 3: Refactor `shifts-view.tsx` to add charts and support `view="chart" | "table"`**

In `apps/web/src/features/reports/components/shifts-view.tsx`:
- Import `TimeSeriesChart`, `safeFinite`, `type TimeSeriesDatum` from `./charts`, and `resolveReportView`, `type ReportViewMode` from `../lib/period`.
- Add `view?: ReportViewMode` (default `"chart"`) to `ShiftsPanelProps`.
- Build chronological shift chart rows (capped to the 30 most recent closed shifts; if `shifts.length > 30`, set chart subtitle noting `"Hiển thị 30 ca gần nhất — chuyển sang Bảng để xem toàn bộ ${shifts.length} ca."`):
  - Net cash per shift: `safeFinite(s.cash_payment_vnd) - safeFinite(s.cash_refund_vnd) - safeFinite(s.cash_payment_void_vnd)`.
  - Net VietQR per shift: `safeFinite(s.manual_qr_payment_vnd) - safeFinite(s.manual_qr_refund_vnd) - safeFinite(s.manual_qr_payment_void_vnd)`.
  - Total QR diff per shift: `safeFinite(s.manual_qr_received_difference_vnd) + safeFinite(s.manual_qr_refunded_difference_vnd)`.
  - Short X-axis label: compact date/time from `opened_at` (e.g., `DD/MM HH:mm` via `formatReportTimestamp`), `tooltipTitle` with opener/closer names, and `shiftId: s.shift_id`.
- Always render `showActiveBanner` and the 6 `KpiCard`s.
- When `view === "chart"`:
  - `TimeSeriesChart` `"Thực thu theo từng ca"` (Stacked Bar: Tiền mặt `var(--chart-1)` + VietQR `var(--chart-2)`, `onPointClick` invokes `onSelectShift(String(datum.shiftId))`).
  - `TimeSeriesChart` `"Chênh lệch đối soát theo ca"` (Grouped Diverging Bars: Lệch Tiền mặt `var(--chart-3)` / negative `var(--chart-5)` + Lệch VietQR `var(--chart-4)` / negative `var(--chart-5)`, `onPointClick` invokes `onSelectShift(String(datum.shiftId))`).
- When `view === "table"`:
  - Render the existing `"Danh sách ca đã đóng"` table.
- In `ShiftsView`: pass `view={resolveReportView(search)}` to `<ShiftsPanel />`.

- [ ] **Step 4: Refactor `operations-view.tsx` to add charts and support `view="chart" | "table"`**

In `apps/web/src/features/reports/components/operations-view.tsx`:
- Import `useState` from `react`; `ChartMetricSwitch`, `DonutShareChart`, `HorizontalRankChart`, `KdsStageChart`, `formatCompactNumber` from `./charts`; `resolveReportView`, `type ReportViewMode` from `../lib/period`.
- Add `view?: ReportViewMode` (default `"chart"`) to `OperationsPanelProps`.
- Add local state `const [staffMetric, setStaffMetric] = useState<"collected" | "prepared" | "orders">("collected");`.
- Always render the 6 `LossKpiCard`s.
- When `view === "chart"`:
  - Top 2-column grid (`grid-cols-1 gap-4 @4xl/manage:grid-cols-2`):
    - `DonutShareChart` `"Cơ cấu giá trị thất thoát theo loại"` (subtitle `"Không bao gồm Làm lại (tham khảo)."`, slices for `cancellations`, `wastes`, `comps`, `refunds`, `payment_voids`, `centerLabel="Tổng thất thoát"`, `centerValue={formatVND(totalLossVnd)}`).
    - `HorizontalRankChart` `"Top lý do thất thoát"` (top 10 rows of `byReason` sorted by `amount_vnd`, `barColor="var(--chart-5)"`, tooltip extras showing Loại + Số lượt).
  - Bottom 2-column grid (`grid-cols-1 gap-4 @4xl/manage:grid-cols-2`):
    - `KdsStageChart` `"Cấu trúc thời gian pha chế (KDS)"` fed from `kds`.
    - `HorizontalRankChart` `"Hiệu suất nhân viên"` with `ChartMetricSwitch` (*Tiền thu / Ly pha / Đơn đóng*) fed from `staff`.
- When `view === "table"`:
  - Render `<ByReasonTable />`, `<KdsSummarySection />`, `<StaffActivityTable />`, and `<RecentIncidentsList />`.
- In `OperationsView`: pass `view={resolveReportView(search)}` to `<OperationsPanel />`.

- [ ] **Step 5: Run tests to verify they pass**

Run (from `apps/web`): `bun test src/features/reports/components/reports-views.test.tsx`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add apps/web/src/features/reports/components/shifts-view.tsx apps/web/src/features/reports/components/operations-view.tsx apps/web/src/features/reports/components/reports-views.test.tsx
git commit -m "feat(reports): upgrade Shifts and Operations tabs with Recharts and view toggle"
```

---

### Task 7: Inventory Reports — Stock Movement & Gross Profit (`stock-movement-view.tsx`, `gross-profit-report-view.tsx`)

**Files:**
- Modify: `apps/web/src/features/inventory-reports/components/stock-movement-view.tsx`
- Modify: `apps/web/src/features/inventory-reports/components/gross-profit-report-view.tsx`
- Modify: `apps/web/src/features/inventory-reports/components/inventory-reports-views.test.tsx`

**Interfaces:**
- Consumes: `resolveReportView`, `type ReportViewMode` from `@/features/reports/lib/period`; `ChartMetricSwitch`, `DonutShareChart`, `HorizontalRankChart`, `TimeSeriesChart` from `@/features/reports/components/charts`; `fillDays`, `toFigures`, `toReportItems` from `@/features/inventory/lib/report-range`; `formatPct` from `@/features/inventory/lib/costing`.
- Produces:
  - `StockMovementPanelProps.view?: ReportViewMode` (default `"chart"`).
  - `GrossProfitReportPanelProps.view?: ReportViewMode` (default `"chart"`).
  - Both wired views pass `view={resolveReportView(search)}`.

- [ ] **Step 1: Update `inventory-reports-views.test.tsx` for `StockMovementPanel` and `GrossProfitReportPanel` in both modes**

In `apps/web/src/features/inventory-reports/components/inventory-reports-views.test.tsx`:
- Test `StockMovementPanel` with default `view="chart"` (KPI cards, notices, `"Luân chuyển giá trị kho trong kỳ"`, `"Cơ cấu giá trị tồn cuối kỳ theo loại"`, `"Top 10 nguyên liệu giá trị tồn cuối kỳ cao nhất"`) AND `view="table"` (existing table assertions: `Sữa tươi`, `Chốt kiểm kê`, `Thiếu lịch sử`, filter chips).
- Test `GrossProfitReportPanel` with default `view="chart"` (KPIs, warnings, `"Doanh thu, giá vốn & lãi gộp theo ngày"`, `"Top 10 món theo lãi gộp"`) AND `view="table"` (direct daily table `"Lãi gộp theo ngày"` without `<details>` + `"ReportItemsTable"`).

- [ ] **Step 2: Run tests to verify they fail**

Run (from `apps/web`): `bun test src/features/inventory-reports/components/inventory-reports-views.test.tsx`
Expected: FAIL.

- [ ] **Step 3: Refactor `stock-movement-view.tsx` to add charts and support `view="chart" | "table"`**

In `apps/web/src/features/inventory-reports/components/stock-movement-view.tsx`:
- Import `DonutShareChart`, `HorizontalRankChart`, `TimeSeriesChart` from `@/features/reports/components/charts`, and `resolveReportView`, `type ReportViewMode` from `@/features/reports/lib/period`.
- Add `view?: ReportViewMode` (default `"chart"`) to `StockMovementPanelProps`.
- Always render the 4 `KpiCard`s and the notices block (`VALUATION_DISCLOSURE`, uncosted/reconciliation/disabled warnings).
- When `view === "chart"`:
  - 2-column top grid (`grid-cols-1 gap-4 @4xl/manage:grid-cols-2`):
    - `TimeSeriesChart` `"Luân chuyển giá trị kho trong kỳ"` (4 bars: `Tồn đầu`, `Nhập kho`, `Xuất bán`, `Tồn cuối`, from `totals`).
    - `DonutShareChart` `"Cơ cấu giá trị tồn cuối kỳ theo loại"` (sums positive `closing_value_vnd` of active rows grouped into `"Nguyên liệu thô"` (`RAW`) vs `"Bán thành phẩm"` (`PREPARED`); `centerLabel="Tồn cuối kỳ"`, `centerValue={formatVND(totals.closing_value_vnd ?? 0)}`).
  - Full-width below: `HorizontalRankChart` `"Top 10 nguyên liệu giá trị tồn cuối kỳ cao nhất"` (top 10 rows with positive `closing_value_vnd`, tooltip extra showing Tồn cuối + Đơn giá).
- When `view === "table"`:
  - Render the existing `"Chi tiết nhập – xuất – tồn"` section with search & filter chips.
- In `StockMovementView`: pass `view={resolveReportView(search)}` to `<StockMovementPanel />`.

- [ ] **Step 4: Refactor `gross-profit-report-view.tsx` to add Recharts charts and direct daily table**

In `apps/web/src/features/inventory-reports/components/gross-profit-report-view.tsx`:
- Remove `GrossProfitChart` import (leaving `apps/web/src/features/inventory/components/gross-profit-chart.tsx` intact for legacy `gross-profit-report.tsx`).
- Import `ChartMetricSwitch`, `HorizontalRankChart`, `TimeSeriesChart` from `@/features/reports/components/charts`, `resolveReportView`, `type ReportViewMode` from `@/features/reports/lib/period`, `formatPct` from `@/features/inventory/lib/costing`, and `formatVND` from `@/lib/utils`.
- Add `view?: ReportViewMode` (default `"chart"`) to `GrossProfitReportPanelProps`.
- Add local state `const [itemMode, setItemMode] = useState<"top" | "low">("top");` for Top 10 items chart (*Lãi cao nhất* / *Lãi thấp & lỗ*).
- Always render `<GrossProfitKpis totals={totals} />` and `<ReportWarnings totals={totals} intervals={report.disabled_intervals ?? []} />`.
- When `view === "chart"`:
  - `TimeSeriesChart` `"Doanh thu, giá vốn & lãi gộp theo ngày"` (Bar `revenue` in `var(--chart-1)`, Bar `cost` in `var(--chart-4)`, Line `grossProfit` in `var(--chart-2)` with `negativeColor="var(--chart-5)"`; tooltip extra showing Biên lãi gộp `%`).
  - `HorizontalRankChart` `"Top 10 món theo lãi gộp"` (`diverging`, `action` with `ChartMetricSwitch` *Lãi cao nhất* / *Lãi thấp & lỗ*, tooltip extras showing Doanh thu, Giá vốn, Biên `%`).
- When `view === "table"`:
  - Render a direct `"Lãi gộp theo ngày"` card table (Ngày, Doanh thu, Giá vốn, Lãi gộp, `%` — visible immediately without `<details>`) + `<ReportItemsTable items={items} />`.
- In `GrossProfitReportView`: pass `view={resolveReportView(search)}` to `<GrossProfitReportPanel />`.

- [ ] **Step 5: Run tests to verify they pass**

Run (from `apps/web`): `bun test src/features/inventory-reports/components/inventory-reports-views.test.tsx src/features/inventory/components/gross-profit-components.test.tsx`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add apps/web/src/features/inventory-reports/components/stock-movement-view.tsx apps/web/src/features/inventory-reports/components/gross-profit-report-view.tsx apps/web/src/features/inventory-reports/components/inventory-reports-views.test.tsx
git commit -m "feat(reports): upgrade Stock Movement and Gross Profit tabs with Recharts and view toggle"
```

---

### Task 8: Inventory Reports — Purchasing & Shrinkage (`purchasing-view.tsx`, `shrinkage-view.tsx`) + Remove Obsolete `bar-chart.tsx`

**Files:**
- Modify: `apps/web/src/features/inventory-reports/components/purchasing-view.tsx`
- Modify: `apps/web/src/features/inventory-reports/components/shrinkage-view.tsx`
- Modify: `apps/web/src/features/inventory-reports/components/inventory-reports-views.test.tsx`
- Delete: `apps/web/src/features/reports/components/bar-chart.tsx`

**Interfaces:**
- Consumes: `resolveReportView`, `type ReportViewMode` from `@/features/reports/lib/period`; `DonutShareChart`, `HorizontalRankChart`, `TimeSeriesChart` from `@/features/reports/components/charts`; `formatSignedPercent` from `../lib/format`.
- Produces:
  - `PurchasingPanelProps.view?: ReportViewMode` (default `"chart"`).
  - `ShrinkagePanelProps.view?: ReportViewMode` (default `"chart"`).
  - Both wired views pass `view={resolveReportView(search)}`.

- [ ] **Step 1: Update `inventory-reports-views.test.tsx` for `PurchasingPanel` and `ShrinkagePanel` in both modes**

In `apps/web/src/features/inventory-reports/components/inventory-reports-views.test.tsx`:
- Test `PurchasingPanel` in `view="chart"` (4 KPI cards, `"Chi phí nhập hàng & số phiếu theo ngày"`, `"Tỷ trọng chi phí nhập theo nguyên liệu"`, `"Biến động giá nhập (%)"`) AND `view="table"` (direct `"Chi phí nhập theo ngày"` table + `"Chi phí nhập theo nguyên liệu"` table with price-change badges).
- Test `ShrinkagePanel` in `view="chart"` (5 KPI cards, notices, `"Cơ cấu hao hụt theo nhóm lý do"`, `"Top 10 nguyên liệu hao hụt nhiều nhất"`) AND `view="table"` (existing `"Phân tích theo lý do"`, `"Nguyên liệu hao hụt nhiều nhất"`, `"Nhật ký điều chỉnh gần đây"` tables).

- [ ] **Step 2: Run tests to verify they fail**

Run (from `apps/web`): `bun test src/features/inventory-reports/components/inventory-reports-views.test.tsx`
Expected: FAIL.

- [ ] **Step 3: Refactor `purchasing-view.tsx` to use Recharts primitives and support `view="chart" | "table"`**

In `apps/web/src/features/inventory-reports/components/purchasing-view.tsx`:
- Remove `import { ReportBarChart, type ReportBarPoint } from "@/features/reports/components/bar-chart";`.
- Import `DonutShareChart`, `HorizontalRankChart`, `TimeSeriesChart`, `type TimeSeriesDatum` from `@/features/reports/components/charts`, and `resolveReportView`, `type ReportViewMode` from `@/features/reports/lib/period`.
- Add `view?: ReportViewMode` (default `"chart"`) to `PurchasingPanelProps`.
- Always render the 4 `KpiCard`s and `intervalNotices`.
- When `view === "chart"`:
  - `TimeSeriesChart` `"Chi phí nhập hàng & số phiếu theo ngày"` (Area `spend` in `var(--chart-1)` + Line `receipts` on right Y-axis in `var(--chart-3)`).
  - 2-column row (`grid-cols-1 gap-4 @4xl/manage:grid-cols-2`):
    - `DonutShareChart` `"Tỷ trọng chi phí nhập theo nguyên liệu"` (`centerLabel="Tổng chi nhập"`, `centerValue={formatVND(summary.total_spend_vnd ?? 0)}`, `limit={5}`).
    - `HorizontalRankChart` `"Biến động giá nhập (%)"` (`diverging`, `invertTone`, `valueLabel="Biến động"`, `formatValue={(v) => formatSignedPercent(v)}`, `formatAxis={(v) => "${v > 0 ? '+' : ''}${v}%"}`, items filtered to `price_change_pct != null && Number.isFinite(price_change_pct) && price_change_pct !== 0`, sorted by `Math.abs(price_change_pct)` desc, top 10; `emptyMessage="Chưa có biến động đơn giá trong kỳ này."`).
- When `view === "table"`:
  - Render `"Chi phí nhập theo nguyên liệu"` table + direct `"Chi phí nhập theo ngày"` table (Ngày, Số phiếu nhập, Chi phí nhập).
- In `PurchasingView`: pass `view={resolveReportView(search)}` to `<PurchasingPanel />`.

- [ ] **Step 4: Refactor `shrinkage-view.tsx` to add Recharts charts and support `view="chart" | "table"`**

In `apps/web/src/features/inventory-reports/components/shrinkage-view.tsx`:
- Import `DonutShareChart`, `HorizontalRankChart` from `@/features/reports/components/charts`, and `resolveReportView`, `type ReportViewMode` from `@/features/reports/lib/period`.
- Add `view?: ReportViewMode` (default `"chart"`) to `ShrinkagePanelProps`.
- Always render the 5 `KpiCard`s and notices (`SHRINKAGE_DISCLOSURE`, uncosted, disabled intervals).
- When `view === "chart"`:
  - 2-column grid (`grid-cols-1 gap-4 @4xl/manage:grid-cols-2`):
    - `DonutShareChart` `"Cơ cấu hao hụt theo nhóm lý do"` (`centerLabel="Tổng hao hụt"`, `centerValue={formatVND(totalLoss)}`, slices from `summary`: `Hao hụt pha chế`, `Hư hỏng`, `Hết hạn`, `Kiểm kê / Khác`, using palette `["var(--chart-5)", "var(--chart-4)", "var(--chart-1)", "var(--chart-3)"]`).
    - `HorizontalRankChart` `"Top 10 nguyên liệu hao hụt nhiều nhất"` (top 10 rows of `byIngredient` sorted by `total_loss_value_vnd` desc, `barColor="var(--chart-5)"`).
- When `view === "table"`:
  - Render `<ReasonBreakdownSection />`, `<IngredientRankingSection />`, and `<AdjustmentsLogSection />`.
- In `ShrinkageView`: pass `view={resolveReportView(search)}` to `<ShrinkagePanel />`.

- [ ] **Step 5: Delete obsolete `bar-chart.tsx` and confirm zero remaining references**

Delete `apps/web/src/features/reports/components/bar-chart.tsx` and verify no imports remain across `apps/web/src`.

- [ ] **Step 6: Run tests to verify they pass**

Run (from `apps/web`): `bun test src/features/inventory-reports/ src/features/reports/`
Expected: PASS.

- [ ] **Step 7: Commit**

```bash
git add apps/web/src/features/inventory-reports/components/purchasing-view.tsx apps/web/src/features/inventory-reports/components/shrinkage-view.tsx apps/web/src/features/inventory-reports/components/inventory-reports-views.test.tsx
git rm apps/web/src/features/reports/components/bar-chart.tsx
git commit -m "feat(reports): upgrade Purchasing and Shrinkage tabs and remove legacy bar-chart"
```

---

### Task 9: Full Verification (`bun test`, `bun run lint`, `bun run build`, Bundle Split Check)

**Files:**
- Verify only (fix any issues surfaced by full test/lint/build).

**Interfaces:**
- Consumes: All modified and created files from Tasks 1–8.
- Produces: Green test suite, zero lint warnings/errors, clean TypeScript + Vite production build with Recharts code-split out of main/POS entry chunks.

- [ ] **Step 1: Run full web test suite**

Run (from `apps/web`): `bun test`
Expected: 100% PASS, 0 failures.

- [ ] **Step 2: Run linter**

Run (from `apps/web`): `bun run lint`
Expected: PASS with 0 errors.

- [ ] **Step 3: Run TypeScript + Vite production build and inspect chunk output**

Run (from `apps/web`): `bun run build`
Expected: Clean `tsc -b` + `vite build`, and verify Recharts is emitted in a lazy report/vendor chunk (not pulled into the root entry or POS route chunks).

- [ ] **Step 4: Confirm clean git status and summarize**

Run: `git status --short`
Expected: No untracked temporary files or broken changes.
