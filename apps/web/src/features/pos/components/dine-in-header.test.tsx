import { describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import type { SalesServiceSessionResponse } from "@/api/generated/models";
import { DineInHeader } from "./dine-in-header";

const session = {
  id: "s4",
  state: "ACTIVE",
  service_mode: "DINE_IN",
  service_number: 4,
  tables: [{ id: "t4", name: "Bàn 4" }],
} as SalesServiceSessionResponse;

const noop = () => {};

describe("DineInHeader", () => {
  it("offers Gộp bàn beside Đổi bàn", () => {
    const html = renderToString(<DineInHeader session={session} onChangeTables={noop} onMerge={noop} onTakeaway={noop} />);
    expect(html).toContain("Đổi bàn");
    expect(html).toContain("Gộp bàn");
    expect(html.indexOf("Đổi bàn")).toBeLessThan(html.indexOf("Gộp bàn"));
  });

  it("keeps the mode switch, the table chip and the service number", () => {
    const html = renderToString(<DineInHeader session={session} onChangeTables={noop} onMerge={noop} onTakeaway={noop} />);
    expect(html).toContain("Mang đi");
    expect(html).toContain('aria-label="Đổi bàn (Bàn 4)"');
    expect(html).toContain("#4 · Khách dùng tại bàn");
  });

  it("keeps room for the caption when merged tables make a long chip", () => {
    const merged = {
      ...session,
      tables: [4, 5, 6, 7, 8].map((n) => ({ id: `t${n}`, name: `Bàn ${n}` })),
    } as SalesServiceSessionResponse;
    const html = renderToString(<DineInHeader session={merged} onChangeTables={noop} onMerge={noop} onTakeaway={noop} />);
    // Without a minimum the caption shrinks to 0px and its text spills over Gộp bàn.
    expect(html).toMatch(/<p class="[^"]*\bmin-w-24\b[^"]*">#4 · Khách dùng tại bàn<\/p>/);
  });
});
