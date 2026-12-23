import { describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import { CategoryNav } from "./category-nav";

const categories = [
  { id: "c1", name: "Cà phê Việt", items: [{ id: "a" }, { id: "b" }] },
  { id: "c2", name: "Trà", items: [{ id: "c" }] },
];

describe("CategoryNav", () => {
  it("lists Tất cả first with the total, then each category with its count", () => {
    const html = renderToString(<CategoryNav categories={categories} selectedId={null} onSelect={() => {}} />);
    expect(html).toContain('aria-label="Danh mục"');
    expect(html).toMatch(/Tất cả<\/span><span[^>]*>3</);
    expect(html).toMatch(/Cà phê Việt<\/span><span[^>]*>2</);
    expect(html.indexOf("Tất cả")).toBeLessThan(html.indexOf("Cà phê Việt"));
  });

  it("marks only the selected category as pressed", () => {
    const html = renderToString(<CategoryNav categories={categories} selectedId="c2" onSelect={() => {}} />);
    expect(html.match(/aria-pressed="true"/g)).toHaveLength(1);
    expect(html).toMatch(/aria-pressed="true"[^>]*>(?:(?!<\/button>).)*Trà/s);
  });
});
