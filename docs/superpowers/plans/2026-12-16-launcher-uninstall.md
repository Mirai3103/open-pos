# Open POS Launcher In-App Uninstall Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a safe, in-app **Gỡ cài đặt** flow inside `apps/launcher`'s Settings screen with an opt-in **"Xóa toàn bộ dữ liệu"** checkbox (default unchecked), typed `XOA`/`XÓA` confirmation for full deletion, full host cleanup (services, auto-start, Firewall rule, preferences), and automatic post-exit self-deletion of `open-pos-launcher.exe`.

**Architecture:** Isolate workspace deletion rules, path safety checks, and detached Windows PowerShell self-deletion in a focused `internal/uninstall` package. Orchestrate pre-flight guards, service/log handle release, conditional Firewall cleanup, and preference deletion inside `Coordinator.Uninstall`, render the Danger Zone card in `SettingsView` (`internal/ui`), and wire clean quit + post-exit self-deletion in `main.go`.

**Tech Stack:** Go 1.27 (`CGO_ENABLED=0`), MyGo 1.0 Native UI (`github.com/egoist/mygo`, `plugins/preferences`, `ui.NewTester`), `golang.org/x/sys/windows` (UAC `ShellExecute` for `netsh`, `CREATE_NO_WINDOW` for detached PowerShell).

**Spec:** [docs/superpowers/specs/2026-12-16-launcher-uninstall-design.md](../../docs/superpowers/specs/2026-12-16-launcher-uninstall-design.md)

## Global Constraints

- Run all Go commands inside `apps/launcher` with `CGO_ENABLED=0` (`$env:CGO_ENABLED="0"` on Windows PowerShell 5.1).
- Never `os.RemoveAll(layout.Root)` blindly: delete only explicit Launcher-managed paths, and remove `layout.Root` only with non-recursive `os.Remove(layout.Root)` (succeeds only when empty).
- In **Keep Data** mode (`DeleteAllData: false`), ALWAYS preserve `data/` (`pgdata/`, `media/`), `backups/`, `launcher.json`, and `runtime/server/.env`.
- Always stop services AND close both `ServiceManager` (`svc.Close()`) and `launcher.log` (`closeWorkspaceLog`) before deleting `logs/` or `runtime/` so Windows does not fail with file-sharing locks.
- Pass self-delete paths exclusively via environment variables (`OPENPOS_UNINSTALL_EXE`, `OPENPOS_UNINSTALL_DIR`, `OPENPOS_UNINSTALL_PID`) to hidden PowerShell using `-LiteralPath` (Unicode Vietnamese path safe, injection safe).
- Skip `.exe` self-deletion when running a dev/test binary (`os.TempDir()`, `go-build`, `*.test.exe`).
- All user-facing copy must be clear Vietnamese matching the existing Settings tone.
- Every task must pass `go tool mygo vet`, `go vet ./...`, and `go test -count=1 ./...` in `apps/launcher`.

---

## File Map

| File | Action | Responsibility |
| --- | --- | --- |
| `apps/launcher/internal/uninstall/plan.go` | Create | `Options`, `Result`, `CleanReport`, `ValidateWorkspaceRoot`, allowlist `CleanWorkspace` with retry helper |
| `apps/launcher/internal/uninstall/selfdelete.go` | Create | `IsDevExecutable`, `ResolveEmptyDirTarget`, `SelfDeleteEnv`, `ScheduleSelfDelete` |
| `apps/launcher/internal/uninstall/selfdelete_windows.go` | Create | Detached `CREATE_NO_WINDOW` PowerShell self-delete command builder & launcher |
| `apps/launcher/internal/uninstall/selfdelete_other.go` | Create | Non-Windows no-op stub |
| `apps/launcher/internal/uninstall/uninstall_test.go` | Create | Unit tests for cleanup modes, path safety, dev-exe guard, self-delete env/target logic |
| `apps/launcher/internal/sysnet/firewall.go` | Modify | Add `FirewallDeleteArgs(port int) string` helper |
| `apps/launcher/internal/sysnet/firewall_windows.go` | Modify | Add `RemoveFirewallRuleElevated(port int) error` |
| `apps/launcher/internal/sysnet/firewall_other.go` | Modify | Add non-Windows stub `RemoveFirewallRuleElevated` |
| `apps/launcher/internal/sysnet/sysnet_test.go` | Modify | Unit test for `FirewallDeleteArgs` |
| `apps/launcher/internal/app/state.go` | Modify | Add `DeletePref`, `PrefKeys`, `OnUninstallComplete` to `HostHooks` |
| `apps/launcher/internal/app/uninstall.go` | Create | `Coordinator.Uninstall(ctx, opts)` with busy guards, teardown, cleanup, retryability |
| `apps/launcher/internal/app/uninstall_test.go` | Create | Coordinator uninstall unit tests (order, lock release, busy guards, Firewall condition, retry) |
| `apps/launcher/internal/ui/shell.go` | Modify | Pass `statusSig` (`*ui.Signal[app.BackupStatus]`) into `SettingsView` |
| `apps/launcher/internal/ui/settings.go` | Modify | Update `SettingsView` signature; add `settingsUninstallCard` and `matchesUninstallConfirm` |
| `apps/launcher/internal/ui/update_test.go` | Modify | Pass `statusSig` to `SettingsView` in existing test |
| `apps/launcher/internal/ui/uninstall_test.go` | Create | `ui.NewTester` tests for uninstall card checkbox, `XOA`/`XÓA` gate, confirm/cancel, error handling |
| `apps/launcher/main.go` | Modify | Wire `DeletePref`, `PrefKeys`, `OnUninstallComplete`; add `runUninstallComplete` helper |
| `apps/launcher/main_test.go` | Modify | Unit tests for `runUninstallComplete` |

---

### Task 1: `internal/uninstall` Package (Workspace Cleanup & Windows Self-Delete Helper)

**Files:**
- Create: `apps/launcher/internal/uninstall/plan.go`
- Create: `apps/launcher/internal/uninstall/selfdelete.go`
- Create: `apps/launcher/internal/uninstall/selfdelete_windows.go`
- Create: `apps/launcher/internal/uninstall/selfdelete_other.go`
- Test: `apps/launcher/internal/uninstall/uninstall_test.go`

**Interfaces:**
- Consumes: `github.com/Mirai3103/open-pos/apps/launcher/internal/workspace.Layout`
- Produces:
  - `type Options struct { DeleteAllData bool }`
  - `type CleanReport struct { RemovedPaths []string; RemovedRoot bool }`
  - `type Result struct { DataDir string; DeletedAllData bool; RemovedRoot bool; Warnings []string }`
  - `func ValidateWorkspaceRoot(layout workspace.Layout) error`
  - `func CleanWorkspace(layout workspace.Layout, opts Options) (CleanReport, error)`
  - `func IsDevExecutable(exePath string) bool`
  - `func ResolveEmptyDirTarget(exePath string, res Result) string`
  - `func ScheduleSelfDelete(exePath string, removeDirIfEmpty string) error`

- [ ] **Step 1: Write failing tests in `apps/launcher/internal/uninstall/uninstall_test.go`**

Create `apps/launcher/internal/uninstall/uninstall_test.go`:

