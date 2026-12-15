# Open POS Launcher — Phase L1 (Core Control Panel & Setup Wizard) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build Phase L1 of `apps/launcher` — a pure-Go Windows desktop launcher (MyGo v1.0 Native UI) providing a 4-step Setup Wizard, Hybrid PostgreSQL 18 + `open-pos.exe` provisioning, XAMPP-style service supervision, virtualized Live Logs, Local Access QR + Windows Firewall helper, System Tray, Auto-Start, and Settings ready for L2/L3 extensions.

**Architecture:** Split `apps/launcher` into pure-Go domain/runtime packages (`internal/workspace`, `internal/config`, `internal/provision`, `internal/sysnet`, `internal/bootstrap`, `internal/supervisor`, `internal/app`) completely decoupled from the retained-mode MyGo v1.0 Native UI layer (`internal/ui`) and desktop shell (`main.go`, `tray.go`). Define a `supervisor.ServiceManager` interface and versioned `launcher.json` schema (`schema_version: 1`) so L2 (Backup/Restore) and L3 (Updater + Windows Service) plug in without rewriting L1.

**Tech Stack:** Go `1.27.4` (`CGO_ENABLED=0`), `github.com/egoist/mygo v1.0.0-beta.13` (`ui`, `style`, `plugins/preferences`, `plugins/loading`, `plugins/automation`), `golang.org/x/sys/windows` (Windows Job Objects, `CREATE_NO_WINDOW`, `GetDiskFreeSpaceEx`, `ShellExecuteW`), `github.com/skip2/go-qrcode` (pure-Go QR PNG).

**Spec:** [`docs/superpowers/specs/2026-12-15-launcher-l1-core-design.md`](../specs/2026-12-15-launcher-l1-core-design.md)

## Global Constraints

- Platform & build: Windows `amd64`, pure Go (`CGO_ENABLED=0`), no WebView2, no Bun/Node frontend, no edits to `apps/server`, `apps/web`, `apps/guest`, or `apps/desktop`.
- Mandatory MyGo v1.0 rules (`apps/launcher/AGENTS.md` + `go tool mygo skills get maintenance`): retained signal-based UI (view runs once on mount); read signals only inside reactive bindings; never construct UI elements inside handlers/goroutines/globals; marshal all background goroutine state updates to the UI thread via `c.Post(func() { ... })` or `win.Update(...)`; every UI test asserts `len(tt.Untracked()) == 0`, `len(tt.StaticEffects()) == 0`, and `len(tt.OwnedWrites()) == 0`; `go tool mygo vet` must exit `0` with zero warnings.
- Visual & UX rules (`ui-ux-pro-max` + The MAY Coffee rebrand): Vietnamese UI; Light (Cream & Roast `#F7F2EA`/`#FFFDF9`/`#2B1810`/`#6B3A1E`) and Dark (Espresso `#1A110C`/`#241811`/`#F3E9DC`/`#D9A66B`) themes + warm semantic status tokens (≥ 4.5:1 contrast); zero emoji icons (monochrome SVG via `ui.Icon(ui.MustParseSVG(...))`); never convey status by color alone; one primary CTA per view; tabular/monospace metrics; progressive disclosure (`ui.Collapsible`) for advanced DB fields.
- Security & durability: never log `DATABASE_URL`, PostgreSQL password, or Manager PIN; PostgreSQL always binds strictly to `127.0.0.1`; DB password stored only in `<DataDir>/runtime/server/.env`, never in `launcher.json`; atomic writes (`.tmp` + `Sync` + rename) for `launcher.json` and `.env`; mandatory SHA256 verification and Zip Slip protection for downloads; Launcher runs non-elevated and invokes one-shot UAC (`ShellExecuteW("runas", "netsh", ...)`) only for Windows Firewall `profile=private`.
- Windows shell note: run commands in PowerShell (`;` instead of `&&`; verify `$LASTEXITCODE`).

---

## File Structure Map

| File | Responsibility |
| --- | --- |
| `apps/launcher/internal/workspace/workspace.go` | `<DataDir>` path layout, directory creation, existing-installation detection, pointer resolution |
| `apps/launcher/internal/workspace/disk_windows.go` / `disk_other.go` | Free disk space probe (`GetDiskFreeSpaceExW` on Windows) |
| `apps/launcher/internal/config/config.go` | Versioned `launcher.json` schema (L1 + reserved L2/L3 blocks), defaults, load/save |
| `apps/launcher/internal/config/atomic.go` | Crash-safe atomic file writer (`.tmp` + `Sync` + rename) |
| `apps/launcher/internal/config/env.go` | `crypto/rand` DB password generator, `.env` writer & password preserver, secret redactor |
| `apps/launcher/internal/provision/manifest.go` | Pinned EDB PostgreSQL 18.4-2 URL/SHA256 & GitHub repo config (`Mirai3103/open-pos`) |
| `apps/launcher/internal/provision/detect.go` | Hybrid discovery priority (installed → sibling beside exe → local override → online) |
| `apps/launcher/internal/provision/download.go` | Cancellable HTTP downloader with progress, SHA256 verification, `SHA256SUMS.txt` & GitHub Release parser |
| `apps/launcher/internal/provision/extract.go` | Zip Slip-safe extractor & atomic staging swap into `<DataDir>/runtime/` |
| `apps/launcher/internal/provision/provision.go` | High-level `ProvisionPostgres` and `ProvisionServer` orchestration + `--version` probes |
| `apps/launcher/internal/sysnet/lan.go` | Physical IPv4 LAN interface discovery filtering virtual adapters |
| `apps/launcher/internal/sysnet/port.go` | TCP port availability check & free port finder |
| `apps/launcher/internal/sysnet/qr.go` | Pure-Go Local Access QR PNG generator (`STAFF_LAN_URL` only) |
| `apps/launcher/internal/sysnet/firewall.go` / `firewall_windows.go` / `firewall_other.go` | Non-elevated `netsh` rule check & one-shot UAC `ShellExecuteW("runas", ...)` Private profile rule |
| `apps/launcher/internal/bootstrap/pg_init.go` | Idempotent `initdb` (`UTF8`, `builtin` `C.UTF-8`, `scram-sha-256`, temp `--pwfile`), `postgresql.conf`, `createdb` |
| `apps/launcher/internal/bootstrap/manager.go` | Manager input validation (matching `apps/server`) & `POST /api/v1/auth/bootstrap` client (`201`/`409`) |
| `apps/launcher/internal/supervisor/logbuf.go` | Thread-safe 1,000-line ring buffer, `10 MB × 5` rotating file writer, `slog` JSON log formatter, file tailer |
| `apps/launcher/internal/supervisor/types.go` | `ServiceManager` interface, `ServiceID`, `ServiceState`, `ServiceStatus`, `SystemSnapshot`, `CommandRunner` |
| `apps/launcher/internal/supervisor/job_windows.go` / `job_other.go` | Windows Job Object (`JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE`) & `CREATE_NO_WINDOW` proc attrs |
| `apps/launcher/internal/supervisor/postgres.go` | PostgreSQL `pg_ctl` start/adopt/stop (`-m fast` fallback `-m immediate`) & `pg_isready` health check |
| `apps/launcher/internal/supervisor/server.go` | `open-pos.exe` process spawn, Job Object attach, `/health` HTTP check, clean termination |
| `apps/launcher/internal/supervisor/supervisor.go` | `ProcessSupervisor` implementing `ServiceManager`, strict `StartAll`/`StopAll`, 5s health loop, backoff auto-restart |
| `apps/launcher/internal/app/state.go` | UI-facing immutable snapshots (`AppSnapshot`, `WizardDraft`, `SetupProgress`) |
| `apps/launcher/internal/app/wizard.go` | 6-stage idempotent Wizard execution pipeline with retry support |
| `apps/launcher/internal/app/coordinator.go` | Central orchestrator connecting core packages, preferences, host actions, and listeners |
| `apps/launcher/internal/ui/theme.go` | The MAY Coffee Light (Cream & Roast) & Dark (Espresso) `*ui.Theme` + semantic status tokens |
| `apps/launcher/internal/ui/icons.go` | Embedded monochrome SVG icons parsed with `ui.MustParseSVG` |
| `apps/launcher/internal/ui/components.go` | Shared retained-UI components (`Card`, `StatusBadge`, `SettingRow`, `FieldError`, `StepIndicator`) |
| `apps/launcher/internal/ui/wizard.go` | 4-step Setup Wizard Native UI view |
| `apps/launcher/internal/ui/overview.go` | Control Panel Overview view (Primary CTA, 2 Service Cards, Quick Actions) |
| `apps/launcher/internal/ui/logs.go` | Live Log Viewer (`ui.Segmented`, level filter, `ui.SearchField`, virtualized `ui.List.FollowEnd()`) |
| `apps/launcher/internal/ui/lan.go` | LAN & Local Access QR view (`ui.Image` QR, URL copy, Firewall card, NIC `ui.Select`) |
| `apps/launcher/internal/ui/settings.go` | Settings view (L1 active switches/network/theme/workspace + L2/L3 locked preview cards) |
| `apps/launcher/internal/ui/shell.go` | Root `AppView` (`ui.Themed`, Setup Wizard vs `ui.Sidebar` Control Panel + `ui.Toast`) |
| `apps/launcher/tray.go` | `mygo.NewTray` icon, dynamic tooltip, context menu actions |
| `apps/launcher/main.go` | Single-instance lock, `--autostart`, slog initialization, wiring, window lifecycle & clean shutdown |

---

### Task 1: Workspace Layout, Validation & Existing-Data Detection (`internal/workspace`)

**Files:**
- Create: `apps/launcher/internal/workspace/workspace.go`
- Create: `apps/launcher/internal/workspace/disk_windows.go`
- Create: `apps/launcher/internal/workspace/disk_other.go`
- Test: `apps/launcher/internal/workspace/workspace_test.go`

**Interfaces:**
- Consumes: standard library + `golang.org/x/sys/windows` (already in `apps/launcher/go.mod` as indirect; promote to direct).
- Produces:
  - `type Layout struct { Root, ConfigFile, RuntimeDir, TmpDir, PostgresDir, PostgresBinDir, ServerDir, ServerExe, ServerEnvFile, DataDir, PGDataDir, MediaDir, BackupsDir, LogsDir, LauncherLog, PostgresLog, ServerLog string }`
  - `func NewLayout(root string) Layout`
  - `func (l Layout) EnsureDirs() error`
  - `type ValidationResult struct { Valid bool; FreeBytes uint64; Error string; Warnings []string }`
  - `func ValidateTarget(dir string) ValidationResult`
  - `type Inspection struct { HasConfig, HasPGData, HasPostgresBin, HasServerExe bool; HasExistingInstallation bool }`
  - `func Inspect(dir string) Inspection`
  - `func ResolvePointer(exeDir string, getPref func(key string) (string, bool)) (dir string, portable bool)`

- [ ] **Step 1: Write the failing test**

Create `apps/launcher/internal/workspace/workspace_test.go`:
```go
package workspace

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNewLayoutAndEnsureDirs(t *testing.T) {
	root := filepath.Join(t.TempDir(), "OpenPOS")
	l := NewLayout(root)

	if err := l.EnsureDirs(); err != nil {
		t.Fatalf("EnsureDirs() error = %v", err)
	}

	for _, dir := range []string{
		l.Root, l.RuntimeDir, l.TmpDir, l.PostgresDir,
		l.ServerDir, l.DataDir, l.MediaDir, l.BackupsDir, l.LogsDir,
	} {
		info, err := os.Stat(dir)
		if err != nil || !info.IsDir() {
			t.Errorf("expected directory %s to exist, err=%v", dir, err)
		}
	}
	if l.ConfigFile != filepath.Join(root, "launcher.json") {
		t.Errorf("ConfigFile = %q", l.ConfigFile)
	}
	if l.ServerExe != filepath.Join(root, "runtime", "server", "open-pos.exe") {
		t.Errorf("ServerExe = %q", l.ServerExe)
	}
}

func TestValidateTarget_WritableAndRiskyPathWarning(t *testing.T) {
	okDir := filepath.Join(t.TempDir(), "CafeData")
	res := ValidateTarget(okDir)
	if !res.Valid {
		t.Fatalf("expected valid target, got err=%q", res.Error)
	}
	if res.FreeBytes == 0 {
		t.Errorf("expected FreeBytes > 0")
	}

	downloadsLike := filepath.Join(t.TempDir(), "Downloads", "OpenPOS")
	warnRes := ValidateTarget(downloadsLike)
	if !warnRes.Valid {
		t.Fatalf("expected Downloads path to be valid with warning, got err=%q", warnRes.Error)
	}
	if len(warnRes.Warnings) == 0 {
		t.Errorf("expected warning for path containing Downloads")
	}
}

func TestInspect_ExistingInstallation(t *testing.T) {
	root := t.TempDir()
	l := NewLayout(root)
	if err := l.EnsureDirs(); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(l.PGDataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(l.PGDataDir, "PG_VERSION"), []byte("18\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(l.ConfigFile, []byte(`{"schema_version":1}`), 0o644); err != nil {
		t.Fatal(err)
	}

	insp := Inspect(root)
	if !insp.HasConfig || !insp.HasPGData || !insp.HasExistingInstallation {
		t.Fatalf("unexpected inspection: %+v", insp)
	}
	if insp.HasPostgresBin || insp.HasServerExe {
		t.Errorf("expected binaries false before provisioning: %+v", insp)
	}
}

func TestResolvePointer_PortableOverridesPreference(t *testing.T) {
	exeDir := t.TempDir()
	prefDir := t.TempDir()

	// Without sibling launcher.json, falls back to preference.
	got, portable := ResolvePointer(exeDir, func(key string) (string, bool) {
		if key == PrefKeyDataDir {
			return prefDir, true
		}
		return "", false
	})
	if got != prefDir || portable {
		t.Fatalf("got (%q, %v), want (%q, false)", got, portable, prefDir)
	}

	// With sibling launcher.json, portable mode wins.
	if err := os.WriteFile(filepath.Join(exeDir, "launcher.json"), []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	got, portable = ResolvePointer(exeDir, func(string) (string, bool) { return prefDir, true })
	if got != exeDir || !portable {
		t.Fatalf("got (%q, %v), want (%q, true)", got, portable, exeDir)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `Push-Location apps/launcher; go test -v ./internal/workspace/...; Pop-Location`
Expected: FAIL — package/symbols undefined.

- [ ] **Step 3: Implement `workspace.go`, `disk_windows.go`, `disk_other.go`**

Create `apps/launcher/internal/workspace/disk_windows.go`:
```go
//go:build windows

package workspace

import (
	"fmt"
	"path/filepath"

	"golang.org/x/sys/windows"
)

func freeDiskSpace(dir string) (uint64, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return 0, err
	}
	ptr, err := windows.UTF16PtrFromString(abs)
	if err != nil {
		return 0, err
	}
	var freeBytesAvailable, totalBytes, totalFreeBytes uint64
	if err := windows.GetDiskFreeSpaceEx(ptr, &freeBytesAvailable, &totalBytes, &totalFreeBytes); err != nil {
		return 0, fmt.Errorf("GetDiskFreeSpaceEx(%s): %w", abs, err)
	}
	return freeBytesAvailable, nil
}
```

Create `apps/launcher/internal/workspace/disk_other.go`:
```go
//go:build !windows

package workspace

func freeDiskSpace(_ string) (uint64, error) {
	return 10 * 1024 * 1024 * 1024, nil
}
```

Create `apps/launcher/internal/workspace/workspace.go`:
```go
package workspace

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	PrefKeyDataDir      = "data_dir"
	DefaultWindowsDir   = `C:\OpenPOS`
	minRequiredFreeByte = 500 * 1024 * 1024
	warnLowFreeByte     = 2 * 1024 * 1024 * 1024
)

// Layout defines every managed file and directory inside a workspace <DataDir>.
type Layout struct {
	Root           string
	ConfigFile     string
	RuntimeDir     string
	TmpDir         string
	PostgresDir    string
	PostgresBinDir string
	ServerDir      string
	ServerExe      string
	ServerEnvFile  string
	DataDir        string
	PGDataDir      string
	MediaDir       string
	BackupsDir     string
	LogsDir        string
	LauncherLog    string
	PostgresLog    string
	ServerLog      string
}

func NewLayout(root string) Layout {
	clean := filepath.Clean(root)
	runtimeDir := filepath.Join(clean, "runtime")
	pgDir := filepath.Join(runtimeDir, "postgres")
	serverDir := filepath.Join(runtimeDir, "server")
	dataDir := filepath.Join(clean, "data")
	logsDir := filepath.Join(clean, "logs")

	return Layout{
		Root:           clean,
		ConfigFile:     filepath.Join(clean, "launcher.json"),
		RuntimeDir:     runtimeDir,
		TmpDir:         filepath.Join(runtimeDir, ".tmp"),
		PostgresDir:    pgDir,
		PostgresBinDir: filepath.Join(pgDir, "bin"),
		ServerDir:      serverDir,
		ServerExe:      filepath.Join(serverDir, "open-pos.exe"),
		ServerEnvFile:  filepath.Join(serverDir, ".env"),
		DataDir:        dataDir,
		PGDataDir:      filepath.Join(dataDir, "pgdata"),
		MediaDir:       filepath.Join(dataDir, "media"),
		BackupsDir:     filepath.Join(clean, "backups"),
		LogsDir:        logsDir,
		LauncherLog:    filepath.Join(logsDir, "launcher.log"),
		PostgresLog:    filepath.Join(logsDir, "postgres.log"),
		ServerLog:      filepath.Join(logsDir, "server.log"),
	}
}

func (l Layout) EnsureDirs() error {
	dirs := []string{
		l.Root,
		l.RuntimeDir,
		l.TmpDir,
		l.PostgresDir,
		l.ServerDir,
		l.DataDir,
		l.MediaDir,
		l.BackupsDir,
		l.LogsDir,
	}
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return fmt.Errorf("create workspace dir %s: %w", d, err)
		}
	}
	return nil
}

type ValidationResult struct {
	Valid     bool
	FreeBytes uint64
	Error     string
	Warnings  []string
}

func ValidateTarget(dir string) ValidationResult {
	trimmed := strings.TrimSpace(dir)
	if trimmed == "" {
		return ValidationResult{Error: "Vui lòng chọn thư mục dữ liệu."}
	}
	abs, err := filepath.Abs(trimmed)
	if err != nil {
		return ValidationResult{Error: fmt.Sprintf("Đường dẫn không hợp lệ: %v", err)}
	}

	probeDir := existingAncestor(abs)
	if probeDir == "" {
		return ValidationResult{Error: "Ổ đĩa hoặc thư mục cha không tồn tại."}
	}

	// Probe write permissions without leaving artifacts behind.
	targetExists := dirExists(abs)
	checkDir := probeDir
	if targetExists {
		checkDir = abs
	}
	if err := probeWritable(checkDir); err != nil {
		return ValidationResult{Error: fmt.Sprintf("Không có quyền ghi vào thư mục này: %v", err)}
	}

	freeBytes, err := freeDiskSpace(checkDir)
	if err != nil {
		return ValidationResult{Error: fmt.Sprintf("Không kiểm tra được dung lượng đĩa trống: %v", err)}
	}
	if freeBytes < minRequiredFreeByte {
		return ValidationResult{
			FreeBytes: freeBytes,
			Error:     "Dung lượng ổ đĩa trống dưới 500 MB. Vui lòng chọn ổ đĩa khác.",
		}
	}

	var warnings []string
	if freeBytes < warnLowFreeByte {
		warnings = append(warnings, "Ổ đĩa còn dưới 2 GB trống; nên chọn ổ đĩa rộng hơn cho dữ liệu quán.")
	}
	lower := strings.ToLower(abs)
	for _, risky := range []string{`\program files`, `\windows`, `\downloads`, `\temp`, `/downloads`, `/tmp`} {
		if strings.Contains(lower, risky) {
			warnings = append(warnings, "Không nên lưu dữ liệu quán trong Program Files, Windows, Downloads hoặc Temp.")
			break
		}
	}

	return ValidationResult{
		Valid:     true,
		FreeBytes: freeBytes,
		Warnings:  warnings,
	}
}

type Inspection struct {
	HasConfig               bool
	HasPGData               bool
	HasPostgresBin          bool
	HasServerExe            bool
	HasExistingInstallation bool
}

func Inspect(dir string) Inspection {
	l := NewLayout(dir)
	insp := Inspection{
		HasConfig:      fileExists(l.ConfigFile),
		HasPGData:      fileExists(filepath.Join(l.PGDataDir, "PG_VERSION")),
		HasPostgresBin: hasPostgresExecutables(l.PostgresBinDir),
		HasServerExe:   fileExists(l.ServerExe),
	}
	insp.HasExistingInstallation = insp.HasConfig && insp.HasPGData
	return insp
}

// ResolvePointer picks portable sibling launcher.json first, else preferences pointer.
func ResolvePointer(exeDir string, getPref func(key string) (string, bool)) (string, bool) {
	if exeDir != "" && fileExists(filepath.Join(exeDir, "launcher.json")) {
		return filepath.Clean(exeDir), true
	}
	if getPref != nil {
		if dir, ok := getPref(PrefKeyDataDir); ok && strings.TrimSpace(dir) != "" && dirExists(dir) {
			return filepath.Clean(dir), false
		}
	}
	return "", false
}

func hasPostgresExecutables(binDir string) bool {
	for _, name := range []string{"pg_ctl.exe", "initdb.exe", "postgres.exe", "pg_isready.exe", "createdb.exe"} {
		if !fileExists(filepath.Join(binDir, name)) {
			return false
		}
	}
	return true
}

func existingAncestor(path string) string {
	cur := filepath.Clean(path)
	for {
		if dirExists(cur) {
			return cur
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return ""
		}
		cur = parent
	}
}

func dirExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func probeWritable(dir string) error {
	f, err := os.CreateTemp(dir, ".openpos-write-probe-*")
	if err != nil {
		return err
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return nil
}
```

- [ ] **Step 4: Run tests and promote `golang.org/x/sys` in `go.mod`**

Run: `Push-Location apps/launcher; go mod tidy; go test -race -v ./internal/workspace/...; Pop-Location`
Expected: PASS (4 tests green, zero races).

- [ ] **Step 5: Commit**

```powershell
git add apps/launcher/go.mod apps/launcher/go.sum apps/launcher/internal/workspace/
git commit -m "feat(launcher): add workspace layout, validation, and pointer resolution"
```

---

### Task 2: Versioned Config, Atomic I/O & Server `.env` Generator (`internal/config`)

**Files:**
- Create: `apps/launcher/internal/config/atomic.go`
- Create: `apps/launcher/internal/config/config.go`
- Create: `apps/launcher/internal/config/env.go`
- Test: `apps/launcher/internal/config/config_test.go`

**Interfaces:**
- Consumes: standard library.
- Produces:
  - `const CurrentSchemaVersion = 1`
  - `type Config struct { SchemaVersion int; Postgres PostgresConfig; Server ServerConfig; Behavior BehaviorConfig; UI UIConfig; Backup BackupConfig; Update UpdateConfig; ServiceMode ServiceModeConfig }`
  - `func Default() Config`
  - `func Load(path string) (Config, error)`
  - `func Save(path string, cfg Config) error`
  - `func WriteFileAtomic(path string, data []byte, perm os.FileMode) error`
  - `func GenerateDBPassword() (string, error)`
  - `func ReadDBPassword(envPath string) (string, error)`
  - `func WriteServerEnv(envPath string, cfg Config, mediaDir string, dbPassword string) error`
  - `func StaffLANURL(cfg Config) string`
  - `func RedactSecrets(s string) string`

- [ ] **Step 1: Write the failing test**

Create `apps/launcher/internal/config/config_test.go`:
```go
package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSaveLoadRoundTrip_NoSecretsInLauncherJSON(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "launcher.json")

	cfg := Default()
	cfg.Server.Port = 8090
	cfg.Server.LANIP = "192.168.1.50"
	cfg.Behavior.OpenAtLogin = true
	cfg.UI.Theme = ThemeDark

	if err := Save(path, cfg); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if loaded.SchemaVersion != CurrentSchemaVersion || loaded.Server.Port != 8090 || loaded.UI.Theme != ThemeDark {
		t.Fatalf("round-trip mismatch: %+v", loaded)
	}
	raw, _ := os.ReadFile(path)
	if strings.Contains(strings.ToLower(string(raw)), "password") || strings.Contains(string(raw), "DATABASE_URL") {
		t.Errorf("launcher.json must not contain passwords or DATABASE_URL: %s", string(raw))
	}
}

func TestGenerateDBPasswordAndServerEnvRoundTrip(t *testing.T) {
	pw, err := GenerateDBPassword()
	if err != nil {
		t.Fatalf("GenerateDBPassword() error = %v", err)
	}
	if len(pw) != 32 {
		t.Fatalf("expected 32-char password, got len=%d", len(pw))
	}

	envPath := filepath.Join(t.TempDir(), ".env")
	cfg := Default()
	cfg.Postgres.Port = 5433
	cfg.Server.Port = 8088
	cfg.Server.LANEnabled = true
	cfg.Server.LANIP = "192.168.1.88"

	if err := WriteServerEnv(envPath, cfg, `C:\OpenPOS\data\media`, pw); err != nil {
		t.Fatalf("WriteServerEnv() error = %v", err)
	}
	gotPw, err := ReadDBPassword(envPath)
	if err != nil {
		t.Fatalf("ReadDBPassword() error = %v", err)
	}
	if gotPw != pw {
		t.Fatalf("ReadDBPassword() = %q, want %q", gotPw, pw)
	}
	raw, _ := os.ReadFile(envPath)
	text := string(raw)
	for _, want := range []string{
		"APP_ENV=production",
		"BIND_HOST=0.0.0.0",
		"PORT=8088",
		"STAFF_LAN_URL=http://192.168.1.88:8088",
		"CORS_ALLOWED_ORIGINS=",
	} {
		if !strings.Contains(text, want) {
			t.Errorf(".env missing %q:\n%s", want, text)
		}
	}

	// LAN disabled sets BIND_HOST=127.0.0.1 and empty STAFF_LAN_URL.
	cfg.Server.LANEnabled = false
	if err := WriteServerEnv(envPath, cfg, `C:\OpenPOS\data\media`, pw); err != nil {
		t.Fatal(err)
	}
	raw, _ = os.ReadFile(envPath)
	if !strings.Contains(string(raw), "BIND_HOST=127.0.0.1") || !strings.Contains(string(raw), "STAFF_LAN_URL=\n") {
		t.Errorf("unexpected LAN-disabled .env:\n%s", string(raw))
	}
}

