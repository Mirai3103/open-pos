# Phase 11: LAN Serving, Single-Binary Packaging, Windows Desktop Setup, and CI/CD Release Design

**Date:** 2026-12-14
**Status:** Draft (pending user review)
**Backlog ticket:** [`docs/backlog/phase-11-clients-over-lan-and-single-binary.md`](../../backlog/phase-11-clients-over-lan-and-single-binary.md)
**Domain authority:** [`CONTEXT.md`](../../../CONTEXT.md)
**Proposed ADRs:** ADR-076 (LAN binding, production hardening, build identity, hardware budget), ADR-077 (Desktop server configuration via local `/_desktop/*` middleware and dynamic reverse proxy)

---

## 1. Purpose and Scope

Phase 11 packages Open POS as one authoritative local service (`open-pos`) that browser clients and the Windows desktop cashier app (`pos-desktop`) reach over the cafe's staff LAN without public Internet dependence, and adds an automated CI/CD release pipeline producing signed-ready Windows and Linux binaries plus a Windows NSIS installer.

### What is already delivered (not rebuilt here)
- Embedded SPAs: `apps/web` (staff POS/KDS/admin) and `apps/guest` (Guest QR ordering under `/guest/*`) are already built, type-generated via `orval` from Swagger, and embedded into `apps/server` (`internal/webui` and `internal/guestui`) with SPA fallback.
- Bundled local fonts (`@fontsource/*`) and zero external CDN links in `apps/web/index.html` and `apps/guest/index.html`.
- Embedded PostgreSQL auto-migrations on startup (`internal/platform/database`).
- Clean first-run Manager bootstrap without demo accounts (`POST /api/v1/auth/bootstrap`).
- Wails v3 Windows desktop shell (`apps/desktop`) with NSIS packaging skeleton.

### What this phase delivers
1. **Server LAN binding, production hardening, version identity, and Local Access QR** (`apps/server` + `apps/web`).
2. **Client connection-lost guard with no offline command queue** (`apps/web`).
3. **Windows Desktop first-run server setup, runtime server switching in Settings, version-mismatch notice, and NSIS installer** (`apps/desktop` + `apps/web`).
4. **CI/CD verification and release pipeline** (`.github/workflows/ci.yml`, `.github/workflows/release.yml`), **production smoke test & hardware budget verification** (`scripts/prod-smoke-test.ts`), and **deployment documentation** (`docs/operations/deployment.md`).

### Explicit non-goals (deferred to Phase 12 or later)
- **Automated software updates / rollback** (both server and desktop): production server updates require Manager approval, pre-update DB + `MEDIA_DIR` backup, migration compatibility checks, and same-window rollback, which belong to Phase 12 (`phase-12-backup-restore-update-readiness.md`). Desktop auto-updating independently of the server risks API/UI version drift during an open shift. Instead, Phase 11 provides a LAN-only version-mismatch notice when Desktop `appVersion` differs from Server `version`.
- **Docker image publishing to `ghcr.io`** and **macOS binaries**: out of scope for this release pipeline; Docker production compose stays updated locally.
- **Authenticode code signing certificates**: Windows binaries and installer ship unsigned by default, keeping Wails' signing hooks intact for future certificate secrets.
- **Receipt/PDF printing & fiscal e-invoice path**: tracked separately in [`docs/backlog/open-questions.md`](../../backlog/open-questions.md).

---

## 2. Server LAN Binding, Production Hardening, and Build Identity

### 2.1 Configuration (`apps/server/internal/platform/config`)

Add and enforce the following environment variables in `apps/server/internal/platform/config/config.go`:

