/**
 * Copies a frontend SPA build into a Go embed directory so `go build` can
 * embed it. go:embed cannot reach outside the Go module, hence the copy.
 *
 * Usage: bun scripts/copy-web-dist.ts [server|desktop|guest]   (default: server)
 *        called by `task build` and the desktop/guest build tasks
 */
import { cpSync, existsSync, mkdirSync, readdirSync, rmSync } from "node:fs";
import path from "node:path";

const KEEP = ".gitkeep";

/** Source and embed directory of each Go target, relative to the repo root. */
const TARGETS = {
  server: {
    src: ["apps", "web", "dist"],
    dest: ["apps", "server", "internal", "webui", "dist"],
  },
  desktop: {
    src: ["apps", "web", "dist"],
    dest: ["apps", "desktop", "frontend", "dist"],
  },
  guest: {
    src: ["apps", "guest", "dist"],
    dest: ["apps", "server", "internal", "guestui", "dist"],
  },
} as const;

export type Target = keyof typeof TARGETS;

export function isTarget(name: string): name is Target {
  return Object.hasOwn(TARGETS, name);
}

/** Absolute frontend build directory for a target. */
export function srcFor(repoRoot: string, target: Target): string {
  return path.join(repoRoot, ...TARGETS[target].src);
}

/** Absolute embed directory for a target. */
export function destFor(repoRoot: string, target: Target): string {
  return path.join(repoRoot, ...TARGETS[target].dest);
}

/** Replaces the contents of dest with src, keeping dest/.gitkeep. */
export function syncDist(src: string, dest: string): void {
  if (!existsSync(path.join(src, "index.html"))) {
    throw new Error(`${src} has no index.html: build the frontend app first`);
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
  const src = srcFor(repoRoot, target);
  const dest = destFor(repoRoot, target);
  syncDist(src, dest);
  console.log(`copied ${src} -> ${dest}`);
}
