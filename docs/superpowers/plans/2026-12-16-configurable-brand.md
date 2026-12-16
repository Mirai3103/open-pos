# Configurable Build-Time Brand System Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Centralize all build-time store and app branding into a single root `brand.json` (defaulting to **The MAY Coffee** + **Open POS**) with clean-git overrides (`brand.local.json` / `BRAND_CONFIG`) across `web`, `guest`, `server`, `desktop`, `launcher`, seed, and CI.

**Architecture:** Hybrid build-time branding. A shared Bun/TypeScript resolver (`scripts/brand-config.ts`) loads and validates `BRAND_CONFIG` → `brand.local.json` (deep-merged onto `brand.json`) → `brand.json` with smart asset/app fallbacks. `apps/web` and `apps/guest` consume branding via a shared Vite plugin (`scripts/vite-brand-plugin.ts`) with zero tracked-file writes; `apps/server` receives default store identity via `-ldflags` and safely syncs untouched `store_profile` rows on boot; `apps/desktop` (Wails v3) and `apps/launcher` (MyGo v1.0) are synced via an idempotent CLI (`scripts/apply-brand.ts`) that updates static manifests, Windows Task Manager `FileDescription`/exe name, icons, and embedded brand JSON.

**Tech Stack:** Bun + TypeScript, Vite 8, React 19, Go 1.27, Wails v3, MyGo v1.0, Taskfile v3, GitHub Actions.

**Spec:** `docs/superpowers/specs/2026-12-16-configurable-brand-design.md`

## Global Constraints

- Default `brand.json` MUST preserve existing behavior verbatim: `store.name = "The MAY Coffee"`, `store.transferPrefix = "MAY"`, `app.name = "Open POS"`, `app.desktop.description = "Open POS desktop app"`, `app.launcher.name = "Open POS Launcher"`.
- Store validation MUST match PostgreSQL constraints in `000021_create_store_profile.sql`: `store.name` 1–80 trimmed chars; `store.transferPrefix` matches `^[A-Z]{2,5}$`.
- Internal identifiers MUST NOT change: `com.openpos.desktop`, `com.openpos.launcher`, `github.com/Mirai3103/open-pos`, `OPENPOS_*` env vars.
- Running `task brand:sync` against default `brand.json` MUST produce zero `git diff`.
- `bun test` in `apps/web` and `apps/guest` runs without Vite and MUST pass without requiring any pre-generation step.
- Do NOT modify existing SQL migration `000021_create_store_profile.sql`.

---

## File Structure Map

- **Root config & default assets:**
  - Create: `brand.json`, `brand.schema.json`
  - Create: `resources/brand/default/{logo-full.svg,logo-mark.svg,favicon.svg,desktop-icon.png,launcher-icon.png}`
  - Modify: `.gitignore` (add `brand.local.json`)
- **Shared resolver & sync tooling (`scripts/`):**
  - Create: `scripts/brand-config.ts`, `scripts/brand-config.test.ts`
  - Create: `scripts/vite-brand-plugin.ts`, `scripts/vite-brand-plugin.test.ts`
  - Create: `scripts/apply-brand.ts`, `scripts/apply-brand.test.ts`
  - Modify: `scripts/dev-seed.ts`
- **Web & Guest SPAs:**
  - Modify: `apps/web/vite.config.ts`, `apps/web/index.html`, `apps/web/src/lib/brand.ts`, `apps/web/src/components/brand/brand-logo.tsx`, `apps/web/src/features/tables/components/table-qr-dialog.tsx`
  - Delete: `apps/web/public/favicon.svg`, `apps/web/src/components/brand/logo-paths.ts`
  - Create: `apps/web/src/components/brand/brand-logo.test.tsx`
  - Modify: `apps/guest/vite.config.ts`, `apps/guest/index.html`, `apps/guest/src/components/guest-header.tsx`, `apps/guest/src/App.tsx`, `apps/guest/src/components/state-screen.tsx`, `apps/guest/src/components/vietqr-card.tsx`
  - Create: `apps/guest/src/lib/brand.ts`, `apps/guest/src/lib/brand.test.tsx`
- **Server (`apps/server`):**
  - Modify: `apps/server/internal/platform/buildinfo/buildinfo.go`, `apps/server/cmd/api/main.go`
  - Create: `apps/server/internal/store/sync_default.go`, `apps/server/internal/store/sync_default_integration_test.go`
- **Desktop (`apps/desktop`) & Launcher (`apps/launcher`):**
  - Create: `apps/desktop/brand_config.json`, `apps/desktop/brand.go`, `apps/desktop/brand_test.go`
  - Modify: `apps/desktop/main.go`
  - Create: `apps/launcher/internal/brand/brand_config.json`, `apps/launcher/internal/brand/brand.go`, `apps/launcher/internal/brand/brand_test.go`
  - Modify: `apps/launcher/main.go`, `apps/launcher/tray.go`, `apps/launcher/internal/app/coordinator.go`, `apps/launcher/internal/ui/shell.go`
- **Build & CI:**
  - Modify: `Taskfile.yml`, `apps/server/Taskfile.yml`, `apps/desktop/Taskfile.yml`, `apps/launcher/Taskfile.yml`, `.github/workflows/release.yml`

---

### Task 1: Default Brand Assets, `brand.json`, `brand.schema.json` & `scripts/brand-config.ts`

**Files:**
- Create: `resources/brand/default/logo-full.svg`
- Create: `resources/brand/default/logo-mark.svg`
- Create: `resources/brand/default/favicon.svg`
- Create: `resources/brand/default/desktop-icon.png`
- Create: `resources/brand/default/launcher-icon.png`
- Create: `brand.json`
- Create: `brand.schema.json`
- Modify: `.gitignore`
- Create: `scripts/brand-config.ts`
- Test: `scripts/brand-config.test.ts`

**Interfaces:**
- Consumes: `apps/web/src/components/brand/logo-paths.ts`, `apps/web/public/favicon.svg`, `apps/desktop/build/appicon.png`, `apps/launcher/resources/icon.png`
- Produces:
  - `export interface ResolvedBrandConfig` (with `store`, `app`, `assets`, `sources`)
  - `export function resolveBrandConfig(options?: ResolveBrandOptions): ResolvedBrandConfig`
  - `export function getBrandValue(config: ResolvedBrandConfig, dotPath: string): string`

- [ ] **Step 1: Create `resources/brand/default/` assets from existing repo files**

Run a one-shot Bun command to extract `logo-full.svg` and `logo-mark.svg` verbatim from `apps/web/src/components/brand/logo-paths.ts` and copy `favicon.svg`, `desktop-icon.png`, `launcher-icon.png`:

```powershell
New-Item -ItemType Directory -Force -Path resources/brand/default | Out-Null
Copy-Item apps/web/public/favicon.svg resources/brand/default/favicon.svg -Force
Copy-Item apps/desktop/build/appicon.png resources/brand/default/desktop-icon.png -Force
Copy-Item apps/launcher/resources/icon.png resources/brand/default/launcher-icon.png -Force
bun -e '
import { writeFileSync } from "node:fs";
import { LOGO_FULL, LOGO_MARK } from "./apps/web/src/components/brand/logo-paths.ts";
function toSvg(logo: typeof LOGO_FULL): string {
  const paths = logo.paths.map((p) => {
    const attrs = [`d="${p.d}"`];
    if (p.fillRule) attrs.push(`fill-rule="${p.fillRule}"`);
    if (p.transform) attrs.push(`transform="${p.transform}"`);
    return `  <path ${attrs.join(" ")} />`;
  }).join("\n");
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="${logo.viewBox}" fill="currentColor">\n${paths}\n</svg>\n`;
}
writeFileSync("resources/brand/default/logo-full.svg", toSvg(LOGO_FULL), "utf8");
writeFileSync("resources/brand/default/logo-mark.svg", toSvg(LOGO_MARK), "utf8");
'
```

- [ ] **Step 2: Create `brand.json`, `brand.schema.json`, and add `brand.local.json` to `.gitignore`**

Create `brand.json`:
```json
{
  "$schema": "./brand.schema.json",
  "store": {
    "name": "The MAY Coffee",
    "transferPrefix": "MAY"
  },
  "app": {
    "name": "Open POS",
    "companyName": "Open POS",
    "copyright": "(c) 2026, Open POS",
    "desktop": {
      "name": "Open POS",
      "description": "Open POS desktop app",
      "windowTitle": "Open POS"
    },
    "launcher": {
      "name": "Open POS Launcher",
      "description": "Open POS Launcher",
      "windowTitle": "Open POS Launcher"
    }
  },
  "assets": {
    "logoFull": "resources/brand/default/logo-full.svg",
    "logoMark": "resources/brand/default/logo-mark.svg",
    "logoMonochrome": true,
    "favicon": "resources/brand/default/favicon.svg",
    "desktopIcon": "resources/brand/default/desktop-icon.png",
    "launcherIcon": "resources/brand/default/launcher-icon.png"
  }
}
```

Create `brand.schema.json`:
```json
{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "title": "Open POS Brand Configuration",
  "type": "object",
  "properties": {
    "$schema": { "type": "string" },
    "store": {
      "type": "object",
      "properties": {
        "name": { "type": "string", "minLength": 1, "maxLength": 80 },
        "transferPrefix": { "type": "string", "pattern": "^[A-Z]{2,5}$" }
      },
      "additionalProperties": false
    },
    "app": {
      "type": "object",
      "properties": {
        "name": { "type": "string", "minLength": 1, "maxLength": 80 },
        "companyName": { "type": "string", "minLength": 1, "maxLength": 80 },
        "copyright": { "type": "string", "maxLength": 120 },
        "desktop": {
          "type": "object",
          "properties": {
            "name": { "type": "string", "minLength": 1, "maxLength": 80 },
            "description": { "type": "string", "minLength": 1, "maxLength": 120 },
            "windowTitle": { "type": "string", "minLength": 1, "maxLength": 80 }
          },
          "additionalProperties": false
        },
        "launcher": {
          "type": "object",
          "properties": {
            "name": { "type": "string", "minLength": 1, "maxLength": 80 },
            "description": { "type": "string", "minLength": 1, "maxLength": 120 },
            "windowTitle": { "type": "string", "minLength": 1, "maxLength": 80 }
          },
          "additionalProperties": false
        }
      },
      "additionalProperties": false
    },
    "assets": {
      "type": "object",
      "properties": {
        "logoFull": { "type": "string", "minLength": 1 },
        "logoMark": { "type": "string", "minLength": 1 },
        "logoMonochrome": { "type": "boolean" },
        "favicon": { "type": "string", "minLength": 1 },
        "desktopIcon": { "type": "string", "minLength": 1 },
        "launcherIcon": { "type": "string", "minLength": 1 }
      },
      "additionalProperties": false
    }
  },
  "additionalProperties": false
}
```

Add `brand.local.json` to `.gitignore` under `# Environment files`:
```gitignore
# Local brand override (untracked)
brand.local.json
```

