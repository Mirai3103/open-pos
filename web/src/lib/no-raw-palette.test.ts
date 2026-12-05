import { describe, expect, it } from "bun:test";
import { readdirSync, readFileSync, statSync } from "node:fs";
import { join, relative, sep } from "node:path";

/**
 * Colour comes from theme tokens (src/index.css), never from Tailwind's raw
 * palette, so the brand can change in one file and success / warning / error
 * keep their meaning. See docs/superpowers/specs/2026-12-04-the-may-coffee-rebrand-design.md §6.2.
 */
const SRC = join(import.meta.dir, "..");

const RAW =
  /\b(?:(?:bg|text|border|ring|ring-offset|from|via|to|fill|stroke|outline|divide|placeholder|caret|accent|decoration|shadow)-(?:slate|gray|zinc|neutral|stone|red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose)-\d{2,3}|bg-white|text-white|bg-black)\b/g;

const IGNORED = [/\.test\.tsx?$/, /^routeTree\.gen\.ts$/, /^api\/generated\//];

function sourceFiles(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const full = join(dir, name);
    if (statSync(full).isDirectory()) return sourceFiles(full);
    return /\.tsx?$/.test(name) ? [full] : [];
  });
}

interface Hit {
  file: string;
  line: number;
  match: string;
}

function hits(): Hit[] {
  const out: Hit[] = [];
  for (const full of sourceFiles(SRC)) {
    const file = relative(SRC, full).split(sep).join("/");
    if (IGNORED.some((re) => re.test(file))) continue;
    readFileSync(full, "utf8")
      .split("\n")
      .forEach((text, i) => {
        for (const m of text.matchAll(RAW)) out.push({ file, line: i + 1, match: m[0] });
      });
  }
  return out;
}

describe("raw Tailwind palette classes", () => {
  const all = hits();

  it("are not used anywhere in src", () => {
    expect(all.map((h) => `${h.file}:${h.line} ${h.match}`)).toEqual([]);
  });
});
