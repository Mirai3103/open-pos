import { describe, expect, it } from "bun:test";
import { isValidElement, type ReactElement, type ReactNode } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { keepPreviousData } from "@tanstack/react-query";
import { resolveReportRange, toReportApiParams, type ResolvedReportRange } from "@/lib/date-range";
import type { PrintDocument } from "@/lib/printing/types";
import { reportQueryOptions, reportQueryParams, useReportQuery, type ReportQueryResult, type ReportQueryState } from "@/lib/report-query";
import { ApiError } from "@/lib/unwrap";
import {
  ReportPageShell,
  exportReportFile,
  printReportDocument,
  type ReportExportConfig,
  type ReportPageState,
  type ReportPageShellProps,
} from "./report-page-shell";
import { ReportsToolbar } from "./reports-toolbar";

function makeRange(): ResolvedReportRange {
  const resolved = resolveReportRange({ preset: "7d" }, new Date(2026, 11, 26, 12, 0));
  if (!resolved.ok) throw new Error("expected valid range");
  return resolved.range;
}

const sampleDoc = { defaultPaper: "a4" } as unknown as PrintDocument;

function findElementByType(node: ReactNode, type: unknown): ReactElement | null {
  if (Array.isArray(node)) {
    for (const child of node) {
      const found = findElementByType(child, type);
      if (found) return found;
    }
    return null;
  }
  if (!isValidElement(node)) return null;
  if (node.type === type) return node;
  return findElementByType(node.props.children as ReactNode, type);
}

function findButtonByText(node: ReactNode, text: string): ReactElement<{ onClick?: () => void }> | null {
  if (Array.isArray(node)) {
    for (const child of node) {
      const found = findButtonByText(child, text);
      if (found) return found;
    }
    return null;
  }
  if (!isValidElement<{ children?: ReactNode; onClick?: () => void }>(node)) return null;
  if (node.type === "button" && renderToStaticMarkup(node).includes(text)) return node;
  return findButtonByText(node.props.children, text);
}

describe("useReportQuery", () => {
  it("passes range API params and shared query options, mapping the query result", async () => {
    const range = makeRange();
    const select = (res: string) => res.toUpperCase();
    const options = reportQueryOptions(range, select);
    const params = reportQueryParams(range);

    expect(params).toEqual(toReportApiParams(range));
    expect(options.query).toMatchObject({
      staleTime: 30_000,
      refetchOnWindowFocus: false,
      enabled: true,
      placeholderData: keepPreviousData,
    });
    expect(options.query.select("envelope")).toBe("ENVELOPE");

    const error = new ApiError(500, "INTERNAL", "boom");
    const refetch = async () => ({ ok: true });
    let result: ReportQueryResult<string> | null = null;
    const state: ReportQueryState<string> = {
      data: "ENVELOPE",
      isPending: false,
      isFetching: true,
      error,
      refetch,
    };
    function Probe(): null {
      result = useReportQuery(state);
      return null;
    }
    renderToStaticMarkup(<Probe />);

    expect(result?.report).toBe("ENVELOPE");
    expect(result?.isPending).toBe(false);
    expect(result?.isFetching).toBe(true);
    expect(result?.error?.message).toBe("boom");
    expect(await result?.refetch()).toEqual({ ok: true });
  });

  it("disables options and passes empty params when range is null, and maps missing data to null", () => {
    const select = (res: string) => res;
    expect(reportQueryParams(null)).toEqual({ from: "", to: "" });
    expect(reportQueryOptions(null, select).query.enabled).toBe(false);

    const state: ReportQueryState<string> = {
      data: undefined,
      isPending: true,
      isFetching: false,
      error: null,
      refetch: async () => ({}),
    };
    let result: ReportQueryResult<string> | null = null;
    function Probe(): null {
      result = useReportQuery(state);
      return null;
    }
    renderToStaticMarkup(<Probe />);
    expect(result?.report).toBeNull();
    expect(result?.isPending).toBe(true);
  });
});

