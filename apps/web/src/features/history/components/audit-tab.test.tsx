import { beforeEach, describe, expect, it } from "bun:test";
import { isRedirect } from "@tanstack/react-router";
import axios from "axios";
import { renderToString } from "react-dom/server";
import type { AuditAuditEventResponse } from "@/api/generated/models";
import { AUDIT_PARAMS_SERIALIZER } from "../api/use-audit-events";
import { Route } from "@/routes/_app/history/audit";
import { useSessionStore } from "@/stores/use-session-store";
import { formatVND } from "@/lib/utils";
import { toAuditEventsParams, toggleArea, type AuditFilters } from "../lib/audit-filters";
import { AuditEventRow } from "./audit-row";
import { AuditTabPanel, type AuditTabPanelProps } from "./audit-tab";

const NOW = new Date("2026-12-13T17:30:00Z");
const FILTERS: AuditFilters = { actorId: "", areas: [], period: "today" };

const EVENT: AuditAuditEventResponse = {
  id: "event-1",
  event_type: "CASH_PAYMENT_RECORDED",
  area: "sales",
  occurred_at: "2026-12-13T09:45:07Z",
  actor: { id: "u-1", display_name: "Lan" },
  service_session_id: "session-1",
  service_number: "K7Q2M9",
  details: {
    applied_amount_vnd: 109000,
    payment_id: "123e4567-e89b-12d3-a456-426614174000",
  },
};

function panel(props: Partial<AuditTabPanelProps> = {}): string {
  return renderToString(
    <AuditTabPanel filters={FILTERS} onFiltersChange={() => {}} rows={[]} status="ready" {...props} />,
  );
}

function thrown(fn: () => void): unknown {
  try {
    fn();
  } catch (error) {
    return error;
  }
  return undefined;
}

function redirectTarget(error: unknown): string | undefined {
  return isRedirect(error) ? (error.options.to as string) : undefined;
}

describe("Nhật ký route", () => {
  beforeEach(() => {
    useSessionStore.setState({ state: "authenticated", capabilities: ["sales.operate"] });
  });

  it("redirects a Cashier without audit.inspect", () => {
    const beforeLoad = Route.options.beforeLoad as unknown as (() => void) | undefined;
    expect(redirectTarget(thrown(() => beforeLoad?.()))).toBe("/no-access");
  });

  it("admits a Manager", () => {
    useSessionStore.setState({ state: "authenticated", capabilities: ["sales.operate", "audit.inspect"] });
    const beforeLoad = Route.options.beforeLoad as unknown as (() => void) | undefined;
    expect(thrown(() => beforeLoad?.())).toBeUndefined();
  });

  it("validates session and number from the search string", () => {
    const validate = Route.options.validateSearch as unknown as
      | ((search: Record<string, unknown>) => Record<string, unknown>)
      | undefined;
    expect(validate?.({ session: "session-1", number: "K7Q2M9", sale: "sale-1" })).toEqual({
      session: "session-1",
      number: "K7Q2M9",
    });
    expect(validate?.({ session: 7, number: null })).toEqual({ session: undefined, number: undefined });
  });
});