```go
package uninstall

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

func seedWorkspace(t *testing.T) workspace.Layout {
	t.Helper()
	root := filepath.Join(t.TempDir(), "OpenPOS")
	l := workspace.NewLayout(root)
	if err := l.EnsureDirs(); err != nil {
		t.Fatalf("EnsureDirs: %v", err)
	}
	mustWrite := func(path, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", path, err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}
	mustWrite(l.ConfigFile, `{"schema_version":3}`)
	mustWrite(l.ServerEnvFile, "DATABASE_URL=postgres://cafe_pos:secret@127.0.0.1:5432/cafe_pos\n")
	mustWrite(l.ServerExe, "server-bin")
	mustWrite(l.ServerPrevExe, "server-prev")
	mustWrite(filepath.Join(l.PostgresBinDir, "postgres.exe"), "pg-bin")
	mustWrite(filepath.Join(l.UpdatesDir, "v9.9.9", "open-pos.exe"), "staged")
	mustWrite(l.UpdateJournalFile, `{"state":"applying"}`)
	mustWrite(filepath.Join(l.PGDataDir, "PG_VERSION"), "18\n")
	mustWrite(filepath.Join(l.MediaDir, "logo.png"), "png")
	mustWrite(filepath.Join(l.BackupsDir, "openpos-20261216-manual.opbak"), "zip")
	mustWrite(l.LauncherLog, "launcher log")
	mustWrite(l.PostgresLog, "pg log")
	mustWrite(l.ServerLog, "srv log")
	return l
}

func assertExists(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("expected %s to exist, got err=%v", path, err)
	}
}

func assertMissing(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("expected %s to be removed, got err=%v", path, err)
	}
}

func TestValidateWorkspaceRoot(t *testing.T) {
	if err := ValidateWorkspaceRoot(workspace.Layout{}); err == nil {
		t.Fatal("expected error for empty root")
	}
	if err := ValidateWorkspaceRoot(workspace.NewLayout(`C:\`)); err == nil {
		t.Fatal("expected error for drive root")
	}
	if err := ValidateWorkspaceRoot(workspace.NewLayout(`C:\Windows`)); err == nil {
		t.Fatal("expected error for Windows system dir")
	}
	if err := ValidateWorkspaceRoot(workspace.NewLayout(t.TempDir())); err == nil {
		t.Fatal("expected error for uninitialized directory")
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if err := ValidateWorkspaceRoot(workspace.NewLayout(home)); err == nil {
			t.Fatal("expected error for user home directory")
		}
	}

	l := seedWorkspace(t)
	if err := ValidateWorkspaceRoot(l); err != nil {
		t.Fatalf("expected valid workspace, got %v", err)
	}
}

func TestCleanWorkspace_KeepData(t *testing.T) {
	l := seedWorkspace(t)
	extraUserFile := filepath.Join(l.Root, "my-notes.txt")
	if err := os.WriteFile(extraUserFile, []byte("keep me"), 0o644); err != nil {
		t.Fatal(err)
	}

	rep, err := CleanWorkspace(l, Options{DeleteAllData: false})
	if err != nil {
		t.Fatalf("CleanWorkspace(keep): %v", err)
	}
	if rep.RemovedRoot {
		t.Fatal("keep-data mode must never remove workspace root")
	}

	// Deleted runtime & logs
	assertMissing(t, l.PostgresDir)
	assertMissing(t, l.ServerExe)
	assertMissing(t, l.ServerPrevExe)
	assertMissing(t, l.TmpDir)
	assertMissing(t, l.UpdateJournalFile)
	assertMissing(t, l.LogsDir)

	// Preserved store data, config, credentials, backups, and user files
	assertExists(t, l.ConfigFile)
	assertExists(t, l.ServerEnvFile)
	assertExists(t, filepath.Join(l.PGDataDir, "PG_VERSION"))
	assertExists(t, filepath.Join(l.MediaDir, "logo.png"))
	assertExists(t, filepath.Join(l.BackupsDir, "openpos-20261216-manual.opbak"))
	assertExists(t, extraUserFile)
}

func TestCleanWorkspace_DeleteAll_EmptyRootRemoved(t *testing.T) {
	l := seedWorkspace(t)

	rep, err := CleanWorkspace(l, Options{DeleteAllData: true})
	if err != nil {
		t.Fatalf("CleanWorkspace(delete-all): %v", err)
	}
	if !rep.RemovedRoot {
		t.Fatal("expected empty root directory to be removed")
	}
	assertMissing(t, l.Root)
}

func TestCleanWorkspace_DeleteAll_PreservesUnrelatedUserFiles(t *testing.T) {
	l := seedWorkspace(t)
	personalFile := filepath.Join(l.Root, "so-chi-tieu.xlsx")
	if err := os.WriteFile(personalFile, []byte("personal"), 0o644); err != nil {
		t.Fatal(err)
	}

	rep, err := CleanWorkspace(l, Options{DeleteAllData: true})
	if err != nil {
		t.Fatalf("CleanWorkspace(delete-all with user file): %v", err)
	}
	if rep.RemovedRoot {
		t.Fatal("must not remove non-empty root containing unrelated files")
	}

	assertMissing(t, l.RuntimeDir)
	assertMissing(t, l.DataDir)
	assertMissing(t, l.BackupsDir)
	assertMissing(t, l.LogsDir)
	assertMissing(t, l.ConfigFile)
	assertExists(t, personalFile)
}

func TestIsDevExecutable(t *testing.T) {
	tempDir := os.TempDir()
	cases := []struct {
		name string
		path string
		want bool
	}{
		{"empty", "", true},
		{"go build in temp", filepath.Join(tempDir, "go-build12345", "b001", "exe", "launcher.exe"), true},
		{"test binary", `D:\Code\open-pos\launcher.test.exe`, true},
		{"test binary non-windows", `/tmp/launcher.test`, true},
		{"normal portable exe", `D:\OpenPOS\open-pos-launcher.exe`, false},
		{"vietnamese dir portable exe", `D:\Quán Cà Phê\open-pos-launcher.exe`, false},
	}
	for _, tc := range cases {
		if got := IsDevExecutable(tc.path); got != tc.want {
			t.Errorf("%s (%q): got %v, want %v", tc.name, tc.path, got, tc.want)
		}
	}
}

func TestResolveEmptyDirTarget(t *testing.T) {
	dataDir := `E:\Quán Cà Phê\OpenPOS`
	cases := []struct {
		name    string
		exePath string
		res     Result
		want    string
	}{
		{
			name:    "keep data never removes dir",
			exePath: filepath.Join(dataDir, "open-pos-launcher.exe"),
			res:     Result{DataDir: dataDir, DeletedAllData: false},
			want:    "",
		},
		{
			name:    "exe outside data dir does not ask helper to remove dir",
			exePath: `E:\Apps\open-pos-launcher.exe`,
			res:     Result{DataDir: dataDir, DeletedAllData: true},
			want:    "",
		},
		{
			name:    "portable sibling with delete all targets data dir",
			exePath: filepath.Join(dataDir, "open-pos-launcher.exe"),
			res:     Result{DataDir: dataDir, DeletedAllData: true},
			want:    filepath.Clean(dataDir),
		},
		{
			name:    "already removed root skips dir target",
			exePath: filepath.Join(dataDir, "open-pos-launcher.exe"),
			res:     Result{DataDir: dataDir, DeletedAllData: true, RemovedRoot: true},
			want:    "",
		},
	}
	for _, tc := range cases {
		if got := ResolveEmptyDirTarget(tc.exePath, tc.res); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestSelfDeleteEnv(t *testing.T) {
	exe := `E:\Quán Cà Phê & POS\open-pos-launcher.exe`
	dir := `E:\Quán Cà Phê & POS`
	env := buildSelfDeleteEnv([]string{"PATH=C:\\Windows"}, 4242, exe, dir)
	joined := strings.Join(env, "\n")
	for _, want := range []string{
		"OPENPOS_UNINSTALL_PID=4242",
		"OPENPOS_UNINSTALL_EXE=" + filepath.Clean(exe),
		"OPENPOS_UNINSTALL_DIR=" + filepath.Clean(dir),
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("expected env to contain %q, got:\n%s", want, joined)
		}
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run (in `apps/launcher`):
```powershell
$env:CGO_ENABLED="0"; go test -v ./internal/uninstall/...
```
Expected: FAIL — package has no non-test Go files / undefined symbols.

- [ ] **Step 3: Implement `plan.go`, `selfdelete.go`, `selfdelete_windows.go`, `selfdelete_other.go`**

Create `apps/launcher/internal/uninstall/plan.go`:

```go
package uninstall

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

// Options controls what data the uninstall operation removes.
type Options struct {
	DeleteAllData bool
}

// CleanReport summarizes what CleanWorkspace deleted inside <DataDir>.
type CleanReport struct {
	RemovedPaths []string
	RemovedRoot  bool
}

// Result is returned by Coordinator.Uninstall after host and workspace cleanup.
type Result struct {
	DataDir        string
	DeletedAllData bool
	RemovedRoot    bool
	Warnings       []string
}

var (
	removeRetryCount = 20
	removeRetryDelay = 100 * time.Millisecond
)

// ValidateWorkspaceRoot ensures layout.Root is a legitimate Launcher workspace
// and never a filesystem root, OS system folder, or user home directory.
func ValidateWorkspaceRoot(layout workspace.Layout) error {
	root := strings.TrimSpace(layout.Root)
	if root == "" {
		return fmt.Errorf("chưa có thư mục dữ liệu để gỡ cài đặt")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return fmt.Errorf("đường dẫn thư mục dữ liệu không hợp lệ: %w", err)
	}
	clean := filepath.Clean(abs)
	if filepath.Dir(clean) == clean {
		return fmt.Errorf("không thể gỡ cài đặt trên thư mục gốc của ổ đĩa (%s)", clean)
	}
	if isProtectedSystemPath(clean) {
		return fmt.Errorf("không thể gỡ cài đặt trên thư mục hệ thống (%s)", clean)
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if strings.EqualFold(clean, filepath.Clean(home)) {
			return fmt.Errorf("không thể gỡ cài đặt trên thư mục cá nhân (%s)", clean)
		}
	}

	if !hasLauncherMarker(layout) {
		return fmt.Errorf("thư mục %s không chứa dấu vết cài đặt Open POS hợp lệ", clean)
	}
	return nil
}

func isProtectedSystemPath(clean string) bool {
	lower := strings.ToLower(strings.TrimRight(clean, `\/`))
	protected := []string{
		`c:\windows`,
		`c:\program files`,
		`c:\program files (x86)`,
		`c:\programdata`,
		`c:\users`,
	}
	for _, p := range protected {
		if lower == p {
			return true
		}
	}
	return false
}

