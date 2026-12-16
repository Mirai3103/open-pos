# Open POS Windows Launcher — Phase L1 (Core Control Panel & Setup Wizard) Design

**Date:** 2026-12-15
**Status:** Draft (pending user review)
**Scope:** Functional Phase L1 of `apps/launcher` — first-run Setup Wizard, Hybrid PostgreSQL 18 + `open-pos.exe` provisioning, XAMPP/Laragon-style Service Control Panel, Live Log Viewer, LAN & Local Access QR, Windows Firewall helper, System Tray, Auto-Start, and Settings screen (with architectural seams ready for L2 and L3).
**Predecessors:**
- [`2026-12-15-mygo-launcher-scaffold-design.md`](2026-12-15-mygo-launcher-scaffold-design.md) (`apps/launcher` MyGo v1.0 Native UI scaffold)
- [`2026-12-14-phase-11-lan-packaging-and-cicd-design.md`](2026-12-14-phase-11-lan-packaging-and-cicd-design.md) (`apps/server` single binary, `.env` contract, `/health`, Local Access QR, GitHub Releases)
- [`2026-12-04-the-may-coffee-rebrand-design.md`](2026-12-04-the-may-coffee-rebrand-design.md) (The MAY Coffee Light/Dark & status color tokens)
**Domain authority:** [`CONTEXT.md`](../../../CONTEXT.md)

---

## 1. Goal & 3-Phase Launcher Roadmap

Open POS runs on Windows at a cafe host machine as two local processes: **PostgreSQL 18** and the single-binary **`open-pos.exe`** server (embedding both `apps/web` and `apps/guest`). Non-technical cafe operators should not have to install PostgreSQL manually, hand-edit `.env` files, run `initdb`, configure Windows Firewall via command line, or keep terminal windows open.

To keep each specification, plan, and verification pass tight and shippable, **Open POS Launcher** is decomposed into three sequential phases:

| Phase | Scope | Depends On |
| --- | --- | --- |
| **L1 (this spec)** | First-run Setup Wizard, Workspace `<DataDir>`, Hybrid PG 18 + `open-pos.exe` provisioning, DB init & Manager bootstrap, Control Panel (Start/Stop/Restart/Health/PID/Uptime), Live Logs, LAN & QR + Firewall helper, System Tray, Auto-Start with Windows, Settings screen (L1 switches active; schema & UI slots ready for L2/L3). | `apps/launcher` scaffold |
| **L2 (next spec)** | 1-click Manual Backup & Restore (`pg_dump` custom format + `data/media` bundle + version manifest) and Scheduled Auto-Backup (interval/daily toggle, secondary local/USB destination, retention policy). | L1 |
| **L3 (future spec)** | Safe `open-pos.exe` Updater from GitHub Releases (pre-update L2 backup, `/health` verification, automatic rollback, auto-check/auto-update toggles) and optional **Windows Service Mode** (installing/managing PG 18 & `open-pos.exe` via Windows SCM). | L1 + L2 |

### Explicit Non-Goals for L1
- No backup/restore archive engine or backup scheduler (L2).
- No in-app binary auto-updater / rollback flow or `plugins/updater` wiring (L3).
- No Windows Service Control Manager (SCM) registration (L3).
- No remote/external PostgreSQL host management (L1 always provisions and manages a dedicated local PostgreSQL 18 cluster bound to `127.0.0.1`).
- No modifications to `apps/server`, `apps/web`, `apps/guest`, or `apps/desktop`.

---

## 2. Architecture & Go Package Layout

`apps/launcher` follows modern Go and Windows desktop engineering practices: strict separation between pure-Go operational packages (`internal/*`, zero `mygo/ui` imports) and the retained-mode MyGo Native UI adapter (`internal/ui`), explicit `context.Context` propagation, structured logging (`log/slog`), wrapped sentinel errors, atomic file writes, zero package-level mutable state, and `CGO_ENABLED=0` throughout (using `golang.org/x/sys/windows` for Windows-native syscalls).

```text
apps/launcher/
├── main.go                    # Entry point: single-instance lock, slog setup, dependency wiring, MyGo window & tray
├── automation_e2e.go          # //go:build e2e (existing)
├── resources/
│   └── icon.png               # Embedded app/tray icon
└── internal/
    ├── workspace/             # <DataDir> layout, validation (writable/disk space/warnings), pointer resolution, existing-data detection
    ├── config/                # Versioned launcher.json schema (L1 + L2/L3 extension blocks), atomic save/load, server .env generator
    ├── provision/             # Hybrid local/online provisioning for PG 18 EDB ZIP & GitHub Releases open-pos, SHA256 verify, safe unzip
    ├── bootstrap/             # PostgreSQL 18 initdb, DB creation, and POST /api/v1/auth/bootstrap Manager creation
    ├── supervisor/            # ServiceManager interface, ProcessSupervisor (pg_ctl + Job Object server), health polling, log ring-buffer & rotation
    ├── sysnet/                # LAN IPv4 discovery (virtual-adapter filtering), TCP port check, pure-Go QR PNG, Windows Firewall probe/UAC rule
    ├── app/                   # Application coordinator orchestrating Wizard pipeline, Control Panel actions, Settings apply, and state snapshots
    └── ui/                    # MyGo v1.0 Native UI (theme tokens, Wizard views, Control Panel shell, Overview, Logs, LAN/QR, Settings, Tray)
```