func TestRedactSecrets(t *testing.T) {
	in := "failed connecting postgres://cafe_pos:SuperSecret123@127.0.0.1:5432/cafe_pos?sslmode=disable"
	out := RedactSecrets(in)
	if strings.Contains(out, "SuperSecret123") {
		t.Errorf("secret leaked: %q", out)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `Push-Location apps/launcher; go test -v ./internal/config/...; Pop-Location`
Expected: FAIL — package undefined.

- [ ] **Step 3: Implement `atomic.go`, `config.go`, `env.go`**

Create `apps/launcher/internal/config/atomic.go`:
```go
package config

import (
	"fmt"
	"os"
	"path/filepath"
)

// WriteFileAtomic writes data to a temp file in the same directory, syncs it,
// and atomically renames it over path.
func WriteFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("mkdir %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return fmt.Errorf("create temp in %s: %w", dir, err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod temp: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync temp: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("rename %s -> %s: %w", tmpName, path, err)
	}
	cleanup = false
	return nil
}
```

Create `apps/launcher/internal/config/config.go`:
```go
package config

import (
	"encoding/json"
	"fmt"
	"os"
)

const CurrentSchemaVersion = 1

const (
	ThemeSystem = "system"
	ThemeLight  = "light"
	ThemeDark   = "dark"
)

type Config struct {
	SchemaVersion int               `json:"schema_version"`
	Postgres      PostgresConfig    `json:"postgres"`
	Server        ServerConfig      `json:"server"`
	Behavior      BehaviorConfig    `json:"behavior"`
	UI            UIConfig          `json:"ui"`
	Backup        BackupConfig      `json:"backup"`       // Reserved for L2
	Update        UpdateConfig      `json:"update"`       // Reserved for L3
	ServiceMode   ServiceModeConfig `json:"service_mode"` // Reserved for L3
}

type PostgresConfig struct {
	Port     int    `json:"port"`
	User     string `json:"user"`
	Database string `json:"database"`
}

type ServerConfig struct {
	Port       int    `json:"port"`
	LANEnabled bool   `json:"lan_enabled"`
	LANIP      string `json:"lan_ip"`
}

type BehaviorConfig struct {
	OpenAtLogin           bool `json:"open_at_login"`
	AutoStartServices     bool `json:"auto_start_services"`
	MinimizeToTrayOnClose bool `json:"minimize_to_tray_on_close"`
	AutoRestartOnCrash    bool `json:"auto_restart_on_crash"`
}

type UIConfig struct {
	Theme string `json:"theme"`
}

type BackupConfig struct {
	AutoEnabled bool `json:"auto_enabled"`
}

type UpdateConfig struct {
	AutoCheck bool `json:"auto_check"`
	AutoApply bool `json:"auto_apply"`
}

type ServiceModeConfig struct {
	Enabled bool `json:"enabled"`
}

func Default() Config {
	return Config{
		SchemaVersion: CurrentSchemaVersion,
		Postgres: PostgresConfig{
			Port:     5432,
			User:     "cafe_pos",
			Database: "cafe_pos",
		},
		Server: ServerConfig{
			Port:       8080,
			LANEnabled: true,
		},
		Behavior: BehaviorConfig{
			OpenAtLogin:           false,
			AutoStartServices:     true,
			MinimizeToTrayOnClose: true,
			AutoRestartOnCrash:    true,
		},
		UI: UIConfig{
			Theme: ThemeSystem,
		},
	}
}

func (c Config) Validate() error {
	if c.Postgres.Port < 1 || c.Postgres.Port > 65535 {
		return fmt.Errorf("invalid postgres port: %d", c.Postgres.Port)
	}
	if c.Server.Port < 1 || c.Server.Port > 65535 {
		return fmt.Errorf("invalid server port: %d", c.Server.Port)
	}
	if c.Postgres.Port == c.Server.Port {
		return fmt.Errorf("postgres and server ports must differ (%d)", c.Server.Port)
	}
	if c.Postgres.User == "" || c.Postgres.Database == "" {
		return fmt.Errorf("postgres user and database are required")
	}
	switch c.UI.Theme {
	case "", ThemeSystem, ThemeLight, ThemeDark:
	default:
		return fmt.Errorf("invalid theme: %q", c.UI.Theme)
	}
	return nil
}

func Load(path string) (Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config %s: %w", path, err)
	}
	cfg := Default()
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse config %s: %w", path, err)
	}
	if cfg.SchemaVersion == 0 {
		cfg.SchemaVersion = CurrentSchemaVersion
	}
	if cfg.UI.Theme == "" {
		cfg.UI.Theme = ThemeSystem
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func Save(path string, cfg Config) error {
	if cfg.SchemaVersion == 0 {
		cfg.SchemaVersion = CurrentSchemaVersion
	}
	if cfg.UI.Theme == "" {
		cfg.UI.Theme = ThemeSystem
	}
	if err := cfg.Validate(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	data = append(data, '\n')
	return WriteFileAtomic(path, data, 0o644)
}
```

Create `apps/launcher/internal/config/env.go`:
```go
package config

import (
	"bufio"
	"crypto/rand"
	"fmt"
	"math/big"
	"net/url"
	"os"
	"regexp"
	"strings"
)

const passwordAlphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

var pgURLSecretRe = regexp.MustCompile(`postgres(?:ql)?://([^:@\s]+):([^@\s]+)@`)

// GenerateDBPassword creates a 32-character URL-safe alphanumeric secret.
func GenerateDBPassword() (string, error) {
	const length = 32
	var b strings.Builder
	b.Grow(length)
	max := big.NewInt(int64(len(passwordAlphabet)))
	for range length {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", fmt.Errorf("generate password: %w", err)
		}
		b.WriteByte(passwordAlphabet[n.Int64()])
	}
	return b.String(), nil
}

func StaffLANURL(cfg Config) string {
	if !cfg.Server.LANEnabled || strings.TrimSpace(cfg.Server.LANIP) == "" {
		return ""
	}
	return fmt.Sprintf("http://%s:%d", strings.TrimSpace(cfg.Server.LANIP), cfg.Server.Port)
}

func WriteServerEnv(envPath string, cfg Config, mediaDir string, dbPassword string) error {
	if dbPassword == "" {
		return fmt.Errorf("database password is required")
	}
	bindHost := "127.0.0.1"
	if cfg.Server.LANEnabled {
		bindHost = "0.0.0.0"
	}
	dsn := fmt.Sprintf(
		"postgres://%s:%s@127.0.0.1:%d/%s?sslmode=disable",
		url.UserPassword(cfg.Postgres.User, dbPassword).Username(),
		url.QueryEscape(dbPassword),
		cfg.Postgres.Port,
		cfg.Postgres.Database,
	)
	content := strings.Join([]string{
		"# Managed by Open POS Launcher — do not share this file.",
		"APP_ENV=production",
		"BIND_HOST=" + bindHost,
		fmt.Sprintf("PORT=%d", cfg.Server.Port),
		"DATABASE_URL=" + dsn,
		"MEDIA_DIR=" + mediaDir,
		"STAFF_LAN_URL=" + StaffLANURL(cfg),
		"CORS_ALLOWED_ORIGINS=",
		"",
	}, "\n")
	return WriteFileAtomic(envPath, []byte(content), 0o600)
}

// ReadDBPassword extracts the password from DATABASE_URL inside an existing .env file.
func ReadDBPassword(envPath string) (string, error) {
	f, err := os.Open(envPath)
	if err != nil {
		return "", fmt.Errorf("open env file: %w", err)
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "#") || line == "" {
			continue
		}
		if raw, ok := strings.CutPrefix(line, "DATABASE_URL="); ok {
			u, err := url.Parse(strings.Trim(raw, `"'`))
			if err != nil {
				return "", fmt.Errorf("parse DATABASE_URL: %w", err)
			}
			if u.User == nil {
				return "", fmt.Errorf("DATABASE_URL missing userinfo")
			}
			pw, ok := u.User.Password()
			if !ok || pw == "" {
				return "", fmt.Errorf("DATABASE_URL missing password")
			}
			if unescaped, err := url.QueryUnescape(pw); err == nil {
				return unescaped, nil
			}
			return pw, nil
		}
	}
	if err := sc.Err(); err != nil {
		return "", err
	}
	return "", fmt.Errorf("DATABASE_URL not found in %s", envPath)
}

// RedactSecrets masks credentials in PostgreSQL URLs before logging.
func RedactSecrets(s string) string {
	return pgURLSecretRe.ReplaceAllString(s, "postgres://$1:***@")
}
```

- [ ] **Step 4: Run tests to verify pass**

Run: `Push-Location apps/launcher; go test -race -v ./internal/config/...; Pop-Location`
Expected: PASS.

- [ ] **Step 5: Commit**

```powershell
git add apps/launcher/internal/config/
git commit -m "feat(launcher): add versioned config, atomic I/O, and server env writer"
```

---

### Task 3: Hybrid Provisioning — Local Detection, EDB PG 18 & GitHub Releases `open-pos.exe` (`internal/provision`)

**Files:**
- Create: `apps/launcher/internal/provision/manifest.go`
- Create: `apps/launcher/internal/provision/detect.go`
- Create: `apps/launcher/internal/provision/download.go`
- Create: `apps/launcher/internal/provision/extract.go`
- Create: `apps/launcher/internal/provision/provision.go`
- Test: `apps/launcher/internal/provision/provision_test.go`

**Interfaces:**
- Consumes: `internal/workspace.Layout`.
- Produces:
  - `var ErrChecksumMismatch = errors.New("checksum mismatch")`
  - `type SourceKind string` (`SourceInstalled`, `SourceSibling`, `SourceLocalOverride`, `SourceOnline`)
  - `type ComponentDetection struct { Kind SourceKind; LocalPath string; Detail string }`
  - `type Detection struct { Postgres ComponentDetection; Server ComponentDetection }`
  - `type Progress struct { Component string; Stage string; Downloaded int64; Total int64 }`
  - `func Detect(layout workspace.Layout, exeDir string) Detection`
  - `func ProvisionPostgres(ctx context.Context, client *http.Client, m Manifest, layout workspace.Layout, localOverride string, onProgress func(Progress)) error`
  - `func ProvisionServer(ctx context.Context, client *http.Client, m Manifest, layout workspace.Layout, localOverride string, onProgress func(Progress)) error`
  - `func ParsePGMajorVersion(output string) (int, error)`

- [ ] **Step 1: Verify exact live SHA256 for EnterpriseDB PostgreSQL `18.4-2` binary archive**

Run this one-shot command to compute the exact SHA256 of the verified live EDB archive (`337445815` bytes) and delete the temp file immediately:
```powershell
$tmp = Join-Path $env:TEMP "postgresql-18.4-2-windows-x64-binaries.zip"
curl.exe -L --fail --progress-bar -o $tmp "https://get.enterprisedb.com/postgresql/postgresql-18.4-2-windows-x64-binaries.zip"
if ($LASTEXITCODE -ne 0) { throw "download failed" }
(Get-Item $tmp).Length
(Get-FileHash -Path $tmp -Algorithm SHA256).Hash.ToLowerInvariant()
Remove-Item -Force $tmp
```
Record the printed 64-char hex digest into `DefaultManifest().PGSHA256` in Step 3.

- [ ] **Step 2: Write the failing test**

Create `apps/launcher/internal/provision/provision_test.go`:
```go
package provision

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

func buildTestZip(t *testing.T, files map[string]string) ([]byte, string) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(buf.Bytes())
	return buf.Bytes(), hex.EncodeToString(sum[:])
}

func TestExtractZipSafe_RejectsZipSlip(t *testing.T) {
	zipBytes, _ := buildTestZip(t, map[string]string{
		"../../evil.txt": "pwned",
	})
	zipPath := filepath.Join(t.TempDir(), "evil.zip")
	if err := os.WriteFile(zipPath, zipBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	err := ExtractZipSafe(zipPath, filepath.Join(t.TempDir(), "out"))
	if err == nil {
		t.Fatalf("expected Zip Slip error, got nil")
	}
}

func TestDownloadWithSHA256_VerifiesAndDeletesOnMismatch(t *testing.T) {
	payload := []byte("hello open-pos binary payload")
	sum := sha256.Sum256(payload)
	goodHash := hex.EncodeToString(sum[:])

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "29")
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	dest := filepath.Join(t.TempDir(), "file.part")
	if err := DownloadWithSHA256(context.Background(), srv.Client(), srv.URL, dest, goodHash, nil); err != nil {
		t.Fatalf("DownloadWithSHA256 good hash failed: %v", err)
	}

	badDest := filepath.Join(t.TempDir(), "bad.part")
	err := DownloadWithSHA256(context.Background(), srv.Client(), srv.URL, badDest, strings.Repeat("0", 64), nil)
	if !errors.Is(err, ErrChecksumMismatch) {
		t.Fatalf("expected ErrChecksumMismatch, got %v", err)
	}
	if _, statErr := os.Stat(badDest); !os.IsNotExist(statErr) {
		t.Errorf("expected bad .part file to be deleted")
	}
}

func TestParseSHA256SumsAndPGMajorVersion(t *testing.T) {
	sums := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa  open-pos_v1.0.0_windows_amd64.zip\n"
	got, err := ParseSHA256Sums(strings.NewReader(sums), "open-pos_v1.0.0_windows_amd64.zip")
	if err != nil || got != strings.Repeat("a", 64) {
		t.Fatalf("ParseSHA256Sums() = (%q, %v)", got, err)
	}

	major, err := ParsePGMajorVersion("postgres (PostgreSQL) 18.4")
	if err != nil || major != 18 {
		t.Fatalf("ParsePGMajorVersion() = (%d, %v)", major, err)
	}
}

func TestDetect_PrefersInstalledThenSiblingThenOnline(t *testing.T) {
	layout := workspace.NewLayout(t.TempDir())
	_ = layout.EnsureDirs()
	exeDir := t.TempDir()

	// Empty -> both online.
	det := Detect(layout, exeDir)
	if det.Postgres.Kind != SourceOnline || det.Server.Kind != SourceOnline {
		t.Fatalf("expected online fallback, got %+v", det)
	}

	// Sibling open-pos.exe -> detected as sibling.
	siblingServer := filepath.Join(exeDir, "open-pos.exe")
	_ = os.WriteFile(siblingServer, []byte("stub"), 0o755)
	det = Detect(layout, exeDir)
	if det.Server.Kind != SourceSibling || det.Server.LocalPath != siblingServer {
		t.Fatalf("expected server sibling, got %+v", det.Server)
	}
}
```

- [ ] **Step 3: Run test to verify it fails**

Run: `Push-Location apps/launcher; go test -v ./internal/provision/...; Pop-Location`
Expected: FAIL — package undefined.

- [ ] **Step 4: Implement `manifest.go`, `detect.go`, `download.go`, `extract.go`, `provision.go`**

Create `apps/launcher/internal/provision/manifest.go` (using the exact 64-char SHA256 printed in Step 1):
```go
package provision

type Manifest struct {
	PGVersion     string
	PGDownloadURL string
	PGSHA256      string
	GitHubAPIBase string
	GitHubOwner   string
	GitHubRepo    string
}

// DefaultManifest pins the official EnterpriseDB PostgreSQL 18 portable archive
// and the Open POS GitHub Releases repository.
func DefaultManifest() Manifest {
	return Manifest{
		PGVersion:     "18.4-2",
		PGDownloadURL: "https://get.enterprisedb.com/postgresql/postgresql-18.4-2-windows-x64-binaries.zip",
		PGSHA256:      "<PASTE_EXACT_64_HEX_FROM_STEP_1>",
		GitHubAPIBase: "https://api.github.com",
		GitHubOwner:   "Mirai3103",
		GitHubRepo:    "open-pos",
	}
}
```
*(Executor note: Step 1 produces the exact 64-char hex digest; replace `<PASTE_EXACT_64_HEX_FROM_STEP_1>` immediately in this step — never commit a placeholder string.)*

Create `apps/launcher/internal/provision/detect.go`:
```go
package provision

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

type SourceKind string

const (
	SourceInstalled     SourceKind = "installed"
	SourceSibling       SourceKind = "sibling"
	SourceLocalOverride SourceKind = "local"
	SourceOnline        SourceKind = "online"
)

type ComponentDetection struct {
	Kind      SourceKind
	LocalPath string
	Detail    string
}

type Detection struct {
	Postgres ComponentDetection
	Server   ComponentDetection
}

func Detect(layout workspace.Layout, exeDir string) Detection {
	insp := workspace.Inspect(layout.Root)
	var det Detection

	if insp.HasPostgresBin {
		det.Postgres = ComponentDetection{
			Kind:      SourceInstalled,
			LocalPath: layout.PostgresDir,
			Detail:    "Đã cài sẵn trong thư mục dữ liệu",
		}
	} else if sib := findSiblingPostgres(exeDir); sib != "" {
		det.Postgres = ComponentDetection{
			Kind:      SourceSibling,
			LocalPath: sib,
			Detail:    "Tìm thấy cạnh Launcher: " + filepath.Base(sib),
		}
	} else {
		det.Postgres = ComponentDetection{
			Kind:   SourceOnline,
			Detail: "Tải tự động PostgreSQL 18 (EnterpriseDB)",
		}
	}

	if insp.HasServerExe {
		det.Server = ComponentDetection{
			Kind:      SourceInstalled,
			LocalPath: layout.ServerExe,
			Detail:    "Đã cài sẵn trong thư mục dữ liệu",
		}
	} else if sib := findSiblingServer(exeDir); sib != "" {
		det.Server = ComponentDetection{
			Kind:      SourceSibling,
			LocalPath: sib,
			Detail:    "Tìm thấy cạnh Launcher: " + filepath.Base(sib),
		}
	} else {
		det.Server = ComponentDetection{
			Kind:   SourceOnline,
			Detail: "Tải bản mới nhất từ GitHub Releases",
		}
	}

	return det
}

func findSiblingPostgres(exeDir string) string {
	if exeDir == "" {
		return ""
	}
	if entries, err := os.ReadDir(exeDir); err == nil {
		for _, e := range entries {
			name := strings.ToLower(e.Name())
			if !e.IsDir() && strings.HasPrefix(name, "postgresql-18") && strings.HasSuffix(name, ".zip") {
				return filepath.Join(exeDir, e.Name())
			}
		}
	}
	pgDir := filepath.Join(exeDir, "postgres")
	if st, err := os.Stat(filepath.Join(pgDir, "bin", "pg_ctl.exe")); err == nil && !st.IsDir() {
		return pgDir
	}
	return ""
}

func findSiblingServer(exeDir string) string {
	if exeDir == "" {
		return ""
	}
	direct := filepath.Join(exeDir, "open-pos.exe")
	if st, err := os.Stat(direct); err == nil && !st.IsDir() {
		return direct
	}
	if entries, err := os.ReadDir(exeDir); err == nil {
		for _, e := range entries {
			name := strings.ToLower(e.Name())
			if !e.IsDir() && strings.HasPrefix(name, "open-pos_") && strings.HasSuffix(name, "_windows_amd64.zip") {
				return filepath.Join(exeDir, e.Name())
			}
		}
	}
	return ""
}
```

Create `apps/launcher/internal/provision/download.go`:
```go
package provision

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

var ErrChecksumMismatch = errors.New("sha256 checksum mismatch")

type Progress struct {
	Component  string
	Stage      string
	Downloaded int64
	Total      int64
}

func DownloadWithSHA256(
	ctx context.Context,
	client *http.Client,
	rawURL string,
	destPart string,
	expectedSHA256 string,
	onProgress func(downloaded, total int64),
) error {
	if client == nil {
		client = http.DefaultClient
	}
	if err := os.MkdirAll(filepath.Dir(destPart), 0o755); err != nil {
		return fmt.Errorf("mkdir download dir: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("User-Agent", "open-pos-launcher")

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("download %s: %w", rawURL, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: unexpected status %d", rawURL, resp.StatusCode)
	}

	f, err := os.Create(destPart)
	if err != nil {
		return fmt.Errorf("create part file: %w", err)
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(destPart)
		}
	}()

	h := sha256.New()
	mw := io.MultiWriter(f, h)
	buf := make([]byte, 64*1024)
	var downloaded int64
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := mw.Write(buf[:n]); werr != nil {
				_ = f.Close()
				return fmt.Errorf("write download: %w", werr)
			}
			downloaded += int64(n)
			if onProgress != nil {
				onProgress(downloaded, resp.ContentLength)
			}
		}
		if errors.Is(rerr, io.EOF) {
			break
		}
		if rerr != nil {
			_ = f.Close()
			return fmt.Errorf("read download stream: %w", rerr)
		}
	}
	if err := f.Close(); err != nil {
		return err
	}

	gotHash := strings.ToLower(hex.EncodeToString(h.Sum(nil)))
	wantHash := strings.ToLower(strings.TrimSpace(expectedSHA256))
	if wantHash == "" || gotHash != wantHash {
		return fmt.Errorf("%w: got %s want %s", ErrChecksumMismatch, gotHash, wantHash)
	}
	cleanup = false
	return nil
}

type ReleaseAsset struct {
	Version      string
	ArchiveName  string
	ArchiveURL   string
	ChecksumsURL string
}

func FetchLatestOpenPOSRelease(ctx context.Context, client *http.Client, m Manifest) (ReleaseAsset, error) {
	if client == nil {
		client = http.DefaultClient
	}
	endpoint := fmt.Sprintf("%s/repos/%s/%s/releases/latest", strings.TrimRight(m.GitHubAPIBase, "/"), m.GitHubOwner, m.GitHubRepo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return ReleaseAsset{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "open-pos-launcher")

	resp, err := client.Do(req)
	if err != nil {
		return ReleaseAsset{}, fmt.Errorf("fetch latest release: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return ReleaseAsset{}, fmt.Errorf("github releases returned HTTP %d", resp.StatusCode)
	}

	var payload struct {
		TagName string `json:"tag_name"`
		Assets  []struct {
			Name               string `json:"name"`
			BrowserDownloadURL string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return ReleaseAsset{}, fmt.Errorf("decode release json: %w", err)
	}

	out := ReleaseAsset{Version: payload.TagName}
	for _, a := range payload.Assets {
		if strings.HasPrefix(a.Name, "open-pos_") && strings.HasSuffix(a.Name, "_windows_amd64.zip") {
			out.ArchiveName = a.Name
			out.ArchiveURL = a.BrowserDownloadURL
		}
		if a.Name == "SHA256SUMS.txt" {
			out.ChecksumsURL = a.BrowserDownloadURL
		}
	}
	if out.ArchiveURL == "" || out.ChecksumsURL == "" {
		return ReleaseAsset{}, fmt.Errorf("release %s missing windows zip or SHA256SUMS.txt", payload.TagName)
	}
	return out, nil
}

func ParseSHA256Sums(r io.Reader, filename string) (string, error) {
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) >= 2 && strings.TrimPrefix(fields[1], "*") == filename {
			return strings.ToLower(fields[0]), nil
		}
	}
	if err := sc.Err(); err != nil {
		return "", err
	}
	return "", fmt.Errorf("checksum for %s not found in SHA256SUMS.txt", filename)
}
```

Create `apps/launcher/internal/provision/extract.go`:
```go
package provision

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// ExtractZipSafe extracts zipPath into destDir while blocking Zip Slip path traversal.
func ExtractZipSafe(zipPath, destDir string) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("open zip %s: %w", zipPath, err)
	}
	defer r.Close()

	cleanDest, err := filepath.Abs(destDir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(cleanDest, 0o755); err != nil {
		return err
	}

	for _, f := range r.File {
		target := filepath.Join(cleanDest, filepath.FromSlash(f.Name))
		rel, err := filepath.Rel(cleanDest, target)
		if err != nil || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
			return fmt.Errorf("zip entry escapes target directory: %s", f.Name)
		}

		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, f.Mode()|0o600)
		if err != nil {
			_ = rc.Close()
			return err
		}
		_, copyErr := io.Copy(out, rc)
		closeErr := out.Close()
		_ = rc.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}

func copyFile(src, dst string, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

func copyDir(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		return copyFile(path, target, 0o755)
	})
}
```

Create `apps/launcher/internal/provision/provision.go`:
```go
package provision

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

var pgVersionRe = regexp.MustCompile(`PostgreSQL\)\s+(\d+)`)

func ParsePGMajorVersion(output string) (int, error) {
	m := pgVersionRe.FindStringSubmatch(output)
	if len(m) < 2 {
		return 0, fmt.Errorf("cannot parse PostgreSQL version from %q", strings.TrimSpace(output))
	}
	return strconv.Atoi(m[1])
}