func hasLauncherMarker(layout workspace.Layout) bool {
	markers := []string{
		layout.ConfigFile,
		filepath.Join(layout.PGDataDir, "PG_VERSION"),
		layout.RuntimeDir,
		layout.DataDir,
		layout.BackupsDir,
		layout.LogsDir,
	}
	for _, p := range markers {
		if _, err := os.Stat(p); err == nil {
			return true
		}
	}
	return false
}

// CleanWorkspace removes only explicit Launcher-managed entries inside layout.Root.
// When opts.DeleteAllData is false, runtime binaries and logs are removed while
// data/, backups/, launcher.json, and runtime/server/.env are preserved.
// When opts.DeleteAllData is true, all managed entries are removed and layout.Root
// itself is removed only if empty.
func CleanWorkspace(layout workspace.Layout, opts Options) (CleanReport, error) {
	if err := ValidateWorkspaceRoot(layout); err != nil {
		return CleanReport{}, err
	}

	var targets []string
	if opts.DeleteAllData {
		targets = []string{
			layout.RuntimeDir,
			layout.DataDir,
			layout.BackupsDir,
			layout.LogsDir,
			layout.ConfigFile,
		}
	} else {
		targets = []string{
			layout.PostgresDir,
			layout.ServerExe,
			layout.ServerPrevExe,
			layout.TmpDir,
			layout.UpdateJournalFile,
			layout.LogsDir,
		}
	}

	var rep CleanReport
	for _, target := range targets {
		if strings.TrimSpace(target) == "" {
			continue
		}
		existed, err := removePathWithRetry(target)
		if err != nil {
			return rep, fmt.Errorf("không thể xóa %s (hãy đóng các cửa sổ/ứng dụng đang mở thư mục dữ liệu rồi thử lại): %w", target, err)
		}
		if existed {
			rep.RemovedPaths = append(rep.RemovedPaths, target)
		}
	}

	if opts.DeleteAllData {
		if err := os.Remove(layout.Root); err == nil {
			rep.RemovedRoot = true
		} else if errors.Is(err, os.ErrNotExist) {
			rep.RemovedRoot = true
		}
	}
	return rep, nil
}

func removePathWithRetry(path string) (existed bool, err error) {
	if _, statErr := os.Lstat(path); os.IsNotExist(statErr) {
		return false, nil
	}
	attempts := removeRetryCount
	if attempts < 1 {
		attempts = 1
	}
	var lastErr error
	for i := 0; i < attempts; i++ {
		lastErr = os.RemoveAll(path)
		if lastErr == nil {
			return true, nil
		}
		if _, statErr := os.Lstat(path); os.IsNotExist(statErr) {
			return true, nil
		}
		if i+1 < attempts && removeRetryDelay > 0 {
			time.Sleep(removeRetryDelay)
		}
	}
	return true, lastErr
}
```

Create `apps/launcher/internal/uninstall/selfdelete.go`:

```go
package uninstall

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// IsDevExecutable reports whether exePath looks like a temporary `go run` or
// `go test` binary that should never be self-deleted.
func IsDevExecutable(exePath string) bool {
	trimmed := strings.TrimSpace(exePath)
	if trimmed == "" {
		return true
	}
	clean := filepath.Clean(trimmed)
	lower := strings.ToLower(clean)
	base := strings.ToLower(filepath.Base(clean))
	if strings.HasSuffix(base, ".test.exe") || strings.HasSuffix(base, ".test") {
		return true
	}
	if strings.Contains(lower, "go-build") {
		return true
	}
	tempDir := strings.ToLower(filepath.Clean(os.TempDir()))
	if tempDir != "" {
		prefix := tempDir + string(os.PathSeparator)
		if strings.HasPrefix(lower, prefix) || lower == tempDir {
			return true
		}
	}
	return false
}

// ResolveEmptyDirTarget returns the DataDir path that the post-exit helper
// should attempt to remove (non-recursively, only if empty) after deleting
// exePath. This applies only when DeleteAllData is true, the root was not
// already removed in-process, and exePath resides directly inside DataDir
// (portable sibling layout).
func ResolveEmptyDirTarget(exePath string, res Result) string {
	if !res.DeletedAllData || res.RemovedRoot {
		return ""
	}
	if strings.TrimSpace(exePath) == "" || strings.TrimSpace(res.DataDir) == "" {
		return ""
	}
	exeDir := filepath.Clean(filepath.Dir(exePath))
	dataDir := filepath.Clean(res.DataDir)
	if !strings.EqualFold(exeDir, dataDir) {
		return ""
	}
	return dataDir
}

func buildSelfDeleteEnv(base []string, pid int, exePath, emptyDir string) []string {
	out := make([]string, 0, len(base)+3)
	for _, kv := range base {
		upper := strings.ToUpper(kv)
		if strings.HasPrefix(upper, "OPENPOS_UNINSTALL_PID=") ||
			strings.HasPrefix(upper, "OPENPOS_UNINSTALL_EXE=") ||
			strings.HasPrefix(upper, "OPENPOS_UNINSTALL_DIR=") {
			continue
		}
		out = append(out, kv)
	}
	out = append(out,
		"OPENPOS_UNINSTALL_PID="+strconv.Itoa(pid),
		"OPENPOS_UNINSTALL_EXE="+filepath.Clean(exePath),
	)
	if strings.TrimSpace(emptyDir) != "" {
		out = append(out, "OPENPOS_UNINSTALL_DIR="+filepath.Clean(emptyDir))
	}
	return out
}
```

Create `apps/launcher/internal/uninstall/selfdelete_windows.go`:

```go
//go:build windows

package uninstall

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

const selfDeletePowerShellScript = `
$pidVal = [int]$env:OPENPOS_UNINSTALL_PID
$exe = $env:OPENPOS_UNINSTALL_EXE
$dir = $env:OPENPOS_UNINSTALL_DIR
for ($i = 0; $i -lt 60; $i++) {
  if (-not (Get-Process -Id $pidVal -ErrorAction SilentlyContinue)) { break }
  Start-Sleep -Milliseconds 250
}
for ($i = 0; $i -lt 40; $i++) {
  if ([string]::IsNullOrWhiteSpace($exe) -or -not (Test-Path -LiteralPath $exe)) { break }
  try {
    Remove-Item -LiteralPath $exe -Force -ErrorAction Stop
    break
  } catch {
    Start-Sleep -Milliseconds 250
  }
}
if (-not [string]::IsNullOrWhiteSpace($dir) -and (Test-Path -LiteralPath $dir)) {
  try { [System.IO.Directory]::Delete($dir, $false) } catch {}
}
`

// ScheduleSelfDelete spawns a detached, hidden PowerShell process rooted in
// os.TempDir() that waits for the current process to exit, deletes exePath,
// and optionally removes removeDirIfEmpty if it is empty.
func ScheduleSelfDelete(exePath string, removeDirIfEmpty string) error {
	if strings.TrimSpace(exePath) == "" {
		return fmt.Errorf("missing executable path")
	}
	absExe, err := filepath.Abs(exePath)
	if err != nil {
		return err
	}
	absDir := ""
	if strings.TrimSpace(removeDirIfEmpty) != "" {
		absDir, err = filepath.Abs(removeDirIfEmpty)
		if err != nil {
			return err
		}
	}

	cmd := exec.Command("powershell.exe",
		"-NoProfile",
		"-NonInteractive",
		"-WindowStyle", "Hidden",
		"-Command", selfDeletePowerShellScript,
	)
	cmd.Dir = os.TempDir()
	cmd.Env = buildSelfDeleteEnv(os.Environ(), os.Getpid(), absExe, absDir)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: windows.CREATE_NO_WINDOW | windows.DETACHED_PROCESS,
	}
	return cmd.Start()
}
```

Create `apps/launcher/internal/uninstall/selfdelete_other.go`:

```go
//go:build !windows

package uninstall

