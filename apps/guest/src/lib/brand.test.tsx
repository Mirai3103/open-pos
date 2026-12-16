import { describe, expect, test } from "bun:test";
import { renderToStaticMarkup } from "react-dom/server";
import { BrandMark } from "@/components/guest-header";
import { BRAND_NAME } from "./brand";

describe("Guest BrandMark", () => {
  test("renders inline monochrome svg by default", () => {
    const html = renderToStaticMarkup(<BrandMark className="w-6 h-6" />);
    expect(html).toContain("<svg");
    expect(html).toContain('fill="currentColor"');
  });

  test("renders img when assetOverride is img", () => {
    const html = renderToStaticMarkup(
      <BrandMark
        className="w-6 h-6"
        assetOverride={{ kind: "img", src: "data:image/png;base64,BBBB" }}
      />,
    );
    expect(html).toContain("<img");
    expect(html).toContain('src="data:image/png;base64,BBBB"');
    expect(html).toContain(`alt="${BRAND_NAME}"`);
  });
});