- [ ] **Step 3: Write failing tests in `scripts/brand-config.test.ts`**

```ts
import { afterEach, describe, expect, test } from "bun:test";
import { cpSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { getBrandValue, resolveBrandConfig } from "./brand-config";

const REPO_ROOT = resolve(import.meta.dir, "..");
const tempDirs: string[] = [];

function makeTempWorkspace(): string {
  const dir = mkdtempSync(join(tmpdir(), "openpos-brand-test-"));
  tempDirs.push(dir);
  cpSync(join(REPO_ROOT, "brand.json"), join(dir, "brand.json"));
  cpSync(join(REPO_ROOT, "resources/brand/default"), join(dir, "resources/brand/default"), {
    recursive: true,
  });
  return dir;
}

afterEach(() => {
  while (tempDirs.length > 0) {
    const dir = tempDirs.pop()!;
    rmSync(dir, { recursive: true, force: true });
  }
});

describe("resolveBrandConfig", () => {
  test("loads default brand.json from repo root", () => {
    const cfg = resolveBrandConfig({ repoRoot: REPO_ROOT, ignoreLocal: true });
    expect(cfg.store.name).toBe("The MAY Coffee");
    expect(cfg.store.transferPrefix).toBe("MAY");
    expect(cfg.app.name).toBe("Open POS");
    expect(cfg.app.desktop.description).toBe("Open POS desktop app");
    expect(cfg.app.launcher.name).toBe("Open POS Launcher");
    expect(cfg.assets.logoMonochrome).toBe(true);
    expect(cfg.assets.logoFull.endsWith("logo-full.svg")).toBe(true);
    expect(getBrandValue(cfg, "store.name")).toBe("The MAY Coffee");
    expect(getBrandValue(cfg, "app.launcher.name")).toBe("Open POS Launcher");
  });

  test("applies brand.local.json with deep-merge and derived fallbacks", () => {
    const root = makeTempWorkspace();
    writeFileSync(join(root, "custom-logo.png"), Buffer.from([0x89, 0x50, 0x4e, 0x47]));
    writeFileSync(
      join(root, "brand.local.json"),
      JSON.stringify({
        store: { name: "Sun Coffee", transferPrefix: "SUN" },
        app: { name: "Sun POS" },
        assets: { logoFull: "custom-logo.png" },
      }),
    );

    const cfg = resolveBrandConfig({ repoRoot: root, envBrandConfig: "" });
    expect(cfg.store.name).toBe("Sun Coffee");
    expect(cfg.store.transferPrefix).toBe("SUN");
    expect(cfg.app.name).toBe("Sun POS");
    expect(cfg.app.companyName).toBe("Sun POS");
    expect(cfg.app.desktop.name).toBe("Sun POS");
    expect(cfg.app.desktop.description).toBe("Sun POS desktop app");
    expect(cfg.app.launcher.name).toBe("Sun POS Launcher");
    // Single logoFull falls back to logoMark and favicon; PNG disables monochrome.
    expect(cfg.assets.logoFull).toBe(join(root, "custom-logo.png"));
    expect(cfg.assets.logoMark).toBe(join(root, "custom-logo.png"));
    expect(cfg.assets.favicon).toBe(join(root, "custom-logo.png"));
    expect(cfg.assets.logoMonochrome).toBe(false);
  });

  test("BRAND_CONFIG env overrides brand.local.json", () => {
    const root = makeTempWorkspace();
    writeFileSync(join(root, "brand.local.json"), JSON.stringify({ store: { name: "Local Cafe" } }));
    const envFile = join(root, "ci-brand.json");
    writeFileSync(envFile, JSON.stringify({ store: { name: "CI Cafe", transferPrefix: "CIC" } }));

    const cfg = resolveBrandConfig({ repoRoot: root, envBrandConfig: envFile });
    expect(cfg.store.name).toBe("CI Cafe");
    expect(cfg.store.transferPrefix).toBe("CIC");
  });

  test("single desktopIcon falls back to launcherIcon", () => {
    const root = makeTempWorkspace();
    writeFileSync(join(root, "my-icon.png"), Buffer.from([0x89, 0x50, 0x4e, 0x47]));
    writeFileSync(
      join(root, "brand.local.json"),
      JSON.stringify({ assets: { desktopIcon: "my-icon.png" } }),
    );

    const cfg = resolveBrandConfig({ repoRoot: root, envBrandConfig: "" });
    expect(cfg.assets.desktopIcon).toBe(join(root, "my-icon.png"));
    expect(cfg.assets.launcherIcon).toBe(join(root, "my-icon.png"));
  });

  test("fails fast on invalid transferPrefix, missing asset, or non-PNG app icon", () => {
    const root = makeTempWorkspace();
    writeFileSync(
      join(root, "brand.local.json"),
      JSON.stringify({ store: { transferPrefix: "bad-1" } }),
    );
    expect(() => resolveBrandConfig({ repoRoot: root, envBrandConfig: "" })).toThrow(
      /transferPrefix/,
    );

    writeFileSync(
      join(root, "brand.local.json"),
      JSON.stringify({ assets: { logoFull: "does-not-exist.svg" } }),
    );
    expect(() => resolveBrandConfig({ repoRoot: root, envBrandConfig: "" })).toThrow(
      /does-not-exist\.svg/,
    );

    writeFileSync(
      join(root, "brand.local.json"),
      JSON.stringify({ assets: { desktopIcon: "resources/brand/default/logo-mark.svg" } }),
    );
    expect(() => resolveBrandConfig({ repoRoot: root, envBrandConfig: "" })).toThrow(/\.png/i);
  });
});
```

- [ ] **Step 4: Run test to verify it fails**

Run: `bun test scripts/brand-config.test.ts`
Expected: FAIL (`Cannot find module './brand-config'`).

- [ ] **Step 5: Implement `scripts/brand-config.ts`**

