import { describe, expect, it } from "bun:test";
import { existsSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { blend, clampRgb, formatHex, formatHex8, interpolate, parse, wcagContrast, type Color } from "culori";
import { THEME_PRESETS } from "@/themes/presets";

const SRC = join(import.meta.dir, "..");
const baseCss = readFileSync(join(SRC, "index.css"), "utf8");

type Tokens = Record<string, string>;

/** Reads the `--name: value;` declarations of the first block opened by `selector {`. */
function block(css: string, selector: string): Tokens {
  const start = css.indexOf(`${selector} {`);
  if (start < 0) throw new Error(`no ${selector} block`);
  const body = css.slice(start, css.indexOf("}", start));
  return Object.fromEntries([...body.matchAll(/--([\w-]+):\s*([^;]+);/g)].map((m) => [m[1], m[2].trim()]));
}

/** Merges the blocks in the order the browser's cascade applies them to <html>. */
function tokens(id: string, mode: "light" | "dark"): Tokens {
  const file = join(SRC, "themes", `${id}.css`);
  if (!existsSync(file)) throw new Error(`no themes/${id}.css`);
  const css = readFileSync(file, "utf8");
  const light = block(css, `:root[data-preset="${id}"]`);
  const dark = block(css, `.dark[data-preset="${id}"]`);
  return mode === "light"
    ? { ...block(baseCss, ":root"), ...light }
    : { ...block(baseCss, ":root"), ...block(baseCss, ".dark"), ...light, ...dark };
}

/** Computes a colour the way the browser does: var(), color-mix() in oklab, then sRGB. */
function resolve(value: string, t: Tokens = {}): Color {
  const flat = value.replace(/var\(--([\w-]+)\)/g, (_, name: string) => {
    if (!t[name]) throw new Error(`--${name} is not defined`);
    return formatHex8(resolve(t[name], t));
  });
  const mix = /^color-mix\(in oklab, (.+) ([\d.]+)%, (.+)\)$/.exec(flat);
  const color = mix
    ? interpolate([resolve(mix[3]), resolve(mix[1])], "oklab")(Number(mix[2]) / 100)
    : parse(flat);
  if (!color) throw new Error(`cannot read the colour "${value}"`);
  return clampRgb(color);
}

/** Measures the pair as painted: a translucent colour shows what is under it. */
function contrast(t: Tokens, fg: string, bg: string): number {
  const page = resolve("var(--background)", t);
  const surface = blend([page, resolve(`var(--${bg})`, t)]);
  return wcagContrast(blend([surface, resolve(`var(--${fg})`, t)]), surface);
}

const STATUS = ["success", "warning", "info", "destructive"] as const;
const CHART_TOKENS = ["chart-1", "chart-2", "chart-3", "chart-4", "chart-5"] as const;

/** [text token, background token] pairs that the UI renders together (spec §3.4). */
const PAIRS: [string, string][] = [
  ["foreground", "background"],
  ["foreground", "muted"],
  ["card-foreground", "card"],
  ["popover-foreground", "popover"],
  ["muted-foreground", "background"],
  ["muted-foreground", "card"],
  ["muted-foreground", "muted"],
  ["primary-foreground", "primary"],
  ["primary-foreground", "primary-hover"],
  ["primary", "primary-soft"],
  ["primary", "background"],
  ["primary", "card"],
  ["selected-foreground", "selected"],
  // The logo.
  ["brand", "background"],
  ["brand", "card"],
  ["secondary-foreground", "secondary"],
  ["accent-foreground", "accent"],
  ...STATUS.flatMap((s): [string, string][] => [
    [s, `${s}-soft`],
    [s, "background"],
    [s, "card"],
    [s, "muted"],
    [`${s}-foreground`, s],
  ]),
];

const REQUIRED = [...new Set([...PAIRS.flat(), ...CHART_TOKENS, "border", "input", "ring", "brand", "scrim"])];

const THEMES = THEME_PRESETS.flatMap((p) => [[p.id, "light"] as const, [p.id, "dark"] as const]);

describe.each(THEMES)("%s %s", (id, mode) => {
  it("has a readable value for every token", () => {
    const t = tokens(id, mode);
    for (const name of REQUIRED) expect(() => resolve(`var(--${name})`, t)).not.toThrow();
  });

  it.each(PAIRS)(`${id} ${mode}: %s on %s reaches 4.5:1`, (fg, bg) => {
    expect(contrast(tokens(id, mode), fg, bg)).toBeGreaterThanOrEqual(4.5);
  });

  it.each(CHART_TOKENS)(`${id} ${mode}: %s on card reaches 3.0:1 for graphics contrast`, (token) => {
    expect(contrast(tokens(id, mode), token, "card")).toBeGreaterThanOrEqual(3.0);
  });
});

describe("contrast", () => {
  it("matches the WCAG reference values", () => {
    expect(wcagContrast("#000000", "#ffffff")).toBeCloseTo(21, 5);
    expect(wcagContrast("#777777", "#ffffff")).toBeCloseTo(4.48, 2);
  });

  it("measures a translucent colour as it looks over its background", () => {
    const t = { background: "#000000", faint: "oklch(1 0 0 / 15%)", solid: "#ffffff" };
    expect(contrast(t, "solid", "background")).toBeCloseTo(21, 5);
    expect(contrast(t, "faint", "background")).toBeLessThan(2);
    expect(contrast(t, "solid", "faint")).toBeGreaterThan(10);
  });

  it("covers the logo, which is drawn in the brand colour", () => {
    expect(PAIRS).toContainEqual(["brand", "background"]);
    expect(PAIRS).toContainEqual(["brand", "card"]);
  });

  it("reads oklch, var() and color-mix()", () => {
    expect(formatHex(resolve("oklch(1 0 0)"))).toBe("#ffffff");
    expect(formatHex(resolve("color-mix(in oklab, #000000 50%, #000000)"))).toBe("#000000");
    expect(formatHex(resolve("color-mix(in oklab, var(--a) 100%, white)", { a: "#6b3a1e" }))).toBe("#6b3a1e");
  });
});
