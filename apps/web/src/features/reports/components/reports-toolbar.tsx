import { useEffect, useState, type ReactElement } from "react";
import { BarChart3, ChevronDown, Download, FileSpreadsheet, Printer, RefreshCw, Table2 } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { Chip, INPUT_CLASS } from "@/features/catalog/components/form-bits";
import { cn } from "@/lib/utils";
import { downloadReportsXLSX, type ReportExportSection } from "../api/use-reports";
import {
  REPORT_PRESETS,
  currentDate,
  dateKey,
  parseDateKey,
  resolveReportView,
  type ReportPreset,
  type ReportSearchParams,
  type ReportViewMode,
  type ResolvedReportRange,
} from "../lib/period";

function isCompleteDateInput(value: string): boolean {
  const parsed = parseDateKey(value);
  return parsed !== null && parsed.getFullYear() >= 1000;
}

const SECTION_EXPORT_META: Record<
  Exclude<ReportExportSection, "all">,
  { label: string; hint: string }
> = {
  overview: { label: "Xuất tab hiện tại", hint: "Tổng quan, theo ngày & theo giờ (3 sheet)" },
  products: { label: "Xuất tab hiện tại", hint: "Thực đơn, món bán & topping" },
  shifts: { label: "Xuất tab hiện tại", hint: "Ca làm việc & đối soát" },
  operations: { label: "Xuất tab hiện tại", hint: "Vận hành, KDS & thất thoát" },
  promotions: { label: "Xuất tab hiện tại", hint: "Chương trình khuyến mãi" },
};

export interface ReportsToolbarExportConfig {
  allLabel: string;
  allHint: string;
  sectionLabel: string;
  sectionHint: string;
  onDownload: (target: "all" | "section") => Promise<string>;
}

interface ReportsToolbarCommonProps {
  range: ResolvedReportRange | null;
  search: ReportSearchParams;
  onSearchChange: (next: ReportSearchParams) => void;
  rangeError: string | null;
  isFetching: boolean;
  onRefresh: () => void;
  onPrint?: () => void;
  isPrinting?: boolean;
}

export type ReportsToolbarProps = ReportsToolbarCommonProps &
  (
    | {
        section: Exclude<ReportExportSection, "all">;
        exportConfig?: never;
      }
    | {
        section?: never;
        exportConfig: ReportsToolbarExportConfig;
      }
  );

