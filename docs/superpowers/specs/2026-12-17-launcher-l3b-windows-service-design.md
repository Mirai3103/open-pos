# Open POS Windows Launcher — Phase L3b (Windows Service Mode) Design

**Date:** 2026-12-17
**Status:** Draft (pending user review)
**Scope:** Functional Phase L3b of `apps/launcher` — optional Windows Service Mode running PostgreSQL 18 and `open-pos.exe` under the Windows Service Control Manager (SCM) before user login, with least-privilege `NT AUTHORITY\NetworkService` execution, scoped Service DACLs for zero-UAC daily control, seamless L2 Backup/Restore and L3a Updater compatibility, drift recovery, and Uninstall integration.
**Predecessors:**
- [`2026-12-15-launcher-l1-core-design.md`](2026-12-15-launcher-l1-core-design.md) (`supervisor.ServiceManager` seam, `config.ServiceModeConfig` reserved block, non-elevated privilege separation)
- [`2026-12-16-launcher-l2-backup-restore-design.md`](2026-12-16-launcher-l2-backup-restore-design.md) (`internal/backup`, `.opbak` backup & restore, `supervisorControl`)
- [`2026-12-16-launcher-l3a-updater-design.md`](2026-12-16-launcher-l3a-updater-design.md) (`internal/updater`, shift-safe boot `auto_apply`, `updaterServiceControl`)
- [`2026-12-16-launcher-uninstall-design.md`](2026-12-16-launcher-uninstall-design.md) (`internal/uninstall`, in-app Uninstall hook deferred for SCM cleanup)
- [`2026-12-16-configurable-brand-design.md`](2026-12-16-configurable-brand-design.md) (`internal/brand`, build-time brand configuration)
**Domain authority:** [`CONTEXT.md`](../../../CONTEXT.md)

---

## 1. Intent, Goals, Non-Goals & Anti-Goals

### Why Now
With L1 (control panel), L2 (`.opbak` backup & restore), L3a (safe server updater), and in-app Uninstall complete, Open POS Launcher can run and maintain a cafe host machine without a terminal — **as long as a Windows user stays logged in with the Launcher running**. If the cafe host PC reboots after a power outage or Windows Update and sits at the Windows login screen, POS terminals and kitchen displays on the LAN cannot reach the server until someone walks over and logs in.

