# Launcher Background Service and Manager PIN Reset Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Reset a Manager's PIN from the launcher, and keep the tunnel, backups and updates running before anyone signs in to Windows.

**Architecture:** One-shot flags in `open-pos.exe` reset the PIN. A third Windows service (the agent) runs the launcher's existing `Coordinator` without a window and owns all background work. The launcher and the agent share OS file locks, `launcher.json` (written by the launcher) and `status.json` (written by the agent).

**Tech Stack:** Go 1.27, `golang.org/x/sys/windows`, MyGo native UI, PostgreSQL 18, sqlc, React.

**Spec:** `docs/superpowers/specs/2026-12-26-launcher-background-service-design.md`

## Global Constraints

- No new Go or npm dependencies.
- A PIN or tunnel token never reaches a command line, environment variable, log, status file or backup.
- Automatic installation: only from 03:00 up to but not including 05:00 local time, only with no `OPEN` row in `sales_shifts`. An unreadable Shift state means no installation.
- Agent service name `<Slug>-Agent`; account `NT SERVICE\<Slug>-Agent`; no service dependencies.
- Settings check every 1 s; status written at most once a second and at least every 5 s; stale after 20 s; "off" confirmation times out after 10 s.
- User-facing text is Vietnamese. Code, comments and docs are English.
- Commits carry no `Co-Authored-By` line. One commit per task, one PR at the end, stacked on `feat/launcher-cloudflare-tunnel`.
- Stage by path. Never stage `go.work.sum`, `skills-lock.json`, `.stitch/`, `.superpowers/run/` or `assets/`.
- The repository is public: no real domains, tokens or personal paths.

## Review Focus

1. The launcher crashes during a restore: the agent recovers it once the lock is free, and never while the restore is alive (Task 3, Task 4).
2. A Shift opens during the safety backup: the server is not stopped, and the version is not marked as failed (Task 5).
3. `launcher.json` is half-written or invalid: the agent keeps the last good settings, and staff access does not open (Task 4).
4. The administrator prompt is cancelled, or the third service fails to install: the launcher returns to its previous mode with working background jobs (Task 6, Task 7).
5. An installation that already uses Service mode has no agent: background work stays in the launcher until the user updates the service program (Task 7).

---

### Task 1: Server commands to list Managers and reset a PIN

**Files:**
- Create: `apps/server/internal/staff/launcher_reset.go`, `apps/server/internal/staff/launcher_reset_integration_test.go`, `apps/server/cmd/api/managercli.go`, `apps/server/cmd/api/managercli_test.go`
- Modify: `apps/server/cmd/api/main.go` (`handleCLIFlags`), `apps/server/internal/platform/database/db.go`, `apps/server/sql/queries/auth.sql` and generated sqlc, `apps/web/src/features/history/components/audit-row.tsx` and its test

**Interfaces:**
- Produces: `database.Connect(ctx, url string) (*sql.DB, error)`, which opens and pings without migrations; `Open` calls it.
- Produces: `staff.ListManagers(ctx, db *sql.DB) ([]ManagerRef, error)`; `ManagerRef{ID uuid.UUID "id"; DisplayName string "display_name"; LoginCode string "login_code"}`.
- Produces: `staff.ResetManagerPIN(ctx, db *sql.DB, staffID uuid.UUID, pin string) error`, `staff.ErrNotEnabledManager`.
- Produces: `open-pos.exe --list-managers` and `--reset-manager-pin` (JSON `{"staff_id","pin"}` on stdin). Exit 0 on success, 1 on failure.

