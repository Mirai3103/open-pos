# Open POS Launcher L3a (Safe Server Updater) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a rollback-protected `open-pos.exe` updater (online GitHub Releases + offline `.zip`/`.exe`) with safe boot-only auto-apply, L2 safety backup integration, crash recovery, and Launcher version notices to `apps/launcher`.

**Architecture:** Introduce a pure-Go `apps/launcher/internal/updater` package (mirroring `internal/backup` with injectable HTTP, clock, runner, backup, supervisor, and schema-query interfaces) coordinated by `internal/app/update.go` (`updateController`). All updates pass through a single staging & preflight verification gate, record checkpoints in `runtime/.update-journal.json`, and roll back automatically (skipping DB restore when `schema_migrations` is unchanged, falling back to L2 `backup.Engine.Restore` with `SkipSafetyBackup: true` when migrations ran or old-binary health fails). UI integrates into the existing 5-tab shell via an Overview banner, a Settings update card, and a real sidebar Launcher version + Settings badge dot.

**Tech Stack:** Go 1.27 (`CGO_ENABLED=0`, Windows `amd64`), MyGo v1.0 Native UI (`github.com/egoist/mygo`), `apps/launcher/internal/backup`, `apps/launcher/internal/provision`, `apps/launcher/internal/supervisor`, `log/slog`.

**Spec:** [`docs/superpowers/specs/2026-12-16-launcher-l3a-updater-design.md`](../specs/2026-12-16-launcher-l3a-updater-design.md)

## Global Constraints

- `apps/launcher` stays `CGO_ENABLED=0`, pure Go; `internal/updater` must have zero `mygo/ui` imports and zero package-level mutable state.
- Zero changes to `apps/server`, `apps/web`, `apps/guest`, `apps/desktop`, or `.github/workflows/release.yml`.
- All child processes (`open-pos.exe --version`, `--schema-version`) run via `CREATE_NO_WINDOW` with a 5-second timeout; all logged/displayed error strings pass through `config.RedactSecrets`.
- Never interrupt a running `open-pos.exe` automatically (`auto_apply` stages in background and applies ONLY during `Coordinator.Boot` before `AutoStartServices`).
- Never allow a schema downgrade (`backup.CompareSchema(candidate, current) < 0` is refused before stopping Server).
- Every MyGo Native UI view/change must pass `go tool mygo vet` and `ui.NewTester` with `len(tt.Untracked()) == 0`.
- All user-facing copy is Vietnamese matching existing Launcher tone and `brand.Current().AppName` / `brand.Current().LauncherName`.

## Review Focus

1. **Tampered/corrupted staged binary before boot apply**: `staged.json` is valid, but `open-pos.exe` in staging changed on disk → `ApplyStaged` must fail SHA-256 re-verification before stopping Server or creating a safety backup, delete the bad staging dir, and return an error (pinned in Task 4).
2. **Simultaneous `.update-journal.json` (`swapped`) + `.restore-journal.json` with L2 rollback**: crash mid-rollback caused L2 `RecoverInterrupted` to return `RecoveryRolledBack` (restoring the broken post-migration DB) → `updater.RecoverInterrupted` must NOT delete `.update-journal.json` and must re-run `RestoreSafety` (pinned in Task 4).
3. **Power loss mid-swap (`JournalSwapping`) leaving `open-pos.exe` absent**: `open-pos.exe` was renamed to `open-pos.exe.prev` before crash → `Boot` and `SwitchDataDir` must detect the recoverable journal instead of routing to `ModeWizard`, restore `open-pos.exe.prev`, and NOT write `failed.json` (pinned in Tasks 4 & 5).
4. **Incremental GitHub Release carrying forward an unchanged Server asset**: tag `v1.5.0` ships `open-pos_v1.4.0_windows_amd64.zip` while installed Server is `v1.4.0` → `Check` reports `ServerUpdateAvailable == false` with no update loop (pinned in Task 2).
5. **Unversioned `"dev"` Server or `"0.0.1"` Launcher build**: never triggers background staging, boot auto-apply, or Overview nag banner, while allowing manual check + explicit manual install from Settings (pinned in Tasks 2 & 5).

---

## File Structure

- **Modify:**
  - `apps/launcher/internal/config/config.go` & `config_test.go` — schema v2→v3 migration, `DefaultUpdate()` (`AutoCheck: true, AutoApply: false`).
  - `apps/launcher/internal/workspace/workspace.go` & `workspace_test.go` — `UpdatesDir`, `ServerPrevExe`, `UpdateJournalFile` fields on `Layout`.
  - `apps/launcher/internal/backup/restore.go` & `restore_test.go` — `SkipSafetyBackup bool` on `RestoreOptions`.
  - `apps/launcher/internal/app/state.go` — `HostHooks.LauncherVersion`.
  - `apps/launcher/internal/app/backup.go` — internal helpers for `updater` (`createSafety`, `restoreSafety`, `recoverInterrupted`, `queryLiveSchema`, `pauseScheduler`, `resumeScheduler`, `startWithoutRecovery`).
  - `apps/launcher/internal/app/coordinator.go` — recoverable-journal workspace detection in `Boot`/`SwitchDataDir`, coordinated recovery order, boot `auto_apply` gating (both `AutoStartServices: true` and `false`), `Shutdown` & `SwitchDataDir` guards, `LauncherVersion()`.
  - `apps/launcher/main.go`, `apps/launcher/tray.go`, `apps/launcher/main_test.go` — `LauncherVersion: mygo.App.Version()`, mid-update quit guard, tray tooltip & menu disable while applying.
  - `apps/launcher/internal/ui/icons.go`, `shell.go`, `overview.go`, `settings.go`, `shell_test.go` — real Launcher version, Settings badge dot, Overview update banner + Launcher notice, Settings update card.
- **Create:**
  - `apps/launcher/internal/updater/errors.go` — sentinel errors.
  - `apps/launcher/internal/updater/version.go` & `version_test.go` — semver parsing/comparison, `--version` & release asset version parsers.
  - `apps/launcher/internal/updater/release.go` & `release_test.go` — GitHub Releases `/releases/latest` client with ETag/304 & 2 MiB caps.
  - `apps/launcher/internal/updater/staging.go` & `staging_test.go` — online/offline staging, preflight verification, `staged.json`, `failed.json`, cleanup.
  - `apps/launcher/internal/updater/journal.go` — `.update-journal.json` types, read/write, `HasRecoverableJournal`.
  - `apps/launcher/internal/updater/engine.go` & `engine_test.go` — `Engine` (`Check`, `StageRelease`, `StageLocalFile`, `ApplyStaged`, `RecoverInterrupted`) & smart rollback.
  - `apps/launcher/internal/app/update.go` & `update_test.go` — `updateController`, `UpdateStatus`, background checker/stager, Coordinator update methods.
  - `apps/launcher/internal/ui/update_test.go` — `ui.NewTester` tests for Overview banner, Settings update card, and sidebar badge/version.

