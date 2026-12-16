# Open POS Windows Launcher — Phase L3a (Safe Server Updater) Design

**Date:** 2026-12-16
**Status:** Approved
**Scope:** Functional Phase L3a of `apps/launcher` — safe, journaled `open-pos.exe` updates from GitHub Releases (and offline `.zip`/`.exe` packages), automatic pre-update L2 backup, `/health` + version verification, smart schema-aware automatic rollback, safe boot-only auto-apply, and passive notice for newer Launcher releases.
**Predecessors:**
- [`2026-12-15-launcher-l1-core-design.md`](2026-12-15-launcher-l1-core-design.md) (`apps/launcher` core control panel, `ProcessSupervisor`, `internal/provision`, reserved `update` config block)
- [`2026-12-16-launcher-l2-backup-restore-design.md`](2026-12-16-launcher-l2-backup-restore-design.md) (`internal/backup`, `.opbak` safety backup, journaled restore, `open-pos.exe --schema-version`, ADR-078)
- [`2026-12-14-phase-11-lan-packaging-and-cicd-design.md`](2026-12-14-phase-11-lan-packaging-and-cicd-design.md) (`open-pos.exe` single binary, `--version`, `/health`, incremental GitHub Releases with `SHA256SUMS.txt`)
**Follow-up:** Phase L3b — Windows Service Mode (split from L3 so each safety-critical operational layer is designed, reviewed, and verified independently).
**Domain authority:** [`CONTEXT.md`](../../../CONTEXT.md)

---

## 1. Intent, Goals, Non-Goals & Anti-Goals

### Why Now
With L1 (service control panel) and L2 (`.opbak` backup & restore) complete, a cafe host machine can run and protect Open POS without a terminal — except when a bug fix or new release ships, which still forces the operator to download ZIPs from GitHub, stop services, overwrite `open-pos.exe`, and hope database migrations succeed. L3a closes that gap by giving operators a 1-click, rollback-protected Server updater that reuses L2's backup engine and honors live cafe operations.

### Goals
1. **Accurate release discovery on incremental releases**: check `Mirai3103/open-pos` GitHub Releases (`/releases/latest`, stable only) and extract exact component versions from asset filenames (`open-pos_<SERVER_VER>_windows_amd64.zip` and `open-pos-launcher_<LAUNCHER_VER>_windows_amd64.exe`), verified against `SHA256SUMS.txt`.
2. **Offline package support**: allow installing from a local `.zip` or `.exe` file through the exact same preflight verification and journaled rollback pipeline.
3. **Shift-safe automation**: support automatic periodic update checks (`auto_check`) and background download/staging + automatic apply **only on Launcher startup before services start** (`auto_apply`).
4. **Zero-bricking apply & smart rollback**: take a mandatory L2 safety backup before touching `open-pos.exe`, persist a durable `.update-journal.json`, verify `/health` and running version after swap, and automatically roll back the binary — plus restore DB + media from the safety backup whenever migrations touched the schema (or the rolled-back binary still fails `/health`).
5. **Passive Launcher update notice**: show real Launcher version in the UI (via `mygo.App.Version()`, already stamped by `release.yml`) and display a subtle link to GitHub Releases when a newer Launcher binary exists.

### Explicit Non-Goals
- **No Launcher self-update**: L3a does not replace or relaunch `open-pos-launcher.exe` itself (avoids signing-key infrastructure, read-only install-dir issues, and Job Object server shutdown).
- **No Windows Service Mode**: deferred to L3b; L3a targets `supervisor.ServiceManager` so L3b's `WindowsServiceManager` plugs in cleanly later.
- **No PostgreSQL major-version upgrades**: PostgreSQL remains pinned at 18.x per L1.
- **No prerelease / beta channel selector**: only stable GitHub Releases (`releases/latest`) are offered online.
- **No changes to `apps/server`, `apps/web`, `apps/guest`, `apps/desktop`, or `.github/workflows/release.yml`**: everything L3a needs (`--version`, `--schema-version`, `/health`, `SHA256SUMS.txt`, and `mygo build -version`) is already shipped.

### Anti-Goals (Failure Conditions Even If Code "Works")
- **Never interrupt a live shift automatically**: `auto_apply` must NEVER stop or restart an already-running `open-pos.exe`.
- **Never loop on incremental releases**: a GitHub Release tag `v1.4.0` that carries forward `open-pos_v1.3.0_windows_amd64.zip` must NOT trigger an update when `v1.3.0` is already installed.
- **Never loop on a broken release**: if boot `auto_apply` fails and rolls back, the next Launcher startup must NOT retry the same failing version automatically.
- **Never allow a schema downgrade**: replacing `open-pos.exe` with an older binary whose `--schema-version` is lower than the live database schema must be refused before stopping the server.
- **Never swap `open-pos.exe` without a verified pre-update safety backup**.

---

## 2. Approaches Considered

