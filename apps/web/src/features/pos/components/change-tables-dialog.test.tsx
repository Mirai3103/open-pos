import { describe, expect, it } from "bun:test";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderToString } from "react-dom/server";
import type { SalesServiceSessionResponse } from "@/api/generated/models";
import { ChangeTablesChoices, ChangeTablesDialog } from "./change-tables-dialog";
import type { FloorTable } from "@/features/tables";

const tables: FloorTable[] = [
  { id: "t1", name: "Bàn 1", available: true, occupants: [{ sessionId: "s1", serviceNumber: "012" }], state: "OCCUPIED" },
  { id: "t2", name: "Bàn 2", available: true, occupants: [], state: "FREE" },
  { id: "t3", name: "Bàn 3", available: true, occupants: [{ sessionId: "s9", serviceNumber: "020" }], state: "OCCUPIED" },
  { id: "t4", name: "Bàn 4", available: false, occupants: [], state: "UNAVAILABLE" },
];

function renderDialog(isOpen: boolean, session: SalesServiceSessionResponse | null) {
  return renderToString(
    <QueryClientProvider client={new QueryClient()}>
      <ChangeTablesDialog isOpen={isOpen} session={session} onClose={() => {}} onOpened={() => {}} />
    </QueryClientProvider>,
  );
}

describe("ChangeTablesDialog", () => {
  it("renders nothing when closed", () => {
    expect(renderDialog(false, null)).toBe("");
  });

  it("titles Chọn bàn when there is no session or no tables, and Đổi bàn otherwise, with Save disabled when nothing selected", () => {
    const noSessionHtml = renderDialog(true, null);
    expect(noSessionHtml).toContain("Chọn bàn");
    expect(noSessionHtml).not.toContain("Đổi bàn");
    expect(noSessionHtml).toMatch(/<button[^>]*disabled=""[^>]*>Lưu<\/button>/);

    const noTableSession = { id: "s1", service_mode: "DINE_IN", tables: [] } as SalesServiceSessionResponse;
    const noTableHtml = renderDialog(true, noTableSession);
    expect(noTableHtml).toContain("Chọn bàn");
    expect(noTableHtml).toMatch(/<button[^>]*disabled=""[^>]*>Lưu<\/button>/);

    const withTableSession = {
      id: "s1",
      service_mode: "DINE_IN",
      tables: [{ id: "t1", name: "Bàn 1" }],
    } as SalesServiceSessionResponse;
    const withTableHtml = renderDialog(true, withTableSession);
    expect(withTableHtml).toContain("Đổi bàn");
    expect(withTableHtml).not.toMatch(/<button[^>]*disabled=""[^>]*>Lưu<\/button>/);
  });
});

describe("ChangeTablesChoices", () => {
  it("lists held and available Tables, marks other parties, omits unavailable ones", () => {
    const html = renderToString(
      <ChangeTablesChoices tables={tables} sessionId="s1" currentIds={["t1"]} selected={["t1"]} onToggle={() => {}} />,
    );
    expect(html).toContain("Bàn 1");
    expect(html).not.toContain("#012");
    expect(html).toContain("Bàn 2");
    expect(html).toContain("Bàn 3");
    expect(html).toContain("#020");
    expect(html).not.toContain("Bàn 4");
  });
});
