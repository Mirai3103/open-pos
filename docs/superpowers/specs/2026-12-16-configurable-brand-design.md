# Configurable Build-Time Brand System Design

**Date:** 2026-12-16
**Status:** Draft for review

## Problem Statement

The repository is Open POS (`open-pos`), an open-source cafe POS monorepo containing five applications (`apps/web`, `apps/guest`, `apps/server`, `apps/desktop`, `apps/launcher`). Currently, store-specific branding (**The MAY Coffee**, its SVG logo artwork, favicon, and `MAY` transfer prefix) and desktop/launcher display names (**Open POS** / **Open POS Launcher**) are hardcoded across dozens of files in HTML, React components, SQL seeds, Wails/MyGo manifests, and CI workflows.

Anyone who wants to develop or build the project for a different cafe must hunt through multiple apps and manually edit code and binary assets.

## Goal

Provide a **single, centralized build-time brand configuration** at the repository root (`brand.json`) so that:

1. **Default behavior is preserved**: out of the box, the repository builds with **The MAY Coffee** store branding, its existing logo/favicon assets, and **Open POS** / **Open POS Launcher** app names.
2. **Single place to customize**: changing store name, logos (SVG or PNG), favicon, default transfer prefix, desktop/launcher icons, and software display names (including the name shown in **Windows Task Manager**) requires editing only one config file.
3. **Clean-git local/CI overrides**: developers and CI pipelines can override branding via `brand.local.json` (gitignored) or `BRAND_CONFIG=<path>` without polluting tracked source files in `apps/web` or `apps/guest`.

## Non-Goals

- Runtime theme/color palette customization (CSS color tokens remain in `apps/web/src/index.css` and `apps/guest/src/index.css`).
- Renaming internal technical identifiers: Go module path (`github.com/Mirai3103/open-pos`), app bundle identifiers (`com.openpos.desktop`, `com.openpos.launcher`), environment variable prefixes (`OPENPOS_*`), or database schema names.
- Replacing runtime store profile editing: managers can still edit `store_profile` in Settings at runtime. Build-time config controls static assets, app metadata, and the initial default before a manager customizes `store_profile`.

---

## Architecture Overview

We use a **Hybrid** approach tailored to each toolchain in the monorepo:

| Layer | Apps | Mechanism | Git cleanliness with `brand.local.json` |
|---|---|---|---|
| Config & Resolver | Root (`brand.json`, `scripts/brand-config.ts`) | Single resolver with deep-merge override, validation, and asset fallbacks | `brand.local.json` is gitignored |
| Web & Guest SPAs | `apps/web`, `apps/guest` | Shared Vite plugin (`scripts/vite-brand-plugin.ts`) injects `<title>`, favicon, and `__BRAND_CONFIG__` at dev/build time | Zero tracked files modified; live reload on config/logo edit |
| Backend & Seed | `apps/server`, `scripts/dev-seed.ts` | `dev-seed.ts` reads resolver directly; `apps/server` receives defaults via Go `-ldflags` into `internal/platform/buildinfo` and safely seeds untouched `store_profile` on boot | Zero tracked files modified |
| Desktop & Launcher | `apps/desktop` (Wails v3), `apps/launcher` (MyGo v1.0) | Idempotent sync script (`scripts/apply-brand.ts`) updates static manifests/icons (`info.json`, `config.yml`, `wails_tools.nsh`, `appicon.png`, `mygo.json`, `resources/icon.png`) and embedded brand JSON | Zero diff on default `brand.json`; `task brand:reset` restores defaults after custom local builds |

---

## Section 1: Configuration Schema, Overrides & Default Assets

### 1.1 Files at Repository Root

- `brand.json` (tracked): default configuration (**The MAY Coffee** + **Open POS**).
- `brand.schema.json` (tracked): JSON Schema for IDE autocompletion and validation.
- `brand.local.json` (added to `.gitignore`): optional local override file.

### 1.2 Resolution Priority (`scripts/brand-config.ts`)