### Key Architectural Seams (Ready for L2 & L3)
1. **`supervisor.ServiceManager` interface**:
   ```go
   type ServiceID string

   const (
       ServicePostgres ServiceID = "postgres"
       ServiceServer   ServiceID = "server"
   )

   type ServiceManager interface {
       StartAll(ctx context.Context) error
       StopAll(ctx context.Context) error
       Start(ctx context.Context, id ServiceID) error
       Stop(ctx context.Context, id ServiceID) error
       Restart(ctx context.Context, id ServiceID) error
       Snapshot() SystemSnapshot
       Subscribe(fn func(SystemSnapshot)) (unsubscribe func())
       Logs(id ServiceID) LogReader
   }
   ```
   L1 implements `ProcessSupervisor`. L3 adds `WindowsServiceManager` behind the exact same interface without changing `internal/app` or `internal/ui`.
2. **Versioned `config.Config` (`schema_version: 1`)**: reserves optional typed structs (`Backup`, `Update`, `ServiceMode`) with safe defaults so L2 and L3 settings serialize cleanly without breaking L1 workspaces.
3. **Privilege separation**: the Launcher always runs as a **standard non-elevated Windows user** (no UAC prompt at startup, full compatibility with PostgreSQL `initdb`/`pg_ctl`). Only explicit Windows Firewall rule creation invokes a one-shot UAC elevation call (`ShellExecuteW` with `"runas"`).

---

## 3. Workspace Layout (`<DataDir>`) & Configuration

### 3.1 Self-Contained `<DataDir>` Directory Structure
Every mutable file owned by the cafe installation lives inside one user-selected root directory (suggested default: `C:\OpenPOS`):

```text
<DataDir>/
├── launcher.json              # Non-secret launcher & service configuration (JSON)
├── runtime/
│   ├── .tmp/                  # Staging area for downloads & archive extraction (cleaned on finish)
│   ├── postgres/              # Extracted EDB PostgreSQL 18 binaries (bin/, lib/, share/)
│   └── server/
│       ├── open-pos.exe       # Extracted Open POS single binary
│       └── .env               # Generated by Launcher for open-pos.exe (contains DATABASE_URL)
├── data/
│   ├── pgdata/                # PostgreSQL 18 data cluster (initialized by initdb)
│   └── media/                 # MEDIA_DIR for uploaded catalog images
├── backups/                   # Created in L1; populated by L2 backup engine
└── logs/
    ├── launcher.log           # Launcher operational logs (slog, secrets redacted)
    ├── postgres.log           # PostgreSQL server log (pg_ctl -l)
    └── server.log             # Open POS server stdout/stderr (size-rotated)
```

