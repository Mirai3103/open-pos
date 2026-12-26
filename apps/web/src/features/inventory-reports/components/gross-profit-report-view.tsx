import { useState, type ReactElement } from "react";
import { useNavigate, useSearch } from "@tanstack/react-router";
import { toast } from "sonner";
import type { InventoryGrossProfitResponse } from "@/api/generated/models";
import { GrossProfitChart } from "@/features/inventory/components/gross-profit-chart";
import {
  GrossProfitKpis,
  ReportItemsTable,
  ReportWarnings,
} from "@/features/inventory/components/gross-profit-report";
import { fillDays, toFigures, toReportItems } from "@/features/inventory/lib/report-range";
import { ReportsToolbar } from "@/features/reports/components/reports-toolbar";
import {
  currentDate,
  resolveReportRange,
  type ReportSearchParams,
  type ResolvedReportRange,
} from "@/features/reports/lib/period";
import { useMidnightRollover } from "@/features/reports/lib/use-midnight-rollover";
import { useStoreProfile } from "@/features/store/api/use-store-profile";
import { buildGrossProfitPrintDocument } from "@/lib/printing/builders/inventory-report";
import { printService } from "@/lib/printing/service";
import { cn } from "@/lib/utils";
import { useSessionStore } from "@/stores/use-session-store";
import {
  downloadInventoryReportsXLSX,
  inventoryReportErrorMessage,
  useGrossProfitReport,
} from "../api/use-inventory-reports";

export interface GrossProfitReportPanelProps {
  range: ResolvedReportRange;
  report: InventoryGrossProfitResponse;
  isFetching?: boolean;
}

/** Pure presentational gross-profit panel reusing existing inventory report widgets. */
export function GrossProfitReportPanel({
  range,
  report,
  isFetching = false,
}: GrossProfitReportPanelProps): ReactElement {
  const totals = toFigures(report.totals);
  return (
    <div className={cn("space-y-4 transition-opacity", isFetching && "opacity-60")}>
      <GrossProfitKpis totals={totals} />
      <ReportWarnings totals={totals} intervals={report.disabled_intervals ?? []} />
      <GrossProfitChart days={fillDays(range, report.days)} />
      <ReportItemsTable items={toReportItems(report.items)} />
    </div>
  );
}

export function GrossProfitReportView(): ReactElement {
  useMidnightRollover();
  const search = useSearch({ from: "/_app/manage/reports" });
  const navigate = useNavigate({ from: "/manage/reports/gross-profit" });
  const resolved = resolveReportRange(search, currentDate());
  const range = resolved.ok ? resolved.range : null;

  const { report, isPending, isFetching, error, refetch } = useGrossProfitReport(range);
  const { profile } = useStoreProfile();
  const displayName = useSessionStore((s) => s.displayName);
  const loginCode = useSessionStore((s) => s.loginCode);
  const [isPrinting, setIsPrinting] = useState(false);

  const handleSearchChange = (next: ReportSearchParams) => {
    void navigate({ search: next, replace: true });
  };

  const handlePrint = async () => {
    if (!report || !range || isFetching || isPrinting) return;
    setIsPrinting(true);
    try {
      const doc = buildGrossProfitPrintDocument({
        storeName: profile?.store_name || "Cửa hàng",
        storeAddress: profile?.address,
        storeHotline: profile?.hotline,
        periodLabel: range.label,
        printedBy: displayName || loginCode || "Nhân viên",
        report,
      });
      await printService.print(doc, "a4");
    } catch {
      toast.error("Không thể mở bản in. Vui lòng thử lại.");
    } finally {
      setIsPrinting(false);
    }
  };

  return (
    <div className="space-y-4">
      <ReportsToolbar
        exportConfig={{
          allLabel: "Xuất toàn bộ báo cáo Kho",
          allHint: "Nhập–Xuất–Tồn, Lãi gộp, Nhập hàng & Hao hụt (5 sheet)",
          sectionLabel: "Xuất tab hiện tại",
          sectionHint: "Lãi gộp theo món & theo ngày (2 sheet)",
          onDownload: (target) => {
            if (!range) {
              return Promise.reject(new Error("Khoảng thời gian báo cáo không hợp lệ."));
            }
            return downloadInventoryReportsXLSX(
              range,
              target === "all" ? "all" : "gross_profit",
            );
          },
        }}
        range={range}
        search={search}
        onSearchChange={handleSearchChange}
        rangeError={resolved.ok ? null : resolved.error}
        isFetching={isFetching}
        onRefresh={() => void refetch()}
        onPrint={report ? () => void handlePrint() : undefined}
        isPrinting={isPrinting}
      />

      {error ? (
        <div
          role="alert"
          className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-destructive/30 bg-destructive-soft px-4 py-3 text-sm text-destructive"
        >
          <span>{inventoryReportErrorMessage(error)}</span>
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
        <GrossProfitReportPanel range={range} report={report} isFetching={isFetching} />
      )}
    </div>
  );
}
