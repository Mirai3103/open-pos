# Open POS Windows Launcher — In-App Uninstall Design

**Date:** 2026-12-16  
**Scope:** In-app uninstall flow for `apps/launcher` (Windows Portable `.exe`), accessible from Settings (`Cài đặt`), with an opt-in **"Xóa toàn bộ dữ liệu"** checkbox (default unchecked), typed confirmation (`XOA`) for destructive data deletion, host cleanup (services, auto-start, Firewall rule, preferences), and automatic post-exit self-deletion of `open-pos-launcher.exe`.

---

## 1. Goals & Non-Goals

### Goals
- Provide a safe, reliable **Gỡ cài đặt** workflow directly inside the Launcher's **Cài đặt** screen for Portable Windows distributions.
- Default to **keeping store data** (`DeleteAllData = false`): stop services, remove runtime binaries and logs (~250 MB) while preserving `data/` (`pgdata`, `media`), `backups/`, `launcher.json`, and `runtime/server/.env` so a future reinstall pointing at `<DataDir>` resumes seamlessly without losing the PostgreSQL password or store records.
- Support **full data deletion** (`DeleteAllData = true`) via an explicit checkbox guarded by typed confirmation (`XOA` / `XÓA`) and a native confirmation dialog showing the exact `<DataDir>` path.
- Never blindly `os.RemoveAll(<DataDir>)`: remove only Launcher-managed paths on an explicit allowlist, and remove `<DataDir>` itself only if empty (`os.Remove`) so unrelated personal files sharing a folder are never destroyed.
- Clean up host state: disable Windows login auto-start, remove the Launcher's Windows Firewall rule if present, clear MyGo preferences (`data_dir`, window state), exit without triggering pre-stop backup or quit confirmation, and schedule self-deletion of `open-pos-launcher.exe` after process exit.
- Handle portable sibling installations where `open-pos-launcher.exe` lives directly inside `<DataDir>`.

### Non-Goals
- No Windows MSI/NSIS installer or *Apps & Features* registry integration (deferred to a future installer packaging phase).
- No Windows Service (SCM) unregistration yet (L3b will extend the uninstall hook once Windows Service Mode exists).

---

## 2. Package & Responsibility Boundaries

```text
apps/launcher/
├── main.go                           # Wire DeletePref/PrefKeys/OnUninstallComplete; bypass quit dialog & PreStopBackup on uninstall; schedule self-delete
├── internal/
│   ├── sysnet/
│   │   ├── firewall_windows.go       # Add RemoveFirewallRuleElevated(port int) error
│   │   └── firewall_other.go         # Non-Windows stub
│   ├── uninstall/                    # NEW focused package
│   │   ├── plan.go                   # Options, Result, ValidateWorkspaceRoot, CleanWorkspace (keep-data vs delete-all), retry helper for Windows handle release
│   │   ├── selfdelete.go             # IsDevExecutable, ResolveEmptyDirTarget, ScheduleSelfDelete (platform dispatch)
│   │   ├── selfdelete_windows.go     # Detached hidden PowerShell post-exit deletion using env vars + -LiteralPath (Unicode & injection safe)
│   │   ├── selfdelete_other.go       # Non-Windows no-op / stub
│   │   └── uninstall_test.go         # Comprehensive unit tests
│   ├── app/
│   │   ├── state.go                  # Extend HostHooks with DeletePref, PrefKeys, OnUninstallComplete
│   │   ├── uninstall.go              # Coordinator.Uninstall(ctx, opts) orchestration & pre-flight guards
│   │   └── uninstall_test.go         # Coordinator uninstall tests (lock release, busy guards, partial-failure retry)
│   └── ui/
│       ├── shell.go                  # Pass backupSig into SettingsView so Uninstall button reacts to active backup/restore
│       ├── settings.go               # settingsUninstallCard (Danger Zone) at bottom of SettingsView
│       └── uninstall_test.go         # ui.NewTester view tests
```

---

## 3. Detailed Behavior & Data Flow

### 3.1 Workspace Cleanup Policy (`internal/uninstall`)