func verifyPostgresDir(ctx context.Context, pgDir string) error {
	exe := filepath.Join(pgDir, "bin", "postgres.exe")
	out, err := exec.CommandContext(ctx, exe, "--version").CombinedOutput()
	if err != nil {
		return fmt.Errorf("verify postgres.exe: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	major, err := ParsePGMajorVersion(string(out))
	if err != nil {
		return err
	}
	if major != 18 {
		return fmt.Errorf("yêu cầu PostgreSQL 18, nhưng tệp được chọn là phiên bản %d", major)
	}
	return nil
}

func verifyServerExe(ctx context.Context, serverExe string) error {
	out, err := exec.CommandContext(ctx, serverExe, "--version").CombinedOutput()
	if err != nil {
		return fmt.Errorf("verify open-pos.exe: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	if !strings.Contains(strings.ToLower(string(out)), "open-pos") {
		return fmt.Errorf("tệp không phải open-pos.exe hợp lệ: %s", strings.TrimSpace(string(out)))
	}
	return nil
}

func ProvisionPostgres(
	ctx context.Context,
	client *http.Client,
	m Manifest,
	layout workspace.Layout,
	localOverride string,
	onProgress func(Progress),
) error {
	if err := layout.EnsureDirs(); err != nil {
		return err
	}
	if workspace.Inspect(layout.Root).HasPostgresBin && localOverride == "" {
		return verifyPostgresDir(ctx, layout.PostgresDir)
	}

	stageDir := filepath.Join(layout.TmpDir, "postgres-stage")
	_ = os.RemoveAll(stageDir)
	defer os.RemoveAll(stageDir)

	var zipPath string
	if localOverride != "" {
		st, err := os.Stat(localOverride)
		if err != nil {
			return fmt.Errorf("local postgres path: %w", err)
		}
		if st.IsDir() {
			if onProgress != nil {
				onProgress(Progress{Component: "postgres", Stage: "Đang sao chép PostgreSQL 18..."})
			}
			if err := copyDir(localOverride, stageDir); err != nil {
				return err
			}
		} else {
			zipPath = localOverride
		}
	} else {
		part := filepath.Join(layout.TmpDir, "postgresql-18.zip.part")
		if onProgress != nil {
			onProgress(Progress{Component: "postgres", Stage: "Đang tải PostgreSQL 18 portable..."})
		}
		err := DownloadWithSHA256(ctx, client, m.PGDownloadURL, part, m.PGSHA256, func(d, tot int64) {
			if onProgress != nil {
				onProgress(Progress{Component: "postgres", Stage: "Đang tải PostgreSQL 18 portable...", Downloaded: d, Total: tot})
			}
		})
		if err != nil {
			return err
		}
		defer os.Remove(part)
		zipPath = part
	}

	if zipPath != "" {
		if onProgress != nil {
			onProgress(Progress{Component: "postgres", Stage: "Đang giải nén PostgreSQL 18..."})
		}
		if err := ExtractZipSafe(zipPath, stageDir); err != nil {
			return err
		}
	}

	// EDB archive unpacks into a top-level "pgsql/" directory.
	srcRoot := stageDir
	if st, err := os.Stat(filepath.Join(stageDir, "pgsql", "bin", "pg_ctl.exe")); err == nil && !st.IsDir() {
		srcRoot = filepath.Join(stageDir, "pgsql")
	}
	if err := verifyPostgresDir(ctx, srcRoot); err != nil {
		return err
	}
	_ = os.RemoveAll(layout.PostgresDir)
	return os.Rename(srcRoot, layout.PostgresDir)
}

func ProvisionServer(
	ctx context.Context,
	client *http.Client,
	m Manifest,
	layout workspace.Layout,
	localOverride string,
	onProgress func(Progress),
) error {
	if err := layout.EnsureDirs(); err != nil {
		return err
	}
	if workspace.Inspect(layout.Root).HasServerExe && localOverride == "" {
		return verifyServerExe(ctx, layout.ServerExe)
	}

	stageDir := filepath.Join(layout.TmpDir, "server-stage")
	_ = os.RemoveAll(stageDir)
	defer os.RemoveAll(stageDir)

	var candidateExe string
	if localOverride != "" && strings.HasSuffix(strings.ToLower(localOverride), ".exe") {
		candidateExe = filepath.Join(stageDir, "open-pos.exe")
		if err := copyFile(localOverride, candidateExe, 0o755); err != nil {
			return err
		}
	} else {
		zipPath := localOverride
		if zipPath == "" {
			if onProgress != nil {
				onProgress(Progress{Component: "server", Stage: "Đang kiểm tra phiên bản Open POS mới nhất..."})
			}
			rel, err := FetchLatestOpenPOSRelease(ctx, client, m)
			if err != nil {
				return err
			}
			sumsResp, err := httpGet(ctx, client, rel.ChecksumsURL)
			if err != nil {
				return err
			}
			defer sumsResp.Body.Close()
			wantHash, err := ParseSHA256Sums(sumsResp.Body, rel.ArchiveName)
			if err != nil {
				return err
			}
			part := filepath.Join(layout.TmpDir, rel.ArchiveName+".part")
			err = DownloadWithSHA256(ctx, client, rel.ArchiveURL, part, wantHash, func(d, tot int64) {
				if onProgress != nil {
					onProgress(Progress{Component: "server", Stage: "Đang tải Open POS " + rel.Version + "...", Downloaded: d, Total: tot})
				}
			})
			if err != nil {
				return err
			}
			defer os.Remove(part)
			zipPath = part
		}
		if onProgress != nil {
			onProgress(Progress{Component: "server", Stage: "Đang giải nén Open POS Server..."})
		}
		if err := ExtractZipSafe(zipPath, stageDir); err != nil {
			return err
		}
		candidateExe = filepath.Join(stageDir, "open-pos.exe")
	}

	if err := verifyServerExe(ctx, candidateExe); err != nil {
		return err
	}
	return copyFile(candidateExe, layout.ServerExe, 0o755)
}

func httpGet(ctx context.Context, client *http.Client, rawURL string) (*http.Response, error) {
	if client == nil {
		client = http.DefaultClient
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "open-pos-launcher")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("GET %s returned HTTP %d", rawURL, resp.StatusCode)
	}
	return resp, nil
}
```

- [ ] **Step 5: Run tests to verify pass**

Run: `Push-Location apps/launcher; go test -race -v ./internal/provision/...; Pop-Location`
Expected: PASS.

- [ ] **Step 6: Commit**

```powershell
git add apps/launcher/internal/provision/
git commit -m "feat(launcher): add hybrid provisioning with SHA256 verification and Zip Slip guard"
```

---

### Task 4: LAN Networking, Port Check, Pure-Go QR PNG & Windows Firewall (`internal/sysnet`)

**Files:**
- Modify: `apps/launcher/go.mod` (add `github.com/skip2/go-qrcode`)
- Create: `apps/launcher/internal/sysnet/lan.go`
- Create: `apps/launcher/internal/sysnet/port.go`
- Create: `apps/launcher/internal/sysnet/qr.go`
- Create: `apps/launcher/internal/sysnet/firewall.go`
- Create: `apps/launcher/internal/sysnet/firewall_windows.go`
- Create: `apps/launcher/internal/sysnet/firewall_other.go`
- Test: `apps/launcher/internal/sysnet/sysnet_test.go`

**Interfaces:**
- Consumes: standard library, `github.com/skip2/go-qrcode`, `golang.org/x/sys/windows`.
- Produces:
  - `type LANAdapter struct { Name string; IP string; Preferred bool }`
  - `func DiscoverLANIPs() ([]LANAdapter, error)`
  - `func IsVirtualAdapter(name string) bool`
  - `func IsTCPPortAvailable(host string, port int) bool`
  - `func FindAvailablePort(host string, preferred int) (int, error)`
  - `func GenerateLocalAccessQR(rawURL string, size int) ([]byte, error)`
  - `func FirewallRuleName(port int) string`
  - `func CheckFirewallRule(ctx context.Context, port int) (bool, error)`
  - `func OpenFirewallRuleElevated(port int) error`

- [ ] **Step 1: Add `github.com/skip2/go-qrcode` dependency**

Run: `Push-Location apps/launcher; go get github.com/skip2/go-qrcode@latest; Pop-Location`
Expected: `go.mod` updated cleanly.

- [ ] **Step 2: Write the failing test**

Create `apps/launcher/internal/sysnet/sysnet_test.go`:
```go
package sysnet

import (
	"bytes"
	"image/png"
	"net"
	"testing"
)

func TestIsVirtualAdapter(t *testing.T) {
	if !IsVirtualAdapter("vEthernet (WSL)") || !IsVirtualAdapter("DockerNAT") || !IsVirtualAdapter("Tailscale") {
		t.Errorf("expected virtual adapters to be detected")
	}
	if IsVirtualAdapter("Wi-Fi") || IsVirtualAdapter("Ethernet") {
		t.Errorf("physical adapters must not be flagged virtual")
	}
}

func TestIsTCPPortAvailable(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	busyPort := ln.Addr().(*net.TCPAddr).Port
	if IsTCPPortAvailable("127.0.0.1", busyPort) {
		t.Errorf("expected busy port %d to be unavailable", busyPort)
	}
	freePort, err := FindAvailablePort("127.0.0.1", busyPort)
	if err != nil || freePort == busyPort {
		t.Fatalf("FindAvailablePort(%d) = (%d, %v)", busyPort, freePort, err)
	}
}

func TestGenerateLocalAccessQR_ValidatesURLAndProducesPNG(t *testing.T) {
	// Rejects URL with credentials or query string per CONTEXT.md Local Access QR rule.
	if _, err := GenerateLocalAccessQR("http://user:pass@192.168.1.50:8080", 256); err == nil {
		t.Errorf("expected error for URL with userinfo")
	}
	if _, err := GenerateLocalAccessQR("http://192.168.1.50:8080?token=abc", 256); err == nil {
		t.Errorf("expected error for URL with query string")
	}

	pngBytes, err := GenerateLocalAccessQR("http://192.168.1.50:8080", 256)
	if err != nil {
		t.Fatalf("GenerateLocalAccessQR error = %v", err)
	}
	img, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		t.Fatalf("invalid PNG output: %v", err)
	}
	if img.Bounds().Dx() != 256 || img.Bounds().Dy() != 256 {
		t.Errorf("unexpected QR dimensions: %v", img.Bounds())
	}
}

func TestParseFirewallShowOutput(t *testing.T) {
	if !ParseFirewallShowOutput("Rule Name: Open POS Server (TCP 8080)\nEnabled: Yes\n", 8080) {
		t.Errorf("expected matching rule to parse true")
	}
	if ParseFirewallShowOutput("No rules match the specified criteria.", 8080) {
		t.Errorf("expected missing rule to parse false")
	}
}
```

- [ ] **Step 3: Run test to verify it fails**

Run: `Push-Location apps/launcher; go test -v ./internal/sysnet/...; Pop-Location`
Expected: FAIL — package undefined.

- [ ] **Step 4: Implement `lan.go`, `port.go`, `qr.go`, `firewall*.go`**

Create `apps/launcher/internal/sysnet/lan.go`:
```go
package sysnet

import (
	"net"
	"net/netip"
	"sort"
	"strings"
)

type LANAdapter struct {
	Name      string
	IP        string
	Preferred bool
}

var virtualKeywords = []string{
	"vethernet", "hyper-v", "wsl", "docker", "vmware", "virtualbox",
	"tailscale", "zerotier", "wireguard", "loopback", "bluetooth", "hamachi",
}

func IsVirtualAdapter(name string) bool {
	lower := strings.ToLower(name)
	for _, kw := range virtualKeywords {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	return false
}

func DiscoverLANIPs() ([]LANAdapter, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	var out []LANAdapter
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		virtual := IsVirtualAdapter(iface.Name)
		for _, a := range addrs {
			ipNet, ok := a.(*net.IPNet)
			if !ok || ipNet.IP == nil {
				continue
			}
			v4 := ipNet.IP.To4()
			if v4 == nil {
				continue
			}
			addr, ok := netip.AddrFromSlice(v4)
			if !ok || addr.IsLoopback() || addr.IsLinkLocalUnicast() {
				continue
			}
			out = append(out, LANAdapter{
				Name:      iface.Name,
				IP:        addr.String(),
				Preferred: !virtual && addr.IsPrivate(),
			})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Preferred != out[j].Preferred {
			return out[i].Preferred
		}
		return out[i].IP < out[j].IP
	})
	return out, nil
}
```

Create `apps/launcher/internal/sysnet/port.go`:
```go
package sysnet

import (
	"fmt"
	"net"
	"strconv"
)

func IsTCPPortAvailable(host string, port int) bool {
	if port < 1 || port > 65535 {
		return false
	}
	ln, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		return false
	}
	_ = ln.Close()
	return true
}

func FindAvailablePort(host string, preferred int) (int, error) {
	for offset := range 50 {
		candidate := preferred + offset
		if candidate > 65535 {
			break
		}
		if IsTCPPortAvailable(host, candidate) {
			return candidate, nil
		}
	}
	return 0, fmt.Errorf("no free TCP port found near %d", preferred)
}
```

Create `apps/launcher/internal/sysnet/qr.go`:
```go
package sysnet

import (
	"fmt"
	"net/url"
	"strings"

	qrcode "github.com/skip2/go-qrcode"
)

// GenerateLocalAccessQR encodes only a clean staff-LAN URL (no credentials, query, or fragment).
func GenerateLocalAccessQR(rawURL string, size int) ([]byte, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return nil, fmt.Errorf("invalid LAN URL: %w", err)
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("LAN URL must use http:// or https:// with a host")
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, fmt.Errorf("Local Access QR must not carry credentials, query string, or fragment")
	}
	clean := strings.TrimRight(u.String(), "/")
	if size <= 0 {
		size = 256
	}
	return qrcode.Encode(clean, qrcode.Medium, size)
}
```

Create `apps/launcher/internal/sysnet/firewall.go`:
```go
package sysnet

import (
	"fmt"
	"strings"
)

func FirewallRuleName(port int) string {
	return fmt.Sprintf("Open POS Server (TCP %d)", port)
}

func ParseFirewallShowOutput(out string, port int) bool {
	return strings.Contains(out, FirewallRuleName(port))
}
```

Create `apps/launcher/internal/sysnet/firewall_windows.go`:
```go
//go:build windows

package sysnet

