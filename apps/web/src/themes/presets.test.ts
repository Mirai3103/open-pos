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
  it("offers the default, The May Rounded, first and every id once", () => {
    const ids = THEME_PRESETS.map((p): string => p.id);
    expect(DEFAULT_THEME_PRESET).toBe("the-may-rounded");
    expect(ids[0]).toBe(DEFAULT_THEME_PRESET);
    expect(new Set(ids).size).toBe(ids.length);
  });

  it("lists every preset with its label", () => {
    expect(THEME_PRESETS.map((p) => [p.id, p.label])).toEqual([
      ["the-may-rounded", "The May Rounded"],
      ["the-may-sharp", "The May Sharp"],
      ["catppuccin", "Catppuccin"],
      ["apple", "Apple"],
    ]);
  });

  it("keeps a preset saved under its old id", () => {
    expect(resolveThemePreset("the-may")).toBe("the-may-rounded");
    expect(resolveThemePreset("indigo")).toBe("the-may-sharp");
  });

  it("falls back to The May Rounded for an id that is not listed", () => {
    expect(resolveThemePreset("the-may-sharp")).toBe("the-may-sharp");
    for (const bad of ["gone", "", null, undefined, 3]) expect(resolveThemePreset(bad)).toBe("the-may-rounded");
  });

  it("gives The May Sharp The May Rounded's colours with square corners and no serif display", () => {
    // Every declaration except comments, selectors, radius and display font.
    const [rounded, sharp] = ["the-may-rounded", "the-may-sharp"].map((id) =>
      cssOf(id)
        .replace(/\/\*[^*]*\*\//g, "")
        .replace(/[^{]*\{/g, "{")
        .replace(/--radius:[^;]+;/g, "")
        .replace(/--preset-font-display:[^;]+;/g, "")
        .replace(/\s+/g, " ")
        .trim(),
    );
    expect(sharp).toBe(rounded);
    expect(lightValue("the-may-sharp", "radius")).toBe("0rem");
    expect(lightValue("the-may-rounded", "radius")).toBe("0.75rem");
    expect(cssOf("the-may-sharp")).not.toContain("--preset-font-display");
  });

  it("applies a preset through data-preset", () => {
    const root = { dataset: {} as DOMStringMap };
    applyThemePreset("the-may-sharp", root);
    expect(root.dataset.preset).toBe("the-may-sharp");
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
