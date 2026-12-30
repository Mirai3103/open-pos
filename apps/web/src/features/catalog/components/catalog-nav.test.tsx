import { describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import { CatalogHeader, CatalogPills, parseCatalogView } from "./catalog-nav";

describe("catalog nav", () => {
  it("renders the four pills with counts and marks the active one", () => {
    const html = renderToString(
      <CatalogPills view="groups" counts={{ items: 12, categories: 5, groups: 4 }} onChange={() => {}} />,
    );
    // renderToString escapes "&" as "&amp;".
    for (const label of ["Món &amp; Định giá", "Danh mục món", "Nhóm Topping", "Ma trận Gán Topping"]) {
      expect(html).toContain(label);
    }
    expect(html).toContain("12 món");
    expect(html).toContain("5 danh mục");
    expect(html).toContain("4 nhóm");
    expect(html).toMatch(/aria-pressed="true"[^>]*>[\s\S]*?Nhóm Topping/);
  });

  it("parses the four views and falls back to items", () => {
    for (const v of ["items", "categories", "groups", "linker"]) expect(parseCatalogView(v)).toBe(v);
    expect(parseCatalogView("nope")).toBe("items");
    expect(parseCatalogView(undefined)).toBe("items");
  });

  it("renders the hero with the add button and hides Quầy pha chế unless enabled", () => {
    const off = renderToString(<CatalogHeader canAdd onNewItem={() => {}} />);
    expect(off).toContain("Trung tâm Quản lý Thực đơn &amp; Nhóm Topping");
    expect(off).toContain("+ THÊM MÓN MỚI (Ctrl+N)");
    expect(off).not.toContain("Quầy pha chế");

    const on = renderToString(<CatalogHeader canAdd onNewItem={() => {}} onManageStations={() => {}} />);
    expect(on).toContain("Quầy pha chế");
  });
});