```ts
import { existsSync, readFileSync } from "node:fs";
import { dirname, extname, isAbsolute, resolve } from "node:path";

export interface RawBrandConfig {
  $schema?: string;
  store?: {
    name?: string;
    transferPrefix?: string;
  };
  app?: {
    name?: string;
    companyName?: string;
    copyright?: string;
    desktop?: {
      name?: string;
      description?: string;
      windowTitle?: string;
    };
    launcher?: {
      name?: string;
      description?: string;
      windowTitle?: string;
    };
  };
  assets?: {
    logoFull?: string;
    logoMark?: string;
    logoMonochrome?: boolean;
    favicon?: string;
    desktopIcon?: string;
    launcherIcon?: string;
  };
}

export interface ResolvedBrandConfig {
  store: {
    name: string;
    transferPrefix: string;
  };
  app: {
    name: string;
    companyName: string;
    copyright: string;
    desktop: {
      name: string;
      description: string;
      windowTitle: string;
    };
    launcher: {
      name: string;
      description: string;
      windowTitle: string;
    };
  };
  assets: {
    logoFull: string;
    logoMark: string;
    logoMonochrome: boolean;
    favicon: string;
    desktopIcon: string;
    launcherIcon: string;
  };
  sources: string[];
}

export interface ResolveBrandOptions {
  repoRoot?: string;
  envBrandConfig?: string;
  ignoreLocal?: boolean;
}

const DEFAULT_REPO_ROOT = resolve(import.meta.dir, "..");
const LOGO_EXTENSIONS = new Set([".svg", ".png", ".webp", ".jpg", ".jpeg"]);
const FAVICON_EXTENSIONS = new Set([".svg", ".png", ".ico"]);
const TRANSFER_PREFIX_RE = /^[A-Z]{2,5}$/;

function readJsonFile(filePath: string): RawBrandConfig {
  try {
    const text = readFileSync(filePath, "utf8");
    const parsed = JSON.parse(text);
    if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) {
      throw new Error("Root JSON value must be an object");
    }
    return parsed as RawBrandConfig;
  } catch (err) {
    throw new Error(`Failed to read brand config ${filePath}: ${(err as Error).message}`);
  }
}

function resolveAssetPath(
  rawPath: string,
  preferredBaseDir: string,
  repoRoot: string,
  field: string,
): string {
  const candidates = isAbsolute(rawPath)
    ? [rawPath]
    : [resolve(preferredBaseDir, rawPath), resolve(repoRoot, rawPath)];
  for (const candidate of candidates) {
    if (existsSync(candidate)) {
      return candidate;
    }
  }
  throw new Error(
    `Brand asset "${field}" not found: "${rawPath}" (checked ${candidates.join(", ")})`,
  );
}

function validateExt(filePath: string, allowed: Set<string>, field: string): void {
  const ext = extname(filePath).toLowerCase();
  if (!allowed.has(ext)) {
    throw new Error(
      `Brand asset "${field}" (${filePath}) must use one of: ${[...allowed].join(", ")}`,
    );
  }
}

export function resolveBrandConfig(options: ResolveBrandOptions = {}): ResolvedBrandConfig {
  const repoRoot = options.repoRoot ?? DEFAULT_REPO_ROOT;
  const basePath = resolve(repoRoot, "brand.json");
  if (!existsSync(basePath)) {
    throw new Error(`Default brand config not found at ${basePath}`);
  }
  const base = readJsonFile(basePath);
  const sources = [basePath];

  const envPathRaw =
    options.envBrandConfig !== undefined ? options.envBrandConfig : (process.env.BRAND_CONFIG ?? "");
  let overridePath: string | undefined;
  let override: RawBrandConfig = {};

  if (envPathRaw.trim() !== "") {
    const cwdCandidate = resolve(process.cwd(), envPathRaw.trim());
    const rootCandidate = resolve(repoRoot, envPathRaw.trim());
    overridePath = existsSync(cwdCandidate)
      ? cwdCandidate
      : existsSync(rootCandidate)
        ? rootCandidate
        : cwdCandidate;
    if (!existsSync(overridePath)) {
      throw new Error(`BRAND_CONFIG file not found: ${overridePath}`);
    }
    override = readJsonFile(overridePath);
    sources.push(overridePath);
  } else if (!options.ignoreLocal) {
    const localPath = resolve(repoRoot, "brand.local.json");
    if (existsSync(localPath)) {
      overridePath = localPath;
      override = readJsonFile(localPath);
      sources.push(localPath);
    }
  }

  const overrideDir = overridePath ? dirname(overridePath) : repoRoot;

  // Store
  const storeName = (override.store?.name ?? base.store?.name ?? "").trim();
  if (storeName.length < 1 || storeName.length > 80) {
    throw new Error(`store.name must be 1–80 characters (got "${storeName}")`);
  }
  const transferPrefix = (override.store?.transferPrefix ?? base.store?.transferPrefix ?? "").trim();
  if (!TRANSFER_PREFIX_RE.test(transferPrefix)) {
    throw new Error(
      `store.transferPrefix must match ^[A-Z]{2,5}$ (got "${transferPrefix}")`,
    );
  }

  // App metadata with derived defaults when override changes app.name
  const appNameOverridden = override.app?.name !== undefined;
  const appName = (override.app?.name ?? base.app?.name ?? "").trim();
  if (appName.length < 1 || appName.length > 80) {
    throw new Error(`app.name must be 1–80 characters (got "${appName}")`);
  }
  const companyName = (
    override.app?.companyName ??
    (appNameOverridden ? appName : base.app?.companyName ?? appName)
  ).trim();
  const copyright = (
    override.app?.copyright ??
    (appNameOverridden ? `(c) 2026, ${appName}` : base.app?.copyright ?? `(c) 2026, ${appName}`)
  ).trim();

  const desktopName = (
    override.app?.desktop?.name ??
    (appNameOverridden ? appName : base.app?.desktop?.name ?? appName)
  ).trim();
  const desktopDesc = (
    override.app?.desktop?.description ??
    (appNameOverridden ? `${desktopName} desktop app` : base.app?.desktop?.description ?? `${desktopName} desktop app`)
  ).trim();
  const desktopWindowTitle = (
    override.app?.desktop?.windowTitle ??
    (appNameOverridden ? desktopName : base.app?.desktop?.windowTitle ?? desktopName)
  ).trim();

  const launcherName = (
    override.app?.launcher?.name ??
    (appNameOverridden ? `${appName} Launcher` : base.app?.launcher?.name ?? `${appName} Launcher`)
  ).trim();
  const launcherDesc = (
    override.app?.launcher?.description ??
    (appNameOverridden ? launcherName : base.app?.launcher?.description ?? launcherName)
  ).trim();
  const launcherWindowTitle = (
    override.app?.launcher?.windowTitle ??
    (appNameOverridden ? launcherName : base.app?.launcher?.windowTitle ?? launcherName)
  ).trim();

  // Assets with smart cross-fallbacks
  const ovAssets = override.assets ?? {};
  const baseAssets = base.assets ?? {};

  const rawLogoFull = ovAssets.logoFull ?? ovAssets.logoMark ?? baseAssets.logoFull ?? baseAssets.logoMark;
  const rawLogoMark = ovAssets.logoMark ?? ovAssets.logoFull ?? baseAssets.logoMark ?? baseAssets.logoFull;
  if (!rawLogoFull || !rawLogoMark) {
    throw new Error("assets.logoFull or assets.logoMark must be configured");
  }
  const logoFull = resolveAssetPath(
    rawLogoFull,
    ovAssets.logoFull || ovAssets.logoMark ? overrideDir : repoRoot,
    repoRoot,
    "assets.logoFull",
  );
  const logoMark = resolveAssetPath(
    rawLogoMark,
    ovAssets.logoMark || ovAssets.logoFull ? overrideDir : repoRoot,
    repoRoot,
    "assets.logoMark",
  );
  validateExt(logoFull, LOGO_EXTENSIONS, "assets.logoFull");
  validateExt(logoMark, LOGO_EXTENSIONS, "assets.logoMark");

  const logoOverridden = ovAssets.logoFull !== undefined || ovAssets.logoMark !== undefined;
  const rawFavicon = ovAssets.favicon ?? (logoOverridden ? rawLogoMark : baseAssets.favicon ?? rawLogoMark);
  const favicon = resolveAssetPath(
    rawFavicon,
    ovAssets.favicon || logoOverridden ? overrideDir : repoRoot,
    repoRoot,
    "assets.favicon",
  );
  validateExt(favicon, FAVICON_EXTENSIONS, "assets.favicon");

  const rawDesktopIcon =
    ovAssets.desktopIcon ?? ovAssets.launcherIcon ?? baseAssets.desktopIcon ?? baseAssets.launcherIcon;
  const rawLauncherIcon =
    ovAssets.launcherIcon ?? ovAssets.desktopIcon ?? baseAssets.launcherIcon ?? baseAssets.desktopIcon;
  if (!rawDesktopIcon || !rawLauncherIcon) {
    throw new Error("assets.desktopIcon or assets.launcherIcon must be configured");
  }
  const desktopIcon = resolveAssetPath(
    rawDesktopIcon,
    ovAssets.desktopIcon || ovAssets.launcherIcon ? overrideDir : repoRoot,
    repoRoot,
    "assets.desktopIcon",
  );
  const launcherIcon = resolveAssetPath(
    rawLauncherIcon,
    ovAssets.launcherIcon || ovAssets.desktopIcon ? overrideDir : repoRoot,
    repoRoot,
    "assets.launcherIcon",
  );
  validateExt(desktopIcon, new Set([".png"]), "assets.desktopIcon");
  validateExt(launcherIcon, new Set([".png"]), "assets.launcherIcon");

  const bothSvg =
    extname(logoFull).toLowerCase() === ".svg" && extname(logoMark).toLowerCase() === ".svg";
  const requestedMonochrome = ovAssets.logoMonochrome ?? baseAssets.logoMonochrome ?? true;
  const logoMonochrome = bothSvg && requestedMonochrome;

  return {
    store: { name: storeName, transferPrefix },
    app: {
      name: appName,
      companyName,
      copyright,
      desktop: { name: desktopName, description: desktopDesc, windowTitle: desktopWindowTitle },
      launcher: { name: launcherName, description: launcherDesc, windowTitle: launcherWindowTitle },
    },
    assets: {
      logoFull,
      logoMark,
      logoMonochrome,
      favicon,
      desktopIcon,
      launcherIcon,
    },
    sources,
  };
}

export function getBrandValue(config: ResolvedBrandConfig, dotPath: string): string {
  let cur: unknown = config;
  for (const part of dotPath.split(".")) {
    if (cur && typeof cur === "object" && part in cur) {
      cur = (cur as Record<string, unknown>)[part];
    } else {
      throw new Error(`Unknown brand config key: "${dotPath}"`);
    }
  }
  if (typeof cur !== "string" && typeof cur !== "boolean") {
    throw new Error(`Brand config key "${dotPath}" is not a scalar value`);
  }
  return String(cur);
}
```

- [ ] **Step 6: Run tests to verify pass**

Run: `bun test scripts/brand-config.test.ts`
Expected: PASS (all 5 tests green).

- [ ] **Step 7: Commit**

```bash
git add brand.json brand.schema.json .gitignore resources/brand/default scripts/brand-config.ts scripts/brand-config.test.ts
git commit -m "feat(brand): add root brand.json config, default assets, and resolver"
```

---

### Task 2: Shared Vite Brand Plugin (`scripts/vite-brand-plugin.ts`)

**Files:**
- Create: `scripts/vite-brand-plugin.ts`
- Test: `scripts/vite-brand-plugin.test.ts`

**Interfaces:**
- Consumes: `resolveBrandConfig`, `ResolvedBrandConfig` from `./brand-config`
- Produces:
  - `export type BrandLogoAsset = { kind: "svg-inline"; viewBox: string; innerHtml: string } | { kind: "img"; src: string }`
  - `export interface BrandRuntimePayload { storeName: string; appName: string; logoFull: BrandLogoAsset; logoMark: BrandLogoAsset }`
  - `export function buildBrandRuntimePayload(config: ResolvedBrandConfig): BrandRuntimePayload`
  - `export function openPosBrandPlugin(options?: { repoRoot?: string }): Plugin`

- [ ] **Step 1: Write failing tests in `scripts/vite-brand-plugin.test.ts`**