| Approach | Summary | Trade-offs | Decision |
| --- | --- | --- | --- |
| **A. Dedicated `internal/updater` package + smart schema-aware rollback** | Pure-Go `apps/launcher/internal/updater` mirroring `internal/backup` (injectable interfaces, `.update-journal.json`, staging, smart rollback that skips DB restore when `schema_migrations` is untouched and falls back to L2 restore otherwise), coordinated by `internal/app/update.go`. | Adds one focused package (~6 small files), cleanly decoupled from `provision` and `ui`; trivial to failure-inject every journal/rollback stage; plugs directly into L3b `WindowsServiceManager`. | **Selected** |
| **B. Extend `internal/provision` + orchestrate inside `Coordinator`** | Add release checking, staging, swap, and rollback directly to `internal/provision` and `Coordinator`. | Fewer packages, but mixes first-run Wizard provisioning with backup/supervisor/journal rollback state machine, bloating `Coordinator` and making failure-injection tests brittle. | Rejected |
| **C. `internal/updater`, always L2 Restore DB on rollback** | Same package structure as A, but unconditionally runs L2 `backup.Engine.Restore` whenever the new binary fails `/health`. | Simpler rollback branch, but unnecessarily drops/restores the whole DB and media when a new binary crashes before running any migration (the most common failure mode). | Rejected |

---

## 3. Architecture & Package Layout

### 3.1 New package `apps/launcher/internal/updater`
Pure Go, zero `mygo/ui` imports, `CGO_ENABLED=0`, explicit `context.Context`, `log/slog`, wrapped sentinel errors, zero package-level mutable state — matching every L1/L2 `internal/*` package.

```text
apps/launcher/internal/updater/
├── errors.go       # Sentinel errors (ErrSchemaDowngrade, ErrChecksumMismatch, ErrNoUpdateAvailable, ErrSafetyBackupFailed, ErrHealthCheckFailed, ErrRollbackFailed, ...)
├── version.go      # Semver parsing/comparison, parse `open-pos --version` output, parse asset versions
├── release.go      # GitHub Releases /releases/latest client (ETag / 304 support, asset parsing, SHA256SUMS parsing)
├── staging.go      # Online + offline (.zip/.exe) staging into runtime/.tmp/updates/<ver>/, staged.json, SHA256 & --version/--schema-version preflight
├── journal.go      # Durable .update-journal.json read/write & stage definitions
├── engine.go       # Engine: Check, StageRelease, StageLocalFile, ApplyStaged, RecoverInterrupted
└── *_test.go       # Unit & failure-injection tests for every stage and rollback branch
```

Key interfaces injected into `updater.Engine` (no hard coupling to concrete `backup.Engine`, `ProcessSupervisor`, or `os/exec`):

```go
type BackupControl interface {
	CreateSafety(ctx context.Context, onProgress func(backup.Progress)) (backup.Entry, error)
	RestoreSafety(ctx context.Context, safetyPath string, onProgress func(backup.Progress)) error
	RecoverInterrupted(ctx context.Context) (backup.RecoveryOutcome, error)
}

type ServiceControl interface {
	EnsurePostgres(ctx context.Context) error
	StopServer(ctx context.Context) error
	StartServer(ctx context.Context) (runningVersion string, err error) // blocks until /health healthy (30s)
}

type SchemaQuerier interface {
	QueryLiveSchema(ctx context.Context) (maxVersion string, migrationCount int, err error)
}
```

### 3.2 Workspace Paths (`internal/workspace`)
Add three derived paths to `workspace.Layout` (no breaking changes to existing fields):
- `UpdatesDir`: `<DataDir>/runtime/.tmp/updates` — staged update folders (`<sanitized-ver>/open-pos.exe`, `staged.json`, and `failed.json` anti-loop marker).
- `ServerPrevExe`: `<DataDir>/runtime/server/open-pos.exe.prev` — previous binary preserved during swap.
- `UpdateJournalFile`: `<DataDir>/runtime/.update-journal.json` — durable checkpoint for apply & crash recovery.

### 3.3 Changes to Existing `apps/launcher` Packages
- **`internal/config`**:
  - Bump `CurrentSchemaVersion` from `2` to `3`.
  - Add `DefaultUpdate() UpdateConfig` returning `{AutoCheck: true, AutoApply: false}`.
  - In `Load`: when `probe.SchemaVersion < 3`, apply `cfg.Update = DefaultUpdate()` (v1/v2 workspaces had disabled L3 preview switches whose stored `false` was never a user choice).
- **`internal/backup`**:
  - Add `SkipSafetyBackup bool` to `backup.RestoreOptions` (when `true`, `Engine.Restore` skips creating a new `KindSafety` backup of the current DB before restoring). Used exclusively by `updater` Smart Rollback so reverting a failed post-migration DB does not waste time or disk space writing a permanent, unpruned `-safety.opbak` of the broken DB when the clean pre-update safety backup already exists.