### 3.2 Workspace Pointer Resolution & Re-Attaching Existing Data
On startup, `workspace.Resolve()` determines the active `<DataDir>` in this order:
1. **Portable override**: if `<exe-dir>/launcher.json` exists next to `open-pos-launcher.exe`, use `<exe-dir>` as `<DataDir>`.
2. **User preference pointer**: otherwise read `data_dir` from `mygo/plugins/preferences` (`%APPDATA%\Open POS Launcher\`).
3. **First-run mode**: if no pointer exists (or the pointed directory no longer exists), launch into the **Setup Wizard**.

If the user picks a folder in Step 1 of the Wizard that already contains `data/pgdata/PG_VERSION` and `launcher.json` (for example after reinstalling Windows or moving a data drive), `workspace.Inspect()` flags `HasExistingInstallation = true` and the Wizard offers **"Mở lại dữ liệu có sẵn"** — preserving the existing database, `.env`, and Manager accounts instead of re-initializing.

### 3.3 `launcher.json` Schema & Atomic Persistence
```json
{
  "schema_version": 1,
  "postgres": {
    "port": 5432,
    "user": "cafe_pos",
    "database": "cafe_pos"
  },
  "server": {
    "port": 8080,
    "lan_enabled": true,
    "lan_ip": "192.168.1.50"
  },
  "behavior": {
    "open_at_login": false,
    "auto_start_services": true,
    "minimize_to_tray_on_close": true,
    "auto_restart_on_crash": true
  },
  "ui": {
    "theme": "system"
  },
  "backup": {
    "auto_enabled": false
  },
  "update": {
    "auto_check": false,
    "auto_apply": false
  },
  "service_mode": {
    "enabled": false
  }
}
```
- **Secret isolation**: the PostgreSQL password is **not** stored in `launcher.json`. It is stored only inside `<DataDir>/runtime/server/.env` (as part of `DATABASE_URL`), which is written with restricted permissions and excluded from all log output. When `config.WriteServerEnv()` regenerates `.env` (for example after changing `server.port` or `lan_ip`), it preserves the existing `DATABASE_URL` password while updating host/port/LAN fields.
- **Generated `<DataDir>/runtime/server/.env`**:
  ```dotenv
  APP_ENV=production
  BIND_HOST=0.0.0.0
  PORT=8080
  DATABASE_URL=postgres://cafe_pos:<generated-secret>@127.0.0.1:5432/cafe_pos?sslmode=disable
  MEDIA_DIR=<DataDir>\data\media
  STAFF_LAN_URL=http://192.168.1.50:8080
  CORS_ALLOWED_ORIGINS=
  ```
  When `server.lan_enabled` is `false`, `BIND_HOST` is set to `127.0.0.1` and `STAFF_LAN_URL` is set to `""`.
- **Atomic file writes**: every write to `launcher.json` and `.env` writes to `<path>.tmp` in the same directory, calls `f.Sync()`, closes, and replaces the destination via atomic rename (`os.Rename` / Windows `MoveFileExW` with `MOVEFILE_REPLACE_EXISTING | MOVEFILE_WRITE_THROUGH`) so sudden power loss cannot leave a truncated config file.

---

## 4. Hybrid Provisioning (`internal/provision`)

Both runtime components — **PostgreSQL 18 portable** and **`open-pos.exe`** — use the same Hybrid discovery and installation pipeline.

### 4.1 Discovery Priority
For each component, `provision.Detect(dataDir, exeDir)` checks in order:
1. **Already installed in `<DataDir>/runtime/`**:
   - PostgreSQL: `runtime/postgres/bin/{pg_ctl.exe, initdb.exe, postgres.exe, pg_isready.exe, createdb.exe}` all exist and `postgres.exe --version` reports major version `18`.
   - Server: `runtime/server/open-pos.exe` exists and `open-pos.exe --version` succeeds.
2. **Bundled / local sibling next to `open-pos-launcher.exe`**:
   - Detects `postgresql-18*-windows-x64-binaries.zip` or `postgres/` folder, and `open-pos.exe` or `open-pos_*_windows_amd64.zip` in `<exe-dir>`.
3. **User-selected local override**:
   - On Wizard Step 2, the user can click **"Chọn file local…"** to pick a `.zip`, `.exe`, or extracted `postgres` directory on disk (supporting completely offline cafe setups or custom dev builds).
4. **Automatic online download**:
   - **PostgreSQL 18**: downloads the pinned official EnterpriseDB portable archive (`https://get.enterprisedb.com/postgresql/postgresql-<pinned-18.x-y>-windows-x64-binaries.zip`) defined in `internal/provision/manifest.go` along with its verified `SHA256` digest (the exact minor version and SHA256 digest are verified directly against the live EDB artifact at implementation time and recorded in `manifest.go`).
   - **`open-pos.exe`**: queries `GET https://api.github.com/repos/Mirai3103/open-pos/releases/latest`, selects `open-pos_<version>_windows_amd64.zip` and `SHA256SUMS.txt` from the same release, and verifies the archive's SHA256 digest against `SHA256SUMS.txt`.

### 4.2 Download, Checksum & Extraction Safety
- All downloads accept a cancellable `context.Context`, stream to `<DataDir>/runtime/.tmp/<file>.part`, and emit throttled progress events (`DownloadedBytes`, `TotalBytes`, `BytesPerSec`, `Stage`).
- **Mandatory SHA256 verification** for online downloads; mismatch immediately deletes the `.part` file and returns a typed `ErrChecksumMismatch`.
- **Zip Slip protection**: every archive entry path is cleaned and verified via `filepath.Rel(destRoot, targetPath)` to reject `..` traversal or absolute paths.
- **Atomic activation**: archives extract into `<DataDir>/runtime/.tmp/<component>-stage`, validate required executables (`--version`), and swap into `<DataDir>/runtime/<component>` via atomic rename so interrupted downloads never leave a half-extracted runtime.

---

## 5. Setup Wizard & Idempotent Bootstrap (`internal/bootstrap`)

When no configured workspace exists, the Launcher opens directly into a 4-step Setup Wizard.

### Step 1 — Choose Data Directory (`<DataDir>`)
- Default path `C:\OpenPOS`, editable input + **"Chọn thư mục…"** button (`mygo.Dialog.Open{Directory: true}`).
- Live validation:
  - Verifies write permission via a temporary probe file.
  - Checks free disk space (`GetDiskFreeSpaceExW`); warns (non-blocking) if `< 2 GB`, blocks if `< 500 MB`.
  - Shows a non-blocking warning banner (with quick-apply `> Dùng đường dẫn đề xuất: C:\OpenPOS`) if the path is inside `Program Files`, `Windows`, `Downloads`, or `Temp`.
- If an existing Open POS installation is detected in the selected directory, displays a prominent card with **"Mở lại dữ liệu có sẵn"** (skips Steps 2–4 if runtimes exist, or jumps straight to provisioning missing runtimes without touching `pgdata`).

### Step 2 — Runtime Components (Hybrid)
- Two status cards: **PostgreSQL 18** and **Open POS Server**.
- Each card shows its resolved source (`Đã có sẵn`, `Tìm thấy cạnh Launcher`, `Chọn từ máy`, or `Tải tự động từ Internet`) and a **"Chọn file local…"** button to switch to an offline file at any time.

### Step 3 — Manager Account, Ports & LAN
- **First Manager Account** (required, validated inline against `apps/server`'s `BootstrapManagerRequest` rules):
  - `display_name`: 2–120 characters (default suggestion: `"Quản lý cửa hàng"`).
  - `login_code`: 2–24 alphanumeric Unicode characters (default: `"MGR01"`).
  - `pin`: 4–8 numeric digits (masked password field + show/hide toggle) + confirm PIN field.
- **Network & Ports**:
  - Open POS HTTP port (default `8080`, live TCP bind check to flag conflicts).
  - Toggle **"Cho phép máy nhân viên truy cập qua mạng LAN"** (default `ON`, sets `BIND_HOST=0.0.0.0`) + dropdown of detected physical LAN IPv4 addresses (sets `STAFF_LAN_URL=http://<ip>:<port>`) + checkbox **"Mở cổng Windows Firewall cho mạng nội bộ"** (default `ON`).
- **Advanced (`ui.Collapsible`, collapsed by default)**:
  - PostgreSQL port (default `5432`, live TCP bind check).
  - PostgreSQL DB password: pre-generated 32-character URL-safe alphanumeric secret via `crypto/rand` (masked, with reveal/copy/regenerate/custom edit controls).

### Step 4 — Automated Setup Pipeline
Executes 6 idempotent stages sequentially with per-step progress, live status text, and a **"Thử lại"** action on failure (skipping already-completed stages):

1. **Provision runtimes**: install/verify PostgreSQL 18 and `open-pos.exe` in `<DataDir>/runtime/`.
2. **Initialize PostgreSQL 18 cluster** (skipped if `data/pgdata/PG_VERSION` already exists):
   - Writes the DB password to a temporary file (`0600`) inside `runtime/.tmp/`, runs:
     ```text
     initdb.exe -D <pgdata> -U cafe_pos --pwfile=<tmp-pwfile> --encoding=UTF8 --locale-provider=builtin --builtin-locale=C.UTF-8 --auth=scram-sha-256
     ```
     and deletes `<tmp-pwfile>` immediately in a `defer` (password never appears in process command lines).
   - Appends managed settings to `postgresql.conf`: `listen_addresses = '127.0.0.1'` (database is never exposed on LAN) and `port = <pgPort>`.
3. **Start PostgreSQL & ensure database**: starts PG via `pg_ctl`, waits for `pg_isready`, and creates database `cafe_pos` if absent (connecting via `PGPASSWORD` env on `createdb.exe` / `psql.exe` with `CREATE_NO_WINDOW`).
4. **Write configuration**: atomically writes `<DataDir>/launcher.json`, `<DataDir>/runtime/server/.env`, and persists `<DataDir>` in `preferences`.
5. **Configure Windows Firewall** (if checked): invokes one-shot UAC `netsh` rule for Private profile on `<serverPort>`. If the user cancels UAC, records a non-fatal warning toast/banner so setup still completes (can be retried anytime from LAN & QR or Settings).
6. **Start Open POS Server & bootstrap Manager**:
   - Starts `open-pos.exe` (which runs embedded SQL migrations automatically) and polls `GET http://127.0.0.1:<serverPort>/health` until `200 OK` with `"status":"healthy","database":"up"` (timeout 30s).
   - Calls `POST http://127.0.0.1:<serverPort>/api/v1/auth/bootstrap` with `{display_name, login_code, pin}`. Accepts `201 Created` (new Manager created) and treats `409 Conflict` (Manager already exists in an existing DB) as success.
   - Transitions automatically to the **Control Panel** with both services running and a primary **"Mở Open POS"** button.

---

## 6. Service Supervision, Logs, LAN/Firewall & Tray

### 6.1 `ProcessSupervisor` (`internal/supervisor`)
All child processes launch with `windows.CREATE_NO_WINDOW` so no console windows flash on screen.

- **PostgreSQL 18 lifecycle**:
  - **Start**: checks `<pgdata>/postmaster.pid`. If an active `postgres.exe` process already owns that PID for this data dir, adopts it cleanly; if stale, logs and lets `pg_ctl` recover. Runs `pg_ctl.exe -D <pgdata> -l <logs/postgres.log> -o "-p <pgPort> -h 127.0.0.1" -w -t 30 start` and reads the server PID from line 1 of `postmaster.pid`.
  - **Health poll (every 5s)**: runs `pg_isready.exe -h 127.0.0.1 -p <pgPort> -U cafe_pos -d cafe_pos` (2s timeout) and verifies PID liveness.
  - **Stop**: runs `pg_ctl.exe -D <pgdata> -m fast -w -t 15 stop` to flush WAL cleanly; falls back to `-m immediate` only if `-m fast` times out after 15s.
- **Open POS Server lifecycle**:
  - **Start**: verifies PostgreSQL is healthy first (or starts it when called via `StartAll`), spawns `<DataDir>/runtime/server/open-pos.exe` with working directory `<DataDir>/runtime/server`, assigns the child handle to a **Windows Job Object** configured with `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE` (preventing orphan server processes if the Launcher terminates abnormally), and polls `GET http://127.0.0.1:<port>/health` until `200 healthy` (recording `version` from the health payload).
  - **Health poll (every 5s)**: checks process liveness and `GET http://127.0.0.1:<port>/health` (3s timeout), updating `LastCheckedAt`, `HealthStatus`, and `Version`.
  - **Stop**: terminates the child process cleanly and waits up to 10s for exit before closing handles (and releasing the TCP port).
- **Strict dependency ordering**:
  - `StartAll`: PostgreSQL (`Running` + healthy) → Open POS Server (`Running` + `/health` `200`).
  - `StopAll`: Open POS Server (`Stopped`) → PostgreSQL (`pg_ctl stop -m fast`).
- **Crash auto-restart (configurable via Settings switch)**:
  - If `open-pos.exe` exits unexpectedly while desired state is `Running` and `auto_restart_on_crash` is enabled, restarts with exponential backoff (`2s → 5s → 15s`, maximum 3 automatic retries within a rolling 2-minute window). Exceeding the threshold transitions the service to `Error`, preserves the last error log lines, and emits a Windows Notification (`mygo.NewNotification`).

### 6.2 Ring-Buffer & Rotated Logging
- **File rotation**: `server.log` and `launcher.log` use a pure-Go size-rotating writer (`10 MB` per file, max `5` backup files = `50 MB` cap per log). `postgres.log` is rotated before `pg_ctl start` whenever its size exceeds `10 MB`.
- **In-memory viewer buffer**: each service maintains a thread-safe ring buffer of the latest `1,000` lines.
- **Structured server log formatting**: `apps/server` emits JSON `slog` lines to stdout/stderr. The log parser extracts `time`, `level`, `msg`, and key attributes into readable single-line entries (`13:45:02 [INFO] starting pos-cafe backend bind_addr=0.0.0.0:8080`), falling back to raw text for non-JSON lines (and preserving raw lines in `server.log`).
- **Secret redaction**: `DATABASE_URL`, PostgreSQL passwords, and Manager PINs are never passed to `slog` or stored in `launcher.log`.

### 6.3 LAN Networking, Local Access QR & Windows Firewall (`internal/sysnet`)
- **LAN IPv4 discovery**: enumerates `net.Interfaces()`, filters out down/loopback interfaces, link-local (`169.254.0.0/16`), and common virtual adapter names (`vEthernet`, `Hyper-V`, `WSL`, `Docker`, `VMware`, `VirtualBox`, `Tailscale`, `ZeroTier`, `Loopback`), prioritizing RFC1918 addresses (`192.168.x.x`, `10.x.x.x`, `172.16–31.x.x`). All non-loopback IPv4s remain selectable if needed.
- **Local Access QR**: encodes **only** `STAFF_LAN_URL` (no credentials or tokens, per `CONTEXT.md`) using a pure-Go QR generator (`github.com/skip2/go-qrcode`) into an in-memory PNG displayed directly in MyGo `ui.Image`.
- **Windows Firewall**:
  - **Status check (no Admin required)**: runs `netsh advfirewall firewall show rule name="Open POS Server (TCP <port>)"` (`CREATE_NO_WINDOW`) to display live status (`Đã mở` / `Chưa mở`).
  - **Open rule (one-shot UAC)**: calls Windows `ShellExecuteW` with verb `"runas"` on `netsh.exe` to add an inbound TCP allow rule on the **`private`** firewall profile only (`dir=in action=allow protocol=TCP localport=<port> profile=private`), then re-checks status.

### 6.4 Desktop Lifecycle: Single Instance, System Tray & Clean Exit
- **Single instance**: `mygo.App.RequestSingleInstanceLock()` prevents duplicate launchers; `OnSecondInstance` restores and focuses the existing window even if hidden in the tray.
- **System Tray (`mygo.NewTray`)**: displays `resources/icon.png` in the Windows notification area with a dynamic tooltip (`Open POS Launcher — Đang chạy (Cổng 8080)` / `Đã dừng` / `Gặp lỗi`) and context menu:
  - `Mở bảng điều khiển`
  - `Mở Open POS (Trình duyệt)` (enabled when server is running)
  - Separator
  - `Khởi động tất cả` / `Dừng tất cả`
  - Separator
  - `Thoát hẳn Launcher`
- **Prevent accidental mid-shift closure**: when `minimize_to_tray_on_close` is `true` (default), clicking the window `X` button cancels close (`e.PreventDefault()`), calls `win.Hide()`, and shows a one-time notification explaining that Open POS is still running in the tray.
- **Explicit quit & OS shutdown**:
  - Choosing **Thoát hẳn Launcher** while services are running shows a native confirmation dialog (`mygo.Dialog.Message`): *"Open POS đang chạy. Dừng tất cả dịch vụ và thoát?"*
  - On confirmed quit or Windows logoff/shutdown (`OnBeforeQuit` with `e.SessionEnding == true`), runs `StopAll` synchronously (with bounded timeout) so `open-pos.exe` stops and PostgreSQL flushes WAL cleanly before the process exits.
- **Open at Windows login**: toggled via `mygo.App.SetOpenAtLogin(...)`; when launched with `--autostart`, starts minimized to tray and triggers `StartAll` automatically if `auto_start_services` is enabled.

---

## 7. Native UI Design (`ui-ux-pro-max` + `mygo-skills`)

### 7.1 Visual Identity & Design System
The Launcher adopts **The MAY Coffee** semantic color system (shared with `apps/web`), supporting both **Light (Cream & Roast)** and **Dark (Espresso)** themes with automatic Windows system theme detection (`mygo.Theme`) and manual override in Settings:

| Semantic Token | Light (Cream & Roast) | Dark (Espresso) | Usage |
| --- | --- | --- | --- |
| `Background` | `#F7F2EA` | `#1A110C` | Window canvas |
| `Surface / Card` | `#FFFDF9` | `#241811` | Service cards, settings groups, wizard card |
| `SurfaceMuted` | `#EFE7DC` | `#2E2017` | Sidebar, log surface, secondary panels |
| `Foreground` | `#2B1810` | `#F3E9DC` | Primary text (≥ 4.5:1 contrast) |
| `MutedForeground` | `#6F5A4B` | `#B9A593` | Descriptions, metadata labels |
| `Border` | `#E2D6C6` | `#3A2A1F` | 1px card & divider borders |
| `Primary` | `#6B3A1E` | `#D9A66B` | Primary CTA fill, active nav indicator |
| `PrimaryText` | `#FFFAF2` | `#1A110C` | Text on primary CTA |
| `Success / Soft` | `#2F7D4F` / `#E5F1E8` | `#6FBF8A` / `#1D2E22` | Running / Healthy badge |
| `Warning / Soft` | `#B7791F` / `#FBF0DC` | `#F2C14E` / `#332A10` | Starting / Firewall warning |
| `Info / Soft` | `#3C6E8F` / `#E4EEF4` | `#7FB1D1` / `#16252F` | LAN / Info banners |
| `Danger / Soft` | `#B42318` / `#FBE9E7` | `#F07167` / `#3A1714` | Error state, destructive actions |

### 7.2 UX Principles Applied (`ui-ux-pro-max`)
- **Zero emoji icons**: all sidebar navigation items, status badges, and action buttons use crisp monochrome vector icons (`ui.Icon` / SVG paths).
- **Never rely on color alone**: every service status badge combines a colored dot/icon + Vietnamese label (`Đang chạy`, `Đang khởi động…`, `Đã dừng`, `Lỗi`).
- **One primary CTA per view**: Overview promotes **`Khởi động tất cả`** when stopped and **`Mở Open POS`** when healthy; secondary actions (`Khởi động lại`, `Dừng tất cả`) are visually subordinate.
- **Tabular / monospace metrics**: Ports, PIDs, uptime, URLs, and log lines render in monospace so live updates never cause horizontal jitter.
- **Accessible forms & feedback**: persistent labels above every input (no placeholder-only fields), inline error messages directly below invalid fields, buttons disabled with `plugins/loading` spinner during async transitions, non-focus-stealing `ui.Toast` feedback (3–5s auto-dismiss), and progressive disclosure (`ui.Collapsible`) for advanced database fields.
- **Honest live telemetry**: healthy state is shown only after actual `pg_isready` / `/health` verification, displaying the last-checked timestamp and explicit error reason if health checks fail.

### 7.3 Window Layout & Views (Vietnamese UI)
Window size: default `960×640`, minimum `800×540`, persisted via `StateKey: "main"`.

1. **Setup Wizard Mode** (`Split-Panel`: `288px` fixed left progress rail + `flex-1` right pane with pinned action footer):
   - Left rail: `OPEN POS` brand header, vertical 4-step progress cards (`1. THƯ MỤC`, `2. THÀNH PHẦN`, `3. CẤU HÌNH`, `4. KHỞI TẠO` — solid/accent active card with crisp offset shadow, checkmark completed cards clickable to navigate back, dashed pending cards), and `[GÓI CÀI ĐẶT]` footer summary.
   - Right pane: `BƯỚC N / 4` badge, scrollable step form with inline validation & dashed striped path-warning callout, and pinned bottom bar (`Quay lại` / `Tiếp tục` / `Bắt đầu cài đặt`).
2. **Control Panel Mode** (`224px` fixed left rail + flexible right content pane, zero horizontal scroll):
   - **Sidebar navigation**: `Tổng quan`, `Nhật ký`, `Mạng LAN & QR`, `Cài đặt` with bordered active card, plus a compact telemetry footer (`HỆ THỐNG`, `LAN IP`, `DATA`).
   - **Tổng quan (Overview)**:
     - Top header band with `TỔNG QUAN DỊCH VỤ`, live running-count badge (`0/2`–`2/2`), primary CTA (`Khởi động tất cả` / `Mở Open POS`) + secondary actions (`Khởi động lại`, `Dừng tất cả`).
     - **2-Column Service Grid** (**PostgreSQL 18** and **Open POS Server**): status badge, 2×2 dashed metric grid (`CỔNG`, `PID`, `PHIÊN BẢN`, `THỜI GIAN CHẠY`), inline error banner, last health check timestamp, and individual `Bật / Khởi động lại / Dừng` controls.
     - **Bottom Asymmetric Grid (`3fr` + `2fr`)**: **`TRUY CẬP NHANH`** (web app tiles `Mở POS (Trình duyệt)`, `Mở Guest QR` + dashed local folder tiles `Mở thư mục Data`, `Mở thư mục Logs`) and **`SỰ KIỆN GẦN NHẤT`** (live recent log preview + `Xem log >` link).
   - **Nhật ký (Logs)**:
     - `ui.Segmented` selector (`Open POS Server` / `PostgreSQL 18`), level filter (`Tất cả` / `Cảnh báo & Lỗi`), `ui.SearchField` filter, `Tự cuộn` toggle, `Sao chép`, and `Mở file log`.
     - Virtualized **`ui.List`** rendering up to 1,000 buffered log entries smoothly at 60fps.
   - **Mạng LAN & QR**:
     - Centered **Local Access QR** card (`ui.Image` PNG) + monospace `STAFF_LAN_URL` + `Sao chép URL` button (with clear guidance when LAN access is turned off).
     - **Windows Firewall** card showing rule status (`Đã mở cho mạng nội bộ` / `Chưa mở`) and `Mở cổng Firewall` button.
     - Network adapter selector (`ui.Select`) with refresh button.
   - **Cài đặt (Settings)**:
     - *Khởi động & Khay hệ thống* (L1 active `ui.Switch` controls): Khởi động cùng Windows, Tự bật dịch vụ khi mở Launcher, Thu gọn xuống khay hệ thống khi bấm X, Tự khởi động lại Server khi gặp sự cố.
     - *Mạng & Cổng kết nối* (L1 active): Cổng Open POS, switch Cho phép truy cập mạng LAN, chọn IP LAN, mục Nâng cao (`ui.Collapsible`) cho Cổng PostgreSQL, nút `Lưu & Áp dụng` (prompts to restart affected services when ports/LAN change).
     - *Giao diện & Dữ liệu* (L1 active): Theme (`Theo hệ thống` / `Sáng` / `Tối`), read-only `<DataDir>` path with `Mở thư mục` and `Chuyển thư mục dữ liệu…` (prompts to stop active services first, updates the workspace pointer, and either loads the target workspace if already initialized or enters Setup Wizard).
     - *Vận hành nâng cao (L2 & L3)*: clearly labeled disabled preview switches with roadmap badges — *Sao lưu tự động định kỳ* (`Chặng L2`), *Tự động kiểm tra & cập nhật Open POS* (`Chặng L3`), *Chạy dạng Windows Service* (`Chặng L3`) — backed by reserved fields in `launcher.json`.

### 7.4 MyGo v1.0 Engineering Constraints (`mygo-skills`)
- Every view/component runs once on mount; dynamic state lives in `ui.Signal`, `ui.NewSignalFunc` (for slices/structs with custom equality), and `ui.NewMemo`.
- Dynamic visibility/collections use `ui.Show`, `ui.For` (with stable ID keys), and `ui.List` (for logs). Never construct UI elements inside handlers, goroutines, or package globals.
- All background work (`internal/*`) marshals state updates back to the UI thread via `c.Post(func() { ... })` (captured from `ui.Current()` on mount) or `win.Update(...)`, cancelling stale work inside `ui.OnCleanup`.

---

## 8. Error Handling & Recovery Matrix

| Failure Scenario | Behavior & Recovery Path |
| --- | --- |
| Selected `<DataDir>` not writable or `< 500 MB` free | Inline error in Wizard Step 1; Next button disabled until a valid folder is chosen. |
| Port `5432` or `8080` already in use | Inline warning with suggested free port; `Start` fails cleanly with actionable message naming the busy port instead of hanging. |
| Download interrupted or SHA256 mismatch | `.part` file deleted; Step 4 shows clear error + **"Thử lại"** and **"Chọn file local…"** fallback. |
| User cancels UAC prompt for Windows Firewall | Non-fatal warning banner; server still starts locally; user can click **"Mở cổng Firewall"** later in LAN & QR or Settings. |
| `open-pos.exe` fails `/health` on boot (e.g. migration error) | Service enters `Error` state, surfaces last error line directly on the Service Card with a 1-click **"Xem nhật ký"** button jumping to the Logs tab. |
| `open-pos.exe` crashes mid-shift | Auto-restarts with `2s → 5s → 15s` backoff (up to 3 retries / 2 min); if still failing, stops retrying, marks `Error`, and sends a Windows Notification. |
| Stale `postmaster.pid` after power outage | `ProcessSupervisor` checks PID liveness; adopts living PG instance or lets `pg_ctl` recover cleanly without manual file deletion. |
| User clicks `X` during active shift | Minimizes to System Tray (`minimize_to_tray_on_close=true`), keeping POS online. |
| Windows shutdown / restart | `OnBeforeQuit` (`SessionEnding=true`) stops `open-pos.exe` and runs `pg_ctl stop -m fast` synchronously to protect database integrity. |

---

## 9. Testing & Verification Strategy

1. **Pure-Go Unit Tests (`cd apps/launcher && go test -race -v ./...`)**:
   - `internal/workspace`: writable probe, existing installation detection, portable override vs preference pointer.
   - `internal/config`: schema round-trip, atomic write integrity, `.env` generation for LAN on/off, password preservation on port edit, secret redaction check.
   - `internal/provision`: `httptest.Server` download + progress callbacks, SHA256 pass/fail rejection, Zip Slip attack rejection, local sibling priority, version probe parsing.
   - `internal/bootstrap`: `POST /api/v1/auth/bootstrap` against `httptest.Server` (`201`, `409` idempotent, `400` validation error), PIN/login_code pre-validation matching `apps/server`.
   - `internal/supervisor`: fake command runner testing strict `StartAll`/`StopAll` ordering, health polling state transitions, crash auto-restart backoff & max-retry cap, log ring-buffer eviction, size-based file rotation, and JSON `slog` formatter.
   - `internal/sysnet`: virtual NIC filtering, TCP port conflict probe, QR PNG magic-byte & decode check, `netsh` output parser.
2. **Headless MyGo Native UI Tests (`ui.NewTester`)**:
   - Wizard 4-step navigation, inline validation (invalid PIN, busy port), existing-data banner path.
   - Control Panel views (Overview start/stop state updates, Logs tab filtering/search, LAN & QR rendering, Settings switch persistence & L2/L3 locked state).
   - Every view test asserts: `len(tt.Untracked()) == 0`, `len(tt.StaticEffects()) == 0`, and `len(tt.OwnedWrites()) == 0`.
3. **Static Analysis & Build Verification**:
   - `cd apps/launcher && go tool mygo vet` exits `0` with zero warnings.
   - `cd apps/launcher && go build -o build/open-pos-launcher.exe .` (`CGO_ENABLED=0`) succeeds.
   - `cd apps/launcher && go build -tags e2e -o build/open-pos-launcher-e2e.exe .` succeeds.
4. **Interactive Visual & E2E Smoke Verification**:
   - Drive the `-tags e2e` binary with `go tool mygo-automation` to inspect widget tree, verify Wizard & Control Panel interactions, and capture screenshots in both Light (Cream & Roast) and Dark (Espresso) themes.
   - Manual Windows smoke test: fresh `<DataDir>` setup end-to-end (Hybrid PG 18 + `open-pos.exe` → `initdb` → Manager bootstrap → open POS in browser → verify LAN QR → minimize to tray → reopen via second instance → clean quit & verify zero orphan `postgres.exe` or `open-pos.exe` processes).
