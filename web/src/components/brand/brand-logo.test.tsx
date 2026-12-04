import { describe, expect, it } from "bun:test";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { renderToString } from "react-dom/server";
import { BrandLogo } from "./brand-logo";
import { LOGO_FULL, LOGO_MARK } from "./logo-paths";

const WEB = join(import.meta.dir, "..", "..", "..");
const count = (html: string, needle: string) => html.split(needle).length - 1;

describe("BrandLogo", () => {
  it("renders the full logo as an accessible single-colour image", () => {
    const html = renderToString(<BrandLogo />);
    expect(html).toContain('role="img"');
    expect(html).toContain('aria-label="The MAY Coffee"');
    expect(html).toContain(`viewBox="${LOGO_FULL.viewBox}"`);
    expect(html).toContain('fill="currentColor"');
    expect(html).toContain("text-brand");
    expect(count(html, "<path")).toBe(LOGO_FULL.paths.length);
  });

  it("renders the mark with fewer shapes than the full logo", () => {
    const html = renderToString(<BrandLogo variant="mark" className="size-9" />);
    expect(html).toContain(`viewBox="${LOGO_MARK.viewBox}"`);
    expect(html).toContain("size-9");
    expect(count(html, "<path")).toBe(LOGO_MARK.paths.length);
    // "The" (3 glyphs) and "COFFEE" (6 glyphs) are dropped from the mark.
    expect(LOGO_FULL.paths.length - LOGO_MARK.paths.length).toBe(9);
  });

  it("keeps the A counter open with even-odd filling", () => {
    expect(LOGO_FULL.paths.some((p) => p.fillRule === "evenodd")).toBe(true);
    expect(renderToString(<BrandLogo />)).toContain('fill-rule="evenodd"');
  });
});

describe("logo files", () => {
  const files = ["src/assets/brand/logo-full.svg", "src/assets/brand/logo-mark.svg", "public/favicon.svg"];

  it.each(files)("%s needs no network, font, mask or filter", (file) => {
    const svg = readFileSync(join(WEB, file), "utf8");
    expect(svg).toContain("<path");
    for (const banned of ["<text", "@import", "googleapis", "<filter", "<mask", "Gradient"]) {
      expect(svg).not.toContain(banned);
    }
  });

  it("colours the favicon for light and dark tab bars", () => {
    const svg = readFileSync(join(WEB, "public/favicon.svg"), "utf8");
    expect(svg).toContain("#4a2310");
    expect(svg).toContain("prefers-color-scheme:dark");
    expect(svg).toContain("#f3e9dc");
  });
});
