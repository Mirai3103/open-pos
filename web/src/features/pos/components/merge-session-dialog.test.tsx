import { describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import type { SalesServiceSessionResponse } from "@/api/generated/models";
import { formatVND } from "@/lib/utils";
import type { MergeCandidate } from "../lib/session-actions";
import { MergeSessionDialog } from "./merge-session-dialog";

const noop = () => {};

const session = {
  id: "s4",
  state: "ACTIVE",
  service_mode: "DINE_IN",
  service_number: 4,
  tables: [{ id: "t4", name: "Bàn 4" }],
  orders: [{ id: "o1" }],
  checks: [{ id: "c1", state: "OPEN", balance_vnd: 60000 }],
} as SalesServiceSessionResponse;

const bàn3: MergeCandidate = { sessionId: "s3", tableLabel: "Bàn 3", rounds: 2, openTotalVnd: 185000 };
const bàn7: MergeCandidate = { sessionId: "s7", tableLabel: "Bàn 7", rounds: 1, openTotalVnd: 60000 };

function render(props: Partial<Parameters<typeof MergeSessionDialog>[0]> = {}) {
  return renderToString(
    <MergeSessionDialog
      session={session}
      candidates={[bàn3, bàn7]}
      isPending={false}
      onMerge={noop}
      onClose={noop}
      {...props}
    />,
  );
}

describe("MergeSessionDialog", () => {
  it("renders nothing without a Session", () => {
    expect(render({ session: null })).toBe("");
  });

  it("asks which table to join and lists every candidate with its rounds and open bill", () => {
    const html = render();
    expect(html).toContain("Gộp Bàn 4 vào bàn nào?");
    expect(html).toContain(`Bàn 3 · 2 đợt · ${formatVND(185000)}`);
    expect(html).toContain(`Bàn 7 · 1 đợt · ${formatVND(60000)}`);
  });

  it("asks for nothing more until a table is picked", () => {
    const html = render();
    expect(html).not.toContain("Xác nhận gộp");
    expect(html).not.toContain(`(1 đợt · ${formatVND(60000)}) vào`);
  });

  it("shows the guard sentence and Xác nhận gộp once a table is picked", () => {
    const html = render({ initialSelectedId: "s3" });
    expect(html).toContain(`Gộp Bàn 4 (1 đợt · ${formatVND(60000)}) vào Bàn 3 (2 đợt · ${formatVND(185000)})?`);
    expect(html).toContain("Xác nhận gộp");
  });

  it("marks only the picked candidate as pressed", () => {
    const html = render({ initialSelectedId: "s3" });
    expect(html).toMatch(/aria-pressed="true"[^>]*>(?:(?!<\/button>).)*Bàn 3 · 2 đợt/s);
    expect(html).toMatch(/aria-pressed="false"[^>]*>(?:(?!<\/button>).)*Bàn 7 · 1 đợt/s);
  });

  it("ignores a pick that is no longer a candidate", () => {
    const html = render({ initialSelectedId: "gone" });
    expect(html).not.toContain("Xác nhận gộp");
  });

  it("says so when no other table is being served, with no confirm", () => {
    const html = render({ candidates: [] });
    expect(html).toContain("Không có bàn nào khác đang phục vụ");
    expect(html).not.toContain("Xác nhận gộp");
  });

  it("disables everything while pending", () => {
    const html = render({ initialSelectedId: "s3", isPending: true });
    expect(html).toMatch(/<button[^>]*disabled=""[^>]*>(?:(?!<\/button>).)*Đang xử lý/s);
    expect(html).toMatch(/<button[^>]*disabled=""[^>]*>(?:(?!<\/button>).)*Hủy/s);
  });
});