- **`internal/app`**:
  - `HostHooks`: add `LauncherVersion string` (wired in `main.go` from `mygo.App.Version()`).
  - New `internal/app/update.go` (`updateController`, mirroring `backupController`): owns check loop (initial 5s delay + 6h ticker), background staging when `auto_apply` is enabled, `UpdateStatus` snapshot, and Coordinator public methods:
    - `UpdateStatus() UpdateStatus`
    - `CheckForUpdates(ctx context.Context) (UpdateStatus, error)`
    - `ApplyOnlineUpdate(ctx context.Context) error`
    - `ApplyLocalUpdate(ctx context.Context, filePath string) error`
    - `CancelUpdate()`
  - `Coordinator.Boot` & `Coordinator.SwitchDataDir`: when `insp.HasExistingInstallation && insp.HasPostgresBin && !insp.HasServerExe`, check `updater.HasRecoverableJournal(layout)` (`.update-journal.json` + `open-pos.exe.prev` present); if true, proceed into `openExistingWorkspaceLocked` so crash recovery restores `open-pos.exe` instead of routing the operator to `ModeWizard`.
  - `Coordinator.openExistingWorkspaceLocked`: run `updater.RecoverInterrupted` (coordinated with `backup.RecoverInterrupted` per §6.4) before starting `updateController` and `backupController`.
  - `Coordinator.Boot`: spawn the asynchronous startup goroutine whenever `cfg.Behavior.AutoStartServices || cfg.Update.AutoApply` is true. Inside it (after UI opens, strictly **before** `svc.StartAll`), if `cfg.Update.AutoApply` is true and a valid staged update is ready, run `applyStagedAtBoot`:
    - If `cfg.Behavior.AutoStartServices` is `true`: leave PG + Server running after `/health` passes (`StartAll` becomes a no-op); if apply fails & rolls back, proceed to `StartAll` so the cafe opens on the rolled-back binary.
    - If `cfg.Behavior.AutoStartServices` is `false`: after `applyStagedAtBoot` verifies `/health` (or finishes rolling back), cleanly stop Server and PG so `auto_start_services: false` is respected.
  - `Coordinator.SwitchDataDir`: refuse while an update is staging or applying.
  - `Coordinator.Shutdown`: cancel any in-flight check/stage (never cancel mid-apply swap; wait up to shutdown timeout).
- **`main.go` & `tray.go`**:
  - Pass `LauncherVersion: mygo.App.Version()` into `HostHooks`.
  - Block "Thoát hẳn Launcher" while `coord.UpdateStatus().Applying` is true (warning dialog identical in pattern to `Restoring`).
  - Tray tooltip & menu: show `"Đang cập nhật..."` and disable Start/Stop/Backup menu items while `Applying` is true.
- **`internal/ui`**:
  - `shell.go`: replace hardcoded `"Launcher v1.0"` with `formatLauncherVersion(coord.LauncherVersion())` (e.g. `"Launcher v1.2.0"` or `"Launcher dev"`). Render a subtle accent badge dot on the `"Cài đặt"` nav item when a Server update is available/staged or a Launcher update is available.
  - `overview.go`: render a compact update banner below the header band when a Server update is available, staged, or actively applying, plus a subtle link row if a newer Launcher release exists.
  - `settings.go`: replace the disabled L3 auto-update switch with a full **"Cập nhật Open POS"** card (keeping only the disabled Windows Service Mode preview switch under "Vận hành nâng cao" for L3b).

---

## 4. Release Discovery, Version Comparison & Launcher Notice

### 4.1 GitHub Releases Parsing
- Endpoint: `GET <GitHubAPIBase>/repos/<Owner>/<Repo>/releases/latest` (reuses `provision.DefaultManifest()` defaults: `https://api.github.com`, `Mirai3103`, `open-pos`).
- Request headers: `Accept: application/vnd.github+json`, `User-Agent: open-pos-launcher/<ver>`, plus `If-None-Match: <lastETag>` on repeat checks (HTTP `304 Not Modified` preserves cached release metadata and consumes zero GitHub API rate limit).
- Response guards: cap JSON and `SHA256SUMS.txt` reads at `2 MiB`; reject if `draft == true || prerelease == true`.
- Asset matching (matches `.github/workflows/release.yml` lines 585–591):
  - Server archive: `^open-pos_(.+)_windows_amd64\.zip$` → captures `ServerVersion` (e.g. `v1.2.0`).
  - Launcher portable exe (optional): `^open-pos-launcher_(.+)_windows_amd64\.exe$` → captures `LauncherVersion`.
  - Checksums file: exact name `SHA256SUMS.txt`.
- Release notes: `body` field from the GitHub Release JSON (trimmed, rendered as plain readable text in Settings) + `html_url` for "Xem trên GitHub" / Launcher download link.

### 4.2 Installed Version Detection & Semver Rules
- **Installed Server version**:
  1. Prefer `Snapshot().Server.Version` when Server is running and non-empty.
  2. Otherwise run `<DataDir>/runtime/server/open-pos.exe --version` (`CREATE_NO_WINDOW`, 5s timeout) and parse the first token after `open-pos ` (matching `buildinfo.Summary()` format `open-pos <Version> (commit ..., built ...)`).