// ScheduleSelfDelete is a no-op on non-Windows platforms.
func ScheduleSelfDelete(_ string, _ string) error { return nil }
```

- [ ] **Step 4: Run tests and vet to verify Task 1 passes**

Run (in `apps/launcher`):
```powershell
$env:CGO_ENABLED="0"; go test -v -count=1 ./internal/uninstall/...; go vet ./internal/uninstall/...
```
Expected: All 6 test functions PASS, `go vet` exits 0.

- [ ] **Step 5: Commit Task 1**

```powershell
git add apps/launcher/internal/uninstall/
git commit -m "feat(launcher): add internal/uninstall workspace cleanup and self-delete helper"
```

---

### Task 2: Firewall Rule Removal (`internal/sysnet`) & `Coordinator.Uninstall` (`internal/app`)

**Files:**
- Modify: `apps/launcher/internal/sysnet/firewall.go`
- Modify: `apps/launcher/internal/sysnet/firewall_windows.go`
- Modify: `apps/launcher/internal/sysnet/firewall_other.go`
- Modify: `apps/launcher/internal/sysnet/sysnet_test.go`
- Modify: `apps/launcher/internal/app/state.go`
- Create: `apps/launcher/internal/app/uninstall.go`
- Test: `apps/launcher/internal/app/uninstall_test.go`

**Interfaces:**
- Consumes: `internal/uninstall` (`Options`, `Result`, `ValidateWorkspaceRoot`, `CleanWorkspace`)
- Produces:
  - `sysnet.FirewallDeleteArgs(port int) string`
  - `sysnet.RemoveFirewallRuleElevated(port int) error`
  - `app.HostHooks` fields: `DeletePref func(key string) error`, `PrefKeys func() []string`, `OnUninstallComplete func(uninstall.Result)`
  - `(c *app.Coordinator) Uninstall(ctx context.Context, opts uninstall.Options) (uninstall.Result, error)`

- [ ] **Step 1: Inspect `apps/launcher/internal/sysnet/firewall.go` and `sysnet_test.go` (quick context read), then add failing tests**

Add to `apps/launcher/internal/sysnet/sysnet_test.go`:

```go
func TestFirewallDeleteArgs(t *testing.T) {
	got := FirewallDeleteArgs(18080)
	want := `advfirewall firewall delete rule name="Open POS Server (18080)"`
	if got != want {
		t.Fatalf("FirewallDeleteArgs(18080) = %q, want %q", got, want)
	}
}
```

Create `apps/launcher/internal/app/uninstall_test.go`:

```go
package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/backup"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/uninstall"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

type uninstallFakeSvc struct {
	stopped    bool
	closed     bool
	stopAllErr error
}

func (f *uninstallFakeSvc) Snapshot() supervisor.SystemSnapshot              { return supervisor.SystemSnapshot{} }
func (f *uninstallFakeSvc) StartAll(context.Context) error                   { return nil }
func (f *uninstallFakeSvc) StopAll(context.Context) error                    { f.stopped = true; return f.stopAllErr }
func (f *uninstallFakeSvc) Start(context.Context, supervisor.ServiceID) error   { return nil }
func (f *uninstallFakeSvc) Stop(context.Context, supervisor.ServiceID) error    { return nil }
func (f *uninstallFakeSvc) Restart(context.Context, supervisor.ServiceID) error { return nil }
func (f *uninstallFakeSvc) Subscribe(func(supervisor.SystemSnapshot)) func() { return func() {} }
func (f *uninstallFakeSvc) Logs(supervisor.ServiceID) supervisor.LogReader   { return nil }
func (f *uninstallFakeSvc) UpdateConfig(config.Config)                       {}
func (f *uninstallFakeSvc) Close() error                                     { f.closed = true; return nil }