---

### Task 1: Config v3 Migration, Workspace Paths & Backup `SkipSafetyBackup`

**Files:**
- Modify: `apps/launcher/internal/config/config.go:13,124-212`
- Modify: `apps/launcher/internal/config/config_test.go`
- Modify: `apps/launcher/internal/workspace/workspace.go:18-65`
- Modify: `apps/launcher/internal/workspace/workspace_test.go`
- Modify: `apps/launcher/internal/backup/restore.go:20-26,146-159`
- Modify: `apps/launcher/internal/backup/restore_test.go`

**Interfaces:**
- Produces:
  - `config.CurrentSchemaVersion = 3`
  - `config.DefaultUpdate() config.UpdateConfig` (`{AutoCheck: true, AutoApply: false}`)
  - `workspace.Layout.UpdatesDir` (`<TmpDir>/updates`), `workspace.Layout.ServerPrevExe` (`<ServerDir>/open-pos.exe.prev`), `workspace.Layout.UpdateJournalFile` (`<RuntimeDir>/.update-journal.json`)
  - `backup.RestoreOptions.SkipSafetyBackup bool`

- [ ] **Step 1: Write failing tests for config v3, workspace layout, and `SkipSafetyBackup`**

Add to `apps/launcher/internal/config/config_test.go`:
```go
func TestLoadMigratesV2ToV3UpdateDefaults(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "launcher.json")
	raw := `{"schema_version":2,"postgres":{"port":5432,"user":"cafe_pos","database":"cafe_pos"},"server":{"port":8080,"lan_enabled":true},"update":{"auto_check":false,"auto_apply":false}}`
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load v2: %v", err)
	}
	if cfg.SchemaVersion != 3 || !cfg.Update.AutoCheck || cfg.Update.AutoApply {
		t.Fatalf("got schema=%d update=%+v, want schema=3 AutoCheck=true AutoApply=false", cfg.SchemaVersion, cfg.Update)
	}
}

func TestLoadV3PreservesUpdateSettingsAndRejectsV4(t *testing.T) {
	dir := t.TempDir()
	p3 := filepath.Join(dir, "v3.json")
	cfg := Default()
	cfg.Update = UpdateConfig{AutoCheck: false, AutoApply: true}
	if err := Save(p3, cfg); err != nil {
		t.Fatal(err)
	}
	got, err := Load(p3)
	if err != nil || got.Update.AutoCheck || !got.Update.AutoApply {
		t.Fatalf("v3 round-trip got=%+v err=%v", got.Update, err)
	}
	p4 := filepath.Join(dir, "v4.json")
	if err := os.WriteFile(p4, []byte(`{"schema_version":4}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(p4); err == nil {
		t.Fatal("expected error for schema_version 4")
	}
}
```

Add to `apps/launcher/internal/workspace/workspace_test.go`:
```go
func TestLayoutUpdaterPaths(t *testing.T) {
	l := NewLayout(`C:\OpenPOS`)
	if l.UpdatesDir != filepath.Join(l.TmpDir, "updates") {
		t.Fatalf("UpdatesDir=%q", l.UpdatesDir)
	}
	if l.ServerPrevExe != filepath.Join(l.ServerDir, "open-pos.exe.prev") {
		t.Fatalf("ServerPrevExe=%q", l.ServerPrevExe)
	}
	if l.UpdateJournalFile != filepath.Join(l.RuntimeDir, ".update-journal.json") {
		t.Fatalf("UpdateJournalFile=%q", l.UpdateJournalFile)
	}
}
```

Add to `apps/launcher/internal/backup/restore_test.go`:
```go
func TestRestoreSkipSafetyBackup(t *testing.T) {
	// Set up an engine with a valid archive and fake tools/services using existing test helpers.
	// Call e.Restore(ctx, archivePath, RestoreOptions{SkipSafetyBackup: true, Probe: ..., Services: ...}).
	// Assert err == nil, res.Safety == nil, and no *-safety.opbak file was created in layout.BackupsDir.
}
```

- [ ] **Step 2: Run tests to verify failure**

Run: `Push-Location apps\launcher; go test ./internal/config ./internal/workspace ./internal/backup -run "TestLoadMigratesV2ToV3UpdateDefaults|TestLoadV3PreservesUpdateSettingsAndRejectsV4|TestLayoutUpdaterPaths|TestRestoreSkipSafetyBackup" -v; Pop-Location`
Expected: FAIL (compile error for missing fields/values or assertion failure).

- [ ] **Step 3: Implement config v3, layout paths, and `SkipSafetyBackup`**

- `apps/launcher/internal/config/config.go`:
  - Set `const CurrentSchemaVersion = 3`.
  - Add `func DefaultUpdate() UpdateConfig { return UpdateConfig{AutoCheck: true, AutoApply: false} }`.
  - Set `Update: DefaultUpdate()` in `Default()`.
  - In `Load`: after `if probe.SchemaVersion < 2`, add `if probe.SchemaVersion < 3 { cfg.Update = DefaultUpdate() }`.
- `apps/launcher/internal/workspace/workspace.go`:
  - Add `UpdatesDir`, `ServerPrevExe`, `UpdateJournalFile` fields to `Layout` and initialize them in `NewLayout`.
- `apps/launcher/internal/backup/restore.go`:
  - Add `SkipSafetyBackup bool` to `RestoreOptions`.
  - Wrap lines 146–156 (`e.Create(ctx, CreateOptions{Kind: KindSafety})`) in `if !o.SkipSafetyBackup { ... }` so `JournalSafetyDone` is still checkpointed cleanly with `res.Safety == nil`.

- [ ] **Step 4: Run package tests to verify pass**

Run: `Push-Location apps\launcher; go test ./internal/config ./internal/workspace ./internal/backup -v; Pop-Location`
Expected: PASS (all existing + new tests green; check any existing `config_test.go` assertions on `CurrentSchemaVersion == 2` and update them to `3`).

- [ ] **Step 5: Commit**

```powershell
git add apps/launcher/internal/config apps/launcher/internal/workspace apps/launcher/internal/backup
git commit -m "feat(launcher): add config v3 update defaults, updater paths, and Restore SkipSafetyBackup"
```

---

### Task 2: `internal/updater` — Errors, Version Parsing & GitHub Release Discovery

**Files:**
- Create: `apps/launcher/internal/updater/errors.go`
- Create: `apps/launcher/internal/updater/version.go`
- Create: `apps/launcher/internal/updater/release.go`
- Test: `apps/launcher/internal/updater/version_test.go`
- Test: `apps/launcher/internal/updater/release_test.go`

**Interfaces:**
- Consumes: `provision.Manifest` (`GitHubAPIBase`, `GitHubOwner`, `GitHubRepo`)
- Produces:
  - Sentinel errors in `errors.go`: `ErrNoUpdateAvailable`, `ErrSchemaDowngrade`, `ErrInvalidPackage`, `ErrChecksumMismatch`, `ErrVersionMismatch`, `ErrInsufficientSpace`, `ErrSafetyBackupFailed`, `ErrHealthCheckFailed`, `ErrRollbackFailed`, `ErrNotModified`, `ErrUpdateBusy`
  - `CompareSemver(a, b string) (int, error)` — returns `-1/0/+1`; normalizes leading `v`, ignores `+build`, sorts `-prerelease` below stable `MAJOR.MINOR.PATCH`
  - `IsReleaseVersion(v string) bool` — `true` for valid semver strictly greater than `0.0.1` and without `-dev` / empty / `"dev"`
  - `IsValidSemver(v string) bool`
  - `NormalizeVersion(v string) string` — trims whitespace and ensures single leading `v` when valid semver
  - `ParseServerVersionOutput(out string) (string, error)` — parses `open-pos <Version> (...)`
  - `ParseServerAssetVersion(name string) (string, bool)` — matches `^open-pos_(.+)_windows_amd64\.zip$`
  - `ParseLauncherAssetVersion(name string) (string, bool)` — matches `^open-pos-launcher_(.+)_windows_amd64\.exe$`
  - `type ReleaseInfo struct { TagName, ServerVersion, ServerArchiveName, ServerArchiveURL, ChecksumsURL, LauncherVersion, ReleaseNotes, ReleaseURL, ETag string; PublishedAt time.Time }`
  - `FetchLatestRelease(ctx context.Context, client *http.Client, m provision.Manifest, etag, userAgent string) (ReleaseInfo, error)` — returns `ErrNotModified` on HTTP `304`, rejects `draft`/`prerelease`, caps JSON read at `2 << 20` bytes.

- [ ] **Step 1: Write failing tests in `version_test.go` and `release_test.go`**

In `apps/launcher/internal/updater/version_test.go`, cover:
- `TestCompareSemver`: `v1.2.0` vs `1.2.0` (`0`), `v1.2.1` > `v1.2.0` (`+1`), `v1.10.0` > `v1.2.0` (`+1`), `v1.2.0-rc.1` < `v1.2.0` (`-1`), `v1.2.0+build1` == `v1.2.0` (`0`), `"dev"` returns error.
- `TestIsReleaseVersion`: `"dev"`, `""`, `"0.0.1"`, `"v0.0.1"`, `"v0.0.0-dev.abc"` → `false`; `"1.0.0"`, `"v1.2.3"` → `true`.
- `TestParseServerVersionOutput`: `"open-pos v1.2.3 (commit abcdef123456, built 2026-12-16T00:00:00Z)\n"` → `"v1.2.3"`; `"open-pos dev (commit unknown, built unknown)"` → `"dev"`; `"postgres 18.4"` → error.
- `TestParseAssetVersions`: `"open-pos_v1.4.0_windows_amd64.zip"` → `"v1.4.0", true`; `"open-pos-launcher_v1.2.0_windows_amd64.exe"` → `"v1.2.0", true`; linux tarballs / unrelated names → `"", false`.

In `apps/launcher/internal/updater/release_test.go` (using `httptest.NewServer`), cover:
- `TestFetchLatestReleaseIncrementalAssets` *(Review Focus #4)*: tag `v1.5.0`, assets `open-pos_v1.4.0_windows_amd64.zip`, `open-pos-launcher_v1.2.0_windows_amd64.exe`, `SHA256SUMS.txt` → asserts `info.TagName == "v1.5.0"`, `info.ServerVersion == "v1.4.0"`, `info.LauncherVersion == "v1.2.0"`, `info.ETag != ""`.
- `TestFetchLatestReleaseETag304`: sends `If-None-Match`, server returns `304` → returns `ErrNotModified`.
- `TestFetchLatestReleaseRejectsDraftPrereleaseAndMissingAssets`: `draft: true`, `prerelease: true`, missing `SHA256SUMS.txt`, missing server zip → error.
- `TestFetchLatestReleaseRejectsOversizedBody`: body > `2 MiB` → error without exhausting memory.

- [ ] **Step 2: Run tests to verify failure**

Run: `Push-Location apps\launcher; go test ./internal/updater/... -v; Pop-Location`
Expected: FAIL (package/symbols undefined).

- [ ] **Step 3: Implement `errors.go`, `version.go`, and `release.go`**

- Implement sentinel errors in `errors.go`.
- Implement semver and asset/CLI parsers in `version.go`.
- Implement `FetchLatestRelease` in `release.go` using `io.LimitReader(resp.Body, maxMetadataBytes+1)` (2 MiB limit), `Accept: application/vnd.github+json`, `If-None-Match` when `etag != ""`, and rejecting `draft || prerelease`.

- [ ] **Step 4: Run tests to verify pass**

Run: `Push-Location apps\launcher; go test ./internal/updater/... -v; Pop-Location`
Expected: PASS.

- [ ] **Step 5: Commit**

```powershell
git add apps/launcher/internal/updater/errors.go apps/launcher/internal/updater/version.go apps/launcher/internal/updater/release.go apps/launcher/internal/updater/version_test.go apps/launcher/internal/updater/release_test.go
git commit -m "feat(launcher): add updater version parsing and GitHub release client"
```

---

### Task 3: `internal/updater` — Staging, Offline Packages, Preflight Verification & Anti-Loop Marker

**Files:**
- Create: `apps/launcher/internal/updater/staging.go`
- Test: `apps/launcher/internal/updater/staging_test.go`

**Interfaces:**
- Consumes:
  - `workspace.Layout` (`UpdatesDir`, `TmpDir`, `ServerExe`)
  - `provision.DownloadWithSHA256`, `provision.ExtractZipSafe`, `provision.ParseSHA256Sums`
  - `backup.CmdRunner`, `backup.ValidSchemaVersion`, `backup.CompareSchema`
  - `updater.ReleaseInfo`, `updater.ParseServerVersionOutput`, `updater.CompareSemver`, `updater.NormalizeVersion`
- Produces:
  - `const MinStagingFreeBytes uint64 = 150 * 1024 * 1024`
  - `type StagedUpdate struct { Version, SchemaVersion, SHA256, Source, ReleaseURL, Dir, ExePath string; StagedAt time.Time }` (`Source`: `"github"` or `"local"`; `Dir` and `ExePath` derived on load, omitted from JSON via `json:"-"`)
  - `type FailedMarker struct { Version string; FailedAt time.Time; Error string }`
  - `StageRelease(ctx context.Context, client *http.Client, layout workspace.Layout, rel ReleaseInfo, currentSchema string, run backup.CmdRunner, freeBytes func(string) (uint64, error), now func() time.Time, onProgress func(done, total int64)) (StagedUpdate, error)`
  - `StageLocalFile(ctx context.Context, layout workspace.Layout, filePath, currentSchema string, run backup.CmdRunner, freeBytes func(string) (uint64, error), now func() time.Time) (StagedUpdate, error)`
  - `VerifyStagedBinary(st StagedUpdate) error` — recomputes SHA-256 of `st.ExePath` and compares against `st.SHA256`
  - `LoadBestStaged(updatesDir string) (StagedUpdate, bool, error)` — scans `<updatesDir>/*/staged.json`, returns newest valid online/local staged update (highest semver)
  - `WriteFailedMarker(updatesDir string, m FailedMarker) error` / `ReadFailedMarker(updatesDir string) (FailedMarker, bool)` / `ClearFailedMarker(updatesDir string) error`
  - `CleanupStaging(updatesDir, keepDir string) error` — removes all subdirectories except `keepDir` (preserving `failed.json` unless cleared separately)

- [ ] **Step 1: Write failing tests in `staging_test.go`**

Cover:
- `TestStageReleaseHappyPath`: `httptest` serving `SHA256SUMS.txt` + zip containing `open-pos.exe` + fake `CmdRunner` returning `open-pos v1.3.0 (commit abc, built now)` and `000029_add_feature.sql` → writes `staged.json` atomically, `VerifyStagedBinary` succeeds, `LoadBestStaged` finds it.
- `TestStageReleaseRejectsChecksumAndVersionMismatch`: bad SHA-256 returns `ErrChecksumMismatch` (cleans `.part` & stage dir); binary reporting `v1.2.0` when asset claimed `v1.3.0` returns `ErrVersionMismatch` and cleans stage dir.
- `TestStageLocalFileZipAndExe`: both `.zip` (with `open-pos.exe` at root or 1 nested folder) and `.exe` work; Zip Slip archive rejected; `.zip` missing `open-pos.exe` returns `ErrInvalidPackage`.
- `TestStagingRejectsSchemaDowngradeAndLowSpace`: `candidateSchema = 000027_old.sql` vs `currentSchema = 000028_cur.sql` → `ErrSchemaDowngrade`; `freeBytes < 150 MiB` → `ErrInsufficientSpace`.
- `TestVerifyStagedBinaryDetectsTampering`: mutating a byte in staged `open-pos.exe` after staging → `VerifyStagedBinary` returns `ErrChecksumMismatch`.
- `TestFailedMarkerRoundTripAndCleanup`: `WriteFailedMarker` / `ReadFailedMarker` / `ClearFailedMarker` + `CleanupStaging` preserves `keepDir` and `failed.json`.

- [ ] **Step 2: Run tests to verify failure**

Run: `Push-Location apps\launcher; go test ./internal/updater -run "TestStage|TestVerifyStaged|TestFailedMarker" -v; Pop-Location`
Expected: FAIL.

- [ ] **Step 3: Implement `staging.go`**

- Fetch `SHA256SUMS.txt` with `2 MiB` cap and parse via `provision.ParseSHA256Sums`.
- Download zip via `provision.DownloadWithSHA256` to `<TmpDir>/<ArchiveName>.part` (removed via defer), extract via `provision.ExtractZipSafe`, locate `open-pos.exe` (root or 1-level child dir), move into `<UpdatesDir>/<sanitized-ver>/open-pos.exe`.
- Run preflight via `run` with 5s timeout per call: `--version` (must parse `open-pos <ver>`, and match `rel.ServerVersion` when `Source == "github"`), `--schema-version` (must satisfy `backup.ValidSchemaVersion`), and compare against `currentSchema` via `backup.CompareSchema` when `currentSchema != ""` (reject `< 0` with `ErrSchemaDowngrade`).
- Compute SHA-256 of `open-pos.exe` and write `staged.json` atomically via `config.WriteFileAtomic`. On any error before `staged.json` is written, remove the staging subdirectory.

- [ ] **Step 4: Run tests to verify pass**

Run: `Push-Location apps\launcher; go test ./internal/updater/... -v; Pop-Location`
Expected: PASS.

- [ ] **Step 5: Commit**

```powershell
git add apps/launcher/internal/updater/staging.go apps/launcher/internal/updater/staging_test.go
git commit -m "feat(launcher): add updater online/offline staging and preflight verification"
```

---

### Task 4: `internal/updater` — Journaled Apply, Smart Rollback & Crash Recovery

**Files:**
- Create: `apps/launcher/internal/updater/journal.go`
- Create: `apps/launcher/internal/updater/engine.go`
- Test: `apps/launcher/internal/updater/engine_test.go`

**Interfaces:**
- Consumes:
  - `backup.Entry`, `backup.Progress`, `backup.RecoveryOutcome` (`RecoveryNone`, `RecoveryCleaned`, `RecoveryRolledBack`, `RecoveryCompleted`), `backup.CompareSchema`, `backup.CmdRunner`
  - `updater.ReleaseInfo`, `updater.StagedUpdate`, `updater.VerifyStagedBinary`, `updater.WriteFailedMarker`, `updater.ClearFailedMarker`, `updater.CleanupStaging`
- Produces:
  - `type JournalStage string` (`JournalStarted`, `JournalSafetyDone`, `JournalSwapping`, `JournalSwapped`, `JournalCommitted`)
  - `type Journal struct { Stage JournalStage; FromVersion, ToVersion, FromSchema, ToSchema, PreDBSchema string; PreDBMigrationCount int; ServerExe, PrevExe, StagedExe, SafetyBackup string; UpdatedAt time.Time }`
  - `ReadJournal(path string) (Journal, bool, error)` / `WriteJournal(path string, j Journal) error`
  - `HasRecoverableJournal(layout workspace.Layout) bool` — `true` when `layout.UpdateJournalFile` exists and parses cleanly AND `layout.ServerPrevExe` exists on disk
  - `type BackupControl interface { CreateSafety(ctx context.Context, onProgress func(backup.Progress)) (backup.Entry, error); RestoreSafety(ctx context.Context, safetyPath string, onProgress func(backup.Progress)) error; RecoverInterrupted(ctx context.Context) (backup.RecoveryOutcome, error) }`
  - `type ServiceControl interface { EnsurePostgres(ctx context.Context) error; StopServer(ctx context.Context) error; StartServer(ctx context.Context) (runningVersion string, err error) }`
  - `type SchemaQuerier interface { QueryLiveSchema(ctx context.Context) (maxVersion string, migrationCount int, err error) }`
  - `type Stage string` (`StageCheck`, `StageDownload`, `StageVerify`, `StageSafetyBackup`, `StageStopServer`, `StageSwap`, `StageStartServer`, `StageRollback`, `StageCommit`)
  - `type Progress struct { Stage Stage; Done, Total int64; Message string }`
  - `type CheckResult struct { InstalledServerVersion, InstalledServerSchema, InstalledLauncherVersion string; Release ReleaseInfo; HasRelease, ServerUpdateAvailable, LauncherUpdateAvailable, NotModified bool }`
  - `type ApplyResult struct { FromVersion, ToVersion, SafetyBackupPath string; RolledBack, DBRestored bool }`
  - `type RecoveryOutcome string` (`RecoveryNone`, `RecoveryCleaned`, `RecoveryRestoredBinary`, `RecoveryRolledBack`, `RecoveryCompleted`)
  - `type Deps struct { Layout workspace.Layout; HTTP *http.Client; Manifest provision.Manifest; Runner backup.CmdRunner; Backup BackupControl; Services ServiceControl; Schema SchemaQuerier; Now func() time.Time; FreeBytes func(string) (uint64, error); LauncherVersion string }`
  - `NewEngine(d Deps) *Engine`
  - `(*Engine).Check(ctx context.Context, installedServerVersion, lastETag string) (CheckResult, error)`
  - `(*Engine).StageRelease(ctx context.Context, rel ReleaseInfo, onProgress func(Progress)) (StagedUpdate, error)`
  - `(*Engine).StageLocalFile(ctx context.Context, filePath string) (StagedUpdate, error)`
  - `(*Engine).ApplyStaged(ctx context.Context, st StagedUpdate, onProgress func(Progress)) (ApplyResult, error)`
  - `(*Engine).RecoverInterrupted(ctx context.Context) (RecoveryOutcome, error)`

- [ ] **Step 1: Write failing tests in `engine_test.go`**

Using fake `BackupControl`, `ServiceControl`, `SchemaQuerier`, and `CmdRunner`, cover every branch:
- `TestEngineCheckServerAndLauncherComparison`: incremental release (`tag v1.5.0`, `server v1.4.0`, `launcher v1.3.0`) against installed `server v1.4.0`, `launcher v1.2.0` → `ServerUpdateAvailable == false`, `LauncherUpdateAvailable == true`; dev server (`"dev"`) & dev launcher (`"0.0.1"`) → both `false` *(Review Focus #4 & #5)*.
- `TestEngineApplyStagedHappyPath`: verifies order (`VerifyStagedBinary` → `EnsurePostgres` → `QueryLiveSchema` → `CreateSafety` → `StopServer` → swap → `StartServer` → cleanup `.prev`, staging dir, journal, `failed.json`); verifies `open-pos.exe` now contains new bytes.
- `TestEngineApplyStagedTamperedBinaryAbortsUntouched` *(Review Focus #1)*: tamper with staged `open-pos.exe` → fails before `StopServer` or `CreateSafety`, deletes bad staging dir, leaves live `open-pos.exe` untouched.
- `TestEngineApplyStagedSafetyBackupFailsAbortsUntouched`: `CreateSafety` fails → `ErrSafetyBackupFailed`, `StopServer` never called, journal removed.
- `TestEngineApplyStagedSchemaDowngradeAgainstLiveDB`: live DB reports newer schema than staged → `ErrSchemaDowngrade`, server untouched.
- `TestEngineApplyStagedHealthFailsUnchangedSchemaFastRollback`: `StartServer` fails on new binary, `QueryLiveSchema` unchanged → restores `open-pos.exe.prev`, starts old binary directly, asserts `RestoreSafety` call count == 0, `res.RolledBack == true`, `res.DBRestored == false`, writes `failed.json`, removes journal.
- `TestEngineApplyStagedHealthFailsSchemaChangedRestoresDB`: `StartServer` fails on new binary, `QueryLiveSchema` shows new migration (or higher count) → restores `open-pos.exe.prev` AND calls `RestoreSafety(j.SafetyBackup)`, `res.RolledBack == true`, `res.DBRestored == true`, writes `failed.json`, removes journal.
- `TestEngineApplyStagedFastRollbackFailsFallsBackToDBRestore`: schema unchanged, new binary fails, old binary fast start ALSO fails → calls `RestoreSafety(j.SafetyBackup)`, `res.DBRestored == true`.
- `TestEngineApplyStagedWrongHealthVersionTriggersRollback`: new binary starts healthy but reports `v1.1.0` instead of `v1.3.0` → rolls back.
- `TestEngineApplyStagedRollbackFailureKeepsJournal`: `RestoreSafety` fails → returns `ErrRollbackFailed` mentioning safety backup path and keeps `.update-journal.json` on disk.
- `TestEngineRecoverInterruptedAllStages`:
  - `started` / `safety_done` → cleans journal, calls `Backup.RecoverInterrupted`, returns `RecoveryCleaned`.
  - `swapping` *(Review Focus #3)* with missing `open-pos.exe` and existing `open-pos.exe.prev` → restores `open-pos.exe.prev` → `open-pos.exe`, does NOT write `failed.json`, does NOT call `RestoreSafety`, removes journal, returns `RecoveryRestoredBinary`.
  - `committed` → cleans `.prev`, staging dir, journal, returns `RecoveryCompleted`.
  - `swapped` + `Backup.RecoverInterrupted` returns `backup.RecoveryCompleted` → restores `.prev` if present, cleans staging & journal, does NOT call `RestoreSafety`, returns `RecoveryCompleted`.
  - `swapped` + `Backup.RecoverInterrupted` returns `backup.RecoveryRolledBack` *(Review Focus #2)* with drifted live schema → restores `.prev`, sees `RecoveryRolledBack`, continues into Smart Rollback and calls `RestoreSafety(j.SafetyBackup)`, removes journal, returns `RecoveryRolledBack`.
  - `swapped` + `Backup.RecoverInterrupted` returns `backup.RecoveryNone` with unchanged schema → restores `.prev`, verifies fast start, removes journal, returns `RecoveryRolledBack`.
- `TestHasRecoverableJournal`: returns `true` only when both journal file and `open-pos.exe.prev` exist.

- [ ] **Step 2: Run tests to verify failure**

Run: `Push-Location apps\launcher; go test ./internal/updater -run "TestEngine|TestHasRecoverable" -v; Pop-Location`
Expected: FAIL.

- [ ] **Step 3: Implement `journal.go` and `engine.go`**

- Implement `journal.go` using `config.WriteFileAtomic` for `WriteJournal`.
- Implement `engine.go` strictly following Spec §6.2 (Apply Sequence), §6.3 (Smart Rollback), and §6.4 (Crash Recovery + L2 ordering).
  - Binary swap helper: write `JournalSwapping` BEFORE removing/renaming `open-pos.exe`; install `staged_exe` into `runtime/server/open-pos.exe` via rename-if-same-volume else copy-to-temp + fsync + rename; if swap fails before `JournalSwapped`, restore `.prev` immediately, remove journal, and abort without writing `failed.json` or touching DB.
  - Ensure `ApplyStaged` deletes the bad staging dir on `VerifyStagedBinary` failure so a corrupted stage cannot loop on boot.

- [ ] **Step 4: Run tests to verify pass**

Run: `Push-Location apps\launcher; go test ./internal/updater/... -v; Pop-Location`
Expected: PASS.

- [ ] **Step 5: Commit**

```powershell
git add apps/launcher/internal/updater/journal.go apps/launcher/internal/updater/engine.go apps/launcher/internal/updater/engine_test.go
git commit -m "feat(launcher): implement journaled updater engine, smart rollback, and crash recovery"
```

---

### Task 5: `internal/app` — `updateController`, Coordinator Boot Auto-Apply & Concurrency Guards

**Files:**
- Modify: `apps/launcher/internal/app/state.go:12-22`
- Modify: `apps/launcher/internal/app/backup.go:74-150,406-455`
- Modify: `apps/launcher/internal/app/coordinator.go:28-190,413-485,540-616`
- Create: `apps/launcher/internal/app/update.go`
- Test: `apps/launcher/internal/app/update_test.go`

**Interfaces:**
- Consumes: `updater.Engine`, `updater.Deps`, `updater.CheckResult`, `updater.StagedUpdate`, `updater.ApplyResult`, `updater.HasRecoverableJournal`, `updater.LoadBestStaged`, `updater.ReadFailedMarker`
- Produces:
  - `HostHooks.LauncherVersion string`
  - `type UpdateStatus struct { InstalledServerVersion, InstalledServerSchema, InstalledLauncherVersion, LatestServerVersion, LatestLauncherVersion, ReleaseNotes, ReleaseURL string; ServerUpdateAvailable, LauncherUpdateAvailable, StagedReady bool; StagedVersion string; Checking, Staging, Applying bool; Progress updater.Progress; LastCheckedAt time.Time; LastCheckError, LastApplyError string }`
  - `(*Coordinator).LauncherVersion() string`
  - `(*Coordinator).UpdateStatus() UpdateStatus`
  - `(*Coordinator).CheckForUpdates(ctx context.Context) (UpdateStatus, error)`
  - `(*Coordinator).StageLocalUpdate(ctx context.Context, filePath string) (updater.StagedUpdate, error)` (lets UI preflight a local `.zip`/`.exe` and display version/schema in confirmation dialog before calling `ApplyStagedUpdate`)
  - `(*Coordinator).ApplyOnlineUpdate(ctx context.Context) (updater.ApplyResult, error)`
  - `(*Coordinator).ApplyStagedUpdate(ctx context.Context, st updater.StagedUpdate) (updater.ApplyResult, error)`
  - `(*Coordinator).CancelUpdate()`

- [ ] **Step 1: Write failing tests in `apps/launcher/internal/app/update_test.go`**

Cover:
- `TestBootAutoApplyWithAutoStartTrue`: `auto_apply: true`, `auto_start_services: true`, valid staged update on disk → applies BEFORE `StartAll` and leaves services running; sends success notification.
- `TestBootAutoApplyWithAutoStartFalse`: `auto_apply: true`, `auto_start_services: false`, valid staged update on disk → applies, verifies `/health`, then calls `StopAll` so services remain stopped.
- `TestBootAutoApplyDisabledSkipsStaged`: `auto_apply: false` → skips staged update, starts existing binary.
- `TestBootAutoApplyFailureRollsBackStartsServicesAndSkipsNextBoot`: failing staged update rolls back, writes `failed.json`, still starts rolled-back services (when `auto_start_services: true`), sends rollback notification, and a second `Boot` does NOT re-attempt the failed version.
- `TestBootAndSwitchDataDirRecoverMissingServerExeWithJournal` *(Review Focus #3)*: workspace has `HasExistingInstallation && HasPostgresBin && !HasServerExe` plus `.update-journal.json` (`swapping`) and `open-pos.exe.prev` → both `Boot` and `SwitchDataDir` enter `ModeControlPanel`, restore `open-pos.exe`, and do NOT route to `ModeWizard`.
- `TestBackgroundAutoApplyStagesWithoutStoppingRunningServer`: while Server is running, background check with `auto_apply: true` downloads & stages the release (`StagedReady == true`) and NEVER calls `StopServer` / `StopAll`.
- `TestDevServerVersionNeverAutoStagesOrAutoApplies` *(Review Focus #5)*: installed Server version `"dev"` → background check does not stage and boot does not auto-apply.
- `TestSwitchDataDirRefusedWhileUpdating`: returns error when `Applying || Staging`.
- `TestApplyUpdateWaitsForInFlightBackupAndPausesScheduler`: verifies `backupController` mutual exclusion (`runMu` + paused scheduler).

- [ ] **Step 2: Run tests to verify failure**

Run: `Push-Location apps\launcher; go test ./internal/app -run "TestBootAutoApply|TestBootAndSwitchDataDirRecover|TestBackgroundAutoApply|TestDevServerVersion|TestSwitchDataDirRefused|TestApplyUpdateWaits" -v; Pop-Location`
Expected: FAIL.

- [ ] **Step 3: Implement `update.go` and wire `state.go`, `backup.go`, `coordinator.go`**

- `state.go`: add `LauncherVersion string` to `HostHooks`.
- `backup.go`:
  - Split `start(ctx)` into `recoverInterrupted(ctx) (backup.RecoveryOutcome, error)` and `startAfterRecovery()` (cleanup partials, `refresh()`, start scheduler).
  - Add `pauseScheduler()` / `resumeScheduler()` (and `lockRun()` / `unlockRun()` around `runMu`) plus `createSafety(ctx, onProgress)` (`KindSafety, Prune: false, SecondaryDir: ""`), `restoreSafety(ctx, safetyPath, onProgress)` (`SkipSafetyBackup: true, Probe: b.schemaProbe(layout)`), and `queryLiveSchema(ctx)` (`SELECT COALESCE(max(version), '') || '|' || count(*) FROM schema_migrations`).
- `update.go`:
  - Implement `updateController` mirroring `backupController` with injectable `httpClient`, `clock`, `runner`, `manifest`, `initialDelay` (default `5 * time.Second`), `checkInterval` (default `6 * time.Hour`), `stageMu`, and `newEngine` hook for tests.
  - Background loop: waits `initialDelay`, checks if `cfg.Update.AutoCheck`, then ticks every `checkInterval`; network failures log at `Warn` and update `LastCheckError` quietly (no toast/notification); if `ServerUpdateAvailable && cfg.Update.AutoApply` and not blocked by `failed.json` and not already staged, stages in background under `stageMu`.
  - `ApplyOnlineUpdate` / `ApplyStagedUpdate`: acquires `c.ops`, waits for `c.backup.runMu`, pauses backup scheduler (`defer` resumes), sets `Applying = true`, runs `Engine.ApplyStaged`, refreshes installed version/schema & clears/updates status.
- `coordinator.go`:
  - Attach `c.updater = newUpdateController(c)` in `NewCoordinator`.
  - In `Boot` and `SwitchDataDir`: check `recoverable := !insp.HasServerExe && updater.HasRecoverableJournal(workspace.NewLayout(dir))`; treat `insp.HasServerExe || recoverable` as openable.
  - In `openExistingWorkspaceLocked`: run `c.updater.recoverInterrupted(ctx)` (which coordinates with `c.backup.recoverInterrupted(ctx)` per Spec §6.4), then `c.backup.startAfterRecovery()` and `c.updater.start()`.
  - In `Boot`: spawn the startup goroutine whenever `(c.cfg.Behavior.AutoStartServices || c.cfg.Update.AutoApply) && !c.closed`; inside it, if `autoApply`, call `c.updater.applyStagedAtBoot(autoCtx, autoStart)` before `svc.StartAll(autoCtx)` (per Spec §7.2).
  - In `SwitchDataDir`: reject with a clear Vietnamese error if `c.updater.isBusy()`; call `c.updater.stop()` before detaching supervisor.
  - In `Shutdown`: call `c.updater.stop()` cleanly (canceling check/stage, waiting for any active apply up to `ctx`).
  - Expose `LauncherVersion() string` (returns `strings.TrimSpace(c.hooks.LauncherVersion)`).

- [ ] **Step 4: Run tests to verify pass**

Run: `Push-Location apps\launcher; go test ./internal/app -v; Pop-Location`
Expected: PASS (all existing `coordinator_test.go`, `backup_test.go`, and new `update_test.go` green).

- [ ] **Step 5: Commit**

```powershell
git add apps/launcher/internal/app
git commit -m "feat(launcher): wire updateController, boot auto-apply, and crash recovery into Coordinator"
```

---

### Task 6: `main.go` & `tray.go` — Launcher Version Wiring, Mid-Update Quit Guard & Tray Status

**Files:**
- Modify: `apps/launcher/main.go:35-55,83-116,205-261`
- Modify: `apps/launcher/tray.go:29-38,83-175`
- Modify: `apps/launcher/main_test.go`

**Interfaces:**
- Consumes: `coord.UpdateStatus()`, `mygo.App.Version()`
- Produces:
  - `trayController.Sync(snap supervisor.SystemSnapshot, st app.BackupStatus, up app.UpdateStatus)`
  - `quitDeps.updating func() bool` & `quitDeps.warnUpdating func()`

- [ ] **Step 1: Write failing tests in `apps/launcher/main_test.go`**

Cover:
- `TestRunQuitRequestBlocksWhileUpdating`: `updating: func() bool { return true }` → calls `warnUpdating`, never calls `confirmQuit` or `doQuit`; also test transition to `updating == true` after `confirmQuit` returns `true` (mirrors existing `restoring` race check).
- `TestTrayTooltipWhileUpdating`: `trayTooltip(snap, backupSt, app.UpdateStatus{Applying: true})` returns `brand.Current().LauncherName + " — Đang cập nhật..."` (takes precedence over running/stopped).

- [ ] **Step 2: Run tests to verify failure**

Run: `Push-Location apps\launcher; go test . -run "TestRunQuitRequest|TestTrayTooltip" -v; Pop-Location`
Expected: FAIL.

- [ ] **Step 3: Update `main.go` and `tray.go`**

- `main.go`:
  - Add `LauncherVersion: mygo.App.Version()` to `app.HostHooks`.
  - Add `updating` and `warnUpdating` to `quitDeps` and `runQuitRequest` (dialog: Title/Message `"Đang cập nhật " + brand.Current().AppName`, Detail `"Vui lòng chờ quá trình cập nhật hoàn tất trước khi thoát Launcher."`).
  - Pass `coord.UpdateStatus()` to `tc.Sync(...)`.
- `tray.go`:
  - Extend `trayController` pending state & `Sync`/`applySync`/`trayTooltip` with `app.UpdateStatus`.
  - When `up.Applying`: tooltip `"<LauncherName> — Đang cập nhật..."`, disable `startItem`, `stopItem`, `backupItem`.

- [ ] **Step 4: Run tests to verify pass**

Run: `Push-Location apps\launcher; go test . -v; Pop-Location`
Expected: PASS.

- [ ] **Step 5: Commit**

```powershell
git add apps/launcher/main.go apps/launcher/tray.go apps/launcher/main_test.go
git commit -m "feat(launcher): wire Launcher version, mid-update quit guard, and tray status"
```

---

### Task 7: `internal/ui` — Sidebar Version/Badge, Overview Update Banner & Settings Update Card

**Files:**
- Modify: `apps/launcher/internal/ui/icons.go` (add `IconArrowUpCircle` / `IconRefresh` SVG if missing)
- Modify: `apps/launcher/internal/ui/shell.go:33-190,280-305`
- Modify: `apps/launcher/internal/ui/overview.go:65-230`
- Modify: `apps/launcher/internal/ui/settings.go:21-150,250-293`
- Create: `apps/launcher/internal/ui/update_test.go`

**Interfaces:**
- Consumes:
  - `coord.LauncherVersion()`, `coord.UpdateStatus()`, `coord.CheckForUpdates`, `coord.StageLocalUpdate`, `coord.ApplyOnlineUpdate`, `coord.ApplyStagedUpdate`
  - `updater.IsReleaseVersion`, `updater.NormalizeVersion`
  - `dialogs.PickFile`, `dialogs.ConfirmAction`
- Produces:
  - `formatLauncherVersion(v string) string` (`"Launcher v1.2.3"` for release semver, `"Launcher dev"` otherwise)
  - Updated `OverviewView` taking `updateSig *ui.Signal[app.UpdateStatus]`, `dialogs DialogHooks`, `goSettings func()`
  - Updated `SettingsView` taking `updateSig *ui.Signal[app.UpdateStatus]`

- [ ] **Step 1: Write failing UI tests in `apps/launcher/internal/ui/update_test.go`**

Using `ui.NewTester` and asserting `len(tt.Untracked()) == 0` in every test:
- `TestFormatLauncherVersion`: `"1.2.0"` → `"Launcher v1.2.0"`, `"v1.2.0"` → `"Launcher v1.2.0"`, `""` / `"0.0.1"` / `"dev"` → `"Launcher dev"`.
- `TestShellShowsRealLauncherVersionAndSettingsBadge`: mounts `AppView` with `LauncherVersion: "1.2.0"`, verifies `"Launcher v1.2.0"` renders and `len(tt.Untracked()) == 0`.
- `TestOverviewUpdateBannerStates`: renders `OverviewView` with `updateSig` in (a) idle/no update, (b) `ServerUpdateAvailable: true` (shows `"Có bản cập nhật"`, `"Cập nhật ngay"`, `"Xem chi tiết"`), (c) `StagedReady: true` (shows `"Đã tải sẵn"`), (d) `Applying: true` (shows progress message and disables Start/Stop), (e) `LauncherUpdateAvailable: true` (shows `"Mở trang tải"`). Assert `len(tt.Untracked()) == 0` for every state.
- `TestSettingsUpdateCardAndSwitches`: renders `SettingsView` with `updateSig`, verifies `"Cập nhật Open POS"`, `"Kiểm tra ngay"`, `"Cài từ tệp (.zip / .exe)..."`, enabled `auto_check` and `auto_apply` switches (no longer labeled `"Chặng L3"`), while `"Chạy ở chế độ Windows Service"` remains disabled with `"Chặng L3"`. Assert `len(tt.Untracked()) == 0`.

- [ ] **Step 2: Run tests to verify failure**

Run: `Push-Location apps\launcher; go test ./internal/ui -run "TestFormatLauncherVersion|TestShellShowsRealLauncherVersion|TestOverviewUpdateBanner|TestSettingsUpdateCard" -v; Pop-Location`
Expected: FAIL.

- [ ] **Step 3: Implement UI updates across `icons.go`, `shell.go`, `overview.go`, `settings.go`**

- Follow MyGo v1.0 retained-mode rules strictly (never read signals outside bindings, push async goroutine results to UI via `c.Post(...)`, guard with `alive` + `ui.OnCleanup`).
- `shell.go`:
  - Add `updateSig := ui.NewSignal(coord.UpdateStatus())`, update inside `coord.Subscribe` callback.
  - Replace `"Launcher v1.0"` with `formatLauncherVersion(coord.LauncherVersion())`.
  - Disable nav items while `statusSig.Get().Restoring || updateSig.Get().Applying` (and redirect to `"settings"` or keep visible while applying — let `"overview"` and `"settings"` both show live apply progress, disabling nav switching during apply just like restore).
  - Add compact accent badge dot on `"settings"` nav item when `hasUpdateBadge(updateSig.Get())` (`ServerUpdateAvailable || StagedReady || LauncherUpdateAvailable`).
  - Pass `updateSig`, `dialogs`, and `func() { activeNav.Set("settings") }` into `OverviewView`, and `updateSig` into `SettingsView`.
- `overview.go`:
  - Add compact update banner at top of scroll content per Spec §8.2 (Server available / staged / applying progress bar + confirmation dialog before applying while running + subtle Launcher update notice row with `OpenExternal(ReleaseURL)`).
  - Disable Start/Stop/Restart actions while `updateSig.Get().Applying`.
- `settings.go`:
  - Wire `autoCheck := ui.NewSignal(cur.Update.AutoCheck)` and `autoApply := ui.NewSignal(cur.Update.AutoApply)` into `settingsWatchKey` & `saveBehavior` so toggles persist immediately via `ApplySettings(..., false)`.
  - Add the **"Cập nhật Open POS"** card above **"Vận hành nâng cao"** per Spec §8.3 (installed server version + schema, Launcher version, last check time, status/release-notes box, `[Kiểm tra ngay]`, `[Cài từ tệp (.zip / .exe)...]` -> `StageLocalUpdate` -> confirm -> `ApplyStagedUpdate`, `[Cập nhật ngay]` -> confirm if running -> `ApplyOnlineUpdate`, and the two instant-save switches).
  - Remove the old disabled `l3AutoUpdate` row from **"Vận hành nâng cao"**, keeping only the disabled `l3WinService` preview row for L3b.

- [ ] **Step 4: Run full launcher verification suite**

Run:
```powershell
Push-Location apps\launcher
go tool mygo vet
go test ./...
go build -o build/open-pos-launcher.exe .
go build -tags e2e -o build/open-pos-launcher-e2e.exe .
Pop-Location
```
Expected: `mygo vet` exits 0 with zero warnings, ALL packages pass `go test ./...` (including `len(tt.Untracked()) == 0`), and both release & E2E binaries build cleanly.

- [ ] **Step 5: Commit**

```powershell
git add apps/launcher/internal/ui
git commit -m "feat(launcher): add Overview update banner, Settings update card, and real Launcher version"
```

---

## Self-Review Checklist (Completed)

- **Spec coverage:** Every section (§1–§9) maps cleanly to Tasks 1–7: config v3 & `SkipSafetyBackup` (Task 1), incremental release parsing & ETag/304 & dev handling (Task 2), online/offline staging & preflight & anti-loop marker (Task 3), journaled apply & smart rollback & crash recovery with L2 coordination (Task 4), `updateController` & boot auto-apply (`AutoStartServices` true/false) & concurrency guards (Task 5), `main.go` quit guard & `tray.go` status (Task 6), Sidebar version/badge + Overview banner + Settings update card (Task 7).
- **Type consistency:** `BackupControl` (`CreateSafety`, `RestoreSafety`, `RecoverInterrupted`), `ServiceControl`, `SchemaQuerier`, `UpdateStatus`, `StagedUpdate`, `ApplyResult`, `HasRecoverableJournal` match across Tasks 1–7.
- **Review Focus:** All 5 edge cases are pinned by named tests in Tasks 2, 4, and 5.