```ts
import { afterEach, describe, expect, test } from "bun:test";
import { cpSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { resolveBrandConfig } from "./brand-config";
import { buildBrandRuntimePayload, transformBrandHtml } from "./vite-brand-plugin";

const REPO_ROOT = resolve(import.meta.dir, "..");
const tempDirs: string[] = [];

function makeTempWorkspace(): string {
  const dir = mkdtempSync(join(tmpdir(), "openpos-vite-brand-"));
  tempDirs.push(dir);
  cpSync(join(REPO_ROOT, "brand.json"), join(dir, "brand.json"));
  cpSync(join(REPO_ROOT, "resources/brand/default"), join(dir, "resources/brand/default"), {
    recursive: true,
  });
  return dir;
}

afterEach(() => {
  while (tempDirs.length > 0) {
    rmSync(tempDirs.pop()!, { recursive: true, force: true });
  }
});

describe("buildBrandRuntimePayload", () => {
  test("extracts svg-inline for default monochrome SVG logos", () => {
    const cfg = resolveBrandConfig({ repoRoot: REPO_ROOT, ignoreLocal: true });
    const payload = buildBrandRuntimePayload(cfg);
    expect(payload.storeName).toBe("The MAY Coffee");
    expect(payload.appName).toBe("Open POS");
    expect(payload.logoFull.kind).toBe("svg-inline");
    expect(payload.logoMark.kind).toBe("svg-inline");
    if (payload.logoMark.kind === "svg-inline") {
      expect(payload.logoMark.viewBox).toContain("446.3");
      expect(payload.logoMark.innerHtml).toContain("<path");
    }
  });

  test("returns img data URI for PNG logo", () => {
    const root = makeTempWorkspace();
    writeFileSync(join(root, "logo.png"), Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a]));
    writeFileSync(
      join(root, "brand.local.json"),
      JSON.stringify({ store: { name: "Roast Lab" }, assets: { logoFull: "logo.png" } }),
    );
    const cfg = resolveBrandConfig({ repoRoot: root, envBrandConfig: "" });
    const payload = buildBrandRuntimePayload(cfg);
    expect(payload.logoFull.kind).toBe("img");
    expect(payload.logoMark.kind).toBe("img");
    if (payload.logoFull.kind === "img") {
      expect(payload.logoFull.src.startsWith("data:image/png;base64,")).toBe(true);
    }
  });

  test("returns img data URI for color SVG when logoMonochrome is false", () => {
    const root = makeTempWorkspace();
    writeFileSync(
      join(root, "brand.local.json"),
      JSON.stringify({ assets: { logoMonochrome: false } }),
    );
    const cfg = resolveBrandConfig({ repoRoot: root, envBrandConfig: "" });
    const payload = buildBrandRuntimePayload(cfg);
    expect(payload.logoFull.kind).toBe("img");
    if (payload.logoFull.kind === "img") {
      expect(payload.logoFull.src.startsWith("data:image/svg+xml;base64,")).toBe(true);
    }
  });

  test("transformBrandHtml updates title and injects favicon link", () => {
    const html = `<!doctype html><html><head><title>Old</title></head><body></body></html>`;
    const out = transformBrandHtml(html, "Sun & Moon Cafe", "/guest/", "favicon.png", "image/png");
    expect(out).toContain("<title>Sun &amp; Moon Cafe</title>");
    expect(out).toContain('<link rel="icon" type="image/png" href="/guest/favicon.png" />');
  });
});
```

- [ ] **Step 2: Run test to verify it fails**

Run: `bun test scripts/vite-brand-plugin.test.ts`
Expected: FAIL (`Cannot find module './vite-brand-plugin'`).

- [ ] **Step 3: Implement `scripts/vite-brand-plugin.ts`**

```ts
import { readFileSync } from "node:fs";
import { extname, resolve } from "node:path";
import type { Plugin } from "vite";
import { resolveBrandConfig, type ResolvedBrandConfig } from "./brand-config";

export type BrandLogoAsset =
  | { kind: "svg-inline"; viewBox: string; innerHtml: string }
  | { kind: "img"; src: string };

export interface BrandRuntimePayload {
  storeName: string;
  appName: string;
  logoFull: BrandLogoAsset;
  logoMark: BrandLogoAsset;
}

const MIME_BY_EXT: Record<string, string> = {
  ".svg": "image/svg+xml",
  ".png": "image/png",
  ".webp": "image/webp",
  ".jpg": "image/jpeg",
  ".jpeg": "image/jpeg",
  ".ico": "image/x-icon",
};

function mimeFor(filePath: string): string {
  return MIME_BY_EXT[extname(filePath).toLowerCase()] ?? "application/octet-stream";
}

function escapeHtml(text: string): string {
  return text
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}

function parseInlineSvg(filePath: string): BrandLogoAsset {
  const raw = readFileSync(filePath, "utf8");
  const openMatch = raw.match(/<svg\b([^>]*)>/i);
  const closeIdx = raw.toLowerCase().lastIndexOf("</svg>");
  if (!openMatch || closeIdx === -1) {
    throw new Error(
      `Invalid SVG file ${filePath}: missing <svg> root element. Provide a valid SVG or set logoMonochrome: false.`,
    );
  }
  const attrs = openMatch[1];
  const viewBoxMatch = attrs.match(/\bviewBox\s*=\s*["']([^"']+)["']/i);
  if (!viewBoxMatch) {
    throw new Error(
      `SVG file ${filePath} is missing a viewBox attribute. Add viewBox or set logoMonochrome: false.`,
    );
  }
  const bodyStart = openMatch.index! + openMatch[0].length;
  const innerHtml = raw.slice(bodyStart, closeIdx).trim();
  return {
    kind: "svg-inline",
    viewBox: viewBoxMatch[1].trim(),
    innerHtml,
  };
}

function toDataUri(filePath: string): BrandLogoAsset {
  const buf = readFileSync(filePath);
  const mime = mimeFor(filePath);
  return {
    kind: "img",
    src: `data:${mime};base64,${buf.toString("base64")}`,
  };
}

function buildLogoAsset(filePath: string, monochrome: boolean): BrandLogoAsset {
  if (monochrome && extname(filePath).toLowerCase() === ".svg") {
    return parseInlineSvg(filePath);
  }
  return toDataUri(filePath);
}

export function buildBrandRuntimePayload(config: ResolvedBrandConfig): BrandRuntimePayload {
  return {
    storeName: config.store.name,
    appName: config.app.name,
    logoFull: buildLogoAsset(config.assets.logoFull, config.assets.logoMonochrome),
    logoMark: buildLogoAsset(config.assets.logoMark, config.assets.logoMonochrome),
  };
}

export function transformBrandHtml(
  html: string,
  storeName: string,
  base: string,
  faviconFileName: string,
  faviconMime: string,
): string {
  const normalizedBase = base.endsWith("/") ? base : `${base}/`;
  const faviconTag = `<link rel="icon" type="${faviconMime}" href="${normalizedBase}${faviconFileName}" />`;
  const withoutOldIcon = html.replace(/<link\b[^>]*rel=["']icon["'][^>]*>\s*/gi, "");
  const withTitle = withoutOldIcon.replace(
    /<title>[\s\S]*?<\/title>/i,
    `<title>${escapeHtml(storeName)}</title>`,
  );
  return withTitle.replace(/<head([^>]*)>/i, `<head$1>\n    ${faviconTag}`);
}

export function openPosBrandPlugin(options: { repoRoot?: string } = {}): Plugin {
  const repoRoot = options.repoRoot ?? resolve(import.meta.dir, "..");
  let brand = resolveBrandConfig({ repoRoot });
  let base = "/";

  const faviconExt = () => extname(brand.assets.favicon).toLowerCase() || ".svg";
  const faviconFileName = () => `favicon${faviconExt()}`;

  return {
    name: "open-pos-brand",
    config() {
      brand = resolveBrandConfig({ repoRoot });
      const payload = buildBrandRuntimePayload(brand);
      return {
        define: {
          __BRAND_CONFIG__: JSON.stringify(payload),
        },
      };
    },
    configResolved(resolved) {
      base = resolved.base || "/";
    },
    transformIndexHtml(html) {
      return transformBrandHtml(
        html,
        brand.store.name,
        base,
        faviconFileName(),
        mimeFor(brand.assets.favicon),
      );
    },
    configureServer(server) {
      const watchPaths = [
        resolve(repoRoot, "brand.json"),
        resolve(repoRoot, "brand.local.json"),
        ...brand.sources,
        brand.assets.logoFull,
        brand.assets.logoMark,
        brand.assets.favicon,
      ];
      for (const p of new Set(watchPaths)) {
        server.watcher.add(p);
      }
      server.watcher.on("change", (changed) => {
        if (watchPaths.some((p) => resolve(p) === resolve(changed))) {
          server.restart();
        }
      });

      server.middlewares.use((req, res, next) => {
        const normalizedBase = base.endsWith("/") ? base : `${base}/`;
        const targetUrl = `${normalizedBase}${faviconFileName()}`;
        const reqPath = (req.url ?? "").split("?")[0];
        if (reqPath === targetUrl) {
          res.setHeader("Content-Type", mimeFor(brand.assets.favicon));
          res.end(readFileSync(brand.assets.favicon));
          return;
        }
        next();
      });
    },
    generateBundle() {
      this.emitFile({
        type: "asset",
        fileName: faviconFileName(),
        source: readFileSync(brand.assets.favicon),
      });
    },
  };
}
```

- [ ] **Step 4: Run tests to verify pass**

Run: `bun test scripts/vite-brand-plugin.test.ts`
Expected: PASS (all 4 tests green).

- [ ] **Step 5: Commit**

```bash
git add scripts/vite-brand-plugin.ts scripts/vite-brand-plugin.test.ts
git commit -m "feat(brand): add shared Vite brand plugin for web and guest SPAs"
```

---

### Task 3: Wire `apps/web` to Brand System

**Files:**
- Modify: `apps/web/vite.config.ts`
- Modify: `apps/web/index.html`
- Delete: `apps/web/public/favicon.svg`
- Delete: `apps/web/src/components/brand/logo-paths.ts`
- Modify: `apps/web/src/lib/brand.ts`
- Modify: `apps/web/src/components/brand/brand-logo.tsx`
- Modify: `apps/web/src/features/tables/components/table-qr-dialog.tsx:547`
- Create: `apps/web/src/components/brand/brand-logo.test.tsx`

**Interfaces:**
- Consumes: `openPosBrandPlugin`, `BrandLogoAsset`, `BrandRuntimePayload` from `../../scripts/vite-brand-plugin`
- Produces: `BRAND_NAME`, `APP_NAME`, `BRAND_LOGOS` from `apps/web/src/lib/brand.ts`; `<BrandLogo variant="full" | "mark" className? />` supporting both `svg-inline` and `img`.

- [ ] **Step 1: Write failing test in `apps/web/src/components/brand/brand-logo.test.tsx`**