- **Semver comparison** (`CompareSemver(a, b)`):
  - Accepts `vMAJOR.MINOR.PATCH` or `MAJOR.MINOR.PATCH` (leading `v` optional). Ignores build metadata (`+...`). Prerelease tags (`-...`) sort lower than the same `MAJOR.MINOR.PATCH` release.
  - Only offers a GitHub Server update when remote `ServerVersion` is valid semver and **strictly greater** than installed Server version (`CompareSemver(remote, installed) > 0`).
  - **Dev/unversioned Server build** (e.g. `"dev"` or non-semver): never triggers background staging or `auto_apply`, and never shows an intrusive Overview banner; manual check in Settings still shows the latest release version and lets the operator explicitly click "Cập nhật ngay" to replace the dev binary with the latest release.
- **Installed Launcher version**:
  - Read from `HostHooks.LauncherVersion` (`mygo.App.Version()`).
  - Treat `""`, `"dev"`, or `"0.0.1"` (dev `mygo.json` default) as unversioned dev builds (display `"Launcher dev"` in sidebar and suppress the "new Launcher available" notice).
  - For release builds (valid semver > `0.0.1`), set `LauncherUpdateAvailable = true` when remote `LauncherVersion` is valid semver and `CompareSemver(remoteLauncher, installedLauncher) > 0`.

---

## 5. Staging & Preflight Verification (Online & Offline)

Every update — whether downloaded from GitHub Releases or picked from a local `.zip`/`.exe` — passes through the same staging & verification pipeline before touching `runtime/server/open-pos.exe`.

### 5.1 Staging Directory & `staged.json`
- Online staging path: `<UpdatesDir>/<sanitized-version>/` (e.g. `runtime/.tmp/updates/v1.3.0/`).
- Offline staging path: `<UpdatesDir>/local-<timestamp>/`.
- Contents after successful staging:
  - `open-pos.exe`
  - `staged.json` (written atomically last, so presence of valid `staged.json` means staging completed):
    ```json
    {
      "version": "v1.3.0",
      "schema_version": "000029_example.sql",
      "sha256": "<hex sha256 of extracted open-pos.exe>",
      "source": "github",
      "release_url": "https://github.com/Mirai3103/open-pos/releases/tag/v1.3.0",
      "staged_at": "2026-12-16T10:00:00Z"
    }
    ```

### 5.2 Online Download & Verification
1. Fetch `SHA256SUMS.txt` and parse expected SHA256 for `ArchiveName` (reuse `provision.ParseSHA256Sums`).
2. Stream-download `ArchiveURL` to a `.part` file via `provision.DownloadWithSHA256`, reporting download byte progress to UI.
3. Extract safely with Zip Slip protection (`provision.ExtractZipSafe`) into a temp dir, locate `open-pos.exe` (root or single nested dir), move into the staging folder, remove `.part` and temp extract dir.

### 5.3 Offline Package Handling
1. Operator selects `.zip` or `.exe` via `dialogs.PickFile("Chọn gói cập nhật Open POS", []string{"zip", "exe"})`.
2. `.zip`: extract safely with Zip Slip protection and locate `open-pos.exe` (reject if missing).
3. `.exe`: copy into the staging folder as `open-pos.exe`.

### 5.4 Mandatory Preflight Checks (Both Online & Offline)
1. **Binary identity**: run `<staged>/open-pos.exe --version` (`CREATE_NO_WINDOW`, 5s timeout); must parse `open-pos <ver>`. For online updates, parsed `<ver>` must match the expected `ServerVersion` from the release asset name (mismatch → abort & delete staging dir).
2. **Binary schema**: run `<staged>/open-pos.exe --schema-version` (`CREATE_NO_WINDOW`, 5s timeout); must satisfy `backup.ValidSchemaVersion`.
3. **Schema downgrade guard**: resolve `currentSchema`:
   - If PostgreSQL is reachable, query `SELECT COALESCE(max(version), '') FROM schema_migrations`.
   - Else fall back to `backup.BinarySchemaProbe` on the installed `runtime/server/open-pos.exe`.
   - If `backup.CompareSchema(candidateSchema, currentSchema) < 0` → return `ErrSchemaDowngrade` ("Phiên bản này dùng lược đồ cơ sở dữ liệu cũ hơn dữ liệu hiện tại; không thể cài lùi.").
4. **Disk space margin**: verify `<DataDir>` volume has at least `150 MiB` free before staging (L2 `backup.Engine.Create` performs its own full space check for the pre-update safety backup during Apply).
5. **Compute binary SHA256** and write `staged.json` atomically.

---

## 6. Journaled Apply, Smart Rollback & Crash Recovery

