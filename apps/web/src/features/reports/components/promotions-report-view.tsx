import { Fragment, type ReactElement } from "react";
import type { ReportsPromotionsReportResponse } from "@/api/generated/models";
import {
  ReportPageShell,
  useReportPage,
  useReportShell,
} from "@/components/reports/report-page-shell";
import type { ReportViewMode, ResolvedReportRange } from "@/lib/date-range";
import { buildPromotionsReportDocument } from "@/lib/printing/builders/business-report";
import { cn, formatVND } from "@/lib/utils";
import { reportErrorMessage, reportExportConfig, usePromotionsReport } from "../api/use-reports";
import { HorizontalRankChart, type HorizontalRankItem } from "./charts";

const NUM_CELL = "px-4 py-2.5 text-right font-mono tabular-nums text-foreground";

export interface PromotionsReportPanelProps {
  range: ResolvedReportRange;
  report: ReportsPromotionsReportResponse;
  isFetching?: boolean;
  view?: ReportViewMode;
}

/** Pure presentational promotions report panel for unit/SSR tests and the wired route view. */
export function PromotionsReportPanel({
  range: _range,
  report,
  isFetching = false,
  view = "chart",
}: PromotionsReportPanelProps): ReactElement {
  const campaigns = report.campaigns ?? [];
  const manualDiscounts = report.manual_discounts ?? [];
  const totalDiscount = report.total_discount_vnd ?? 0;
  const billCount = report.bill_count ?? 0;

  const campaignItems: HorizontalRankItem[] = campaigns
    .filter((campaign) => (campaign.discount_vnd ?? 0) > 0)
    .map((campaign, index) => ({
      key: campaign.campaign_id ?? `camp-${index}`,
      label: campaign.campaign_name || "—",
      value: campaign.discount_vnd ?? 0,
      tooltipExtras: [{ label: "Số bill", value: String(campaign.bill_count ?? 0) }],
    }));

  const isEmpty = campaigns.length === 0 && manualDiscounts.length === 0;

  return (
    <div className={cn("space-y-4 transition-opacity", isFetching && "opacity-60")}>
      <div className="grid grid-cols-2 gap-3 @3xl/manage:grid-cols-3">
        <div className="rounded-2xl border border-border bg-card p-4 shadow-2xs">
          <div className="text-xs font-semibold text-muted-foreground">Tổng giảm giá</div>
          <div className="mt-1 font-mono text-xl font-bold tabular-nums text-foreground">
            {formatVND(totalDiscount)}
          </div>
        </div>
        <div className="rounded-2xl border border-border bg-card p-4 shadow-2xs">
          <div className="text-xs font-semibold text-muted-foreground">Số bill được giảm</div>
          <div className="mt-1 font-mono text-xl font-bold tabular-nums text-foreground">
            {billCount}
          </div>
        </div>
        <div className="col-span-2 rounded-2xl border border-border bg-card p-4 shadow-2xs @3xl/manage:col-span-1">
          <div className="text-xs font-semibold text-muted-foreground">Chương trình phát sinh</div>
          <div className="mt-1 font-mono text-xl font-bold tabular-nums text-foreground">
            {campaigns.length}
          </div>
        </div>
      </div>

      {isEmpty ? (
        <section className="rounded-2xl border border-border bg-card p-8 text-center shadow-2xs">
          <p className="text-sm text-muted-foreground">
            Không có bill nào được giảm giá trong kỳ này
          </p>
        </section>
      ) : (
        <>
          {campaigns.length > 0 && (
            <>
              {view === "chart" && (
                <HorizontalRankChart
                  title="Tiền giảm theo chương trình"
                  items={campaignItems}
                  valueLabel="Tổng giảm giá"
                  emptyMessage="Không có bill nào được giảm giá trong kỳ này"
                />
              )}

              <section className="space-y-3 rounded-2xl border border-border bg-card p-4 shadow-2xs">
                <h2 className="text-sm font-bold text-foreground">Chi tiết chương trình &amp; khuyến mãi</h2>
                <div className="overflow-x-auto rounded-xl border border-border">
                  <table className="w-full text-left text-sm">
                    <thead className="border-b border-border bg-muted text-xs font-bold text-muted-foreground">
                      <tr>
                        <th className="px-4 py-3">Chương trình / Khuyến mãi</th>
                        <th className="px-4 py-3 text-right">Số bill</th>
                        <th className="px-4 py-3 text-right">Tiền giảm</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-border">
                      {campaigns.map((campaign, cIdx) => {
                        const cKey = campaign.campaign_id ?? `camp-${cIdx}`;
                        const promotions = campaign.promotions ?? [];
                        return (
                          <Fragment key={cKey}>
                            <tr className="bg-muted/25">
                              <td className="px-4 py-2.5 font-bold text-foreground">
                                {campaign.campaign_name || "—"}
                              </td>
                              <td className={cn(NUM_CELL, "font-semibold")}>
                                {campaign.bill_count ?? 0}
                              </td>
                              <td className={cn(NUM_CELL, "font-bold")}>
                                {formatVND(campaign.discount_vnd ?? 0)}
                              </td>
                            </tr>
                            {promotions.map((promo, pIdx) => (
                              <tr key={promo.promotion_id ?? `${cKey}-promo-${pIdx}`} className="text-xs">
                                <td className="py-2 pr-4 pl-9 text-foreground">
                                  ↳ {promo.promotion_name || "—"}
                                </td>
                                <td className="px-4 py-2 text-right font-mono tabular-nums text-muted-foreground">
                                  {promo.bill_count ?? 0}
                                </td>
                                <td className="px-4 py-2 text-right font-mono tabular-nums text-foreground">
                                  {formatVND(promo.discount_vnd ?? 0)}
                                </td>
                              </tr>
                            ))}
                          </Fragment>
                        );
                      })}
                    </tbody>
                    <tfoot className="border-t-2 border-border bg-muted/60 text-xs font-bold">
                      <tr>
                        <td className="px-4 py-3 text-foreground">Tổng cộng</td>
                        <td className={NUM_CELL}>{billCount}</td>
                        <td className={NUM_CELL}>{formatVND(totalDiscount)}</td>
                      </tr>
                    </tfoot>
                  </table>
                </div>
              </section>
            </>
          )}

          {manualDiscounts.length > 0 && (
            <section className="space-y-3 rounded-2xl border border-border bg-card p-4 shadow-2xs">
              <h2 className="text-sm font-bold text-foreground">Giảm tay</h2>
              <div className="overflow-x-auto rounded-xl border border-border">
                <table className="w-full text-left text-sm">
                  <thead className="border-b border-border bg-muted text-xs font-bold text-muted-foreground">
                    <tr>
                      <th className="px-4 py-3">Nhân viên</th>
                      <th className="px-4 py-3 text-right">Số bill</th>
                      <th className="px-4 py-3 text-right">Tiền giảm</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-border">
                    {manualDiscounts.map((row, idx) => (
                      <tr key={row.staff_identity_id ?? `manual-${idx}`}>
                        <td className="px-4 py-2.5 font-semibold text-foreground">
                          {row.display_name?.trim() || "—"}
                        </td>
                        <td className={NUM_CELL}>{row.bill_count ?? 0}</td>
                        <td className={cn(NUM_CELL, "font-bold")}>
                          {formatVND(row.discount_vnd ?? 0)}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </section>
          )}
        </>
      )}
    </div>
  );
}

export function PromotionsReportView(): ReactElement {
  const page = useReportPage("/manage/reports/promotions");
  const query = usePromotionsReport(page.range);
  const shell = useReportShell(page, query, {
    errorMessage: reportErrorMessage,
    exportConfig: reportExportConfig("promotions"),
    buildPrintDocument: (context) => buildPromotionsReportDocument(context),
  });

  return (
    <ReportPageShell {...shell}>
      {({ report, range }) => (
        <PromotionsReportPanel
          range={range}
          report={report}
          isFetching={query.isFetching}
          view={page.view}
        />
      )}
    </ReportPageShell>
  );
}
