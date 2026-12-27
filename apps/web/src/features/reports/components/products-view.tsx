import { Fragment, useMemo, useState, type ReactElement } from "react";
import { useNavigate, useSearch } from "@tanstack/react-router";
import { ChevronDown, ChevronRight, Search } from "lucide-react";
import type {
  ReportsCategorySalesRow,
  ReportsModifierSalesRow,
  ReportsProductSalesRow,
  ReportsProductsReportResponse,
} from "@/api/generated/models";
import { Badge } from "@/components/ui/badge";
import { INPUT_CLASS } from "@/features/catalog/components/form-bits";
import { normalizeVietnamese } from "@/lib/search";
import { cn, formatVND } from "@/lib/utils";
import { reportErrorMessage, useProductsReport } from "../api/use-reports";
import {
  currentDate,
  formatPercent,
  resolveReportRange,
  resolveReportView,
  type ReportSearchParams,
  type ReportViewMode,
} from "../lib/period";
import { useMidnightRollover } from "../lib/use-midnight-rollover";
import {
  ChartMetricSwitch,
  DonutShareChart,
  HorizontalRankChart,
  formatCompactNumber,
  type DonutSliceInput,
  type HorizontalRankItem,
} from "./charts";
import { ReportsToolbar } from "./reports-toolbar";

type ProductSortKey = "revenue_desc" | "revenue_asc" | "units_desc" | "units_asc";

const SORT_OPTIONS: readonly { value: ProductSortKey; label: string }[] = [
  { value: "revenue_desc", label: "Doanh thu cao → thấp" },
  { value: "revenue_asc", label: "Doanh thu thấp → cao (bán chậm)" },
  { value: "units_desc", label: "Số lượng cao → thấp" },
  { value: "units_asc", label: "Số lượng thấp → cao" },
];

const NUM_CELL = "px-4 py-2.5 text-right font-mono tabular-nums text-foreground";

function itemKey(item: ReportsProductSalesRow, index: number): string {
  const composite = `${item.menu_item_id ?? ""}\0${item.category_name ?? ""}\0${item.item_name ?? ""}`;
  return composite === "\0\0" ? `item-${index}` : composite;
}

function compareItems(a: ReportsProductSalesRow, b: ReportsProductSalesRow, sort: ProductSortKey): number {
  const revA = a.net_revenue_vnd ?? 0;
  const revB = b.net_revenue_vnd ?? 0;
  const unitA = a.units_sold ?? 0;
  const unitB = b.units_sold ?? 0;
  const nameCmp = (a.item_name ?? "").localeCompare(b.item_name ?? "", "vi");

  switch (sort) {
    case "revenue_asc":
      return revA - revB || unitA - unitB || nameCmp;
    case "units_desc":
      return unitB - unitA || revB - revA || nameCmp;
    case "units_asc":
      return unitA - unitB || revA - revB || nameCmp;
    case "revenue_desc":
      return revB - revA || unitB - unitA || nameCmp;
  }
}