1. If `process.env.BRAND_CONFIG` is set and non-empty:
   - Resolve relative to current working directory (or repo root if not found in CWD).
   - If the file does not exist, fail fast with a clear error message.
   - Deep-merge onto `brand.json` defaults.
2. Else if `<repoRoot>/brand.local.json` exists:
   - Deep-merge onto `brand.json` defaults.
3. Else:
   - Load `<repoRoot>/brand.json`.

Deep-merging onto `brand.json` means an override file only needs to specify the fields it wants to change (e.g. `store.name`, `store.transferPrefix`, and `assets.logoFull`).

### 1.3 Default `brand.json`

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

### 1.4 Validation & Fallback Rules

All rules are enforced inside `resolveBrandConfig()` in `scripts/brand-config.ts`:

- **Store validation** (matching PostgreSQL constraints in `000021_create_store_profile.sql`):
  - `store.name`: trimmed non-empty string, 1–80 characters.
  - `store.transferPrefix`: trimmed string matching `^[A-Z]{2,5}$`.
- **App metadata fallbacks**:
  - If an override changes `app.name` without explicitly overriding `app.desktop.*` or `app.launcher.*`:
    - `app.desktop.name`, `app.desktop.windowTitle` default to `app.name`; `app.desktop.description` defaults to `${app.name} desktop app`.
    - `app.launcher.name`, `app.launcher.windowTitle`, `app.launcher.description` default to `${app.name} Launcher`.
    - `app.companyName` defaults to `app.name` if omitted in an override when `app.name` changed.
    - Note: explicit values in the override file always win over derived defaults.
- **Asset path resolution & fallbacks**:
  - Asset paths in an override file are resolved relative to the override file's directory first, then relative to the repo root.
  - Missing files fail fast with the resolved absolute path in the error message.
  - If an override specifies only `logoFull` (and not `logoMark`), `logoMark` falls back to `logoFull` (and vice versa).
  - If an override specifies `logoMark` or `logoFull` without `favicon`, `favicon` falls back to the resolved `logoMark`.
  - If an override specifies only `desktopIcon` (and not `launcherIcon`), `launcherIcon` falls back to `desktopIcon` (and vice versa).
  - `desktopIcon` and `launcherIcon` must be `.png` files (required by Wails icon generator and MyGo tray/resource packer).
  - `logoFull` and `logoMark` accept `.svg`, `.png`, `.webp`, `.jpg`, `.jpeg`.
  - `logoMonochrome`: defaults to `true` only when the resolved asset is `.svg` and `logoMonochrome` is not explicitly `false`. For non-SVG assets (`.png`, `.webp`, `.jpg`, `.jpeg`), rendering automatically uses full-color `<img>` mode regardless of `logoMonochrome`.

### 1.5 Default Assets Directory

Create `resources/brand/default/` containing the current default assets:

- `logo-full.svg`: extracted from `LOGO_FULL` in `apps/web/src/components/brand/logo-paths.ts`.
- `logo-mark.svg`: extracted from `LOGO_MARK` in `apps/web/src/components/brand/logo-paths.ts`.
- `favicon.svg`: copied from `apps/web/public/favicon.svg`.
- `desktop-icon.png`: copied from `apps/desktop/build/appicon.png`.
- `launcher-icon.png`: copied from `apps/launcher/resources/icon.png`.

---

## Section 2: Web & Guest Integration (`apps/web`, `apps/guest`)

### 2.1 Shared Vite Plugin (`scripts/vite-brand-plugin.ts`)

Both `apps/web/vite.config.ts` and `apps/guest/vite.config.ts` register `openPosBrandPlugin()` from `../../scripts/vite-brand-plugin.ts`.

Responsibilities:

1. **Resolve config**: calls `resolveBrandConfig()` on config load.
2. **Dev hot-reload**: registers `brand.json`, `brand.local.json` (if present or in repo root), `BRAND_CONFIG` target, and resolved logo/favicon files with Vite's watcher so editing branding triggers an automatic reload.
3. **HTML transformation (`transformIndexHtml`)**:
   - Replaces `<title>...</title>` with `<title>${brand.store.name}</title>`.
   - Injects `<link rel="icon" type="${faviconMime}" href="${base}favicon${faviconExt}" />` (removing any hardcoded static favicon link in `index.html`).