| Variable | Default (`development` / `test`) | Default (`production`) | Validation rules |
| :--- | :--- | :--- | :--- |
| `APP_ENV` | `development` | — | Must be one of `development`, `production`, `test`. |
| `BIND_HOST` | `127.0.0.1` | `127.0.0.1` | Must be a valid IP literal (`netip.ParseAddr`) or `localhost`. Server listens on `net.JoinHostPort(cfg.BindHost, cfg.Port)`. Never falls back to `""` (`:PORT`). |
| `PORT` | `8080` | `8080` | Integer `1..65535`. |
| `DATABASE_URL` | `postgres://cafe_pos:cafe_pos_dev@localhost:5432/cafe_pos?sslmode=disable` | *(required, empty rejected)* | In `production`, startup fails if unset or empty; dev default is never used. |
| `MEDIA_DIR` | `./data/media` | `./data/media` | Non-empty path. |
| `CORS_ALLOWED_ORIGINS` | `*` | *(empty — same-origin only)* | In `production`, wildcard `*` is rejected by `Validate()`. When empty, Echo CORS middleware is not mounted (same-origin embedded SPAs and desktop proxy require no CORS). When explicit origins are provided, each must be a valid `http://` or `https://` origin. |
| `STAFF_LAN_URL` | `""` (unconfigured) | `""` (unconfigured) | Optional. When non-empty: must parse as `http://` or `https://` with non-empty host, **no userinfo**, **no query string**, **no fragment**; trailing `/` is stripped during normalization. |

**`.env` discovery for standalone binaries:**
- `Load()` checks for `.env` in the current working directory first; if absent, checks `<dir-of-executable>/.env` (resolved via `os.Executable()`).
- Existing OS environment variables always take precedence (using `godotenv.Load`, never `Overload`).
- `Load()` never logs `DATABASE_URL` or any secret.

### 2.2 Production Hardening (`apps/server/cmd/api/main.go`)

- **Swagger UI (`/swagger/*`)**: mounted **only** when `cfg.Environment != "production"`. In production, `/swagger/*` returns `404` (both unmounted and excluded from SPA fallback).
- **Desktop probe isolation (`apps/server/internal/webui/handler.go`)**: exclude `/_desktop` and `/_desktop/*` from the SPA fallback so `apps/server` always returns `404 Not Found` rather than `index.html`.
- **No demo data in binary**: `scripts/dev-seed.ts` and `scripts/seed-data.ts` remain dev-only outside the Go module. Clean production installs bootstrap their first Manager via `POST /api/v1/auth/bootstrap`.
- **Docker parity (`deploy/docker-compose.prod.yml`, `deploy/.env.prod.example`)**:
  - Set `BIND_HOST: 0.0.0.0` inside the container (host exposure remains governed by `${APP_HOST_BIND:-127.0.0.1}:${APP_PORT:-8088}:8080`).
  - Remove `CORS_ALLOWED_ORIGINS=*` from production defaults (leave empty).
  - Add `STAFF_LAN_URL` entry (commented/example) in `deploy/.env.prod.example`.

### 2.3 Build Version Identity (`apps/server/internal/platform/buildinfo`)

Create package `apps/server/internal/platform/buildinfo`:
```go
package buildinfo

var (
    Version   = "dev"
    Commit    = "unknown"
    BuildTime = "unknown"
)
```
Injected at build time via `-ldflags`:
```text
-X github.com/Mirai3103/open-pos/apps/server/internal/platform/buildinfo.Version=<version>
-X github.com/Mirai3103/open-pos/apps/server/internal/platform/buildinfo.Commit=<sha>
-X github.com/Mirai3103/open-pos/apps/server/internal/platform/buildinfo.BuildTime=<rfc3339>
```

- **CLI flag**: `open-pos --version` (or `-version`) prints `open-pos <Version> (commit <Commit>, built <BuildTime>)` to stdout and exits `0` immediately before loading `.env` or dialing PostgreSQL.
- **Health endpoint (`GET /health`)**:
  - Healthy (`200 OK`):
    ```json
    {
      "status": "healthy",
      "database": "up",
      "version": "v1.0.0",
      "time": "2026-12-14T12:00:00Z"
    }
    ```
  - Unhealthy (`503 Service Unavailable`):
    ```json
    {
      "status": "unhealthy",
      "database": "down",
      "version": "v1.0.0",
      "time": "2026-12-14T12:00:00Z"
    }
    ```
  - Never returns raw database errors, credentials, or protected business data.