import (
	"context"
	"fmt"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

func CheckFirewallRule(ctx context.Context, port int) (bool, error) {
	cmd := exec.CommandContext(ctx, "netsh", "advfirewall", "firewall", "show", "rule", "name="+FirewallRuleName(port))
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	out, err := cmd.CombinedOutput()
	if ParseFirewallShowOutput(string(out), port) {
		return true, nil
	}
	if err != nil {
		return false, nil
	}
	return false, nil
}

// OpenFirewallRuleElevated invokes a one-shot UAC prompt to add a Private-profile TCP inbound rule.
func OpenFirewallRuleElevated(port int) error {
	args := fmt.Sprintf(
		`advfirewall firewall add rule name="%s" dir=in action=allow protocol=TCP localport=%d profile=private`,
		FirewallRuleName(port), port,
	)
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

Create `apps/launcher/internal/sysnet/firewall_other.go`:
```go
//go:build !windows

package sysnet

import "context"

func CheckFirewallRule(_ context.Context, _ int) (bool, error) { return false, nil }
func OpenFirewallRuleElevated(_ int) error                     { return nil }
```

- [ ] **Step 5: Run tests to verify pass**

Run: `Push-Location apps/launcher; go test -race -v ./internal/sysnet/...; Pop-Location`
Expected: PASS.

- [ ] **Step 6: Commit**

```powershell
git add apps/launcher/go.mod apps/launcher/go.sum apps/launcher/internal/sysnet/
git commit -m "feat(launcher): add LAN discovery, port check, QR generator, and firewall helper"
```

---

### Task 5: PostgreSQL 18 Cluster Init & First Manager Bootstrap (`internal/bootstrap`)

**Files:**
- Create: `apps/launcher/internal/bootstrap/pg_init.go`
- Create: `apps/launcher/internal/bootstrap/manager.go`
- Test: `apps/launcher/internal/bootstrap/bootstrap_test.go`

**Interfaces:**
- Consumes: `internal/workspace.Layout`.
- Produces:
  - `type CmdRunner func(ctx context.Context, name string, args []string, env []string) ([]byte, error)`
  - `func InitPostgresCluster(ctx context.Context, run CmdRunner, layout workspace.Layout, pgPort int, dbUser, dbPassword string) error`
  - `func EnsureDatabase(ctx context.Context, run CmdRunner, layout workspace.Layout, pgPort int, dbUser, dbPassword, dbName string) error`
  - `type ManagerInput struct { DisplayName, LoginCode, Pin, ConfirmPin string }`
  - `type FieldErrors map[string]string`
  - `func ValidateManagerInput(in ManagerInput) FieldErrors`
  - `func BootstrapManager(ctx context.Context, client *http.Client, baseURL string, in ManagerInput) error`

- [ ] **Step 1: Write the failing test**

Create `apps/launcher/internal/bootstrap/bootstrap_test.go`:
```go
package bootstrap

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

func TestInitPostgresCluster_IdempotentAndCleansPwFile(t *testing.T) {
	layout := workspace.NewLayout(t.TempDir())
	_ = layout.EnsureDirs()

	var capturedArgs []string
	var pwFileObserved string
	runner := func(_ context.Context, name string, args []string, _ []string) ([]byte, error) {
		capturedArgs = append([]string(nil), args...)
		for _, a := range args {
			if p, ok := strings.CutPrefix(a, "--pwfile="); ok {
				pwFileObserved = p
				raw, err := os.ReadFile(p)
				if err != nil || string(raw) != "secretpw" {
					t.Errorf("unexpected pwfile content: %q err=%v", string(raw), err)
				}
			}
		}
		_ = os.MkdirAll(layout.PGDataDir, 0o755)
		_ = os.WriteFile(filepath.Join(layout.PGDataDir, "PG_VERSION"), []byte("18\n"), 0o644)
		_ = os.WriteFile(filepath.Join(layout.PGDataDir, "postgresql.conf"), []byte("# base\n"), 0o644)
		return []byte("ok"), nil
	}

	if err := InitPostgresCluster(context.Background(), runner, layout, 5439, "cafe_pos", "secretpw"); err != nil {
		t.Fatalf("InitPostgresCluster error = %v", err)
	}
	if !slices.Contains(capturedArgs, "--locale-provider=builtin") || !slices.Contains(capturedArgs, "--auth=scram-sha-256") {
		t.Errorf("missing expected PG 18 initdb flags: %v", capturedArgs)
	}
	if pwFileObserved == "" {
		t.Fatalf("expected --pwfile argument")
	}
	if _, err := os.Stat(pwFileObserved); !os.IsNotExist(err) {
		t.Errorf("temp pwfile was not deleted: %s", pwFileObserved)
	}
	conf, _ := os.ReadFile(filepath.Join(layout.PGDataDir, "postgresql.conf"))
	if !strings.Contains(string(conf), "listen_addresses = '127.0.0.1'") || !strings.Contains(string(conf), "port = 5439") {
		t.Errorf("unexpected postgresql.conf:\n%s", string(conf))
	}

	// Second call skips initdb because PG_VERSION already exists.
	called := false
	err := InitPostgresCluster(context.Background(), func(context.Context, string, []string, []string) ([]byte, error) {
		called = true
		return nil, nil
	}, layout, 5439, "cafe_pos", "secretpw")
	if err != nil || called {
		t.Fatalf("expected idempotent skip, called=%v err=%v", called, err)
	}
}

func TestValidateManagerInputAndBootstrapHTTP(t *testing.T) {
	errs := ValidateManagerInput(ManagerInput{DisplayName: "A", LoginCode: "x!", Pin: "12a4", ConfirmPin: "9999"})
	if len(errs) != 4 {
		t.Fatalf("expected 4 field errors, got %+v", errs)
	}

	valid := ManagerInput{DisplayName: "Quản lý quán", LoginCode: "MGR01", Pin: "123456", ConfirmPin: "123456"}
	if errs := ValidateManagerInput(valid); len(errs) != 0 {
		t.Fatalf("unexpected validation errors: %+v", errs)
	}

	var status int = http.StatusCreated
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/auth/bootstrap" || r.Method != http.MethodPost {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["login_code"] != "MGR01" || body["pin"] != "123456" {
			t.Errorf("unexpected payload: %+v", body)
		}
		w.WriteHeader(status)
	}))
	defer srv.Close()

	if err := BootstrapManager(context.Background(), srv.Client(), srv.URL, valid); err != nil {
		t.Fatalf("201 bootstrap failed: %v", err)
	}
	status = http.StatusConflict
	if err := BootstrapManager(context.Background(), srv.Client(), srv.URL, valid); err != nil {
		t.Fatalf("409 idempotent bootstrap failed: %v", err)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `Push-Location apps/launcher; go test -v ./internal/bootstrap/...; Pop-Location`
Expected: FAIL — package undefined.

- [ ] **Step 3: Implement `pg_init.go` and `manager.go`**

Create `apps/launcher/internal/bootstrap/pg_init.go`:
```go
package bootstrap

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

type CmdRunner func(ctx context.Context, name string, args []string, env []string) ([]byte, error)

func InitPostgresCluster(
	ctx context.Context,
	run CmdRunner,
	layout workspace.Layout,
	pgPort int,
	dbUser, dbPassword string,
) error {
	if _, err := os.Stat(filepath.Join(layout.PGDataDir, "PG_VERSION")); err == nil {
		return nil // Already initialized.
	}
	if err := os.MkdirAll(layout.TmpDir, 0o755); err != nil {
		return err
	}

	pwFile, err := os.CreateTemp(layout.TmpDir, "pgpw-*")
	if err != nil {
		return fmt.Errorf("create temp pwfile: %w", err)
	}
	pwPath := pwFile.Name()
	defer os.Remove(pwPath)

	if err := pwFile.Chmod(0o600); err != nil {
		_ = pwFile.Close()
		return err
	}
	if _, err := pwFile.WriteString(dbPassword); err != nil {
		_ = pwFile.Close()
		return err
	}
	if err := pwFile.Close(); err != nil {
		return err
	}

	initdbExe := filepath.Join(layout.PostgresBinDir, "initdb.exe")
	args := []string{
		"-D", layout.PGDataDir,
		"-U", dbUser,
		"--pwfile=" + pwPath,
		"--encoding=UTF8",
		"--locale-provider=builtin",
		"--builtin-locale=C.UTF-8",
		"--auth=scram-sha-256",
	}
	if out, err := run(ctx, initdbExe, args, nil); err != nil {
		return fmt.Errorf("initdb failed: %w (%s)", err, strings.TrimSpace(string(out)))
	}

	confPath := filepath.Join(layout.PGDataDir, "postgresql.conf")
	f, err := os.OpenFile(confPath, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("open postgresql.conf: %w", err)
	}
	defer f.Close()

	managed := fmt.Sprintf("\n# Managed by Open POS Launcher\nlisten_addresses = '127.0.0.1'\nport = %d\n", pgPort)
	if _, err := f.WriteString(managed); err != nil {
		return fmt.Errorf("write postgresql.conf: %w", err)
	}
	return nil
}

func EnsureDatabase(
	ctx context.Context,
	run CmdRunner,
	layout workspace.Layout,
	pgPort int,
	dbUser, dbPassword, dbName string,
) error {
	createdbExe := filepath.Join(layout.PostgresBinDir, "createdb.exe")
	args := []string{
		"-h", "127.0.0.1",
		"-p", strconv.Itoa(pgPort),
		"-U", dbUser,
		dbName,
	}
	env := append(os.Environ(), "PGPASSWORD="+dbPassword)
	out, err := run(ctx, createdbExe, args, env)
	if err != nil {
		if strings.Contains(strings.ToLower(string(out)), "already exists") {
			return nil
		}
		return fmt.Errorf("createdb %s failed: %w (%s)", dbName, err, strings.TrimSpace(string(out)))
	}
	return nil
}
```

Create `apps/launcher/internal/bootstrap/manager.go`:
```go
package bootstrap

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"unicode"
)

type ManagerInput struct {
	DisplayName string
	LoginCode   string
	Pin         string
	ConfirmPin  string
}

type FieldErrors map[string]string

func ValidateManagerInput(in ManagerInput) FieldErrors {
	errs := FieldErrors{}

	name := strings.TrimSpace(in.DisplayName)
	nameRunes := len([]rune(name))
	if nameRunes < 2 || nameRunes > 120 {
		errs["display_name"] = "Tên hiển thị phải từ 2 đến 120 ký tự."
	}

	code := strings.TrimSpace(in.LoginCode)
	codeRunes := []rune(code)
	if len(codeRunes) < 2 || len(codeRunes) > 24 || !isAlphanumUnicode(codeRunes) {
		errs["login_code"] = "Mã đăng nhập từ 2–24 ký tự, chỉ gồm chữ và số."
	}

	if len(in.Pin) < 4 || len(in.Pin) > 8 || !isASCIIOnlyDigits(in.Pin) {
		errs["pin"] = "Mã PIN phải gồm từ 4 đến 8 chữ số."
	}

	if in.ConfirmPin != in.Pin {
		errs["confirm_pin"] = "Mã PIN xác nhận không khớp."
	}
	return errs
}

func BootstrapManager(ctx context.Context, client *http.Client, baseURL string, in ManagerInput) error {
	if errs := ValidateManagerInput(in); len(errs) > 0 {
		return fmt.Errorf("thông tin quản lý không hợp lệ")
	}
	if client == nil {
		client = http.DefaultClient
	}
	payload := map[string]string{
		"display_name": strings.TrimSpace(in.DisplayName),
		"login_code":   strings.TrimSpace(in.LoginCode),
		"pin":          in.Pin,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	endpoint := strings.TrimRight(baseURL, "/") + "/api/v1/auth/bootstrap"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("call auth bootstrap: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusCreated || resp.StatusCode == http.StatusConflict {
		return nil
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	return fmt.Errorf("tạo tài khoản quản lý thất bại (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(raw)))
}

func isAlphanumUnicode(rs []rune) bool {
	for _, r := range rs {
		if !unicode.IsLetter(r) && !unicode.IsNumber(r) {
			return false
		}
	}
	return true
}

func isASCIIOnlyDigits(s string) bool {
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
```

- [ ] **Step 4: Run tests to verify pass**

Run: `Push-Location apps/launcher; go test -race -v ./internal/bootstrap/...; Pop-Location`
Expected: PASS.

- [ ] **Step 5: Commit**

```powershell
git add apps/launcher/internal/bootstrap/
git commit -m "feat(launcher): add PostgreSQL 18 initdb and first manager bootstrap client"
```

---

### Task 6: Ring-Buffer Logging, Size Rotation & `slog` JSON Formatter (`internal/supervisor/logbuf.go`)

**Files:**
- Create: `apps/launcher/internal/supervisor/logbuf.go`
- Test: `apps/launcher/internal/supervisor/logbuf_test.go`

**Interfaces:**
- Consumes: `internal/config.RedactSecrets`.
- Produces:
  - `type LogLevel string` (`LevelInfo`, `LevelWarn`, `LevelError`)
  - `type LogEntry struct { ID uint64; Timestamp string; Level LogLevel; Message string; Raw string }`
  - `type LogReader interface { Entries() []LogEntry; Subscribe(fn func()) (unsubscribe func()); Clear() }`
  - `type LogBuffer struct { ... }` (`NewLogBuffer(capacity int, sink io.Writer)`, `AppendLine(raw string)`, `Write(p []byte) (int, error)`, `Entries() []LogEntry`, `Subscribe(fn func()) func()`, `Clear()`)
  - `type RotatingFileWriter struct { ... }` (`NewRotatingFileWriter(path string, maxBytes int64, maxBackups int) (*RotatingFileWriter, error)`, `Write`, `Close`, `RotateIfLarger(path string, maxBytes int64, maxBackups int) error`)
  - `func FormatServerLogLine(raw string) LogEntry`

- [ ] **Step 1: Write the failing test**

Create `apps/launcher/internal/supervisor/logbuf_test.go`:
```go
package supervisor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLogBuffer_RingEvictionAndJSONFormatting(t *testing.T) {
	buf := NewLogBuffer(3, nil)
	buf.AppendLine(`{"time":"2026-12-15T13:45:02Z","level":"INFO","msg":"starting pos-cafe backend","bind_addr":"0.0.0.0:8080"}`)
	buf.AppendLine(`{"time":"2026-12-15T13:45:03Z","level":"ERROR","msg":"db ping failed"}`)
	buf.AppendLine("plain postgres line WARNING: checkpoint")
	buf.AppendLine("fourth line evicts first")

	entries := buf.Entries()
	if len(entries) != 3 {
		t.Fatalf("expected 3 buffered entries, got %d", len(entries))
	}
	if entries[0].Level != LevelError || !strings.Contains(entries[0].Message, "db ping failed") {
		t.Errorf("unexpected entry[0]: %+v", entries[0])
	}
	if entries[1].Level != LevelWarn {
		t.Errorf("expected WARNING detection on plain line: %+v", entries[1])
	}
}

func TestRotatingFileWriter_RotatesAtMaxBytes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "server.log")
	w, err := NewRotatingFileWriter(path, 50, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()

	for range 4 {
		if _, err := w.Write([]byte(strings.Repeat("x", 30) + "\n")); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(path + ".1"); err != nil {
		t.Errorf("expected rotated backup %s.1 to exist: %v", path, err)
	}
	if _, err := os.Stat(path + ".3"); !os.IsNotExist(err) {
		t.Errorf("expected backup count capped at 2")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `Push-Location apps/launcher; go test -v ./internal/supervisor/...; Pop-Location`
Expected: FAIL — package undefined.

- [ ] **Step 3: Implement `apps/launcher/internal/supervisor/logbuf.go`**

```go
package supervisor

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
)

type LogLevel string

const (
	LevelInfo  LogLevel = "INFO"
	LevelWarn  LogLevel = "WARN"
	LevelError LogLevel = "ERROR"
)

type LogEntry struct {
	ID        uint64
	Timestamp string
	Level     LogLevel
	Message   string
	Raw       string
}

type LogReader interface {
	Entries() []LogEntry
	Subscribe(fn func()) (unsubscribe func())
	Clear()
}

type LogBuffer struct {
	mu       sync.Mutex
	cap      int
	nextID   uint64
	entries  []LogEntry
	sink     io.Writer
	partial  string
	subs     map[int]func()
	nextSub  int
}

func NewLogBuffer(capacity int, sink io.Writer) *LogBuffer {
	if capacity <= 0 {
		capacity = 1000
	}
	return &LogBuffer{
		cap:     capacity,
		entries: make([]LogEntry, 0, capacity),
		sink:    sink,
		subs:    make(map[int]func()),
	}
}

func (b *LogBuffer) Write(p []byte) (int, error) {
	if b.sink != nil {
		_, _ = b.sink.Write(p)
	}
	b.mu.Lock()
	text := b.partial + string(p)
	lines := strings.Split(text, "\n")
	b.partial = lines[len(lines)-1]
	b.mu.Unlock()

	for _, line := range lines[:len(lines)-1] {
		line = strings.TrimRight(line, "\r")
		if line != "" {
			b.AppendLine(line)
		}
	}
	return len(p), nil
}

func (b *LogBuffer) AppendLine(raw string) {
	sanitized := config.RedactSecrets(raw)
	entry := FormatServerLogLine(sanitized)

	b.mu.Lock()
	b.nextID++
	entry.ID = b.nextID
	if len(b.entries) == b.cap {
		copy(b.entries, b.entries[1:])
		b.entries[len(b.entries)-1] = entry
	} else {
		b.entries = append(b.entries, entry)
	}
	subs := make([]func(), 0, len(b.subs))
	for _, fn := range b.subs {
		subs = append(subs, fn)
	}
	b.mu.Unlock()

	for _, fn := range subs {
		fn()
	}
}

func (b *LogBuffer) Entries() []LogEntry {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]LogEntry, len(b.entries))
	copy(out, b.entries)
	return out
}

func (b *LogBuffer) Clear() {
	b.mu.Lock()
	b.entries = b.entries[:0]
	subs := make([]func(), 0, len(b.subs))
	for _, fn := range b.subs {
		subs = append(subs, fn)
	}
	b.mu.Unlock()
	for _, fn := range subs {
		fn()
	}
}

func (b *LogBuffer) Subscribe(fn func()) func() {
	b.mu.Lock()
	id := b.nextSub
	b.nextSub++
	b.subs[id] = fn
	b.mu.Unlock()
	return func() {
		b.mu.Lock()
		delete(b.subs, id)
		b.mu.Unlock()
	}
}

func FormatServerLogLine(raw string) LogEntry {
	trimmed := strings.TrimSpace(raw)
	if strings.HasPrefix(trimmed, "{") {
		var m map[string]any
		if err := json.Unmarshal([]byte(trimmed), &m); err == nil {
			msg, _ := m["msg"].(string)
			lvlStr, _ := m["level"].(string)
			tsStr, _ := m["time"].(string)
			if t, err := time.Parse(time.RFC3339Nano, tsStr); err == nil {
				tsStr = t.Local().Format("15:04:05")
			}
			lvl := parseLevel(lvlStr)
			var extras []string
			for k, v := range m {
				if k == "time" || k == "level" || k == "msg" {
					continue
				}
				extras = append(extras, fmt.Sprintf("%s=%v", k, v))
			}
			sort.Strings(extras)
			full := msg
			if len(extras) > 0 {
				full = strings.TrimSpace(msg + " " + strings.Join(extras, " "))
			}
			return LogEntry{Timestamp: tsStr, Level: lvl, Message: full, Raw: raw}
		}
	}

	lvl := LevelInfo
	upper := strings.ToUpper(trimmed)
	switch {
	case strings.Contains(upper, "ERROR") || strings.Contains(upper, "FATAL") || strings.Contains(upper, "PANIC"):
		lvl = LevelError
	case strings.Contains(upper, "WARN"):
		lvl = LevelWarn
	}
	return LogEntry{
		Timestamp: time.Now().Format("15:04:05"),
		Level:     lvl,
		Message:   trimmed,
		Raw:       raw,
	}
}

func parseLevel(s string) LogLevel {
	switch strings.ToUpper(s) {
	case "ERROR", "FATAL":
		return LevelError
	case "WARN", "WARNING":
		return LevelWarn
	default:
		return LevelInfo
	}
}

type RotatingFileWriter struct {
	mu         sync.Mutex
	path       string
	maxBytes   int64
	maxBackups int
	file       *os.File
	size       int64
}

func NewRotatingFileWriter(path string, maxBytes int64, maxBackups int) (*RotatingFileWriter, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, err
	}
	st, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	return &RotatingFileWriter{
		path:       path,
		maxBytes:   maxBytes,
		maxBackups: maxBackups,
		file:       f,
		size:       st.Size(),
	}, nil
}

func (w *RotatingFileWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.maxBytes > 0 && w.size+int64(len(p)) > w.maxBytes {
		if err := w.rotateLocked(); err != nil {
			return 0, err
		}
	}
	n, err := w.file.Write(p)
	w.size += int64(n)
	return n, err
}

func (w *RotatingFileWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file == nil {
		return nil
	}
	err := w.file.Close()
	w.file = nil
	return err
}

func (w *RotatingFileWriter) rotateLocked() error {
	if w.file != nil {
		_ = w.file.Close()
		w.file = nil
	}
	if err := rotateFiles(w.path, w.maxBackups); err != nil {
		return err
	}
	f, err := os.OpenFile(w.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	w.file = f
	w.size = 0
	return nil
}

func RotateIfLarger(path string, maxBytes int64, maxBackups int) error {
	st, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if st.Size() < maxBytes {
		return nil
	}
	return rotateFiles(path, maxBackups)
}

func rotateFiles(path string, maxBackups int) error {
	if maxBackups <= 0 {
		return os.Remove(path)
	}
	_ = os.Remove(fmt.Sprintf("%s.%d", path, maxBackups))
	for i := maxBackups - 1; i >= 1; i-- {
		old := fmt.Sprintf("%s.%d", path, i)
		dst := fmt.Sprintf("%s.%d", path, i+1)
		_ = os.Rename(old, dst)
	}
	_ = os.Rename(path, path+".1")
	return nil
}

// TailFile polls path for appended lines until ctx is cancelled.
func TailFile(ctx context.Context, path string, buf *LogBuffer) {
	var offset int64
	if st, err := os.Stat(path); err == nil && st.Size() > 32*1024 {
		offset = st.Size() - 32*1024
	}
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	readNew := func() {
		f, err := os.Open(path)
		if err != nil {
			return
		}
		defer f.Close()
		st, err := f.Stat()
		if err != nil {
			return
		}
		if st.Size() < offset {
			offset = 0
		}
		if st.Size() == offset {
			return
		}
		if _, err := f.Seek(offset, io.SeekStart); err != nil {
			return
		}
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			if line := strings.TrimSpace(sc.Text()); line != "" {
				buf.AppendLine(line)
			}
		}
		offset = st.Size()
	}

	readNew()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			readNew()
		}
	}
}
```

- [ ] **Step 4: Run tests to verify pass**

Run: `Push-Location apps/launcher; go test -race -v ./internal/supervisor/...; Pop-Location`
Expected: PASS.

- [ ] **Step 5: Commit**

```powershell
git add apps/launcher/internal/supervisor/logbuf.go apps/launcher/internal/supervisor/logbuf_test.go
git commit -m "feat(launcher): add ring-buffer log viewer, size rotation, and slog formatter"
```

---

### Task 7: `ServiceManager` Interface & `ProcessSupervisor` (`internal/supervisor`)

**Files:**
- Create: `apps/launcher/internal/supervisor/types.go`
- Create: `apps/launcher/internal/supervisor/job_windows.go`
- Create: `apps/launcher/internal/supervisor/job_other.go`
- Create: `apps/launcher/internal/supervisor/postgres.go`
- Create: `apps/launcher/internal/supervisor/server.go`
- Create: `apps/launcher/internal/supervisor/supervisor.go`
- Test: `apps/launcher/internal/supervisor/supervisor_test.go`

**Interfaces:**
- Consumes: `internal/workspace.Layout`, `internal/config.Config`, `LogBuffer`, `golang.org/x/sys/windows`.
- Produces:
  - `type ServiceID string` (`ServicePostgres`, `ServiceServer`)
  - `type ServiceState string` (`StateStopped`, `StateStarting`, `StateRunning`, `StateStopping`, `StateError`)
  - `type ServiceStatus struct { ID ServiceID; State ServiceState; PID int; Port int; Version string; Healthy bool; StartedAt time.Time; LastCheckedAt time.Time; LastError string }`
  - `type SystemSnapshot struct { Postgres ServiceStatus; Server ServiceStatus }`
  - `type ServiceManager interface { StartAll(ctx context.Context) error; StopAll(ctx context.Context) error; Start(ctx context.Context, id ServiceID) error; Stop(ctx context.Context, id ServiceID) error; Restart(ctx context.Context, id ServiceID) error; Snapshot() SystemSnapshot; Subscribe(fn func(SystemSnapshot)) func(); Logs(id ServiceID) LogReader; UpdateConfig(cfg config.Config); Close() error }`
  - `func NewProcessSupervisor(layout workspace.Layout, cfg config.Config, onCrashAlert func(msg string)) (*ProcessSupervisor, error)`

- [ ] **Step 1: Write the failing test**

Create `apps/launcher/internal/supervisor/supervisor_test.go`:
```go
package supervisor

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

type fakeBackend struct {
	mu          sync.Mutex
	order       []string
	pgRunning   bool
	srvRunning  bool
	srvCrashCh  chan error
	healthURL   string
}

func (f *fakeBackend) startPG(context.Context) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.order = append(f.order, "start-pg")
	f.pgRunning = true
	return 1001, nil
}
func (f *fakeBackend) stopPG(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.order = append(f.order, "stop-pg")
	f.pgRunning = false
	return nil
}
func (f *fakeBackend) checkPG(context.Context) (bool, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.pgRunning, 1001
}
func (f *fakeBackend) startServer(context.Context, func(error)) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.order = append(f.order, "start-server")
	f.srvRunning = true
	return 2002, nil
}
func (f *fakeBackend) stopServer(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.order = append(f.order, "stop-server")
	f.srvRunning = false
	return nil
}
func (f *fakeBackend) checkServer(ctx context.Context) (bool, string) {
	f.mu.Lock()
	running := f.srvRunning
	url := f.healthURL
	f.mu.Unlock()
	if !running {
		return false, ""
	}
	return probeServerHealth(ctx, http.DefaultClient, url)
}

func TestProcessSupervisor_StrictStartAndStopOrdering(t *testing.T) {
	healthSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"healthy","database":"up","version":"v1.2.3"}`))
	}))
	defer healthSrv.Close()

	fb := &fakeBackend{healthURL: healthSrv.URL}
	sup := newProcessSupervisorWithBackend(workspace.NewLayout(t.TempDir()), config.Default(), fb, nil)
	defer sup.Close()

	if err := sup.StartAll(context.Background()); err != nil {
		t.Fatalf("StartAll error = %v", err)
	}
	snap := sup.Snapshot()
	if snap.Postgres.State != StateRunning || snap.Server.State != StateRunning || snap.Server.Version != "v1.2.3" {
		t.Fatalf("unexpected running snapshot: %+v", snap)
	}

	if err := sup.StopAll(context.Background()); err != nil {
		t.Fatalf("StopAll error = %v", err)
	}
	snap = sup.Snapshot()
	if snap.Postgres.State != StateStopped || snap.Server.State != StateStopped {
		t.Fatalf("unexpected stopped snapshot: %+v", snap)
	}

	wantOrder := []string{"start-pg", "start-server", "stop-server", "stop-pg"}
	fb.mu.Lock()
	defer fb.mu.Unlock()
	if len(fb.order) != len(wantOrder) {
		t.Fatalf("order = %v, want %v", fb.order, wantOrder)
	}
	for i := range wantOrder {
		if fb.order[i] != wantOrder[i] {
			t.Fatalf("order[%d] = %s, want %s (full=%v)", i, fb.order[i], wantOrder[i], fb.order)
		}
	}
}

func TestCrashTracker_CapsAtThreeRetriesInTwoMinutes(t *testing.T) {
	ct := newCrashTracker(3, 2*time.Minute)
	base := time.Unix(1_000_000, 0)

	for i, wantDelay := range []time.Duration{2 * time.Second, 5 * time.Second, 15 * time.Second} {
		delay, ok := ct.NextDelay(base.Add(time.Duration(i) * 10 * time.Second))
		if !ok || delay != wantDelay {
			t.Fatalf("attempt %d: got (%v, %v), want (%v, true)", i, delay, ok, wantDelay)
		}
	}
	if _, ok := ct.NextDelay(base.Add(40 * time.Second)); ok {
		t.Fatalf("expected 4th crash inside 2m window to stop retrying")
	}
	if _, ok := ct.NextDelay(base.Add(3 * time.Minute)); !ok {
		t.Fatalf("expected window expiry to allow restart again")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `Push-Location apps/launcher; go test -v ./internal/supervisor/...; Pop-Location`
Expected: FAIL — types undefined.

- [ ] **Step 3: Implement `types.go`, `job_*.go`, `postgres.go`, `server.go`, `supervisor.go`**

Create `apps/launcher/internal/supervisor/types.go`:
```go
package supervisor

import (
	"context"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
)

type ServiceID string

const (
	ServicePostgres ServiceID = "postgres"
	ServiceServer   ServiceID = "server"
)

type ServiceState string

const (
	StateStopped  ServiceState = "stopped"
	StateStarting ServiceState = "starting"
	StateRunning  ServiceState = "running"
	StateStopping ServiceState = "stopping"
	StateError    ServiceState = "error"
)

type ServiceStatus struct {
	ID            ServiceID
	State         ServiceState
	PID           int
	Port          int
	Version       string
	Healthy       bool
	StartedAt     time.Time
	LastCheckedAt time.Time
	LastError     string
}

type SystemSnapshot struct {
	Postgres ServiceStatus
	Server   ServiceStatus
}

// ServiceManager is the extension seam between L1 ProcessSupervisor and L3 WindowsServiceManager.
type ServiceManager interface {
	StartAll(ctx context.Context) error
	StopAll(ctx context.Context) error
	Start(ctx context.Context, id ServiceID) error
	Stop(ctx context.Context, id ServiceID) error
	Restart(ctx context.Context, id ServiceID) error
	Snapshot() SystemSnapshot
	Subscribe(fn func(SystemSnapshot)) (unsubscribe func())
	Logs(id ServiceID) LogReader
	UpdateConfig(cfg config.Config)
	Close() error
}

type runtimeBackend interface {
	startPG(ctx context.Context) (int, error)
	stopPG(ctx context.Context) error
	checkPG(ctx context.Context) (bool, int)
	startServer(ctx context.Context, onExit func(error)) (int, error)
	stopServer(ctx context.Context) error
	checkServer(ctx context.Context) (bool, string)
}
```

Create `apps/launcher/internal/supervisor/job_windows.go`:
```go
//go:build windows

package supervisor

import (
	"fmt"
	"os/exec"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

type processJob struct {
	handle windows.Handle
}

func newKillOnCloseJob() (*processJob, error) {
	h, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, fmt.Errorf("CreateJobObject: %w", err)
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	_, err = windows.SetInformationJobObject(
		h,
		windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)),
		uint32(unsafe.Sizeof(info)),
	)
	if err != nil {
		_ = windows.CloseHandle(h)
		return nil, fmt.Errorf("SetInformationJobObject: %w", err)
	}
	return &processJob{handle: h}, nil
}

func (j *processJob) AssignPID(pid int) error {
	if j == nil || j.handle == 0 || pid <= 0 {
		return nil
	}
	proc, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(proc)
	return windows.AssignProcessToJobObject(j.handle, proc)
}

func (j *processJob) Close() error {
	if j == nil || j.handle == 0 {
		return nil
	}
	err := windows.CloseHandle(j.handle)
	j.handle = 0
	return err
}

func HideConsoleWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
}

func isPIDAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	var code uint32
	if err := windows.GetExitCodeProcess(h, &code); err != nil {
		return false
	}
	return code == 259 // STILL_ACTIVE
}
```

Create `apps/launcher/internal/supervisor/job_other.go`:
```go
//go:build !windows

package supervisor

import "os/exec"

type processJob struct{}

func newKillOnCloseJob() (*processJob, error) { return &processJob{}, nil }
func (j *processJob) AssignPID(int) error    { return nil }
func (j *processJob) Close() error           { return nil }
func HideConsoleWindow(*exec.Cmd)            {}
func isPIDAlive(pid int) bool                { return pid > 0 }
```

Create `apps/launcher/internal/supervisor/postgres.go`:
```go
package supervisor

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

type localBackend struct {
	mu         sync.Mutex
	layout     workspace.Layout
	cfg        config.Config
	serverLogs *LogBuffer
	job        *processJob
	serverCmd  *exec.Cmd
	serverDone chan struct{}
}

func newLocalBackend(layout workspace.Layout, cfg config.Config, serverLogs *LogBuffer) (*localBackend, error) {
	job, err := newKillOnCloseJob()
	if err != nil {
		return nil, err
	}
	return &localBackend{
		layout:     layout,
		cfg:        cfg,
		serverLogs: serverLogs,
		job:        job,
	}, nil
}

func (b *localBackend) updateConfig(cfg config.Config) {
	b.mu.Lock()
	b.cfg = cfg
	b.mu.Unlock()
}

func (b *localBackend) getConfig() config.Config {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.cfg
}

func (b *localBackend) close() error {
	return b.job.Close()
}

func (b *localBackend) startPG(ctx context.Context) (int, error) {
	cfg := b.getConfig()
	// Adopt running instance if postmaster.pid belongs to an active process and pg_isready succeeds.
	if pid := readPostmasterPID(b.layout.PGDataDir); pid > 0 && isPIDAlive(pid) {
		if ok, _ := b.checkPG(ctx); ok {
			return pid, nil
		}
	}
	_ = RotateIfLarger(b.layout.PostgresLog, 10*1024*1024, 5)

	pgCtl := filepath.Join(b.layout.PostgresBinDir, "pg_ctl.exe")
	opts := fmt.Sprintf("-p %d -h 127.0.0.1", cfg.Postgres.Port)
	cmd := exec.CommandContext(ctx, pgCtl,
		"-D", b.layout.PGDataDir,
		"-l", b.layout.PostgresLog,
		"-o", opts,
		"-w", "-t", "30",
		"start",
	)
	HideConsoleWindow(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		return 0, fmt.Errorf("pg_ctl start failed: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	return readPostmasterPID(b.layout.PGDataDir), nil
}

func (b *localBackend) stopPG(ctx context.Context) error {
	if pid := readPostmasterPID(b.layout.PGDataDir); pid <= 0 || !isPIDAlive(pid) {
		return nil
	}
	pgCtl := filepath.Join(b.layout.PostgresBinDir, "pg_ctl.exe")
	cmd := exec.CommandContext(ctx, pgCtl, "-D", b.layout.PGDataDir, "-m", "fast", "-w", "-t", "15", "stop")
	HideConsoleWindow(cmd)
	if err := cmd.Run(); err != nil {
		imm := exec.CommandContext(ctx, pgCtl, "-D", b.layout.PGDataDir, "-m", "immediate", "-w", "-t", "10", "stop")
		HideConsoleWindow(imm)
		if out, ierr := imm.CombinedOutput(); ierr != nil {
			return fmt.Errorf("pg_ctl stop failed: %w (%s)", ierr, strings.TrimSpace(string(out)))
		}
	}
	return nil
}

func (b *localBackend) checkPG(ctx context.Context) (bool, int) {
	cfg := b.getConfig()
	pid := readPostmasterPID(b.layout.PGDataDir)
	cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	pgIsReady := filepath.Join(b.layout.PostgresBinDir, "pg_isready.exe")
	cmd := exec.CommandContext(cctx, pgIsReady,
		"-h", "127.0.0.1",
		"-p", strconv.Itoa(cfg.Postgres.Port),
		"-U", cfg.Postgres.User,
		"-d", cfg.Postgres.Database,
	)
	HideConsoleWindow(cmd)
	if err := cmd.Run(); err != nil {
		return false, pid
	}
	return true, pid
}

func readPostmasterPID(pgDataDir string) int {
	f, err := os.Open(filepath.Join(pgDataDir, "postmaster.pid"))
	if err != nil {
		return 0
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	if !sc.Scan() {
		return 0
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(sc.Text()))
	return pid
}
```

Create `apps/launcher/internal/supervisor/server.go`:
```go
package supervisor

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os/exec"
	"time"
)

func (b *localBackend) startServer(_ context.Context, onExit func(error)) (int, error) {
	b.mu.Lock()
	if b.serverCmd != nil && b.serverCmd.Process != nil {
		pid := b.serverCmd.Process.Pid
		b.mu.Unlock()
		return pid, nil
	}
	cmd := exec.Command(b.layout.ServerExe)
	cmd.Dir = b.layout.ServerDir
	cmd.Stdout = b.serverLogs
	cmd.Stderr = b.serverLogs
	HideConsoleWindow(cmd)

	if err := cmd.Start(); err != nil {
		b.mu.Unlock()
		return 0, fmt.Errorf("start open-pos.exe: %w", err)
	}
	pid := cmd.Process.Pid
	_ = b.job.AssignPID(pid)
	done := make(chan struct{})
	b.serverCmd = cmd
	b.serverDone = done
	b.mu.Unlock()

	go func() {
		err := cmd.Wait()
		b.mu.Lock()
		if b.serverCmd == cmd {
			b.serverCmd = nil
		}
		close(done)
		b.mu.Unlock()
		if onExit != nil {
			onExit(err)
		}
	}()
	return pid, nil
}

func (b *localBackend) stopServer(ctx context.Context) error {
	b.mu.Lock()
	cmd := b.serverCmd
	done := b.serverDone
	b.mu.Unlock()
	if cmd == nil || cmd.Process == nil {
		return nil
	}
	_ = cmd.Process.Kill()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(10 * time.Second):
		return fmt.Errorf("timed out waiting for open-pos.exe to exit")
	}
}

func (b *localBackend) checkServer(ctx context.Context) (bool, string) {
	cfg := b.getConfig()
	url := fmt.Sprintf("http://127.0.0.1:%d/health", cfg.Server.Port)
	return probeServerHealth(ctx, http.DefaultClient, url)
}

func probeServerHealth(ctx context.Context, client *http.Client, healthURL string) (bool, string) {
	cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(cctx, http.MethodGet, healthURL, nil)
	if err != nil {
		return false, ""
	}
	resp, err := client.Do(req)
	if err != nil {
		return false, ""
	}
	defer resp.Body.Close()

	var payload struct {
		Status   string `json:"status"`
		Database string `json:"database"`
		Version  string `json:"version"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&payload)
	healthy := resp.StatusCode == http.StatusOK && payload.Status == "healthy" && payload.Database == "up"
	return healthy, payload.Version
}
```

Create `apps/launcher/internal/supervisor/supervisor.go`:
```go
package supervisor

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

type crashTracker struct {
	mu      sync.Mutex
	max     int
	window  time.Duration
	stamps  []time.Time
	backoff []time.Duration
}

func newCrashTracker(max int, window time.Duration) *crashTracker {
	return &crashTracker{
		max:     max,
		window:  window,
		backoff: []time.Duration{2 * time.Second, 5 * time.Second, 15 * time.Second},
	}
}

func (c *crashTracker) NextDelay(now time.Time) (time.Duration, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	cutoff := now.Add(-c.window)
	kept := c.stamps[:0]
	for _, ts := range c.stamps {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	c.stamps = kept
	if len(c.stamps) >= c.max {
		return 0, false
	}
	idx := len(c.stamps)
	if idx >= len(c.backoff) {
		idx = len(c.backoff) - 1
	}
	c.stamps = append(c.stamps, now)
	return c.backoff[idx], true
}

type ProcessSupervisor struct {
	layout       workspace.Layout
	backend      runtimeBackend
	onCrashAlert func(msg string)

	mu            sync.Mutex
	cfg           config.Config
	snap          SystemSnapshot
	serverDesired bool
	pgLogs        *LogBuffer
	serverLogs    *LogBuffer
	serverSink    *RotatingFileWriter
	subs          map[int]func(SystemSnapshot)
	nextSub       int
	crashes       *crashTracker
	opMu          sync.Mutex
	bgCtx         context.Context
	bgCancel      context.CancelFunc
}

func NewProcessSupervisor(layout workspace.Layout, cfg config.Config, onCrashAlert func(string)) (*ProcessSupervisor, error) {
	if err := layout.EnsureDirs(); err != nil {
		return nil, err
	}
	sink, err := NewRotatingFileWriter(layout.ServerLog, 10*1024*1024, 5)
	if err != nil {
		return nil, err
	}
	serverBuf := NewLogBuffer(1000, sink)
	be, err := newLocalBackend(layout, cfg, serverBuf)
	if err != nil {
		_ = sink.Close()
		return nil, err
	}
	sup := newProcessSupervisorWithBackend(layout, cfg, be, onCrashAlert)
	sup.serverLogs = serverBuf
	sup.serverSink = sink
	go TailFile(sup.bgCtx, layout.PostgresLog, sup.pgLogs)
	return sup, nil
}

func newProcessSupervisorWithBackend(layout workspace.Layout, cfg config.Config, be runtimeBackend, onCrashAlert func(string)) *ProcessSupervisor {
	bgCtx, bgCancel := context.WithCancel(context.Background())
	s := &ProcessSupervisor{
		layout:       layout,
		backend:      be,
		onCrashAlert: onCrashAlert,
		cfg:          cfg,
		snap: SystemSnapshot{
			Postgres: ServiceStatus{ID: ServicePostgres, State: StateStopped, Port: cfg.Postgres.Port},
			Server:   ServiceStatus{ID: ServiceServer, State: StateStopped, Port: cfg.Server.Port},
		},
		pgLogs:     NewLogBuffer(1000, nil),
		serverLogs: NewLogBuffer(1000, nil),
		subs:       make(map[int]func(SystemSnapshot)),
		crashes:    newCrashTracker(3, 2*time.Minute),
		bgCtx:      bgCtx,
		bgCancel:   bgCancel,
	}
	go s.healthLoop()
	return s
}

func (s *ProcessSupervisor) UpdateConfig(cfg config.Config) {
	s.mu.Lock()
	s.cfg = cfg
	s.snap.Postgres.Port = cfg.Postgres.Port
	s.snap.Server.Port = cfg.Server.Port
	s.mu.Unlock()
	if lb, ok := s.backend.(*localBackend); ok {
		lb.updateConfig(cfg)
	}
	s.emit()
}

func (s *ProcessSupervisor) StartAll(ctx context.Context) error {
	if err := s.Start(ctx, ServicePostgres); err != nil {
		return err
	}
	return s.Start(ctx, ServiceServer)
}

func (s *ProcessSupervisor) StopAll(ctx context.Context) error {
	srvErr := s.Stop(ctx, ServiceServer)
	pgErr := s.Stop(ctx, ServicePostgres)
	if srvErr != nil {
		return srvErr
	}
	return pgErr
}

func (s *ProcessSupervisor) Start(ctx context.Context, id ServiceID) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()

	switch id {
	case ServicePostgres:
		s.setPG(func(st *ServiceStatus) { st.State = StateStarting; st.LastError = "" })
		pid, err := s.backend.startPG(ctx)
		if err != nil {
			s.setPG(func(st *ServiceStatus) { st.State = StateError; st.Healthy = false; st.LastError = err.Error() })
			return err
		}
		if err := waitUntil(ctx, 15*time.Second, func() bool {
			ok, _ := s.backend.checkPG(ctx)
			return ok
		}); err != nil {
			s.setPG(func(st *ServiceStatus) { st.State = StateError; st.Healthy = false; st.LastError = "PostgreSQL không phản hồi pg_isready" })
			return err
		}
		s.setPG(func(st *ServiceStatus) {
			st.State = StateRunning
			st.PID = pid
			st.Healthy = true
			st.StartedAt = time.Now()
			st.LastCheckedAt = time.Now()
			st.LastError = ""
		})
		return nil

	case ServiceServer:
		if ok, _ := s.backend.checkPG(ctx); !ok {
			return fmt.Errorf("PostgreSQL chưa chạy; hãy khởi động PostgreSQL trước")
		}
		s.mu.Lock()
		s.serverDesired = true
		s.mu.Unlock()
		s.setServer(func(st *ServiceStatus) { st.State = StateStarting; st.LastError = "" })

		pid, err := s.backend.startServer(ctx, s.handleServerExit)
		if err != nil {
			s.setServer(func(st *ServiceStatus) { st.State = StateError; st.Healthy = false; st.LastError = err.Error() })
			return err
		}
		var ver string
		if err := waitUntil(ctx, 30*time.Second, func() bool {
			ok, v := s.backend.checkServer(ctx)
			if v != "" {
				ver = v
			}
			return ok
		}); err != nil {
			s.setServer(func(st *ServiceStatus) { st.State = StateError; st.Healthy = false; st.LastError = "Open POS Server không vượt qua kiểm tra /health" })
			return err
		}
		s.setServer(func(st *ServiceStatus) {
			st.State = StateRunning
			st.PID = pid
			st.Version = ver
			st.Healthy = true
			st.StartedAt = time.Now()
			st.LastCheckedAt = time.Now()
			st.LastError = ""
		})
		return nil
	default:
		return fmt.Errorf("unknown service %q", id)
	}
}

func (s *ProcessSupervisor) Stop(ctx context.Context, id ServiceID) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()

	switch id {
	case ServiceServer:
		s.mu.Lock()
		s.serverDesired = false
		s.mu.Unlock()
		s.setServer(func(st *ServiceStatus) { st.State = StateStopping })
		err := s.backend.stopServer(ctx)
		s.setServer(func(st *ServiceStatus) {
			st.State = StateStopped
			st.PID = 0
			st.Healthy = false
			st.StartedAt = time.Time{}
			if err != nil {
				st.LastError = err.Error()
			}
		})
		return err

	case ServicePostgres:
		s.setPG(func(st *ServiceStatus) { st.State = StateStopping })
		err := s.backend.stopPG(ctx)
		s.setPG(func(st *ServiceStatus) {
			st.State = StateStopped
			st.PID = 0
			st.Healthy = false
			st.StartedAt = time.Time{}
			if err != nil {
				st.LastError = err.Error()
			}
		})
		return err
	default:
		return fmt.Errorf("unknown service %q", id)
	}
}

