import { describe, expect, it } from "bun:test";
import { renderToString } from "react-dom/server";
import { StockToolbar } from "./stock-view";

const noop = () => {};

describe("StockToolbar", () => {
  it("offers search, the kind filter and the retired toggle", () => {
    const html = renderToString(
      <StockToolbar query="" kind="all" showRetired={false} onQuery={noop} onKind={noop} onShowRetired={noop} />,
    );
    for (const text of ["Tìm nguyên liệu…", "Loại:", "Tất cả", "Thô", "Bán thành phẩm", "Hiện NL đã ngưng"]) expect(html).toContain(text);
  });
});