4. **Favicon serving & emission**:
   - In dev (`configureServer`): serves the resolved favicon file at `${base}favicon${faviconExt}` with the proper `Content-Type`.
   - In build (`generateBundle`): emits `favicon${faviconExt}` into the bundle output directory.
   - `apps/web/public/favicon.svg` is removed so there is no conflicting static file.
5. **Logo preparation & `__BRAND_CONFIG__` injection (`define`)**:
   - For each of `logoFull` and `logoMark`:
     - **SVG monochrome mode** (`.svg` + `logoMonochrome === true`): parses root `<svg>` `viewBox` and inner SVG markup, stripping hardcoded root `fill` so it inherits `currentColor`. Produces `{ kind: "svg-inline", viewBox: string, innerHtml: string }`.
     - **Color image mode** (`.png`/`.webp`/`.jpg`/`.jpeg` OR `.svg` with `logoMonochrome === false`): encodes as a data URI (or emits as a hashed asset) producing `{ kind: "img", src: string }`.
   - Defines global `__BRAND_CONFIG__` containing `{ storeName, appName, logoFull, logoMark }`.

### 2.2 `apps/web` Changes

- **`apps/web/src/lib/brand.ts`**:
  - Declares ambient `const __BRAND_CONFIG__: BrandRuntimeConfig | undefined`.
  - Reads from `__BRAND_CONFIG__` when built/served by Vite; falls back to default values (`"The MAY Coffee"` and default SVG logo data) when executed under `bun test` (where Vite does not run).
  - Exports `BRAND_NAME`, `APP_NAME`, and `BRAND_LOGOS`.
- **`apps/web/src/components/brand/brand-logo.tsx`**:
  - Supports both `kind === "svg-inline"` (renders `<svg viewBox={...} fill="currentColor" role="img" aria-label={BRAND_NAME} className={cn("shrink-0 text-brand", className)} dangerouslySetInnerHTML={{ __html: logo.innerHtml }} />`) and `kind === "img"` (renders `<img src={logo.src} alt={BRAND_NAME} className={cn("shrink-0 object-contain", className)} />`).
  - Removes `apps/web/src/components/brand/logo-paths.ts` (moved to `resources/brand/default/*.svg`).
- **`apps/web/src/features/tables/components/table-qr-dialog.tsx`**:
  - Replaces hardcoded `"The MAY Coffee"` fallback on canvas export with `BRAND_NAME`.
- **`apps/web/index.html`**:
  - Removes hardcoded favicon link (plugin injects it); `<title>` is replaced at dev/build time by the plugin.

### 2.3 `apps/guest` Changes

- **`apps/guest/src/lib/brand.ts`**:
  - Same pattern as `apps/web/src/lib/brand.ts`, exporting `BRAND_NAME` and `BRAND_LOGO_MARK` with `bun test` fallback.
- **`apps/guest/src/components/guest-header.tsx`**:
  - Replaces hardcoded `MayBrandMark` inline SVG with `BrandMark` (keeping `MayBrandMark` as a deprecated alias or updating imports cleanly across `apps/guest`) rendering from `BRAND_LOGO_MARK` in both `svg-inline` (`text-primary`) and `img` modes.
- **`apps/guest/src/App.tsx`**, **`state-screen.tsx`**, **`vietqr-card.tsx`**:
  - Replace all hardcoded `"The MAY Coffee"` fallbacks with `BRAND_NAME`.

---

## Section 3: Server, Seed, Desktop, Launcher, Taskfile & CI

### 3.1 Server (`apps/server`) & Seed (`scripts/dev-seed.ts`)

- **`scripts/dev-seed.ts`**:
  - Imports `resolveBrandConfig()` and uses `brand.store.name` and `brand.store.transferPrefix` when seeding `store_profile` (instead of hardcoded `'The MAY Coffee', 'MAY'`).