### 6.1 Update Journal (`.update-journal.json`)
```go
type JournalStage string

const (
	JournalStarted    JournalStage = "started"
	JournalSafetyDone JournalStage = "safety_done"
	JournalSwapping   JournalStage = "swapping"
	JournalSwapped    JournalStage = "swapped"
	JournalCommitted  JournalStage = "committed"
)

type Journal struct {
	Stage               JournalStage `json:"stage"`
	FromVersion         string       `json:"from_version"`
	ToVersion           string       `json:"to_version"`
	FromSchema          string       `json:"from_schema"`
	ToSchema            string       `json:"to_schema"`
	PreDBSchema         string       `json:"pre_db_schema"`
	PreDBMigrationCount int          `json:"pre_db_migration_count"`
	ServerExe           string       `json:"server_exe"`
	PrevExe             string       `json:"prev_exe"`
	StagedExe           string       `json:"staged_exe"`
	SafetyBackup        string       `json:"safety_backup"`
	UpdatedAt           time.Time    `json:"updated_at"`
}
```

### 6.2 Apply Sequence
Runs exclusively under `Coordinator.ops` lock, after waiting for any in-flight backup and pausing the L2 backup scheduler (resumed in `defer`):

1. **Re-verify staged artifact**: confirm `staged_exe` exists and its current SHA256 equals `staged.json.sha256` (guards against disk corruption or external tampering between background staging and boot apply).
2. **Ensure PostgreSQL is up**: call `Services.EnsurePostgres(ctx)`.
3. **Snapshot pre-update DB migration state**: query `SELECT COALESCE(max(version), ''), count(*) FROM schema_migrations` → `(preDBSchema, preDBCount)`. Re-check schema downgrade guard against live `preDBSchema` (covers the case where PG was stopped during staging).
4. **Write journal (`started`)**.
5. **Mandatory L2 safety backup**: call `Backup.CreateSafety(ctx, onProgress)` (`backup.CreateOptions{Kind: backup.KindSafety, Prune: false, SecondaryDir: ""}` — local only so it is fast and deterministic).
   - If this fails: remove `.update-journal.json` and return `ErrSafetyBackupFailed`. Nothing has been stopped or modified.
6. **Update journal (`safety_done`)** with `SafetyBackup = entry.Path`.
7. **Stop Server**: call `Services.StopServer(ctx)`.
8. **Swap binary**:
   - Write journal (`swapping`) **before** touching `open-pos.exe` so any mid-swap crash is unambiguously distinguishable from a pre-swap crash.
   - Remove any stale `open-pos.exe.prev`.
   - Rename `open-pos.exe` → `open-pos.exe.prev`.
   - Install `staged_exe` → `open-pos.exe` (via rename on same volume, or copy-to-temp + sync + rename inside `runtime/server/`).
   - Write journal (`swapped`). (If swap fails before the new binary is in place, immediately move `open-pos.exe.prev` back to `open-pos.exe`, delete `.update-journal.json`, and abort cleanly without touching the DB.)
9. **Start & Verify New Server**:
   - Call `Services.StartServer(ctx)` (waits up to 30s for `/health` with `status == "healthy"` and `database == "up"`).
   - Verify version: if `ToVersion` is non-empty and not `"dev"`, and `/health` reports a non-empty `version`, require normalized equality (`strings.TrimPrefix(got, "v") == strings.TrimPrefix(ToVersion, "v")`).
10. **Commit (success)**:
    - Write journal (`committed`).
    - Delete `open-pos.exe.prev`, delete the staging folder (and any older staging folders), delete `.update-journal.json`, and clear any `failed.json` marker.
    - Leave Server running and healthy for manual updates (consistent with L2 Restore behavior). For boot `auto_apply`, see §7.2 when `auto_start_services: false`.

### 6.3 Smart Automatic Rollback (When Step 9 Fails)
1. **Stop failed new Server**: `Services.StopServer(ctx)` (best-effort; ignore already-stopped).
2. **Restore previous binary**: if `open-pos.exe.prev` exists, remove failed `open-pos.exe` and rename `open-pos.exe.prev` → `open-pos.exe`.
3. **Determine whether DB migrations ran**:
   - Ensure PostgreSQL is reachable and query `(liveSchema, liveCount)` from `schema_migrations`.
   - **Branch A — Schema changed or query failed** (`queryErr != nil || liveSchema != j.PreDBSchema || liveCount != j.PreDBMigrationCount`):
     - Automatically invoke `Backup.RestoreSafety(ctx, j.SafetyBackup, onProgress)`, which runs `backup.Engine.Restore` with `SkipSafetyBackup: true` and `Probe` targeting the restored `open-pos.exe` (whose `--schema-version` matches the safety backup). `Restore` swaps DB + media back and verifies `/health` on the restored old binary without writing a redundant permanent safety backup of the broken DB.
   - **Branch B — Schema unchanged** (`queryErr == nil && liveSchema == j.PreDBSchema && liveCount == j.PreDBMigrationCount`):
     - **Fast path**: call `Services.StartServer(ctx)` directly with the restored old binary (zero DB downtime/restore overhead).
     - **Safety fallback**: if the fast path STILL fails `/health` (e.g. non-schema side effect), automatically fall through to `Backup.RestoreSafety(ctx, j.SafetyBackup, onProgress)`.