```ts
import { describe, expect, test } from "bun:test";
import { renderToStaticMarkup } from "react-dom/server";
import { BrandLogo } from "./brand-logo";
import { BRAND_NAME } from "@/lib/brand";

describe("BrandLogo", () => {
  test("renders inline monochrome svg by default", () => {
    const html = renderToStaticMarkup(<BrandLogo variant="mark" className="size-8" />);
    expect(html).toContain("<svg");
    expect(html).toContain('fill="currentColor"');
    expect(html).toContain(`aria-label="${BRAND_NAME}"`);
  });

  test("renders img element when asset kind is img", () => {
    const html = renderToStaticMarkup(
      <BrandLogo
        variant="full"
        className="size-12"
        assetOverride={{ kind: "img", src: "data:image/png;base64,AAAA" }}
      />,
    );
    expect(html).toContain("<img");
    expect(html).toContain('src="data:image/png;base64,AAAA"');
    expect(html).toContain(`alt="${BRAND_NAME}"`);
  });
});
```

- [ ] **Step 2: Run test to verify it fails**

Run: `bun test apps/web/src/components/brand/brand-logo.test.tsx`
Expected: FAIL (`assetOverride` prop not supported / renders `<svg>` instead of `<img>`).

- [ ] **Step 3: Update `apps/web/src/lib/brand.ts` and `apps/web/src/components/brand/brand-logo.tsx`**

Update `apps/web/src/lib/brand.ts`:
```ts
export type BrandLogoAsset =
  | { kind: "svg-inline"; viewBox: string; innerHtml: string }
  | { kind: "img"; src: string };

export interface BrandRuntimeConfig {
  storeName: string;
  appName: string;
  logoFull: BrandLogoAsset;
  logoMark: BrandLogoAsset;
}

declare const __BRAND_CONFIG__: BrandRuntimeConfig | undefined;

const FALLBACK_BRAND: BrandRuntimeConfig = {
  storeName: "The MAY Coffee",
  appName: "Open POS",
  logoFull: { kind: "svg-inline", viewBox: "0 0 100 100", innerHtml: "" },
  logoMark: { kind: "svg-inline", viewBox: "0 0 100 100", innerHtml: "" },
};

const resolved: BrandRuntimeConfig =
  typeof __BRAND_CONFIG__ !== "undefined" ? __BRAND_CONFIG__ : FALLBACK_BRAND;

/**
 * The brand name: the label of the brand logo artwork, and the fallback
 * store name before the server has answered (see useStoreName).
 */
export const BRAND_NAME = resolved.storeName;

/** The software display name (e.g. "Open POS"). */
export const APP_NAME = resolved.appName;

/** Resolved build-time brand logo assets (full and compact mark). */
export const BRAND_LOGOS = {
  full: resolved.logoFull,
  mark: resolved.logoMark,
} as const;
```

Update `apps/web/src/components/brand/brand-logo.tsx`:
```tsx
import { BRAND_LOGOS, BRAND_NAME, type BrandLogoAsset } from "@/lib/brand";
import { cn } from "@/lib/utils";

export type BrandLogoVariant = "full" | "mark";

/**
 * Brand logo driven by root `brand.json` (via Vite plugin).
 * - Monochrome SVG renders inline with `fill="currentColor"` (inherits `text-brand`).
 * - PNG or color SVG renders as `<img>` preserving original brand colors.
 */
export function BrandLogo({
  variant = "full",
  className,
  assetOverride,
}: {
  variant?: BrandLogoVariant;
  className?: string;
  assetOverride?: BrandLogoAsset;
}) {
  const logo = assetOverride ?? (variant === "full" ? BRAND_LOGOS.full : BRAND_LOGOS.mark);

  if (logo.kind === "img") {
    return (
      <img
        src={logo.src}
        alt={BRAND_NAME}
        className={cn("shrink-0 object-contain", className)}
      />
    );
  }

  return (
    <svg
      xmlns="http://www.w3.org/2000/svg"
      viewBox={logo.viewBox}
      role="img"
      aria-label={BRAND_NAME}
      fill="currentColor"
      className={cn("shrink-0 text-brand", className)}
      dangerouslySetInnerHTML={{ __html: logo.innerHtml }}
    />
  );
}
```

- [ ] **Step 4: Wire `openPosBrandPlugin()`, clean `index.html`, remove `favicon.svg` & `logo-paths.ts`, fix `table-qr-dialog.tsx`**

In `apps/web/vite.config.ts`:
- Import `{ openPosBrandPlugin } from "../../scripts/vite-brand-plugin";`
- Add `openPosBrandPlugin()` to `plugins: [...]`.

In `apps/web/index.html`:
- Remove `<link rel="icon" type="image/svg+xml" href="/favicon.svg" />` (injected by plugin).

In `apps/web/src/features/tables/components/table-qr-dialog.tsx`:
- Import `{ BRAND_NAME } from "@/lib/brand";`
- Replace `storeName.trim() || "The MAY Coffee"` with `storeName.trim() || BRAND_NAME`.

Delete `apps/web/public/favicon.svg` and `apps/web/src/components/brand/logo-paths.ts`.

- [ ] **Step 5: Run `web:test`, `web:lint`, and `web:build`**

Run: `task web:test; task web:lint; task web:build`
Expected: All pass with 0 errors; `apps/web/dist/favicon.svg` exists and `apps/web/dist/index.html` contains `<title>The MAY Coffee</title>`.

- [ ] **Step 6: Commit**

```bash
git add -A apps/web
git commit -m "feat(web): wire Vite brand plugin and configurable BrandLogo"
```

---

### Task 4: Wire `apps/guest` to Brand System

**Files:**
- Modify: `apps/guest/vite.config.ts`
- Create: `apps/guest/src/lib/brand.ts`
- Create: `apps/guest/src/lib/brand.test.tsx`
- Modify: `apps/guest/src/components/guest-header.tsx`
- Modify: `apps/guest/src/App.tsx:251`
- Modify: `apps/guest/src/components/state-screen.tsx:84`
- Modify: `apps/guest/src/components/vietqr-card.tsx:87`

**Interfaces:**
- Consumes: `openPosBrandPlugin` from `../../scripts/vite-brand-plugin`
- Produces: `BRAND_NAME`, `BRAND_LOGO_MARK` from `apps/guest/src/lib/brand.ts`; `BrandMark` (and `MayBrandMark` alias) in `guest-header.tsx`.

- [ ] **Step 1: Write failing test in `apps/guest/src/lib/brand.test.tsx`**

```ts
import { describe, expect, test } from "bun:test";
import { renderToStaticMarkup } from "react-dom/server";
import { BrandMark } from "@/components/guest-header";
import { BRAND_NAME } from "./brand";

describe("Guest BrandMark", () => {
  test("renders inline monochrome svg by default", () => {
    const html = renderToStaticMarkup(<BrandMark className="w-6 h-6" />);
    expect(html).toContain("<svg");
    expect(html).toContain('fill="currentColor"');
  });

  test("renders img when assetOverride is img", () => {
    const html = renderToStaticMarkup(
      <BrandMark
        className="w-6 h-6"
        assetOverride={{ kind: "img", src: "data:image/png;base64,BBBB" }}
      />,
    );
    expect(html).toContain("<img");
    expect(html).toContain('src="data:image/png;base64,BBBB"');
    expect(html).toContain(`alt="${BRAND_NAME}"`);
  });
});
```

- [ ] **Step 2: Run test to verify it fails**

Run: `bun test apps/guest/src/lib/brand.test.tsx`
Expected: FAIL (`Cannot find module './brand'` / `BrandMark` not exported).

- [ ] **Step 3: Create `apps/guest/src/lib/brand.ts` and update `apps/guest/src/components/guest-header.tsx`**

Create `apps/guest/src/lib/brand.ts`:
```ts
export type BrandLogoAsset =
  | { kind: "svg-inline"; viewBox: string; innerHtml: string }
  | { kind: "img"; src: string };

export interface BrandRuntimeConfig {
  storeName: string;
  appName: string;
  logoFull: BrandLogoAsset;
  logoMark: BrandLogoAsset;
}

declare const __BRAND_CONFIG__: BrandRuntimeConfig | undefined;

const FALLBACK_BRAND: BrandRuntimeConfig = {
  storeName: "The MAY Coffee",
  appName: "Open POS",
  logoFull: { kind: "svg-inline", viewBox: "0 0 100 100", innerHtml: "" },
  logoMark: { kind: "svg-inline", viewBox: "0 0 100 100", innerHtml: "" },
};

const resolved: BrandRuntimeConfig =
  typeof __BRAND_CONFIG__ !== "undefined" ? __BRAND_CONFIG__ : FALLBACK_BRAND;

export const BRAND_NAME = resolved.storeName;
export const BRAND_LOGO_MARK = resolved.logoMark;
```

In `apps/guest/src/components/guest-header.tsx`:
- Replace hardcoded SVG paths with:
```tsx
import { BRAND_LOGO_MARK, BRAND_NAME, type BrandLogoAsset } from "@/lib/brand";

export interface BrandMarkProps {
  className?: string;
  assetOverride?: BrandLogoAsset;
}

export function BrandMark({ className = "w-6 h-6", assetOverride }: BrandMarkProps) {
  const logo = assetOverride ?? BRAND_LOGO_MARK;
  if (logo.kind === "img") {
    return (
      <img
        src={logo.src}
        alt={BRAND_NAME}
        className={`shrink-0 object-contain ${className}`}
      />
    );
  }
  return (
    <svg
      xmlns="http://www.w3.org/2000/svg"
      viewBox={logo.viewBox}
      fill="currentColor"
      aria-hidden="true"
      className={`shrink-0 text-primary ${className}`}
      dangerouslySetInnerHTML={{ __html: logo.innerHtml }}
    />
  );
}

/** @deprecated Use BrandMark instead. */
export const MayBrandMark = BrandMark;
```
- Update `<MayBrandMark className="w-6 h-6" />` inside `GuestHeader` to `<BrandMark className="w-6 h-6" />`.

