import { describe, expect, it } from "bun:test";
import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";

/**
 * Corners, shadows and fonts come from theme tokens, so a preset in src/themes
 * can change them. Colours are guarded by no-raw-palette.test.ts.
 */
const SRC = join(import.meta.dir, "..");
const css = readFileSync(join(SRC, "index.css"), "utf8");

/** Corners that ignore `--radius`: bare `rounded` (also per side) and `rounded-[Npx]`. */
const FIXED =
  /(?<![\w-])rounded(?:-(?:[trblse]|[tb][lr]|[se][se]))?(?=[\s"'`])|\brounded(?:-[a-z]+)*-\[[\d.]+(?:px|rem)\]/g;
const STRING = /"[^"\n]*"|'[^'\n]*'|`[^`]*`/g;

const fixedCorners = (code: string) => [...code.matchAll(STRING)].flatMap(([s]) => s.match(FIXED) ?? []);

describe("theme shape", () => {
  it("finds corners that ignore --radius, inside strings only", () => {
    expect(fixedCorners('<p className="px-1 rounded bg-muted" />')).toEqual(["rounded"]);
    expect(fixedCorners('<p className="rounded-t rounded-[6px]" />')).toEqual(["rounded-t", "rounded-[6px]"]);
    expect(fixedCorners('// a rounded box\n<p className="rounded-xl rounded-full rounded-t-lg" />')).toEqual([]);
  });

  it("has no corner that ignores --radius", () => {
    const hits = readdirSync(SRC, { recursive: true, encoding: "utf8" })
      .filter((f) => f.endsWith(".tsx") && !f.endsWith(".test.tsx"))
      .flatMap((f) => fixedCorners(readFileSync(join(SRC, f), "utf8")).map((hit) => `${f} ${hit}`));
    expect(hits).toEqual([]);
  });

  it.each(["xs", "sm", "md", "lg", "xl", "2xl", "3xl", "4xl"])("derives --radius-%s from --radius", (k) => {
    expect(css).toMatch(new RegExp(`--radius-${k}:[^;]*var\\(--radius\\)`));
  });

  it.each(["2xs", "xs", "sm", "md", "lg", "xl", "2xl"])("tints --shadow-%s with --shadow-ink", (k) => {
    expect(css).toMatch(new RegExp(`--shadow-${k}:[^;]*var\\(--shadow-ink\\)`));
  });

  it.each(["card", "card-hover", "modal"])("tints --shadow-%s with --shadow-ink-surface", (k) => {
    expect(css).toMatch(new RegExp(`--shadow-${k}:[^;]*var\\(--shadow-ink-surface\\)`));
  });

  it("keeps the logo in The MAY brand colour in every preset", () => {
    expect(css).toContain("--brand: #4a2310;");
    expect(css).toMatch(/\.dark\s*\{[^}]*--brand: #f3e9dc;/);
    for (const f of readdirSync(join(SRC, "themes")).filter((f) => f.endsWith(".css"))) {
      expect(readFileSync(join(SRC, "themes", f), "utf8")).not.toContain("--brand");
    }
  });

  it("keeps the serif display face to The May Rounded", () => {
    expect(css).toContain("--preset-font-display: var(--preset-font-sans);");
    expect(readFileSync(join(SRC, "themes/the-may-rounded.css"), "utf8")).toContain(
      "--preset-font-display: 'Cormorant Garamond'",
    );
    expect(readFileSync(join(SRC, "themes/the-may-sharp.css"), "utf8")).not.toContain("--preset-font-display");
  });

  it("prints QR cards without on-screen theme colours", () => {
    for (const f of ["table-qr-dialog.tsx", "batch-qr-print-dialog.tsx"]) {
      const code = readFileSync(join(SRC, "features/tables/components", f), "utf8");
      const portal = code.slice(code.indexOf('className="qr-print-portal'));
      expect(portal.match(/\b(?:bg|text|border)-(?:border|foreground|muted|primary|brand|card|background)\b/g) ?? []).toEqual([]);
    }
  });

  it.each(["sans", "heading", "display", "mono"])("takes --font-%s from the preset", (k) => {
    expect(css).toContain(`--font-${k}: var(--preset-font-${k});`);
  });
});