func (s *ProcessSupervisor) Restart(ctx context.Context, id ServiceID) error {
	if err := s.Stop(ctx, id); err != nil {
		return err
	}
	return s.Start(ctx, id)
}

func (s *ProcessSupervisor) handleServerExit(exitErr error) {
	s.mu.Lock()
	desired := s.serverDesired
	autoRestart := s.cfg.Behavior.AutoRestartOnCrash
	s.mu.Unlock()

	if !desired {
		return
	}
	msg := "Open POS Server dừng bất ngờ"
	if exitErr != nil {
		msg = fmt.Sprintf("Open POS Server thoát bất thường: %v", exitErr)
	}
	if !autoRestart {
		s.setServer(func(st *ServiceStatus) {
			st.State = StateError
			st.PID = 0
			st.Healthy = false
			st.LastError = msg
		})
		if s.onCrashAlert != nil {
			s.onCrashAlert(msg)
		}
		return
	}

	delay, ok := s.crashes.NextDelay(time.Now())
	if !ok {
		s.setServer(func(st *ServiceStatus) {
			st.State = StateError
			st.PID = 0
			st.Healthy = false
			st.LastError = "Server gặp sự cố liên tục (quá 3 lần trong 2 phút). Vui lòng xem Nhật ký."
		})
		if s.onCrashAlert != nil {
			s.onCrashAlert("Open POS Server gặp sự cố liên tục — cần kiểm tra Nhật ký.")
		}
		return
	}

	s.setServer(func(st *ServiceStatus) {
		st.State = StateStarting
		st.PID = 0
		st.Healthy = false
		st.LastError = fmt.Sprintf("%s — tự khởi động lại sau %s...", msg, delay)
	})

	go func() {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-s.bgCtx.Done():
			return
		case <-timer.C:
			_ = s.Start(s.bgCtx, ServiceServer)
		}
	}()
}

func (s *ProcessSupervisor) healthLoop() {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-s.bgCtx.Done():
			return
		case <-ticker.C:
			s.pollOnce()
		}
	}
}

func (s *ProcessSupervisor) pollOnce() {
	snap := s.Snapshot()
	if snap.Postgres.State == StateRunning {
		ok, pid := s.backend.checkPG(s.bgCtx)
		s.setPG(func(st *ServiceStatus) {
			st.Healthy = ok
			st.LastCheckedAt = time.Now()
			if pid > 0 {
				st.PID = pid
			}
			if !ok {
				st.State = StateError
				st.LastError = "PostgreSQL không phản hồi"
			}
		})
	}
	if snap.Server.State == StateRunning {
		ok, ver := s.backend.checkServer(s.bgCtx)
		s.setServer(func(st *ServiceStatus) {
			st.Healthy = ok
			st.LastCheckedAt = time.Now()
			if ver != "" {
				st.Version = ver
			}
			if !ok {
				st.LastError = "Kiểm tra /health thất bại"
			} else {
				st.LastError = ""
			}
		})
	}
}

func (s *ProcessSupervisor) Snapshot() SystemSnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snap
}

func (s *ProcessSupervisor) Subscribe(fn func(SystemSnapshot)) func() {
	s.mu.Lock()
	id := s.nextSub
	s.nextSub++
	s.subs[id] = fn
	s.mu.Unlock()
	return func() {
		s.mu.Lock()
		delete(s.subs, id)
		s.mu.Unlock()
	}
}

func (s *ProcessSupervisor) Logs(id ServiceID) LogReader {
	if id == ServicePostgres {
		return s.pgLogs
	}
	return s.serverLogs
}

func (s *ProcessSupervisor) Close() error {
	s.bgCancel()
	if lb, ok := s.backend.(*localBackend); ok {
		_ = lb.close()
	}
	if s.serverSink != nil {
		return s.serverSink.Close()
	}
	return nil
}

func (s *ProcessSupervisor) setPG(fn func(*ServiceStatus)) {
	s.mu.Lock()
	fn(&s.snap.Postgres)
	s.mu.Unlock()
	s.emit()
}

func (s *ProcessSupervisor) setServer(fn func(*ServiceStatus)) {
	s.mu.Lock()
	fn(&s.snap.Server)
	s.mu.Unlock()
	s.emit()
}

func (s *ProcessSupervisor) emit() {
	s.mu.Lock()
	snap := s.snap
	subs := make([]func(SystemSnapshot), 0, len(s.subs))
	for _, fn := range s.subs {
		subs = append(subs, fn)
	}
	s.mu.Unlock()
	for _, fn := range subs {
		fn(snap)
	}
}

func waitUntil(ctx context.Context, timeout time.Duration, check func() bool) error {
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	if check() {
		return nil
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline.C:
			return fmt.Errorf("timeout after %s", timeout)
		case <-tick.C:
			if check() {
				return nil
			}
		}
	}
}
```

- [ ] **Step 4: Run tests to verify pass**

Run: `Push-Location apps/launcher; go test -race -v ./internal/supervisor/...; Pop-Location`
Expected: PASS.

- [ ] **Step 5: Commit**

```powershell
git add apps/launcher/internal/supervisor/
git commit -m "feat(launcher): add ServiceManager interface and ProcessSupervisor with Job Object"
```

---

### Task 8: Application Coordinator & 6-Stage Wizard Pipeline (`internal/app`)

**Files:**
- Create: `apps/launcher/internal/app/state.go`
- Create: `apps/launcher/internal/app/wizard.go`
- Create: `apps/launcher/internal/app/coordinator.go`
- Test: `apps/launcher/internal/app/coordinator_test.go`

**Interfaces:**
- Consumes: `workspace`, `config`, `provision`, `bootstrap`, `supervisor`, `sysnet`.
- Produces:
  - `type HostHooks struct { GetPref func(string) (string, bool); SetPref func(string, string) error; SetOpenAtLogin func(bool) error; OpenExternal func(string) error; OpenPath func(string) error; CopyText func(string); Notify func(title, body string); ExeDir string }`
  - `type Mode string` (`ModeWizard`, `ModeControlPanel`)
  - `type WizardInput struct { DataDir, PGLocalOverride, ServerLocalOverride, DBPassword string; PGPort, ServerPort int; LANEnabled bool; LANIP string; OpenFirewall bool; Manager bootstrap.ManagerInput }`
  - `type SetupStepState struct { Index int; Title, Status, Detail string; Progress float64 }`
  - `type Coordinator struct { ... }` (`NewCoordinator(hooks HostHooks)`, `Boot(ctx, autoStartServices bool)`, `Mode()`, `Layout()`, `Config()`, `Snapshot()`, `Services()`, `Logs(id)`, `InspectDataDir(dir)`, `DetectComponents(dir)`, `OpenExistingWorkspace(ctx, dir)`, `RunWizardSetup(ctx, in, onStep)`, `ApplySettings(ctx, cfg, restartServices)`, `OpenFirewall(ctx)`, `FirewallStatus(ctx)`, `SwitchDataDir(ctx, newDir)`, `Shutdown(ctx)`)

- [ ] **Step 1: Write the failing test**

Create `apps/launcher/internal/app/coordinator_test.go`:
```go
package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

func TestCoordinator_BootsIntoWizardWhenUnconfigured(t *testing.T) {
	c := NewCoordinator(HostHooks{
		ExeDir:  t.TempDir(),
		GetPref: func(string) (string, bool) { return "", false },
		SetPref: func(string, string) error { return nil },
	})
	if err := c.Boot(context.Background(), false); err != nil {
		t.Fatalf("Boot() error = %v", err)
	}
	if c.Mode() != ModeWizard {
		t.Fatalf("expected ModeWizard, got %s", c.Mode())
	}
}

func TestCoordinator_OpensExistingWorkspaceAndPersistsSettings(t *testing.T) {
	dir := t.TempDir()
	layout := workspace.NewLayout(dir)
	_ = layout.EnsureDirs()
	_ = os.MkdirAll(layout.PGDataDir, 0o755)
	_ = os.WriteFile(filepath.Join(layout.PGDataDir, "PG_VERSION"), []byte("18\n"), 0o644)

	cfg := config.Default()
	cfg.Server.Port = 8085
	_ = config.Save(layout.ConfigFile, cfg)
	_ = config.WriteServerEnv(layout.ServerEnvFile, cfg, layout.MediaDir, "testsecretpassword12345678901234")

	var savedPref string
	c := NewCoordinator(HostHooks{
		ExeDir:         t.TempDir(),
		GetPref:        func(string) (string, bool) { return "", false },
		SetPref:        func(k, v string) error { savedPref = v; return nil },
		SetOpenAtLogin: func(bool) error { return nil },
	})
	defer c.Shutdown(context.Background())

	if err := c.OpenExistingWorkspace(context.Background(), dir); err != nil {
		t.Fatalf("OpenExistingWorkspace() error = %v", err)
	}
	if c.Mode() != ModeControlPanel || savedPref != dir {
		t.Fatalf("mode=%s savedPref=%q", c.Mode(), savedPref)
	}

	updated := c.Config()
	updated.Behavior.MinimizeToTrayOnClose = false
	if err := c.ApplySettings(context.Background(), updated, false); err != nil {
		t.Fatalf("ApplySettings() error = %v", err)
	}
	reloaded, err := config.Load(layout.ConfigFile)
	if err != nil || reloaded.Behavior.MinimizeToTrayOnClose {
		t.Fatalf("expected persisted false, got %+v err=%v", reloaded, err)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `Push-Location apps/launcher; go test -v ./internal/app/...; Pop-Location`
Expected: FAIL — package undefined.

- [ ] **Step 3: Implement `state.go`, `wizard.go`, `coordinator.go`**

Create `apps/launcher/internal/app/state.go`:
```go
package app

import "github.com/Mirai3103/open-pos/apps/launcher/internal/bootstrap"

type Mode string

const (
	ModeWizard       Mode = "wizard"
	ModeControlPanel Mode = "control_panel"
)

type HostHooks struct {
	ExeDir         string
	GetPref        func(key string) (string, bool)
	SetPref        func(key, val string) error
	SetOpenAtLogin func(enabled bool) error
	OpenExternal   func(url string) error
	OpenPath       func(path string) error
	CopyText       func(text string)
	Notify         func(title, body string)
}

type WizardInput struct {
	DataDir             string
	PGLocalOverride     string
	ServerLocalOverride string
	PGPort              int
	ServerPort          int
	DBPassword          string
	LANEnabled          bool
	LANIP               string
	OpenFirewall        bool
	Manager             bootstrap.ManagerInput
}

type SetupStepState struct {
	Index    int
	Title    string
	Status   string // "pending", "running", "done", "warning", "error"
	Detail   string
	Progress float64
}
```

Create `apps/launcher/internal/app/wizard.go`:
```go
package app

import (
	"context"
	"fmt"
	"net/http"
	"os/exec"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/bootstrap"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/provision"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/sysnet"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

func (c *Coordinator) RunWizardSetup(ctx context.Context, in WizardInput, onStep func(SetupStepState)) error {
	report := func(idx int, title, status, detail string, prog float64) {
		if onStep != nil {
			onStep(SetupStepState{Index: idx, Title: title, Status: status, Detail: detail, Progress: prog})
		}
	}

	layout := workspace.NewLayout(in.DataDir)
	if err := layout.EnsureDirs(); err != nil {
		return err
	}

	det := provision.Detect(layout, c.hooks.ExeDir)
	pgOverride := in.PGLocalOverride
	if pgOverride == "" && det.Postgres.Kind == provision.SourceSibling {
		pgOverride = det.Postgres.LocalPath
	}
	srvOverride := in.ServerLocalOverride
	if srvOverride == "" && det.Server.Kind == provision.SourceSibling {
		srvOverride = det.Server.LocalPath
	}

	// Stage 1: Provision PG 18 & open-pos.exe.
	report(0, "Cài đặt PostgreSQL 18 & Open POS Server", "running", "Đang kiểm tra bộ cài...", 0.05)
	manifest := provision.DefaultManifest()
	if err := provision.ProvisionPostgres(ctx, http.DefaultClient, manifest, layout, pgOverride, func(p provision.Progress) {
		frac := 0.1
		if p.Total > 0 {
			frac = 0.05 + 0.45*float64(p.Downloaded)/float64(p.Total)
		}
		report(0, "Cài đặt PostgreSQL 18 & Open POS Server", "running", p.Stage, frac)
	}); err != nil {
		report(0, "Cài đặt PostgreSQL 18 & Open POS Server", "error", err.Error(), 0)
		return err
	}
	if err := provision.ProvisionServer(ctx, http.DefaultClient, manifest, layout, srvOverride, func(p provision.Progress) {
		frac := 0.6
		if p.Total > 0 {
			frac = 0.55 + 0.40*float64(p.Downloaded)/float64(p.Total)
		}
		report(0, "Cài đặt PostgreSQL 18 & Open POS Server", "running", p.Stage, frac)
	}); err != nil {
		report(0, "Cài đặt PostgreSQL 18 & Open POS Server", "error", err.Error(), 0)
		return err
	}
	report(0, "Cài đặt PostgreSQL 18 & Open POS Server", "done", "Đã sẵn sàng", 1)

	// Stage 2: initdb PostgreSQL 18.
	report(1, "Khởi tạo cơ sở dữ liệu PostgreSQL 18", "running", "Đang chạy initdb (UTF-8 / scram-sha-256)...", -1)
	cfg := config.Default()
	cfg.Postgres.Port = in.PGPort
	cfg.Server.Port = in.ServerPort
	cfg.Server.LANEnabled = in.LANEnabled
	cfg.Server.LANIP = in.LANIP

	cmdRunner := func(rctx context.Context, name string, args []string, env []string) ([]byte, error) {
		cmd := exec.CommandContext(rctx, name, args...)
		supervisor.HideConsoleWindow(cmd)
		if len(env) > 0 {
			cmd.Env = env
		}
		return cmd.CombinedOutput()
	}
	if err := bootstrap.InitPostgresCluster(ctx, cmdRunner, layout, cfg.Postgres.Port, cfg.Postgres.User, in.DBPassword); err != nil {
		report(1, "Khởi tạo cơ sở dữ liệu PostgreSQL 18", "error", err.Error(), 0)
		return err
	}
	report(1, "Khởi tạo cơ sở dữ liệu PostgreSQL 18", "done", "Cluster đã sẵn sàng", 1)

	// Stage 3: Write config + .env & attach supervisor.
	report(2, "Lưu cấu hình & tạo cơ sở dữ liệu cafe_pos", "running", "Đang ghi launcher.json và .env...", -1)
	if err := config.Save(layout.ConfigFile, cfg); err != nil {
		report(2, "Lưu cấu hình & tạo cơ sở dữ liệu cafe_pos", "error", err.Error(), 0)
		return err
	}
	if err := config.WriteServerEnv(layout.ServerEnvFile, cfg, layout.MediaDir, in.DBPassword); err != nil {
		report(2, "Lưu cấu hình & tạo cơ sở dữ liệu cafe_pos", "error", err.Error(), 0)
		return err
	}
	if c.hooks.SetPref != nil {
		_ = c.hooks.SetPref(workspace.PrefKeyDataDir, layout.Root)
	}
	if err := c.attachSupervisor(layout, cfg); err != nil {
		report(2, "Lưu cấu hình & tạo cơ sở dữ liệu cafe_pos", "error", err.Error(), 0)
		return err
	}
	if err := c.Services().Start(ctx, supervisor.ServicePostgres); err != nil {
		report(2, "Lưu cấu hình & tạo cơ sở dữ liệu cafe_pos", "error", err.Error(), 0)
		return err
	}
	if err := bootstrap.EnsureDatabase(ctx, cmdRunner, layout, cfg.Postgres.Port, cfg.Postgres.User, in.DBPassword, cfg.Postgres.Database); err != nil {
		report(2, "Lưu cấu hình & tạo cơ sở dữ liệu cafe_pos", "error", err.Error(), 0)
		return err
	}
	report(2, "Lưu cấu hình & tạo cơ sở dữ liệu cafe_pos", "done", "Cơ sở dữ liệu cafe_pos đã sẵn sàng", 1)

	// Stage 4: Optional Windows Firewall rule (non-fatal if UAC cancelled).
	if in.OpenFirewall && in.LANEnabled {
		report(3, "Cấu hình Windows Firewall cho mạng LAN", "running", "Vui lòng xác nhận hộp thoại UAC nếu hiện ra...", -1)
		if err := sysnet.OpenFirewallRuleElevated(cfg.Server.Port); err != nil {
			report(3, "Cấu hình Windows Firewall cho mạng LAN", "warning", "Chưa mở Firewall (có thể mở lại ở mục Mạng LAN & QR).", 1)
		} else {
			time.Sleep(500 * time.Millisecond)
			report(3, "Cấu hình Windows Firewall cho mạng LAN", "done", fmt.Sprintf("Đã mở cổng TCP %d (Private)", cfg.Server.Port), 1)
		}
	} else {
		report(3, "Cấu hình Windows Firewall cho mạng LAN", "done", "Bỏ qua theo tùy chọn", 1)
	}

	// Stage 5: Start Open POS Server (runs embedded SQL migrations) & bootstrap Manager.
	report(4, "Khởi động Open POS Server & tạo Quản lý đầu tiên", "running", "Đang chạy migration và chờ /health...", -1)
	if err := c.Services().Start(ctx, supervisor.ServiceServer); err != nil {
		report(4, "Khởi động Open POS Server & tạo Quản lý đầu tiên", "error", err.Error(), 0)
		return err
	}
	baseURL := fmt.Sprintf("http://127.0.0.1:%d", cfg.Server.Port)
	if err := bootstrap.BootstrapManager(ctx, http.DefaultClient, baseURL, in.Manager); err != nil {
		report(4, "Khởi động Open POS Server & tạo Quản lý đầu tiên", "error", err.Error(), 0)
		return err
	}
	report(4, "Khởi động Open POS Server & tạo Quản lý đầu tiên", "done", "Tài khoản Quản lý đã sẵn sàng!", 1)

	c.mu.Lock()
	c.mode = ModeControlPanel
	c.mu.Unlock()
	c.notifyChange()
	return nil
}
```

Create `apps/launcher/internal/app/coordinator.go`:
```go
package app

import (
	"context"
	"fmt"
	"sync"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/provision"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/sysnet"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

type Coordinator struct {
	hooks HostHooks

	mu       sync.Mutex
	mode     Mode
	layout   workspace.Layout
	cfg      config.Config
	svc      supervisor.ServiceManager
	svcUnsub func()
	subs     map[int]func()
	nextSub  int
}

func NewCoordinator(hooks HostHooks) *Coordinator {
	return &Coordinator{
		hooks: hooks,
		mode:  ModeWizard,
		cfg:   config.Default(),
		subs:  make(map[int]func()),
	}
}

func (c *Coordinator) Boot(ctx context.Context, forceAutoStart bool) error {
	dir, _ := workspace.ResolvePointer(c.hooks.ExeDir, c.hooks.GetPref)
	if dir == "" {
		c.mu.Lock()
		c.mode = ModeWizard
		c.mu.Unlock()
		return nil
	}
	insp := workspace.Inspect(dir)
	if !insp.HasExistingInstallation {
		c.mu.Lock()
		c.mode = ModeWizard
		c.mu.Unlock()
		return nil
	}
	if err := c.OpenExistingWorkspace(ctx, dir); err != nil {
		return err
	}
	if forceAutoStart || c.Config().Behavior.AutoStartServices {
		go func() {
			_ = c.Services().StartAll(context.Background())
		}()
	}
	return nil
}

func (c *Coordinator) OpenExistingWorkspace(ctx context.Context, dir string) error {
	layout := workspace.NewLayout(dir)
	cfg, err := config.Load(layout.ConfigFile)
	if err != nil {
		return err
	}
	if c.hooks.SetPref != nil {
		_ = c.hooks.SetPref(workspace.PrefKeyDataDir, layout.Root)
	}
	if err := c.attachSupervisor(layout, cfg); err != nil {
		return err
	}
	c.mu.Lock()
	c.mode = ModeControlPanel
	c.mu.Unlock()
	c.notifyChange()
	return nil
}

func (c *Coordinator) attachSupervisor(layout workspace.Layout, cfg config.Config) error {
	sup, err := supervisor.NewProcessSupervisor(layout, cfg, func(msg string) {
		if c.hooks.Notify != nil {
			c.hooks.Notify("Open POS Launcher", msg)
		}
	})
	if err != nil {
		return err
	}

	c.mu.Lock()
	if c.svcUnsub != nil {
		c.svcUnsub()
	}
	if c.svc != nil {
		_ = c.svc.Close()
	}
	c.layout = layout
	c.cfg = cfg
	c.svc = sup
	c.svcUnsub = sup.Subscribe(func(supervisor.SystemSnapshot) { c.notifyChange() })
	c.mu.Unlock()
	return nil
}

func (c *Coordinator) ApplySettings(ctx context.Context, newCfg config.Config, restartServices bool) error {
	c.mu.Lock()
	layout := c.layout
	oldCfg := c.cfg
	svc := c.svc
	c.mu.Unlock()

	if err := config.Save(layout.ConfigFile, newCfg); err != nil {
		return err
	}
	// Preserve existing DB password when regenerating server .env.
	if pw, err := config.ReadDBPassword(layout.ServerEnvFile); err == nil {
		if err := config.WriteServerEnv(layout.ServerEnvFile, newCfg, layout.MediaDir, pw); err != nil {
			return err
		}
	}
	if c.hooks.SetOpenAtLogin != nil && oldCfg.Behavior.OpenAtLogin != newCfg.Behavior.OpenAtLogin {
		_ = c.hooks.SetOpenAtLogin(newCfg.Behavior.OpenAtLogin)
	}

	c.mu.Lock()
	c.cfg = newCfg
	c.mu.Unlock()
	if svc != nil {
		svc.UpdateConfig(newCfg)
		if restartServices {
			if err := svc.StopAll(ctx); err != nil {
				return err
			}
			if err := svc.StartAll(ctx); err != nil {
				return err
			}
		}
	}
	c.notifyChange()
	return nil
}

func (c *Coordinator) SwitchDataDir(ctx context.Context, newDir string) error {
	if svc := c.Services(); svc != nil {
		_ = svc.StopAll(ctx)
	}
	if workspace.Inspect(newDir).HasExistingInstallation {
		return c.OpenExistingWorkspace(ctx, newDir)
	}
	if c.hooks.SetPref != nil {
		_ = c.hooks.SetPref(workspace.PrefKeyDataDir, "")
	}
	c.mu.Lock()
	c.mode = ModeWizard
	c.layout = workspace.NewLayout(newDir)
	c.mu.Unlock()
	c.notifyChange()
	return nil
}

func (c *Coordinator) Mode() Mode {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.mode
}

func (c *Coordinator) Layout() workspace.Layout {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.layout
}

func (c *Coordinator) Config() config.Config {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cfg
}

func (c *Coordinator) Services() supervisor.ServiceManager {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.svc
}

func (c *Coordinator) Snapshot() supervisor.SystemSnapshot {
	if svc := c.Services(); svc != nil {
		return svc.Snapshot()
	}
	cfg := c.Config()
	return supervisor.SystemSnapshot{
		Postgres: supervisor.ServiceStatus{ID: supervisor.ServicePostgres, State: supervisor.StateStopped, Port: cfg.Postgres.Port},
		Server:   supervisor.ServiceStatus{ID: supervisor.ServiceServer, State: supervisor.StateStopped, Port: cfg.Server.Port},
	}
}

func (c *Coordinator) Hooks() HostHooks { return c.hooks }

func (c *Coordinator) DetectComponents(dir string) provision.Detection {
	return provision.Detect(workspace.NewLayout(dir), c.hooks.ExeDir)
}

func (c *Coordinator) FirewallStatus(ctx context.Context) bool {
	ok, _ := sysnet.CheckFirewallRule(ctx, c.Config().Server.Port)
	return ok
}

func (c *Coordinator) OpenFirewall() error {
	return sysnet.OpenFirewallRuleElevated(c.Config().Server.Port)
}

func (c *Coordinator) LocalPOSURL() string {
	return fmt.Sprintf("http://127.0.0.1:%d", c.Config().Server.Port)
}

func (c *Coordinator) LocalGuestURL() string {
	return fmt.Sprintf("http://127.0.0.1:%d/guest/", c.Config().Server.Port)
}

func (c *Coordinator) Subscribe(fn func()) func() {
	c.mu.Lock()
	id := c.nextSub
	c.nextSub++
	c.subs[id] = fn
	c.mu.Unlock()
	return func() {
		c.mu.Lock()
		delete(c.subs, id)
		c.mu.Unlock()
	}
}

func (c *Coordinator) notifyChange() {
	c.mu.Lock()
	subs := make([]func(), 0, len(c.subs))
	for _, fn := range c.subs {
		subs = append(subs, fn)
	}
	c.mu.Unlock()
	for _, fn := range subs {
		fn()
	}
}

func (c *Coordinator) Shutdown(ctx context.Context) error {
	c.mu.Lock()
	svc := c.svc
	unsub := c.svcUnsub
	c.svcUnsub = nil
	c.mu.Unlock()
	if unsub != nil {
		unsub()
	}
	if svc == nil {
		return nil
	}
	stopErr := svc.StopAll(ctx)
	closeErr := svc.Close()
	if stopErr != nil {
		return stopErr
	}
	return closeErr
}
```

- [ ] **Step 4: Run tests to verify pass**

Run: `Push-Location apps/launcher; go test -race -v ./internal/app/...; Pop-Location`
Expected: PASS.

- [ ] **Step 5: Commit**

```powershell
git add apps/launcher/internal/app/
git commit -m "feat(launcher): add application coordinator and 6-stage wizard pipeline"
```

---

### Task 9: MyGo Native UI Theme, Monochrome SVG Icons & Shared Components (`internal/ui`)

**Files:**
- Create: `apps/launcher/internal/ui/theme.go`
- Create: `apps/launcher/internal/ui/icons.go`
- Create: `apps/launcher/internal/ui/components.go`
- Test: `apps/launcher/internal/ui/theme_test.go`

**Interfaces:**
- Consumes: `github.com/egoist/mygo/ui`, `github.com/egoist/mygo/style`, `internal/config`, `internal/supervisor`.
- Produces:
  - `func ResolveTheme(pref string, systemDark bool) *ui.Theme`
  - `var IconHome, IconTerminal, IconWifi, IconSettings, IconPlay, IconSquare, IconRefresh, IconFolder, IconExternal, IconCopy, IconShield, IconDatabase, IconServer, IconCheck, IconAlert *ui.SVG`
  - `func Card(children func())`
  - `func StatusBadge(state func() supervisor.ServiceState, healthy func() bool)`
  - `func FieldError(msg func() string)`
  - `func SettingSwitchRow(title, desc string, sig *ui.Signal[bool], disabled bool, badgeText string)`

- [ ] **Step 1: Write the failing test**

Create `apps/launcher/internal/ui/theme_test.go`:
```go
package launcherui

import (
	"testing"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	"github.com/egoist/mygo/ui"
)

func TestResolveTheme_LightAndDarkTokens(t *testing.T) {
	light := ResolveTheme(config.ThemeLight, true)
	if light.Dark {
		t.Fatalf("expected light theme")
	}
	dark := ResolveTheme(config.ThemeDark, false)
	if !dark.Dark {
		t.Fatalf("expected dark theme")
	}
	sysDark := ResolveTheme(config.ThemeSystem, true)
	if !sysDark.Dark {
		t.Fatalf("expected system dark theme")
	}
}

func TestSharedComponents_NoUntrackedReads(t *testing.T) {
	st := ui.NewSignal(supervisor.StateRunning)
	ok := ui.NewSignal(true)
	sw := ui.NewSignal(false)

	tt := ui.NewTester(func() {
		ui.Themed(ResolveTheme(config.ThemeLight, false)).Children(func() {
			Card(func() {
				StatusBadge(st.Get, ok.Get)
				SettingSwitchRow("Khởi động cùng Windows", "Tự mở khi bật máy", sw, false, "")
			})
		})
	}, 640, 400)

	if !tt.HasText("Đang chạy") {
		t.Errorf("expected Đang chạy badge, got %q", tt.Texts())
	}
	st.Set(supervisor.StateStopped)
	if !tt.HasText("Đã dừng") {
		t.Errorf("expected Đã dừng after signal update, got %q", tt.Texts())
	}
	assertCleanTester(t, tt)
}

func assertCleanTester(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
	if se := tt.StaticEffects(); len(se) > 0 {
		t.Errorf("static effects: %v", se)
	}
	if ow := tt.OwnedWrites(); len(ow) > 0 {
		t.Errorf("owned writes: %v", ow)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `Push-Location apps/launcher; go test -v ./internal/ui/...; Pop-Location`
Expected: FAIL — package undefined.

- [ ] **Step 3: Implement `theme.go`, `icons.go`, `components.go`**

Create `apps/launcher/internal/ui/theme.go`:
```go
package launcherui

import (
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	mayCoffeeLight = func() *ui.Theme {
		t := ui.LightTheme()
		t.Dark = false
		t.Background = s.Hex("#F7F2EA")
		t.Surface = s.Hex("#FFFDF9")
		t.SurfaceHover = s.Hex("#EFE7DC")
		t.SurfacePressed = s.Hex("#EFE2D0")
		t.Border = s.Hex("#E2D6C6")
		t.BorderStrong = s.Hex("#D8C9B6")
		t.Text = s.Hex("#2B1810")
		t.TextMuted = s.Hex("#6F5A4B")
		t.Accent = s.Hex("#6B3A1E")
		t.AccentHover = s.Hex("#4A2310")
		t.AccentPressed = s.Hex("#3A1A0B")
		t.AccentText = s.Hex("#FFFAF2")
		t.Selection = s.Hex("#F3E6D8")
		t.Focus = s.Hex("#8C4F24")
		t.Success = s.Hex("#2F7D4F")
		t.Warning = s.Hex("#B7791F")
		t.Danger = s.Hex("#B42318")
		t.Radius = 8
		t.FontSize = 14
		return t
	}()

	mayCoffeeDark = func() *ui.Theme {
		t := ui.DarkTheme()
		t.Dark = true
		t.Background = s.Hex("#1A110C")
		t.Surface = s.Hex("#241811")
		t.SurfaceHover = s.Hex("#2E2017")
		t.SurfacePressed = s.Hex("#33241A")
		t.Border = s.Hex("#3A2A1F")
		t.BorderStrong = s.Hex("#443225")
		t.Text = s.Hex("#F3E9DC")
		t.TextMuted = s.Hex("#B9A593")
		t.Accent = s.Hex("#D9A66B")
		t.AccentHover = s.Hex("#E6BB88")
		t.AccentPressed = s.Hex("#C99252")
		t.AccentText = s.Hex("#1A110C")
		t.Selection = s.Hex("#3A2818")
		t.Focus = s.Hex("#D9A66B")
		t.Success = s.Hex("#6FBF8A")
		t.Warning = s.Hex("#F2C14E")
		t.Danger = s.Hex("#F07167")
		t.Radius = 8
		t.FontSize = 14
		return t
	}()
)

func ResolveTheme(pref string, systemDark bool) *ui.Theme {
	switch pref {
	case config.ThemeLight:
		return mayCoffeeLight
	case config.ThemeDark:
		return mayCoffeeDark
	default:
		if systemDark {
			return mayCoffeeDark
		}
		return mayCoffeeLight
	}
}
```

Create `apps/launcher/internal/ui/icons.go`:
```go
package launcherui

import "github.com/egoist/mygo/ui"

func mustIcon(body string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">` + body + `</svg>`))
}

var (
	IconHome     = mustIcon(`<path d="M3 10.5 12 3l9 7.5"/><path d="M5 9.5V20h14V9.5"/>`)
	IconTerminal = mustIcon(`<polyline points="4 17 10 11 4 5"/><line x1="12" y1="19" x2="20" y2="19"/>`)
	IconWifi     = mustIcon(`<path d="M5 12.55a11 11 0 0 1 14.08 0"/><path d="M8.53 16.11a6 6 0 0 1 6.95 0"/><line x1="12" y1="20" x2="12.01" y2="20"/>`)
	IconSettings = mustIcon(`<circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09a1.65 1.65 0 0 0-1-1.51 1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09a1.65 1.65 0 0 0 1.51-1 1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33h.01A1.65 1.65 0 0 0 10 3.09V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51h.01a1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82v.01a1.65 1.65 0 0 0 1.51 1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"/>`)
	IconPlay     = mustIcon(`<polygon points="6 4 20 12 6 20 6 4"/>`)
	IconSquare   = mustIcon(`<rect x="5" y="5" width="14" height="14" rx="2"/>`)
	IconRefresh  = mustIcon(`<polyline points="23 4 23 10 17 10"/><path d="M20.49 15a9 9 0 1 1-2.12-9.36L23 10"/>`)
	IconFolder   = mustIcon(`<path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"/>`)
	IconExternal = mustIcon(`<path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6"/><polyline points="15 3 21 3 21 9"/><line x1="10" y1="14" x2="21" y2="3"/>`)
	IconCopy     = mustIcon(`<rect x="9" y="9" width="13" height="13" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/>`)
	IconShield   = mustIcon(`<path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/>`)
	IconDatabase = mustIcon(`<ellipse cx="12" cy="5" rx="9" ry="3"/><path d="M21 12c0 1.66-4 3-9 3s-9-1.34-9-3"/><path d="M3 5v14c0 1.66 4 3 9 3s9-1.34 9-3V5"/>`)
	IconServer   = mustIcon(`<rect x="2" y="3" width="20" height="8" rx="2"/><rect x="2" y="13" width="20" height="8" rx="2"/><line x1="6" y1="7" x2="6.01" y2="7"/><line x1="6" y1="17" x2="6.01" y2="17"/>`)
	IconCheck    = mustIcon(`<polyline points="20 6 9 17 4 12"/>`)
	IconAlert    = mustIcon(`<circle cx="12" cy="12" r="10"/><line x1="12" y1="8" x2="12" y2="12"/><line x1="12" y1="16" x2="12.01" y2="16"/>`)
)
```

Create `apps/launcher/internal/ui/components.go`:
```go
package launcherui

import (
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	cardStyle = s.Of(
		s.Background(s.Palette.Surface),
		s.Border(1, s.Palette.Border),
		s.Radius(10),
		s.Padding(16),
		s.Gap(12),
		s.Width(s.Fill),
	)
	pageTitleStyle   = s.Of(s.FontSize(20), s.FontWeight(s.Bold))
	sectionHeadStyle = s.Of(s.FontSize(15), s.FontWeight(s.SemiBold))
	mutedTextStyle   = s.Of(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
	monoTextStyle    = s.Of(s.Font("Consolas"), s.FontSize(13))
	labelStyle       = s.Of(s.FontSize(13), s.FontWeight(s.Medium))
)

func Card(children func()) {
	ui.Column().Style(cardStyle).Children(children)
}

func StatusBadge(state func() supervisor.ServiceState, healthy func() bool) {
	ui.Row().Style(
		s.Align(s.Center),
		s.Gap(6),
		s.Padding(4, 10),
		s.Radius(999),
		s.Border(1, s.Palette.Border),
		s.Background(s.Palette.SurfaceHover),
	).Children(func() {
		ui.Box().Style(s.Dynamic(func() s.Attr {
			c := s.Palette.TextMuted
			switch state() {
			case supervisor.StateRunning:
				if healthy() {
					c = s.Palette.Success
				} else {
					c = s.Palette.Warning
				}
			case supervisor.StateStarting, supervisor.StateStopping:
				c = s.Palette.Warning
			case supervisor.StateError:
				c = s.Palette.Danger
			}
			return s.Of(s.Width(8), s.Height(8), s.Radius(4), s.Background(c))
		}))
		ui.Text(func() string {
			switch state() {
			case supervisor.StateRunning:
				if healthy() {
					return "Đang chạy"
				}
				return "Đang kiểm tra"
			case supervisor.StateStarting:
				return "Đang khởi động..."
			case supervisor.StateStopping:
				return "Đang dừng..."
			case supervisor.StateError:
				return "Lỗi"
			default:
				return "Đã dừng"
			}
		}).Style(s.FontSize(12), s.FontWeight(s.Medium))
	})
}

func FieldError(msg func() string) {
	ui.Show(func() bool { return msg() != "" }, func() {
		ui.Text(msg).Style(s.FontSize(12), s.TextColor(s.Palette.Danger))
	})
}

func SettingSwitchRow(title, desc string, sig *ui.Signal[bool], disabled bool, badgeText string) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12), s.Padding(6, 0)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(title).Style(s.FontSize(14), s.FontWeight(s.Medium))
				if badgeText != "" {
					ui.Badge(badgeText)
				}
			})
			ui.Text(desc).Style(mutedTextStyle)
		})
		sw := ui.Switch(sig, "").Label(title)
		if disabled {
			sw.Disabled(true)
		}
	})
}
```

- [ ] **Step 4: Run tests and `mygo vet`**

Run: `Push-Location apps/launcher; go tool mygo vet; go test -race -v ./internal/ui/...; Pop-Location`
Expected: PASS, zero vet warnings.

- [ ] **Step 5: Commit**

```powershell
git add apps/launcher/internal/ui/theme.go apps/launcher/internal/ui/icons.go apps/launcher/internal/ui/components.go apps/launcher/internal/ui/theme_test.go
git commit -m "feat(launcher): add MAY Coffee theme, SVG icons, and shared Native UI components"
```

---

### Task 10: 4-Step Setup Wizard Native UI (`internal/ui/wizard.go`)

**Files:**
- Create: `apps/launcher/internal/ui/wizard.go`
- Test: `apps/launcher/internal/ui/wizard_test.go`

**Interfaces:**
- Consumes: `internal/app.Coordinator`, `internal/workspace`, `internal/config`, `internal/bootstrap`, `internal/provision`, `internal/sysnet`, `theme.go`, `icons.go`, `components.go`.
- Produces:
  - `type DialogHooks struct { PickDir func(title string) string; PickFile func(title string, exts []string) string }`
  - `func WizardView(coord *app.Coordinator, dialogs DialogHooks)`

- [ ] **Step 1: Write the failing test**

Create `apps/launcher/internal/ui/wizard_test.go`:
```go
package launcherui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/app"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
	"github.com/egoist/mygo/ui"
)