- [ ] **Step 4: Wire `openPosBrandPlugin()` in `apps/guest/vite.config.ts` and replace hardcoded `"The MAY Coffee"` in `App.tsx`, `state-screen.tsx`, `vietqr-card.tsx`**

- `apps/guest/vite.config.ts`: import `{ openPosBrandPlugin } from "../../scripts/vite-brand-plugin";` and add `openPosBrandPlugin()` to `plugins`.
- `apps/guest/src/App.tsx`: `menu.store_name.trim() || BRAND_NAME`.
- `apps/guest/src/components/state-screen.tsx`: `storeName?.trim() || BRAND_NAME`.
- `apps/guest/src/components/vietqr-card.tsx`: `storeName?.trim() || BRAND_NAME`.

- [ ] **Step 5: Run `guest:test`, `guest:lint`, and `guest:build`**

Run: `task guest:test; task guest:lint; task guest:build`
Expected: All pass; `apps/guest/dist/favicon.svg` exists and `apps/guest/dist/index.html` contains `<link rel="icon" type="image/svg+xml" href="/guest/favicon.svg" />`.

- [ ] **Step 6: Commit**

```bash
git add -A apps/guest
git commit -m "feat(guest): wire Vite brand plugin and configurable BrandMark"
```

---

### Task 5: Server Build-Time Brand Defaults & `scripts/dev-seed.ts`

**Files:**
- Modify: `apps/server/internal/platform/buildinfo/buildinfo.go`
- Create: `apps/server/internal/store/sync_default.go`
- Create: `apps/server/internal/store/sync_default_integration_test.go`
- Modify: `apps/server/cmd/api/main.go:96-110`
- Modify: `scripts/dev-seed.ts:110-120`

**Interfaces:**
- Consumes: `resolveBrandConfig` in `scripts/dev-seed.ts`
- Produces:
  - `buildinfo.DefaultStoreName`, `buildinfo.DefaultTransferPrefix`
  - `store.SyncDefaultProfile(ctx context.Context, db *sql.DB, storeName, transferPrefix string) error`

- [ ] **Step 1: Add `DefaultStoreName` and `DefaultTransferPrefix` to `apps/server/internal/platform/buildinfo/buildinfo.go`**

```go
package buildinfo

import "fmt"

// Injected at build time via -ldflags "-X .../buildinfo.<Field>=...".
var (
	Version               = "dev"
	Commit                = "unknown"
	BuildTime             = "unknown"
	DefaultStoreName      = "The MAY Coffee"
	DefaultTransferPrefix = "MAY"
)

// Summary returns the human-readable single-line build identity for CLI --version.
func Summary() string {
	return fmt.Sprintf("open-pos %s (commit %s, built %s)", Version, Commit, BuildTime)
}
```

- [ ] **Step 2: Write failing integration test in `apps/server/internal/store/sync_default_integration_test.go`**

```go
//go:build integration

package store_test

import (
	"context"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/store"
	"github.com/stretchr/testify/require"
)

func TestSyncDefaultProfile(t *testing.T) {
	ctx := context.Background()

	// Fresh migrated row has updated_by_staff_identity_id = NULL -> updated.
	err := store.SyncDefaultProfile(ctx, storeTestDB, "Sun Coffee", "SUN")
	require.NoError(t, err)

	var name, prefix string
	err = storeTestDB.QueryRowContext(ctx,
		`SELECT store_name, transfer_prefix FROM store_profile WHERE id = 1`).
		Scan(&name, &prefix)
	require.NoError(t, err)
	require.Equal(t, "Sun Coffee", name)
	require.Equal(t, "SUN", prefix)

	// Once a staff member updates store_profile, startup sync must NOT overwrite it.
	staffID := seedManagerStaff(t, storeTestDB)
	_, err = storeTestDB.ExecContext(ctx,
		`UPDATE store_profile SET store_name = 'Custom Cafe', transfer_prefix = 'CST', updated_by_staff_identity_id = $1 WHERE id = 1`,
		staffID)
	require.NoError(t, err)

	err = store.SyncDefaultProfile(ctx, storeTestDB, "Another Brand", "OTH")
	require.NoError(t, err)

	err = storeTestDB.QueryRowContext(ctx,
		`SELECT store_name, transfer_prefix FROM store_profile WHERE id = 1`).
		Scan(&name, &prefix)
	require.NoError(t, err)
	require.Equal(t, "Custom Cafe", name)
	require.Equal(t, "CST", prefix)
}
```
*(Note: check the existing helper in `apps/server/internal/store/store_integration_test.go` for seeding a staff identity / getting a test DB pool and match its exact helper name.)*

- [ ] **Step 3: Implement `apps/server/internal/store/sync_default.go` and call it in `apps/server/cmd/api/main.go`**

Create `apps/server/internal/store/sync_default.go`:
```go
package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// SyncDefaultProfile applies the build-time brand store name and transfer prefix
// to the singleton store_profile row ONLY while it has never been edited by a
// staff member (updated_by_staff_identity_id IS NULL).
func SyncDefaultProfile(ctx context.Context, db *sql.DB, storeName, transferPrefix string) error {
	name := strings.TrimSpace(storeName)
	prefix := strings.TrimSpace(transferPrefix)
	if name == "" || prefix == "" {
		return nil
	}
	_, err := db.ExecContext(ctx,
		`UPDATE store_profile
		 SET store_name = $1, transfer_prefix = $2
		 WHERE id = 1 AND updated_by_staff_identity_id IS NULL`,
		name, prefix,
	)
	if err != nil {
		return fmt.Errorf("sync default store profile: %w", err)
	}
	return nil
}
```

In `apps/server/cmd/api/main.go`, right after `database.Open(dbCtx, cfg.DatabaseURL)`:
```go
	if err := store.SyncDefaultProfile(dbCtx, db, buildinfo.DefaultStoreName, buildinfo.DefaultTransferPrefix); err != nil {
		return fmt.Errorf("sync default store profile: %w", err)
	}
```

- [ ] **Step 4: Update `scripts/dev-seed.ts` to read brand defaults from `resolveBrandConfig()`**

In `scripts/dev-seed.ts`, import `{ resolveBrandConfig } from "./brand-config";`, resolve `const brand = resolveBrandConfig();`, and replace the hardcoded `'The MAY Coffee', 'MAY'` SQL literals with escaped values from `brand.store.name` and `brand.store.transferPrefix`.

- [ ] **Step 5: Run server checks & tests**

Run: `task server:check`
Expected: PASS (`fmt`, `vet`, `lint`, `test` all green).

- [ ] **Step 6: Commit**

```bash
git add apps/server/internal/platform/buildinfo/buildinfo.go apps/server/internal/store/sync_default.go apps/server/internal/store/sync_default_integration_test.go apps/server/cmd/api/main.go scripts/dev-seed.ts
git commit -m "feat(server): inject build-time brand defaults for store_profile and dev-seed"
```

---

### Task 6: Sync Script (`scripts/apply-brand.ts`) for Desktop & Launcher

**Files:**
- Create: `scripts/apply-brand.ts`
- Test: `scripts/apply-brand.test.ts`

**Interfaces:**
- Consumes: `resolveBrandConfig`, `getBrandValue`, `ResolvedBrandConfig` from `./brand-config`
- Produces:
  - `export function applyBrand(options?: { repoRoot?: string; check?: boolean; reset?: boolean; envBrandConfig?: string }): { changed: string[] }`
  - CLI modes:
    - `bun run scripts/apply-brand.ts` (sync)
    - `bun run scripts/apply-brand.ts --check` (exits 1 with diff list if out of sync)
    - `bun run scripts/apply-brand.ts --reset` (syncs from default `brand.json`, ignoring `brand.local.json` and `BRAND_CONFIG`)
    - `bun run scripts/apply-brand.ts --print <dot.path>` (prints single resolved config value for Taskfile/CI)

- [ ] **Step 1: Write failing tests in `scripts/apply-brand.test.ts`**

```ts
import { afterEach, describe, expect, test } from "bun:test";
import { cpSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { applyBrand } from "./apply-brand";

const REPO_ROOT = resolve(import.meta.dir, "..");
const tempDirs: string[] = [];

function makeTempRepo(): string {
  const dir = mkdtempSync(join(tmpdir(), "openpos-apply-brand-"));
  tempDirs.push(dir);
  const copy = (rel: string) => {
    const dst = join(dir, rel);
    mkdirSync(resolve(dst, ".."), { recursive: true });
    cpSync(join(REPO_ROOT, rel), dst, { recursive: true });
  };
  copy("brand.json");
  copy("resources/brand/default");
  copy("apps/desktop/build/windows/info.json");
  copy("apps/desktop/build/config.yml");
  copy("apps/desktop/build/windows/nsis/wails_tools.nsh");
  copy("apps/desktop/build/appicon.png");
  copy("apps/launcher/mygo.json");
  copy("apps/launcher/resources/icon.png");
  mkdirSync(join(dir, "apps/launcher/internal/brand"), { recursive: true });
  return dir;
}

afterEach(() => {
  while (tempDirs.length > 0) {
    rmSync(tempDirs.pop()!, { recursive: true, force: true });
  }
});

describe("applyBrand", () => {
  test("syncs custom brand into desktop and launcher manifests, icons, and embedded json", () => {
    const root = makeTempRepo();
    const fakePng = Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x01, 0x02]);
    writeFileSync(join(root, "custom-icon.png"), fakePng);
    writeFileSync(
      join(root, "brand.local.json"),
      JSON.stringify({
        store: { name: "Sun Coffee", transferPrefix: "SUN" },
        app: {
          name: "Sun POS",
          desktop: { description: "Sun POS Terminal" },
          launcher: { name: "Sun POS Launcher" },
        },
        assets: { desktopIcon: "custom-icon.png" },
      }),
    );

    const res = applyBrand({ repoRoot: root, envBrandConfig: "" });
    expect(res.changed.length).toBeGreaterThan(0);

    const info = JSON.parse(readFileSync(join(root, "apps/desktop/build/windows/info.json"), "utf8"));
    expect(info.info["0409"].FileDescription).toBe("Sun POS Terminal");
    expect(info.info["0409"].ProductName).toBe("Sun POS");
    expect(info.info["0409"].CompanyName).toBe("Sun POS");

    const mygo = JSON.parse(readFileSync(join(root, "apps/launcher/mygo.json"), "utf8"));
    expect(mygo.name).toBe("Sun POS Launcher");
    expect(mygo.identifier).toBe("com.openpos.launcher");

    const wailsCfg = readFileSync(join(root, "apps/desktop/build/config.yml"), "utf8");
    expect(wailsCfg).toContain('productName: "Sun POS"');
    expect(wailsCfg).toContain('productIdentifier: "com.openpos.desktop"');

    const nsh = readFileSync(join(root, "apps/desktop/build/windows/nsis/wails_tools.nsh"), "utf8");
    expect(nsh).toContain('!define INFO_PRODUCTNAME "Sun POS"');

    expect(readFileSync(join(root, "apps/desktop/build/appicon.png"))).toEqual(fakePng);
    expect(readFileSync(join(root, "apps/launcher/resources/icon.png"))).toEqual(fakePng);

    // Second run is idempotent and --check passes
    const res2 = applyBrand({ repoRoot: root, envBrandConfig: "" });
    expect(res2.changed).toEqual([]);
    const check = applyBrand({ repoRoot: root, check: true, envBrandConfig: "" });
    expect(check.changed).toEqual([]);
  });

  test("--check reports out-of-sync files without modifying them", () => {
    const root = makeTempRepo();
    writeFileSync(
      join(root, "brand.local.json"),
      JSON.stringify({ app: { name: "Other POS" } }),
    );
    const check = applyBrand({ repoRoot: root, check: true, envBrandConfig: "" });
    expect(check.changed.length).toBeGreaterThan(0);
    const mygo = JSON.parse(readFileSync(join(root, "apps/launcher/mygo.json"), "utf8"));
    expect(mygo.name).toBe("Open POS Launcher");
  });
});
```