describe("printReportDocument", () => {
  const range = makeRange();
  const report = { id: "report-1" };

  it("builds the context, prints A4, and toggles busy state around the print", async () => {
    const busy: boolean[] = [];
    const printed: { doc: PrintDocument; paper: string }[] = [];
    const errors: string[] = [];
    let built: unknown = null;

    await printReportDocument(
      {
        range,
        report,
        isPrinting: false,
        isFetching: false,
        store: { storeName: "Quán A", storeAddress: "1 Đường A", storeHotline: "0900" },
        printedBy: "Lan",
        setPrinting: (value) => busy.push(value),
        build: (context) => {
          built = context;
          return sampleDoc;
        },
      },
      {
        print: async (doc, paper) => {
          printed.push({ doc, paper });
        },
        notifyError: (message) => errors.push(message),
      },
    );

    expect(built).toEqual({
      storeName: "Quán A",
      storeAddress: "1 Đường A",
      storeHotline: "0900",
      periodLabel: range.label,
      printedBy: "Lan",
      report,
    });
    expect(printed).toEqual([{ doc: sampleDoc, paper: "a4" }]);
    expect(busy).toEqual([true, false]);
    expect(errors).toEqual([]);
  });

  it("reports Error messages and falls back for non-Error failures while resetting busy state", async () => {
    const busy: boolean[] = [];
    const errors: string[] = [];

    await printReportDocument(
      {
        range,
        report,
        isPrinting: false,
        isFetching: false,
        store: { storeName: "Quán A" },
        printedBy: "Lan",
        setPrinting: (value) => busy.push(value),
        build: () => sampleDoc,
      },
      {
        print: async () => {
          throw new Error("Máy in mất kết nối");
        },
        notifyError: (message) => errors.push(message),
      },
    );
    expect(errors).toEqual(["Máy in mất kết nối"]);
    expect(busy).toEqual([true, false]);

    busy.length = 0;
    errors.length = 0;
    await printReportDocument(
      {
        range,
        report,
        isPrinting: false,
        isFetching: false,
        store: { storeName: "Quán A" },
        printedBy: "Lan",
        setPrinting: (value) => busy.push(value),
        build: () => sampleDoc,
      },
      {
        print: async () => {
          throw "non-error";
        },
        notifyError: (message) => errors.push(message),
      },
    );
    expect(errors).toEqual(["Không thể in báo cáo. Vui lòng thử lại."]);
    expect(busy).toEqual([true, false]);
  });

  it("no-ops when missing range/report, fetching, or already printing (including concurrent callers)", async () => {
    const events: string[] = [];
    let prints = 0;
    let builds = 0;

    const request = {
      range,
      report,
      isPrinting: false,
      isFetching: false,
      store: { storeName: "Quán A" },
      printedBy: "Lan",
      setPrinting: (value: boolean) => events.push(`printing:${value}`),
      build: () => {
        builds += 1;
        return sampleDoc;
      },
    };
    const { promise: pending, resolve: release } = Promise.withResolvers<void>();
    const deps = {
      print: async () => {
        prints += 1;
        await pending;
      },
      notifyError: () => {},
    };

    await printReportDocument({ ...request, range: null }, deps);
    await printReportDocument({ ...request, report: null }, deps);
    await printReportDocument({ ...request, isFetching: true }, deps);
    await printReportDocument({ ...request, isPrinting: true }, deps);
    expect(prints).toBe(0);
    expect(builds).toBe(0);
    expect(events).toEqual([]);

    const first = printReportDocument(request, deps);
    expect(events).toEqual(["printing:true"]);
    await printReportDocument({ ...request, isPrinting: true }, deps);
    expect(builds).toBe(1);
    release();
    await first;
    expect(prints).toBe(1);
    expect(events).toEqual(["printing:true", "printing:false"]);
  });
});