4. **Anti-loop cleanup**:
   - Delete the failed staging folder and write `<UpdatesDir>/failed.json` (`{"version": "<ToVersion>", "failed_at": "...", "error": "..."}`) so background auto-staging and boot `auto_apply` will NOT retry this broken version automatically (the operator can still click "Cập nhật ngay" manually to retry, and a newer version supersedes `failed.json`).
5. **Outcome reporting**:
   - If rollback succeeded: delete `.update-journal.json` and return a wrapped error clearly stating why the update failed and confirming rollback succeeded (noting whether DB was restored from safety backup).
   - If rollback itself failed: keep `.update-journal.json` on disk (so next startup can attempt recovery) and return `ErrRollbackFailed` naming the exact `SafetyBackup` `.opbak` path for manual recovery in the Sao lưu tab.

### 6.4 Crash Recovery (`RecoverInterrupted`) & Ordering with L2
On workspace open, **before** boot auto-apply and **before** `AutoStartServices`:

1. Read `.update-journal.json`. If absent → run `backup.RecoverInterrupted` as in L2 and return.
2. Switch on `j.Stage`:
   - `started` or `safety_done`: swap never started. Delete `.update-journal.json`; run `backup.RecoverInterrupted`.
   - `swapping`: crash occurred mid-file-swap before the new binary ever started. Existence-driven binary restoration: if `open-pos.exe.prev` exists, remove any partial `open-pos.exe` and rename `open-pos.exe.prev` → `open-pos.exe`. Do **not** write `failed.json` (this was a host power loss, not a broken release) and do **not** touch the database. Delete `.update-journal.json`; run `backup.RecoverInterrupted`.
   - `committed`: update finished before cleanup completed. Delete `open-pos.exe.prev`, clean staging dir, delete `.update-journal.json`; run `backup.RecoverInterrupted`.
   - `swapped`: crash occurred while starting/verifying the new binary or mid-rollback.
     - First, if `open-pos.exe.prev` exists, remove failed `open-pos.exe` and rename `open-pos.exe.prev` → `open-pos.exe` (guarantees the old binary is back in place BEFORE any DB recovery starts Server).
     - Next, call `Backup.RecoverInterrupted(ctx)` to resolve any leftover `.restore-journal.json` from an interrupted rollback restore, and branch on its `backup.RecoveryOutcome`:
       - `backup.RecoveryCompleted`: the pre-update safety restore had already committed before the crash — clean up staging dir and delete `.update-journal.json` (recovery complete).
       - `backup.RecoveryNone`, `backup.RecoveryCleaned`, or `backup.RecoveryRolledBack`: the DB may still hold the failed post-migration state (`RecoveryRolledBack` in L2 reverts an uncommitted restore back to the pre-restore/broken DB). Continue into Smart Rollback (§6.3 steps 3–5) so `schema_migrations` is checked and `RestoreSafety(j.SafetyBackup)` runs if needed before deleting `.update-journal.json`.

---

## 7. Scheduling, Safe Boot Auto-Apply & Concurrency

### 7.1 Background Check & Staging Loop (`updateController`)
- Starts when a workspace opens; stops cleanly on `SwitchDataDir` or `Shutdown`.
- Timing: initial check 5 seconds after workspace open (so UI launches instantaneously), then every **6 hours** while `cfg.Update.AutoCheck == true`.
- Offline resilience: network errors during automatic background checks are logged via `slog.Warn` and stored quietly in `UpdateStatus.LastCheckError` — **no** popup/toast spam when the cafe loses public Internet. Manual "Kiểm tra ngay" clicks DO surface errors clearly in the UI.
- Background staging: if a newer stable Server version is found, `cfg.Update.AutoApply == true`, and `failed.json` does not match that version (and it is not already staged), download + verify SHA256 + run preflight into `<UpdatesDir>/<ver>/` quietly in the background while services continue running uninterrupted.

### 7.2 Safe Boot Auto-Apply
- `Coordinator.Boot` spawns the asynchronous startup goroutine whenever `cfg.Behavior.AutoStartServices || cfg.Update.AutoApply` is `true` (after workspace open & crash recovery, and strictly **before** `svc.StartAll(autoCtx)`):
  1. If `cfg.Update.AutoApply == true`: inspect `<UpdatesDir>` for a valid `staged.json` whose `version` is strictly newer than installed `open-pos.exe` and not blocked by `failed.json`.
  2. If found: run `ApplyStaged(autoCtx)` (which starts PG if needed, takes safety backup, swaps, starts new Server, and verifies `/health`).
  3. On success: send a Windows notification `"Đã cập nhật Open POS lên phiên bản vX.Y.Z"`.
     - If `cfg.Behavior.AutoStartServices` is `true`: Server and PG are already running and healthy (`StartAll` is a no-op).
     - If `cfg.Behavior.AutoStartServices` is `false`: cleanly call `svc.StopAll(autoCtx)` after `/health` verification so the user's `auto_start_services: false` preference is honored.
  4. On failure & rollback: send a Windows notification `"Cập nhật Open POS thất bại — đã hoàn tác về vA.B.C"`. If `cfg.Behavior.AutoStartServices` is `true`, still proceed to `svc.StartAll(autoCtx)` so the cafe POS starts on the rolled-back binary; if `false`, call `svc.StopAll(autoCtx)` so services remain stopped.