- [ ] **Step 2: Run test to verify it fails**

Run: `bun test scripts/apply-brand.test.ts`
Expected: FAIL (`Cannot find module './apply-brand'`).

- [ ] **Step 3: Implement `scripts/apply-brand.ts`**

```ts
import { existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { dirname, relative, resolve } from "node:path";
import { getBrandValue, resolveBrandConfig } from "./brand-config";

export interface ApplyBrandOptions {
  repoRoot?: string;
  check?: boolean;
  reset?: boolean;
  envBrandConfig?: string;
}

function syncTextFile(
  filePath: string,
  nextContent: string,
  check: boolean,
  changed: string[],
  repoRoot: string,
): void {
  const prev = existsSync(filePath) ? readFileSync(filePath, "utf8") : undefined;
  if (prev === nextContent) return;
  changed.push(relative(repoRoot, filePath).replaceAll("\\", "/"));
  if (!check) {
    mkdirSync(dirname(filePath), { recursive: true });
    writeFileSync(filePath, nextContent, "utf8");
  }
}

function syncBinaryFile(
  filePath: string,
  sourcePath: string,
  check: boolean,
  changed: string[],
  repoRoot: string,
): void {
  const nextBuf = readFileSync(sourcePath);
  const prevBuf = existsSync(filePath) ? readFileSync(filePath) : undefined;
  if (prevBuf && prevBuf.equals(nextBuf)) return;
  changed.push(relative(repoRoot, filePath).replaceAll("\\", "/"));
  if (!check) {
    mkdirSync(dirname(filePath), { recursive: true });
    writeFileSync(filePath, nextBuf);
  }
}

function escapeYamlQuoted(val: string): string {
  return val.replaceAll("\\", "\\\\").replaceAll('"', '\\"');
}

function escapeNsisQuoted(val: string): string {
  return val.replaceAll('"', '$\\"');
}

export function applyBrand(options: ApplyBrandOptions = {}): { changed: string[] } {
  const repoRoot = options.repoRoot ?? resolve(import.meta.dir, "..");
  const check = options.check ?? false;
  const brand = resolveBrandConfig({
    repoRoot,
    envBrandConfig: options.reset ? "" : options.envBrandConfig,
    ignoreLocal: options.reset ?? false,
  });

  const changed: string[] = [];

  // 1. apps/desktop/build/windows/info.json (Windows Task Manager FileDescription & PE metadata)
  const infoPath = resolve(repoRoot, "apps/desktop/build/windows/info.json");
  const infoJson = JSON.parse(readFileSync(infoPath, "utf8")) as {
    fixed: { file_version: string; product_version: string };
    info: Record<
      string,
      {
        FileVersion: string;
        ProductVersion: string;
        CompanyName: string;
        FileDescription: string;
        LegalCopyright: string;
        ProductName: string;
        Comments: string;
      }
    >;
  };
  for (const locale of Object.values(infoJson.info)) {
    locale.CompanyName = brand.app.companyName;
    locale.FileDescription = brand.app.desktop.description;
    locale.LegalCopyright = brand.app.copyright;
    locale.ProductName = brand.app.desktop.name;
  }
  syncTextFile(infoPath, JSON.stringify(infoJson, null, "\t") + "\n", check, changed, repoRoot);

  // 2. apps/desktop/build/config.yml (Wails v3 info block)
  const wailsCfgPath = resolve(repoRoot, "apps/desktop/build/config.yml");
  let wailsCfg = readFileSync(wailsCfgPath, "utf8");
  wailsCfg = wailsCfg
    .replace(
      /^(\s*companyName:\s*)"[^"]*"/m,
      `$1"${escapeYamlQuoted(brand.app.companyName)}"`,
    )
    .replace(
      /^(\s*productName:\s*)"[^"]*"/m,
      `$1"${escapeYamlQuoted(brand.app.desktop.name)}"`,
    )
    .replace(
      /^(\s*description:\s*)"[^"]*"/m,
      `$1"${escapeYamlQuoted(brand.app.desktop.description)}"`,
    )
    .replace(
      /^(\s*copyright:\s*)"[^"]*"/m,
      `$1"${escapeYamlQuoted(brand.app.copyright)}"`,
    );
  syncTextFile(wailsCfgPath, wailsCfg, check, changed, repoRoot);

  // 3. apps/desktop/build/windows/nsis/wails_tools.nsh
  const nshPath = resolve(repoRoot, "apps/desktop/build/windows/nsis/wails_tools.nsh");
  let nsh = readFileSync(nshPath, "utf8");
  nsh = nsh
    .replace(
      /^(\s*!define INFO_COMPANYNAME\s+)"[^"]*"/m,
      `$1"${escapeNsisQuoted(brand.app.companyName)}"`,
    )
    .replace(
      /^(\s*!define INFO_PRODUCTNAME\s+)"[^"]*"/m,
      `$1"${escapeNsisQuoted(brand.app.desktop.name)}"`,
    )
    .replace(
      /^(\s*!define INFO_COPYRIGHT\s+)"[^"]*"/m,
      `$1"${escapeNsisQuoted(brand.app.copyright)}"`,
    );
  syncTextFile(nshPath, nsh, check, changed, repoRoot);

  // 4. apps/desktop/build/appicon.png & embedded brand_config.json
  syncBinaryFile(
    resolve(repoRoot, "apps/desktop/build/appicon.png"),
    brand.assets.desktopIcon,
    check,
    changed,
    repoRoot,
  );
  syncTextFile(
    resolve(repoRoot, "apps/desktop/brand_config.json"),
    JSON.stringify(
      {
        appName: brand.app.desktop.name,
        description: brand.app.desktop.description,
        windowTitle: brand.app.desktop.windowTitle,
      },
      null,
      2,
    ) + "\n",
    check,
    changed,
    repoRoot,
  );

  // 5. apps/launcher/mygo.json (exe filename & Windows Task Manager name)
  const mygoPath = resolve(repoRoot, "apps/launcher/mygo.json");
  const mygoJson = JSON.parse(readFileSync(mygoPath, "utf8")) as Record<string, unknown>;
  mygoJson.name = brand.app.launcher.name;
  syncTextFile(mygoPath, JSON.stringify(mygoJson, null, 2) + "\n", check, changed, repoRoot);

  // 6. apps/launcher/resources/icon.png & embedded brand_config.json
  syncBinaryFile(
    resolve(repoRoot, "apps/launcher/resources/icon.png"),
    brand.assets.launcherIcon,
    check,
    changed,
    repoRoot,
  );
  syncTextFile(
    resolve(repoRoot, "apps/launcher/internal/brand/brand_config.json"),
    JSON.stringify(
      {
        appName: brand.app.name,
        launcherName: brand.app.launcher.name,
        windowTitle: brand.app.launcher.windowTitle,
      },
      null,
      2,
    ) + "\n",
    check,
    changed,
    repoRoot,
  );

  return { changed };
}

if (import.meta.main) {
  const args = process.argv.slice(2);
  const printIdx = args.indexOf("--print");
  if (printIdx !== -1) {
    const key = args[printIdx + 1];
    if (!key) {
      console.error("Usage: bun run scripts/apply-brand.ts --print <dot.path>");
      process.exit(2);
    }
    const cfg = resolveBrandConfig();
    process.stdout.write(getBrandValue(cfg, key));
    process.exit(0);
  }

  const check = args.includes("--check");
  const reset = args.includes("--reset");
  const { changed } = applyBrand({ check, reset });

  if (check && changed.length > 0) {
    console.error("Brand files are out of sync with brand config:");
    for (const file of changed) {
      console.error(`  - ${file}`);
    }
    console.error("Run `task brand:sync` to synchronize.");
    process.exit(1);
  }

  if (!check && changed.length > 0) {
    console.log(`Synced brand to ${changed.length} file(s): ${changed.join(", ")}`);
  }
}
```

- [ ] **Step 4: Run tests to verify pass**