- [ ] **Step 1: Write failing integration tests** (`//go:build integration`, using the package's existing database helper):
  - `TestResetManagerPIN`: afterwards `auth.VerifyPin(hash, "482915")` is true and the old PIN is false; every session of the target has `revoked_at` set; another person's session does not; exactly one `STAFF_PIN_RESET` event exists with NULL `actor_id`, NULL `session_id` and details `{"staff_identity_id": <id>, "source": "launcher"}`; the details do not contain `482915`.
  - `TestResetManagerPINRejects`: a Cashier, a disabled Manager and an unknown id return `ErrNotEnabledManager`; PIN `12a4` returns an error; in every case the hash and event count are unchanged.
  - `TestListManagers`: returns enabled Managers only, ordered by display name.
- [ ] **Step 2: Write failing unit tests** for the command:
  - `TestResetManagerPINRejectsBadInput`: broken JSON, unknown fields and an input over 4 KiB exit 1 before a database is opened; stderr does not contain the PIN.
  - `TestListManagersPrintsEmptyArray`: no Managers prints `[]`, not `null`.
- [ ] **Step 3: Run** `go test ./cmd/api ./internal/staff` in `apps/server`. Expected: compile failure for the missing names.
- [ ] **Step 4: Implement.** Lock the staff row `FOR UPDATE`, reuse `UpdateStaffPin`, `RevokeAllStaffSessions` and `InsertAuditEvent` in one transaction. Regenerate sqlc with the repository's script.
- [ ] **Step 5: History page.** Failing test first: an event with `actor: null` and `details.source === "launcher"` shows "Launcher trên máy chủ"; other events without an actor still show "Không rõ". Then implement.
- [ ] **Step 6: Run** server unit and integration tests and the web tests for `features/history`. Expected: PASS.
- [ ] **Step 7: Commit** `feat(server): reset a Manager PIN from the host`

### Task 2: PIN reset in the launcher

**Files:**
- Create: `apps/launcher/internal/app/managerpin.go`, `managerpin_test.go`, `apps/launcher/internal/ui/managerpin.go`, `managerpin_test.go`
- Modify: `apps/launcher/internal/ui/settings.go`

**Interfaces:**
- Consumes: the two commands from Task 1.
- Produces: `app.Manager{ID, DisplayName, LoginCode string}` with the same JSON names; `(*Coordinator).ListManagers(ctx) ([]Manager, error)`; `(*Coordinator).ResetManagerPIN(ctx, id, pin string) error`; `app.ErrServerTooOld`.

- [ ] **Step 1: Write failing tests** with a fake process runner that records arguments, environment and stdin:
  - `TestResetManagerPINSendsPINOnlyOnStdin`: arguments are exactly `--reset-manager-pin`; the PIN appears only in stdin.
  - `TestManagerCommandsOldServer`: exit code 2 maps to `ErrServerTooOld`.
  - `TestResetManagerPINStartsPostgres`: a stopped PostgreSQL is started before the command.
  - `TestResetManagerPINErrorHidesPIN`: stderr that echoes the PIN does not reach the returned error.
  - UI: mismatched PINs and `123` keep the confirm button from calling the coordinator; an empty list shows "Chưa có Quản lý nào đang hoạt động"; success clears both PIN fields and closes the dialog.
- [ ] **Step 2: Run** `go test ./internal/app ./internal/ui -run 'Manager'`. Expected: compile failure.
- [ ] **Step 3: Implement.** Run `ServerExe` with working directory `ServerDir` and a 30 s limit. The dialog states: "Người này sẽ bị đăng xuất trên mọi thiết bị."
- [ ] **Step 4: Run** the same tests. Expected: PASS.
- [ ] **Step 5: Commit** `feat(launcher): reset a Manager PIN`

### Task 3: Locks shared between processes

**Files:**
- Create: `apps/launcher/internal/filelock/filelock.go`, `filelock_windows.go`, `filelock_other.go`, `filelock_test.go`
- Modify: `apps/launcher/internal/workspace/workspace.go`, `internal/app/backup.go`, `internal/app/update.go`, `internal/app/uninstall.go` and their tests

**Interfaces:**
- Produces: `filelock.TryLock(path string) (*Lock, error)`, `filelock.ErrHeld`, `(*Lock).Unlock() error`.
- Produces: `Layout.AgentDir` (`runtime\agent`), `Layout.JobsLock`, `Layout.StageLock`, `Layout.OwnerLock`, `Layout.AgentStatusFile`, `Layout.AgentLog` (`logs\agent.log`).

- [ ] **Step 1: Write failing tests:**
  - `TestLockExcludesOtherProcess`: a child copy of the test binary holds the lock; `TryLock` returns `ErrHeld`; after the child is killed, `TryLock` succeeds within 5 s.
  - `TestBackupBusyInOtherProcess`: with `JobsLock` held, `BackupNow`, `RestoreBackup`, `DeleteBackup` and applying an update return a busy error, record no failure, and leave the server running.
  - `TestStageBusyInOtherProcess`: with `StageLock` held, staging returns a busy error.
  - `TestRecoverySkipsLiveJob`: a journal exists and `JobsLock` is held, so nothing is recovered; after release it is.
- [ ] **Step 2: Run** `go test ./internal/filelock ./internal/app`. Expected: compile failure.
- [ ] **Step 3: Implement** with `LockFileEx` (`LOCKFILE_EXCLUSIVE_LOCK|LOCKFILE_FAIL_IMMEDIATELY`). Take `JobsLock` once at the outermost level, next to `runMu`, so the safety backup inside an update does not lock again. Lock files are never deleted.
- [ ] **Step 4: Run** `go test ./...` in `apps/launcher`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(launcher): share job locks between processes`

### Task 4: Background ownership, settings reload and status

**Files:**
- Create: `apps/launcher/internal/agentstatus/status.go`, `status_test.go`, `apps/launcher/internal/app/background.go`, `background_test.go`, `internal/app/agent.go`, `agent_test.go`
- Modify: `internal/app/coordinator.go`, `servicemode.go`, `tunnel.go`, `backup.go`, `update.go`, `wizard.go`, `uninstall.go`, `internal/config/config.go`

**Interfaces:**
- Consumes: Task 3 locks and paths.
- Produces: `config.ServiceModeConfig.AgentServiceName string` (`json:"agent_service_name,omitempty"`).
- Produces: `agentstatus.File{WrittenAt time.Time; Version, Fingerprint string; Tunnel app-neutral tunnel state; Backup, Update sections; Notices []Notice}`, `agentstatus.Notice{ID, Title, Body string; At time.Time}` (newest 20), `agentstatus.Read(path) (File, error)`, `agentstatus.Fingerprint(configFile, tokenFile string) (string, error)`: SHA-256 over both files' bytes, with lengths.
- Produces: `app.NewAgent(dataDir, version string) *Agent` with `Start(ctx) (<-chan error, error)` and `Stop(ctx) error`.
- Produces: `(*Coordinator).startBackground(ctx)` and `stopBackground(ctx) error`, the only callers of the backup, updater and tunnel `start` and `stop`; `(*Coordinator).BackgroundStatus() BackgroundStatus{Mode BackgroundMode; Stale bool; Message string}` with modes `local`, `agent`, `agent_stopped`.

- [ ] **Step 1: Write failing ownership tests:**
  - `TestLauncherLeavesBackgroundToAgent`: Service mode with `AgentServiceName` set starts no scheduler, update loop or tunnel in the launcher, even when the agent is stopped.
  - `TestLauncherOwnsBackgroundWithoutAgent`: with an empty `AgentServiceName` all three start as today.
  - `TestOnlyOneOwner`: with `OwnerLock` held elsewhere, background work does not start and a message is shown; it starts within one retry after release.
- [ ] **Step 2: Write failing agent tests:**
  - `TestAgentReloadsSettings`: changing the tunnel or backup settings in `launcher.json` takes effect within 3 s; a changed token file restarts the tunnel.
  - `TestAgentKeepsLastGoodSettings`: broken JSON and an invalid port change nothing; the reported fingerprint stays the old one.
  - `TestAgentRecoversAbandonedJob`: a leftover restore journal is recovered on the tick after `JobsLock` is released.
  - `TestStatusHasNoSecrets`: the file contains neither the token nor the database password, also when an error message contains them.
  - `TestAgentNeverWritesConfig`: `launcher.json` bytes are unchanged after start, reload and stop.
- [ ] **Step 3: Write failing launcher view tests:**
  - `TestTunnelOffNeedsConfirmation`: turning Internet access or staff access off returns success only after the status shows the matching fingerprint; after the time limit it returns `ErrAgentUnconfirmed`, with the setting still saved as off.
  - `TestStaleStatus`: a status older than 20 s gives `Stale`, and the tunnel is not shown as connected.
  - `TestNoticesShownOnce`: a notice is passed to `Notify` once across launcher restarts, using a stored preference.
- [ ] **Step 4: Run** `go test ./internal/agentstatus ./internal/app`. Expected: compile failure.
- [ ] **Step 5: Implement.** The agent wraps a `Coordinator` whose `Notify` hook appends a notice and whose log goes to `AgentLog`. It must not start or stop the POS services on boot. When the agent owns the work, `TunnelStatus`, `BackupStatus` and `UpdateStatus` read the status file, but a job running in the launcher itself takes precedence.
- [ ] **Step 6: Run** `go test ./...`. Expected: PASS.
- [ ] **Step 7: Commit** `feat(launcher): let a background agent own tunnel, backups and updates`

### Task 5: Automatic installation at night

**Files:**
- Create: `apps/launcher/internal/app/autoinstall.go`, `autoinstall_test.go`
- Modify: `internal/updater/engine.go`, `errors.go`, `engine_test.go`, `internal/app/update.go`, `internal/app/agent.go`

**Interfaces:**
- Produces: `updater.Deps.BeforeStop func(context.Context) error` (nil allowed) and `updater.ErrDeferred`.
- Produces: `shouldAutoInstall(in autoInstallInput) (ok bool, reason string)`; `autoInstallInput{Now time.Time; Enabled, StagedNewer, PreviouslyFailed, ServerHealthy, ShiftKnown, ShiftOpen bool}`.
- Produces: `UpdateStatus.WaitingForShift bool`.

- [ ] **Step 1: Write failing tests:**
  - `TestShouldAutoInstall` (table): 02:59 no, 03:00 yes, 04:59 yes, 05:00 no; each other input alone turns yes into no, including `ShiftKnown: false`.
  - `TestApplyDeferredWhenShiftOpens`: `BeforeStop` fails after the safety backup; `StopServer` is never called, the journal is gone, there is no failed marker, the staged files remain, and the error is `ErrDeferred`.
  - `TestAgentInstallsAtNight`: a fake clock at 03:10 installs once; the launcher role never does.
- [ ] **Step 2: Run** `go test ./internal/updater ./internal/app -run 'Install|Deferred'`. Expected: compile failure.
- [ ] **Step 3: Implement.** Query `SELECT EXISTS (SELECT 1 FROM sales_shifts WHERE state = 'OPEN')` through the existing database tool runner. The agent evaluates this on its one-minute tick.
- [ ] **Step 4: Run** the same tests, then `go test ./...`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(launcher): install updates at night when no Shift is open`

### Task 6: Install the agent service with its own account

**Files:**
- Modify: `apps/launcher/internal/winservice/names.go`, `ctl.go`, `scm.go`, `scm_windows.go`, `acl_windows.go`, `acl_other.go`, `host.go`, `host_windows.go`, `host_other.go` and their tests; `apps/launcher/main.go`

**Interfaces:**
- Consumes: `app.NewAgent` from Task 4.
- Produces: `RoleAgent = "agent"`; `ServiceNames.AgentName`, `AgentDisplay`, `AgentDescription`; `ResolveNames(appName, storedPG, storedServer, storedAgent string)`; `AgentAccount(name string) string`, which returns `NT SERVICE\` + name.
- Produces: `CtlRequest.AgentService`, `CtlResult.AgentService`, flag `--agent-service`.
- Produces: `ServiceConfigSpec.ControlAccounts []string`, accounts that may query, start and stop the service.
- Produces: `RunHostCLI(args []string, newAgent func(dataDir string) ManagedProcess) (bool, int)`.
- Produces: `GrantAgentACLs(layout workspace.Layout, agentAccount, secondaryBackupDir string) error`.

- [ ] **Step 1: Write failing tests** with the existing fake service manager:
  - `TestInstallThreeServices`: the agent has its own account, automatic start, no dependencies, and arguments `--service-host --role=agent --data-dir <root>`; the other two stay on `NetworkService` and list the agent account in `ControlAccounts`.
  - `TestInstallRollsBackAll`: a failure creating the agent, creating the server, or granting permissions removes every service created in this run.
  - `TestUninstallOrder`: agent, then server, then PostgreSQL; a missing agent is not an error.
  - `TestSyncShimInstallsMissingAgent`: an installation without the agent gains it; the agent is stopped before the program file is replaced.
- [ ] **Step 2: Write failing Windows permission tests** on a temporary folder. Use a well-known SID in place of the agent's, because the real account exists only after installation. Build the folder with inherited "Authenticated Users: change", then assert the effective access in the spec's table for each folder, including: the POS server account cannot write to `runtime\server`, and cannot read a token file that existed before.
- [ ] **Step 3: Run** `go test ./internal/winservice`. Expected: compile failure.
- [ ] **Step 4: Implement.** Create all services first and set permissions second, since the account name resolves only once its service exists. Use protected access lists (`PROTECTED_DACL_SECURITY_INFORMATION`). Protect `runtime` itself too, with the agent and local users allowed to change it, because the update journal lives there.
- [ ] **Step 5: Run** `go test ./...` and `go tool mygo vet ./...`. Expected: PASS.
- [ ] **Step 6: Commit** `feat(launcher): install the background agent as a Windows service`

### Task 7: Switching modes, token encryption and uninstall

**Files:**
- Modify: `apps/launcher/internal/tunnel/secret.go`, `secret_windows.go`, `secret_other.go`, `secret_windows_test.go`; `internal/app/servicemode.go`, `tunnel.go`, `uninstall.go`, `backup.go` and their tests

**Interfaces:**
- Consumes: Task 4 `startBackground`/`stopBackground`, Task 6 service control.
- Produces: `tunnel.SaveToken(path, token string, scope tunnel.Scope) error` with `ScopeUser` and `ScopeMachine`; `LoadToken` is unchanged.
- Produces: `ServiceModeStatus.AgentServiceName string`, `ServiceModeStatus.AgentMissing bool`; `(*Coordinator).StartAgent(ctx) error`, `StopAgent(ctx) error`.

- [ ] **Step 1: Write failing tests:**
  - `TestEnableServiceModeHandsOver`, in this order: launcher background stops, services install, token is converted, settings are saved with `AgentServiceName`, PostgreSQL and server start, agent starts. `OwnerLock` is free before the agent starts.
  - `TestEnableCancelledRestoresBackground`: on `ErrElevationCancelled` the launcher owns the tunnel, backups and updates again, and the token is still user-encrypted.
  - `TestEnableWithUnreadableToken`: Service mode is enabled and the tunnel reports "Hãy nhập lại token Cloudflare trên máy này."
  - `TestDisableServiceModeTakesBack`: the agent is removed first, the token becomes user-encrypted, and the launcher starts background work.
  - `TestSyncAddsAgent`: an existing installation reports `AgentMissing`; after syncing, the agent owns the work. If syncing fails, the launcher keeps it.
  - `TestUninstallStopsAgentFirst`: a cancelled prompt leaves the agent running.
  - `TestTokenScopes` (Windows): both scopes round-trip through `LoadToken`.
- [ ] **Step 2: Run** `go test ./internal/app ./internal/tunnel`. Expected: FAIL.
- [ ] **Step 3: Implement.** When the second backup folder changes in Service mode, try to grant the agent access and return a warning on failure; saving still succeeds.
- [ ] **Step 4: Run** `go test ./...`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(launcher): hand background work to the agent in Service mode`

### Task 8: Launcher screens

**Files:**
- Modify: `apps/launcher/internal/ui/settings.go`, `lan_tunnel.go`, `backup.go`, `overview.go`, `shell.go` and their tests

**Interfaces:**
- Consumes: `BackgroundStatus`, `UpdateStatus.WaitingForShift`, `AgentMissing`, `StartAgent`, `StopAgent`, `ErrAgentUnconfirmed`.

- [ ] **Step 1: Write failing UI tests:**
  - Stopped agent: "Dịch vụ nền đang dừng" and a "Khởi động" button that calls `StartAgent`.
  - Stale status: "Dịch vụ nền không phản hồi".
  - Unconfirmed "off": "Chưa xác nhận được đã tắt truy cập từ Internet" and a "Dừng dịch vụ nền" button.
  - Waiting update: "Bản 1.4.0 đã sẵn sàng, đang chờ đóng ca."
  - Missing agent: the Service mode section offers "Cập nhật dịch vụ".
  - The automatic installation switch says "Tự cài lúc 3–5 giờ sáng khi không có ca đang mở" in Service mode and keeps today's text otherwise.
- [ ] **Step 2: Run** `go test ./internal/ui`. Expected: FAIL.
- [ ] **Step 3: Implement**, then run `go test ./...`, `go tool mygo vet ./...` and `go build ./...`. Expected: PASS.
- [ ] **Step 4: Commit** `feat(launcher): show the background service`

### Task 9: Documentation

**Files:**
- Modify: `spec/decisions.md`, `docs/operations/deployment.md`

- [ ] **Step 1:** Add ADR-084 (background agent: ownership, locks, account, machine-encrypted token, installation window) and ADR-085 (PIN reset by host command, not HTTP). Re-check the numbers against `origin/master` first. Update the ADR-083 consequence that says Internet access needs the launcher open.
- [ ] **Step 2:** Update the deployment guide: what runs before sign-in, how to add the agent to an existing installation, resetting a PIN, network-drive limits, and the manual reboot checklist from spec section 8.
- [ ] **Step 3:** Check that no real domain, token or personal path is present. Commit `docs: document the background service and PIN reset`

## Final checks

Run these before the review, in parallel where they do not depend on each other:

- `apps/launcher`: `go build ./...`, `go test ./...`, `go tool mygo vet ./...`. Expected: no failures.
- `apps/server`: `go vet ./...`, `go vet -tags=integration ./...`, `go test ./...`, integration tests for `internal/staff`. Expected: no failures.
- `apps/web`: tests, type check and lint. Expected: no failures.
- Real processes, no administrator rights: run the agent directly against a temporary data folder with a temporary tunnel. Check that a guest page loads, turning access off gives 404 or no route, and killing the agent leaves no `cloudflared.exe`.
- Not covered without administrator rights and a reboot: the service account's real permissions and starting before sign-in. Report this plainly.