`ValidateWorkspaceRoot(layout workspace.Layout) error` runs before any file deletion:
- Rejects empty `layout.Root`.
- Rejects filesystem roots (`C:\`, `\`, `/`) and protected OS directories (`C:\Windows`, `C:\Program Files`, `C:\Program Files (x86)`, user profile root).
- Requires either `launcher.json` or `data/pgdata/PG_VERSION` or `runtime/` to exist inside `layout.Root` (or accepts an already-partially-cleaned retry where the workspace was previously validated in-session).

`CleanWorkspace(layout workspace.Layout, opts Options) (CleanReport, error)` deletes **only allowlisted managed entries**, using a short retry loop (up to 2 s, 100 ms interval) on Windows to accommodate brief handle release by `TailFile` or antivirus scanners:

| Mode | Deleted Entries | Preserved Entries |
| --- | --- | --- |
| **Keep Data** (`DeleteAllData: false`) | `runtime/postgres/`, `runtime/server/open-pos.exe`, `runtime/server/open-pos.exe.prev`, `runtime/.tmp/`, `runtime/.update-journal.json`, `logs/` | `data/` (`pgdata/`, `media/`), `backups/`, `launcher.json`, `runtime/server/.env`, any unrelated user files |
| **Delete All Data** (`DeleteAllData: true`) | `runtime/`, `data/`, `backups/`, `logs/`, `launcher.json`, then `os.Remove(layout.Root)` (succeeds only if `<DataDir>` is now empty) | Any unrelated non-Launcher user files (and `<DataDir>` itself if non-empty because of them or because of portable-sibling `.exe`) |

**Why `runtime/server/.env` is preserved in Keep Data mode:** `resolveWizardSetup` ([wizard.go](file:///E:/Code/pos-cafe/apps/launcher/internal/app/wizard.go#L52-L63)) reads the generated PostgreSQL cluster password from `runtime/server/.env` when reopening an existing `pgdata/`. Keeping `.env` alongside `launcher.json`, `data/`, and `backups/` guarantees a future reinstall pointing at `<DataDir>` immediately re-provisions binaries and boots the existing database without credential loss.

### 3.2 Coordinator Orchestration (`Coordinator.Uninstall`)

`Coordinator.Uninstall(ctx context.Context, opts uninstall.Options) (uninstall.Result, error)`:

1. **Acquire `ops` semaphore** (`c.acquireOps(ctx)`), ensuring strict mutual exclusion with Backup, Restore, Update, ApplySettings, SwitchDataDir, and Shutdown.
2. **Pre-flight guards:**
   - Reject if `c.closed`.
   - Reject if `c.layout.Root == ""` (`chưa có thư mục dữ liệu để gỡ cài đặt`).
   - Reject if `BackupStatus().Running` or `BackupStatus().Restoring` (`đang sao lưu hoặc khôi phục dữ liệu, vui lòng chờ hoàn tất`).
   - Reject if `UpdateStatus().Applying` or `UpdateStatus().Staging` (`đang cập nhật máy chủ, vui lòng chờ hoàn tất`).
   - Validate `layout` via `uninstall.ValidateWorkspaceRoot(layout)`.
3. **Stop background tasks & services (no `PreStopBackup`):**
   - Cancel `autoStartCancel` and wait for `autoStartDone`.
   - Stop `c.updater.stop(ctx)` and `c.backup.stopContext(ctx)`.
   - If `svc != nil`: call `svc.StopAll(ctx)`. If stopping services fails, **abort immediately** without closing handles or deleting files, and return the error so the user can retry.
   - Detach and close `svc` (`unsub()`, `svc.Close()`) so `server.log` `RotatingFileWriter` and `TailFile` on `postgres.log` release all Windows file handles.
   - Close `launcher.log` via `closeWorkspaceLog(layout.LauncherLog)` so `logs/` can be removed on Windows without `sharing violation`.
4. **Clean `<DataDir>`:**
   - Run `uninstall.CleanWorkspace(layout, opts)`.
   - If deletion fails (e.g., user has a file open in `backups/` or `logs/`): return a clear Vietnamese error. Do **not** clear preferences, do **not** mark `c.closed = true`, and do **not** quit — the user can close the conflicting window and press **Gỡ cài đặt** again (idempotent retry works cleanly even when `c.svc == nil`).
5. **Clean host state (non-fatal warnings collected in `Result.Warnings`):**
   - Disable auto-start: `c.hooks.SetOpenAtLogin(false)`.
   - Firewall rule: check `checkFirewallRule(ctx, cfg.Server.Port)` first; **only if the rule exists**, invoke `removeFirewallRule(cfg.Server.Port)` (single UAC prompt via `netsh advfirewall firewall delete rule name="Open POS Server (<port>)"`). If the user cancels UAC or removal fails, record a warning and proceed.
   - Clear preferences: delete `workspace.PrefKeyDataDir` and all Launcher preference keys returned by `c.hooks.PrefKeys()` via `c.hooks.DeletePref(k)`.
6. **Finalize:**
   - Mark `c.closed = true` (so `Coordinator.Shutdown` during `mygo.App.Quit()` becomes a safe no-op and never re-opens `launcher.log`).
   - Return `uninstall.Result{DataDir: layout.Root, DeletedAllData: opts.DeleteAllData, Warnings: warnings}` and invoke `c.hooks.OnUninstallComplete(res)` if set.

### 3.3 Post-Exit Self-Deletion (`internal/uninstall` + `main.go`)

- In `main.go`:
  - Wire `DeletePref: preferences.Delete`, `PrefKeys: preferences.Keys`.
  - Wire `OnUninstallComplete`:
    1. Set `explicitQuit.Store(true)` and `quitting.Store(true)` so `OnBeforeQuit` skips the confirmation dialog and skips `PreStopBackup`.
    2. Stop system tray (`tc.Stop()`).
    3. Compute `exePath` via `os.Executable()`. Unless `uninstall.IsDevExecutable(exePath)` is true (e.g., binary inside `os.TempDir()` / `go-build` or `*.test.exe`), call `uninstall.ScheduleSelfDelete(exePath, removeDirIfEmpty)` where `removeDirIfEmpty` is `res.DataDir` **only when** `res.DeletedAllData` is true and `exePath` resides directly inside `res.DataDir` (portable sibling mode).
    4. Call `mygo.App.Quit()`.
- **Windows self-delete implementation (`selfdelete_windows.go`):**
  - Spawns a detached, windowless `powershell.exe -NoProfile -NonInteractive -WindowStyle Hidden -Command <script>` (`CREATE_NO_WINDOW`) whose working directory is `os.TempDir()` (so it never holds a handle on `<DataDir>` or `exeDir`).
  - Passes target paths strictly via environment variables (`OPENPOS_UNINSTALL_EXE`, `OPENPOS_UNINSTALL_DIR`, `OPENPOS_UNINSTALL_PID`) instead of interpolating paths into the command string — making it 100% immune to command injection, spaces, special characters (`&`, `%`, `'`), and full Unicode / Vietnamese folder names (`D:\Quán Cà Phê\...`).
  - Script waits for parent PID to exit (up to ~15 s) and retries `Remove-Item -LiteralPath $env:OPENPOS_UNINSTALL_EXE -Force` until gone; if `OPENPOS_UNINSTALL_DIR` is non-empty, invokes `[System.IO.Directory]::Delete($dir, $false)` (non-recursive: succeeds only if `<DataDir>` is empty).

---

## 4. UI Design (`internal/ui/settings.go`)

Add a **"Gỡ cài đặt \<AppName\>"** card at the bottom of `SettingsView`:

- **Header:** `Gỡ cài đặt Open POS` + muted subtitle: *"Dừng toàn bộ dịch vụ, tắt tự khởi động cùng Windows, gỡ quy tắc tường lửa (nếu có), dọn bộ cài chạy và tự xóa tệp Launcher sau khi thoát."*
- **Checkbox:** `ui.Checkbox(deleteAllData, "Xóa toàn bộ dữ liệu (CSDL, ảnh, bản sao lưu và cấu hình)")` — default `false`.
- **Dynamic scope box:**
  - When `deleteAllData == false` (neutral border):
    - Title: `Giữ lại dữ liệu quán`
    - Detail: `CSDL (pgdata), ảnh (media), bản sao lưu (backups), launcher.json và .env tại <DataDir> sẽ được giữ nguyên. Chỉ xóa bộ cài chạy (PostgreSQL 18, Open POS Server) và nhật ký.`
  - When `deleteAllData == true` (danger border `s.Palette.Danger`):
    - Title: `Cảnh báo: Xóa vĩnh viễn toàn bộ dữ liệu`
    - Detail: `Toàn bộ CSDL, ảnh sản phẩm, bản sao lưu (.opbak) và cấu hình trong <DataDir> sẽ bị xóa vĩnh viễn và không thể khôi phục.`
    - Inline input:
      - Label: `Nhập XOA để xác nhận xóa toàn bộ dữ liệu`
      - `ui.TextInput(confirmText).Placeholder("XOA").Label("Xác nhận xóa dữ liệu")`
      - Validation helper `matchesUninstallConfirm(raw string) bool`: `strings.TrimSpace` + `strings.ToUpper` equals `"XOA"` or `"XÓA"`.
- **Inline error banner:** `FieldError(uninstallErr.Get)`.
- **Footer row:**
  - Status text when running (`"Đang gỡ cài đặt..."`).
  - Destructive button: label switches dynamically between `"Gỡ cài đặt"` (keep data) and `"Xóa toàn bộ & Gỡ cài đặt"` (delete all).
  - Button `Disabled` when:
    - `uninstalling.Get()` is true, OR
    - `backupSig.Get().Running || backupSig.Get().Restoring`, OR
    - `updateSig.Get().Applying || updateSig.Get().Staging`, OR
    - `deleteAllData.Get() && !matchesUninstallConfirm(confirmText.Get())`.
  - On click: invokes `confirmAction(dialogs, title, message, detail, actionLabel)` summarizing `<DataDir>` and kept vs permanently deleted data. Only on confirm does it invoke `coord.Uninstall(...)` in a background goroutine.
  - On error: clears `uninstalling`, displays inline `uninstallErr` and error toast; Launcher remains open.

---

## 5. Error Handling & Edge Cases

| Scenario | Behavior |
| --- | --- |
| User clicks uninstall while Backup / Restore / Update is running | Button disabled in UI; `Coordinator.Uninstall` also returns an error if raced |
| `StopAll` fails (PostgreSQL/Server refuses to stop) | Abort before closing log handles or deleting files; surface error; Launcher stays usable |
| Windows holds a transient lock on `logs/` or `runtime/` | `CleanWorkspace` retries removal for up to 2 s before failing cleanly |
| User has Explorer/terminal open locking a file inside `<DataDir>` | `CleanWorkspace` returns Vietnamese error; preferences not cleared; Launcher stays open so user can close Explorer and retry |
| User cancels UAC for Firewall rule removal | Recorded in `Result.Warnings`; uninstall still completes cleanly |
| No Firewall rule was ever created | `CheckFirewallRule` returns `false`; no UAC prompt is shown |
| `<DataDir>` shares a directory with unrelated personal files | Allowlist removes only Launcher-managed paths; `os.Remove(layout.Root)` leaves the folder and personal files untouched |
| Portable sibling (`open-pos-launcher.exe` inside `<DataDir>`) with `DeleteAllData = true` | In-process cleanup deletes all managed items; post-exit helper deletes `.exe` and runs `rd` to remove now-empty `<DataDir>` |
| Running under `go run` / `go test` | `IsDevExecutable` returns `true`; self-delete is skipped safely |

---

## 6. Testing Plan

1. **`internal/uninstall` unit tests:**
   - Keep-data cleanup removes `runtime/postgres`, `open-pos.exe(.prev)`, `.tmp`, `.update-journal.json`, `logs` while preserving `data/`, `backups/`, `launcher.json`, `runtime/server/.env`.
   - Delete-all cleanup removes all managed paths and removes `<DataDir>` when empty.
   - Delete-all cleanup preserves unrelated sibling files and does not fail when `<DataDir>` remains non-empty.
   - `ValidateWorkspaceRoot` rejects empty paths, drive roots, OS system dirs, and uninitialized directories.
   - `IsDevExecutable` detects `os.TempDir()` / `go-build` / `*.test.exe` vs normal binaries.
   - `ResolveEmptyDirTarget` and self-delete command builder populate env vars cleanly, include `OPENPOS_UNINSTALL_DIR` only for portable sibling + `DeleteAllData`, and handle Unicode/space paths safely.
2. **`internal/app` unit tests:**
   - Uninstall stops services, closes `launcher.log` (verified by deleting `logs/` on Windows), disables auto-start, calls `removeFirewallRule` only when `checkFirewallRule` returns `true`, clears preferences, sets `closed`, and triggers `OnUninstallComplete`.
   - Uninstall rejects while backup, restore, or update is active.
   - Uninstall aborts cleanly if `StopAll` fails (no files deleted, preferences intact).
   - Uninstall is retryable after a file-deletion error.
   - `main_test.go` verifies `OnUninstallComplete` bypasses quit confirmation and `PreStopBackup`.
3. **`internal/ui` view tests (`ui.NewTester`):**
   - Renders `"Gỡ cài đặt"` card with checkbox unchecked by default and button enabled.
   - Checking `"Xóa toàn bộ dữ liệu"` shows warning + input and disables button until `XOA` or `XÓA` (case/whitespace insensitive) is entered.
   - Canceling native confirmation does not trigger `Uninstall`.
   - Confirming triggers `Uninstall` with matching `DeleteAllData` flag; errors display inline without quitting.
4. **Full suite & vet:** `go tool mygo vet`, `go vet ./...`, `go test -count=1 ./...`, `go test -tags e2e -count=1 .`.
