/**
 * Copies the SPA build (apps/web/dist) into a Go embed directory so
 * `go build` can embed it. go:embed cannot reach outside the Go module, hence
 * the copy. apps/web is the only frontend; the server and the desktop app both
 * embed it.
 *
 * Usage: bun scripts/copy-web-dist.ts [server|desktop]   (default: server)
 *        called by `task build` and the desktop build tasks
 */
import { cpSync, existsSync, mkdirSync, readdirSync, rmSync } from "node:fs";
import path from "node:path";

const KEEP = ".gitkeep";

/** Embed directory of each Go app, relative to the repo root. */
const TARGETS = {
  server: ["apps", "server", "internal", "webui", "dist"],
  desktop: ["apps", "desktop", "frontend", "dist"],
} as const;

export type Target = keyof typeof TARGETS;

export function isTarget(name: string): name is Target {
  return Object.hasOwn(TARGETS, name);
}

/** Absolute embed directory for a target. */
export function destFor(repoRoot: string, target: Target): string {
  return path.join(repoRoot, ...TARGETS[target]);
}

/** Replaces the contents of dest with src, keeping dest/.gitkeep. */
export function syncDist(src: string, dest: string): void {
  if (!existsSync(path.join(src, "index.html"))) {
    throw new Error(`${src} has no index.html: build the web app first (task web:build)`);
  }
  mkdirSync(dest, { recursive: true });
  for (const entry of readdirSync(dest)) {
    if (entry === KEEP) continue;
    rmSync(path.join(dest, entry), { recursive: true, force: true });
  }
  cpSync(src, dest, { recursive: true });
}

if (import.meta.main) {
  const target = process.argv[2] ?? "server";
  if (!isTarget(target)) {
    console.error(`unknown target "${target}": expected one of ${Object.keys(TARGETS).join(", ")}`);
    process.exit(1);
  }
  const repoRoot = path.resolve(import.meta.dir, "..");
  const src = path.join(repoRoot, "apps", "web", "dist");
  const dest = destFor(repoRoot, target);
  syncDist(src, dest);
  console.log(`copied ${src} -> ${dest}`);
}