- When the operator toggles `auto_apply` ON while services are already running, it only downloads/stages in the background; it **never** stops the running server.

### 7.3 Mutual Exclusion & Quit Guard
- `ApplyOnlineUpdate` / `ApplyLocalUpdate` / boot `ApplyStaged` acquire `Coordinator.ops` (same exclusive lock used by L2 `Restore` and `SwitchDataDir`), wait for any in-flight backup (`backupController.runMu`), and pause the L2 backup scheduler until done.
- `CheckForUpdates` and background `StageRelease` serialize on a separate `stageMu` so checks/downloads never block Start/Stop/Backup.
- While `UpdateStatus().Applying == true`:
  - `main.go` `requestQuit` shows a warning dialog (`"Đang cập nhật Open POS — vui lòng chờ hoàn tất trước khi thoát"`) and prevents quitting.
  - `SwitchDataDir` returns an error refusing to switch workspace mid-update.

---

## 8. UI Design

### 8.1 Sidebar (`internal/ui/shell.go`)
- Under brand title: replace hardcoded `"Launcher v1.0"` with `Launcher <ver>` from `coord.LauncherVersion()` (e.g. `Launcher v1.2.3`, or `Launcher dev` for unversioned dev builds).
- On the `"Cài đặt"` nav item: render a small accent indicator dot (`●`) whenever `UpdateStatus().ServerUpdateAvailable || UpdateStatus().StagedReady || UpdateStatus().LauncherUpdateAvailable`.

### 8.2 Overview Update Banner (`internal/ui/overview.go`)
Rendered at the top of the Overview scroll content (below the header band) only when relevant:

```text
+-----------------------------------------------------------------------------+
| [↑] Có bản cập nhật Open POS v1.3.0 (hiện tại v1.2.0)                       |
|     Hoặc: Đã tải sẵn v1.3.0 — sẽ tự cài khi mở lại Launcher                 |
|                                         [Xem chi tiết]  [Cập nhật ngay]     |
+-----------------------------------------------------------------------------+
```

- **While applying**: banner transforms into live stage status (`"Đang sao lưu an toàn trước khi cập nhật..."`, `"Đang khởi động bản mới và kiểm tra /health..."`) with a progress bar; Start/Stop/Restart buttons on Overview disable until finished.
- **Confirmation before applying while Server is running**: clicking `[Cập nhật ngay]` opens `dialogs.ConfirmAction`:
  - Title: `"Cập nhật Open POS lên vX.Y.Z"`
  - Detail: `"Máy chủ POS và KDS sẽ tạm ngưng khoảng 15–30 giây. Launcher sẽ tự động sao lưu an toàn trước khi nâng cấp và tự hoàn tác nếu gặp lỗi."`
  - Action button: `"Cập nhật ngay"`.
- **Launcher update notice**: if `LauncherUpdateAvailable` is true (and no Server apply is in progress), show a subtle muted notice line with a `[Mở trang tải]` button (`OpenExternal(ReleaseURL)`).

### 8.3 Settings Update Card (`internal/ui/settings.go`)
Placed above "Vận hành nâng cao" (removing the disabled L3 auto-update preview row from "Vận hành nâng cao", leaving only the disabled Windows Service Mode row for L3b):

```text
+-----------------------------------------------------------------------------+
| Cập nhật Open POS                                                           |
| Phiên bản Server: v1.2.0 (schema 000028) · Launcher: v1.2.0                 |
| Kiểm tra lần cuối: 5 phút trước                                             |
|                                                                             |
| [Status Box: Đang dùng bản mới nhất / Có bản mới v1.3.0 + Ghi chú phát hành |
|  / Đang tải 45% / Đang cập nhật... / Lỗi lần cuối]                          |
|                                                                             |
| [Kiểm tra ngay]  [Cài từ tệp (.zip / .exe)...]             [Cập nhật ngay]  |
|                                                                             |
| --------------------------------------------------------------------------- |
| Tự động kiểm tra bản cập nhật mới                                [ Switch ] |
| Kiểm tra khi mở Launcher và mỗi 6 giờ khi có Internet.                      |
|                                                                             |
| Tự tải sẵn & cài đặt khi khởi động Launcher                      [ Switch ] |
| Không bao giờ tự ngắt máy chủ khi đang chạy giữa ca bán hàng.               |
+-----------------------------------------------------------------------------+
```