- **Startup log**: logs `version`, `commit`, `env`, `bind_addr`, and `staff_lan_configured` (boolean, or URL without secrets).

### 2.4 Local Access QR

Per `CONTEXT.md`, a **Local Access QR** contains only the configured stable staff-LAN URL and grants no authority, credential, token, or authentication bypass.

- **Backend endpoint** (registered on `/api/v1` behind `authSlices.Middleware.RequireAuth`, accessible to any authenticated role — Manager, Cashier, Barista):
  - `GET /api/v1/system/local-access`
  - Response (`200 OK`):
    ```json
    { "configured": true, "url": "http://192.168.1.50:8080" }
    ```
    or when `STAFF_LAN_URL` is unset:
    ```json
    { "configured": false, "url": "" }
    ```
  - Documented with Swagger annotations so `task codegen` regenerates typed hooks for `apps/web`.
- **Frontend UI (`apps/web/src/features/settings/components/settings-view.tsx`)**:
  - Add a **"Truy cập qua mạng LAN"** section (`scope="store"`) visible to all signed-in staff.
  - When `configured === true`:
    - Render the QR code using the existing `qrcode.react` (`QRCodeSVG`) component, encoding **only** `url`.
    - Display the exact `url` in monospace with a **"Sao chép"** button.
    - Provide an **"In mã QR"** button using a dedicated print stylesheet (`@media print` hiding app chrome and printing a clean card: Store Name from public store profile, QR code, URL, and the note *"Kết nối Wi-Fi nội bộ quán, quét mã để mở Open POS và đăng nhập bằng mã PIN cá nhân"*).
  - When `configured === false`:
    - Display a short setup note explaining that the operator can set `STAFF_LAN_URL` in the server's `.env` file to enable the Local Access QR.
- **Version display on `/settings`**:
  - Under **Thông tin**, show server `version` (from `/health`) alongside the web build label (`VITE_APP_BUILD`).

---

## 3. Connection-Lost Fallback and No Offline Command Queue (`apps/web`)

Per `CONTEXT.md` ("Supported POS Client: no client owns an offline transaction queue") and Phase 11 acceptance criteria:

- **No offline mutation queue**:
  - `apps/web/src/lib/query-client.ts` keeps `mutations: { retry: 0 }` and uses no IndexedDB/localStorage mutation persister.
  - No service worker caches or replays POST/PUT/PATCH/DELETE API commands.