function CategoriesSummary({ rows }: { rows: readonly ReportsCategorySalesRow[] }): ReactElement {
  return (
    <section className="space-y-3 rounded-2xl border border-border bg-card p-4 shadow-2xs">
      <h3 className="text-sm font-bold text-foreground">Tỷ trọng theo nhóm món</h3>
      {rows.length === 0 ? (
        <p className="rounded-xl border border-dashed border-border p-6 text-center text-sm text-muted-foreground">
          Chưa có dữ liệu nhóm món trong kỳ.
        </p>
      ) : (
        <div className="grid grid-cols-1 gap-3 @3xl/manage:grid-cols-2">
          {rows.map((cat) => {
            const rawShare = cat.share_pct;
            const barWidth =
              rawShare != null && Number.isFinite(rawShare) ? Math.max(0, Math.min(100, rawShare)) : 0;
            const net = cat.net_revenue_vnd ?? 0;
            return (
              <div
                key={cat.category_name ?? "unknown"}
                className="space-y-1.5 rounded-xl border border-border/70 p-3"
              >
                <div className="flex items-center justify-between gap-2">
                  <span className="truncate text-sm font-bold text-foreground">
                    {cat.category_name || "Chưa phân nhóm"}
                  </span>
                  <span
                    className={cn(
                      "shrink-0 font-mono text-sm font-bold tabular-nums",
                      net < 0 ? "text-destructive" : "text-foreground",
                    )}
                  >
                    {formatVND(net)}
                  </span>
                </div>
                <div className="h-2 w-full overflow-hidden rounded-full bg-muted">
                  <div
                    className="h-full rounded-full bg-primary transition-all"
                    style={{ width: `${barWidth}%` }}
                  />
                </div>
                <div className="flex flex-wrap items-center justify-between gap-2 text-2xs text-muted-foreground">
                  <span>
                    {cat.units_sold ?? 0} món · Gộp {formatVND(cat.gross_revenue_vnd ?? 0)} · Giảm giá{" "}
                    {formatVND(cat.discount_vnd ?? 0)} · Comp {formatVND(cat.comp_vnd ?? 0)}
                  </span>
                  <span className="font-mono font-semibold text-foreground">
                    {formatPercent(rawShare)}
                  </span>
                </div>
              </div>
            );
          })}
        </div>
      )}
    </section>
  );
}

