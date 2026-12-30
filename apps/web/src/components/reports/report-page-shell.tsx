import { useState, type ReactElement, type ReactNode } from "react";
import { useNavigate, useSearch } from "@tanstack/react-router";
import { toast } from "sonner";
import { useStoreProfile } from "@/features/store/api/use-store-profile";
import {
  currentDate,
  resolveReportRange,
  resolveReportView,
  useMidnightRollover,
  type ReportSearchParams,
  type ReportViewMode,
  type ResolvedReportRange,
} from "@/lib/date-range";
import type { PrintDocument } from "@/lib/printing/types";
import { printService } from "@/lib/printing/service";
import { useSessionStore } from "@/stores/use-session-store";
import { ReportsToolbar } from "./reports-toolbar";

export type ReportRoutePath =
  | "/manage/reports"
  | "/manage/reports/products"
  | "/manage/reports/operations"
  | "/manage/reports/shifts"
  | "/manage/reports/promotions"
  | "/manage/reports/stock-movement"
  | "/manage/reports/gross-profit"
  | "/manage/reports/purchasing"
  | "/manage/reports/shrinkage";

export interface ReportPageState {
  search: ReportSearchParams;
  range: ResolvedReportRange | null;
  rangeError: string | null;
  view: ReportViewMode;
  onSearchChange: (next: ReportSearchParams) => void;
}

export interface ReportPageQuery<TReport> {
  report: TReport | null;
  isPending: boolean;
  isFetching: boolean;
  error: unknown;
  refetch: () => void | Promise<unknown>;
}

export interface ReportExportConfig {
  allLabel: string;
  allHint: string;
  sectionLabel: string;
  sectionHint: string;
  download: (range: ResolvedReportRange, target: "all" | "section") => Promise<string>;
}

export interface ReportStoreIdentity {
  storeName: string;
  storeAddress?: string;
  storeHotline?: string;
}

export interface ReportPrintContext<TReport> extends ReportStoreIdentity {
  periodLabel: string;
  printedBy: string;
  report: TReport;
}

export interface ReportShellConfig<TReport> {
  errorMessage: (error: unknown) => string;
  exportConfig: ReportExportConfig;
  buildPrintDocument?: (context: ReportPrintContext<TReport>) => PrintDocument;
}

export interface ReportPageShellProps<TReport> {
  page: ReportPageState;
  query: ReportPageQuery<TReport>;
  errorMessage: (error: unknown) => string;
  exportConfig: ReportExportConfig;
  isPrinting: boolean;
  isExporting: boolean;
  onPrint?: () => void;
  onExport: (target: "all" | "section") => void;
  children: (state: { report: TReport; range: ResolvedReportRange }) => ReactNode;
}

/** Resolves the shared report URL search/range and advances it at local midnight. */
export function useReportPage(route: ReportRoutePath): ReportPageState {
  useMidnightRollover();
  const search = useSearch({ from: "/_app/manage/reports" });
  const navigate = useNavigate();
  const resolved = resolveReportRange(search, currentDate());
  return {
    search,
    range: resolved.ok ? resolved.range : null,
    rangeError: resolved.ok ? null : resolved.error,
    view: resolveReportView(search),
    onSearchChange: (next: ReportSearchParams) => {
      void navigate({ to: route, search: next, replace: true });
    },
  };
}

export interface ReportPrintRequest<TReport> {
  range: ResolvedReportRange | null;
  report: TReport | null;
  isPrinting: boolean;
  isFetching: boolean;
  store: ReportStoreIdentity;
  printedBy: string;
  setPrinting: (value: boolean) => void;
  build: (context: ReportPrintContext<TReport>) => PrintDocument;
}

export interface ReportPrintDeps {
  print?: (doc: PrintDocument, paper: "a4") => Promise<void>;
  notifyError?: (message: string) => void;
}

/** Builds and prints one A4 report document, guarding against re-entry and resetting busy state. */
export async function printReportDocument<TReport>(
  request: ReportPrintRequest<TReport>,
  deps: ReportPrintDeps = {},
): Promise<void> {
  const { range, report, isPrinting, isFetching, store, printedBy, setPrinting, build } = request;
  if (!range || !report || isPrinting || isFetching) return;
  setPrinting(true);
  try {
    const doc = build({
      storeName: store.storeName,
      storeAddress: store.storeAddress,
      storeHotline: store.storeHotline,
      periodLabel: range.label,
      printedBy,
      report,
    });
    if (deps.print) await deps.print(doc, "a4");
    else await printService.print(doc, "a4");
  } catch (error) {
    const message =
      error instanceof Error ? error.message : "Không thể in báo cáo. Vui lòng thử lại.";
    if (deps.notifyError) deps.notifyError(message);
    else toast.error(message);
  } finally {
    setPrinting(false);
  }
}

