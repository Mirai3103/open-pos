import { readFileSync } from "node:fs";

export interface ReleaseChangeInput {
  version: string;
  prevReleaseTag: string | null;
  prevReleaseAssets: string[];
  changedFiles: string[];
  forceAll: boolean;
}

export interface ComponentPlan {
  build: boolean;
  version: string;
  reason: string;
}

export interface ReleasePlan {
  prevReleaseTag: string;
  server: ComponentPlan;
  desktop: ComponentPlan;
  launcher: ComponentPlan;
  buildWeb: boolean;
  buildGuest: boolean;
  buildFrontend: boolean;
}

const SERVER_LINUX_AMD64_RE = /^open-pos_(.+)_linux_amd64\.tar\.gz$/;
const SERVER_LINUX_ARM64_RE = /^open-pos_(.+)_linux_arm64\.tar\.gz$/;
const SERVER_WINDOWS_AMD64_RE = /^open-pos_(.+)_windows_amd64\.zip$/;
const DESKTOP_WINDOWS_AMD64_RE = /^open-pos-desktop-setup_(.+)_windows_amd64\.exe$/;
const LAUNCHER_WINDOWS_AMD64_RE = /^open-pos-launcher_(.+)_windows_amd64\.exe$/;

const MARKDOWN_RE = /(^|\/)[^/]+\.md$/i;

function normalizePath(filePath: string): string {
  return filePath.trim().replaceAll("\\", "/").replace(/^\.\//, "");
}

function isMarkdownDoc(filePath: string): boolean {
  return MARKDOWN_RE.test(filePath);
}

function isBrandSharedFile(filePath: string): boolean {
  return (
    filePath === "brand.json" ||
    filePath.startsWith("resources/brand/") ||
    filePath === "scripts/brand-config.ts" ||
    filePath === "scripts/apply-brand.ts"
  );
}

function isFrontendSharedFile(filePath: string): boolean {
  return (
    filePath === "package.json" ||
    filePath === "bun.lock" ||
    filePath === "scripts/vite-brand-plugin.ts"
  );
}

function affectsServer(filePath: string): boolean {
  if (isMarkdownDoc(filePath)) return false;
  return (
    filePath.startsWith("apps/server/") ||
    filePath.startsWith("apps/web/") ||
    filePath.startsWith("apps/guest/") ||
    filePath.startsWith("deploy/release/") ||
    isFrontendSharedFile(filePath) ||
    isBrandSharedFile(filePath)
  );
}

function affectsDesktop(filePath: string): boolean {
  if (isMarkdownDoc(filePath)) return false;
  return (
    filePath.startsWith("apps/desktop/") ||
    filePath.startsWith("apps/web/") ||
    filePath === "scripts/stamp-desktop-version.ts" ||
    isFrontendSharedFile(filePath) ||
    isBrandSharedFile(filePath)
  );
}

function affectsLauncher(filePath: string): boolean {
  if (isMarkdownDoc(filePath)) return false;
  return filePath.startsWith("apps/launcher/") || isBrandSharedFile(filePath);
}

function matchAssetVersion(assets: string[], pattern: RegExp): string | null {
  for (const name of assets) {
    const match = name.match(pattern);
    if (match) return match[1];
  }
  return null;
}

function resolvePrevServerVersion(assets: string[]): string | null {
  const linuxAmd64 = matchAssetVersion(assets, SERVER_LINUX_AMD64_RE);
  const linuxArm64 = matchAssetVersion(assets, SERVER_LINUX_ARM64_RE);
  const winAmd64 = matchAssetVersion(assets, SERVER_WINDOWS_AMD64_RE);
  if (!linuxAmd64 || !linuxArm64 || !winAmd64) return null;
  if (linuxAmd64 !== linuxArm64 || linuxAmd64 !== winAmd64) return null;
  return linuxAmd64;
}

function planComponent(opts: {
  version: string;
  prevReleaseTag: string | null;
  prevAssetVersion: string | null;
  forceAll: boolean;
  matchedFiles: string[];
}): ComponentPlan {
  if (opts.forceAll) {
    return { build: true, version: opts.version, reason: "forced rebuild" };
  }
  if (!opts.prevReleaseTag) {
    return { build: true, version: opts.version, reason: "no previous release" };
  }
  if (opts.matchedFiles.length > 0) {
    const sample = opts.matchedFiles.slice(0, 3).join(", ");
    const suffix = opts.matchedFiles.length > 3 ? ` (+${opts.matchedFiles.length - 3} more)` : "";
    return { build: true, version: opts.version, reason: `changed: ${sample}${suffix}` };
  }
  if (!opts.prevAssetVersion) {
    return {
      build: true,
      version: opts.version,
      reason: `missing asset in ${opts.prevReleaseTag}`,
    };
  }
  return {
    build: false,
    version: opts.prevAssetVersion,
    reason: `unchanged (carried forward from ${opts.prevReleaseTag})`,
  };
}

export function planRelease(input: ReleaseChangeInput): ReleasePlan {
  const normalized = input.changedFiles
    .map(normalizePath)
    .filter((filePath) => filePath.length > 0);

  const prevReleaseTag = input.prevReleaseTag?.trim() || null;

  const server = planComponent({
    version: input.version,
    prevReleaseTag,
    prevAssetVersion: resolvePrevServerVersion(input.prevReleaseAssets),
    forceAll: input.forceAll,
    matchedFiles: normalized.filter(affectsServer),
  });

  const desktop = planComponent({
    version: input.version,
    prevReleaseTag,
    prevAssetVersion: matchAssetVersion(input.prevReleaseAssets, DESKTOP_WINDOWS_AMD64_RE),
    forceAll: input.forceAll,
    matchedFiles: normalized.filter(affectsDesktop),
  });

  const launcher = planComponent({
    version: input.version,
    prevReleaseTag,
    prevAssetVersion: matchAssetVersion(input.prevReleaseAssets, LAUNCHER_WINDOWS_AMD64_RE),
    forceAll: input.forceAll,
    matchedFiles: normalized.filter(affectsLauncher),
  });

  const buildWeb = server.build || desktop.build;
  const buildGuest = server.build;

  return {
    prevReleaseTag: prevReleaseTag ?? "",
    server,
    desktop,
    launcher,
    buildWeb,
    buildGuest,
    buildFrontend: buildWeb || buildGuest,
  };
}

function getArg(args: string[], flag: string): string | undefined {
  const idx = args.indexOf(flag);
  if (idx === -1 || idx + 1 >= args.length) return undefined;
  return args[idx + 1];
}

if (import.meta.main) {
  const args = process.argv.slice(2);
  const version = getArg(args, "--version") ?? "v0.0.0-dev";
  const prevReleaseTag = getArg(args, "--prev-tag") ?? "";
  const prevAssetsJson = getArg(args, "--prev-assets-json") ?? "[]";
  const changedFilesPath = getArg(args, "--changed-files");
  const forceAll = (getArg(args, "--force-all") ?? "false") === "true";

  const prevReleaseAssets = JSON.parse(prevAssetsJson) as string[];
  const changedFiles = changedFilesPath
    ? readFileSync(changedFilesPath, "utf8").split(/\r?\n/)
    : [];

  const plan = planRelease({
    version,
    prevReleaseTag: prevReleaseTag || null,
    prevReleaseAssets,
    changedFiles,
    forceAll,
  });

  console.log(JSON.stringify(plan, null, 2));
}
