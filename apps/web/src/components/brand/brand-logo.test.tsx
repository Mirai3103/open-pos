import { describe, expect, test } from "bun:test";
import { renderToStaticMarkup } from "react-dom/server";
import { BrandLogo } from "./brand-logo";
import { BRAND_NAME } from "@/lib/brand";

describe("BrandLogo", () => {
  test("renders inline monochrome svg by default", () => {
    const html = renderToStaticMarkup(<BrandLogo variant="mark" className="size-8" />);
    expect(html).toContain("<svg");
    expect(html).toContain('fill="currentColor"');
    expect(html).toContain(`aria-label="${BRAND_NAME}"`);
  });

  test("renders img element when asset kind is img", () => {
    const html = renderToStaticMarkup(
      <BrandLogo
        variant="full"
        className="size-12"
        assetOverride={{ kind: "img", src: "data:image/png;base64,AAAA" }}
      />,
    );
    expect(html).toContain("<img");
    expect(html).toContain('src="data:image/png;base64,AAAA"');
    expect(html).toContain(`alt="${BRAND_NAME}"`);
  });
});
