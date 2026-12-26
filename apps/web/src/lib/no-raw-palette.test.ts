import { describe, expect, it } from "bun:test";
import { readdirSync, readFileSync, statSync } from "node:fs";
import { join, relative, sep } from "node:path";

/**
 * Colour comes from theme tokens (src/themes/<id>.css), never from Tailwind's raw
 * palette, so the brand can change in one file and success / warning / error
 * keep their meaning. See docs/superpowers/specs/2026-12-04-the-may-coffee-rebrand-design.md §6.2.
 */
const SRC = join(import.meta.dir, "..");

/**
 * The colour utilities the guard checks: the common Tailwind ones, side and
 * logical borders (`border-t-`, `border-x-`, `border-s-`, `border-bs-`, ...)
 * and the scrollbar plugin's thumb / track.
 */
const COLOUR_UTILITY = String.raw`(?:bg|text|border(?:-(?:[xytrblse]|bs|be))?|ring|ring-offset|inset-ring|from|via|to|fill|stroke|outline|divide|placeholder|caret|accent|decoration|shadow|inset-shadow|drop-shadow|text-shadow|scrollbar-thumb|scrollbar-track)`;

/** Tailwind's palettes, including the 4.2 additions (mauve, olive, mist, taupe). */
const PALETTE = "(?:slate|gray|zinc|neutral|stone|mauve|olive|mist|taupe|red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose)";

/** Common CSS named colours; an arbitrary value made of just one of these (`bg-[red]`) is a raw colour. */
const NAMED =
  "(?:white|black|red|orange|yellow|green|blue|purple|pink|brown|gray|grey|silver|maroon|navy|teal|olive|lime|aqua|cyan|magenta|fuchsia|indigo|violet|gold|beige|coral|crimson|salmon|tan|khaki|ivory|tomato|orchid|plum|turquoise|chocolate)";

/** Colour functions that open an arbitrary value, with or without a `color:` type hint. */
const COLOUR_FN = String.raw`(?:rgba?|hsla?|hwb|lab|lch|oklab|oklch)\(`;

/**
 * Raw colour in a colour utility:
 * - a palette shade (`bg-slate-50`) or `white` / `black` (`text-white`, `bg-black/50`);
 * - a palette variable (`bg-(--color-red-500)`, `bg-[var(--color-red-500)]`);
 * - an arbitrary value that starts with a hex or a colour function (`bg-[#abc123]`,
 *   `bg-[color:oklch(...)]`), is one named colour (`bg-[red]`), or carries a hex
 *   anywhere inside (`shadow-[0_0_0_1px_#fff]`).
 * Arbitrary values built from tokens (`bg-[color-mix(in_oklch,var(--secondary),...)]`)
 * and other named CSS colours spelled out in longer expressions are not caught.
 */
const RAW = new RegExp(
  String.raw`\b${COLOUR_UTILITY}-(?:${PALETTE}-\d{2,3}\b|(?:white|black)(?![\w-])|(?:\(|\[var\()--color-(?:${PALETTE}-\d|(?:white|black)\b)|\[(?:color:)?(?:#|${COLOUR_FN}|${NAMED}\])|\[[^\]\s]*#[0-9a-fA-F]{3,8}\b[^\]\s]*\])`,
  "g",
);

const IGNORED = [
  /\.test\.tsx?$/,
  /^routeTree\.gen\.ts$/,
  /^api\/generated\//,
  // QR codes must stay black on white for scanners
  /^components\/vietqr\/vietqr-code\.tsx$/,
];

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

describe("selected state", () => {
  it("is filled with the selected token, not the text colour, so presets can tint it", () => {
    // Only the neutral info toast is meant to look inverted.
    const inverted = sourceFiles(SRC)
      .filter((f) => !/\.test\.tsx?$/.test(f) && /\btext-background\b/.test(readFileSync(f, "utf8")))
      .map((f) => relative(SRC, f).split(sep).join("/"));
    expect(inverted).toEqual(["components/feedback/error-toast.tsx"]);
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
    // Utilities the first widening claimed.
    "inset-ring-slate-200",
    "inset-shadow-black/10",
    "drop-shadow-emerald-500",
    "text-shadow-rose-300",
    "border-y-slate-100",
    "border-r-amber-200",
    "border-s-slate-200",
    "border-e-rose-300",
    "bg-[rgba(0,0,0,0.5)]",
    "bg-[hsl(0,0%,0%)]",
    "bg-[hsla(0,0%,0%,0.5)]",
    "text-[oklch(0.5_0.1_30)]",
    // Logical block borders and the scrollbar plugin.
    "border-bs-slate-200",
    "border-be-rose-300",
    "scrollbar-thumb-slate-300",
    "scrollbar-track-white",
    // Colour functions and the color: type hint.
    "bg-[oklab(0.5_0.1_0.1)]",
    "bg-[lab(50%_40_30)]",
    "bg-[lch(50%_40_30)]",
    "bg-[hwb(0_0%_0%)]",
    "bg-[color:#abc123]",
    "text-[color:rgb(0,0,0)]",
    "bg-[color:oklch(0.5_0.1_30)]",
    // Named colours and hex inside a longer arbitrary value.
    "bg-[red]",
    "text-[white]/80",
    "border-[color:navy]",
    "shadow-[0_0_0_1px_#fff]",
    "ring-[0_0_0_2px_#a1b2c3]",
    // Palette variables.
    "bg-(--color-red-500)",
    "text-(--color-slate-700)",
    "bg-[var(--color-emerald-600)]",
    "border-(--color-white)",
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
    "ring-ring/30",
    "border-border",
    "fill-primary",
    "text-success-foreground",
    "bg-primary-soft",
    "text-shadow-lg",
    "drop-shadow-md",
    "bg-white-soft",
    "bg-[length:200%_100%]",
    "bg-(--primary)",
    "hover:bg-[color-mix(in_oklch,var(--secondary),var(--foreground)_5%)]",
  ])("leaves %s alone", (cls) => {
    expect(matches(`x ${cls} y`)).toEqual([]);
  });
});