- **`apps/server/internal/platform/buildinfo/buildinfo.go`**:
  - Adds build-time injectable vars:
    ```go
    var (
        DefaultStoreName      = "The MAY Coffee"
        DefaultTransferPrefix = "MAY"
    )
    ```
  - Injected via `-ldflags` in `apps/server/Taskfile.yml` and `.github/workflows/release.yml`. Running `go run ./cmd/api` or `go test ./...` directly continues to use `"The MAY Coffee"` / `"MAY"`.
- **Safe startup sync in `apps/server/internal/store` + `cmd/api/main.go`**:
  - Adds `store.SyncDefaultProfile(ctx, pool, buildinfo.DefaultStoreName, buildinfo.DefaultTransferPrefix)` called right after `database.RunMigrations`:
    ```sql
    UPDATE store_profile
    SET store_name = $1, transfer_prefix = $2
    WHERE id = 1 AND updated_by_staff_identity_id IS NULL
    ```
  - Migration `000021_create_store_profile.sql` is **not** modified (safe for existing databases).
  - Fresh databases automatically inherit the build-time brand; existing databases where a manager has already saved Store Settings (`updated_by_staff_identity_id IS NOT NULL`) are never overwritten.

### 3.2 Sync Script (`scripts/apply-brand.ts`) for Desktop & Launcher

`scripts/apply-brand.ts` reads `resolveBrandConfig()` (or accepts `--reset` to force `brand.json`, `--check` to verify files are in sync without writing, and `--print <dot.path>` for CI/Taskfile queries) and synchronizes static build files:

- **Desktop (`apps/desktop` — Wails v3)**:
  - `apps/desktop/build/windows/info.json`: updates `CompanyName`, `ProductName`, `LegalCopyright`, and **`FileDescription`** (displayed in Windows Task Manager) while preserving `FileVersion` and `ProductVersion`.
  - `apps/desktop/build/config.yml`: updates `info.companyName`, `info.productName`, `info.description`, `info.copyright` (preserves `productIdentifier: "com.openpos.desktop"` and `version`).
  - `apps/desktop/build/windows/nsis/wails_tools.nsh`: updates `INFO_COMPANYNAME`, `INFO_PRODUCTNAME`, `INFO_COPYRIGHT`.
  - `apps/desktop/build/appicon.png`: copies `assets.desktopIcon` (only writes if bytes differ to keep mtime/Taskfile caching clean).
  - `apps/desktop/brand_config.json` (embedded via `//go:embed brand_config.json`): stores `{ "appName", "description", "windowTitle" }` read by `apps/desktop/main.go` for `application.Options{Name, Description}` and `WebviewWindowOptions{Title}`.
- **Launcher (`apps/launcher` — MyGo v1.0)**:
  - `apps/launcher/mygo.json`: updates `name` (controls the built `.exe` filename and Windows Task Manager display name) while preserving `identifier: "com.openpos.launcher"`, `version`, and `out`.
  - `apps/launcher/resources/icon.png`: copies `assets.launcherIcon` (only writes if bytes differ).
  - `apps/launcher/internal/brand/brand_config.json` (embedded via `//go:embed brand_config.json`): stores `{ "appName", "launcherName", "windowTitle" }` exposed via `internal/brand` package and used by `apps/launcher/main.go`, `tray.go`, `internal/app/coordinator.go`, and `internal/ui/shell.go` for window title, tray tooltip, and notification title.

### 3.3 Taskfile & CI/Release Integration

- **Root `Taskfile.yml`**:
  - `task brand:sync`: runs `bun run scripts/apply-brand.ts`.
  - `task brand:check`: runs `bun run scripts/apply-brand.ts --check` (wired into `task check`).
  - `task brand:reset`: runs `bun run scripts/apply-brand.ts --reset` (restores default `brand.json` values to Wails/MyGo files).
  - `task build`: runs `brand:sync` and passes server brand `-ldflags` to `server:build`.