- **Global `ConnectionBanner` mounted in `apps/web/src/routes/__root.tsx`**:
  - Tracks `window` `offline` / `online` events plus a lightweight `/health` probe (polled every 10s while the tab is visible, plus triggered immediately on `online` or when an Axios request fails with a network/502/503 error).
  - States:
    - `connected`: banner hidden.
    - `server_unreachable` or `database_down` (after 1 failed check or browser `offline`): renders a prominent, non-dismissible top warning bar across all screens (including POS, KDS, Tables, and Sign-in):
      - Message: *"Mất kết nối máy chủ POS — trình duyệt không lưu đơn tạm khi mất mạng. Kiểm tra Wi-Fi nội bộ/máy chủ, hoặc chuyển sang phiếu giấy đánh số nếu sự cố kéo dài quá 5 phút."* (or specific *"Máy chủ mất kết nối cơ sở dữ liệu"* when `/health` returns `database: "down"`).
      - Actions: **"Thử kết nối lại"** (triggers immediate `/health` check) and — **only when running inside the Desktop app (`isDesktop && !lockedByEnv`)** — **"Đổi địa chỉ máy chủ"** (opens the server URL editor dialog immediately so staff are never stranded if the server's LAN IP changed).

---

## 4. Windows Desktop App: First-Run Server Setup, Dynamic Proxy, and NSIS Installer

### 4.1 Persistent Configuration (`apps/desktop/config.go`)

- Config file path: `filepath.Join(os.UserConfigDir(), "Open POS", "config.json")` → resolves to `%APPDATA%\Open POS\config.json` on Windows.
- JSON format:
  ```json
  { "serverUrl": "http://192.168.1.50:8080" }
  ```
- **Precedence**:
  1. `OPENPOS_SERVER_URL` environment variable (if non-empty): used as active server URL and sets `lockedByEnv: true`. (Preserves existing dev/CI workflow.)
  2. Saved `config.json`: used when `serverUrl` is valid and non-empty (`lockedByEnv: false`).
  3. Unconfigured (`serverUrl: ""`, `lockedByEnv: false`): triggers first-run setup UI.
- **Validation & normalization (`NormalizeServerURL`)**:
  - Trims whitespace; strips trailing `/`.
  - Requires `http` or `https` scheme and non-empty host; rejects userinfo, query string, and fragment.
- **Atomic writes**: writes to `config.json.tmp` in the same directory (creating the directory with `0700` if missing), flushes, closes, and replaces via `os.Rename` (on Windows, removing destination if needed or using atomic replace) so power loss cannot corrupt config.

### 4.2 Dynamic Reverse Proxy and Local `/_desktop/*` Middleware (`apps/desktop/routes.go`)

- **`DynamicProxy`**:
  - Holds current `*url.URL` and `*httputil.ReverseProxy` inside an `atomic.Pointer[proxyTarget]`.
  - Custom `http.Transport` with `DialContext` timeout `5s` and `ResponseHeaderTimeout` `15s` so unreachable LAN IPs fail fast instead of hanging.
  - `ErrorHandler` writes `502 Bad Gateway` with JSON `{ "error": "server_unreachable" }`.
  - When no server URL is configured yet, requests to `/api/*`, `/media/*`, `/health`, `/swagger/*` receive `503 Service Unavailable` with JSON `{ "error": "server_not_configured" }`.
  - `SetTarget(u *url.URL)` atomically replaces the proxy target without restarting the desktop app.
- **Local Desktop Config API (intercepted before proxy and SPA fallback)**:
  - `GET /_desktop/config` → `200 OK`, `Content-Type: application/json`:
    ```json
    {
      "isDesktop": true,
      "serverUrl": "http://192.168.1.50:8080",
      "lockedByEnv": false,
      "appVersion": "v1.0.0"
    }
    ```
    (`"serverUrl": null` when unconfigured.)
  - `POST /_desktop/test` body `{ "serverUrl": "http://192.168.1.50:8080" }`:
    - Normalizes and validates `serverUrl`.
    - Performs `GET <serverUrl>/health` from Go (5s timeout, bypasses browser CORS).
    - Parses JSON response and confirms it has a valid Open POS `status` field (`"healthy"` or `"unhealthy"`).
    - Returns `200 OK`:
      - Reachable & healthy: `{ "ok": true, "status": "healthy", "database": "up", "version": "v1.0.0" }`
      - Reachable & DB down: `{ "ok": false, "status": "unhealthy", "database": "down", "version": "v1.0.0", "error": "Máy chủ đang mất kết nối cơ sở dữ liệu." }`
      - Unreachable / invalid: `{ "ok": false, "error": "Không thể kết nối tới địa chỉ này..." }`
  - `PUT /_desktop/config` body `{ "serverUrl": "http://192.168.1.50:8080" }`:
    - Returns `409 Conflict` if `lockedByEnv === true`.
    - Validates `serverUrl`, persists `config.json`, calls `proxy.SetTarget(parsed)`, and returns `200 OK` with updated config payload.
- **SPA fallback update**: exclude `/_desktop` and `/_desktop/*` from `spaFallback()` so unknown `/_desktop/*` methods/paths return `404` / `405` rather than `index.html`.
- **Build version**: `var appVersion = "dev"` in `apps/desktop/main.go`, injected via `-ldflags="-X main.appVersion=<version>"`.

### 4.3 Shared Frontend Integration (`apps/web`)

`apps/web` remains 100% standard React with zero Wails JS imports so one frontend build serves both `open-pos` and `pos-desktop`.

- **Desktop detection (`apps/web/src/lib/desktop-config.ts`)**:
  - `loadDesktopConfig()` fetches `GET /_desktop/config` once at app boot (in `__root.tsx` `beforeLoad`, before `hydrateSession()`).
  - Treats the runtime as Desktop **only** when response is `200 OK`, `Content-Type` includes `application/json`, and `data.isDesktop === true`. On any `404` or non-JSON response (normal browser), stores `{ isDesktop: false }` and proceeds with zero UX changes.
- **First-run Server Setup Screen (`DesktopServerSetup`)**:
  - Shown by `RootComponent` whenever `isDesktop === true && serverUrl === null` (before rendering `<Outlet />` or calling auth APIs).
  - Branded card:
    - Input for server address (placeholder `http://192.168.1.50:8080`; helper normalizes bare `192.168.1.50:8080` to `http://192.168.1.50:8080` on blur/submit with clear preview).
    - **"Kiểm tra kết nối"** button calling `POST /_desktop/test` and showing green/red inline status + server version.
    - **"Lưu & Kết nối"** button calling `PUT /_desktop/config` (runs a connection check first or allows saving a reachable URL; if the server is temporarily offline during pre-setup, shows the test error clearly and offers an explicit secondary "Vẫn lưu địa chỉ này" confirmation so initial setup isn't hard-blocked if configuring ahead of server start).
    - After saving, clears query cache, hydrates session against the new server, and navigates to `/auth/login`.
- **Changing Server URL in Settings (`/settings`)**:
  - Visible only when `isDesktop === true` under **Thông tin** (`scope="device"`).
  - Displays current `serverUrl` and **"Đổi địa chỉ máy chủ"** button (disabled with note *"Đang khóa bởi biến môi trường OPENPOS_SERVER_URL"* if `lockedByEnv === true`).
  - Clicking opens a modal reusing the same test-and-save form. On save: clears local `useSessionStore`, clears `queryClient`, reloads/navigates to `/auth/login` against the new server.
- **Desktop ↔ Server Version-Mismatch Notice (LAN-only)**:
  - When `isDesktop === true`, both `appVersion` and server `/health` `version` are non-`"dev"`, and `appVersion !== serverVersion`:
  - Show a subtle warning banner inside `/settings` → **Thông tin**: *"Phiên bản app Desktop (`<appVersion>`) khác phiên bản máy chủ (`<serverVersion>`). Nên cài bản Desktop khớp phiên bản máy chủ để tránh lỗi tương thích."*

### 4.4 Windows Installer Packaging (`apps/desktop/build/windows/`)

- Uses Wails v3's NSIS packaging (`apps/desktop/build/windows/Taskfile.yml` → `create:nsis:installer`) with `INSTALL_SCOPE=machine` (`Program Files\Open POS\Open POS`, Start Menu + Desktop shortcut, WebView2 runtime bootstrapper bundled).
- **Version stamping for Windows metadata**:
  - Windows `VIProductVersion` / `VIFileVersion` in `project.nsi` and `info.json` require strict 3-part numeric `MAJOR.MINOR.PATCH` (appended with `.0` by `project.nsi`).
  - A small helper script (`scripts/stamp-desktop-version.ts`) extracts `MAJOR.MINOR.PATCH` from the release tag (e.g. `v1.2.3-rc.1` → `1.2.3`, or `0.0.0` for non-semver dev builds) and updates `apps/desktop/build/windows/info.json` and passes `-DINFO_PRODUCTVERSION=<semver>` to `makensis`, while the full tag string (`v1.2.3-rc.1`) is injected into `main.appVersion` and the installer output filename `open-pos-desktop-setup_<version>_windows_amd64.exe`.

---

## 5. CI/CD Pipeline, Production Smoke Test, and Hardware Budget

### 5.1 Continuous Integration (`.github/workflows/ci.yml`)

Retain existing Go jobs (`unit`, `integration`, `lint`) and add:
- **`frontend`** (`ubuntu-latest`, Bun):
  - `bun install --frozen-lockfile`
  - `apps/web`: `oxlint`, `bun test`, `tsc -b && vite build`
  - `apps/guest`: `oxlint`, `bun test`, `tsc -b && vite build`
  - `scripts`: `bun test scripts/`
- **`desktop`** (`windows-latest`, Go 1.27):
  - Runs `go test -race ./...` in `apps/desktop`.
  - Verifies `CGO_ENABLED=0 go build` of `apps/desktop` using the checked-in `apps/desktop/frontend/dist/.gitkeep` so it runs in parallel without waiting on `frontend`.
- **`smoke`** (`ubuntu-latest` + `postgres:18-alpine`, depends on `frontend` + `unit`):
  - Builds the single `linux/amd64` `open-pos` binary embedding `web` + `guest` and runs `scripts/prod-smoke-test.ts`.

### 5.2 Release Pipeline (`.github/workflows/release.yml`)

- **Triggers**:
  - `push: tags: ['v*']` → full build, smoke test, and **GitHub Release publish** (tags containing `-` marked as prerelease).
  - `workflow_dispatch` (optional `version` input, defaults to `v0.0.0-dev.<short-sha>`) → full build and smoke test, uploading all release files as **workflow artifacts** without publishing a GitHub Release.
- **Jobs**:
  1. **`frontend`** (`ubuntu-latest`):
     - Installs workspace dependencies (`bun install --frozen-lockfile`).
     - Builds `apps/web` with `VITE_APP_BUILD=<version>` and `apps/guest`.
     - Uploads `web-dist` and `guest-dist` artifacts.
  2. **`server-build`** (`ubuntu-latest`, `needs: [frontend]`, matrix: `linux/amd64`, `linux/arm64`, `windows/amd64`):
     - Downloads `web-dist` into `apps/server/internal/webui/dist` and `guest-dist` into `apps/server/internal/guestui/dist`.
     - Builds `open-pos` (`open-pos.exe` on Windows) with `CGO_ENABLED=0` and `-trimpath -ldflags="-s -w -X .../buildinfo.Version=... -X .../buildinfo.Commit=... -X .../buildinfo.BuildTime=..."`.
     - Runs `open-pos --version` on the native `linux/amd64` build to verify ldflags injection.
     - Packages each target with `deploy/release/.env.example` and `deploy/release/README.txt`:
       - `open-pos_<version>_windows_amd64.zip`
       - `open-pos_<version>_linux_amd64.tar.gz`
       - `open-pos_<version>_linux_arm64.tar.gz`
  3. **`smoke-test`** (`ubuntu-latest` + `postgres:18-alpine`, `needs: [server-build]`):
     - Extracts `open-pos_<version>_linux_amd64.tar.gz` and executes `bun run scripts/prod-smoke-test.ts` against the extracted binary.
     - Appends measured cold-start time (ms) and steady-state RSS (MiB) to `$GITHUB_STEP_SUMMARY`.
     - Blocks `publish` on failure.
  4. **`desktop-windows`** (`windows-latest`, `needs: [frontend]`):
     - Downloads `web-dist` into `apps/desktop/frontend/dist`.
     - Installs pinned `wails3` CLI; verifies `makensis` is available (installs via Chocolatey if absent).
     - Runs `go test ./...` in `apps/desktop`.
     - Stamps version into `apps/desktop/build/windows/info.json`, generates `.syso` + WebView2 bootstrapper, builds `pos-desktop.exe` (`-tags production -trimpath -ldflags="-w -s -H windowsgui -X main.appVersion=<version>"`), and runs `makensis` to produce `open-pos-desktop-setup_<version>_windows_amd64.exe`.
  5. **`publish`** (`ubuntu-latest`, `needs: [server-build, smoke-test, desktop-windows]`):
     - Collects all 4 artifacts, generates `SHA256SUMS.txt`.
     - On `refs/tags/v*`: publishes GitHub Release via `softprops/action-gh-release@v2` with auto-generated release notes and attaches the 4 release files + `SHA256SUMS.txt`.
     - On `workflow_dispatch`: uploads the 4 files + `SHA256SUMS.txt` as a downloadable workflow artifact.

### 5.3 Production Smoke Test (`scripts/prod-smoke-test.ts`)

Runnable locally via `task smoke` and in CI (`ci.yml` + `release.yml`):

1. **CLI check**: executes `<binary> --version` and asserts output contains expected `<version>`.
2. **Hardening check**: confirms binary refuses startup when `APP_ENV=production` and `CORS_ALLOWED_ORIGINS=*` or `DATABASE_URL` is missing (non-zero exit).
3. **Pass 1 (initial boot + migrations)**: starts `<binary>` with `APP_ENV=production`, `BIND_HOST=127.0.0.1`, ephemeral `PORT`, `STAFF_LAN_URL=http://192.168.1.50:8080`, fresh migrated `DATABASE_URL`, temp `MEDIA_DIR`.
   - Verifies `/health` returns `200` with `status: "healthy"`, `database: "up"`, `version: <version>`, and no secret fields.
   - Verifies `/swagger/index.html` returns `404` and `/_desktop/config` returns `404`.
   - Verifies `/`, `/tables` (SPA fallback), and `/guest/` return `200 text/html`.
   - Verifies anonymous `GET /api/v1/tables` returns `401`.
   - Bootstraps Manager (`POST /api/v1/auth/bootstrap`), signs in (`POST /api/v1/auth/login`), verifies protected reads: `GET /api/v1/tables` (`200`) and `GET /api/v1/system/local-access` (`configured: true, url: "http://192.168.1.50:8080"`).
   - Sends `SIGTERM` and verifies exit code `0`.
4. **Pass 2 (warm-DB cold-start & RSS measurement)**:
   - Spawns `<binary>` against the already-migrated database and records elapsed time from process spawn to first `200` on `GET /health` (**cold start ms**).
   - Performs an authenticated login + protected read, then reads process RSS (`/proc/<pid>/status` `VmRSS` on Linux, `tasklist` / PowerShell WorkingSet on Windows) and records **RSS MiB**.
   - Sends `SIGTERM` and verifies exit code `0`.

### 5.4 Hardware Budget Settlement (ADR-076)

Resolves the `20 ms` vs `50 ms` discrepancy noted in [`phase-11-clients-over-lan-and-single-binary.md`](../../backlog/phase-11-clients-over-lan-and-single-binary.md):

- **Measured artifact**: the full production single binary (`open-pos` with embedded `apps/web` and `apps/guest` SPAs) starting against an already-migrated local PostgreSQL 18 instance (first-time migration DDL is excluded from steady-start timing).
- **Target hardware budget**:
  - **Resident memory (RSS):** `< 30 MB` steady-state after representative authenticated traffic.
  - **Cold start:** `< 50 ms` from process spawn to ready `/health` `200` on the target local terminal.
- **CI enforcement vs reporting**: because GitHub Actions shared runners exhibit variable scheduling latency and TCP round-trip overhead to a containerized Postgres service, `prod-smoke-test.ts` always prints exact `cold_start_ms` and `rss_mb`, enforces `< 30 MB` RSS in all environments, enforces `< 500 ms` cold start in default CI mode, and enforces the strict `< 50 ms` cold start / `< 30 MB` RSS budget when run with `--strict-budget` on target hardware.

---

## 6. Testing Strategy

1. **Go unit tests (`apps/server`)**:
   - `internal/platform/config/config_test.go`: `BIND_HOST` validation, `APP_ENV` validation, production refusal of missing `DATABASE_URL` and `CORS_ALLOWED_ORIGINS=*`, `STAFF_LAN_URL` validation/normalization (rejects query/userinfo/fragment, strips trailing slash), `.env` fallback to executable directory.
   - `internal/webui/handler_test.go`: `/_desktop` and `/_desktop/*` return `404` (never `index.html`).
   - System local-access handler test: returns `configured: true/false`, requires authentication (`401` anonymous), accessible to Cashier/Barista/Manager.
   - Health handler test: returns `version`, `status`, `database`, omits DB error details on failure.
2. **Go unit tests (`apps/desktop`)**:
   - `config_test.go`: `NormalizeServerURL`, atomic save/load, `OPENPOS_SERVER_URL` override precedence & `lockedByEnv`.
   - `routes_test.go`: `GET /_desktop/config` (unconfigured vs configured), `POST /_desktop/test` (against `httptest.Server` healthy, unhealthy, non-POS HTML, unreachable), `PUT /_desktop/config` (saves, swaps `DynamicProxy` target live, rejects `409` when `lockedByEnv`), `503` when unconfigured, `502` when target unreachable.
3. **Frontend unit tests (`apps/web`)**:
   - `desktop-config.test.ts`: detection (`200 JSON isDesktop:true` vs `404` vs `200 HTML` fallback), URL normalization helper.
   - `connection-banner` / `local-access-qr` / `desktop-server-setup` component/logic tests.
4. **End-to-end production smoke test (`scripts/prod-smoke-test.ts`)**:
   - Full binary lifecycle, production hardening assertions, auth + protected read, cold-start & RSS metrics, verified locally (`task smoke`) and in CI (`ci.yml` + `release.yml`).
5. **Manual LAN & Desktop verification checklist (UAT)**:
   - Run `open-pos.exe` on Windows bound to a LAN IP with public Internet disconnected; verify cash takeaway tracer bullet from another device on the LAN.
   - Scan Local Access QR on a phone over staff LAN; verify PIN sign-in required.
   - Install `open-pos-desktop-setup_*.exe` on Windows; verify first-run server URL prompt, connection test, save, restart persistence, and changing server URL from `/settings` + from `ConnectionBanner`.

---

## 7. Files to Create or Update

| Area | Files |
| :--- | :--- |
| Server config, buildinfo, routes | `apps/server/internal/platform/buildinfo/buildinfo.go`, `apps/server/internal/platform/config/config.go` (+ tests), `apps/server/internal/platform/system/local_access.go` (+ tests), `apps/server/cmd/api/main.go`, `apps/server/internal/webui/handler.go` (+ tests) |
| Desktop config & dynamic proxy | `apps/desktop/config.go` (+ tests), `apps/desktop/routes.go` (+ tests), `apps/desktop/main.go`, `apps/desktop/build/windows/Taskfile.yml` |
| Shared Web UI | `apps/web/src/lib/desktop-config.ts`, `apps/web/src/features/desktop/components/desktop-server-setup.tsx`, `apps/web/src/features/desktop/components/change-server-dialog.tsx`, `apps/web/src/components/connection-banner.tsx`, `apps/web/src/features/settings/components/local-access-qr-section.tsx`, `apps/web/src/features/settings/components/settings-view.tsx`, `apps/web/src/routes/__root.tsx` |
| CI/CD & scripts | `.github/workflows/ci.yml`, `.github/workflows/release.yml`, `scripts/prod-smoke-test.ts`, `scripts/stamp-desktop-version.ts`, `Taskfile.yml`, `apps/server/Taskfile.yml` |
| Deployment & docs | `deploy/docker-compose.prod.yml`, `deploy/.env.prod.example`, `deploy/release/.env.example`, `deploy/release/README.txt`, `docs/operations/deployment.md`, `spec/decisions.md` (ADR-076, ADR-077), `ROADMAP.md`, `docs/backlog/phase-11-clients-over-lan-and-single-binary.md` |