Run: `bun test scripts/apply-brand.test.ts`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add scripts/apply-brand.ts scripts/apply-brand.test.ts
git commit -m "feat(brand): add apply-brand sync script for desktop and launcher"
```

---

### Task 7: Wire `apps/desktop` & `apps/launcher` Go Code to Embedded Brand Config

**Files:**
- Create: `apps/desktop/brand_config.json`
- Create: `apps/desktop/brand.go`
- Create: `apps/desktop/brand_test.go`
- Modify: `apps/desktop/main.go:48-75`
- Create: `apps/launcher/internal/brand/brand_config.json`
- Create: `apps/launcher/internal/brand/brand.go`
- Create: `apps/launcher/internal/brand/brand_test.go`
- Modify: `apps/launcher/main.go:88-93` (and window title creation)
- Modify: `apps/launcher/tray.go:41,61,134-142`
- Modify: `apps/launcher/internal/app/coordinator.go:186`

**Interfaces:**
- Consumes: `apps/desktop/brand_config.json` and `apps/launcher/internal/brand/brand_config.json` synced by `scripts/apply-brand.ts`
- Produces: `loadDesktopBrand()` in `apps/desktop`; `brand.Current()` in `apps/launcher/internal/brand`

- [ ] **Step 1: Run `bun run scripts/apply-brand.ts` to generate initial `brand_config.json` files**

Run: `bun run scripts/apply-brand.ts`
Expected: Creates `apps/desktop/brand_config.json` and `apps/launcher/internal/brand/brand_config.json`; existing Wails/MyGo files match defaults cleanly.

- [ ] **Step 2: Add `apps/desktop/brand.go` + `apps/desktop/brand_test.go` and update `apps/desktop/main.go`**

Create `apps/desktop/brand.go`:
```go
package main

import (
	_ "embed"
	"encoding/json"
)

//go:embed brand_config.json
var embeddedBrandJSON []byte

type desktopBrand struct {
	AppName     string `json:"appName"`
	Description string `json:"description"`
	WindowTitle string `json:"windowTitle"`
}

func loadDesktopBrand() desktopBrand {
	b := desktopBrand{
		AppName:     "Open POS",
		Description: "Open POS desktop app",
		WindowTitle: "Open POS",
	}
	_ = json.Unmarshal(embeddedBrandJSON, &b)
	return b
}
```

Create `apps/desktop/brand_test.go`:
```go
package main

import "testing"

func TestLoadDesktopBrand(t *testing.T) {
	b := loadDesktopBrand()
	if b.AppName == "" || b.Description == "" || b.WindowTitle == "" {
		t.Fatalf("expected non-empty desktop brand fields, got %+v", b)
	}
}
```

In `apps/desktop/main.go`, load `brand := loadDesktopBrand()` and replace `"Open POS"` / `"Open POS desktop app"` in `application.Options{Name, Description}` and `WebviewWindowOptions{Title}`.

- [ ] **Step 3: Add `apps/launcher/internal/brand/brand.go` + `brand_test.go` and wire `apps/launcher`**

Create `apps/launcher/internal/brand/brand.go`:
```go
package brand

import (
	_ "embed"
	"encoding/json"
)

//go:embed brand_config.json
var embeddedBrandJSON []byte

// Config holds build-time launcher brand names synchronized from root brand.json.
type Config struct {
	AppName      string `json:"appName"`
	LauncherName string `json:"launcherName"`
	WindowTitle  string `json:"windowTitle"`
}

var current = load()

func load() Config {
	c := Config{
		AppName:      "Open POS",
		LauncherName: "Open POS Launcher",
		WindowTitle:  "Open POS Launcher",
	}
	_ = json.Unmarshal(embeddedBrandJSON, &c)
	return c
}

// Current returns the build-time launcher brand configuration.
func Current() Config {
	return current
}
```

Create `apps/launcher/internal/brand/brand_test.go`:
```go
package brand

import "testing"

func TestCurrent(t *testing.T) {
	c := Current()
	if c.AppName == "" || c.LauncherName == "" || c.WindowTitle == "" {
		t.Fatalf("expected non-empty launcher brand config, got %+v", c)
	}
}
```

Wire `brand.Current()` into:
- `apps/launcher/main.go`: window title (`brand.Current().WindowTitle`) and quit dialog message (`brand.Current().AppName`).
- `apps/launcher/tray.go`: `ToolTip: brand.Current().LauncherName`, open-browser menu label `fmt.Sprintf("Mở %s (Trình duyệt)", brand.Current().AppName)`, and `applySync` tooltip prefix (`brand.Current().LauncherName`).
- `apps/launcher/internal/app/coordinator.go:186`: `c.hooks.Notify(brand.Current().LauncherName, msg)`.

- [ ] **Step 4: Run desktop and launcher tests**

Run:
```powershell
Push-Location apps/desktop; go test ./...; Pop-Location
Push-Location apps/launcher; go test ./...; Pop-Location
```
Expected: All Go tests pass.

- [ ] **Step 5: Commit**

```bash
git add apps/desktop apps/launcher
git commit -m "feat(desktop,launcher): read display names from embedded brand_config.json"
```

---

### Task 8: Wire Taskfiles, Release Workflow & End-to-End Verification

**Files:**
- Modify: `Taskfile.yml`
- Modify: `apps/server/Taskfile.yml`
- Modify: `apps/desktop/Taskfile.yml`
- Modify: `apps/launcher/Taskfile.yml`
- Modify: `.github/workflows/release.yml`

**Interfaces:**
- Consumes: `scripts/apply-brand.ts` (`--check`, `--reset`, `--print <key>`)
- Produces: `task brand:sync`, `task brand:check`, `task brand:reset`, automatic brand sync before builds, dynamic launcher exe path in CI release.

- [ ] **Step 1: Update root `Taskfile.yml`**

Add brand tasks:
```yaml
  brand:sync:
    desc: Sync brand.json (or brand.local.json / BRAND_CONFIG) into desktop and launcher build files
    cmds:
      - bun run scripts/apply-brand.ts

  brand:check:
    desc: Verify desktop and launcher build files are in sync with brand config
    cmds:
      - bun run scripts/apply-brand.ts --check

  brand:reset:
    desc: Reset desktop and launcher build files back to default brand.json
    cmds:
      - bun run scripts/apply-brand.ts --reset
```
Add `- task: brand:sync` at the top of `build:` and `- task: brand:check` inside `check:`.

- [ ] **Step 2: Update `apps/server/Taskfile.yml`, `apps/desktop/Taskfile.yml`, and `apps/launcher/Taskfile.yml`**

In `apps/server/Taskfile.yml` `build:`:
```yaml
    vars:
      VERSION: '{{default "dev" .VERSION}}'
      COMMIT: '{{default "unknown" .COMMIT}}'
      BUILD_TIME: '{{default "unknown" .BUILD_TIME}}'
      BRAND_STORE_NAME:
        sh: bun run ../../scripts/apply-brand.ts --print store.name
      BRAND_TRANSFER_PREFIX:
        sh: bun run ../../scripts/apply-brand.ts --print store.transferPrefix
    cmds:
      - go build -trimpath -ldflags="-s -w -X github.com/Mirai3103/open-pos/apps/server/internal/platform/buildinfo.Version={{.VERSION}} -X github.com/Mirai3103/open-pos/apps/server/internal/platform/buildinfo.Commit={{.COMMIT}} -X github.com/Mirai3103/open-pos/apps/server/internal/platform/buildinfo.BuildTime={{.BUILD_TIME}} -X 'github.com/Mirai3103/open-pos/apps/server/internal/platform/buildinfo.DefaultStoreName={{.BRAND_STORE_NAME}}' -X 'github.com/Mirai3103/open-pos/apps/server/internal/platform/buildinfo.DefaultTransferPrefix={{.BRAND_TRANSFER_PREFIX}}'" -o "{{.OUTPUT_BINARY}}" ./cmd/api
```

In `apps/desktop/Taskfile.yml`: add `bun run ../../scripts/apply-brand.ts` before `dev`, `build`, `package`.
In `apps/launcher/Taskfile.yml`: add `bun run ../../scripts/apply-brand.ts` before `dev`, `build`.

- [ ] **Step 3: Update `.github/workflows/release.yml`**

- In `server-build`: read `BRAND_STORE_NAME` and `BRAND_TRANSFER_PREFIX` via `bun run scripts/apply-brand.ts --print ...` (or setup-bun if not present in that job) and pass single-quoted `-X '...DefaultStoreName=...'` and `-X '...DefaultTransferPrefix=...'` in `-ldflags`.
- In `desktop-windows`: run `bun run scripts/apply-brand.ts` before `stamp-desktop-version.ts` / `go build`.
- In `launcher-windows`: setup Bun (if not already present), run `bun run scripts/apply-brand.ts`, and resolve launcher exe dynamically:
  ```powershell
  $LAUNCHER_NAME = (bun run scripts/apply-brand.ts --print app.launcher.name).Trim()
  Copy-Item "apps/launcher/build/windows-amd64/$LAUNCHER_NAME.exe" "dist/open-pos-launcher_$($env:VERSION)_windows_amd64.exe" -Force
  ```

- [ ] **Step 4: Run full verification suite**

Run:
```powershell
task brand:sync
git status --short
task check
```
Expected:
- `task brand:sync` produces zero unexpected changes on default `brand.json`.
- `task check` (server check, web lint/test, guest lint/test, `bun test scripts/`, `brand:check`) passes completely.

- [ ] **Step 5: Smoke-test custom `BRAND_CONFIG` override end-to-end**

Create a temporary brand JSON outside the repo with a custom store name + PNG logo, run `BRAND_CONFIG=<tmp> task web:build` and `BRAND_CONFIG=<tmp> task guest:build`, verify `apps/web/dist/index.html` and `apps/guest/dist/index.html` contain the custom `<title>` and `favicon.png`, and verify `git status` remains clean.

- [ ] **Step 6: Commit**

```bash
git add Taskfile.yml apps/server/Taskfile.yml apps/desktop/Taskfile.yml apps/launcher/Taskfile.yml .github/workflows/release.yml
git commit -m "chore(build): wire brand:sync, brand:check, and brand:reset into Taskfile and release CI"
```