describe("exportReportFile", () => {
  const range = makeRange();

  it("runs the download, toasts the filename, and resets busy state", async () => {
    const events: boolean[] = [];
    const successes: string[] = [];
    const errors: string[] = [];
    const targets: { range: ResolvedReportRange; target: string }[] = [];

    await exportReportFile(
      {
        range,
        isExporting: false,
        target: "section",
        download: async (r, t) => {
          targets.push({ range: r, target: t });
          return "bao-cao-kho-2026-12-20_2026-12-26.xlsx";
        },
        setExporting: (value) => events.push(value),
      },
      {
        notifySuccess: (message) => successes.push(message),
        notifyError: (message) => errors.push(message),
      },
    );

    expect(targets).toEqual([{ range, target: "section" }]);
    expect(events).toEqual([true, false]);
    expect(successes).toEqual(["Đã tải xuống bao-cao-kho-2026-12-20_2026-12-26.xlsx"]);
    expect(errors).toEqual([]);
  });

  it("toasts mapped Error messages and fallback text, always resetting busy state", async () => {
    const events: boolean[] = [];
    const errors: string[] = [];

    await exportReportFile(
      {
        range,
        isExporting: false,
        target: "all",
        download: async () => {
          throw new Error("Bạn không có quyền xuất báo cáo.");
        },
        setExporting: (value) => events.push(value),
      },
      { notifySuccess: () => {}, notifyError: (message) => errors.push(message) },
    );
    expect(errors).toEqual(["Bạn không có quyền xuất báo cáo."]);
    expect(events).toEqual([true, false]);

    events.length = 0;
    errors.length = 0;
    await exportReportFile(
      {
        range,
        isExporting: false,
        target: "all",
        download: async () => {
          throw "boom";
        },
        setExporting: (value) => events.push(value),
      },
      { notifySuccess: () => {}, notifyError: (message) => errors.push(message) },
    );
    expect(errors).toEqual(["Không thể xuất file Excel. Vui lòng thử lại."]);
    expect(events).toEqual([true, false]);
  });

  it("no-ops when range is null or already exporting", async () => {
    let downloads = 0;
    const events: boolean[] = [];
    const request = {
      range,
      isExporting: false,
      target: "all" as const,
      download: async () => {
        downloads += 1;
        return "x.xlsx";
      },
      setExporting: (value: boolean) => events.push(value),
    };
    await exportReportFile({ ...request, range: null });
    await exportReportFile({ ...request, isExporting: true });
    expect(downloads).toBe(0);
    expect(events).toEqual([]);
  });
});

