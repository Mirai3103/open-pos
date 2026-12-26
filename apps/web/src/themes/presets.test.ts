import { describe, expect, it } from "bun:test";
import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { applyThemePreset, DEFAULT_THEME_PRESET, resolveThemePreset, THEME_PRESETS } from "./presets";

const cssOf = (id: string) => readFileSync(join(import.meta.dir, `${id}.css`), "utf8");

/** The value `--name` has in the preset's light block. */
function lightValue(id: string, name: string): string | undefined {
  const css = cssOf(id);
  const start = css.indexOf(`:root[data-preset="${id}"] {`);
  const body = css.slice(start, css.indexOf("}", start));
  return new RegExp(`--${name}:\\s*([^;]+);`).exec(body)?.[1];
}

describe("theme presets", () => {
  it("offers the default, The MAY, first and every id once", () => {
    const ids = THEME_PRESETS.map((p): string => p.id);
    expect(DEFAULT_THEME_PRESET).toBe("the-may");
    expect(ids[0]).toBe(DEFAULT_THEME_PRESET);
    expect(new Set(ids).size).toBe(ids.length);
  });

  it("falls back to The MAY for an id that is not listed", () => {
    expect(resolveThemePreset("indigo")).toBe("indigo");
    for (const bad of ["gone", "", null, undefined, 3]) expect(resolveThemePreset(bad)).toBe("the-may");
  });

  it("applies a preset through data-preset", () => {
    const root = { dataset: {} as DOMStringMap };
    applyThemePreset("indigo", root);
    expect(root.dataset.preset).toBe("indigo");
  });

  it("lists every CSS file in this folder, and only those", () => {
    const files = readdirSync(import.meta.dir)
      .filter((f) => f.endsWith(".css"))
      .map((f) => f.slice(0, -4));
    expect(files.sort()).toEqual(THEME_PRESETS.map((p): string => p.id).sort());
  });

  it.each(THEME_PRESETS.map((p) => [p.id, p.swatch]))("%s shows its light primary as the swatch", (id, swatch) => {
    expect(lightValue(id, "primary")).toBe(swatch);
  });

  it.each(THEME_PRESETS.map((p) => [p.id]))("%s gives --radius a unit (write 0rem, not 0)", (id) => {
    const radius = /--radius:\s*([^;]+);/g;
    for (const [, value] of cssOf(id).matchAll(radius)) expect(value).toMatch(/^[\d.]+(rem|px)$/);
  });
});