export interface ReportExportRequest {
  range: ResolvedReportRange | null;
  isExporting: boolean;
  target: "all" | "section";
  download: (range: ResolvedReportRange, target: "all" | "section") => Promise<string>;
  setExporting: (value: boolean) => void;
}

export interface ReportExportDeps {
  notifySuccess?: (message: string) => void;
  notifyError?: (message: string) => void;
}

/** Runs one report export, toasting the downloaded filename or mapped error and resetting busy state. */
export async function exportReportFile(
  request: ReportExportRequest,
  deps: ReportExportDeps = {},
): Promise<void> {
  const { range, isExporting, target, download, setExporting } = request;
  if (!range || isExporting) return;
  setExporting(true);
  try {
    const filename = await download(range, target);
    const message = `Đã tải xuống ${filename}`;
    if (deps.notifySuccess) deps.notifySuccess(message);
    else toast.success(message);
  } catch (error) {
    const message =
      error instanceof Error ? error.message : "Không thể xuất file Excel. Vui lòng thử lại.";
    if (deps.notifyError) deps.notifyError(message);
    else toast.error(message);
  } finally {
    setExporting(false);
  }
}

/** Owns print/export busy state and store/session identity for a report page shell. */
export function useReportShell<TReport>(
  page: ReportPageState,
  query: ReportPageQuery<TReport>,
  config: ReportShellConfig<TReport>,
): Omit<ReportPageShellProps<TReport>, "children"> {
  const { profile } = useStoreProfile();
  const displayName = useSessionStore((s) => s.displayName);
  const loginCode = useSessionStore((s) => s.loginCode);
  const [isPrinting, setIsPrinting] = useState(false);
  const [isExporting, setIsExporting] = useState(false);

  const handlePrint = () => {
    if (!config.buildPrintDocument) return;
    void printReportDocument({
      range: page.range,
      report: query.report,
      isPrinting,
      isFetching: query.isFetching,
      store: {
        storeName: profile?.store_name || "Cửa hàng",
        storeAddress: profile?.address,
        storeHotline: profile?.hotline,
      },
      printedBy: displayName || loginCode || "Nhân viên",
      setPrinting: setIsPrinting,
      build: config.buildPrintDocument,
    });
  };

  const handleExport = (target: "all" | "section") => {
    void exportReportFile({
      range: page.range,
      isExporting,
      target,
      download: config.exportConfig.download,
      setExporting: setIsExporting,
    });
  };

  return {
    page,
    query,
    errorMessage: config.errorMessage,
    exportConfig: config.exportConfig,
    isPrinting,
    isExporting,
    onPrint: config.buildPrintDocument && query.report ? handlePrint : undefined,
    onExport: handleExport,
  };
}

export function ReportPageShell<TReport>({
  page,
  query,
  errorMessage,
  exportConfig,
  isPrinting,
  isExporting,
  onPrint,
  onExport,
  children,
}: ReportPageShellProps<TReport>): ReactElement {
  return (
    <div className="space-y-4">
      <ReportsToolbar
        range={page.range}
        search={page.search}
        onSearchChange={page.onSearchChange}
        rangeError={page.rangeError}
        isFetching={query.isFetching}
        isExporting={isExporting}
        onRefresh={() => void query.refetch()}
        onPrint={onPrint}
        isPrinting={isPrinting}
        exportConfig={exportConfig}
        onExport={onExport}
      />

      {query.error ? (
        <div
          role="alert"
          className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-destructive/30 bg-destructive-soft px-4 py-3 text-sm text-destructive"
        >
          <span>{errorMessage(query.error)}</span>
          <button
            type="button"
            onClick={() => void query.refetch()}
            className="min-h-[48px] font-bold underline"
          >
            Thử lại
          </button>
        </div>
      ) : !page.range ? null : query.isPending || !query.report ? (
        <p className="rounded-2xl border border-border bg-card p-8 text-center text-sm text-muted-foreground">
          Đang tải báo cáo…
        </p>
      ) : (
        children({ report: query.report, range: page.range })
      )}
    </div>
  );
}