describe("ReportPageShell", () => {
  const page: ReportPageState = {
    search: { preset: "7d" },
    range: makeRange(),
    rangeError: null,
    view: "chart",
    onSearchChange: () => {},
  };
  const exportConfig: ReportExportConfig = {
    allLabel: "Xuất toàn bộ kỳ (7 sheet)",
    allHint: "Tổng quan",
    sectionLabel: "Xuất tab hiện tại",
    sectionHint: "Tổng quan",
    download: async () => "bao-cao.xlsx",
  };
  const baseQuery = {
    report: { value: 42 },
    isPending: false,
    isFetching: false,
    error: null,
    refetch: () => {},
  };

  it("renders an error alert with a retry button that calls refetch and hides children", () => {
    let refetches = 0;
    const props: ReportPageShellProps<{ value: number }> = {
      page,
      query: {
        ...baseQuery,
        report: null,
        error: new Error("server down"),
        refetch: () => {
          refetches += 1;
        },
      },
      errorMessage: () => "Không tải được báo cáo.",
      exportConfig,
      isPrinting: false,
      isExporting: false,
      onExport: () => {},
      children: () => <p>PANEL_CONTENT</p>,
    };

    const html = renderToStaticMarkup(<ReportPageShell {...props} />);
    expect(html).toContain('role="alert"');
    expect(html).toContain("Không tải được báo cáo.");
    expect(html).toContain("Thử lại");
    expect(html).not.toContain("PANEL_CONTENT");

    const tree = ReportPageShell(props);
    const retry = findButtonByText(tree, "Thử lại");
    expect(retry).not.toBeNull();
    retry?.props.onClick?.();
    expect(refetches).toBe(1);
  });

  it("renders the loading state until the report arrives, and renders children with report and range once loaded", () => {
    const loadingHtml = renderToStaticMarkup(
      <ReportPageShell
        page={page}
        query={{ ...baseQuery, report: null, isPending: true }}
        errorMessage={() => "err"}
        exportConfig={exportConfig}
        isPrinting={false}
        isExporting={false}
        onExport={() => {}}
      >
        {() => <p>PANEL_CONTENT</p>}
      </ReportPageShell>,
    );
    expect(loadingHtml).toContain("Đang tải báo cáo…");
    expect(loadingHtml).not.toContain("PANEL_CONTENT");

    let received: { report: { value: number }; range: ResolvedReportRange } | null = null;
    const loadedHtml = renderToStaticMarkup(
      <ReportPageShell
        page={page}
        query={baseQuery}
        errorMessage={() => "err"}
        exportConfig={exportConfig}
        isPrinting={false}
        isExporting={false}
        onExport={() => {}}
      >
        {(state) => {
          received = state;
          return <p>{`PANEL_${state.report.value}_${state.range.fromKey}`}</p>;
        }}
      </ReportPageShell>,
    );
    expect(loadedHtml).toContain(`PANEL_42_${page.range!.fromKey}`);
    expect(received).not.toBeNull();
  });

  it("renders nothing for children when the custom range is invalid but still shows the toolbar range error", () => {
    const html = renderToStaticMarkup(
      <ReportPageShell
        page={{ ...page, range: null, rangeError: "Ngày bắt đầu phải trước ngày kết thúc." }}
        query={{ ...baseQuery, report: null, isPending: true }}
        errorMessage={() => "err"}
        exportConfig={exportConfig}
        isPrinting={false}
        isExporting={false}
        onExport={() => {}}
      >
        {() => <p>PANEL_CONTENT</p>}
      </ReportPageShell>,
    );
    expect(html).toContain("Ngày bắt đầu phải trước ngày kết thúc.");
    expect(html).not.toContain("Đang tải báo cáo…");
    expect(html).not.toContain("PANEL_CONTENT");
  });

  it("passes print/export busy states to the toolbar and shows busy labels", () => {
    const onPrint = () => {};
    const onExport = () => {};
    const props: ReportPageShellProps<{ value: number }> = {
      page,
      query: baseQuery,
      errorMessage: () => "err",
      exportConfig,
      isPrinting: true,
      isExporting: true,
      onPrint,
      onExport,
      children: () => <p>PANEL_CONTENT</p>,
    };
    const html = renderToStaticMarkup(<ReportPageShell {...props} />);
    expect(html).toContain("Đang chuẩn bị…");
    expect(html).toContain("Đang xuất…");
    expect(html).toMatch(/<button[^>]*disabled=""[^>]*>[\s\S]*?Đang chuẩn bị…/);

    const tree = ReportPageShell(props);
    const toolbar = findElementByType(tree, ReportsToolbar);
    expect(toolbar).not.toBeNull();
    expect(toolbar?.props).toMatchObject({
      isPrinting: true,
      isExporting: true,
      onPrint,
      onExport,
      exportConfig,
    });

    const noPrintHtml = renderToStaticMarkup(
      <ReportPageShell
        page={page}
        query={baseQuery}
        errorMessage={() => "err"}
        exportConfig={exportConfig}
        isPrinting={false}
        isExporting={false}
        onExport={onExport}
      >
        {() => <p>PANEL_CONTENT</p>}
      </ReportPageShell>,
    );
    expect(noPrintHtml).not.toContain("In báo cáo");
  });
});