Phase L3b closes this operational gap (and directly advances [Phase 12](../../backlog/phase-12-backup-restore-update-readiness.md)'s host-boot supervision requirement) by adding an opt-in **Windows Service Mode** activated from **Settings → Vận hành nâng cao**.

### Goals
1. **Unattended boot availability**: PostgreSQL 18 and `open-pos.exe` start automatically with Windows before any user logs in and remain running after the Launcher GUI is closed.
2. **Zero-UAC daily operations**: Enable/Disable Service Mode, Shim sync, and Uninstall invoke one synchronous UAC elevation prompt; day-to-day Start/Stop/Restart, L2 Restore, and L3a Server Update run from the standard non-elevated Launcher with **zero UAC prompts** via a scoped Windows Service DACL.
3. **Least-privilege service execution**: Both Windows Services run under `NT AUTHORITY\NetworkService` (`S-1-5-20`), satisfying PostgreSQL's built-in refusal to run with Administrator tokens while keeping `open-pos.exe` unprivileged.
4. **Native SCM supervision**: Two independent Windows Services (`<Slug>-PostgreSQL` and `<Slug>-Server`) with native SCM boot dependency (`Server -> PostgreSQL`) and SCM Recovery Actions (`5s -> 15s -> 30s` auto-restart on crash), visible and controllable in `services.msc`.
5. **Zero changes to `apps/server` and CI/Release artifacts**: Works with every past, current, and offline version of `open-pos.exe` by hosting the services via a copied self-hosted shim (`<DataDir>\runtime\service\open-pos-service.exe`).
6. **Seamless compatibility with L1/L2/L3a/Uninstall**: Implements `supervisor.ServiceManager` via `WindowsServiceManager` so L2 Backup/Restore, L3a Updater, Live Logs, Overview, and Tray reuse the exact same seams; Uninstall cleanly unregisters SCM services before deleting workspace files.

### Explicit Non-Goals
- **No background L2 Backup Scheduler in Session 0**: Only PostgreSQL 18 and `open-pos.exe` run as Windows Services. The L2 Backup Scheduler and L3a Update Checker continue to run in the Launcher GUI process (when opened or auto-started at login).
- **No Setup Wizard changes**: First-run Setup Wizard remains Process Mode by default so initial onboarding stays frictionless and zero-UAC. Operators opt in to Windows Service Mode anytime from **Cài đặt → Vận hành nâng cao**.
- **No changes to `apps/server`, `apps/web`, `apps/guest`, `apps/desktop`, or `.github/workflows/release.yml`**.
- **No multi-instance simultaneous Service Mode on one machine** (one active workspace per host registers one service pair; switching `<DataDir>` requires disabling Service Mode first).
- **No Windows MSI/NSIS installer integration**.

### Anti-Goals (Failure Conditions Even If Code "Works")
- **Never stop Windows Services when quitting the Launcher GUI**: `WindowsServiceManager.Close()` and `Coordinator.Shutdown()` must leave both SCM services running untouched.
- **Never interrupt a live shift on Launcher boot**: When `<Slug>-Server` is already `Running` at Launcher startup, L3a's boot `auto_apply` must NOT stop or restart it.
- **Never break installed services when the portable Launcher moves**: Services must execute `<DataDir>\runtime\service\open-pos-service.exe`, never the user's transient portable `open-pos-launcher.exe` path.
- **Never lock the cafe out on SCM drift**: If `launcher.json` has `service_mode.enabled: true` on a machine where the SCM services were manually deleted or `<DataDir>` was copied to a backup PC, the Launcher must fall back to `ProcessSupervisor` and show an actionable recovery banner instead of crashing or hanging.
- **Never leave orphaned SCM services on Uninstall or half-registered services on Install failure**: Failed Service 2 registration must roll back Service 1; Uninstall must remove SCM services before deleting workspace files (and abort cleanly if the user cancels UAC).
- **Never prompt UAC automatically on boot**: Even if a newer Launcher version detects an older `open-pos-service.exe` shim, syncing is strictly opt-in via a Settings button.

---

## 2. Approaches Considered

| Approach | Summary | Trade-offs | Decision |
| --- | --- | --- | --- |
| **A. Two native SCM services hosted by a self-hosted shim in `<DataDir>\runtime\service\`** | Copy `open-pos-launcher.exe` to `<DataDir>\runtime\service\open-pos-service.exe` and register two native SCM services (`--service-host --role=postgres` and `--role=server`, with SCM dependency `Server -> PostgreSQL`), both running as `NT AUTHORITY\NetworkService` with scoped Service DACL + SCM Recovery Actions. | Zero changes to `apps/server` or CI; works with any `open-pos.exe` release; native independent Stop/Start for L2 Restore & L3a Updater without custom IPC; `postgres.log` and `server.log` work identically to Process Mode; port changes need no UAC. Costs ~5–10 MB RAM per lightweight Go wrapper process. | **Selected** |
| **B. `pg_ctl register` for PostgreSQL + native SCM in `apps/server` (`open-pos.exe --service`)** | Register PostgreSQL via `pg_ctl.exe register` and add `golang.org/x/sys/windows/svc` + file log rotation to `apps/server/cmd/api`. | Avoids wrapper processes, but modifies `apps/server`, breaks compatibility with older/offline `open-pos.exe` binaries, forces `postgresql.conf` `logging_collector` mutations (since `pg_ctl register` has no `-l`), and requires UAC on PostgreSQL port changes to rewrite SCM `binPath`. | Rejected |
| **C. Single unified Windows Service + Named Pipe IPC** | Register one service (`<Slug>-Host`) supervising both processes inside Session 0 and expose an authenticated Named Pipe for Launcher GUI control. | Single line in `services.msc`, but loses native per-service SCM control (`services.msc`, independent `Stop(ServiceServer)` for L2/L3a) and introduces a custom IPC framing/ACL surface. | Rejected |

---

## 3. Architecture, Package Layout & Privilege Model

### 3.1 New Package `apps/launcher/internal/winservice`
Pure Go, zero `mygo/ui` imports, `CGO_ENABLED=0`, explicit `context.Context`, `log/slog`, wrapped sentinel errors, zero package-level mutable state, platform-guarded (`*_windows.go` + `*_other.go` stubs so `go test ./...` passes on all platforms):

```text
apps/launcher/internal/winservice/
├── errors.go             # Sentinel errors (ErrUnsupportedPlatform, ErrElevationCancelled, ErrServiceNotInstalled, ErrServiceDrift, ErrHelperFailed, ...)
├── names.go              # Deterministic ASCII service name slugging & brand display names
├── scm.go                # Platform-neutral SCMClient interface, ServiceState, ServiceConfig, Status types
├── scm_windows.go        # Real golang.org/x/sys/windows/svc/mgr implementation + Recovery Actions
├── scm_other.go          # Non-Windows stubs returning ErrUnsupportedPlatform
├── acl_windows.go        # Pure-Go Win32 workspace ACLs (*S-1-5-20 NetworkService) + scoped Service DACL (*S-1-5-4 INTERACTIVE)
├── acl_other.go          # Non-Windows stubs
├── host.go               # Platform-neutral service host state machine (postgres & server roles, injectable process runners)
├── host_windows.go       # golang.org/x/sys/windows/svc.Run adapter, WaitForSingleObject PID watch, StopPending heartbeats
├── host_other.go         # Non-Windows stub
├── ctl.go                # Elevated helper CLI contract (--service-ctl install|uninstall|sync-shim), structured JSON result file, install rollback logic
├── ctl_windows.go        # Synchronous ShellExecuteExW("runas", SEE_MASK_NOCLOSEPROCESS) runner + ERROR_CANCELLED detection
├── ctl_other.go          # Non-Windows stub
└── *_test.go             # Pure-Go unit & failure-injection tests (zero Admin required)
```

### 3.2 Workspace Paths (`internal/workspace`) & Config (`internal/config`)
- **`workspace.Layout`** adds two fields under `RuntimeDir`:
  - `ServiceDir`: `<DataDir>\runtime\service`
  - `ServiceExe`: `<DataDir>\runtime\service\open-pos-service.exe`
  Because both reside under `<DataDir>\runtime\`, existing `uninstall.CleanWorkspace` automatically removes them on both Keep-Data and Delete-All uninstalls.
- **`config.ServiceModeConfig`** extends the reserved L1 struct backwards-compatibly (staying on `CurrentSchemaVersion = 3` because `Enabled` remains `false` by default and empty names resolve via `winservice.DefaultNames`):
  ```go
  type ServiceModeConfig struct {
      Enabled             bool   `json:"enabled"`
      PostgresServiceName string `json:"postgres_service_name,omitempty"`
      ServerServiceName   string `json:"server_service_name,omitempty"`
  }
  ```
  Persisting the exact registered SCM names in `launcher.json` guarantees Disable, Drift detection, and Uninstall target the exact registered services even if the user later updates to a differently branded Launcher build.

### 3.3 Service Naming (`names.go`)
- `DefaultNames(appName string) ServiceNames` derives an ASCII alphanumeric slug from `brand.Current().AppName` (strips spaces/diacritics/non-ASCII; falls back to `"OpenPOS"` when empty; caps slug length at 32 chars):
  - `PostgresName`: `<Slug>-PostgreSQL` (default: `OpenPOS-PostgreSQL`)
  - `ServerName`: `<Slug>-Server` (default: `OpenPOS-Server`)
  - `PostgresDisplay`: `<AppName> PostgreSQL` (default: `Open POS PostgreSQL`)
  - `ServerDisplay`: `<AppName> Server` (default: `Open POS Server`)
  - `PostgresDescription`: `PostgreSQL 18 database service for <AppName>`
  - `ServerDescription`: `<AppName> POS HTTP server service`

### 3.4 Privilege Separation, ACLs & Scoped Service DACL (`acl_windows.go`)
1. **Service execution account**: Both services run under `NT AUTHORITY\NetworkService` (well-known SID `S-1-5-20`, `CreateWellKnownSid(WinNetworkServiceSid)` — completely independent of Windows UI language).
2. **Additive workspace filesystem ACLs** (applied via `golang.org/x/sys/windows` `SetNamedSecurityInfo` + `ACLFromEntries` without stripping existing user/owner permissions so Process Mode rollback and L2 Backup remain writable by the standard user):
   - `<DataDir>`: `GENERIC_READ | FILE_TRAVERSE` with `OBJECT_INHERIT_ACE | NO_PROPAGATE_INHERIT_ACE`. This grants `NetworkService` read access to `<DataDir>` and direct child files (`launcher.json` and atomic `launcher.json.tmp` replacements) without recursing into unrelated sibling subdirectories if `<DataDir>` is shared.
   - `<DataDir>\data` *(parent of `pgdata`, `media`, and L2's `media.restore-staging`)*: `Modify` with `OBJECT_INHERIT_ACE | CONTAINER_INHERIT_ACE`. Because `internal/backup` already stages restored media at `<DataDir>\data\media.restore-staging` before renaming into `<DataDir>\data\media`, placing the inheritable ACE on `<DataDir>\data` guarantees `NetworkService` retains Modify access to restored catalog images with **zero changes to `internal/backup`**.
   - `<DataDir>\logs`: `Modify` with `OBJECT_INHERIT_ACE | CONTAINER_INHERIT_ACE`.
   - `<DataDir>\runtime` *(parent of `postgres`, `server`, `service`, and `.tmp`)*: `Read & Execute` with `OBJECT_INHERIT_ACE | CONTAINER_INHERIT_ACE` (covering `runtime\server\.env` read access and `runtime\.tmp\updates` staged binary execution across L3a swaps).
3. **Scoped Service DACL** (applied via `SetServiceObjectSecurity` to both `<Slug>-PostgreSQL` and `<Slug>-Server`):
   - `NT AUTHORITY\SYSTEM` (`WinLocalSystemSid`): `SERVICE_ALL_ACCESS`
   - `BUILTIN\Administrators` (`WinBuiltinAdministratorsSid`): `SERVICE_ALL_ACCESS`
   - `NT AUTHORITY\INTERACTIVE` (`WinInteractiveSid`, `S-1-5-4`):
     `SERVICE_QUERY_CONFIG | SERVICE_QUERY_STATUS | SERVICE_ENUMERATE_DEPENDENTS | SERVICE_START | SERVICE_STOP | SERVICE_INTERROGATE | READ_CONTROL`
   - Non-elevated users sitting at the cafe host PC can inspect, start, stop, and restart both services (and run L2 Restore / L3a Update) with zero UAC prompts, while remote network users receive no access and local non-admin users cannot alter `BinaryPathName`, change permissions, or delete services.

### 3.5 Synchronous Elevated Helper Protocol (`--service-ctl`)
- Checked at the **very top of `main()`**, BEFORE `mygo.App.RequestSingleInstanceLock()` and before any `mygo` window/tray initialization:
  - `--service-host --role=<postgres|server> --data-dir=<path>` → runs SCM service dispatcher and exits.
  - `--service-ctl <install|uninstall|sync-shim> --data-dir=<path> [--pg-service=<name>] [--server-service=<name>] [--source-exe=<path>] --result-file=<path>` → executes the privileged SCM/ACL operation, writes a structured JSON result (`CtlResult{OK, Error, Code, PostgresService, ServerService}`) atomically to `--result-file`, and exits with code `0` (success) or `1` (failure).
- **Caller (`ctl_windows.go`)**:
  - Creates a temporary result file path inside `<DataDir>\runtime\.tmp\svc-ctl-<rand>.json` (cleaned up in `defer`).
  - Launches the current `open-pos-launcher.exe` with verb `"runas"` via `ShellExecuteExW` (`fMask = SEE_MASK_NOCLOSEPROCESS | SEE_MASK_NOASYNC`, `nShow = SW_HIDE`).
  - If `ShellExecuteExW` fails with `ERROR_CANCELLED` (`1223`), returns `winservice.ErrElevationCancelled`.
  - Waits for the elevated process handle (`WaitForSingleObject`, bounded by `ctx.Done()`), reads and unmarshals `CtlResult`, and returns typed errors (with secrets redacted).

---

## 4. Service Registration, Host Runtime & `WindowsServiceManager`

### 4.1 `--service-ctl` Actions
1. **`install`**:
   - Validates `<DataDir>` (`launcher.json`, `runtime/postgres/bin/pg_ctl.exe`, `runtime/server/open-pos.exe`, `data/pgdata/PG_VERSION`).
   - Atomically copies `--source-exe` (the running `open-pos-launcher.exe`) into `<DataDir>\runtime\service\open-pos-service.exe`.
   - Applies workspace filesystem ACLs for `NT AUTHORITY\NetworkService`.
   - Registers (or updates if already pointing to the same `<DataDir>`) Service 1 (`<Slug>-PostgreSQL`):
     - `StartType`: `mgr.StartAutomatic`, `DelayedAutoStart`: `false`
     - `ServiceStartName`: `NT AUTHORITY\NetworkService`, `Password`: `""`
     - `BinaryPathName`: `"<DataDir>\runtime\service\open-pos-service.exe" --service-host --role=postgres --data-dir "<DataDir>"`
     - Recovery Actions: `[Restart(5s), Restart(15s), Restart(30s)]`, `ResetPeriod: 86400` seconds
     - Applies scoped Service DACL.
   - Registers Service 2 (`<Slug>-Server`):
     - `StartType`: `mgr.StartAutomatic`, `DelayedAutoStart`: `false`
     - `ServiceStartName`: `NT AUTHORITY\NetworkService`, `Password`: `""`
     - `Dependencies`: `[]string{pgServiceName}`
     - `BinaryPathName`: `"<DataDir>\runtime\service\open-pos-service.exe" --service-host --role=server --data-dir "<DataDir>"`
     - Recovery Actions: `[Restart(5s), Restart(15s), Restart(30s)]`, `ResetPeriod: 86400` seconds
     - Applies scoped Service DACL.
   - **Atomic rollback**: if Service 2 registration/configuration fails after Service 1 was created, deletes Service 1 before returning the error.
2. **`uninstall`**:
   - Stops `<Slug>-Server` (waits up to 20s for `Stopped`), deletes `<Slug>-Server`.
   - Stops `<Slug>-PostgreSQL` (waits up to 35s for `Stopped`), deletes `<Slug>-PostgreSQL`.
   - Missing services (`ERROR_SERVICE_DOES_NOT_EXIST`) are treated as idempotent success.
   - Removes `<DataDir>\runtime\service\open-pos-service.exe` (and `runtime\service` if empty) with short Windows handle-release retries.
3. **`sync-shim`**:
   - Stops `<Slug>-Server` and `<Slug>-PostgreSQL` (recording which were running), atomically replaces `<DataDir>\runtime\service\open-pos-service.exe` from `--source-exe`, re-applies `NetworkService` RX ACL on the shim, and restarts whichever services were running.

### 4.2 Service Host Runtime (`--service-host`)
Both roles load `<DataDir>\launcher.json` fresh on every service start, so changing ports or LAN settings in Settings only requires a non-elevated `Restart` — never UAC.

- **`--role=postgres` (`host.go` / `host_windows.go`)**:
  1. Reports `svc.StartPending` (checkpoint heartbeats every 2s).
  2. Rotates `<DataDir>\logs\postgres.log` if `> 10 MB` (5 backups).
  3. Runs `pg_ctl.exe -D <pgdata> -l <logs\postgres.log> -o "-p <pgPort> -h 127.0.0.1" -w -t 30 start` without `CombinedOutput()` (preserving the Windows pipe-hang fix from commit `3d58106`).
  4. Confirms readiness via `pg_isready.exe -h 127.0.0.1 -p <pgPort> -U <user> -d <db>`, reads postmaster PID from `<pgdata>\postmaster.pid`, and opens the Windows process handle (`OpenProcess(SYNCHRONIZE, false, pid)`).
  5. Reports `svc.Running` with `svc.AcceptStop | svc.AcceptShutdown`.
  6. Selects on the process-exit channel and SCM control channel:
     - **Unexpected `postgres.exe` exit**: returns `(true, 1)` from `Execute` so SCM records an abnormal exit and triggers `SC_ACTION_RESTART`.
     - **`svc.Stop` or `svc.Shutdown`**: enters `svc.StopPending` (`WaitHint: 30s`, incrementing checkpoint every 2s while stopping), runs `pg_ctl.exe -D <pgdata> -m fast -w -t 25 stop` (falling back to `-m immediate -w -t 10` on timeout), and returns `(false, 0)` → `svc.Stopped`.

- **`--role=server` (`host.go` / `host_windows.go`)**:
  1. Reports `svc.StartPending` (checkpoint heartbeats every 2s).
  2. Opens `supervisor.NewRotatingFileWriter(<DataDir>\logs\server.log, 10*1024*1024, 5)`.
  3. Waits up to 30s for PostgreSQL to accept connections (`pg_isready.exe` loop every 500ms) to guard against race conditions during rapid restarts.
  4. Creates a Windows Job Object (`JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE`), starts `<DataDir>\runtime\server\open-pos.exe` with `cmd.Dir = <DataDir>\runtime\server`, `Stdout/Stderr = rotatingWriter`, `CREATE_NO_WINDOW`, and assigns the child PID to the Job Object.
  5. Polls `GET http://127.0.0.1:<serverPort>/health` until `200 OK` (`status == "healthy" && database == "up"`, timeout 30s), then reports `svc.Running` with `svc.AcceptStop | svc.AcceptShutdown`.
  6. Selects on `cmd.Wait()` exit channel and SCM control channel:
     - **Unexpected `open-pos.exe` exit**: closes Job Object and rotating log writer, returns `(true, 1)` so SCM triggers `SC_ACTION_RESTART`.
     - **`svc.Stop` or `svc.Shutdown`**: reports `svc.StopPending` (`WaitHint: 15s`), terminates `open-pos.exe`, waits for `cmd.Wait()` (up to 10s), closes Job Object and rotating log writer so all file locks on `open-pos.exe` and `server.log` are released **before** reporting `svc.Stopped` to SCM.

### 4.3 `WindowsServiceManager` (`apps/launcher/internal/supervisor/winservice_manager.go`)
Implements `supervisor.ServiceManager` completely behind the existing L1 interface:
- **SCM connection**: Uses an injected `winservice.SCMClient` interface (production Windows client connects non-elevated via `OpenSCManager("", "", SC_MANAGER_CONNECT)` and opens services with `SERVICE_QUERY_STATUS | SERVICE_QUERY_CONFIG | SERVICE_START | SERVICE_STOP`).
- **Operation serialization**: Uses `opGate chan struct{}` identical to `ProcessSupervisor`.
- **`Start(id)` / `StartAll()`**:
  - `Start(ServicePostgres)` sends SCM `Start` (no-op if already `Running`) and polls until SCM `Running` + `pg_isready` healthy (30s timeout).
  - `Start(ServiceServer)` ensures `ServicePostgres` is running first (or lets SCM dependency start it), sends SCM `Start` to `<Slug>-Server`, and polls until SCM `Running` + `/health` returns `200 healthy` with `Version` (30s timeout — honoring L3a's contract).
  - `StartAll()` starts `ServicePostgres` then `ServiceServer`.
- **`Stop(id)` / `StopAll()`**:
  - `Stop(ServiceServer)` sends SCM `Stop` and waits until SCM reports `Stopped` (20s timeout), guaranteeing `open-pos.exe` releases its file lock before returning to L2 Restore or L3a Updater.
  - `Stop(ServicePostgres)` stops `ServiceServer` first if running (since Server depends on PG in SCM), then stops `ServicePostgres` and waits until SCM reports `Stopped` (35s timeout).
  - `StopAll()` stops `ServiceServer` then `ServicePostgres`.
- **`Restart(id)`**: `Stop(id)` followed by `Start(id)` under a single `opGate` hold.
- **Health polling (every 5s)**: Reads SCM state for both services and combines with real probes (`pg_isready` + `postmaster.pid` for PG; `GET /health` + `Version` for Server) to emit `SystemSnapshot`. Does **not** run a Go-side auto-restart loop (Windows SCM Recovery Actions own crash restarts).
- **Live logs (`Logs(id)`)**: Tails `<DataDir>\logs\postgres.log` into `pgLogs` and `<DataDir>\logs\server.log` into `serverLogs` using `supervisor.TailFile`.
- **`Close()`**: Cancels `bgCtx` (stopping pollers and log tailers) and closes SCM handles. **Never sends Stop to any Windows Service.**

---

## 5. Lifecycle Integration (`internal/app`, L2, L3a & Uninstall)

### 5.1 Service Mode Status & Coordinator API (`internal/app/servicemode.go`)
```go
type ServiceModeStatus struct {
    Supported           bool   // true on Windows
    Enabled             bool   // persisted config.ServiceMode.Enabled
    Active              bool   // WindowsServiceManager is currently attached (Enabled && !Drifted)
    Drifted             bool   // Enabled in config, but SCM services are missing or point to another DataDir
    DriftReason         string
    ShimOutdated        bool   // Running release Launcher binary differs from runtime/service/open-pos-service.exe
    Switching           bool   // Enable/Disable/Sync operation in progress
    PostgresServiceName string
    ServerServiceName   string
    LastError           string
}
```
New `Coordinator` methods:
- `ServiceModeStatus() ServiceModeStatus`
- `ServiceModeActive() bool`
- `EnableServiceMode(ctx context.Context) error`
- `DisableServiceMode(ctx context.Context) error`
- `SyncServiceShim(ctx context.Context) error`

### 5.2 Mode Transitions (`EnableServiceMode` / `DisableServiceMode`)
Both acquire `c.ops`, verify no backup/restore/update/uninstall is active, and set `Switching = true` while running:
1. **`EnableServiceMode`**:
   - Rejects on non-Windows (`ErrUnsupportedPlatform`) or when running from a transient `go run` dev binary (same `uninstall.IsDevExecutable` guard or clear dev message; injectable in tests).
   - Records `wasRunning` (`snap.Postgres.State == StateRunning || snap.Server.State == StateRunning`).
   - Stops and closes `ProcessSupervisor` so PostgreSQL releases `postmaster.pid` and `open-pos.exe` releases its port.
   - Runs `--service-ctl install` (1 UAC prompt).
   - **Rollback on UAC cancel or error**: re-attaches `ProcessSupervisor`, restarts if `wasRunning`, leaves `launcher.json` unchanged, returns the error (`ErrElevationCancelled` handled quietly as cancel in UI).
   - **On success**: persists `cfg.ServiceMode = {Enabled: true, PostgresServiceName, ServerServiceName}` atomically, attaches `WindowsServiceManager`, calls `StartAll(ctx)` (non-elevated — proving scoped DACL works immediately), and refreshes `ServiceModeStatus`.
2. **`DisableServiceMode`**:
   - If currently in `Drifted` state (running `ProcessSupervisor` fallback): probes SCM first — if **neither** service exists for `<DataDir>`, clears `cfg.ServiceMode = {Enabled: false}` directly in `launcher.json` with **zero UAC**; if **one** leftover service still exists pointing at `<DataDir>`, runs `--service-ctl uninstall` (1 UAC) to remove the orphan before clearing `cfg.ServiceMode`.
   - Otherwise: records `wasRunning`, calls `StopAll(ctx)` + `Close()` on `WindowsServiceManager`, and runs `--service-ctl uninstall` (1 UAC prompt).
   - **Rollback on UAC cancel or error**: re-attaches `WindowsServiceManager`, restarts if `wasRunning`, keeps `ServiceMode.Enabled = true`.
   - **On success**: persists `cfg.ServiceMode = {Enabled: false}`, attaches `ProcessSupervisor`, restarts if `wasRunning`, and refreshes `ServiceModeStatus`.

### 5.3 Boot, Drift Detection, L3a `auto_apply` & Shutdown
- **`Coordinator.Boot` (and `OpenExistingWorkspace`)**:
  - When `cfg.ServiceMode.Enabled == true`:
    - Probes SCM non-elevated for both service names and verifies each `BinaryPathName` targets `<DataDir>\runtime\service\open-pos-service.exe` and `--data-dir "<DataDir>"`.
    - **Healthy**: attaches `WindowsServiceManager`.
      - Checks initial SCM snapshot before running boot `auto_apply` or `autoStartServices`:
        - **L3a boot `auto_apply` guard**: if `ServiceServer` is already `Running` (normal case when services booted with Windows), `auto_apply` is **skipped** (staged update stays ready for manual "Cập nhật ngay"). `auto_apply` only runs on boot if `ServiceServer` is `Stopped`.
        - **`autoStartServices`**: only starts services that are `Stopped` (no-op when already `Running`).
      - Computes `ShimOutdated` by comparing SHA256 of the running release Launcher exe against `<DataDir>\runtime\service\open-pos-service.exe` (only when `updater.IsReleaseVersion(LauncherVersion)` is true; never triggers UAC automatically).
    - **Drifted** (one or both services missing, or `BinaryPathName` points to a different `<DataDir>`):
      - Attaches `ProcessSupervisor` fallback so the cafe can operate immediately.
      - Sets `ServiceModeStatus.Drifted = true` with a clear Vietnamese `DriftReason`.
- **`Coordinator.Shutdown`**:
  - When `ServiceModeActive() == true`: cancels boot auto-start, stops backup scheduler & update loop, detaches/closes `WindowsServiceManager` (`Close()` does **not** stop SCM services), and closes workspace log — **does not call `StopAll` or `PreStopBackup`**.
  - When `ServiceModeActive() == false`: unchanged L1/L2 shutdown behavior.

### 5.4 `SwitchDataDir`, L2 Backup/Restore, L3a Updater & Uninstall
- **`SwitchDataDir`**: If `cfg.ServiceMode.Enabled == true` (active or partially registered), returns a clear Vietnamese error (*"Vui lòng tắt chế độ Windows Service trước khi chuyển thư mục dữ liệu"*) before touching the current workspace.
- **L2 Backup & Restore**: Unchanged pipeline via `supervisorControl` (`EnsurePostgres` / `StopServer` / `StartServer`) with zero code changes to `internal/backup`, because `internal/backup` already stages restored media inside `<DataDir>\data\media.restore-staging` under the inherited `<DataDir>\data` `NetworkService` Modify ACL.
- **L3a Updater**: Unchanged pipeline via `updaterServiceControl` (`EnsurePostgres` / `StopServer` / `StartServer`), executing with zero UAC prompts.
- **`Coordinator.Uninstall`**:
  - Before calling `svc.StopAll` and `uninstall.CleanWorkspace`: if `cfg.ServiceMode.Enabled` or SCM probe detects registered services pointing to `<DataDir>`, invokes `--service-ctl uninstall` (1 UAC prompt) to stop and remove both SCM services first.
  - If the user cancels UAC (`ErrElevationCancelled`) or SCM removal fails, aborts `Uninstall` cleanly so broken SCM entries pointing at deleted files are never left behind.
  - On success, clears `ServiceMode` state and proceeds with existing `CleanWorkspace` (which deletes `<DataDir>\runtime\`, including `runtime\service\`), firewall rule removal, preference cleanup, and post-exit self-delete.

---

## 6. UI / UX Changes (`internal/ui`, `main.go`, `tray.go`)

1. **Settings → "Vận hành nâng cao" (`internal/ui/settings.go`)**:
   - Replaces the disabled `"Chặng L3"` preview switch with live Windows Service Mode controls bound to `serviceModeSig *ui.Signal[app.ServiceModeStatus]`:
     - **Off (Process Mode)**: interactive switch **"Chạy ở chế độ Windows Service"** with subtitle *"Tự chạy PostgreSQL và <AppName> trước cả khi đăng nhập Windows."* Toggling on shows a confirmation dialog (*"Dịch vụ sẽ tạm dừng vài giây và yêu cầu quyền Quản trị (UAC) 1 lần để đăng ký Windows Service."*) before invoking `EnableServiceMode`.
     - **On (Active)**: active badge `"Windows Service"`, displays the registered SCM names (`OpenPOS-PostgreSQL`, `OpenPOS-Server`), and notes that Windows SCM handles boot startup and crash recovery automatically. Toggling off shows a confirmation dialog before invoking `DisableServiceMode`.
     - **Drifted**: warning banner *"Chế độ Windows Service chưa được đăng ký trên máy này (đang chạy tạm ở chế độ thường)"* with two buttons: **"Đăng ký lại"** (`EnableServiceMode`) and **"Tắt chế độ Service"** (`DisableServiceMode`).
     - **Shim Outdated**: subtle inline row *"Có bản Service Host mới hơn"* with button **"Cập nhật Service Host"** (`SyncServiceShim`).
     - **Busy guards**: all Service Mode controls disable while `Switching`, `Uninstalling`, `Backup/Restore`, `Update`, or `SwitchDataDir` is active.
     - **UAC Cancel UX**: if `errors.Is(err, winservice.ErrElevationCancelled)`, reverts the toggle silently without an alarming red error toast (shows a neutral info toast *"Đã hủy yêu cầu quyền Quản trị"*).
2. **Overview (`internal/ui/overview.go`)**:
   - Shows a subtle `"Windows Service"` status badge/pill next to the overview heading when `serviceModeSig.Get().Active` is true.
   - All service cards (Start / Stop / Restart / Health / PID / Uptime / Logs) continue working identically through `supervisor.ServiceManager`.
3. **Quit Behavior & System Tray (`main.go`, `tray.go`)**:
   - `trayController` updates the quit item label dynamically:
     - Process Mode: `"Thoát hẳn Launcher"`
     - Service Mode Active: `"Thoát Launcher (giữ dịch vụ chạy ngầm)"`
   - `runQuitRequest` in `main.go`: when `serviceModeActive()` is `true` (and no restore/update/uninstall is in progress), exits the Launcher GUI immediately without showing *"Dừng tất cả dịch vụ và thoát?"* and without running `PreStopBackup`.

---

## 7. Testing & Verification Strategy

### 7.1 Automated Tests (`go test ./...` — Zero Admin Privileges Required)
1. **`apps/launcher/internal/winservice`**:
   - `names_test.go`: slug derivation for ASCII, Vietnamese/diacritic brand names, punctuation, empty fallback, length cap.
   - `ctl_test.go`: CLI flag parsing for `--service-ctl` and `--service-host`, `CtlResult` JSON round-trip, `ErrElevationCancelled` mapping, `install` rollback deleting Service 1 when Service 2 creation fails, idempotent `uninstall` when services are already absent.
   - `host_test.go`: `--role=postgres` and `--role=server` SCM handler state machines using fake process runners and fake SCM channels — verifying `StartPending -> Running -> StopPending -> Stopped`, `StopPending` checkpoint heartbeats during slow `pg_ctl stop`, non-zero `svcSpecificEC = 1` on unexpected child crash, and file-lock release before `Stopped`.
   - `acl_windows_test.go` (build-tagged `windows`, non-elevated): SID resolution (`WinNetworkServiceSid`, `WinInteractiveSid`) and DACL ACE construction verification on temp directories.
2. **`apps/launcher/internal/supervisor`**:
   - `winservice_manager_test.go`: full `ServiceManager` contract tests against a fake `SCMClient` — `StartAll`, `StopAll`, `Start(ServiceServer)` waiting for `/health`, `Stop(ServiceServer)` waiting for SCM `Stopped`, `Restart`, 5s health polling updating `SystemSnapshot`, log tailing, and asserting `Close()` **never** calls `Stop`.
3. **`apps/launcher/internal/app`**:
   - `servicemode_test.go`:
     - `EnableServiceMode` success + UAC-cancel rollback (restores `ProcessSupervisor` and restarts services if `wasRunning`).
     - `DisableServiceMode` success + UAC-cancel rollback + drift-mode zero-UAC disable.
     - `Boot` healthy Service Mode, `Boot` drift fallback to `ProcessSupervisor`, `Boot` L3a `auto_apply` skipped when Server service is already `Running` (and runs when `Stopped`).
     - `Shutdown` in Service Mode leaves services running and skips `PreStopBackup`.
     - `SwitchDataDir` blocked when Service Mode is enabled.
     - `Uninstall` calls `--service-ctl uninstall` before `CleanWorkspace` and aborts cleanly on UAC cancel.
     - L2 Restore & L3a Update executing through `WindowsServiceManager`.
4. **`apps/launcher/internal/ui`**:
   - `servicemode_test.go`: `ui.NewTester` tests covering Settings switch (off / active / drifted / shim outdated / busy / confirm-dialog cancel vs confirm) and Overview `"Windows Service"` badge.
5. **`apps/launcher/main_test.go`**:
   - `runQuitRequest` in Service Mode exits immediately without confirmation or `PreStopBackup` while still blocking during active Restore / Update / Uninstall.

### 7.2 Manual UAT Gate (Target Windows Host — Operator Verified)
Before marking L3b complete:
1. Build release-style `open-pos-launcher.exe` (`task launcher:build`) and run as a **standard non-elevated user**.
2. Open **Cài đặt → Vận hành nâng cao**, enable **Chạy ở chế độ Windows Service** → confirm dialog → approve **1 UAC prompt** → verify both services appear in `services.msc` under `NT AUTHORITY\NetworkService`, `Automatic`, with `Server -> PostgreSQL` dependency and Recovery Actions configured.
3. Verify Overview shows `"Windows Service"` badge, both services healthy, live `postgres.log` and `server.log` streaming.
4. Quit Launcher from Tray (**"Thoát Launcher (giữ dịch vụ chạy ngầm)"**) → verify POS remains reachable over LAN.
5. **Reboot Windows and stay at the Windows login screen (do NOT log in)** → verify POS opens and completes a read/sale from a phone on the LAN.
6. Log in as standard user, open Launcher → perform **Start / Stop / Restart**, **L2 Backup & Restore** (including catalog image visibility), and **L3a offline Server Update** → confirm **zero UAC prompts** and all operations succeed.
7. Move `open-pos-launcher.exe` to another folder, restart services → verify services continue working from `<DataDir>\runtime\service\open-pos-service.exe`.
8. Disable Service Mode (1 UAC prompt) → verify both services are removed from `services.msc` and Process Mode resumes cleanly with intact data.
9. Re-enable Service Mode and test **Gỡ cài đặt (Keep Data)** → verify both services are unregistered before files are cleaned and Launcher self-deletes cleanly.