export function ReportsToolbar({
  section,
  exportConfig,
  range,
  search,
  onSearchChange,
  rangeError,
  isFetching,
  onRefresh,
  onPrint,
  isPrinting = false,
}: ReportsToolbarProps): ReactElement {
  const activePreset: ReportPreset = search.preset ?? "today";
  const activeView = resolveReportView(search);
  const preservedView = search.view === "table" ? ({ view: "table" as const }) : {};
  const [exportOpen, setExportOpen] = useState(false);
  const [isExporting, setIsExporting] = useState(false);
  const [draftFrom, setDraftFrom] = useState(search.from ?? "");
  const [draftTo, setDraftTo] = useState(search.to ?? "");

  useEffect(() => {
    setDraftFrom(search.from ?? "");
  }, [search.from]);

  useEffect(() => {
    setDraftTo(search.to ?? "");
  }, [search.to]);

  const handlePreset = (preset: ReportPreset) => {
    if (preset === "custom") {
      const today = dateKey(currentDate());
      const nextFrom = search.from ?? range?.fromKey ?? today;
      const nextTo = search.to ?? range?.toKey ?? today;
      setDraftFrom(nextFrom);
      setDraftTo(nextTo);
      onSearchChange({
        preset: "custom",
        from: nextFrom,
        to: nextTo,
        ...preservedView,
      });
      return;
    }
    onSearchChange({ preset, from: undefined, to: undefined, ...preservedView });
  };

  const commitCustomDates = (from: string, to: string) => {
    const normalizedFrom = isCompleteDateInput(from) ? from : (search.from ?? "");
    const normalizedTo = isCompleteDateInput(to) ? to : (search.to ?? "");
    setDraftFrom(normalizedFrom);
    setDraftTo(normalizedTo);
    if (normalizedFrom === (search.from ?? "") && normalizedTo === (search.to ?? "")) {
      return;
    }
    onSearchChange({
      preset: "custom",
      from: normalizedFrom || undefined,
      to: normalizedTo || undefined,
      ...preservedView,
    });
  };

  const handleDraftFromChange = (value: string) => {
    setDraftFrom(value);
    if (isCompleteDateInput(value)) {
      const toVal = isCompleteDateInput(draftTo) ? draftTo : (search.to ?? "");
      onSearchChange({
        preset: "custom",
        from: value,
        to: toVal || undefined,
        ...preservedView,
      });
    }
  };

  const handleDraftToChange = (value: string) => {
    setDraftTo(value);
    if (isCompleteDateInput(value)) {
      const fromVal = isCompleteDateInput(draftFrom) ? draftFrom : (search.from ?? "");
      onSearchChange({
        preset: "custom",
        from: fromVal || undefined,
        to: value,
        ...preservedView,
      });
    }
  };

  const handleViewChange = (next: ReportViewMode) => {
    if (next === activeView) return;
    const { view: _prev, ...rest } = search;
    onSearchChange(next === "table" ? { ...rest, view: "table" } : rest);
  };

  const resolvedExport: ReportsToolbarExportConfig =
    exportConfig ?? {
      allLabel: "Xuất toàn bộ kỳ (7 sheet)",
      allHint: "Tổng quan, ngày, giờ, món, ca, vận hành & khuyến mãi",
      sectionLabel: SECTION_EXPORT_META[section].label,
      sectionHint: SECTION_EXPORT_META[section].hint,
      onDownload: (target) => {
        if (!range) {
          return Promise.reject(new Error("Khoảng thời gian báo cáo không hợp lệ."));
        }
        return downloadReportsXLSX(range, target === "all" ? "all" : section);
      },
    };

  const handleExport = async (target: "all" | "section") => {
    if (!range || isExporting) return;
    setExportOpen(false);
    setIsExporting(true);
    try {
      const filename = await resolvedExport.onDownload(target);
      toast.success(`Đã tải xuống ${filename}`);
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "Không thể xuất file Excel. Vui lòng thử lại.");
    } finally {
      setIsExporting(false);
    }
  };

  return (
    <section
      aria-label="Bộ lọc và thao tác báo cáo"
      className="space-y-3 rounded-2xl border border-border bg-card p-4 shadow-2xs"
    >
      <div className="flex flex-col gap-3 @4xl/manage:flex-row @4xl/manage:items-start @4xl/manage:justify-between">
        <div className="space-y-2">
          <div className="flex flex-wrap items-center gap-2">
            {REPORT_PRESETS.map((preset) => (
              <Chip
                key={preset.key}
                active={activePreset === preset.key}
                inverse
                onClick={() => handlePreset(preset.key)}
              >
                {preset.label}
              </Chip>
            ))}
          </div>

          {activePreset === "custom" && (
            <div className="flex flex-wrap items-center gap-2 pt-1 text-sm font-semibold text-foreground">
              <input
                type="date"
                aria-label="Từ ngày"
                value={draftFrom}
                onChange={(e) => handleDraftFromChange(e.target.value)}
                onBlur={() => commitCustomDates(draftFrom, draftTo)}
                onKeyDown={(e) => {
                  if (e.key === "Enter") commitCustomDates(draftFrom, draftTo);
                }}
                className={cn(INPUT_CLASS, "w-auto")}
              />
              <span className="text-muted-foreground">đến</span>
              <input
                type="date"
                aria-label="Đến ngày"
                value={draftTo}
                onChange={(e) => handleDraftToChange(e.target.value)}
                onBlur={() => commitCustomDates(draftFrom, draftTo)}
                onKeyDown={(e) => {
                  if (e.key === "Enter") commitCustomDates(draftFrom, draftTo);
                }}
                className={cn(INPUT_CLASS, "w-auto")}
              />
            </div>
          )}

          {rangeError ? (
            <p role="alert" className="text-xs font-semibold text-destructive">
              {rangeError}
            </p>
          ) : range ? (
            <p className="text-xs text-muted-foreground">
              Kỳ đang xem: <span className="font-semibold text-foreground">{range.label}</span>
              {range.dayCount > 1 ? ` · ${range.dayCount} ngày` : ""}
            </p>
          ) : null}
        </div>

        <div className="flex flex-wrap items-center gap-2 shrink-0">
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

          <Button
            type="button"
            variant="outline"
            onClick={onRefresh}
            disabled={!range || isFetching}
            className="h-12 min-h-[48px] rounded-xl px-4 text-xs font-bold sm:text-sm"
          >
            <RefreshCw className={cn("h-4 w-4", isFetching && "animate-spin")} />
            <span>Làm mới</span>
          </Button>

          {onPrint && (
            <Button
              type="button"
              variant="outline"
              onClick={onPrint}
              disabled={!range || isPrinting || isFetching}
              className="h-12 min-h-[48px] rounded-xl px-4 text-xs font-bold sm:text-sm"
            >
              <Printer className="h-4 w-4" />
              <span>{isPrinting ? "Đang chuẩn bị…" : "In báo cáo"}</span>
            </Button>
          )}

          <Popover open={exportOpen} onOpenChange={setExportOpen}>
            <PopoverTrigger
              disabled={!range || isExporting}
              className="inline-flex h-12 min-h-[48px] shrink-0 items-center justify-center gap-2 rounded-xl bg-primary px-4 text-xs font-bold text-primary-foreground shadow-xs transition outline-none select-none hover:bg-primary-hover focus-visible:ring-2 focus-visible:ring-ring disabled:pointer-events-none disabled:opacity-50 sm:text-sm"
            >
              <Download className="h-4 w-4" />
              <span>{isExporting ? "Đang xuất…" : "Xuất Excel"}</span>
              <ChevronDown className="h-4 w-4 opacity-80" />
            </PopoverTrigger>
            <PopoverContent align="end" sideOffset={6} className="w-72 gap-1 p-1.5">
              <button
                type="button"
                onClick={() => void handleExport("all")}
                className="flex min-h-[48px] w-full items-start gap-2.5 rounded-xl px-3 py-2.5 text-left transition outline-none hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring"
              >
                <FileSpreadsheet className="mt-0.5 h-4 w-4 shrink-0 text-primary" />
                <div className="min-w-0 flex-1">
                  <div className="text-xs font-bold text-foreground">{resolvedExport.allLabel}</div>
                  <div className="text-2xs text-muted-foreground">{resolvedExport.allHint}</div>
                </div>
              </button>
              <button
                type="button"
                onClick={() => void handleExport("section")}
                className="flex min-h-[48px] w-full items-start gap-2.5 rounded-xl px-3 py-2.5 text-left transition outline-none hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring"
              >
                <Download className="mt-0.5 h-4 w-4 shrink-0 text-muted-foreground" />
                <div className="min-w-0 flex-1">
                  <div className="text-xs font-bold text-foreground">{resolvedExport.sectionLabel}</div>
                  <div className="text-2xs text-muted-foreground">{resolvedExport.sectionHint}</div>
                </div>
              </button>
            </PopoverContent>
          </Popover>
        </div>
      </div>
    </section>
  );
}