function ModifiersTable({ rows }: { rows: readonly ReportsModifierSalesRow[] }): ReactElement {
  return (
    <section className="space-y-3 rounded-2xl border border-border bg-card p-4 shadow-2xs">
      <h3 className="text-sm font-bold text-foreground">Topping &amp; Tùy chọn đã bán</h3>
      {rows.length === 0 ? (
        <p className="rounded-xl border border-dashed border-border p-6 text-center text-sm text-muted-foreground">
          Chưa có topping/tùy chọn nào được chọn trong kỳ.
        </p>
      ) : (
        <div className="overflow-x-auto rounded-xl border border-border">
          <table className="w-full text-left text-sm">
            <thead className="border-b border-border bg-muted text-xs font-bold text-muted-foreground">
              <tr>
                <th className="px-4 py-3">Nhóm</th>
                <th className="px-4 py-3">Lựa chọn</th>
                <th className="px-4 py-3 text-right">Lượt chọn</th>
                <th className="px-4 py-3 text-right">Tổng phụ thu</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-border">
              {rows.map((mod, index) => (
                <tr key={`${mod.group_name ?? ""}-${mod.option_name ?? ""}-${index}`}>
                  <td className="px-4 py-2.5 text-muted-foreground">{mod.group_name || "—"}</td>
                  <td className="px-4 py-2.5 font-semibold text-foreground">
                    {mod.option_name || "—"}
                  </td>
                  <td className={NUM_CELL}>{mod.selection_count ?? 0}</td>
                  <td className={NUM_CELL}>{formatVND(mod.surcharge_total_vnd ?? 0)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
}

export interface ProductsPanelProps {
  report: ReportsProductsReportResponse;
  isFetching?: boolean;
  view?: ReportViewMode;
  /** Pre-expanded item keys (useful for tests or deep links). */
  defaultExpandedIds?: readonly string[];
}

/** Pure presentational products report panel for unit/SSR tests and the wired route view. */
export function ProductsPanel({
  report,
  isFetching = false,
  view = "chart",
  defaultExpandedIds = [],
}: ProductsPanelProps): ReactElement {
  const categories = report.categories ?? [];
  const items = report.items ?? [];
  const modifiers = report.modifiers ?? [];

  const [rankMetric, setRankMetric] = useState<"revenue" | "units">("revenue");
  const [query, setQuery] = useState("");
  const [selectedCategory, setSelectedCategory] = useState("");
  const [sortKey, setSortKey] = useState<ProductSortKey>("revenue_desc");
  const [expandedIds, setExpandedIds] = useState<ReadonlySet<string>>(
    () => new Set(defaultExpandedIds),
  );

  const categorySlices = useMemo<DonutSliceInput[]>(
    () =>
      (report.categories ?? []).map((cat, index) => ({
        key: `cat-${index}`,
        label: cat.category_name || "Chưa phân nhóm",
        value: cat.net_revenue_vnd ?? 0,
        detail: `${cat.units_sold ?? 0} món`,
      })),
    [report.categories],
  );

  const topItems = useMemo<HorizontalRankItem[]>(() => {
    const sortKeyForChart: ProductSortKey =
      rankMetric === "revenue" ? "revenue_desc" : "units_desc";
    return (report.items ?? [])
      .map((item, index) => ({ item, key: itemKey(item, index) }))
      .filter(({ item }) => (item.units_sold ?? 0) > 0)
      .sort((a, b) => compareItems(a.item, b.item, sortKeyForChart))
      .slice(0, 10)
      .map(({ item, key }) => ({
        key,
        label: item.item_name || "—",
        value: rankMetric === "revenue" ? (item.net_revenue_vnd ?? 0) : (item.units_sold ?? 0),
        tooltipExtras: [
          rankMetric === "revenue"
            ? { label: "Số lượng", value: `${item.units_sold ?? 0} món` }
            : { label: "Doanh thu thuần", value: formatVND(item.net_revenue_vnd ?? 0) },
          { label: "Nhóm", value: item.category_name || "—" },
        ],
      }));
  }, [report.items, rankMetric]);

  const topModifiers = useMemo<HorizontalRankItem[]>(
    () =>
      (report.modifiers ?? [])
        .map((mod, index) => ({ mod, index }))
        .filter(({ mod }) => (mod.selection_count ?? 0) > 0)
        .sort(
          (a, b) =>
            (b.mod.selection_count ?? 0) - (a.mod.selection_count ?? 0) ||
            (b.mod.surcharge_total_vnd ?? 0) - (a.mod.surcharge_total_vnd ?? 0) ||
            (a.mod.option_name ?? "").localeCompare(b.mod.option_name ?? "", "vi"),
        )
        .slice(0, 10)
        .map(({ mod, index }) => ({
          key: `${mod.group_name ?? ""}-${mod.option_name ?? ""}-${index}`,
          label: mod.option_name || "—",
          value: mod.selection_count ?? 0,
          tooltipExtras: [
            ...(mod.group_name ? [{ label: "Nhóm", value: mod.group_name }] : []),
            { label: "Tổng phụ thu", value: formatVND(mod.surcharge_total_vnd ?? 0) },
          ],
        })),
    [report.modifiers],
  );

  const categoryOptions = useMemo(() => {
    const names = new Set<string>();
    for (const c of report.categories ?? []) {
      if (c.category_name) names.add(c.category_name);
    }
    for (const i of report.items ?? []) {
      if (i.category_name) names.add(i.category_name);
    }
    return Array.from(names).sort((a, b) => a.localeCompare(b, "vi"));
  }, [report.categories, report.items]);

  const filteredItems = useMemo(() => {
    const normalizedQuery = normalizeVietnamese(query.trim());
    return (report.items ?? [])
      .map((item, index) => ({ item, key: itemKey(item, index) }))
      .filter(({ item }) => {
        if (selectedCategory && (item.category_name ?? "") !== selectedCategory) return false;
        if (!normalizedQuery) return true;
        return (
          normalizeVietnamese(item.item_name ?? "").includes(normalizedQuery) ||
          normalizeVietnamese(item.category_name ?? "").includes(normalizedQuery)
        );
      })
      .sort((a, b) => compareItems(a.item, b.item, sortKey));
  }, [report.items, query, selectedCategory, sortKey]);

  const zeroMoverCount = useMemo(
    () => (report.items ?? []).filter((item) => (item.units_sold ?? 0) === 0).length,
    [report.items],
  );

  const toggleExpand = (key: string) => {
    setExpandedIds((prev) => {
      const next = new Set(prev);
      if (next.has(key)) next.delete(key);
      else next.add(key);
      return next;
    });
  };

  return (
    <div className={cn("space-y-4 transition-opacity", isFetching && "opacity-60")}>
      <div className="grid grid-cols-2 gap-3 @3xl/manage:grid-cols-3">
        <div className="rounded-2xl border border-border bg-card p-4 shadow-2xs">
          <div className="text-xs font-semibold text-muted-foreground">Tổng món đã bán</div>
          <div className="mt-1 font-mono text-xl font-bold tabular-nums text-foreground">
            {report.total_units_sold ?? 0}
          </div>
        </div>
        <div className="rounded-2xl border border-border bg-card p-4 shadow-2xs">
          <div className="text-xs font-semibold text-muted-foreground">Tổng doanh thu thuần</div>
          <div className="mt-1 font-mono text-xl font-bold tabular-nums text-foreground">
            {formatVND(report.total_net_revenue_vnd ?? 0)}
          </div>
        </div>
        <div className="col-span-2 rounded-2xl border border-border bg-card p-4 shadow-2xs @3xl/manage:col-span-1">
          <div className="text-xs font-semibold text-muted-foreground">Món chưa bán được</div>
          <div
            className={cn(
              "mt-1 font-mono text-xl font-bold tabular-nums",
              zeroMoverCount > 0 ? "text-warning" : "text-foreground",
            )}
          >
            {zeroMoverCount}
          </div>
          <div className="mt-0.5 text-2xs text-muted-foreground">Trong tổng {items.length} món</div>
        </div>
      </div>

      {view === "chart" ? (
        <>
          <div className="grid grid-cols-1 gap-4 @4xl/manage:grid-cols-2">
            <DonutShareChart
              title="Tỷ trọng doanh thu theo nhóm món"
              slices={categorySlices}
              centerLabel="Doanh thu thuần"
              centerValue={formatVND(report.total_net_revenue_vnd ?? 0)}
              limit={5}
              emptyMessage="Chưa có dữ liệu nhóm món trong kỳ."
            />
            <HorizontalRankChart
              title="Top 10 món bán chạy"
              action={
                <ChartMetricSwitch
                  ariaLabel="Chỉ số xếp hạng món"
                  options={[
                    { key: "revenue", label: "Doanh thu" },
                    { key: "units", label: "Số lượng" },
                  ]}
                  value={rankMetric}
                  onChange={setRankMetric}
                />
              }
              items={topItems}
              valueLabel={rankMetric === "revenue" ? "Doanh thu thuần" : "Số lượng bán"}
              formatValue={rankMetric === "units" ? (v) => `${v} món` : undefined}
              formatAxis={rankMetric === "units" ? formatCompactNumber : undefined}
              emptyMessage="Chưa có món nào bán trong kỳ."
            />
          </div>

          <HorizontalRankChart
            title="Top 10 Topping & Tùy chọn"
            items={topModifiers}
            valueLabel="Lượt chọn"
            formatValue={(v) => `${v} lượt`}
            formatAxis={formatCompactNumber}
            barColor="var(--chart-3)"
            emptyMessage="Chưa có topping/tùy chọn nào được chọn trong kỳ."
          />
        </>
      ) : (
        <>
          <CategoriesSummary rows={categories} />

          <section className="space-y-3 rounded-2xl border border-border bg-card p-4 shadow-2xs">
            <div className="flex flex-col gap-3 @3xl/manage:flex-row @3xl/manage:items-center @3xl/manage:justify-between">
              <h3 className="text-sm font-bold text-foreground">Xếp hạng món bán</h3>
              <div className="flex flex-col gap-2 @3xl/manage:flex-row @3xl/manage:items-center">
                <div className="relative min-w-0 @3xl/manage:w-56">
                  <Search
                    aria-hidden
                    className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-muted-foreground"
                  />
                  <input
                    type="search"
                    value={query}
                    onChange={(e) => setQuery(e.target.value)}
                    placeholder="Tìm món…"
                    aria-label="Tìm món"
                    className={cn(INPUT_CLASS, "min-h-[48px] pl-9")}
                  />
                </div>

                <select
                  aria-label="Lọc theo nhóm"
                  value={selectedCategory}
                  onChange={(e) => setSelectedCategory(e.target.value)}
                  className={cn(INPUT_CLASS, "min-h-[48px] w-full @3xl/manage:w-44")}
                >
                  <option value="">Tất cả nhóm</option>
                  {categoryOptions.map((cat) => (
                    <option key={cat} value={cat}>
                      {cat}
                    </option>
                  ))}
                </select>

                <select
                  aria-label="Sắp xếp món"
                  value={sortKey}
                  onChange={(e) => setSortKey(e.target.value as ProductSortKey)}
                  className={cn(INPUT_CLASS, "min-h-[48px] w-full @3xl/manage:w-64")}
                >
                  {SORT_OPTIONS.map((opt) => (
                    <option key={opt.value} value={opt.value}>
                      {opt.label}
                    </option>
                  ))}
                </select>
              </div>
            </div>

            {filteredItems.length === 0 ? (
              <p className="rounded-xl border border-dashed border-border p-8 text-center text-sm text-muted-foreground">
                Chưa có món nào khớp bộ lọc.
              </p>
            ) : (
              <div className="overflow-x-auto rounded-xl border border-border">
                <table className="w-full text-left text-sm">
                  <thead className="border-b border-border bg-muted text-xs font-bold text-muted-foreground">
                    <tr>
                      <th className="px-4 py-3">Món</th>
                      <th className="px-4 py-3">Nhóm</th>
                      <th className="px-4 py-3 text-right">Số lượng</th>
                      <th className="px-4 py-3 text-right">Doanh thu gộp</th>
                      <th className="px-4 py-3 text-right">Giảm giá</th>
                      <th className="px-4 py-3 text-right">Miễn phí</th>
                      <th className="px-4 py-3 text-right">Doanh thu thuần</th>
                      <th className="px-4 py-3 text-right">Tỷ trọng</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-border">
                    {filteredItems.map(({ item, key }) => {
                      const sizes = item.sizes ?? [];
                      const hasSizes = sizes.length > 0;
                      const expanded = hasSizes && expandedIds.has(key);
                      const isZeroMover = (item.units_sold ?? 0) === 0;
                      const net = item.net_revenue_vnd ?? 0;

                      return (
                        <Fragment key={key}>
                          <tr className={cn(isZeroMover && "bg-muted/30")}>
                            <td className="px-4 py-2.5">
                              <div className="flex flex-wrap items-center gap-2">
                                {hasSizes ? (
                                  <button
                                    type="button"
                                    aria-expanded={expanded}
                                    onClick={() => toggleExpand(key)}
                                    className="inline-flex min-h-[36px] items-center gap-1.5 rounded-lg px-1 text-left font-semibold text-foreground transition outline-none hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring"
                                  >
                                    {expanded ? (
                                      <ChevronDown aria-hidden className="h-4 w-4 shrink-0 text-muted-foreground" />
                                    ) : (
                                      <ChevronRight aria-hidden className="h-4 w-4 shrink-0 text-muted-foreground" />
                                    )}
                                    <span>{item.item_name || "—"}</span>
                                    <span className="text-2xs font-medium text-muted-foreground">
                                      ({sizes.length} cỡ)
                                    </span>
                                  </button>
                                ) : (
                                  <span className="font-semibold text-foreground">
                                    {item.item_name || "—"}
                                  </span>
                                )}
                                {isZeroMover && (
                                  <Badge
                                    variant="outline"
                                    className="border-warning/40 bg-warning-soft text-warning font-bold"
                                  >
                                    Chưa bán
                                  </Badge>
                                )}
                              </div>
                            </td>
                            <td className="px-4 py-2.5 text-muted-foreground whitespace-nowrap">
                              {item.category_name || "—"}
                            </td>
                            <td className={NUM_CELL}>{item.units_sold ?? 0}</td>
                            <td className={NUM_CELL}>{formatVND(item.gross_revenue_vnd ?? 0)}</td>
                            <td className={NUM_CELL}>{formatVND(item.discount_vnd ?? 0)}</td>
                            <td className={NUM_CELL}>{formatVND(item.comp_vnd ?? 0)}</td>
                            <td
                              className={cn(
                                NUM_CELL,
                                "font-semibold",
                                net < 0 && "text-destructive",
                              )}
                            >
                              {formatVND(net)}
                            </td>
                            <td className={NUM_CELL}>{formatPercent(item.share_pct)}</td>
                          </tr>

                          {expanded &&
                            sizes.map((sz, szIndex) => (
                              <tr
                                key={`${key}-size-${sz.size_name ?? szIndex}`}
                                className="bg-muted/25 text-xs"
                              >
                                <td className="py-2 pr-4 pl-11 text-muted-foreground">
                                  ↳ {sz.size_name || "Cỡ mặc định"}
                                </td>
                                <td className="px-4 py-2 text-muted-foreground">—</td>
                                <td className="px-4 py-2 text-right font-mono tabular-nums text-foreground">
                                  {sz.units_sold ?? 0}
                                </td>
                                <td className="px-4 py-2 text-right text-muted-foreground">—</td>
                                <td className="px-4 py-2 text-right font-mono tabular-nums text-foreground">
                                  {formatVND(sz.discount_vnd ?? 0)}
                                </td>
                                <td className="px-4 py-2 text-right text-muted-foreground">—</td>
                                <td className="px-4 py-2 text-right font-mono tabular-nums text-foreground">
                                  {formatVND(sz.net_revenue_vnd ?? 0)}
                                </td>
                                <td className="px-4 py-2 text-right text-muted-foreground">—</td>
                              </tr>
                            ))}
                        </Fragment>
                      );
                    })}
                  </tbody>
                </table>
              </div>
            )}
          </section>

          <ModifiersTable rows={modifiers} />
        </>
      )}
    </div>
  );
}

export function ProductsView(): ReactElement {
  useMidnightRollover();
  const search = useSearch({ from: "/_app/manage/reports" });
  const navigate = useNavigate({ from: "/manage/reports/products" });
  const resolved = resolveReportRange(search, currentDate());
  const range = resolved.ok ? resolved.range : null;

  const { report, isPending, isFetching, error, refetch } = useProductsReport(range);

  const handleSearchChange = (next: ReportSearchParams) => {
    void navigate({ search: next, replace: true });
  };

  return (
    <div className="space-y-4">
      <ReportsToolbar
        section="products"
        range={range}
        search={search}
        onSearchChange={handleSearchChange}
        rangeError={resolved.ok ? null : resolved.error}
        isFetching={isFetching}
        onRefresh={() => void refetch()}
      />

      {error ? (
        <div
          role="alert"
          className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-destructive/30 bg-destructive-soft px-4 py-3 text-sm text-destructive"
        >
          <span>{reportErrorMessage(error)}</span>
          <button
            type="button"
            onClick={() => void refetch()}
            className="min-h-[48px] font-bold underline"
          >
            Thử lại
          </button>
        </div>
      ) : !range ? null : isPending || !report ? (
        <p className="rounded-2xl border border-border bg-card p-8 text-center text-sm text-muted-foreground">
          Đang tải báo cáo…
        </p>
      ) : (
        <ProductsPanel
          report={report}
          isFetching={isFetching}
          view={resolveReportView(search)}
        />
      )}
    </div>
  );
}