func TestWizardView_StepNavigationAndInlineValidation(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "OpenPOS")
	coord := app.NewCoordinator(app.HostHooks{ExeDir: t.TempDir()})
	dialogs := DialogHooks{
		PickDir: func(string) string { return dataDir },
	}

	tt := ui.NewTester(func() {
		ui.Themed(ResolveTheme(config.ThemeLight, false)).Children(func() {
			WizardView(coord, dialogs)
		})
	}, 960, 640)

	// Step 1: pick writable dir and advance to Step 2.
	if err := tt.Click("Chọn thư mục..."); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Tiếp tục"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("PostgreSQL 18") || !tt.HasText("Open POS Server") {
		t.Fatalf("expected Step 2 runtime cards, texts=%q", tt.Texts())
	}

	// Advance to Step 3 and submit with empty PIN -> inline error appears.
	if err := tt.Click("Tiếp tục"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Bắt đầu cài đặt"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Mã PIN phải gồm từ 4 đến 8 chữ số.") {
		t.Errorf("expected inline PIN error, texts=%q", tt.Texts())
	}
	assertCleanTester(t, tt)
}

func TestWizardView_DetectsExistingDataBanner(t *testing.T) {
	dir := t.TempDir()
	l := workspace.NewLayout(dir)
	_ = l.EnsureDirs()
	_ = os.MkdirAll(l.PGDataDir, 0o755)
	_ = os.WriteFile(filepath.Join(l.PGDataDir, "PG_VERSION"), []byte("18\n"), 0o644)
	_ = config.Save(l.ConfigFile, config.Default())

	coord := app.NewCoordinator(app.HostHooks{ExeDir: t.TempDir()})
	tt := ui.NewTester(func() {
		ui.Themed(ResolveTheme(config.ThemeLight, false)).Children(func() {
			WizardView(coord, DialogHooks{PickDir: func(string) string { return dir }})
		})
	}, 960, 640)

	if err := tt.Click("Chọn thư mục..."); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Mở lại dữ liệu có sẵn") {
		t.Errorf("expected existing installation banner, texts=%q", tt.Texts())
	}
	assertCleanTester(t, tt)
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `Push-Location apps/launcher; go test -v ./internal/ui/...; Pop-Location`
Expected: FAIL — `WizardView` undefined.

- [ ] **Step 3: Implement `apps/launcher/internal/ui/wizard.go`**

Create `apps/launcher/internal/ui/wizard.go`:
```go
package launcherui

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/app"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/bootstrap"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/provision"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/sysnet"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type DialogHooks struct {
	PickDir  func(title string) string
	PickFile func(title string, exts []string) string
}

func WizardView(coord *app.Coordinator, dialogs DialogHooks) {
	c := ui.Current()
	step := ui.NewSignal(1)

	// Step 1 state
	dataDir := ui.NewSignal(workspace.DefaultWindowsDir)
	dirValidation := ui.NewMemo(func() workspace.ValidationResult {
		return workspace.ValidateTarget(dataDir.Get())
	})
	dirInspection := ui.NewMemo(func() workspace.Inspection {
		return workspace.Inspect(dataDir.Get())
	})

	// Step 2 state
	pgOverride := ui.NewSignal("")
	srvOverride := ui.NewSignal("")
	detection := ui.NewMemo(func() provision.Detection {
		return coord.DetectComponents(dataDir.Get())
	})

	// Step 3 state
	displayName := ui.NewSignal("Quản lý cửa hàng")
	loginCode := ui.NewSignal("MGR01")
	pin := ui.NewSignal("")
	confirmPin := ui.NewSignal("")
	showPin := ui.NewSignal(false)

	serverPortStr := ui.NewSignal("8080")
	pgPortStr := ui.NewSignal("5432")
	lanEnabled := ui.NewSignal(true)
	openFirewall := ui.NewSignal(true)

	adapters, _ := sysnet.DiscoverLANIPs()
	ipList := make([]string, 0, len(adapters))
	defaultIP := ""
	for _, a := range adapters {
		ipList = append(ipList, a.IP)
		if defaultIP == "" && a.Preferred {
			defaultIP = a.IP
		}
	}
	if defaultIP == "" && len(ipList) > 0 {
		defaultIP = ipList[0]
	}
	lanIP := ui.NewSignal(defaultIP)
	lanIPOptions := ui.NewSignalFunc(ipList, slices.Equal)

	advancedOpen := ui.NewSignal(false)
	initPW, _ := config.GenerateDBPassword()
	dbPassword := ui.NewSignal(initPW)
	showDBPass := ui.NewSignal(false)

	errName := ui.NewSignal("")
	errCode := ui.NewSignal("")
	errPin := ui.NewSignal("")
	errConfirmPin := ui.NewSignal("")
	errPorts := ui.NewSignal("")

	// Step 4 state
	stepStates := ui.NewSignalFunc([]app.SetupStepState{
		{Index: 0, Title: "Cài đặt PostgreSQL 18 & Open POS Server", Status: "pending"},
		{Index: 1, Title: "Khởi tạo cơ sở dữ liệu PostgreSQL 18", Status: "pending"},
		{Index: 2, Title: "Lưu cấu hình & tạo cơ sở dữ liệu cafe_pos", Status: "pending"},
		{Index: 3, Title: "Cấu hình Windows Firewall cho mạng LAN", Status: "pending"},
		{Index: 4, Title: "Khởi động Open POS Server & tạo Quản lý đầu tiên", Status: "pending"},
	}, nil)
	runningSetup := ui.NewSignal(false)
	setupErr := ui.NewSignal("")

	runPipeline := func() {
		srvPort, _ := strconv.Atoi(strings.TrimSpace(serverPortStr.Peek()))
		pgPort, _ := strconv.Atoi(strings.TrimSpace(pgPortStr.Peek()))
		in := app.WizardInput{
			DataDir:             strings.TrimSpace(dataDir.Peek()),
			PGLocalOverride:     pgOverride.Peek(),
			ServerLocalOverride: srvOverride.Peek(),
			PGPort:              pgPort,
			ServerPort:          srvPort,
			DBPassword:          dbPassword.Peek(),
			LANEnabled:          lanEnabled.Peek(),
			LANIP:               lanIP.Peek(),
			OpenFirewall:        openFirewall.Peek(),
			Manager: bootstrap.ManagerInput{
				DisplayName: displayName.Peek(),
				LoginCode:   loginCode.Peek(),
				Pin:         pin.Peek(),
				ConfirmPin:  confirmPin.Peek(),
			},
		}
		runningSetup.Set(true)
		setupErr.Set("")
		go func() {
			err := coord.RunWizardSetup(context.Background(), in, func(st app.SetupStepState) {
				c.Post(func() {
					cur := slices.Clone(stepStates.Peek())
					if st.Index >= 0 && st.Index < len(cur) {
						cur[st.Index] = st
						stepStates.Set(cur)
					}
				})
			})
			c.Post(func() {
				runningSetup.Set(false)
				if err != nil {
					setupErr.Set(err.Error())
				} else {
					c.Toast("Thiết lập Open POS hoàn tất!")
				}
			})
		}()
	}

	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(28, 24), s.Gap(20)).Children(func() {
			ui.Column().Style(s.Width(680), s.Gap(16)).Children(func() {
				// Header + 4-step indicator
				ui.Column().Style(s.Gap(4)).Children(func() {
					ui.Text("Thiết lập Open POS Launcher").Style(pageTitleStyle)
					ui.Text("Cài đặt cơ sở dữ liệu PostgreSQL 18 và máy chủ POS trong vài bước.").Style(mutedTextStyle)
				})
				ui.Row().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
					for i, label := range []string{"1. Thư mục", "2. Thành phần", "3. Cấu hình", "4. Khởi tạo"} {
						idx := i + 1
						ui.Box().Style(s.Dynamic(func() s.Attr {
							bg := s.Palette.SurfaceHover
							fg := s.Palette.TextMuted
							if step.Get() == idx {
								bg = s.Palette.Accent
								fg = s.Palette.AccentText
							} else if step.Get() > idx {
								bg = s.Palette.Selection
								fg = s.Palette.Text
							}
							return s.Of(s.Grow(1), s.Padding(8, 10), s.Radius(8), s.Background(bg), s.TextColor(fg), s.Align(s.Center))
						})).Children(func() {
							ui.Text(label).Style(s.FontSize(12), s.FontWeight(s.SemiBold))
						})
					}
				})

				// Step 1
				ui.Show(func() bool { return step.Get() == 1 }, func() {
					Card(func() {
						ui.Text("Chọn thư mục lưu dữ liệu quán").Style(sectionHeadStyle)
						ui.Text("Mọi dữ liệu bán hàng, ảnh thực đơn, log và runtime đều nằm gọn trong thư mục này.").Style(mutedTextStyle)
						ui.Row().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
							ui.TextInput(dataDir).Label("Thư mục dữ liệu").Style(s.Grow(1))
							ui.Button("Chọn thư mục...").OnClick(func() {
								if dialogs.PickDir != nil {
									if picked := dialogs.PickDir("Chọn thư mục dữ liệu Open POS"); picked != "" {
										dataDir.Set(picked)
									}
								}
							})
						})
						FieldError(func() string { return dirValidation.Get().Error })
						ui.Show(func() bool { return len(dirValidation.Get().Warnings) > 0 }, func() {
							ui.Text(func() string {
								return strings.Join(dirValidation.Get().Warnings, " ")
							}).Style(s.FontSize(12), s.TextColor(s.Palette.Warning))
						})
						ui.Show(func() bool { return dirInspection.Get().HasExistingInstallation }, func() {
							ui.Row().Style(s.Padding(12), s.Radius(8), s.Background(s.Palette.Selection), s.Align(s.Center), s.Gap(12), s.Width(s.Fill)).Children(func() {
								ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
									ui.Text("Phát hiện dữ liệu Open POS có sẵn").Style(s.FontWeight(s.SemiBold))
									ui.Text("Bạn có thể kết nối lại dữ liệu cũ mà không khởi tạo lại cơ sở dữ liệu.").Style(mutedTextStyle)
								})
								ui.PrimaryButton("Mở lại dữ liệu có sẵn").OnClick(func() {
									dir := dataDir.Peek()
									go func() {
										err := coord.OpenExistingWorkspace(context.Background(), dir)
										c.Post(func() {
											if err != nil {
												c.AddToast(ui.Toast{Title: "Không mở được dữ liệu cũ", Description: err.Error(), Type: "error"})
											}
										})
									}()
								})
							})
						})
						ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
							ui.PrimaryButton("Tiếp tục").Disabled(func() bool { return !dirValidation.Get().Valid }).OnClick(func() {
								step.Set(2)
							})
						})
					})
				})

				// Step 2
				ui.Show(func() bool { return step.Get() == 2 }, func() {
					Card(func() {
						ui.Text("Thành phần cài đặt (Hybrid)").Style(sectionHeadStyle)
						ui.Text("Ưu tiên dùng file có sẵn; nếu chưa có Launcher sẽ tự tải và kiểm tra SHA256.").Style(mutedTextStyle)

						// Postgres card
						ui.Row().Style(s.Padding(12), s.Radius(8), s.Border(1, s.Palette.Border), s.Align(s.Center), s.Gap(12), s.Width(s.Fill)).Children(func() {
							ui.Icon(IconDatabase)
							ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
								ui.Text("PostgreSQL 18").Style(s.FontWeight(s.SemiBold))
								ui.Text(func() string {
									if p := pgOverride.Get(); p != "" {
										return "Tệp local: " + p
									}
									return detection.Get().Postgres.Detail
								}).Style(mutedTextStyle)
							})
							ui.Button("Chọn file local...").OnClick(func() {
								if dialogs.PickFile != nil {
									if p := dialogs.PickFile("Chọn gói PostgreSQL 18 (.zip)", []string{"zip"}); p != "" {
										pgOverride.Set(p)
									}
								}
							})
						})

						// Open POS Server card
						ui.Row().Style(s.Padding(12), s.Radius(8), s.Border(1, s.Palette.Border), s.Align(s.Center), s.Gap(12), s.Width(s.Fill)).Children(func() {
							ui.Icon(IconServer)
							ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
								ui.Text("Open POS Server").Style(s.FontWeight(s.SemiBold))
								ui.Text(func() string {
									if p := srvOverride.Get(); p != "" {
										return "Tệp local: " + p
									}
									return detection.Get().Server.Detail
								}).Style(mutedTextStyle)
							})
							ui.Button("Chọn file local...").OnClick(func() {
								if dialogs.PickFile != nil {
									if p := dialogs.PickFile("Chọn open-pos.exe hoặc gói .zip", []string{"exe", "zip"}); p != "" {
										srvOverride.Set(p)
									}
								}
							})
						})

						ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween)).Children(func() {
							ui.Button("Quay lại").OnClick(func() { step.Set(1) })
							ui.PrimaryButton("Tiếp tục").OnClick(func() { step.Set(3) })
						})
					})
				})

				// Step 3
				ui.Show(func() bool { return step.Get() == 3 }, func() {
					Card(func() {
						ui.Text("Tài khoản Quản lý đầu tiên").Style(sectionHeadStyle)
						ui.Row().Style(s.Gap(12), s.Width(s.Fill)).Children(func() {
							ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
								ui.Text("Tên hiển thị *").Style(labelStyle)
								ui.TextInput(displayName).Label("Tên hiển thị").Style(s.Width(s.Fill))
								FieldError(errName.Get)
							})
							ui.Column().Style(s.Width(200), s.Gap(4)).Children(func() {
								ui.Text("Mã đăng nhập *").Style(labelStyle)
								ui.TextInput(loginCode).Label("Mã đăng nhập").Style(s.Width(s.Fill))
								FieldError(errCode.Get)
							})
						})
						ui.Row().Style(s.Gap(12), s.Width(s.Fill)).Children(func() {
							ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
								ui.Text("Mã PIN (4–8 chữ số) *").Style(labelStyle)
								ui.TextInput(pin).Password(func() bool { return !showPin.Get() }).Label("Mã PIN").Style(s.Width(s.Fill))
								FieldError(errPin.Get)
							})
							ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
								ui.Text("Xác nhận mã PIN *").Style(labelStyle)
								ui.TextInput(confirmPin).Password(func() bool { return !showPin.Get() }).Label("Xác nhận mã PIN").Style(s.Width(s.Fill))
								FieldError(errConfirmPin.Get)
							})
						})
						ui.Checkbox(showPin, "Hiện mã PIN")

						ui.Text("Cổng & Mạng LAN").Style(sectionHeadStyle)
						ui.Row().Style(s.Gap(12), s.Width(s.Fill), s.Align(s.Center)).Children(func() {
							ui.Column().Style(s.Width(160), s.Gap(4)).Children(func() {
								ui.Text("Cổng Open POS").Style(labelStyle)
								ui.TextInput(serverPortStr).Label("Cổng Open POS").Style(s.Width(s.Fill))
							})
							ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
								ui.Text("Địa chỉ IP mạng LAN").Style(labelStyle)
								ui.Select(lanIP, lanIPOptions).Label("Địa chỉ IP mạng LAN").Style(s.Width(s.Fill))
							})
						})
						ui.Checkbox(lanEnabled, "Cho phép thiết bị nhân viên truy cập qua mạng LAN")
						ui.Checkbox(openFirewall, "Tự động mở Windows Firewall cho mạng nội bộ (hỏi UAC 1 lần)")
						FieldError(errPorts.Get)

						ui.Collapsible("Nâng cao (Cổng & mật khẩu PostgreSQL)", advancedOpen, func() {
							ui.Column().Style(s.Gap(10), s.Padding(8, 0)).Children(func() {
								ui.Column().Style(s.Width(180), s.Gap(4)).Children(func() {
									ui.Text("Cổng PostgreSQL (chỉ localhost)").Style(labelStyle)
									ui.TextInput(pgPortStr).Label("Cổng PostgreSQL").Style(s.Width(s.Fill))
								})
								ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
									ui.Text("Mật khẩu DB PostgreSQL (tự sinh mạnh)").Style(labelStyle)
									ui.Row().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
										ui.TextInput(dbPassword).Password(func() bool { return !showDBPass.Get() }).Label("Mật khẩu DB").Style(s.Grow(1))
										ui.Button("Tạo lại").OnClick(func() {
											if pw, err := config.GenerateDBPassword(); err == nil {
												dbPassword.Set(pw)
											}
										})
									})
									ui.Checkbox(showDBPass, "Hiện mật khẩu DB")
								})
							})
						})

						ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween)).Children(func() {
							ui.Button("Quay lại").OnClick(func() { step.Set(2) })
							ui.PrimaryButton("Bắt đầu cài đặt").OnClick(func() {
								fe := bootstrap.ValidateManagerInput(bootstrap.ManagerInput{
									DisplayName: displayName.Peek(),
									LoginCode:   loginCode.Peek(),
									Pin:         pin.Peek(),
									ConfirmPin:  confirmPin.Peek(),
								})
								errName.Set(fe["display_name"])
								errCode.Set(fe["login_code"])
								errPin.Set(fe["pin"])
								errConfirmPin.Set(fe["confirm_pin"])

								srvPort, serr := strconv.Atoi(strings.TrimSpace(serverPortStr.Peek()))
								pgPort, perr := strconv.Atoi(strings.TrimSpace(pgPortStr.Peek()))
								pErr := ""
								switch {
								case serr != nil || srvPort < 1 || srvPort > 65535:
									pErr = "Cổng Open POS không hợp lệ (1–65535)."
								case perr != nil || pgPort < 1 || pgPort > 65535:
									pErr = "Cổng PostgreSQL không hợp lệ (1–65535)."
								case srvPort == pgPort:
									pErr = "Cổng Open POS và PostgreSQL không được trùng nhau."
								case !sysnet.IsTCPPortAvailable("127.0.0.1", srvPort):
									pErr = fmt.Sprintf("Cổng %d đang được ứng dụng khác sử dụng.", srvPort)
								case !sysnet.IsTCPPortAvailable("127.0.0.1", pgPort):
									pErr = fmt.Sprintf("Cổng PostgreSQL %d đang được sử dụng.", pgPort)
								}
								errPorts.Set(pErr)
								if len(fe) > 0 || pErr != "" {
									return
								}
								step.Set(4)
								runPipeline()
							})
						})
					})
				})

				// Step 4
				ui.Show(func() bool { return step.Get() == 4 }, func() {
					Card(func() {
						ui.Text("Đang khởi tạo hệ thống").Style(sectionHeadStyle)
						ui.For(stepStates, func(st app.SetupStepState) int { return st.Index }, func(st app.SetupStepState) {
							ui.Column().Style(s.Gap(4), s.Padding(6, 0), s.Width(s.Fill)).Children(func() {
								ui.Row().Style(s.Align(s.Center), s.Justify(s.SpaceBetween), s.Width(s.Fill)).Children(func() {
									ui.Text(st.Title).Style(s.FontWeight(s.Medium))
									ui.Text(st.Status).Style(mutedTextStyle)
								})
								if st.Detail != "" {
									ui.Text(st.Detail).Style(mutedTextStyle)
								}
								if st.Status == "running" {
									ui.ProgressBar(st.Progress).Label(st.Title)
								}
							})
						})
						FieldError(setupErr.Get)
						ui.Show(func() bool { return setupErr.Get() != "" && !runningSetup.Get() }, func() {
							ui.Row().Style(s.Gap(8), s.Justify(s.End), s.Width(s.Fill)).Children(func() {
								ui.Button("Quay lại cấu hình").OnClick(func() { step.Set(3) })
								ui.PrimaryButton("Thử lại").OnClick(runPipeline)
							})
						})
					})
				})
			})
		})
	})
}
```