describe("Nhật ký filters", () => {
  it("maps selected area chips to repeated area params", () => {
    const areas = toggleArea(toggleArea([], "sales"), "shift");
    expect(areas).toEqual(["sales", "shift"]);
    const params = toAuditEventsParams({ ...FILTERS, areas }, NOW);
    expect(params.area).toEqual(["sales", "shift"]);
    const uri = axios.getUri({ url: "/audit-events", params, ...AUDIT_PARAMS_SERIALIZER });
    expect(uri).toContain("area=sales&area=shift");
    expect(uri).not.toContain("area%5B%5D");
  });

  it("renders a chip per requestable area and marks the selected ones", () => {
    const html = panel({ filters: { ...FILTERS, areas: ["sales", "shift"] } });
    // `&` is HTML-escaped in the server-rendered markup.
    for (const label of [
      "Bán hàng",
      "Ca &amp; quỹ",
      "Pha chế",
      "Thực đơn",
      "Nhân viên",
      "Kho",
      "Bàn",
      "Cửa hàng",
    ]) {
      expect(html).toContain(label);
    }
    expect(html.match(/aria-pressed="true"/g)?.length).toBe(2);
  });

  it("sends the session and no window when arriving from a sale", () => {
    const params = toAuditEventsParams(FILTERS, NOW, "session-1");
    expect(params).toEqual({ service_session_id: "session-1" });
    expect(params.occurred_from).toBeUndefined();
    expect(params.occurred_to).toBeUndefined();
  });

  it("restores the local-day window when the sale chip is removed", () => {
    expect(toAuditEventsParams(FILTERS, NOW)).toEqual({
      occurred_from: "2026-12-13T17:00:00.000Z",
      occurred_to: "2026-12-14T17:00:00.000Z",
    });
    expect(toAuditEventsParams({ ...FILTERS, actorId: "u-1" }, NOW).actor_id).toBe("u-1");
  });

  it("shows a removable Đơn chip and hides the period picker while linked to a sale", () => {
    const html = panel({ session: { id: "session-1", number: "K7Q2M9" } });
    expect(html).toContain("Đơn K7Q2M9");
    expect(html).toContain("Bỏ lọc đơn");
    expect(html).not.toContain('aria-label="Khoảng thời gian"');
  });

  it("shows the period picker when no sale is linked", () => {
    expect(panel()).toContain('aria-label="Khoảng thời gian"');
  });
});

describe("Nhật ký rows", () => {
  it("shows local time, actor, Vietnamese label and bill number", () => {
    const html = renderToString(<AuditEventRow event={EVENT} expanded={false} onToggle={() => {}} />);
    for (const text of ["16:45:07 13/12/2026", "Lan", "Thu tiền mặt", "K7Q2M9"]) {
      expect(html).toContain(text);
    }
    expect(html).not.toContain("Số tiền áp dụng");
  });

  it("expands into labelled details", () => {
    const html = renderToString(<AuditEventRow event={EVENT} expanded onToggle={() => {}} />);
    expect(html).toContain("Số tiền áp dụng");
    expect(html).toContain(formatVND(109000));
    expect(html).toContain('title="123e4567-e89b-12d3-a456-426614174000">123e4567</span>');
  });

  it("offers a copy of the whole id behind a shortened one", () => {
    const html = renderToString(<AuditEventRow event={EVENT} expanded onToggle={() => {}} />);
    expect(html).toContain('aria-label="Sao chép mã 123e4567-e89b-12d3-a456-426614174000"');
    expect(html).not.toContain('aria-label="Sao chép mã 109000"');
  });

  it("falls back to a neutral actor name and hides the number when unlinked", () => {
    const html = renderToString(
      <AuditEventRow
        event={{ ...EVENT, actor: undefined, service_number: undefined, service_session_id: undefined }}
        expanded={false}
        onToggle={() => {}}
      />,
    );
    expect(html).toContain("Không rõ");
    expect(html).not.toContain("K7Q2M9");
  });

  it("names the launcher as the actor of a reset made on the host", () => {
    const row = (details: object) =>
      renderToString(
        <AuditEventRow event={{ ...EVENT, actor: undefined, details }} expanded={false} onToggle={() => {}} />,
      );
    expect(row({ source: "launcher" })).toContain("Launcher trên máy chủ");
    expect(row({ source: "launcher" })).not.toContain("Không rõ");
    expect(row({ source: "other" })).toContain("Không rõ");
  });

  it("lists rows and shows the empty and error states", () => {
    expect(panel({ rows: [EVENT] })).toContain("K7Q2M9");
    expect(panel({ status: "ready" })).toContain("Không có sự kiện phù hợp");
    const errored = panel({ status: "error", errorMessage: "Không tải được nhật ký" });
    expect(errored).toContain("Không tải được nhật ký");
    expect(errored).not.toContain("Không có sự kiện phù hợp");
  });
});