- Both switches save immediately via the existing `SettingsView` `Watch` + `ApplySettings` flow (no service restart required).
- Clicking `"Cài từ tệp (.zip / .exe)..."` opens `PickFile`, runs offline staging + preflight first (so invalid files or schema downgrades fail immediately with a toast before stopping anything), then asks for confirmation showing the detected version & schema before applying.

---

## 9. Testing & Verification Strategy

### 9.1 `internal/updater` Unit & Failure-Injection Tests
- **Version & Release (`version_test.go`, `release_test.go`)**:
  - Incremental release parsing where `tag_name` (`v1.5.0`) differs from `open-pos_v1.4.0_windows_amd64.zip` and `open-pos-launcher_v1.2.0_windows_amd64.exe` — asserts zero false update loop.
  - ETag `304 Not Modified` handling; draft/prerelease rejection; missing `SHA256SUMS.txt` or asset; malformed JSON; oversized body rejection.
  - `CompareSemver` edge cases (`v` prefix, prerelease vs stable, `"dev"` build).
- **Staging & Preflight (`staging_test.go`)**:
  - Online download + SHA256 verification + extraction; SHA256 mismatch rejected and `.part` cleaned.
  - Offline `.zip` and `.exe` staging; Zip Slip rejected; binary `--version` mismatch rejected; schema downgrade (`candidate < current`) rejected with `ErrSchemaDowngrade`.
- **Journaled Apply & Smart Rollback (`engine_test.go`)**:
  - Happy path: safety backup → stop → swap → start + `/health` version match → cleanup `open-pos.exe.prev` & journal.
  - Safety backup fails → aborts untouched, server never stopped.
  - `/health` fails & `schema_migrations` unchanged → restores `open-pos.exe.prev`, starts old binary directly, asserts `RestoreSafety` NOT called.
  - `/health` fails & `schema_migrations` changed (new migration ran or count changed) → restores `open-pos.exe.prev` AND calls `RestoreSafety`.
  - `/health` fails & `schema_migrations` unchanged, but fast-path old binary start ALSO fails → falls back to `RestoreSafety`.
  - `/health` succeeds but reports wrong version → treated as failed update and rolled back.
  - `RecoverInterrupted` at every journal stage (`started`, `safety_done`, `swapping` with missing `open-pos.exe` + present `open-pos.exe.prev`, `swapped` with/without schema drift, `committed`, and simultaneous `.update-journal.json` + `.restore-journal.json` covering both `RecoveryCompleted` and `RecoveryRolledBack` outcomes).
- `internal/backup/restore_test.go`: `SkipSafetyBackup: true` skips creating a `-safety.opbak` while still completing journaled restore normally.

### 9.2 Coordinator & UI Tests
- `internal/app/update_test.go`:
  - `Boot` with `auto_apply: true` and `auto_start_services: true` applies staged update **before** `StartAll` and leaves services running.
  - `Boot` with `auto_apply: true` and `auto_start_services: false` applies staged update, verifies `/health`, and stops PG + Server afterward.
  - `Boot` with `auto_apply: false` skips apply and starts existing binary.
  - `Boot` and `SwitchDataDir` recover a workspace with missing `open-pos.exe` when `.update-journal.json` + `open-pos.exe.prev` exist (do not fall back to `ModeWizard`).
  - Failed boot auto-apply writes `failed.json`, rolls back, still runs `AutoStartServices`, and subsequent boot does NOT retry the failed version.
  - Background `auto_apply` stages while running but NEVER stops the running Server.
  - Mutual exclusion with `BackupNow` / `Restore` and `SwitchDataDir`.
- `internal/config/config_test.go`: v2 → v3 migration sets `AutoCheck: true, AutoApply: false`; v3 round-trip preserves user choices; v4 rejected as newer schema.
- `internal/ui`: `ui.NewTester` render tests with `len(tt.Untracked()) == 0` for Overview banner (available, staged, applying, launcher notice), Settings update card, and sidebar version + badge dot.
- Full verification gates: `cd apps/launcher && go tool mygo vet` and `cd apps/launcher && go test ./...` and `go build -o build/open-pos-launcher.exe .`.

---

## 10. Left to the Builder

The builder is free to settle these implementation-level details without coming back:
- Exact HTTP timeout durations (suggested: 15s for metadata/checksums, 10m for archive download) and retry count on transient network drops.
- Exact UI spacing, icon glyph choice (e.g. download/refresh/arrow-up SVG in `internal/ui/icons.go`), and release-notes character truncation length before "Xem đầy đủ trên GitHub".
- Helper decomposition inside `internal/updater` (e.g. whether `provision.DownloadWithSHA256` / `provision.ExtractZipSafe` / `provision.ParseSHA256Sums` are imported directly from `internal/provision` — recommended to avoid duplication).
- Exact log fields in `slog` (ensuring all errors continue passing through `config.RedactSecrets`).