- [ ] **Step 4: Run tests and `mygo vet`**

Run: `Push-Location apps/launcher; go tool mygo vet; go test -race -v ./internal/ui/...; Pop-Location`
Expected: PASS, zero vet warnings, zero untracked signal reads.

- [ ] **Step 5: Commit**

```powershell
git add apps/launcher/internal/ui/wizard.go apps/launcher/internal/ui/wizard_test.go
git commit -m "feat(launcher): add 4-step Setup Wizard Native UI with inline validation"
```

---

### Task 11: Control Panel Native UI — Overview, Logs, LAN & QR, Settings (`internal/ui`)

**Files:**
- Create: `apps/launcher/internal/ui/overview.go`
- Create: `apps/launcher/internal/ui/logs.go`
- Create: `apps/launcher/internal/ui/lan.go`
- Create: `apps/launcher/internal/ui/settings.go`
- Create: `apps/launcher/internal/ui/shell.go`
- Test: `apps/launcher/internal/ui/shell_test.go`

**Interfaces:**
- Consumes: `internal/app.Coordinator`, `internal/supervisor`, `internal/config`, `internal/sysnet`, `theme.go`, `icons.go`, `components.go`, `wizard.go`.
- Produces:
  - `func AppView(coord *app.Coordinator, dialogs DialogHooks)` (complete root view switching cleanly between `WizardView` and Control Panel `ui.Sidebar` shell).

- [ ] **Step 1: Write the failing test**

Create `apps/launcher/internal/ui/shell_test.go`:
```go
package launcherui

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/app"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
	"github.com/egoist/mygo/ui"
)

func newConfiguredCoordinator(t *testing.T) *app.Coordinator {
	t.Helper()
	dir := t.TempDir()
	l := workspace.NewLayout(dir)
	_ = l.EnsureDirs()
	_ = os.MkdirAll(l.PGDataDir, 0o755)
	_ = os.WriteFile(filepath.Join(l.PGDataDir, "PG_VERSION"), []byte("18\n"), 0o644)
	cfg := config.Default()
	cfg.Server.LANIP = "192.168.1.50"
	_ = config.Save(l.ConfigFile, cfg)
	_ = config.WriteServerEnv(l.ServerEnvFile, cfg, l.MediaDir, "testsecretpassword12345678901234")

	coord := app.NewCoordinator(app.HostHooks{
		ExeDir:  t.TempDir(),
		GetPref: func(string) (string, bool) { return dir, true },
		SetPref: func(string, string) error { return nil },
	})
	if err := coord.OpenExistingWorkspace(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = coord.Shutdown(context.Background()) })
	return coord
}

func TestControlPanelShell_NavigatesAllFourTabsCleanly(t *testing.T) {
	coord := newConfiguredCoordinator(t)
	tt := ui.NewTester(func() {
		AppView(coord, DialogHooks{})
	}, 960, 640)

	// Overview tab default
	if !tt.HasText("PostgreSQL 18") || !tt.HasText("Open POS Server") {
		t.Fatalf("expected service cards on Overview, texts=%q", tt.Texts())
	}

	// Logs tab
	if err := tt.Click("Nhật ký"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Nhật ký hệ thống") {
		t.Errorf("expected Logs view, texts=%q", tt.Texts())
	}

	// LAN & QR tab
	if err := tt.Click("Mạng LAN & QR"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("http://192.168.1.50:8080") {
		t.Errorf("expected LAN URL on LAN tab, texts=%q", tt.Texts())
	}

	// Settings tab (checks L1 switches and L2/L3 locked roadmap labels)
	if err := tt.Click("Cài đặt"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Chặng L2") || !tt.HasText("Chặng L3") {
		t.Errorf("expected L2/L3 preview badges on Settings, texts=%q", tt.Texts())
	}
	assertCleanTester(t, tt)
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `Push-Location apps/launcher; go test -v ./internal/ui/...; Pop-Location`
Expected: FAIL — `AppView` undefined.

- [ ] **Step 3: Implement `overview.go`, `logs.go`, `lan.go`, `settings.go`, `shell.go`**

Create `apps/launcher/internal/ui/overview.go`:
```go
package launcherui

import (
	"context"
	"fmt"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/app"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func OverviewView(coord *app.Coordinator, snap *ui.Signal[supervisor.SystemSnapshot], goLogs func()) {
	c := ui.Current()
	busy := ui.NewSignal(false)

	runAction := func(fn func(context.Context) error, okMsg string) {
		if busy.Peek() {
			return
		}
		busy.Set(true)
		go func() {
			err := fn(context.Background())
			c.Post(func() {
				busy.Set(false)
				if err != nil {
					c.AddToast(ui.Toast{Title: "Thao tác thất bại", Description: err.Error(), Type: "error"})
				} else if okMsg != "" {
					c.Toast(okMsg)
				}
			})
		}()
	}

	allRunning := ui.NewMemo(func() bool {
		cur := snap.Get()
		return cur.Postgres.State == supervisor.StateRunning && cur.Server.State == supervisor.StateRunning && cur.Server.Healthy
	})

	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(24), s.Gap(16)).Children(func() {
			// Header + single Primary CTA
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Column().Style(s.Gap(2)).Children(func() {
					ui.Text("Tổng quan dịch vụ").Style(pageTitleStyle)
					ui.Text("Quản lý PostgreSQL 18 và máy chủ Open POS tại quán.").Style(mutedTextStyle)
				})
				ui.Row().Style(s.Gap(8)).Children(func() {
					ui.Show(allRunning.Get, func() {
						ui.PrimaryButton("Mở Open POS").OnClick(func() {
							if coord.Hooks().OpenExternal != nil {
								_ = coord.Hooks().OpenExternal(coord.LocalPOSURL())
							}
						})
					}, func() {
						ui.PrimaryButton("Khởi động tất cả").Disabled(busy).OnClick(func() {
							runAction(func(ctx context.Context) error { return coord.Services().StartAll(ctx) }, "Đã khởi động toàn bộ dịch vụ")
						})
					})
					ui.Button("Dừng tất cả").Disabled(busy).OnClick(func() {
						runAction(func(ctx context.Context) error { return coord.Services().StopAll(ctx) }, "Đã dừng dịch vụ")
					})
				})
			})

			serviceCard(coord, "PostgreSQL 18", IconDatabase, func() supervisor.ServiceStatus { return snap.Get().Postgres }, busy, runAction, goLogs)
			serviceCard(coord, "Open POS Server", IconServer, func() supervisor.ServiceStatus { return snap.Get().Server }, busy, runAction, goLogs)

			// Quick Actions
			Card(func() {
				ui.Text("Truy cập nhanh").Style(sectionHeadStyle)
				ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
					ui.Button("Mở POS (Trình duyệt)").OnClick(func() {
						if coord.Hooks().OpenExternal != nil {
							_ = coord.Hooks().OpenExternal(coord.LocalPOSURL())
						}
					})
					ui.Button("Mở Guest QR").OnClick(func() {
						if coord.Hooks().OpenExternal != nil {
							_ = coord.Hooks().OpenExternal(coord.LocalGuestURL())
						}
					})
					ui.Button("Mở thư mục Data").OnClick(func() {
						if coord.Hooks().OpenPath != nil {
							_ = coord.Hooks().OpenPath(coord.Layout().Root)
						}
					})
					ui.Button("Mở thư mục Logs").OnClick(func() {
						if coord.Hooks().OpenPath != nil {
							_ = coord.Hooks().OpenPath(coord.Layout().LogsDir)
						}
					})
				})
			})
		})
	})
}

func serviceCard(
	coord *app.Coordinator,
	title string,
	icon *ui.SVG,
	get func() supervisor.ServiceStatus,
	busy *ui.Signal[bool],
	runAction func(func(context.Context) error, string),
	goLogs func(),
) {
	Card(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Icon(icon)
				ui.Text(title).Style(sectionHeadStyle)
				StatusBadge(func() supervisor.ServiceState { return get().State }, func() bool { return get().Healthy })
			})
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.Button("Bật").Disabled(func() bool {
					return busy.Get() || get().State == supervisor.StateRunning
				}).OnClick(func() {
					id := get().ID
					runAction(func(ctx context.Context) error { return coord.Services().Start(ctx, id) }, title+" đã chạy")
				})
				ui.Button("Khởi động lại").Disabled(busy).OnClick(func() {
					id := get().ID
					runAction(func(ctx context.Context) error { return coord.Services().Restart(ctx, id) }, "Đã khởi động lại "+title)
				})
				ui.Button("Dừng").Disabled(func() bool {
					return busy.Get() || get().State == supervisor.StateStopped
				}).OnClick(func() {
					id := get().ID
					runAction(func(ctx context.Context) error { return coord.Services().Stop(ctx, id) }, "Đã dừng "+title)
				})
			})
		})

		ui.Row().Style(s.Gap(24)).Children(func() {
			metricItem("Cổng", func() string { return fmt.Sprintf("%d", get().Port) })
			metricItem("PID", func() string {
				if p := get().PID; p > 0 {
					return fmt.Sprintf("%d", p)
				}
				return "—"
			})
			metricItem("Phiên bản", func() string {
				if v := get().Version; v != "" {
					return v
				}
				return "—"
			})
			metricItem("Kiểm tra gần nhất", func() string {
				if t := get().LastCheckedAt; !t.IsZero() {
					return t.Format(time.TimeOnly)
				}
				return "—"
			})
		})

		ui.Show(func() bool { return get().LastError != "" }, func() {
			ui.Row().Style(s.Align(s.Center), s.Justify(s.SpaceBetween), s.Width(s.Fill), s.Padding(8, 10), s.Radius(6), s.Background(s.Palette.SurfaceHover)).Children(func() {
				ui.Text(func() string { return get().LastError }).Style(s.FontSize(12), s.TextColor(s.Palette.Danger), s.Grow(1))
				ui.Button("Xem nhật ký").OnClick(goLogs)
			})
		})
	})
}

func metricItem(label string, value func() string) {
	ui.Column().Style(s.Gap(2)).Children(func() {
		ui.Text(label).Style(mutedTextStyle)
		ui.Text(value).Style(monoTextStyle)
	})
}
```

Create `apps/launcher/internal/ui/logs.go`:
```go
package launcherui

import (
	"strings"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/app"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func LogsView(coord *app.Coordinator) {
	c := ui.Current()
	sourceTab := ui.NewSignal(0) // 0 = Server, 1 = PostgreSQL
	levelTab := ui.NewSignal(0)  // 0 = All, 1 = Warn/Error
	query := ui.NewSignal("")
	tick := ui.NewSignal(0)

	if svc := coord.Services(); svc != nil {
		u1 := svc.Logs(supervisor.ServiceServer).Subscribe(func() {
			c.Post(func() { tick.Update(func(n int) int { return n + 1 }) })
		})
		u2 := svc.Logs(supervisor.ServicePostgres).Subscribe(func() {
			c.Post(func() { tick.Update(func(n int) int { return n + 1 }) })
		})
		ui.OnCleanup(func() { u1(); u2() })
	}

	filtered := ui.NewMemo(func() []supervisor.LogEntry {
		_ = tick.Get()
		svc := coord.Services()
		if svc == nil {
			return nil
		}
		id := supervisor.ServiceServer
		if sourceTab.Get() == 1 {
			id = supervisor.ServicePostgres
		}
		entries := svc.Logs(id).Entries()
		onlyErr := levelTab.Get() == 1
		q := strings.ToLower(strings.TrimSpace(query.Get()))

		out := make([]supervisor.LogEntry, 0, len(entries))
		for _, e := range entries {
			if onlyErr && e.Level == supervisor.LevelInfo {
				continue
			}
			if q != "" && !strings.Contains(strings.ToLower(e.Message), q) {
				continue
			}
			out = append(out, e)
		}
		return out
	})

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(24), s.Gap(12)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text("Nhật ký hệ thống").Style(pageTitleStyle)
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.Button("Sao chép").OnClick(func() {
					var sb strings.Builder
					for _, e := range filtered.Peek() {
						sb.WriteString(e.Raw)
						sb.WriteByte('\n')
					}
					if coord.Hooks().CopyText != nil {
						coord.Hooks().CopyText(sb.String())
						c.Toast("Đã sao chép nhật ký")
					}
				})
				ui.Button("Mở file log").OnClick(func() {
					if coord.Hooks().OpenPath != nil {
						path := coord.Layout().ServerLog
						if sourceTab.Peek() == 1 {
							path = coord.Layout().PostgresLog
						}
						_ = coord.Hooks().OpenPath(path)
					}
				})
			})
		})

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Segmented(sourceTab, "Open POS Server", "PostgreSQL 18").Label("Nguồn nhật ký")
			ui.Segmented(levelTab, "Tất cả", "Cảnh báo & Lỗi").Label("Mức độ")
			ui.TextInput(query).Placeholder("Tìm nhanh...").Label("Tìm nhật ký").Style(s.Grow(1))
		})

		ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.Background(s.Palette.Surface), s.Border(1, s.Palette.Border), s.Radius(10), s.Padding(8)).Children(func() {
			ui.List(filtered, func(e supervisor.LogEntry) uint64 { return e.ID }, func(e supervisor.LogEntry, _ ui.ListRow) {
				lvlColor := s.Palette.TextMuted
				switch e.Level {
				case supervisor.LevelWarn:
					lvlColor = s.Palette.Warning
				case supervisor.LevelError:
					lvlColor = s.Palette.Danger
				}
				ui.Row().Style(s.Gap(8), s.Padding(3, 6), s.Width(s.Fill)).Children(func() {
					ui.Text(e.Timestamp).Style(monoTextStyle, s.TextColor(s.Palette.TextMuted))
					ui.Text("[" + string(e.Level) + "]").Style(monoTextStyle, s.TextColor(lvlColor), s.FontWeight(s.SemiBold))
					ui.Text(e.Message).Style(monoTextStyle, s.Grow(1))
				})
			}).FollowEnd().RowHeight(24).Label("Danh sách nhật ký").Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				ui.Text("Chưa có dòng nhật ký nào.").Style(mutedTextStyle, s.Padding(16))
			})
		})
	})
}
```

Create `apps/launcher/internal/ui/lan.go`:
```go
package launcherui

