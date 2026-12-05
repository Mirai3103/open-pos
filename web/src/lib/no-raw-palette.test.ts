import { describe, expect, it } from "bun:test";
import { readdirSync, readFileSync, statSync } from "node:fs";
import { join, relative, sep } from "node:path";

/**
 * Colour comes from theme tokens (src/index.css), never from Tailwind's raw
 * palette, so the brand can change in one file and success / warning / error
 * keep their meaning. See docs/superpowers/specs/2026-12-04-the-may-coffee-rebrand-design.md §6.2.
 */
const SRC = join(import.meta.dir, "..");

/** Every utility that takes a colour, including side borders (`border-t-`, `border-x-`, ...). */
const COLOUR_UTILITY = String.raw`(?:bg|text|border(?:-[xytrblse])?|ring|ring-offset|inset-ring|from|via|to|fill|stroke|outline|divide|placeholder|caret|accent|decoration|shadow|inset-shadow|drop-shadow|text-shadow)`;

/** Tailwind's palettes, including the 4.2 additions (mauve, olive, mist, taupe). */
const PALETTE = "(?:slate|gray|zinc|neutral|stone|mauve|olive|mist|taupe|red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose)";

/** A palette shade, `white` / `black`, or an arbitrary colour value such as `bg-[#abc123]`. */
const RAW = new RegExp(
  String.raw`\b${COLOUR_UTILITY}-(?:(?:${PALETTE}-\d{2,3}|white|black)\b|\[(?:#|rgba?\(|hsla?\(|oklch\()[^\]]*\])`,
  "g",
);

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

describe("raw palette pattern", () => {
  const matches = (text: string) => [...text.matchAll(RAW)].map((m) => m[0]);

  it.each([
    "bg-slate-50",
    "hover:text-emerald-700",
    "border-t-slate-200",
    "border-x-rose-300",
    "border-b-amber-500/40",
    "ring-offset-slate-100",
    "divide-slate-100",
    "outline-sky-500",
    "accent-emerald-600",
    "caret-blue-500",
    "decoration-rose-400",
    "placeholder-slate-400",
    "fill-amber-500",
    "stroke-emerald-500",
    "from-emerald-500",
    "via-teal-500",
    "to-emerald-600",
    "text-white",
    "bg-black/50",
    "border-white/20",
    "fill-black",
    "bg-[#abc123]",
    "text-[#fff]",
    "border-l-[#a1b2c3]/50",
    "bg-[rgb(0,0,0)]",
    "bg-mauve-100",
    "text-olive-700",
    "border-mist-200",
    "ring-taupe-300",
  ])("catches %s", (cls) => {
    expect(matches(`x ${cls} y`)).toHaveLength(1);
  });

  it.each([
    "bg-primary",
    "text-primary-foreground",
    "border-t-border",
    "bg-scrim/50",
    "bg-destructive-soft",
    "whitespace-nowrap",
    "text-whitespace",
    "bg-[var(--primary)]",
    "w-[48px]",
  ])("leaves %s alone", (cls) => {
    expect(matches(`x ${cls} y`)).toEqual([]);
  });
});
