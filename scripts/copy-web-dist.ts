/**
 * Copies the SPA build (apps/web/dist) into the Go embed directory
 * (apps/server/internal/webui/dist) so `go build` can embed it. go:embed cannot
 * reach outside the Go module, hence the copy.
 *
 * Usage: bun scripts/copy-web-dist.ts   (called by `task build`)
 */
import { cpSync, existsSync, mkdirSync, readdirSync, rmSync } from "node:fs";
import path from "node:path";

const KEEP = ".gitkeep";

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
  const repoRoot = path.resolve(import.meta.dir, "..");
  const src = path.join(repoRoot, "apps", "web", "dist");
  const dest = path.join(repoRoot, "apps", "server", "internal", "webui", "dist");
  syncDist(src, dest);
  console.log(`copied ${src} -> ${dest}`);
}