import (
	"context"
	"fmt"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/app"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/sysnet"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func LANView(coord *app.Coordinator, cfgSig *ui.Signal[config.Config]) {
	c := ui.Current()
	fwOpen := ui.NewSignal(false)
	qrBitmap := ui.NewSignal[*ui.Bitmap](nil)

	refreshFW := func() {
		go func() {
			ok := coord.FirewallStatus(context.Background())
			c.Post(func() { fwOpen.Set(ok) })
		}()
	}
	refreshFW()

	lanURL := ui.NewMemo(func() string {
		return config.StaffLANURL(cfgSig.Get())
	})

	ui.Effect(func() {
		u := lanURL.Get()
		if u == "" {
			qrBitmap.Set(nil)
			return
		}
		if pngBytes, err := sysnet.GenerateLocalAccessQR(u, 220); err == nil {
			if bmp, err := ui.DecodeBitmap(pngBytes); err == nil {
				bmp.Pixelated()
				qrBitmap.Set(bmp)
			}
		}
	})

	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(24), s.Gap(16)).Children(func() {
			ui.Column().Style(s.Gap(2)).Children(func() {
				ui.Text("Mạng LAN & Mã QR truy cập").Style(pageTitleStyle)
				ui.Text("Quét mã trên điện thoại hoặc máy tính bảng nhân viên trong cùng Wi-Fi nội bộ quán.").Style(mutedTextStyle)
			})

			Card(func() {
				ui.Show(func() bool { return lanURL.Get() != "" }, func() {
					ui.Row().Style(s.Gap(24), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
						ui.Show(func() bool { return qrBitmap.Get() != nil }, func() {
							ui.Box().Style(s.Padding(10), s.Radius(10), s.Background(s.Hex("#FFFFFF")), s.Border(1, s.Palette.Border)).Children(func() {
								ui.Dynamic(func() {
									if bmp := qrBitmap.Get(); bmp != nil {
										ui.Image(bmp).Fit(ui.Contain).Style(s.Width(180), s.Height(180))
									}
								})
							})
						})
						ui.Column().Style(s.Grow(1), s.Gap(10)).Children(func() {
							ui.Text("Địa chỉ Open POS nội bộ").Style(sectionHeadStyle)
							ui.Text(lanURL).Style(monoTextStyle, s.FontSize(16), s.FontWeight(s.SemiBold))
							ui.Text("Mã QR chỉ chứa địa chỉ LAN và không kèm mật khẩu. Nhân viên vẫn phải đăng nhập bằng mã PIN cá nhân.").Style(mutedTextStyle)
							ui.Row().Style(s.Gap(8)).Children(func() {
								ui.PrimaryButton("Sao chép URL").OnClick(func() {
									if coord.Hooks().CopyText != nil {
										coord.Hooks().CopyText(lanURL.Peek())
										c.Toast("Đã sao chép URL mạng LAN")
									}
								})
								ui.Button("Mở trên trình duyệt").OnClick(func() {
									if coord.Hooks().OpenExternal != nil {
										_ = coord.Hooks().OpenExternal(lanURL.Peek())
									}
								})
							})
						})
					})
				}, func() {
					ui.Text("Truy cập mạng LAN đang tắt hoặc chưa chọn địa chỉ IP. Hãy bật trong mục Cài đặt.").Style(mutedTextStyle)
				})
			})

			Card(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
						ui.Icon(IconShield)
						ui.Column().Style(s.Gap(2)).Children(func() {
							ui.Text("Windows Firewall").Style(sectionHeadStyle)
							ui.Text(func() string {
								port := cfgSig.Get().Server.Port
								if fwOpen.Get() {
									return fmt.Sprintf("Đã mở cổng TCP %d cho mạng Private nội bộ.", port)
								}
								return fmt.Sprintf("Chưa thấy rule cho cổng TCP %d — thiết bị khác có thể không truy cập được.", port)
							}).Style(mutedTextStyle)
						})
					})
					ui.Row().Style(s.Gap(8)).Children(func() {
						ui.Button("Kiểm tra lại").OnClick(refreshFW)
						ui.PrimaryButton("Mở cổng Firewall").OnClick(func() {
							go func() {
								err := coord.OpenFirewall()
								c.Post(func() {
									if err != nil {
										c.AddToast(ui.Toast{Title: "Không mở được Firewall", Description: err.Error(), Type: "error"})
									} else {
										c.Toast("Đã gửi yêu cầu mở cổng Firewall")
										refreshFW()
									}
								})
							}()
						})
					})
				})
			})
		})
	})
}
```

Create `apps/launcher/internal/ui/settings.go`:
```go
package launcherui

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/app"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/sysnet"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func SettingsView(coord *app.Coordinator, cfgSig *ui.Signal[config.Config], dialogs DialogHooks) {
	c := ui.Current()
	cur := cfgSig.Peek()

	openAtLogin := ui.NewSignal(cur.Behavior.OpenAtLogin)
	autoStart := ui.NewSignal(cur.Behavior.AutoStartServices)
	minToTray := ui.NewSignal(cur.Behavior.MinimizeToTrayOnClose)
	autoRestart := ui.NewSignal(cur.Behavior.AutoRestartOnCrash)

	lanEnabled := ui.NewSignal(cur.Server.LANEnabled)
	serverPortStr := ui.NewSignal(strconv.Itoa(cur.Server.Port))
	pgPortStr := ui.NewSignal(strconv.Itoa(cur.Postgres.Port))
	lanIP := ui.NewSignal(cur.Server.LANIP)
	advancedNet := ui.NewSignal(false)
	netErr := ui.NewSignal("")

	adapters, _ := sysnet.DiscoverLANIPs()
	ips := make([]string, 0, len(adapters))
	for _, a := range adapters {
		ips = append(ips, a.IP)
	}
	if cur.Server.LANIP != "" && !slices.Contains(ips, cur.Server.LANIP) {
		ips = append([]string{cur.Server.LANIP}, ips...)
	}
	ipOpts := ui.NewSignalFunc(ips, slices.Equal)

	themeIdx := ui.NewSignal(themeToIndex(cur.UI.Theme))

	// L2 & L3 preview switches (disabled in L1, schema already persisted in launcher.json).
	l2AutoBackup := ui.NewSignal(cur.Backup.AutoEnabled)
	l3AutoUpdate := ui.NewSignal(cur.Update.AutoCheck)
	l3WinService := ui.NewSignal(cur.ServiceMode.Enabled)

	saveConfig := func(restart bool) {
		sp, serr := strconv.Atoi(strings.TrimSpace(serverPortStr.Peek()))
		pp, perr := strconv.Atoi(strings.TrimSpace(pgPortStr.Peek()))
		if serr != nil || perr != nil || sp < 1 || sp > 65535 || pp < 1 || pp > 65535 || sp == pp {
			netErr.Set("Cổng Open POS và PostgreSQL phải nằm trong khoảng 1–65535 và không trùng nhau.")
			return
		}
		netErr.Set("")
		next := cfgSig.Peek()
		next.Behavior.OpenAtLogin = openAtLogin.Peek()
		next.Behavior.AutoStartServices = autoStart.Peek()
		next.Behavior.MinimizeToTrayOnClose = minToTray.Peek()
		next.Behavior.AutoRestartOnCrash = autoRestart.Peek()
		next.Server.LANEnabled = lanEnabled.Peek()
		next.Server.Port = sp
		next.Server.LANIP = strings.TrimSpace(lanIP.Peek())
		next.Postgres.Port = pp
		next.UI.Theme = indexToTheme(themeIdx.Peek())

		go func() {
			err := coord.ApplySettings(context.Background(), next, restart)
			c.Post(func() {
				if err != nil {
					c.AddToast(ui.Toast{Title: "Lưu cài đặt thất bại", Description: err.Error(), Type: "error"})
				} else if restart {
					c.Toast("Đã lưu và khởi động lại dịch vụ")
				} else {
					c.Toast("Đã lưu cài đặt")
				}
			})
		}()
	}

	// Instant-apply switches & theme via Effect (skip initial mount run).
	firstBehavior := true
	ui.Effect(func() {
		_ = openAtLogin.Get()
		_ = autoStart.Get()
		_ = minToTray.Get()
		_ = autoRestart.Get()
		_ = themeIdx.Get()
		if firstBehavior {
			firstBehavior = false
			return
		}
		saveConfig(false)
	})

	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(24), s.Gap(16)).Children(func() {
			ui.Column().Style(s.Gap(2)).Children(func() {
				ui.Text("Cài đặt Launcher").Style(pageTitleStyle)
				ui.Text("Điều chỉnh hành vi khởi động, mạng LAN, giao diện và thư mục dữ liệu.").Style(mutedTextStyle)
			})

			Card(func() {
				ui.Text("Khởi động & Khay hệ thống").Style(sectionHeadStyle)
				SettingSwitchRow("Khởi động Launcher cùng Windows", "Tự chạy ngầm dưới khay hệ thống khi mở máy tính quán.", openAtLogin, false, "")
				SettingSwitchRow("Tự bật PostgreSQL & Open POS khi mở Launcher", "Mở máy lên là sẵn sàng bán hàng ngay không cần bấm tay.", autoStart, false, "")
				SettingSwitchRow("Thu gọn xuống khay hệ thống khi bấm đóng (X)", "Tránh nhân viên lỡ tay tắt nhầm máy chủ POS giữa ca.", minToTray, false, "")
				SettingSwitchRow("Tự khởi động lại Open POS Server khi gặp sự cố", "Tự thử bật lại tối đa 3 lần trong 2 phút và gửi thông báo nếu lỗi tiếp diễn.", autoRestart, false, "")
			})

			Card(func() {
				ui.Text("Mạng & Cổng kết nối").Style(sectionHeadStyle)
				SettingSwitchRow("Cho phép truy cập qua mạng LAN", "Lắng nghe trên 0.0.0.0 và kích hoạt mã QR nội bộ cho thiết bị nhân viên.", lanEnabled, false, "")
				ui.Row().Style(s.Gap(12), s.Width(s.Fill)).Children(func() {
					ui.Column().Style(s.Width(160), s.Gap(4)).Children(func() {
						ui.Text("Cổng Open POS").Style(labelStyle)
						ui.TextInput(serverPortStr).Label("Cổng Open POS").Style(s.Width(s.Fill))
					})
					ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
						ui.Text("IP LAN (STAFF_LAN_URL)").Style(labelStyle)
						ui.Select(lanIP, ipOpts).Label("IP LAN").Style(s.Width(s.Fill))
					})
				})
				ui.Collapsible("Nâng cao (Cổng PostgreSQL)", advancedNet, func() {
					ui.Column().Style(s.Width(180), s.Gap(4), s.Padding(8, 0)).Children(func() {
						ui.Text("Cổng PostgreSQL (localhost)").Style(labelStyle)
						ui.TextInput(pgPortStr).Label("Cổng PostgreSQL").Style(s.Width(s.Fill))
					})
				})
				FieldError(netErr.Get)
				ui.Row().Style(s.Gap(8), s.Justify(s.End), s.Width(s.Fill)).Children(func() {
					ui.Button("Lưu cấu hình mạng").OnClick(func() { saveConfig(false) })
					ui.PrimaryButton("Lưu & Khởi động lại dịch vụ").OnClick(func() { saveConfig(true) })
				})
			})

			Card(func() {
				ui.Text("Giao diện & Thư mục dữ liệu").Style(sectionHeadStyle)
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
					ui.Text("Chế độ màu").Style(labelStyle)
					ui.Segmented(themeIdx, "Hệ thống", "Sáng", "Tối").Label("Chế độ màu")
				})
				ui.Column().Style(s.Gap(4), s.Width(s.Fill)).Children(func() {
					ui.Text("Thư mục dữ liệu đang dùng").Style(labelStyle)
					ui.Text(func() string { return coord.Layout().Root }).Style(monoTextStyle)
					ui.Row().Style(s.Gap(8), s.Padding(4, 0)).Children(func() {
						ui.Button("Mở thư mục").OnClick(func() {
							if coord.Hooks().OpenPath != nil {
								_ = coord.Hooks().OpenPath(coord.Layout().Root)
							}
						})
						ui.Button("Chuyển thư mục dữ liệu...").OnClick(func() {
							if dialogs.PickDir == nil {
								return
							}
							if nextDir := dialogs.PickDir("Chọn thư mục dữ liệu mới"); nextDir != "" {
								go func() {
									err := coord.SwitchDataDir(context.Background(), nextDir)
									c.Post(func() {
										if err != nil {
											c.AddToast(ui.Toast{Title: "Không chuyển được thư mục", Description: err.Error(), Type: "error"})
										}
									})
								}()
							}
						})
					})
				})
			})

			Card(func() {
				ui.Text("Vận hành nâng cao (Lộ trình tiếp theo)").Style(sectionHeadStyle)
				ui.Text("Các tùy chọn dưới đây đã sẵn cấu trúc lưu trữ và sẽ được kích hoạt ở Chặng L2 & L3.").Style(mutedTextStyle)
				SettingSwitchRow("Sao lưu tự động định kỳ (DB + Media)", "Tự động sao lưu theo lịch ra ổ đĩa ngoài hoặc thư mục đồng bộ.", l2AutoBackup, true, "Chặng L2")
				SettingSwitchRow("Tự động kiểm tra & cập nhật Open POS", "Tải bản mới từ GitHub Releases kèm sao lưu và tự hoàn tác khi lỗi.", l3AutoUpdate, true, "Chặng L3")
				SettingSwitchRow("Chạy ở chế độ Windows Service", "Tự chạy PostgreSQL và Open POS trước cả khi đăng nhập Windows.", l3WinService, true, "Chặng L3")
			})
		})
	})
}

func themeToIndex(t string) int {
	switch t {
	case config.ThemeLight:
		return 1
	case config.ThemeDark:
		return 2
	default:
		return 0
	}
}

func indexToTheme(idx int) string {
	switch idx {
	case 1:
		return config.ThemeLight
	case 2:
		return config.ThemeDark
	default:
		return config.ThemeSystem
	}
}
```

Create `apps/launcher/internal/ui/shell.go`:
```go
package launcherui

import (
	"github.com/Mirai3103/open-pos/apps/launcher/internal/app"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func AppView(coord *app.Coordinator, dialogs DialogHooks) {
	c := ui.Current()
	modeSig := ui.NewSignal(coord.Mode())
	cfgSig := ui.NewSignal(coord.Config())
	snapSig := ui.NewSignal(coord.Snapshot())
	activeNav := ui.NewSignal("overview")

	unsub := coord.Subscribe(func() {
		c.Post(func() {
			modeSig.Set(coord.Mode())
			cfgSig.Set(coord.Config())
			snapSig.Set(coord.Snapshot())
		})
	})
	ui.OnCleanup(unsub)

	themeMemo := ui.NewMemo(func() *ui.Theme {
		sysDark := false
		if t := c.Theme(); t != nil {
			sysDark = t.Dark
		}
		return ResolveTheme(cfgSig.Get().UI.Theme, sysDark)
	})

	ui.Themed(themeMemo).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Show(func() bool { return modeSig.Get() == app.ModeWizard }, func() {
			WizardView(coord, dialogs)
		}, func() {
			ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				// Fixed 210px left sidebar
				ui.Column().Style(
					s.Width(210),
					s.Height(s.Fill),
					s.Background(s.Palette.Surface),
					s.BorderWidth(0, 1, 0, 0),
					s.BorderColor(s.Palette.Border),
					s.Padding(12),
					s.Gap(8),
				).Children(func() {
					ui.Column().Style(s.Padding(6, 8), s.Gap(2)).Children(func() {
						ui.Text("Open POS").Style(s.FontSize(17), s.FontWeight(s.Bold))
						ui.Text("Launcher").Style(mutedTextStyle)
					})
					ui.Sidebar(activeNav, func() {
						ui.SidebarSection("Điều khiển", nil, func() {
							ui.SidebarItem("overview", IconHome, "Tổng quan")
							ui.SidebarItem("logs", IconTerminal, "Nhật ký")
							ui.SidebarItem("lan", IconWifi, "Mạng LAN & QR")
							ui.SidebarItem("settings", IconSettings, "Cài đặt")
						})
					}).Label("Điều hướng chính").Style(s.Grow(1), s.Width(s.Fill))

					// Compact status footer
					ui.Column().Style(s.Padding(8), s.Radius(8), s.Background(s.Palette.SurfaceHover), s.Gap(4)).Children(func() {
						StatusBadge(
							func() supervisor.ServiceState { return snapSig.Get().Server.State },
							func() bool { return snapSig.Get().Server.Healthy },
						)
						ui.Text(func() string {
							if v := snapSig.Get().Server.Version; v != "" {
								return "Server " + v
							}
							return "Chưa khởi động"
						}).Style(mutedTextStyle)
					})
				})

				// Main content pane
				ui.Box().Style(s.Grow(1), s.Height(s.Fill)).Children(func() {
					ui.Show(func() bool { return activeNav.Get() == "overview" }, func() {
						OverviewView(coord, snapSig, func() { activeNav.Set("logs") })
					})
					ui.Show(func() bool { return activeNav.Get() == "logs" }, func() {
						LogsView(coord)
					})
					ui.Show(func() bool { return activeNav.Get() == "lan" }, func() {
						LANView(coord, cfgSig)
					})
					ui.Show(func() bool { return activeNav.Get() == "settings" }, func() {
						SettingsView(coord, cfgSig, dialogs)
					})
				})
			})
		})
	})
}
```

- [ ] **Step 4: Run tests and `mygo vet`**

Run: `Push-Location apps/launcher; go tool mygo vet; go test -race -v ./internal/ui/...; Pop-Location`
Expected: PASS, zero vet warnings, zero untracked signal reads, zero static effects, zero owned writes.

- [ ] **Step 5: Commit**

```powershell
git add apps/launcher/internal/ui/
git commit -m "feat(launcher): add Control Panel Native UI (Overview, Logs, LAN/QR, Settings)"
```

---

### Task 12: Entry Point, Single Instance, System Tray, Clean Shutdown & Full E2E Verification (`main.go`, `tray.go`)

**Files:**
- Create: `apps/launcher/tray.go`
- Modify: `apps/launcher/main.go`
- Modify: `apps/launcher/main_test.go`

**Interfaces:**
- Consumes: `internal/app.Coordinator`, `internal/ui.AppView`, `internal/ui.DialogHooks`, `github.com/egoist/mygo`, `github.com/egoist/mygo/plugins/preferences`.
- Produces: complete Windows desktop executable (`open-pos-launcher.exe` and E2E binary `open-pos-launcher-e2e.exe`).

- [ ] **Step 1: Write `apps/launcher/tray.go`**

```go
package main

import (
	"context"
	_ "embed"
	"fmt"
	"log/slog"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/app"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	"github.com/egoist/mygo"
)

//go:embed resources/icon.png
var appIconPNG []byte

type trayController struct {
	tray      *mygo.Tray
	openPOS   *mygo.MenuItem
	startItem *mygo.MenuItem
	stopItem  *mygo.MenuItem
}

func setupTray(coord *app.Coordinator, showWindow func(), requestQuit func()) *trayController {
	tc := &trayController{}
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{Label: "Mở bảng điều khiển", Click: func(*mygo.MenuItem, *mygo.Window) { showWindow() }},
		{ID: "open-pos", Label: "Mở Open POS (Trình duyệt)", Disabled: true, Click: func(*mygo.MenuItem, *mygo.Window) {
			_ = mygo.Shell.OpenExternal(coord.LocalPOSURL())
		}},
		mygo.Separator(),
		{ID: "start-all", Label: "Khởi động tất cả", Click: func(*mygo.MenuItem, *mygo.Window) {
			if svc := coord.Services(); svc != nil {
				go func() { _ = svc.StartAll(context.Background()) }()
			}
		}},
		{ID: "stop-all", Label: "Dừng tất cả", Disabled: true, Click: func(*mygo.MenuItem, *mygo.Window) {
			if svc := coord.Services(); svc != nil {
				go func() { _ = svc.StopAll(context.Background()) }()
			}
		}},
		mygo.Separator(),
		{Label: "Thoát hẳn Launcher", Click: func(*mygo.MenuItem, *mygo.Window) { requestQuit() }},
	})

	tray, err := mygo.NewTray(mygo.TrayOptions{
		Icon:    appIconPNG,
		ToolTip: "Open POS Launcher",
		Menu:    menu,
	})
	if err != nil {
		slog.Warn("failed to create system tray", "error", err)
		return nil
	}
	tc.tray = tray
	tc.openPOS = menu.ItemByID("open-pos")
	tc.startItem = menu.ItemByID("start-all")
	tc.stopItem = menu.ItemByID("stop-all")
	tc.Sync(coord.Snapshot())
	return tc
}

func (tc *trayController) Sync(snap supervisor.SystemSnapshot) {
	if tc == nil || tc.tray == nil {
		return
	}
	running := snap.Server.State == supervisor.StateRunning && snap.Server.Healthy
	anyRunning := snap.Server.State == supervisor.StateRunning || snap.Postgres.State == supervisor.StateRunning

	tip := "Open POS Launcher — Đã dừng"
	switch {
	case running:
		tip = fmt.Sprintf("Open POS Launcher — Đang chạy (Cổng %d)", snap.Server.Port)
	case snap.Server.State == supervisor.StateError || snap.Postgres.State == supervisor.StateError:
		tip = "Open POS Launcher — Gặp lỗi"
	case snap.Server.State == supervisor.StateStarting || snap.Postgres.State == supervisor.StateStarting:
		tip = "Open POS Launcher — Đang khởi động..."
	}
	tc.tray.SetToolTip(tip)
	if tc.openPOS != nil {
		tc.openPOS.SetEnabled(running)
	}
	if tc.startItem != nil {
		tc.startItem.SetEnabled(!running)
	}
	if tc.stopItem != nil {
		tc.stopItem.SetEnabled(anyRunning)
	}
}
```

- [ ] **Step 2: Update `apps/launcher/main.go` and `apps/launcher/main_test.go`**

Replace `apps/launcher/main.go`:
```go
package main

import (
	"context"
	"flag"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/app"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	launcherui "github.com/Mirai3103/open-pos/apps/launcher/internal/ui"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/preferences"
	"github.com/egoist/mygo/ui"
)

func main() {
	autostart := flag.Bool("autostart", false, "start minimized and auto-start services")
	flag.Parse()
	openedAtLogin := *autostart || mygo.App.WasOpenedAtLogin()

	if !mygo.App.RequestSingleInstanceLock() {
		return
	}

	exePath, _ := os.Executable()
	exeDir := filepath.Dir(exePath)

	coord := app.NewCoordinator(app.HostHooks{
		ExeDir: exeDir,
		GetPref: func(key string) (string, bool) {
			var v string
			ok := preferences.Get(key, &v)
			return v, ok
		},
		SetPref: func(key, val string) error {
			return preferences.Set(key, val)
		},
		SetOpenAtLogin: func(enabled bool) error {
			return mygo.App.SetOpenAtLogin(enabled)
		},
		OpenExternal: func(u string) error { return mygo.Shell.OpenExternal(u) },
		OpenPath:     func(p string) error { return mygo.Shell.OpenPath(p) },
		CopyText:     func(t string) { mygo.Clipboard.WriteText(t) },
		Notify: func(title, body string) {
			_ = mygo.NewNotification(mygo.NotificationOptions{Title: title, Body: body}).Show()
		},
	})

	if err := coord.Boot(context.Background(), openedAtLogin); err != nil {
		slog.Error("launcher boot error", "error", err)
	}

	var mainWin *mygo.Window
	var explicitQuit atomic.Bool
	var notifiedMinimize atomic.Bool

	showWindow := func() {
		if mainWin == nil {
			return
		}
		mainWin.Show()
		mainWin.Restore()
		mainWin.Focus()
	}

	mygo.App.OnSecondInstance(func(_ []string, _ string) {
		showWindow()
	})

	mygo.App.OnWindowAllClosed(func() {
		// Keep running in system tray until explicit quit.
	})

	requestQuit := func() {
		snap := coord.Snapshot()
		anyRunning := snap.Server.State == supervisor.StateRunning || snap.Postgres.State == supervisor.StateRunning
		if anyRunning {
			go func() {
				res, err := mygo.Dialog.Message(mygo.MessageOptions{
					Parent:             mainWin,
					Type:               mygo.MessageWarning,
					Message:            "Dừng Open POS và thoát Launcher?",
					Detail:             "PostgreSQL và Open POS Server đang chạy. Thoát hẳn sẽ dừng phục vụ toàn bộ máy bán hàng trong quán.",
					Buttons:            []string{"Hủy", "Dừng & Thoát"},
					DestructiveButtons: []int{1},
				})
				if err != nil || res.Button != 1 {
					return
				}
				explicitQuit.Store(true)
				mygo.App.Quit()
			}()
			return
		}
		explicitQuit.Store(true)
		mygo.App.Quit()
	}

	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		if !e.SessionEnding && !explicitQuit.Load() {
			e.PreventDefault()
			requestQuit()
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := coord.Shutdown(ctx); err != nil {
			slog.Warn("shutdown warning", "error", err)
		}
	})

	mygo.App.WhenReady(func() {
		dialogs := launcherui.DialogHooks{
			PickDir: func(title string) string {
				paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
					Parent:    mainWin,
					Title:     title,
					Directory: true,
				})
				if err != nil || len(paths) == 0 {
					return ""
				}
				return paths[0]
			},
			PickFile: func(title string, exts []string) string {
				paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
					Parent:  mainWin,
					Title:   title,
					Filters: []mygo.FileFilter{{Name: "Supported Files", Extensions: exts}},
				})
				if err != nil || len(paths) == 0 {
					return ""
				}
				return paths[0]
			},
		}

		mainWin = mygo.NewWindow(mygo.WindowOptions{
			Title:     "Open POS Launcher",
			Width:     960,
			Height:    640,
			MinWidth:  800,
			MinHeight: 540,
			StateKey:  "main",
			Hidden:    openedAtLogin && coord.Mode() == app.ModeControlPanel,
			Content: ui.View(func() {
				launcherui.AppView(coord, dialogs)
			}),
		})

		mainWin.OnClose(func(e *mygo.CloseEvent) {
			if explicitQuit.Load() || !coord.Config().Behavior.MinimizeToTrayOnClose {
				explicitQuit.Store(true)
				return
			}
			e.PreventDefault()
			mainWin.Hide()
			if notifiedMinimize.CompareAndSwap(false, true) {
				_ = mygo.NewNotification(mygo.NotificationOptions{
					Title: "Open POS vẫn đang chạy ngầm",
					Body:  "Bấm chuột phải vào biểu tượng Open POS ở khay hệ thống để mở lại hoặc thoát hẳn.",
				}).Show()
			}
		})

		tc := setupTray(coord, showWindow, requestQuit)
		coord.Subscribe(func() {
			if tc != nil {
				tc.Sync(coord.Snapshot())
			}
		})
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
```

Update `apps/launcher/main_test.go`:
```go
package main

import (
	"testing"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/app"
	launcherui "github.com/Mirai3103/open-pos/apps/launcher/internal/ui"
	"github.com/egoist/mygo/ui"
)

func TestRootAppView_FirstRunWizardMountsCleanly(t *testing.T) {
	coord := app.NewCoordinator(app.HostHooks{
		ExeDir:  t.TempDir(),
		GetPref: func(string) (string, bool) { return "", false },
	})
	tt := ui.NewTester(func() {
		launcherui.AppView(coord, launcherui.DialogHooks{})
	}, 960, 640)

	if !tt.HasText("Thiết lập Open POS Launcher") {
		t.Fatalf("expected Wizard title, texts=%q", tt.Texts())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
	if se := tt.StaticEffects(); len(se) > 0 {
		t.Errorf("static effects: %v", se)
	}
	if ow := tt.OwnedWrites(); len(ow) > 0 {
		t.Errorf("owned writes: %v", ow)
	}
}
```

- [ ] **Step 3: Run full verification suite (`vet`, `-race` tests, release & E2E builds)**

Run:
```powershell
Push-Location apps/launcher
go tool mygo vet
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
go test -race -v ./...
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
$env:CGO_ENABLED = "0"
go build -o build/open-pos-launcher.exe .
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
go build -tags e2e -o build/open-pos-launcher-e2e.exe .
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
Pop-Location
```
Expected: All unit & headless UI tests pass with `-race`, `go tool mygo vet` exits 0, both release and E2E Windows binaries compile cleanly with `CGO_ENABLED=0`.

- [ ] **Step 4: Visual & E2E smoke test with `go tool mygo-automation`**

Run:
```powershell
Push-Location apps/launcher
$env:MYGO_AUTOMATION = "$env:TEMP\open-pos-launcher.sock"
Remove-Item $env:MYGO_AUTOMATION -ErrorAction SilentlyContinue
$proc = Start-Process -PassThru .\build\open-pos-launcher-e2e.exe
$deadline = (Get-Date).AddSeconds(10)
while (-not (Test-Path $env:MYGO_AUTOMATION) -and (Get-Date) -lt $deadline) { Start-Sleep -Milliseconds 100 }
if (-not (Test-Path $env:MYGO_AUTOMATION)) { throw "Timed out waiting for $env:MYGO_AUTOMATION" }
go tool mygo-automation open --socket $env:MYGO_AUTOMATION
go tool mygo-automation tree --socket $env:MYGO_AUTOMATION
go tool mygo-automation screenshot --socket $env:MYGO_AUTOMATION --out build/e2e-wizard.png
Stop-Process -Id $proc.Id -Force -ErrorAction SilentlyContinue
Pop-Location
```
Inspect `apps/launcher/build/e2e-wizard.png` visually to verify typography, contrast, layout balance, and zero visual overlap.

- [ ] **Step 5: Commit**

```powershell
git add apps/launcher/main.go apps/launcher/main_test.go apps/launcher/tray.go
git commit -m "feat(launcher): wire single-instance app, system tray, shutdown guard, and root UI"
```

---

## Plan Self-Review Checklist (Verified)

1. **Spec coverage**:
   - `<DataDir>` layout, writable/disk/risky-path checks, pointer resolution & existing-data re-attach → Task 1.
   - Versioned `launcher.json` (L1 + L2/L3 reserved structs), atomic writes, secret isolation in `.env`, password preservation & redaction → Task 2.
   - Hybrid provisioning (installed → sibling → local override → EDB PG 18.4-2 pinned ZIP & GitHub Releases `open-pos`), SHA256 verify, Zip Slip protection, `--version` checks → Task 3.
   - LAN IPv4 discovery filtering virtual NICs, TCP port check, pure-Go Local Access QR PNG, non-elevated Firewall check + one-shot UAC Private rule → Task 4.
   - PostgreSQL 18 `initdb` (`UTF8`, `builtin` `C.UTF-8`, `scram-sha-256`, temp `--pwfile`, `listen_addresses='127.0.0.1'`), `createdb`, Manager validation & `POST /api/v1/auth/bootstrap` (`201`/`409`) → Task 5.
   - 1,000-line ring buffer, `10 MB × 5` log rotation, `slog` JSON formatting, `postgres.log` tailer → Task 6.
   - `ServiceManager` seam, `ProcessSupervisor` (`pg_ctl` start/adopt/stop, Windows Job Object `KILL_ON_JOB_CLOSE`, `CREATE_NO_WINDOW`, 5s health polling, strict `StartAll`/`StopAll`, `2s→5s→15s` backoff auto-restart) → Task 7.
   - Coordinator + 6-stage idempotent Wizard pipeline → Task 8.
   - The MAY Coffee Light/Dark themes + monochrome SVG icons + shared components → Task 9.
   - 4-step Setup Wizard UI (`ui.Collapsible` Advanced, inline errors, existing-data banner) → Task 10.
   - Control Panel UI (Sidebar, Overview, virtualized Logs `ui.List.FollowEnd()`, LAN & QR `ui.Image`, Settings with L1 active switches & L2/L3 locked previews) → Task 11.
   - Single-instance lock, `--autostart`, System Tray, minimize-to-tray guard, `OnBeforeQuit`/`SessionEnding` synchronous shutdown, `mygo vet` & `mygo-automation` E2E → Task 12.
2. **Type & API consistency**: verified all MyGo v1.0.0-beta.13 APIs (`ui.Themed`, `ui.Sidebar`, `ui.Switch`, `ui.Collapsible`, `ui.Segmented`, `ui.Select`, `ui.ProgressBar`, `ui.List.FollowEnd()`, `ui.Image`, `ui.Icon`, `ui.MustParseSVG`, `ui.TextInput.Password`, `c.AddToast`, `s.Wrap`, `s.BorderWidth`, `s.BorderColor`, `s.Font`, `mygo.NewTray`, `mygo.Dialog`, `mygo.Shell`, `mygo.App.RequestSingleInstanceLock`, `mygo.App.SetOpenAtLogin`, `mygo.App.WasOpenedAtLogin`, `plugins/preferences`) directly against the pinned Go module cache.