func seedUninstallWorkspace(t *testing.T) (string, workspace.Layout, config.Config) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "OpenPOS")
	l := workspace.NewLayout(dir)
	if err := l.EnsureDirs(); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Server.Port = 18080
	cfg.Postgres.Port = 15432
	if err := config.Save(l.ConfigFile, cfg); err != nil {
		t.Fatal(err)
	}
	if err := config.WriteServerEnv(l.ServerEnvFile, cfg, l.MediaDir, "testpassword123456"); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(l.PGDataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(l.PGDataDir, "PG_VERSION"), []byte("18\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(l.PostgresBinDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, bin := range []string{"pg_ctl.exe", "initdb.exe", "postgres.exe", "pg_isready.exe", "createdb.exe"} {
		if err := os.WriteFile(filepath.Join(l.PostgresBinDir, bin), []byte("stub"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(l.ServerExe, []byte("stub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(l.BackupsDir, "openpos-20261216-manual.opbak"), []byte("zip"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir, l, cfg
}

func stubFirewallHooks(t *testing.T, exists bool, removeErr error) (removedPort *int) {
	t.Helper()
	var port int
	origCheck := checkFirewallRule
	origRemove := removeFirewallRule
	checkFirewallRule = func(context.Context, int) (bool, error) { return exists, nil }
	removeFirewallRule = func(p int) error {
		port = p
		return removeErr
	}
	t.Cleanup(func() {
		checkFirewallRule = origCheck
		removeFirewallRule = origRemove
	})
	return &port
}

func TestCoordinator_Uninstall_KeepData(t *testing.T) {
	dir, l, _ := seedUninstallWorkspace(t)
	removedPort := stubFirewallHooks(t, true, nil)

	prefs := map[string]string{
		workspace.PrefKeyDataDir: dir,
		"window.main":            "{}",
	}
	var openAtLoginCalls []bool
	var completed *uninstall.Result

	coord := NewCoordinator(HostHooks{
		ExeDir: t.TempDir(),
		GetPref: func(k string) (string, bool) {
			v, ok := prefs[k]
			return v, ok
		},
		SetPref: func(k, v string) error {
			prefs[k] = v
			return nil
		},
		DeletePref: func(k string) error {
			delete(prefs, k)
			return nil
		},
		PrefKeys: func() []string {
			keys := make([]string, 0, len(prefs))
			for k := range prefs {
				keys = append(keys, k)
			}
			return keys
		},
		SetOpenAtLogin: func(enabled bool) error {
			openAtLoginCalls = append(openAtLoginCalls, enabled)
			return nil
		},
		OnUninstallComplete: func(res uninstall.Result) {
			cp := res
			completed = &cp
		},
	})
	fakeSvc := &uninstallFakeSvc{}
	coord.newServiceManager = func(workspace.Layout, config.Config, func(string)) (supervisor.ServiceManager, error) {
		return fakeSvc, nil
	}
	if err := coord.OpenExistingWorkspace(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = coord.Shutdown(context.Background()) })

	res, err := coord.Uninstall(context.Background(), uninstall.Options{DeleteAllData: false})
	if err != nil {
		t.Fatalf("Uninstall(keep): %v", err)
	}
	if res.DataDir != dir || res.DeletedAllData || res.RemovedRoot {
		t.Fatalf("unexpected result: %+v", res)
	}
	if completed == nil || completed.DataDir != dir {
		t.Fatalf("expected OnUninstallComplete callback, got %+v", completed)
	}
	if !fakeSvc.stopped || !fakeSvc.closed {
		t.Fatalf("expected service stopped & closed, got stopped=%v closed=%v", fakeSvc.stopped, fakeSvc.closed)
	}
	if *removedPort != 18080 {
		t.Fatalf("expected firewall rule removed for port 18080, got %d", *removedPort)
	}
	if len(openAtLoginCalls) != 1 || openAtLoginCalls[0] {
		t.Fatalf("expected SetOpenAtLogin(false), got %v", openAtLoginCalls)
	}
	if len(prefs) != 0 {
		t.Fatalf("expected all preferences cleared, remaining=%v", prefs)
	}
	if _, err := os.Stat(l.LogsDir); !os.IsNotExist(err) {
		t.Fatalf("expected logs dir removed (launcher.log handle released), err=%v", err)
	}
	if _, err := os.Stat(l.PostgresDir); !os.IsNotExist(err) {
		t.Fatalf("expected postgres runtime removed, err=%v", err)
	}
	if _, err := os.Stat(l.ServerEnvFile); err != nil {
		t.Fatalf("expected .env preserved in keep-data mode, err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(l.PGDataDir, "PG_VERSION")); err != nil {
		t.Fatalf("expected pgdata preserved in keep-data mode, err=%v", err)
	}
}

func TestCoordinator_Uninstall_DeleteAllData(t *testing.T) {
	dir, _, _ := seedUninstallWorkspace(t)
	removedPort := stubFirewallHooks(t, false, nil)

	coord := NewCoordinator(HostHooks{
		ExeDir:  t.TempDir(),
		GetPref: func(string) (string, bool) { return dir, true },
		SetPref: func(string, string) error { return nil },
	})
	fakeSvc := &uninstallFakeSvc{}
	coord.newServiceManager = func(workspace.Layout, config.Config, func(string)) (supervisor.ServiceManager, error) {
		return fakeSvc, nil
	}
	if err := coord.OpenExistingWorkspace(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = coord.Shutdown(context.Background()) })

	res, err := coord.Uninstall(context.Background(), uninstall.Options{DeleteAllData: true})
	if err != nil {
		t.Fatalf("Uninstall(delete-all): %v", err)
	}
	if !res.DeletedAllData || !res.RemovedRoot {
		t.Fatalf("expected DeletedAllData=true RemovedRoot=true, got %+v", res)
	}
	if *removedPort != 0 {
		t.Fatalf("expected no firewall UAC when rule does not exist, got port %d", *removedPort)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("expected workspace root deleted, err=%v", err)
	}
}

func TestCoordinator_Uninstall_BlockedWhileBusy(t *testing.T) {
	dir, _, _ := seedUninstallWorkspace(t)
	stubFirewallHooks(t, false, nil)

	coord := NewCoordinator(HostHooks{
		ExeDir:  t.TempDir(),
		GetPref: func(string) (string, bool) { return dir, true },
		SetPref: func(string, string) error { return nil },
	})
	coord.newServiceManager = func(workspace.Layout, config.Config, func(string)) (supervisor.ServiceManager, error) {
		return &uninstallFakeSvc{}, nil
	}
	if err := coord.OpenExistingWorkspace(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = coord.Shutdown(context.Background()) })

	// Active backup job blocks uninstall.
	coord.backup.mu.Lock()
	coord.backup.status.Job = backup.KindManual
	coord.backup.mu.Unlock()
	if _, err := coord.Uninstall(context.Background(), uninstall.Options{}); err == nil || !strings.Contains(err.Error(), "sao lưu") {
		t.Fatalf("expected backup busy error, got %v", err)
	}
	coord.backup.mu.Lock()
	coord.backup.status.Job = ""
	coord.backup.mu.Unlock()

	// Active update applying blocks uninstall.
	coord.updater.mu.Lock()
	coord.updater.status.Applying = true
	coord.updater.mu.Unlock()
	if _, err := coord.Uninstall(context.Background(), uninstall.Options{}); err == nil || !strings.Contains(err.Error(), "cập nhật") {
		t.Fatalf("expected update busy error, got %v", err)
	}
}

func TestCoordinator_Uninstall_StopAllErrorAbortsBeforeDeletion(t *testing.T) {
	dir, l, _ := seedUninstallWorkspace(t)
	stubFirewallHooks(t, false, nil)

	deletedPref := false
	coord := NewCoordinator(HostHooks{
		ExeDir:     t.TempDir(),
		GetPref:    func(string) (string, bool) { return dir, true },
		SetPref:    func(string, string) error { return nil },
		DeletePref: func(string) error { deletedPref = true; return nil },
	})
	fakeSvc := &uninstallFakeSvc{stopAllErr: errors.New("pg_ctl refused")}
	coord.newServiceManager = func(workspace.Layout, config.Config, func(string)) (supervisor.ServiceManager, error) {
		return fakeSvc, nil
	}
	if err := coord.OpenExistingWorkspace(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = coord.Shutdown(context.Background()) })

	if _, err := coord.Uninstall(context.Background(), uninstall.Options{DeleteAllData: true}); err == nil {
		t.Fatal("expected error when StopAll fails")
	}
	if deletedPref {
		t.Fatal("must not clear preferences when StopAll fails")
	}
	if _, err := os.Stat(l.ConfigFile); err != nil {
		t.Fatalf("must not delete workspace files when StopAll fails, err=%v", err)
	}
}

func TestCoordinator_Uninstall_RetryAfterCleanupFailure(t *testing.T) {
	dir, _, _ := seedUninstallWorkspace(t)
	stubFirewallHooks(t, false, nil)

	origClean := cleanWorkspace
	failOnce := true
	cleanWorkspace = func(layout workspace.Layout, opts uninstall.Options) (uninstall.CleanReport, error) {
		if failOnce {
			failOnce = false
			return uninstall.CleanReport{}, errors.New("sharing violation")
		}
		return origClean(layout, opts)
	}
	t.Cleanup(func() { cleanWorkspace = origClean })

	var completedCount int
	coord := NewCoordinator(HostHooks{
		ExeDir:  t.TempDir(),
		GetPref: func(string) (string, bool) { return dir, true },
		SetPref: func(string, string) error { return nil },
		OnUninstallComplete: func(uninstall.Result) {
			completedCount++
		},
	})
	coord.newServiceManager = func(workspace.Layout, config.Config, func(string)) (supervisor.ServiceManager, error) {
		return &uninstallFakeSvc{}, nil
	}
	if err := coord.OpenExistingWorkspace(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = coord.Shutdown(context.Background()) })

	if _, err := coord.Uninstall(context.Background(), uninstall.Options{DeleteAllData: true}); err == nil {
		t.Fatal("expected first attempt to fail")
	}
	if completedCount != 0 {
		t.Fatal("must not fire OnUninstallComplete on failed cleanup")
	}
	if _, err := coord.Uninstall(context.Background(), uninstall.Options{DeleteAllData: true}); err != nil {
		t.Fatalf("expected retry to succeed, got %v", err)
	}
	if completedCount != 1 {
		t.Fatalf("expected OnUninstallComplete once on retry, got %d", completedCount)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run (in `apps/launcher`):
```powershell
$env:CGO_ENABLED="0"; go test -v ./internal/sysnet/... ./internal/app/...
```
Expected: FAIL — `FirewallDeleteArgs`, `DeletePref`, `PrefKeys`, `OnUninstallComplete`, `coord.Uninstall` undefined.

- [ ] **Step 3: Implement `sysnet` Firewall removal, `HostHooks` additions, and `Coordinator.Uninstall`**

In `apps/launcher/internal/sysnet/firewall.go`, add:
```go
func FirewallDeleteArgs(port int) string {
	return fmt.Sprintf(`advfirewall firewall delete rule name="%s"`, FirewallRuleName(port))
}
```

In `apps/launcher/internal/sysnet/firewall_windows.go`, add:
```go
// RemoveFirewallRuleElevated invokes a one-shot UAC prompt to delete the Launcher's inbound TCP rule.
func RemoveFirewallRuleElevated(port int) error {
	args := FirewallDeleteArgs(port)
	verbPtr, err := windows.UTF16PtrFromString("runas")
	if err != nil {
		return err
	}
	exePtr, err := windows.UTF16PtrFromString("netsh.exe")
	if err != nil {
		return err
	}
	argsPtr, err := windows.UTF16PtrFromString(args)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verbPtr, exePtr, argsPtr, nil, windows.SW_HIDE)
}
```

In `apps/launcher/internal/sysnet/firewall_other.go`, add:
```go
func RemoveFirewallRuleElevated(_ int) error { return nil }
```

In `apps/launcher/internal/app/state.go`, extend `HostHooks`:
```go
import (
	"github.com/Mirai3103/open-pos/apps/launcher/internal/bootstrap"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/uninstall"
)
```
Add fields to `HostHooks`:
```go
	DeletePref          func(key string) error
	PrefKeys            func() []string
	OnUninstallComplete func(res uninstall.Result)
```

Create `apps/launcher/internal/app/uninstall.go`:

```go
package app

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/sysnet"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/uninstall"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

var (
	removeFirewallRule = sysnet.RemoveFirewallRuleElevated
	cleanWorkspace     = uninstall.CleanWorkspace
)

// Uninstall stops all services, releases workspace log handles, removes managed
// workspace files according to opts, disables login auto-start, removes the
// Firewall rule if present, clears Launcher preferences, marks the coordinator
// closed, and invokes HostHooks.OnUninstallComplete.
func (c *Coordinator) Uninstall(ctx context.Context, opts uninstall.Options) (uninstall.Result, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := c.acquireOps(ctx); err != nil {
		return uninstall.Result{}, err
	}
	defer c.releaseOps()

	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return uninstall.Result{}, errCoordinatorClosed
	}
	layout := c.layout
	cfg := c.cfg
	c.mu.Unlock()

	if err := uninstall.ValidateWorkspaceRoot(layout); err != nil {
		return uninstall.Result{}, err
	}

	bStatus := c.BackupStatus()
	if bStatus.Job != "" || bStatus.Restoring {
		return uninstall.Result{}, fmt.Errorf("đang sao lưu hoặc khôi phục dữ liệu, vui lòng chờ hoàn tất trước khi gỡ cài đặt")
	}
	uStatus := c.UpdateStatus()
	if uStatus.Applying || uStatus.Staging {
		return uninstall.Result{}, fmt.Errorf("đang tải hoặc cài bản cập nhật, vui lòng chờ hoàn tất trước khi gỡ cài đặt")
	}

	// Cancel boot auto-start if still running.
	c.mu.Lock()
	cancelAuto := c.autoStartCancel
	c.autoStartCancel = nil
	doneAuto := c.autoStartDone
	c.autoStartDone = nil
	c.mu.Unlock()
	if cancelAuto != nil {
		cancelAuto()
	}
	if doneAuto != nil {
		select {
		case <-doneAuto:
		case <-ctx.Done():
			return uninstall.Result{}, ctx.Err()
		}
	}

	if err := c.updater.stop(ctx); err != nil {
		return uninstall.Result{}, fmt.Errorf("không thể dừng trình kiểm tra cập nhật: %w", err)
	}
	if err := c.backup.stopContext(ctx); err != nil {
		return uninstall.Result{}, fmt.Errorf("không thể dừng trình sao lưu tự động: %w", err)
	}

	c.mu.Lock()
	svc := c.svc
	c.mu.Unlock()

	if svc != nil {
		if err := svc.StopAll(ctx); err != nil {
			return uninstall.Result{}, fmt.Errorf("không thể dừng các dịch vụ đang chạy: %w", err)
		}
	}

	// Detach and close supervisor so server.log / postgres.log handles release before deleting logs/.
	c.mu.Lock()
	svc = c.svc
	unsub := c.svcUnsub
	c.svc = nil
	c.svcUnsub = nil
	c.mu.Unlock()
	if unsub != nil {
		unsub()
	}
	if svc != nil {
		if err := svc.Close(); err != nil {
			slog.Warn("đóng supervisor khi gỡ cài đặt gặp cảnh báo", "error", config.RedactSecrets(err.Error()))
		}
	}

	slog.Info("uninstalling launcher", "root", layout.Root, "delete_all_data", opts.DeleteAllData)
	closeWorkspaceLog(layout.LauncherLog)

	rep, err := cleanWorkspace(layout, opts)
	if err != nil {
		return uninstall.Result{}, err
	}

	var warnings []string
	if c.hooks.SetOpenAtLogin != nil {
		if err := c.hooks.SetOpenAtLogin(false); err != nil {
			warnings = append(warnings, "không thể tắt tự khởi động cùng Windows: "+err.Error())
		}
	}

	if cfg.Server.Port > 0 {
		if exists, err := checkFirewallRule(ctx, cfg.Server.Port); err == nil && exists {
			if rmErr := removeFirewallRule(cfg.Server.Port); rmErr != nil {
				warnings = append(warnings, "chưa gỡ được quy tắc Windows Firewall: "+rmErr.Error())
			}
		}
	}

	if c.hooks.DeletePref != nil {
		keys := map[string]struct{}{
			workspace.PrefKeyDataDir: {},
		}
		if c.hooks.PrefKeys != nil {
			for _, k := range c.hooks.PrefKeys() {
				keys[k] = struct{}{}
			}
		}
		for k := range keys {
			if err := c.hooks.DeletePref(k); err != nil {
				warnings = append(warnings, fmt.Sprintf("không thể xóa tùy chọn %q: %v", k, err))
			}
		}
	}

	c.mu.Lock()
	c.closed = true
	c.mu.Unlock()

	res := uninstall.Result{
		DataDir:        layout.Root,
		DeletedAllData: opts.DeleteAllData,
		RemovedRoot:    rep.RemovedRoot,
		Warnings:       warnings,
	}
	if c.hooks.OnUninstallComplete != nil {
		c.hooks.OnUninstallComplete(res)
	}
	return res, nil
}
```

- [ ] **Step 4: Run tests and vet to verify Task 2 passes**

Run (in `apps/launcher`):
```powershell
$env:CGO_ENABLED="0"; go test -v -count=1 ./internal/sysnet/... ./internal/app/...; go vet ./...
```
Expected: All tests PASS, `go vet ./...` exits 0.

- [ ] **Step 5: Commit Task 2**

```powershell
git add apps/launcher/internal/sysnet/ apps/launcher/internal/app/state.go apps/launcher/internal/app/uninstall.go apps/launcher/internal/app/uninstall_test.go
git commit -m "feat(launcher): add Firewall rule removal and Coordinator.Uninstall orchestration"
```

---

### Task 3: Settings Uninstall UI (`settingsUninstallCard`) & Shell Wiring

**Files:**
- Modify: `apps/launcher/internal/ui/shell.go:322-327`
- Modify: `apps/launcher/internal/ui/settings.go:33-35,280-302` (append `matchesUninstallConfirm` & `settingsUninstallCard`)
- Modify: `apps/launcher/internal/ui/update_test.go:330-345`
- Test: `apps/launcher/internal/ui/uninstall_test.go`

**Interfaces:**
- Consumes: `(c *app.Coordinator) Uninstall(ctx context.Context, opts uninstall.Options) (uninstall.Result, error)`, `app.BackupStatus`, `app.UpdateStatus`, `DialogHooks.ConfirmAction`
- Produces:
  - Updated `SettingsView(coord *app.Coordinator, cfgSig *ui.Signal[config.Config], layoutSig *ui.Signal[workspace.Layout], backupSig *ui.Signal[app.BackupStatus], updateSig *ui.Signal[app.UpdateStatus], dialogs DialogHooks, openBackup func())`
  - `matchesUninstallConfirm(raw string) bool`

- [ ] **Step 1: Write failing UI tests in `apps/launcher/internal/ui/uninstall_test.go`**

Create `apps/launcher/internal/ui/uninstall_test.go`:

```go
package launcherui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/app"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/uninstall"
	"github.com/egoist/mygo/ui"
)

func TestMatchesUninstallConfirm(t *testing.T) {
	cases := []struct {
		in   string
		want bool
	}{
		{"XOA", true},
		{"xoa", true},
		{"  Xóa  ", true},
		{"XÓA", true},
		{"", false},
		{"XO", false},
		{"DELETE", false},
	}
	for _, tc := range cases {
		if got := matchesUninstallConfirm(tc.in); got != tc.want {
			t.Errorf("matchesUninstallConfirm(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestSettingsUninstallCard_KeepDataFlow(t *testing.T) {
	cfg := config.Default()
	dir := writeWorkspace(t, cfg)

	doneCh := make(chan uninstall.Result, 1)
	coord := app.NewCoordinator(app.HostHooks{
		ExeDir:  t.TempDir(),
		GetPref: func(string) (string, bool) { return dir, true },
		SetPref: func(string, string) error { return nil },
		OnUninstallComplete: func(res uninstall.Result) {
			doneCh <- res
		},
	})
	if err := coord.OpenExistingWorkspace(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = coord.Shutdown(context.Background()) })

	var confirmCalled bool
	var confirmTitle, confirmDetail string
	tt := ui.NewTester(func() {
		cfgSig := ui.NewSignal(coord.Config())
		layoutSig := ui.NewSignal(coord.Layout())
		backupSig := ui.NewSignal(coord.BackupStatus())
		updateSig := ui.NewSignal(coord.UpdateStatus())
		SettingsView(coord, cfgSig, layoutSig, backupSig, updateSig, DialogHooks{
			ConfirmAction: func(title, _, detail, _ string) bool {
				confirmCalled = true
				confirmTitle = title
				confirmDetail = detail
				return true
			},
		}, nil)
	}, 960, 1600)

	if !tt.HasText("Gỡ cài đặt Open POS") {
		t.Fatalf("expected uninstall card heading, texts=%q", tt.Texts())
	}
	if !tt.HasText("Giữ lại dữ liệu quán") {
		t.Fatalf("expected default keep-data notice, texts=%q", tt.Texts())
	}

	if err := tt.Click("Gỡ cài đặt"); err != nil {
		t.Fatalf("click uninstall: %v", err)
	}
	if !confirmCalled {
		t.Fatal("expected confirmation dialog before uninstalling")
	}
	if !strings.Contains(confirmTitle, "Gỡ cài đặt") || !strings.Contains(confirmDetail, dir) {
		t.Fatalf("unexpected confirm dialog: title=%q detail=%q", confirmTitle, confirmDetail)
	}

	select {
	case res := <-doneCh:
		if res.DeletedAllData {
			t.Fatal("expected DeletedAllData=false when checkbox left unchecked")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for uninstall completion")
	}

	if _, err := os.Stat(filepath.Join(dir, "launcher.json")); err != nil {
		t.Fatalf("expected launcher.json preserved in keep-data mode, err=%v", err)
	}
}

func TestSettingsUninstallCard_DeleteAllRequiresTypedConfirm(t *testing.T) {
	cfg := config.Default()
	dir := writeWorkspace(t, cfg)

	doneCh := make(chan uninstall.Result, 1)
	coord := app.NewCoordinator(app.HostHooks{
		ExeDir:  t.TempDir(),
		GetPref: func(string) (string, bool) { return dir, true },
		SetPref: func(string, string) error { return nil },
		OnUninstallComplete: func(res uninstall.Result) {
			doneCh <- res
		},
	})
	if err := coord.OpenExistingWorkspace(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = coord.Shutdown(context.Background()) })

	confirmCalls := 0
	tt := ui.NewTester(func() {
		cfgSig := ui.NewSignal(coord.Config())
		layoutSig := ui.NewSignal(coord.Layout())
		backupSig := ui.NewSignal(coord.BackupStatus())
		updateSig := ui.NewSignal(coord.UpdateStatus())
		SettingsView(coord, cfgSig, layoutSig, backupSig, updateSig, DialogHooks{
			ConfirmAction: func(_, _, _, _ string) bool {
				confirmCalls++
				return true
			},
		}, nil)
	}, 960, 1600)

	if err := tt.Click("Xóa toàn bộ dữ liệu (CSDL, ảnh, bản sao lưu và cấu hình)"); err != nil {
		t.Fatalf("check delete-all checkbox: %v", err)
	}
	if !tt.HasText("Cảnh báo: Xóa vĩnh viễn toàn bộ dữ liệu") {
		t.Fatalf("expected danger warning after checking delete-all, texts=%q", tt.Texts())
	}

	// Button must be disabled until XOA/XÓA is entered.
	_ = tt.Click("Xóa toàn bộ & Gỡ cài đặt")
	if confirmCalls != 0 {
		t.Fatal("button must remain disabled until XOA confirmation is entered")
	}

	if err := tt.Type("Xác nhận xóa dữ liệu", "xóa"); err != nil {
		t.Fatalf("type confirmation: %v", err)
	}
	if err := tt.Click("Xóa toàn bộ & Gỡ cài đặt"); err != nil {
		t.Fatalf("click delete-all uninstall button: %v", err)
	}
	if confirmCalls != 1 {
		t.Fatalf("expected 1 confirm call, got %d", confirmCalls)
	}

	select {
	case res := <-doneCh:
		if !res.DeletedAllData {
			t.Fatal("expected DeletedAllData=true")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for delete-all uninstall")
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("expected workspace directory removed, err=%v", err)
	}
}

func TestSettingsUninstallCard_CancelConfirmAborts(t *testing.T) {
	cfg := config.Default()
	dir := writeWorkspace(t, cfg)

	completed := false
	coord := app.NewCoordinator(app.HostHooks{
		ExeDir:  t.TempDir(),
		GetPref: func(string) (string, bool) { return dir, true },
		SetPref: func(string, string) error { return nil },
		OnUninstallComplete: func(uninstall.Result) {
			completed = true
		},
	})
	if err := coord.OpenExistingWorkspace(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = coord.Shutdown(context.Background()) })

	tt := ui.NewTester(func() {
		cfgSig := ui.NewSignal(coord.Config())
		layoutSig := ui.NewSignal(coord.Layout())
		backupSig := ui.NewSignal(coord.BackupStatus())
		updateSig := ui.NewSignal(coord.UpdateStatus())
		SettingsView(coord, cfgSig, layoutSig, backupSig, updateSig, DialogHooks{
			ConfirmAction: func(_, _, _, _ string) bool { return false },
		}, nil)
	}, 960, 1600)

	if err := tt.Click("Gỡ cài đặt"); err != nil {
		t.Fatalf("click uninstall: %v", err)
	}
	if completed {
		t.Fatal("expected uninstall not to run when user cancels confirmation")
	}
	if _, err := os.Stat(filepath.Join(dir, "launcher.json")); err != nil {
		t.Fatalf("expected workspace untouched on cancel, err=%v", err)
	}
}
```

- [ ] **Step 2: Run UI tests to verify they fail**

Run (in `apps/launcher`):
```powershell
$env:CGO_ENABLED="0"; go test -v ./internal/ui/...
```
Expected: FAIL — `SettingsView` signature mismatch & `matchesUninstallConfirm` undefined.

- [ ] **Step 3: Implement `settingsUninstallCard` in `settings.go` and wire `shell.go` + `update_test.go`**

In `apps/launcher/internal/ui/shell.go:324`, pass `statusSig`:
```go
SettingsView(coord, cfgSig, layoutSig, statusSig, updateSig, dialogs, func() { activeNav.Set("backup") })
```

In `apps/launcher/internal/ui/update_test.go:335`, pass `ui.NewSignal(coord.BackupStatus())` to `SettingsView(...)`.

In `apps/launcher/internal/ui/settings.go`:
1. Import `"github.com/Mirai3103/open-pos/apps/launcher/internal/uninstall"`.
2. Update signature of `SettingsView`:
   ```go
   func SettingsView(coord *app.Coordinator, cfgSig *ui.Signal[config.Config], layoutSig *ui.Signal[workspace.Layout], backupSig *ui.Signal[app.BackupStatus], updateSig *ui.Signal[app.UpdateStatus], dialogs DialogHooks, openBackup func()) {
   ```
3. Inside `SettingsView` after `"Vận hành nâng cao"` card, call:
   ```go
   settingsUninstallCard(coord, layoutSig, backupSig, updateSig, dialogs, c, func() bool { return alive })
   ```
4. Add `matchesUninstallConfirm` and `settingsUninstallCard`:

```go
func matchesUninstallConfirm(raw string) bool {
	s := strings.ToUpper(strings.TrimSpace(raw))
	return s == "XOA" || s == "XÓA"
}

func settingsUninstallCard(
	coord *app.Coordinator,
	layoutSig *ui.Signal[workspace.Layout],
	backupSig *ui.Signal[app.BackupStatus],
	updateSig *ui.Signal[app.UpdateStatus],
	dialogs DialogHooks,
	c *ui.Context,
	isAlive func() bool,
) {
	deleteAllData := ui.NewSignal(false)
	confirmText := ui.NewSignal("")
	uninstalling := ui.NewSignal(false)
	uninstallErr := ui.NewSignal("")

	ui.Watch(func() bool { return deleteAllData.Get() }, func(checked, _ bool) {
		uninstallErr.Set("")
		if !checked {
			confirmText.Set("")
		}
	})

	Card(func() {
		appName := brand.Current().AppName
		ui.Text("Gỡ cài đặt " + appName).Style(sectionHeadStyle)
		ui.Text("Dừng toàn bộ dịch vụ, tắt tự khởi động cùng Windows, gỡ quy tắc tường lửa (nếu có), dọn bộ cài chạy và tự xóa tệp Launcher sau khi thoát.").Style(mutedTextStyle)

		ui.Checkbox(deleteAllData, "Xóa toàn bộ dữ liệu (CSDL, ảnh, bản sao lưu và cấu hình)").Disabled(uninstalling)

		ui.Column().Style(
			s.Width(s.Fill),
			s.Padding(12),
			s.Radius(8),
			s.Background(s.Palette.Background),
			s.BorderWidth(1),
			s.Dynamic(func() s.Attr {
				if deleteAllData.Get() {
					return s.BorderColor(s.Palette.Danger)
				}
				return s.BorderColor(s.Palette.Border)
			}),
			s.Gap(6),
		).Children(func() {
			ui.Text(func() string {
				if deleteAllData.Get() {
					return "Cảnh báo: Xóa vĩnh viễn toàn bộ dữ liệu"
				}
				return "Giữ lại dữ liệu quán"
			}).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.Dynamic(func() s.Attr {
				if deleteAllData.Get() {
					return s.TextColor(s.Palette.Danger)
				}
				return s.TextColor(s.Palette.Text)
			}))

			ui.Text(func() string {
				root := valueOr(layoutSig.Get().Root, "—")
				if deleteAllData.Get() {
					return fmt.Sprintf("Toàn bộ CSDL, ảnh sản phẩm, bản sao lưu (.opbak) và cấu hình trong %s sẽ bị xóa vĩnh viễn và không thể khôi phục.", root)
				}
				return fmt.Sprintf("CSDL (pgdata), ảnh (media), bản sao lưu (backups), launcher.json và .env tại %s sẽ được giữ nguyên. Chỉ xóa bộ cài chạy (PostgreSQL 18, %s Server) và nhật ký.", root, appName)
			}).Style(mutedTextStyle, s.FontSize(12))

			ui.Show(deleteAllData.Get, func() {
				ui.Column().Style(s.Width(260), s.Gap(4), s.Padding(4, 0, 0, 0)).Children(func() {
					ui.Text("Nhập XOA để xác nhận xóa toàn bộ dữ liệu").Style(labelStyle)
					ui.TextInput(confirmText).Placeholder("XOA").Label("Xác nhận xóa dữ liệu").Disabled(uninstalling).Style(s.Width(s.Fill))
				})
			})
		})

		FieldError(uninstallErr.Get)

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
			ui.Show(uninstalling.Get, func() {
				ui.Text("Đang gỡ cài đặt...").Style(mutedTextStyle, s.FontSize(12))
			})
			ui.Box().Style(s.Grow(1))
			ui.Button(func() string {
				if deleteAllData.Get() {
					return "Xóa toàn bộ & Gỡ cài đặt"
				}
				return "Gỡ cài đặt"
			}).Style(s.Dynamic(func() s.Attr {
				return s.TextColor(s.Palette.Danger)
			})).Disabled(func() bool {
				if uninstalling.Get() {
					return true
				}
				bs := backupSig.Get()
				if bs.Job != "" || bs.Restoring {
					return true
				}
				us := updateSig.Get()
				if us.Applying || us.Staging {
					return true
				}
				if deleteAllData.Get() && !matchesUninstallConfirm(confirmText.Get()) {
					return true
				}
				return false
			}).OnClick(func() {
				if uninstalling.Peek() {
					return
				}
				delAll := deleteAllData.Peek()
				if delAll && !matchesUninstallConfirm(confirmText.Peek()) {
					return
				}
				root := coord.Layout().Root
				title := "Gỡ cài đặt " + appName
				msg := fmt.Sprintf("Gỡ cài đặt %s khỏi máy tính này?", appName)
				detail := fmt.Sprintf("Dịch vụ sẽ dừng, bộ cài chạy sẽ được xóa và tệp Launcher sẽ tự xóa sau khi thoát.\n\nDữ liệu quán tại %s vẫn được giữ lại.", root)
				action := "Gỡ cài đặt"
				if delAll {
					title = "Xóa toàn bộ dữ liệu & Gỡ cài đặt"
					msg = fmt.Sprintf("Xóa vĩnh viễn toàn bộ dữ liệu và gỡ cài đặt %s?", appName)
					detail = fmt.Sprintf("Hành động này không thể hoàn tác. Toàn bộ CSDL, ảnh, bản sao lưu (.opbak) và cấu hình trong %s sẽ bị xóa sạch, sau đó tệp Launcher sẽ tự xóa.", root)
					action = "Xóa toàn bộ & Gỡ cài đặt"
				}
				if !confirmAction(dialogs, title, msg, detail, action) {
					return
				}

				uninstallErr.Set("")
				uninstalling.Set(true)
				go func() {
					_, err := coord.Uninstall(context.Background(), uninstall.Options{DeleteAllData: delAll})
					c.Post(func() {
						if !isAlive() {
							return
						}
						if err != nil {
							uninstalling.Set(false)
							uninstallErr.Set(err.Error())
							c.AddToast(ui.Toast{Title: "Gỡ cài đặt thất bại", Description: err.Error(), Type: "error"})
						}
					})
				}()
			})
		})
	})
}
```

- [ ] **Step 4: Run UI tests and `mygo vet` to verify Task 3 passes**

Run (in `apps/launcher`):
```powershell
$env:CGO_ENABLED="0"; go tool mygo vet; go test -v -count=1 ./internal/ui/...
```
Expected: `mygo vet` PASS, all UI tests PASS (no untracked reads, no static effects, no owned writes).

- [ ] **Step 5: Commit Task 3**

```powershell
git add apps/launcher/internal/ui/shell.go apps/launcher/internal/ui/settings.go apps/launcher/internal/ui/update_test.go apps/launcher/internal/ui/uninstall_test.go
git commit -m "feat(launcher): add Uninstall card with delete-all checkbox and XOA confirmation in Settings"
```

---

### Task 4: `main.go` Host Integration, Post-Exit Self-Delete & Full Verification

**Files:**
- Modify: `apps/launcher/main.go:32-66` (and add `uninstallCompleteDeps` + `runUninstallComplete`)
- Modify: `apps/launcher/main_test.go`

**Interfaces:**
- Consumes: `uninstall.Result`, `uninstall.IsDevExecutable`, `uninstall.ResolveEmptyDirTarget`, `uninstall.ScheduleSelfDelete`, `preferences.Delete`, `preferences.Keys`
- Produces: Complete end-to-end wired `apps/launcher` binary

- [ ] **Step 1: Write failing tests in `apps/launcher/main_test.go`**

Append to `apps/launcher/main_test.go`:

```go
func TestRunUninstallComplete(t *testing.T) {
	t.Run("schedules self-delete for normal portable exe without empty dir", func(t *testing.T) {
		var order []string
		var gotExe, gotDir string
		runUninstallComplete(uninstall.Result{
			DataDir:        `E:\OpenPOS`,
			DeletedAllData: true,
		}, uninstallCompleteDeps{
			exePath:   `E:\Apps\open-pos-launcher.exe`,
			markQuit:  func() { order = append(order, "markQuit") },
			stopTray:  func() { order = append(order, "stopTray") },
			isDevExe:  uninstall.IsDevExecutable,
			selfDel:   func(exe, dir string) error { order = append(order, "selfDel"); gotExe, gotDir = exe, dir; return nil },
			doQuit:    func() { order = append(order, "quit") },
		})
		want := []string{"markQuit", "stopTray", "selfDel", "quit"}
		if len(order) != len(want) {
			t.Fatalf("order=%v, want %v", order, want)
		}
		for i := range want {
			if order[i] != want[i] {
				t.Fatalf("order=%v, want %v", order, want)
			}
		}
		if gotExe != `E:\Apps\open-pos-launcher.exe` || gotDir != "" {
			t.Fatalf("got exe=%q dir=%q", gotExe, gotDir)
		}
	})

	t.Run("portable sibling with delete-all passes empty dir target", func(t *testing.T) {
		var gotDir string
		runUninstallComplete(uninstall.Result{
			DataDir:        `E:\OpenPOS`,
			DeletedAllData: true,
			RemovedRoot:    false,
		}, uninstallCompleteDeps{
			exePath:  `E:\OpenPOS\open-pos-launcher.exe`,
			markQuit: func() {},
			stopTray: func() {},
			isDevExe: uninstall.IsDevExecutable,
			selfDel:  func(_, dir string) error { gotDir = dir; return nil },
			doQuit:   func() {},
		})
		if gotDir != `E:\OpenPOS` {
			t.Fatalf("expected empty dir target E:\\OpenPOS, got %q", gotDir)
		}
	})

	t.Run("skips self-delete for dev/test executable", func(t *testing.T) {
		calledSelfDel := false
		quit := false
		runUninstallComplete(uninstall.Result{
			DataDir:        `E:\OpenPOS`,
			DeletedAllData: false,
		}, uninstallCompleteDeps{
			exePath:  `C:\Users\dev\AppData\Local\Temp\go-build123\b001\exe\launcher.exe`,
			markQuit: func() {},
			stopTray: func() {},
			isDevExe: uninstall.IsDevExecutable,
			selfDel:  func(_, _ string) error { calledSelfDel = true; return nil },
			doQuit:   func() { quit = true },
		})
		if calledSelfDel {
			t.Fatal("must skip self-delete for dev executable")
		}
		if !quit {
			t.Fatal("expected app to quit even when self-delete is skipped")
		}
	})
}
```

- [ ] **Step 2: Run tests in root package to verify they fail**

Run (in `apps/launcher`):
```powershell
$env:CGO_ENABLED="0"; go test -v .
```
Expected: FAIL — `uninstallCompleteDeps`, `runUninstallComplete` undefined.

- [ ] **Step 3: Wire `main.go` and implement `runUninstallComplete`**

In `apps/launcher/main.go`:
1. Import `"github.com/Mirai3103/open-pos/apps/launcher/internal/uninstall"`.
2. Declare `var mainWin *mygo.Window`, `var tc *trayController`, `var explicitQuit atomic.Bool`, `var quitting atomic.Bool`, `var notifiedMinimize atomic.Bool` **before** `app.NewCoordinator(...)` so `OnUninstallComplete` can reference them cleanly.
3. Add hooks in `app.NewCoordinator(app.HostHooks{...})`:
   ```go
		DeletePref: func(key string) error {
			return preferences.Delete(key)
		},
		PrefKeys: func() []string {
			return preferences.Keys()
		},
		OnUninstallComplete: func(res uninstall.Result) {
			runUninstallComplete(res, uninstallCompleteDeps{
				exePath: exePath,
				markQuit: func() {
					explicitQuit.Store(true)
					quitting.Store(true)
				},
				stopTray: func() {
					if tc != nil {
						tc.Stop()
					}
				},
				isDevExe: uninstall.IsDevExecutable,
				selfDel:  uninstall.ScheduleSelfDelete,
				doQuit:   func() { mygo.App.Quit() },
			})
		},
   ```
4. Add `uninstallCompleteDeps` and `runUninstallComplete` at the bottom of `main.go`:
   ```go
   type uninstallCompleteDeps struct {
   	exePath  string
   	markQuit func()
   	stopTray func()
   	isDevExe func(string) bool
   	selfDel  func(exePath, removeDirIfEmpty string) error
   	doQuit   func()
   }

   func runUninstallComplete(res uninstall.Result, deps uninstallCompleteDeps) {
   	if deps.markQuit != nil {
   		deps.markQuit()
   	}
   	if deps.stopTray != nil {
   		deps.stopTray()
   	}
   	isDev := deps.isDevExe
   	if isDev == nil {
   		isDev = uninstall.IsDevExecutable
   	}
   	if deps.selfDel != nil && !isDev(deps.exePath) {
   		emptyDir := uninstall.ResolveEmptyDirTarget(deps.exePath, res)
   		if err := deps.selfDel(deps.exePath, emptyDir); err != nil {
   			slog.Warn("không thể lên lịch tự xóa tệp Launcher", "error", err)
   		}
   	}
   	if deps.doQuit != nil {
   		deps.doQuit()
   	}
   }
   ```

- [ ] **Step 4: Run full verification suite**

Run (in `apps/launcher`):
```powershell
$env:CGO_ENABLED="0"; go tool mygo vet; go vet ./...; go test -count=1 ./...; go test -tags e2e -count=1 .
```
Expected: ALL commands exit 0 and ALL packages PASS.

- [ ] **Step 5: Commit Task 4**

```powershell
git add apps/launcher/main.go apps/launcher/main_test.go
git commit -m "feat(launcher): wire uninstall preferences cleanup, clean quit, and post-exit self-delete"
```