- **`apps/server/Taskfile.yml`**:
  - `server:build`: reads `store.name` and `store.transferPrefix` via `bun run ../../scripts/apply-brand.ts --print ...` and passes single-quoted `-X 'github.com/Mirai3103/open-pos/apps/server/internal/platform/buildinfo.DefaultStoreName=...' -X 'github.com/Mirai3103/open-pos/apps/server/internal/platform/buildinfo.DefaultTransferPrefix=...'` inside `-ldflags` (single quotes ensure store names containing spaces like `"The MAY Coffee"` work cleanly across Linux, macOS, and Windows).
- **`apps/desktop/Taskfile.yml` & `apps/launcher/Taskfile.yml`**:
  - `dev`, `build`, `package` tasks run `bun run ../../scripts/apply-brand.ts` before invoking `wails3` / `mygo`.
- **`.github/workflows/release.yml`**:
  - Server build step passes `DefaultStoreName` and `DefaultTransferPrefix` in `-ldflags` from `scripts/apply-brand.ts --print`.
  - Desktop & Launcher build jobs run `bun run scripts/apply-brand.ts` before building.
  - Launcher artifact copy step resolves the built executable name dynamically (`apps/launcher/build/windows-amd64/<launcher.name>.exe`) instead of hardcoding `"Open POS Launcher.exe"`.

---

## Error Handling & Edge Cases

- **Invalid config or missing asset**: `resolveBrandConfig()` throws a descriptive error naming the field, config file path, and missing asset path — failing fast in Vite dev/build, `brand:sync`, and CI.
- **Malformed SVG in monochrome mode**: if an `.svg` file lacks a valid `<svg ...>` root or `viewBox`, fail fast with a clear message instructing the author to include `viewBox` or set `logoMonochrome: false`.
- **Windows Task Manager & Unicode names**: `info.json` and `mygo.json` are written as UTF-8 JSON; `stamp-desktop-version.ts` preserves all brand fields in `info.json` when stamping release versions.
- **Idempotency**: `apply-brand.ts` compares content before writing binary PNG icons and formats JSON/YAML deterministically so running `task brand:sync` on default `brand.json` produces zero git diff.

---

## Testing Strategy

1. **`scripts/brand-config.test.ts`**:
   - Loads default `brand.json` cleanly.
   - Verifies resolution priority: `BRAND_CONFIG` > `brand.local.json` > `brand.json`.
   - Verifies deep-merge partial overrides and derived fallbacks (`app.name` → `desktop`/`launcher`, single logo → `logoFull` & `logoMark` & `favicon`, single icon → `desktopIcon` & `launcherIcon`, non-SVG forces color mode).
   - Verifies validation errors (empty/too-long `store.name`, invalid `transferPrefix`, missing asset path, non-PNG desktop/launcher icon).
2. **`scripts/apply-brand.test.ts`**:
   - Runs against a temp workspace copy, verifying updates to `info.json`, `config.yml`, `wails_tools.nsh`, `mygo.json`, embedded brand JSONs, and PNG icon copying.
   - Verifies `--check` passes after sync and fails when out of sync.
   - Verifies idempotency (second run writes nothing / produces identical output).
3. **`apps/web` & `apps/guest` tests**:
   - Unit tests for `<BrandLogo />` and `<BrandMark />` covering both `svg-inline` (renders `<svg>` with `currentColor`) and `img` (renders `<img>` with `src` and `alt`).
   - Existing `web`, `guest`, and `scripts` test suites pass with zero regressions.
4. **`apps/server` tests**:
   - Integration test for `store.SyncDefaultProfile`: updates `store_name` and `transfer_prefix` when `updated_by_staff_identity_id IS NULL`; leaves row unchanged once a manager has updated it.
5. **End-to-end verification**:
   - `task check` passes on default `brand.json` with `git diff` clean after `task brand:sync`.
   - Smoke test with a temporary `BRAND_CONFIG` pointing to a custom cafe name + PNG logo verifies `web:build`, `guest:build`, and `brand:sync` succeed cleanly.
