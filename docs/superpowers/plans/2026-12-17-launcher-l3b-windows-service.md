# Open POS Windows Launcher — Phase L3b (Windows Service Mode) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Implement opt-in Windows Service Mode in `apps/launcher` so PostgreSQL 18 and `open-pos.exe` run automatically before Windows login under `NT AUTHORITY\NetworkService`, with zero-UAC daily control via scoped Service DACLs and full compatibility with L1, L2 Backup/Restore, L3a Updater, and Uninstall.

**Architecture:** Introduce a pure-Go `apps/launcher/internal/winservice` package that provides deterministic brand-derived SCM naming, Win32 ACL/DACL setup, a synchronous UAC helper (`--service-ctl`), and a dual-role SCM host (`--service-host --role=postgres|server`) executed from a stable shim copy at `<DataDir>\runtime\service\open-pos-service.exe`. Implement `supervisor.WindowsServiceManager` behind the existing `supervisor.ServiceManager` seam, wire mode transitions/drift detection/shutdown/uninstall into `internal/app`, and activate the Settings, Overview, Tray, and `main.go` integration.

**Tech Stack:** Go 1.27 (`CGO_ENABLED=0`), `golang.org/x/sys/windows` (`svc`, `svc/mgr`, Security/ACL APIs, `ShellExecuteExW`, Job Objects), MyGo v1.0 Native UI (`github.com/egoist/mygo`).

**Spec:** [`docs/superpowers/specs/2026-12-17-launcher-l3b-windows-service-design.md`](../specs/2026-12-17-launcher-l3b-windows-service-design.md)

## Global Constraints

- Pure Go (`CGO_ENABLED=0`) in `apps/launcher`; `internal/*` packages must never import `mygo/ui`.
- Dependency DAG must remain acyclic: `workspace`, `config`, `brand` → `winservice` → `supervisor` → `app` → `ui` → `main` (`internal/winservice` must NOT import `internal/supervisor`).
- Zero changes to `apps/server`, `apps/web`, `apps/guest`, `apps/desktop`, `internal/backup`, or `.github/workflows/release.yml`.
- Keep `config.CurrentSchemaVersion = 3` (new `ServiceModeConfig` name fields use `omitempty`).
- Platform build tags (`*_windows.go` / `*_other.go`) so `go test ./...` passes on all platforms without Administrator privileges.
- All user-facing copy in Vietnamese; use `brand.Current().AppName` / `brand.Current().LauncherName` instead of hardcoded `"Open POS"`.
- Never log secrets (`config.RedactSecrets` on external command output).
- `WindowsServiceManager.Close()` and `Coordinator.Shutdown()` in Service Mode must NEVER stop Windows Services or run `PreStopBackup`.
- When `<Slug>-Server` is already `Running` at Launcher boot, L3a boot `auto_apply` must NOT stop or restart it.

---

## File Structure Overview

- **Modify:** `apps/launcher/internal/workspace/workspace.go` — add `ServiceDir` and `ServiceExe` to `Layout`.
- **Modify:** `apps/launcher/internal/config/config.go` — add `PostgresServiceName` and `ServerServiceName` (`omitempty`) to `ServiceModeConfig`.
- **Create:** `apps/launcher/internal/winservice/{errors.go,names.go,scm.go,scm_windows.go,scm_other.go,acl_windows.go,acl_other.go,ctl.go,ctl_windows.go,ctl_other.go,host.go,host_windows.go,host_other.go}` + `*_test.go` — pure-Go Windows Service subsystem (naming, SCM client, ACL/DACL, elevated `--service-ctl`, `--service-host`).
- **Create:** `apps/launcher/internal/supervisor/winservice_manager.go` + `winservice_manager_test.go` — `WindowsServiceManager` implementing `supervisor.ServiceManager`.
- **Create:** `apps/launcher/internal/app/servicemode.go` + `servicemode_test.go` — `ServiceModeStatus`, `EnableServiceMode`, `DisableServiceMode`, `SyncServiceShim`, boot drift & shim checks.
- **Modify:** `apps/launcher/internal/app/coordinator.go` — wire `serviceMode`, boot SCM probe/fallback, L3a `auto_apply` running guard, `Shutdown` service-mode branch, `SwitchDataDir` guard.
- **Modify:** `apps/launcher/internal/app/uninstall.go` — unregister SCM services before `CleanWorkspace` and abort cleanly on UAC cancel.
- **Modify:** `apps/launcher/main.go`, `apps/launcher/tray.go`, `apps/launcher/main_test.go` — top-of-`main()` dispatch for `--service-host`/`--service-ctl`, Service Mode immediate quit, dynamic Tray quit label.
- **Modify:** `apps/launcher/internal/ui/{shell.go,overview.go,settings.go}` + create `apps/launcher/internal/ui/servicemode_test.go` — `serviceModeSig`, Overview `"Windows Service"` badge, Settings live Windows Service controls, drift banner, shim sync, confirmation & UAC cancel UX.

---

### Task 1: Workspace `ServiceDir`/`ServiceExe` Paths & `config.ServiceModeConfig` Fields

**Files:**
- Modify: `apps/launcher/internal/workspace/workspace.go:18-72`
- Modify: `apps/launcher/internal/config/config.go:136-139`
- Test: `apps/launcher/internal/workspace/workspace_test.go`
- Test: `apps/launcher/internal/config/config_test.go`

**Interfaces:**
- Consumes: existing `workspace.Layout`, `workspace.NewLayout`, `config.Config`, `config.ServiceModeConfig`, `config.Save`, `config.Load`.
- Produces:
  - `workspace.Layout.ServiceDir` (`<DataDir>\runtime\service`)
  - `workspace.Layout.ServiceExe` (`<DataDir>\runtime\service\open-pos-service.exe`)
  - `config.ServiceModeConfig{Enabled bool, PostgresServiceName string, ServerServiceName string}`

- [ ] **Step 1: Write failing tests in `workspace_test.go` and `config_test.go`**

Append to `apps/launcher/internal/workspace/workspace_test.go`:

```go
func TestNewLayout_ServicePaths(t *testing.T) {
	l := NewLayout(`C:\OpenPOS`)
	wantDir := filepath.Join(l.RuntimeDir, "service")
	wantExe := filepath.Join(wantDir, "open-pos-service.exe")
	if l.ServiceDir != wantDir {
		t.Fatalf("ServiceDir = %q, want %q", l.ServiceDir, wantDir)
	}
	if l.ServiceExe != wantExe {
		t.Fatalf("ServiceExe = %q, want %q", l.ServiceExe, wantExe)
	}
}
```

Append to `apps/launcher/internal/config/config_test.go`:

```go
func TestServiceModeConfig_RoundTripAndBackwardsCompat(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "launcher.json")

	cfg := Default()
	cfg.ServiceMode = ServiceModeConfig{
		Enabled:             true,
		PostgresServiceName: "OpenPOS-PostgreSQL",
		ServerServiceName:   "OpenPOS-Server",
	}
	if err := Save(path, cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !loaded.ServiceMode.Enabled ||
		loaded.ServiceMode.PostgresServiceName != "OpenPOS-PostgreSQL" ||
		loaded.ServiceMode.ServerServiceName != "OpenPOS-Server" {
		t.Fatalf("unexpected ServiceMode: %+v", loaded.ServiceMode)
	}

	// Legacy v3 config without service names must still load cleanly.
	legacy := `{"schema_version":3,"postgres":{"port":5432,"user":"cafe_pos","database":"cafe_pos"},"server":{"port":8080},"service_mode":{"enabled":false}}`
	if err := os.WriteFile(path, []byte(legacy), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	loadedLegacy, err := Load(path)
	if err != nil {
		t.Fatalf("Load legacy: %v", err)
	}
	if loadedLegacy.ServiceMode.Enabled || loadedLegacy.ServiceMode.PostgresServiceName != "" {
		t.Fatalf("unexpected legacy ServiceMode: %+v", loadedLegacy.ServiceMode)
	}
}
```

- [ ] **Step 2: Run tests to verify failure**

Run (from `apps/launcher`):
`go test ./internal/workspace ./internal/config -run "TestNewLayout_ServicePaths|TestServiceModeConfig_RoundTripAndBackwardsCompat" -v`
Expected: FAIL (compile error: `l.ServiceDir`, `ServiceModeConfig.PostgresServiceName` undefined).

- [ ] **Step 3: Implement `ServiceDir`/`ServiceExe` and `ServiceModeConfig` fields**

In `apps/launcher/internal/workspace/workspace.go`, add fields to `Layout`:
```go
	ServerDir         string
	ServerExe         string
	ServerPrevExe     string
	ServerEnvFile     string
	ServiceDir        string
	ServiceExe        string
	UpdateJournalFile string
```
And populate them in `NewLayout`:
```go
	serviceDir := filepath.Join(runtimeDir, "service")
```
```go
		ServiceDir:        serviceDir,
		ServiceExe:        filepath.Join(serviceDir, "open-pos-service.exe"),
```

In `apps/launcher/internal/config/config.go`, update `ServiceModeConfig`:
```go
type ServiceModeConfig struct {
	Enabled             bool   `json:"enabled"`
	PostgresServiceName string `json:"postgres_service_name,omitempty"`
	ServerServiceName   string `json:"server_service_name,omitempty"`
}
```

- [ ] **Step 4: Run tests to verify pass**

Run (from `apps/launcher`):
`go test ./internal/workspace ./internal/config -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add apps/launcher/internal/workspace/workspace.go apps/launcher/internal/workspace/workspace_test.go apps/launcher/internal/config/config.go apps/launcher/internal/config/config_test.go
git commit -m "feat(launcher): add ServiceDir/ServiceExe layout paths and ServiceModeConfig names"
```

---

### Task 2: `internal/winservice` Core — Errors, Naming, SCM Client & Windows ACL/DACL

**Files:**
- Create: `apps/launcher/internal/winservice/errors.go`
- Create: `apps/launcher/internal/winservice/names.go`
- Create: `apps/launcher/internal/winservice/scm.go`
- Create: `apps/launcher/internal/winservice/scm_windows.go`
- Create: `apps/launcher/internal/winservice/scm_other.go`
- Create: `apps/launcher/internal/winservice/acl_windows.go`
- Create: `apps/launcher/internal/winservice/acl_other.go`
- Test: `apps/launcher/internal/winservice/names_test.go`
- Test: `apps/launcher/internal/winservice/acl_windows_test.go`

**Interfaces:**
- Consumes: `workspace.Layout`, `brand.Current()`, `golang.org/x/sys/windows`, `golang.org/x/sys/windows/svc`, `golang.org/x/sys/windows/svc/mgr`.
- Produces:
  - Sentinel errors: `ErrUnsupportedPlatform`, `ErrElevationCancelled`, `ErrServiceNotInstalled`, `ErrServiceDrift`, `ErrHelperFailed`
  - `ServiceNames{PostgresName, ServerName, PostgresDisplay, ServerDisplay, PostgresDescription, ServerDescription string}`
  - `DefaultNames(appName string) ServiceNames`
  - `ResolveNames(appName, pgName, serverName string) ServiceNames`
  - `ServiceState` (`StateUnknown`, `StateStopped`, `StateStartPending`, `StateStopPending`, `StateRunning`)
  - `ServiceConfigSpec{Name, DisplayName, Description, ExePath string, Args []string, StartName string, Dependencies []string}`
  - `ServiceInfo{Name string, Exists bool, State ServiceState, BinaryPathName string, StartType uint32, ProcessID uint32}`
  - `SCMClient` interface (`Query(ctx, name) (ServiceInfo, error)`, `Start(ctx, name) error`, `Stop(ctx, name) error`, `CreateOrUpdate(ctx, spec) error`, `Delete(ctx, name) error`, `Close() error`)
  - `OpenSCMReadControl() (SCMClient, error)` (non-elevated `SC_MANAGER_CONNECT`)
  - `OpenSCMAdmin() (SCMClient, error)` (elevated `mgr.Connect`)
  - `IsSupported() bool`
  - `GrantWorkspaceACLs(layout workspace.Layout) error`
  - `GrantShimReadExecuteACL(shimPath string) error`
  - `BuildServiceBinaryPath(exePath, role, dataDir string) string`
  - `MatchesWorkspaceBinaryPath(binaryPathName, shimExe, role, dataDir string) bool`

- [ ] **Step 1: Write failing tests in `names_test.go` and `acl_windows_test.go`**

Create `apps/launcher/internal/winservice/names_test.go`:

```go
package winservice

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultNames(t *testing.T) {
	cases := []struct {
		appName    string
		wantPG     string
		wantServer string
		wantPGDisp string
	}{
		{"Open POS", "OpenPOS-PostgreSQL", "OpenPOS-Server", "Open POS PostgreSQL"},
		{"The MAY Coffee", "TheMAYCoffee-PostgreSQL", "TheMAYCoffee-Server", "The MAY Coffee PostgreSQL"},
		{"Quán Cà Phê 123!", "QuanCaPhe123-PostgreSQL", "QuanCaPhe123-Server", "Quán Cà Phê 123! PostgreSQL"},
		{"   !!!   ", "OpenPOS-PostgreSQL", "OpenPOS-Server", "Open POS PostgreSQL"},
		{"", "OpenPOS-PostgreSQL", "OpenPOS-Server", "Open POS PostgreSQL"},
		{strings.Repeat("A", 50), strings.Repeat("A", 32) + "-PostgreSQL", strings.Repeat("A", 32) + "-Server", strings.Repeat("A", 50) + " PostgreSQL"},
	}
	for _, tc := range cases {
		got := DefaultNames(tc.appName)
		if got.PostgresName != tc.wantPG {
			t.Errorf("DefaultNames(%q).PostgresName = %q, want %q", tc.appName, got.PostgresName, tc.wantPG)
		}
		if got.ServerName != tc.wantServer {
			t.Errorf("DefaultNames(%q).ServerName = %q, want %q", tc.appName, got.ServerName, tc.wantServer)
		}
		if got.PostgresDisplay != tc.wantPGDisp {
			t.Errorf("DefaultNames(%q).PostgresDisplay = %q, want %q", tc.appName, got.PostgresDisplay, tc.wantPGDisp)
		}
	}
}

func TestResolveNames_PreservesStoredNames(t *testing.T) {
	got := ResolveNames("New Brand", "OldPOS-PostgreSQL", "OldPOS-Server")
	if got.PostgresName != "OldPOS-PostgreSQL" || got.ServerName != "OldPOS-Server" {
		t.Fatalf("ResolveNames did not preserve stored names: %+v", got)
	}
	if got.ServerDisplay != "New Brand Server" {
		t.Fatalf("ServerDisplay = %q", got.ServerDisplay)
	}
}

func TestMatchesWorkspaceBinaryPath(t *testing.T) {
	root := filepath.Join(`C:\Open POS Data`, "store 1")
	shim := filepath.Join(root, "runtime", "service", "open-pos-service.exe")
	binPath := BuildServiceBinaryPath(shim, RoleServer, root)

	if !MatchesWorkspaceBinaryPath(binPath, shim, RoleServer, root) {
		t.Fatalf("expected match for %q", binPath)
	}
	if MatchesWorkspaceBinaryPath(binPath, shim, RolePostgres, root) {
		t.Fatalf("wrong role must not match")
	}
	if MatchesWorkspaceBinaryPath(binPath, shim, RoleServer, `C:\OtherDir`) {
		t.Fatalf("other data dir must not match")
	}
}
```

Create `apps/launcher/internal/winservice/acl_windows_test.go`:

```go
//go:build windows

package winservice

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
	"golang.org/x/sys/windows"
)

func TestBuildServiceDACL_GrantsInteractiveControlWithoutAdminRights(t *testing.T) {
	sd, err := buildScopedServiceSecurityDescriptor()
	if err != nil {
		t.Fatalf("buildScopedServiceSecurityDescriptor: %v", err)
	}
	if sd == nil {
		t.Fatal("expected non-nil security descriptor")
	}
	if !sd.IsValid() {
		t.Fatal("expected valid security descriptor")
	}
	dacl, defaulted, err := sd.DACL()
	if err != nil || dacl == nil || defaulted {
		t.Fatalf("expected explicit non-defaulted DACL, got err=%v defaulted=%v", err, defaulted)
	}
}

func TestGrantWorkspaceACLs_NonElevatedTempDir(t *testing.T) {
	root := t.TempDir()
	layout := workspace.NewLayout(root)
	if err := layout.EnsureDirs(); err != nil {
		t.Fatalf("EnsureDirs: %v", err)
	}
	if err := os.MkdirAll(layout.ServiceDir, 0o755); err != nil {
		t.Fatalf("MkdirAll ServiceDir: %v", err)
	}
	if err := os.WriteFile(layout.ConfigFile, []byte(`{}`), 0o644); err != nil {
		t.Fatalf("WriteFile launcher.json: %v", err)
	}
	if err := GrantWorkspaceACLs(layout); err != nil {
		t.Fatalf("GrantWorkspaceACLs: %v", err)
	}
	// Verify NetworkService SID is present in DACL of <DataDir>\data.
	nsSID, err := windows.CreateWellKnownSid(windows.WinNetworkServiceSid)
	if err != nil {
		t.Fatalf("CreateWellKnownSid: %v", err)
	}
	sd, err := windows.GetNamedSecurityInfo(
		layout.DataDir,
		windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION,
	)
	if err != nil {
		t.Fatalf("GetNamedSecurityInfo: %v", err)
	}
	dacl, _, err := sd.DACL()
	if err != nil || dacl == nil {
		t.Fatalf("DACL: %v", err)
	}
	if !aclHasSID(dacl, nsSID) {
		t.Fatalf("expected NetworkService SID in %s DACL", filepath.Clean(layout.DataDir))
	}
}
```

- [ ] **Step 2: Run tests to verify failure**

Run (from `apps/launcher`):
`go test ./internal/winservice -v`
Expected: FAIL (missing source files / symbols).

- [ ] **Step 3: Implement `errors.go`, `names.go`, `scm.go`, `scm_windows.go`, `scm_other.go`, `acl_windows.go`, `acl_other.go`**

Create `apps/launcher/internal/winservice/errors.go`:

```go
package winservice

import "errors"

var (
	ErrUnsupportedPlatform = errors.New("chế độ Windows Service chỉ hỗ trợ trên Windows")
	ErrElevationCancelled  = errors.New("người dùng đã hủy yêu cầu quyền Quản trị (UAC)")
	ErrServiceNotInstalled = errors.New("dịch vụ Windows chưa được đăng ký")
	ErrServiceDrift        = errors.New("dịch vụ Windows không khớp với thư mục dữ liệu hiện tại")
	ErrHelperFailed        = errors.New("trình cài đặt dịch vụ gặp lỗi")
)
```

Create `apps/launcher/internal/winservice/names.go`:

```go
package winservice

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode"
)

const (
	RolePostgres = "postgres"
	RoleServer   = "server"

	ServiceAccountNetworkService = `NT AUTHORITY\NetworkService`
)

type ServiceNames struct {
	PostgresName        string
	ServerName          string
	PostgresDisplay     string
	ServerDisplay       string
	PostgresDescription string
	ServerDescription   string
}

// DefaultNames derives ASCII-safe Windows SCM service identifiers and human-readable
// display names from the configured application brand name.
func DefaultNames(appName string) ServiceNames {
	display := strings.TrimSpace(appName)
	if display == "" {
		display = "Open POS"
	}
	slug := asciiSlug(display)
	if slug == "" {
		slug = "OpenPOS"
	}
	if len(slug) > 32 {
		slug = slug[:32]
	}
	return ServiceNames{
		PostgresName:        slug + "-PostgreSQL",
		ServerName:          slug + "-Server",
		PostgresDisplay:     display + " PostgreSQL",
		ServerDisplay:       display + " Server",
		PostgresDescription: fmt.Sprintf("PostgreSQL 18 database service for %s", display),
		ServerDescription:   fmt.Sprintf("%s POS HTTP server service", display),
	}
}

// ResolveNames keeps already-persisted SCM service names while refreshing display strings.
func ResolveNames(appName, storedPG, storedServer string) ServiceNames {
	names := DefaultNames(appName)
	if s := strings.TrimSpace(storedPG); s != "" {
		names.PostgresName = s
	}
	if s := strings.TrimSpace(storedServer); s != "" {
		names.ServerName = s
	}
	return names
}

func asciiSlug(s string) string {
	var b strings.Builder
	for _, r := range s {
		r = foldVietnamese(r)
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func foldVietnamese(r rune) rune {
	switch r {
	case 'à', 'á', 'ạ', 'ả', 'ã', 'â', 'ầ', 'ấ', 'ậ', 'ẩ', 'ẫ', 'ă', 'ằ', 'ắ', 'ặ', 'ẳ', 'ẵ':
		return 'a'
	case 'À', 'Á', 'Ạ', 'Ả', 'Ã', 'Â', 'Ầ', 'Ấ', 'Ậ', 'Ẩ', 'Ẫ', 'Ă', 'Ằ', 'Ắ', 'Ặ', 'Ẳ', 'Ẵ':
		return 'A'
	case 'è', 'é', 'ẹ', 'ẻ', 'ẽ', 'ê', 'ề', 'ế', 'ệ', 'ể', 'ễ':
		return 'e'
	case 'È', 'É', 'Ẹ', 'Ẻ', 'Ẽ', 'Ê', 'Ề', 'Ế', 'Ệ', 'Ể', 'Ễ':
		return 'E'
	case 'ì', 'í', 'ị', 'ỉ', 'ĩ':
		return 'i'
	case 'Ì', 'Í', 'Ị', 'Ỉ', 'Ĩ':
		return 'I'
	case 'ò', 'ó', 'ọ', 'ỏ', 'õ', 'ô', 'ồ', 'ố', 'ộ', 'ổ', 'ỗ', 'ơ', 'ờ', 'ớ', 'ợ', 'ở', 'ỡ':
		return 'o'
	case 'Ò', 'Ó', 'Ọ', 'Ỏ', 'Õ', 'Ô', 'Ồ', 'Ố', 'Ộ', 'Ổ', 'Ỗ', 'Ơ', 'Ờ', 'Ớ', 'Ợ', 'Ở', 'Ỡ':
		return 'O'
	case 'ù', 'ú', 'ụ', 'ủ', 'ũ', 'ư', 'ừ', 'ứ', 'ự', 'ử', 'ữ':
		return 'u'
	case 'Ù', 'Ú', 'Ụ', 'Ủ', 'Ũ', 'Ư', 'Ừ', 'Ứ', 'Ự', 'Ử', 'Ữ':
		return 'U'
	case 'ỳ', 'ý', 'ỵ', 'ỷ', 'ỹ':
		return 'y'
	case 'Ỳ', 'Ý', 'Ỵ', 'Ỷ', 'Ỹ':
		return 'Y'
	case 'đ':
		return 'd'
	case 'Đ':
		return 'D'
	default:
		if r > unicode.MaxASCII {
			return 0
		}
		return r
	}
}

func ServiceHostArgs(role, dataDir string) []string {
	return []string{"--service-host", "--role=" + role, "--data-dir", filepath.Clean(dataDir)}
}

// BuildServiceBinaryPath returns the exact Windows SCM BinaryPathName command line.
func BuildServiceBinaryPath(exePath, role, dataDir string) string {
	cleanExe := filepath.Clean(exePath)
	cleanDir := filepath.Clean(dataDir)
	return fmt.Sprintf(`"%s" --service-host --role=%s --data-dir "%s"`, cleanExe, role, cleanDir)
}

// MatchesWorkspaceBinaryPath reports whether an SCM BinaryPathName targets the expected
// shim executable, role, and workspace root (case-insensitive on Windows paths).
func MatchesWorkspaceBinaryPath(binaryPathName, shimExe, role, dataDir string) bool {
	norm := func(s string) string {
		return strings.ToLower(strings.Join(strings.Fields(strings.TrimSpace(s)), " "))
	}
	want := norm(BuildServiceBinaryPath(shimExe, role, dataDir))
	got := norm(binaryPathName)
	return got == want
}
```

Create `apps/launcher/internal/winservice/scm.go`:

```go
package winservice

import "context"

type ServiceState int

const (
	StateUnknown ServiceState = iota
	StateStopped
	StateStartPending
	StateStopPending
	StateRunning
)

type ServiceConfigSpec struct {
	Name         string
	DisplayName  string
	Description  string
	ExePath      string
	Args         []string
	StartName    string
	Dependencies []string
}

type ServiceInfo struct {
	Name           string
	Exists         bool
	State          ServiceState
	BinaryPathName string
	StartType      uint32
	ProcessID      uint32
}

// SCMClient abstracts Windows Service Control Manager operations so both
// WindowsServiceManager and --service-ctl can be thoroughly unit-tested without Admin.
type SCMClient interface {
	Query(ctx context.Context, name string) (ServiceInfo, error)
	Start(ctx context.Context, name string) error
	Stop(ctx context.Context, name string) error
	CreateOrUpdate(ctx context.Context, spec ServiceConfigSpec) error
	Delete(ctx context.Context, name string) error
	Close() error
}
```

Create `apps/launcher/internal/winservice/scm_windows.go`:

```go
//go:build windows

package winservice

import (
	"context"
	"errors"
	"fmt"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

const (
	nonElevatedServiceAccess = windows.SERVICE_QUERY_CONFIG |
		windows.SERVICE_QUERY_STATUS |
		windows.SERVICE_ENUMERATE_DEPENDENTS |
		windows.SERVICE_START |
		windows.SERVICE_STOP |
		windows.SERVICE_INTERROGATE |
		windows.READ_CONTROL
)

func IsSupported() bool { return true }

type windowsSCMClient struct {
	m      *mgr.Mgr
	admin  bool
	access uint32
}

// OpenSCMReadControl connects to the local SCM without Administrator privileges,
// using only SC_MANAGER_CONNECT and opening individual services with scoped access.
func OpenSCMReadControl() (SCMClient, error) {
	h, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return nil, fmt.Errorf("mở Windows SCM: %w", err)
	}
	return &windowsSCMClient{
		m:      &mgr.Mgr{Handle: h},
		admin:  false,
		access: nonElevatedServiceAccess,
	}, nil
}

// OpenSCMAdmin connects to the local SCM with full administrative rights (for --service-ctl).
func OpenSCMAdmin() (SCMClient, error) {
	m, err := mgr.Connect()
	if err != nil {
		return nil, fmt.Errorf("kết nối quản trị Windows SCM: %w", err)
	}
	return &windowsSCMClient{
		m:      m,
		admin:  true,
		access: windows.SERVICE_ALL_ACCESS,
	}, nil
}

func (c *windowsSCMClient) Close() error {
	if c == nil || c.m == nil {
		return nil
	}
	err := c.m.Disconnect()
	c.m = nil
	return err
}

func (c *windowsSCMClient) openService(name string, access uint32) (*mgr.Service, error) {
	namePtr, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}
	h, err := windows.OpenService(c.m.Handle, namePtr, access)
	if err != nil {
		if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
			return nil, ErrServiceNotInstalled
		}
		return nil, err
	}
	return &mgr.Service{Name: name, Handle: h}, nil
}

func (c *windowsSCMClient) Query(ctx context.Context, name string) (ServiceInfo, error) {
	if err := ctx.Err(); err != nil {
		return ServiceInfo{}, err
	}
	s, err := c.openService(name, windows.SERVICE_QUERY_STATUS|windows.SERVICE_QUERY_CONFIG)
	if err != nil {
		if errors.Is(err, ErrServiceNotInstalled) {
			return ServiceInfo{Name: name, Exists: false, State: StateStopped}, nil
		}
		return ServiceInfo{}, fmt.Errorf("mở service %s: %w", name, err)
	}
	defer s.Close()

	st, err := s.Query()
	if err != nil {
		return ServiceInfo{}, fmt.Errorf("truy vấn trạng thái %s: %w", name, err)
	}
	cfg, err := s.Config()
	if err != nil {
		return ServiceInfo{}, fmt.Errorf("truy vấn cấu hình %s: %w", name, err)
	}
	return ServiceInfo{
		Name:           name,
		Exists:         true,
		State:          mapSVCState(st.State),
		BinaryPathName: cfg.BinaryPathName,
		StartType:      cfg.StartType,
		ProcessID:      st.ProcessId,
	}, nil
}

func (c *windowsSCMClient) Start(ctx context.Context, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s, err := c.openService(name, windows.SERVICE_START|windows.SERVICE_QUERY_STATUS)
	if err != nil {
		return fmt.Errorf("mở service %s để khởi động: %w", name, err)
	}
	defer s.Close()

	if err := s.Start(); err != nil {
		if errors.Is(err, windows.ERROR_SERVICE_ALREADY_RUNNING) {
			return nil
		}
		return fmt.Errorf("khởi động service %s: %w", name, err)
	}
	return nil
}

func (c *windowsSCMClient) Stop(ctx context.Context, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s, err := c.openService(name, windows.SERVICE_STOP|windows.SERVICE_QUERY_STATUS)
	if err != nil {
		if errors.Is(err, ErrServiceNotInstalled) {
			return nil
		}
		return fmt.Errorf("mở service %s để dừng: %w", name, err)
	}
	defer s.Close()

	if _, err := s.Control(svc.Stop); err != nil {
		if errors.Is(err, windows.ERROR_SERVICE_NOT_ACTIVE) {
			return nil
		}
		return fmt.Errorf("gửi lệnh dừng service %s: %w", name, err)
	}
	return nil
}

func (c *windowsSCMClient) CreateOrUpdate(ctx context.Context, spec ServiceConfigSpec) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !c.admin {
		return fmt.Errorf("cần quyền Quản trị để đăng ký service %s", spec.Name)
	}
	startName := spec.StartName
	if startName == "" {
		startName = ServiceAccountNetworkService
	}
	cfg := mgr.Config{
		ServiceType:      windows.SERVICE_WIN32_OWN_PROCESS,
		StartType:        mgr.StartAutomatic,
		ErrorControl:     mgr.ErrorNormal,
		DisplayName:      spec.DisplayName,
		Description:      spec.Description,
		ServiceStartName: startName,
		Password:         "",
		Dependencies:     spec.Dependencies,
		DelayedAutoStart: false,
	}

	s, err := c.m.OpenService(spec.Name)
	if err != nil {
		s, err = c.m.CreateService(spec.Name, spec.ExePath, cfg, spec.Args...)
		if err != nil {
			return fmt.Errorf("tạo Windows Service %s: %w", spec.Name, err)
		}
	} else {
		// Update existing service config including BinaryPathName.
		cfg.BinaryPathName = buildQuotedBinaryPath(spec.ExePath, spec.Args)
		if err := s.UpdateConfig(cfg); err != nil {
			_ = s.Close()
			return fmt.Errorf("cập nhật cấu hình Windows Service %s: %w", spec.Name, err)
		}
	}
	defer s.Close()

	actions := []mgr.RecoveryAction{
		{Type: mgr.ServiceRestart, Delay: 5 * time.Second},
		{Type: mgr.ServiceRestart, Delay: 15 * time.Second},
		{Type: mgr.ServiceRestart, Delay: 30 * time.Second},
	}
	if err := s.SetRecoveryActions(actions, 86400); err != nil {
		return fmt.Errorf("thiết lập tự khôi phục cho %s: %w", spec.Name, err)
	}
	if err := applyScopedServiceDACL(s.Handle); err != nil {
		return fmt.Errorf("cấp quyền điều khiển cho %s: %w", spec.Name, err)
	}
	return nil
}

func (c *windowsSCMClient) Delete(ctx context.Context, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !c.admin {
		return fmt.Errorf("cần quyền Quản trị để xóa service %s", name)
	}
	s, err := c.openService(name, windows.SERVICE_ALL_ACCESS)
	if err != nil {
		if errors.Is(err, ErrServiceNotInstalled) {
			return nil
		}
		return fmt.Errorf("mở service %s để xóa: %w", name, err)
	}
	defer s.Close()
	if err := s.Delete(); err != nil && !errors.Is(err, windows.ERROR_SERVICE_MARKED_FOR_DELETE) {
		return fmt.Errorf("xóa service %s: %w", name, err)
	}
	return nil
}

func mapSVCState(st svc.State) ServiceState {
	switch st {
	case svc.Stopped:
		return StateStopped
	case svc.StartPending:
		return StateStartPending
	case svc.StopPending:
		return StateStopPending
	case svc.Running:
		return StateRunning
	default:
		return StateUnknown
	}
}

func buildQuotedBinaryPath(exePath string, args []string) string {
	cmd := `"` + exePath + `"`
	for _, a := range args {
		cmd += " " + windows.EscapeArg(a)
	}
	return cmd
}

// Keep unsafe referenced for Windows security APIs in sibling files.
var _ = unsafe.Sizeof(0)
```

Create `apps/launcher/internal/winservice/scm_other.go`:

```go
//go:build !windows

package winservice

func IsSupported() bool { return false }

func OpenSCMReadControl() (SCMClient, error) { return nil, ErrUnsupportedPlatform }

func OpenSCMAdmin() (SCMClient, error) { return nil, ErrUnsupportedPlatform }
```

Create `apps/launcher/internal/winservice/acl_windows.go`:

```go
//go:build windows

package winservice

import (
	"fmt"
	"os"
	"unsafe"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
	"golang.org/x/sys/windows"
)

var (
	modAdvapi32                  = windows.NewLazySystemDLL("advapi32.dll")
	procSetServiceObjectSecurity = modAdvapi32.NewProc("SetServiceObjectSecurity")
)

// GrantWorkspaceACLs grants additive least-privilege NTFS ACLs for NT AUTHORITY\NetworkService
// without removing any existing user/owner permissions.
func GrantWorkspaceACLs(layout workspace.Layout) error {
	nsSID, err := windows.CreateWellKnownSid(windows.WinNetworkServiceSid)
	if err != nil {
		return fmt.Errorf("create NetworkService SID: %w", err)
	}

	// 1. <DataDir>: read + traverse on root and direct child files (launcher.json & atomic .tmp),
	//    NO_PROPAGATE_INHERIT_ACE avoids recursing into unrelated sibling subfolders.
	if err := grantPathACL(
		layout.Root,
		nsSID,
		windows.GENERIC_READ|windows.FILE_TRAVERSE|windows.FILE_LIST_DIRECTORY,
		windows.OBJECT_INHERIT_ACE|windows.NO_PROPAGATE_INHERIT_ACE,
	); err != nil {
		return fmt.Errorf("cấp quyền đọc thư mục dữ liệu %s: %w", layout.Root, err)
	}
	if _, statErr := os.Stat(layout.ConfigFile); statErr == nil {
		if err := grantPathACL(layout.ConfigFile, nsSID, windows.GENERIC_READ, windows.NO_INHERITANCE); err != nil {
			return fmt.Errorf("cấp quyền đọc launcher.json: %w", err)
		}
	}

	// 2. <DataDir>\data and <DataDir>\logs: inherited Modify for pgdata, media, restore-staging, and logs.
	modifyMask := uint32(windows.FILE_GENERIC_READ | windows.FILE_GENERIC_WRITE | windows.FILE_GENERIC_EXECUTE | windows.DELETE)
	for _, dir := range []string{layout.DataDir, layout.LogsDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("tạo thư mục %s: %w", dir, err)
		}
		if err := grantPathACL(dir, nsSID, modifyMask, windows.OBJECT_INHERIT_ACE|windows.CONTAINER_INHERIT_ACE); err != nil {
			return fmt.Errorf("cấp quyền ghi %s: %w", dir, err)
		}
	}

	// 3. <DataDir>\runtime: inherited Read & Execute (postgres binaries, server exe/.env, service shim, updates).
	rxMask := uint32(windows.FILE_GENERIC_READ | windows.FILE_GENERIC_EXECUTE)
	if err := os.MkdirAll(layout.RuntimeDir, 0o755); err != nil {
		return fmt.Errorf("tạo thư mục %s: %w", layout.RuntimeDir, err)
	}
	if err := grantPathACL(layout.RuntimeDir, nsSID, rxMask, windows.OBJECT_INHERIT_ACE|windows.CONTAINER_INHERIT_ACE); err != nil {
		return fmt.Errorf("cấp quyền thực thi %s: %w", layout.RuntimeDir, err)
	}
	return nil
}

// GrantShimReadExecuteACL ensures NT AUTHORITY\NetworkService can execute a freshly replaced shim binary.
func GrantShimReadExecuteACL(shimPath string) error {
	nsSID, err := windows.CreateWellKnownSid(windows.WinNetworkServiceSid)
	if err != nil {
		return fmt.Errorf("create NetworkService SID: %w", err)
	}
	rxMask := uint32(windows.FILE_GENERIC_READ | windows.FILE_GENERIC_EXECUTE)
	return grantPathACL(shimPath, nsSID, rxMask, windows.NO_INHERITANCE)
}

func grantPathACL(path string, sid *windows.SID, accessMask uint32, inheritance uint32) error {
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	oldDACL, _, err := sd.DACL()
	if err != nil {
		return err
	}
	ea := []windows.EXPLICIT_ACCESS{{
		AccessPermissions: windows.ACCESS_MASK(accessMask),
		AccessMode:        windows.GRANT_ACCESS,
		Inheritance:       inheritance,
		Trustee: windows.TRUSTEE{
			TrusteeForm:  windows.TRUSTEE_IS_SID,
			TrusteeType:  windows.TRUSTEE_IS_WELL_KNOWN_GROUP,
			TrusteeValue: windows.TrusteeValueFromSID(sid),
		},
	}}
	newDACL, err := windows.ACLFromEntries(ea, oldDACL)
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(
		path,
		windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION,
		nil,
		nil,
		newDACL,
		nil,
	)
}

func buildScopedServiceSecurityDescriptor() (*windows.SECURITY_DESCRIPTOR, error) {
	sysSID, err := windows.CreateWellKnownSid(windows.WinLocalSystemSid)
	if err != nil {
		return nil, err
	}
	adminSID, err := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	if err != nil {
		return nil, err
	}
	interactiveSID, err := windows.CreateWellKnownSid(windows.WinInteractiveSid)
	if err != nil {
		return nil, err
	}

	entries := []windows.EXPLICIT_ACCESS{
		{
			AccessPermissions: windows.SERVICE_ALL_ACCESS,
			AccessMode:        windows.SET_ACCESS,
			Inheritance:       windows.NO_INHERITANCE,
			Trustee: windows.TRUSTEE{
				TrusteeForm:  windows.TRUSTEE_IS_SID,
				TrusteeType:  windows.TRUSTEE_IS_WELL_KNOWN_GROUP,
				TrusteeValue: windows.TrusteeValueFromSID(sysSID),
			},
		},
		{
			AccessPermissions: windows.SERVICE_ALL_ACCESS,
			AccessMode:        windows.SET_ACCESS,
			Inheritance:       windows.NO_INHERITANCE,
			Trustee: windows.TRUSTEE{
				TrusteeForm:  windows.TRUSTEE_IS_SID,
				TrusteeType:  windows.TRUSTEE_IS_ALIAS,
				TrusteeValue: windows.TrusteeValueFromSID(adminSID),
			},
		},
		{
			AccessPermissions: windows.ACCESS_MASK(nonElevatedServiceAccess),
			AccessMode:        windows.SET_ACCESS,
			Inheritance:       windows.NO_INHERITANCE,
			Trustee: windows.TRUSTEE{
				TrusteeForm:  windows.TRUSTEE_IS_SID,
				TrusteeType:  windows.TRUSTEE_IS_WELL_KNOWN_GROUP,
				TrusteeValue: windows.TrusteeValueFromSID(interactiveSID),
			},
		},
	}

	dacl, err := windows.ACLFromEntries(entries, nil)
	if err != nil {
		return nil, err
	}
	sd, err := windows.NewSecurityDescriptor()
	if err != nil {
		return nil, err
	}
	if err := sd.SetDACL(dacl, true, false); err != nil {
		return nil, err
	}
	return sd.ToSelfRelative()
}

func applyScopedServiceDACL(svcHandle windows.Handle) error {
	sd, err := buildScopedServiceSecurityDescriptor()
	if err != nil {
		return err
	}
	r1, _, callErr := procSetServiceObjectSecurity.Call(
		uintptr(svcHandle),
		uintptr(windows.DACL_SECURITY_INFORMATION),
		uintptr(unsafe.Pointer(sd)),
	)
	if r1 == 0 {
		return callErr
	}
	return nil
}

// aclHasSID inspects a Win32 ACL to verify whether an ACCESS_ALLOWED_ACE exists for target.
func aclHasSID(acl *windows.ACL, target *windows.SID) bool {
	if acl == nil || target == nil {
		return false
	}
	var ace *windows.ACCESS_ALLOWED_ACE
	for i := uint32(0); i < uint32(acl.AceCount); i++ {
		if err := windows.GetAce(acl, i, &ace); err != nil || ace == nil {
			continue
		}
		sidPtr := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
		if sidPtr.Equals(target) {
			return true
		}
	}
	return false
}
```

Create `apps/launcher/internal/winservice/acl_other.go`:

```go
//go:build !windows

package winservice

import "github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"

func GrantWorkspaceACLs(workspace.Layout) error { return ErrUnsupportedPlatform }

func GrantShimReadExecuteACL(string) error { return ErrUnsupportedPlatform }
```

- [ ] **Step 4: Run tests to verify pass**

Run (from `apps/launcher`):
`go test ./internal/winservice -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add apps/launcher/internal/winservice/
git commit -m "feat(launcher): add internal/winservice naming, SCM client, and Windows ACL/DACL helpers"
```

---

### Task 3: `internal/winservice` Elevated Helper (`--service-ctl`) & Synchronous UAC Runner

**Files:**
- Create: `apps/launcher/internal/winservice/ctl.go`
- Create: `apps/launcher/internal/winservice/ctl_windows.go`
- Create: `apps/launcher/internal/winservice/ctl_other.go`
- Test: `apps/launcher/internal/winservice/ctl_test.go`

**Interfaces:**
- Consumes: `SCMClient`, `ServiceNames`, `ResolveNames`, `GrantWorkspaceACLs`, `GrantShimReadExecuteACL`, `workspace.Layout`, `config.Load`, `brand.Current()`.
- Produces:
  - `CtlAction` (`ActionInstall`, `ActionUninstall`, `ActionSyncShim`)
  - `CtlRequest{Action CtlAction, DataDir, SourceExe, PostgresService, ServerService, ResultFile string}`
  - `CtlResult{OK bool, Error, Code, PostgresService, ServerService string}`
  - `ExecuteCtl(ctx context.Context, req CtlRequest, deps CtlDeps) CtlResult`
  - `RunCtlCLI(args []string) (handled bool, exitCode int)`
  - `RunElevatedCtl(ctx context.Context, launcherExe string, req CtlRequest) (CtlResult, error)`
  - `CopyShimAtomic(srcExe, dstExe string) error`
  - `FilesSHA256Match(pathA, pathB string) (bool, error)`

- [ ] **Step 1: Write failing tests in `ctl_test.go`**

Create `apps/launcher/internal/winservice/ctl_test.go`:

```go
package winservice

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

type fakeSCM struct {
	services       map[string]ServiceInfo
	failCreateName string
	created        []ServiceConfigSpec
	deleted        []string
	stopped        []string
	started        []string
}

func newFakeSCM() *fakeSCM {
	return &fakeSCM{services: make(map[string]ServiceInfo)}
}

func (f *fakeSCM) Query(_ context.Context, name string) (ServiceInfo, error) {
	if info, ok := f.services[name]; ok {
		return info, nil
	}
	return ServiceInfo{Name: name, Exists: false, State: StateStopped}, nil
}

func (f *fakeSCM) Start(_ context.Context, name string) error {
	f.started = append(f.started, name)
	info := f.services[name]
	info.State = StateRunning
	f.services[name] = info
	return nil
}

func (f *fakeSCM) Stop(_ context.Context, name string) error {
	f.stopped = append(f.stopped, name)
	info := f.services[name]
	info.State = StateStopped
	f.services[name] = info
	return nil
}

func (f *fakeSCM) CreateOrUpdate(_ context.Context, spec ServiceConfigSpec) error {
	if spec.Name == f.failCreateName {
		return errors.New("simulated create failure")
	}
	f.created = append(f.created, spec)
	f.services[spec.Name] = ServiceInfo{
		Name:           spec.Name,
		Exists:         true,
		State:          StateStopped,
		BinaryPathName: BuildServiceBinaryPath(spec.ExePath, extractRole(spec.Args), extractDataDir(spec.Args)),
	}
	return nil
}

func (f *fakeSCM) Delete(_ context.Context, name string) error {
	f.deleted = append(f.deleted, name)
	delete(f.services, name)
	return nil
}

func (f *fakeSCM) Close() error { return nil }

func extractRole(args []string) string {
	for _, a := range args {
		if len(a) > 7 && a[:7] == "--role=" {
			return a[7:]
		}
	}
	return ""
}

func extractDataDir(args []string) string {
	for i := 0; i < len(args)-1; i++ {
		if args[i] == "--data-dir" {
			return args[i+1]
		}
	}
	return ""
}

func seedFakeWorkspace(t *testing.T) (workspace.Layout, string) {
	t.Helper()
	root := t.TempDir()
	l := workspace.NewLayout(root)
	if err := l.EnsureDirs(); err != nil {
		t.Fatalf("EnsureDirs: %v", err)
	}
	for _, dir := range []string{l.PostgresBinDir, l.PGDataDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("MkdirAll: %v", err)
		}
	}
	if err := config.Save(l.ConfigFile, config.Default()); err != nil {
		t.Fatalf("config.Save: %v", err)
	}
	for _, f := range []string{
		filepath.Join(l.PostgresBinDir, "pg_ctl.exe"),
		l.ServerExe,
		filepath.Join(l.PGDataDir, "PG_VERSION"),
	} {
		if err := os.WriteFile(f, []byte("stub"), 0o644); err != nil {
			t.Fatalf("WriteFile %s: %v", f, err)
		}
	}
	srcExe := filepath.Join(t.TempDir(), "open-pos-launcher.exe")
	if err := os.WriteFile(srcExe, []byte("launcher-binary-v1"), 0o755); err != nil {
		t.Fatalf("WriteFile srcExe: %v", err)
	}
	return l, srcExe
}

func TestExecuteCtl_InstallSuccessAndRollbackOnSecondServiceFailure(t *testing.T) {
	l, srcExe := seedFakeWorkspace(t)

	// 1. Rollback when Server service creation fails after PG succeeds.
	scmFail := newFakeSCM()
	scmFail.failCreateName = "OpenPOS-Server"
	res := ExecuteCtl(context.Background(), CtlRequest{
		Action:    ActionInstall,
		DataDir:   l.Root,
		SourceExe: srcExe,
	}, CtlDeps{
		OpenSCM:    func() (SCMClient, error) { return scmFail, nil },
		GrantACLs:  func(workspace.Layout) error { return nil },
		GrantShim:  func(string) error { return nil },
		AppName:    "Open POS",
		PollDelay:  0,
	})
	if res.OK {
		t.Fatalf("expected failure when server service fails")
	}
	if len(scmFail.deleted) != 1 || scmFail.deleted[0] != "OpenPOS-PostgreSQL" {
		t.Fatalf("expected rollback delete of OpenPOS-PostgreSQL, got %v", scmFail.deleted)
	}

	// 2. Happy path install registers both with dependency.
	scmOK := newFakeSCM()
	res = ExecuteCtl(context.Background(), CtlRequest{
		Action:    ActionInstall,
		DataDir:   l.Root,
		SourceExe: srcExe,
	}, CtlDeps{
		OpenSCM:    func() (SCMClient, error) { return scmOK, nil },
		GrantACLs:  func(workspace.Layout) error { return nil },
		GrantShim:  func(string) error { return nil },
		AppName:    "Open POS",
		PollDelay:  0,
	})
	if !res.OK || res.PostgresService != "OpenPOS-PostgreSQL" || res.ServerService != "OpenPOS-Server" {
		t.Fatalf("unexpected install result: %+v", res)
	}
	if len(scmOK.created) != 2 || len(scmOK.created[1].Dependencies) != 1 || scmOK.created[1].Dependencies[0] != "OpenPOS-PostgreSQL" {
		t.Fatalf("expected server dependency on PG, got %+v", scmOK.created)
	}
	match, err := FilesSHA256Match(srcExe, l.ServiceExe)
	if err != nil || !match {
		t.Fatalf("expected copied shim to match source exe, match=%v err=%v", match, err)
	}
}

func TestExecuteCtl_UninstallIdempotentAndRemovesShim(t *testing.T) {
	l, srcExe := seedFakeWorkspace(t)
	if err := CopyShimAtomic(srcExe, l.ServiceExe); err != nil {
		t.Fatalf("CopyShimAtomic: %v", err)
	}
	scm := newFakeSCM()
	scm.services["OpenPOS-PostgreSQL"] = ServiceInfo{Name: "OpenPOS-PostgreSQL", Exists: true, State: StateRunning}
	scm.services["OpenPOS-Server"] = ServiceInfo{Name: "OpenPOS-Server", Exists: true, State: StateRunning}

	res := ExecuteCtl(context.Background(), CtlRequest{
		Action:          ActionUninstall,
		DataDir:         l.Root,
		PostgresService: "OpenPOS-PostgreSQL",
		ServerService:   "OpenPOS-Server",
	}, CtlDeps{
		OpenSCM:   func() (SCMClient, error) { return scm, nil },
		AppName:   "Open POS",
		PollDelay: 0,
	})
	if !res.OK {
		t.Fatalf("uninstall failed: %+v", res)
	}
	if _, err := os.Stat(l.ServiceExe); !os.IsNotExist(err) {
		t.Fatalf("expected shim exe removed, err=%v", err)
	}
	// Running uninstall a second time when services no longer exist must remain idempotent.
	res2 := ExecuteCtl(context.Background(), CtlRequest{
		Action:          ActionUninstall,
		DataDir:         l.Root,
		PostgresService: "OpenPOS-PostgreSQL",
		ServerService:   "OpenPOS-Server",
	}, CtlDeps{
		OpenSCM:   func() (SCMClient, error) { return scm, nil },
		AppName:   "Open POS",
		PollDelay: 0,
	})
	if !res2.OK {
		t.Fatalf("idempotent uninstall failed: %+v", res2)
	}
}

func TestExecuteCtl_SyncShimRestartsOnlyPreviouslyRunningServices(t *testing.T) {
	l, srcExe := seedFakeWorkspace(t)
	if err := CopyShimAtomic(srcExe, l.ServiceExe); err != nil {
		t.Fatalf("CopyShimAtomic: %v", err)
	}
	newSrc := filepath.Join(t.TempDir(), "open-pos-launcher-v2.exe")
	if err := os.WriteFile(newSrc, []byte("launcher-binary-v2"), 0o755); err != nil {
		t.Fatalf("WriteFile v2: %v", err)
	}
	scm := newFakeSCM()
	scm.services["OpenPOS-PostgreSQL"] = ServiceInfo{Name: "OpenPOS-PostgreSQL", Exists: true, State: StateRunning}
	scm.services["OpenPOS-Server"] = ServiceInfo{Name: "OpenPOS-Server", Exists: true, State: StateStopped}

	res := ExecuteCtl(context.Background(), CtlRequest{
		Action:          ActionSyncShim,
		DataDir:         l.Root,
		SourceExe:       newSrc,
		PostgresService: "OpenPOS-PostgreSQL",
		ServerService:   "OpenPOS-Server",
	}, CtlDeps{
		OpenSCM:   func() (SCMClient, error) { return scm, nil },
		GrantShim: func(string) error { return nil },
		AppName:   "Open POS",
		PollDelay: 0,
	})
	if !res.OK {
		t.Fatalf("sync-shim failed: %+v", res)
	}
	if len(scm.started) != 1 || scm.started[0] != "OpenPOS-PostgreSQL" {
		t.Fatalf("expected only PG restarted, got %v", scm.started)
	}
	match, _ := FilesSHA256Match(newSrc, l.ServiceExe)
	if !match {
		t.Fatal("expected shim updated to v2")
	}
}
```

- [ ] **Step 2: Run tests to verify failure**

Run (from `apps/launcher`):
`go test ./internal/winservice -run TestExecuteCtl -v`
Expected: FAIL (`ExecuteCtl`, `ActionInstall`, etc. undefined).

- [ ] **Step 3: Implement `ctl.go`, `ctl_windows.go`, `ctl_other.go`**

Create `apps/launcher/internal/winservice/ctl.go`:

```go
package winservice

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/brand"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

type CtlAction string

const (
	ActionInstall   CtlAction = "install"
	ActionUninstall CtlAction = "uninstall"
	ActionSyncShim  CtlAction = "sync-shim"
)

type CtlRequest struct {
	Action          CtlAction
	DataDir         string
	SourceExe       string
	PostgresService string
	ServerService   string
	ResultFile      string
}

type CtlResult struct {
	OK              bool   `json:"ok"`
	Error           string `json:"error,omitempty"`
	Code            string `json:"code,omitempty"`
	PostgresService string `json:"postgres_service,omitempty"`
	ServerService   string `json:"server_service,omitempty"`
}

type CtlDeps struct {
	OpenSCM   func() (SCMClient, error)
	GrantACLs func(workspace.Layout) error
	GrantShim func(string) error
	AppName   string
	PollDelay time.Duration
}

func (d CtlDeps) withDefaults() CtlDeps {
	if d.OpenSCM == nil {
		d.OpenSCM = OpenSCMAdmin
	}
	if d.GrantACLs == nil {
		d.GrantACLs = GrantWorkspaceACLs
	}
	if d.GrantShim == nil {
		d.GrantShim = GrantShimReadExecuteACL
	}
	if strings.TrimSpace(d.AppName) == "" {
		d.AppName = brand.Current().AppName
	}
	if d.PollDelay == 0 {
		d.PollDelay = 250 * time.Millisecond
	}
	return d
}

// RunCtlCLI inspects process argv for --service-ctl. Returns handled=true when the
// launcher was invoked as the elevated control helper and must exit immediately.
func RunCtlCLI(args []string) (handled bool, exitCode int) {
	hasCtl := false
	for _, a := range args {
		if a == "--service-ctl" || strings.HasPrefix(a, "--service-ctl=") {
			hasCtl = true
			break
		}
	}
	if !hasCtl {
		return false, 0
	}

	fs := flag.NewFlagSet("service-ctl", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var (
		actionStr   string
		dataDir     string
		sourceExe   string
		pgService   string
		srvService  string
		resultFile  string
	)
	fs.StringVar(&actionStr, "service-ctl", "", "install|uninstall|sync-shim")
	fs.StringVar(&dataDir, "data-dir", "", "workspace root")
	fs.StringVar(&sourceExe, "source-exe", "", "launcher exe path")
	fs.StringVar(&pgService, "pg-service", "", "postgres service name")
	fs.StringVar(&srvService, "server-service", "", "server service name")
	fs.StringVar(&resultFile, "result-file", "", "result json file")

	if err := fs.Parse(args); err != nil {
		writeCtlResult(resultFile, CtlResult{OK: false, Error: err.Error(), Code: "invalid_args"})
		return true, 2
	}
	if sourceExe == "" {
		sourceExe, _ = os.Executable()
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	res := ExecuteCtl(ctx, CtlRequest{
		Action:          CtlAction(strings.TrimSpace(actionStr)),
		DataDir:         dataDir,
		SourceExe:       sourceExe,
		PostgresService: pgService,
		ServerService:   srvService,
		ResultFile:      resultFile,
	}, CtlDeps{})
	writeCtlResult(resultFile, res)
	if !res.OK {
		return true, 1
	}
	return true, 0
}

func writeCtlResult(path string, res CtlResult) {
	if strings.TrimSpace(path) == "" {
		return
	}
	raw, err := json.Marshal(res)
	if err != nil {
		return
	}
	_ = config.AtomicWriteFile(path, raw, 0o600)
}

func ExecuteCtl(ctx context.Context, req CtlRequest, deps CtlDeps) CtlResult {
	deps = deps.withDefaults()
	fail := func(code string, err error) CtlResult {
		return CtlResult{OK: false, Code: code, Error: config.RedactSecrets(err.Error())}
	}
	if strings.TrimSpace(req.DataDir) == "" {
		return fail("invalid_data_dir", errors.New("thiếu thư mục dữ liệu"))
	}
	layout := workspace.NewLayout(req.DataDir)
	names := ResolveNames(deps.AppName, req.PostgresService, req.ServerService)

	scm, err := deps.OpenSCM()
	if err != nil {
		return fail("open_scm", err)
	}
	defer scm.Close()

	switch req.Action {
	case ActionInstall:
		return execInstall(ctx, layout, req.SourceExe, names, scm, deps)
	case ActionUninstall:
		return execUninstall(ctx, layout, names, scm, deps)
	case ActionSyncShim:
		return execSyncShim(ctx, layout, req.SourceExe, names, scm, deps)
	default:
		return fail("unknown_action", fmt.Errorf("hành động không hợp lệ: %q", req.Action))
	}
}

func execInstall(ctx context.Context, layout workspace.Layout, sourceExe string, names ServiceNames, scm SCMClient, deps CtlDeps) CtlResult {
	fail := func(code string, err error) CtlResult {
		return CtlResult{OK: false, Code: code, Error: config.RedactSecrets(err.Error())}
	}
	if err := validateInstallWorkspace(layout); err != nil {
		return fail("validate_workspace", err)
	}
	if err := CopyShimAtomic(sourceExe, layout.ServiceExe); err != nil {
		return fail("copy_shim", err)
	}
	if err := deps.GrantACLs(layout); err != nil {
		return fail("grant_acls", err)
	}
	if err := deps.GrantShim(layout.ServiceExe); err != nil {
		return fail("grant_shim", err)
	}

	pgSpec := ServiceConfigSpec{
		Name:        names.PostgresName,
		DisplayName: names.PostgresDisplay,
		Description: names.PostgresDescription,
		ExePath:     layout.ServiceExe,
		Args:        ServiceHostArgs(RolePostgres, layout.Root),
		StartName:   ServiceAccountNetworkService,
	}
	if err := scm.CreateOrUpdate(ctx, pgSpec); err != nil {
		return fail("create_pg_service", err)
	}

	srvSpec := ServiceConfigSpec{
		Name:         names.ServerName,
		DisplayName:  names.ServerDisplay,
		Description:  names.ServerDescription,
		ExePath:      layout.ServiceExe,
		Args:         ServiceHostArgs(RoleServer, layout.Root),
		StartName:    ServiceAccountNetworkService,
		Dependencies: []string{names.PostgresName},
	}
	if err := scm.CreateOrUpdate(ctx, srvSpec); err != nil {
		_ = scm.Delete(context.Background(), names.PostgresName)
		return fail("create_server_service", err)
	}

	return CtlResult{
		OK:              true,
		PostgresService: names.PostgresName,
		ServerService:   names.ServerName,
	}
}

func execUninstall(ctx context.Context, layout workspace.Layout, names ServiceNames, scm SCMClient, deps CtlDeps) CtlResult {
	fail := func(code string, err error) CtlResult {
		return CtlResult{OK: false, Code: code, Error: config.RedactSecrets(err.Error())}
	}
	if err := stopAndWait(ctx, scm, names.ServerName, 20*time.Second, deps.PollDelay); err != nil {
		return fail("stop_server", err)
	}
	if err := scm.Delete(ctx, names.ServerName); err != nil {
		return fail("delete_server", err)
	}
	if err := stopAndWait(ctx, scm, names.PostgresName, 35*time.Second, deps.PollDelay); err != nil {
		return fail("stop_postgres", err)
	}
	if err := scm.Delete(ctx, names.PostgresName); err != nil {
		return fail("delete_postgres", err)
	}
	_ = removeWithRetry(layout.ServiceExe, 5, deps.PollDelay)
	_ = os.Remove(layout.ServiceDir) // removes only if empty
	return CtlResult{
		OK:              true,
		PostgresService: names.PostgresName,
		ServerService:   names.ServerName,
	}
}

func execSyncShim(ctx context.Context, layout workspace.Layout, sourceExe string, names ServiceNames, scm SCMClient, deps CtlDeps) CtlResult {
	fail := func(code string, err error) CtlResult {
		return CtlResult{OK: false, Code: code, Error: config.RedactSecrets(err.Error())}
	}
	pgInfo, err := scm.Query(ctx, names.PostgresName)
	if err != nil {
		return fail("query_pg", err)
	}
	srvInfo, err := scm.Query(ctx, names.ServerName)
	if err != nil {
		return fail("query_server", err)
	}
	pgWasRunning := pgInfo.Exists && pgInfo.State == StateRunning
	srvWasRunning := srvInfo.Exists && srvInfo.State == StateRunning

	if err := stopAndWait(ctx, scm, names.ServerName, 20*time.Second, deps.PollDelay); err != nil {
		return fail("stop_server", err)
	}
	if err := stopAndWait(ctx, scm, names.PostgresName, 35*time.Second, deps.PollDelay); err != nil {
		return fail("stop_postgres", err)
	}

	if err := CopyShimAtomic(sourceExe, layout.ServiceExe); err != nil {
		return fail("copy_shim", err)
	}
	if err := deps.GrantShim(layout.ServiceExe); err != nil {
		return fail("grant_shim", err)
	}

	if pgWasRunning {
		if err := scm.Start(ctx, names.PostgresName); err != nil {
			return fail("restart_pg", err)
		}
	}
	if srvWasRunning {
		if err := scm.Start(ctx, names.ServerName); err != nil {
			return fail("restart_server", err)
		}
	}
	return CtlResult{
		OK:              true,
		PostgresService: names.PostgresName,
		ServerService:   names.ServerName,
	}
}

func validateInstallWorkspace(layout workspace.Layout) error {
	required := []string{
		layout.ConfigFile,
		filepath.Join(layout.PostgresBinDir, "pg_ctl.exe"),
		layout.ServerExe,
		filepath.Join(layout.PGDataDir, "PG_VERSION"),
	}
	for _, p := range required {
		if _, err := os.Stat(p); err != nil {
			return fmt.Errorf("thiếu tệp hệ thống bắt buộc (%s): %w", filepath.Base(p), err)
		}
	}
	return nil
}

func stopAndWait(ctx context.Context, scm SCMClient, name string, timeout, pollDelay time.Duration) error {
	info, err := scm.Query(ctx, name)
	if err != nil {
		return err
	}
	if !info.Exists || info.State == StateStopped {
		return nil
	}
	if err := scm.Stop(ctx, name); err != nil {
		return err
	}
	deadline := time.Now().Add(timeout)
	for {
		cur, qerr := scm.Query(ctx, name)
		if qerr != nil {
			return qerr
		}
		if !cur.Exists || cur.State == StateStopped {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("quá thời gian chờ dừng service %s", name)
		}
		if pollDelay > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(pollDelay):
			}
		}
	}
}

func removeWithRetry(path string, attempts int, delay time.Duration) error {
	var lastErr error
	for i := 0; i < attempts; i++ {
		err := os.Remove(path)
		if err == nil || os.IsNotExist(err) {
			return nil
		}
		lastErr = err
		if delay > 0 {
			time.Sleep(delay)
		}
	}
	return lastErr
}

// CopyShimAtomic copies srcExe into dstExe via temp file + atomic replace.
func CopyShimAtomic(srcExe, dstExe string) error {
	if err := os.MkdirAll(filepath.Dir(dstExe), 0o755); err != nil {
		return fmt.Errorf("tạo thư mục service shim: %w", err)
	}
	src, err := os.Open(srcExe)
	if err != nil {
		return fmt.Errorf("mở tệp nguồn launcher: %w", err)
	}
	defer src.Close()

	tmpPath := dstExe + ".tmp"
	dst, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return fmt.Errorf("tạo tệp tạm service shim: %w", err)
	}
	if _, err := io.Copy(dst, src); err != nil {
		_ = dst.Close()
		_ = os.Remove(tmpPath)
		return fmt.Errorf("sao chép service shim: %w", err)
	}
	if err := dst.Sync(); err != nil {
		_ = dst.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := dst.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, dstExe); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("hoán đổi service shim: %w", err)
	}
	return nil
}

// FilesSHA256Match compares the SHA256 digest of two files.
func FilesSHA256Match(pathA, pathB string) (bool, error) {
	ha, err := fileSHA256(pathA)
	if err != nil {
		return false, err
	}
	hb, err := fileSHA256(pathB)
	if err != nil {
		return false, err
	}
	return ha == hb, nil
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
```

Create `apps/launcher/internal/winservice/ctl_windows.go`:

```go
//go:build windows

package winservice

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
	"golang.org/x/sys/windows"
)

var (
	modShell32          = windows.NewLazySystemDLL("shell32.dll")
	procShellExecuteExW = modShell32.NewProc("ShellExecuteExW")
)

const (
	seeMaskNoCloseProcess = 0x00000040
	seeMaskNoAsync        = 0x00000100
)

type shellExecuteInfoW struct {
	cbSize         uint32
	fMask          uint32
	hwnd           uintptr
	lpVerb         *uint16
	lpFile         *uint16
	lpParameters   *uint16
	lpDirectory    *uint16
	nShow          int32
	hInstApp       uintptr
	lpIDList       uintptr
	lpClass        *uint16
	hkeyClass      uintptr
	dwHotKey       uint32
	hIconOrMonitor uintptr
	hProcess       windows.Handle
}

// RunElevatedCtl launches launcherExe elevated via ShellExecuteExW("runas"), waits
// synchronously for completion, and reads the structured CtlResult JSON.
func RunElevatedCtl(ctx context.Context, launcherExe string, req CtlRequest) (CtlResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	layout := workspace.NewLayout(req.DataDir)
	_ = os.MkdirAll(layout.TmpDir, 0o755)
	var rnd [8]byte
	_, _ = rand.Read(rnd[:])
	resultPath := filepath.Join(layout.TmpDir, "svc-ctl-"+hex.EncodeToString(rnd[:])+".json")
	defer os.Remove(resultPath)

	args := []string{
		"--service-ctl=" + string(req.Action),
		"--data-dir", layout.Root,
		"--source-exe", launcherExe,
		"--result-file", resultPath,
	}
	if strings.TrimSpace(req.PostgresService) != "" {
		args = append(args, "--pg-service", req.PostgresService)
	}
	if strings.TrimSpace(req.ServerService) != "" {
		args = append(args, "--server-service", req.ServerService)
	}
	paramLine := joinWindowsArgs(args)

	verbPtr, err := windows.UTF16PtrFromString("runas")
	if err != nil {
		return CtlResult{}, err
	}
	exePtr, err := windows.UTF16PtrFromString(launcherExe)
	if err != nil {
		return CtlResult{}, err
	}
	paramsPtr, err := windows.UTF16PtrFromString(paramLine)
	if err != nil {
		return CtlResult{}, err
	}

	sei := shellExecuteInfoW{
		cbSize:       uint32(unsafe.Sizeof(shellExecuteInfoW{})),
		fMask:        seeMaskNoCloseProcess | seeMaskNoAsync,
		lpVerb:       verbPtr,
		lpFile:       exePtr,
		lpParameters: paramsPtr,
		nShow:        windows.SW_HIDE,
	}
	r1, _, callErr := procShellExecuteExW.Call(uintptr(unsafe.Pointer(&sei)))
	if r1 == 0 {
		if errors.Is(callErr, syscall.Errno(windows.ERROR_CANCELLED)) {
			return CtlResult{}, ErrElevationCancelled
		}
		return CtlResult{}, fmt.Errorf("không thể nâng quyền quản trị (UAC): %w", callErr)
	}
	if sei.hProcess != 0 {
		defer windows.CloseHandle(sei.hProcess)
		done := make(chan error, 1)
		go func() {
			_, werr := windows.WaitForSingleObject(sei.hProcess, windows.INFINITE)
			done <- werr
		}()
		select {
		case werr := <-done:
			if werr != nil {
				return CtlResult{}, fmt.Errorf("chờ tiến trình quản trị: %w", werr)
			}
		case <-ctx.Done():
			return CtlResult{}, ctx.Err()
		}
	}

	raw, err := os.ReadFile(resultPath)
	if err != nil {
		return CtlResult{}, fmt.Errorf("%w: không đọc được kết quả cài đặt (%v)", ErrHelperFailed, err)
	}
	var res CtlResult
	if err := json.Unmarshal(raw, &res); err != nil {
		return CtlResult{}, fmt.Errorf("%w: phản hồi không hợp lệ (%v)", ErrHelperFailed, err)
	}
	if !res.OK {
		return res, fmt.Errorf("%w: %s", ErrHelperFailed, res.Error)
	}
	return res, nil
}

func joinWindowsArgs(args []string) string {
	escaped := make([]string, len(args))
	for i, a := range args {
		escaped[i] = windows.EscapeArg(a)
	}
	return strings.Join(escaped, " ")
}
```

Create `apps/launcher/internal/winservice/ctl_other.go`:

```go
//go:build !windows

package winservice

import "context"

func RunElevatedCtl(context.Context, string, CtlRequest) (CtlResult, error) {
	return CtlResult{}, ErrUnsupportedPlatform
}
```

- [ ] **Step 4: Run tests to verify pass**

Run (from `apps/launcher`):
`go test ./internal/winservice -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add apps/launcher/internal/winservice/ctl.go apps/launcher/internal/winservice/ctl_windows.go apps/launcher/internal/winservice/ctl_other.go apps/launcher/internal/winservice/ctl_test.go
git commit -m "feat(launcher): add --service-ctl elevated helper and install/uninstall/sync-shim orchestration"
```

---

### Task 4: `internal/winservice` Service Host Runtime (`--service-host`)

**Files:**
- Create: `apps/launcher/internal/winservice/host.go`
- Create: `apps/launcher/internal/winservice/host_windows.go`
- Create: `apps/launcher/internal/winservice/host_other.go`
- Test: `apps/launcher/internal/winservice/host_test.go`

**Interfaces:**
- Consumes: `workspace.Layout`, `config.Load`, `config.RedactSecrets`, `RolePostgres`, `RoleServer`, `golang.org/x/sys/windows/svc`.
- Produces:
  - `HostCommand` (`HostCmdInterrogate`, `HostCmdStop`, `HostCmdShutdown`)
  - `HostStatus` (`State ServiceState, CheckPoint uint32, WaitHint time.Duration`)
  - `ManagedProcess` interface (`Start(ctx context.Context) (exitCh <-chan error, err error)`, `Stop(ctx context.Context) error`)
  - `RunHostStateMachine(proc ManagedProcess, cmds <-chan HostCommand, statusCh chan<- HostStatus, heartbeat time.Duration) (svcSpecificEC bool, exitCode uint32)`
  - `RunHostCLI(args []string) (handled bool, exitCode int)`

- [ ] **Step 1: Write failing tests in `host_test.go`**

Create `apps/launcher/internal/winservice/host_test.go`:

```go
package winservice

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeManagedProc struct {
	startErr  error
	stopDelay time.Duration
	exitCh    chan error
	stopped   bool
}

func (f *fakeManagedProc) Start(context.Context) (<-chan error, error) {
	if f.startErr != nil {
		return nil, f.startErr
	}
	return f.exitCh, nil
}

func (f *fakeManagedProc) Stop(context.Context) error {
	if f.stopDelay > 0 {
		time.Sleep(f.stopDelay)
	}
	f.stopped = true
	return nil
}

func TestRunHostStateMachine_NormalStopAndHeartbeat(t *testing.T) {
	proc := &fakeManagedProc{
		exitCh:    make(chan error, 1),
		stopDelay: 45 * time.Millisecond,
	}
	cmds := make(chan HostCommand, 1)
	statuses := make(chan HostStatus, 32)

	done := make(chan struct{})
	var specEC bool
	var code uint32
	go func() {
		specEC, code = RunHostStateMachine(proc, cmds, statuses, 15*time.Millisecond)
		close(done)
	}()

	// Wait for Running status.
	gotRunning := false
	for !gotRunning {
		st := <-statuses
		if st.State == StateRunning {
			gotRunning = true
		}
	}

	cmds <- HostCmdShutdown
	<-done

	if specEC || code != 0 {
		t.Fatalf("expected clean exit (false, 0), got (%v, %d)", specEC, code)
	}
	if !proc.stopped {
		t.Fatal("expected proc.Stop called")
	}

	stopPendingCount := 0
	for len(statuses) > 0 {
		if (<-statuses).State == StateStopPending {
			stopPendingCount++
		}
	}
	if stopPendingCount < 2 {
		t.Fatalf("expected StopPending heartbeats during slow stop, got %d", stopPendingCount)
	}
}

func TestRunHostStateMachine_UnexpectedChildExitSignalsSCMRecovery(t *testing.T) {
	proc := &fakeManagedProc{exitCh: make(chan error, 1)}
	cmds := make(chan HostCommand, 1)
	statuses := make(chan HostStatus, 16)

	done := make(chan struct{})
	var specEC bool
	var code uint32
	go func() {
		specEC, code = RunHostStateMachine(proc, cmds, statuses, 20*time.Millisecond)
		close(done)
	}()

	for (<-statuses).State != StateRunning {
	}
	proc.exitCh <- errors.New("boom")
	<-done

	if !specEC || code != 1 {
		t.Fatalf("expected abnormal SCM exit (true, 1), got (%v, %d)", specEC, code)
	}
}
```

- [ ] **Step 2: Run tests to verify failure**

Run (from `apps/launcher`):
`go test ./internal/winservice -run TestRunHostStateMachine -v`
Expected: FAIL (`RunHostStateMachine`, `HostCommand`, etc. undefined).

- [ ] **Step 3: Implement `host.go`, `host_windows.go`, `host_other.go`**

Create `apps/launcher/internal/winservice/host.go`:

```go
package winservice

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

type HostCommand int

const (
	HostCmdInterrogate HostCommand = iota
	HostCmdStop
	HostCmdShutdown
)

type HostStatus struct {
	State      ServiceState
	CheckPoint uint32
	WaitHint   time.Duration
}

type ManagedProcess interface {
	Start(ctx context.Context) (exitCh <-chan error, err error)
	Stop(ctx context.Context) error
}

// RunHostStateMachine drives a ManagedProcess through StartPending -> Running ->
// StopPending -> Stopped while emitting periodic checkpoint heartbeats so Windows SCM
// never times out during PostgreSQL WAL flush or startup.
func RunHostStateMachine(proc ManagedProcess, cmds <-chan HostCommand, statusCh chan<- HostStatus, heartbeat time.Duration) (svcSpecificEC bool, exitCode uint32) {
	if heartbeat <= 0 {
		heartbeat = 2 * time.Second
	}
	var cp uint32 = 1
	emit := func(st ServiceState, waitHint time.Duration) {
		statusCh <- HostStatus{State: st, CheckPoint: cp, WaitHint: waitHint}
		cp++
	}

	emit(StateStartPending, 35*time.Second)

	startDone := make(chan struct{})
	var exitCh <-chan error
	var startErr error
	go func() {
		defer close(startDone)
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		exitCh, startErr = proc.Start(ctx)
	}()

	startTick := time.NewTicker(heartbeat)
	for {
		select {
		case <-startDone:
			startTick.Stop()
			goto started
		case <-startTick.C:
			emit(StateStartPending, 35*time.Second)
		}
	}

started:
	if startErr != nil {
		emit(StateStopped, 0)
		return true, 1
	}

	emit(StateRunning, 0)

	for {
		select {
		case <-exitCh:
			// Child exited unexpectedly: return non-zero so Windows SCM triggers Recovery Actions.
			emit(StateStopped, 0)
			return true, 1
		case cmd, ok := <-cmds:
			if !ok {
				emit(StateStopped, 0)
				return false, 0
			}
			switch cmd {
			case HostCmdInterrogate:
				emit(StateRunning, 0)
			case HostCmdStop, HostCmdShutdown:
				emit(StateStopPending, 30*time.Second)
				stopDone := make(chan struct{})
				go func() {
					defer close(stopDone)
					ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
					defer cancel()
					_ = proc.Stop(ctx)
				}()
				stopTick := time.NewTicker(heartbeat)
				for {
					select {
					case <-stopDone:
						stopTick.Stop()
						emit(StateStopped, 0)
						return false, 0
					case <-stopTick.C:
						emit(StateStopPending, 30*time.Second)
					}
				}
			}
		}
	}
}

// RunHostCLI checks argv for --service-host. Returns handled=true when running under SCM.
func RunHostCLI(args []string) (handled bool, exitCode int) {
	hasHost := false
	for _, a := range args {
		if a == "--service-host" || strings.HasPrefix(a, "--service-host=") {
			hasHost = true
			break
		}
	}
	if !hasHost {
		return false, 0
	}

	fs := flag.NewFlagSet("service-host", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var (
		isHost  bool
		role    string
		dataDir string
	)
	fs.BoolVar(&isHost, "service-host", false, "run as Windows Service host")
	fs.StringVar(&role, "role", "", "postgres|server")
	fs.StringVar(&dataDir, "data-dir", "", "workspace root")
	if err := fs.Parse(args); err != nil || !isHost {
		return true, 2
	}
	if err := runPlatformServiceHost(role, dataDir); err != nil {
		return true, 1
	}
	return true, 0
}

// rotatingFileWriter is a lightweight self-contained rotating file writer so
// internal/winservice stays free of any internal/supervisor import.
type rotatingFileWriter struct {
	mu       sync.Mutex
	path     string
	maxBytes int64
	maxFiles int
	file     *os.File
	size     int64
}

func newRotatingFileWriter(path string, maxBytes int64, maxFiles int) (*rotatingFileWriter, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	w := &rotatingFileWriter{path: path, maxBytes: maxBytes, maxFiles: maxFiles}
	if err := w.open(); err != nil {
		return nil, err
	}
	return w, nil
}

func (w *rotatingFileWriter) open() error {
	f, err := os.OpenFile(w.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	info, _ := f.Stat()
	var sz int64
	if info != nil {
		sz = info.Size()
	}
	w.file = f
	w.size = sz
	return nil
}

func (w *rotatingFileWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file == nil {
		if err := w.open(); err != nil {
			return 0, err
		}
	}
	if w.maxBytes > 0 && w.size+int64(len(p)) > w.maxBytes {
		_ = w.file.Close()
		w.file = nil
		rotateLogFile(w.path, w.maxFiles)
		if err := w.open(); err != nil {
			return 0, err
		}
	}
	n, err := w.file.Write(p)
	w.size += int64(n)
	return n, err
}

func (w *rotatingFileWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file == nil {
		return nil
	}
	err := w.file.Close()
	w.file = nil
	return err
}

func rotateLogFile(path string, maxFiles int) {
	for i := maxFiles; i >= 1; i-- {
		dst := fmt.Sprintf("%s.%d", path, i)
		src := path
		if i > 1 {
			src = fmt.Sprintf("%s.%d", path, i-1)
		}
		if _, err := os.Stat(src); err == nil {
			_ = os.Remove(dst)
			_ = os.Rename(src, dst)
		}
	}
}

func rotateIfLarger(path string, maxBytes int64, maxFiles int) {
	if info, err := os.Stat(path); err == nil && info.Size() > maxBytes {
		rotateLogFile(path, maxFiles)
	}
}

func readPostmasterPID(pgDataDir string) int {
	raw, err := os.ReadFile(filepath.Join(pgDataDir, "postmaster.pid"))
	if err != nil {
		return 0
	}
	lines := strings.SplitN(string(raw), "\n", 2)
	if len(lines) == 0 {
		return 0
	}
	pid, err := strconv.Atoi(strings.TrimSpace(lines[0]))
	if err != nil || pid <= 0 {
		return 0
	}
	return pid
}

func probeServerHealth(ctx context.Context, port int) bool {
	cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(cctx, http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d/health", port), nil)
	if err != nil {
		return false
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	var payload struct {
		Status   string `json:"status"`
		Database string `json:"database"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&payload)
	return resp.StatusCode == http.StatusOK && payload.Status == "healthy" && payload.Database == "up"
}
```

Create `apps/launcher/internal/winservice/host_windows.go`:

```go
//go:build windows

package winservice

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/brand"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
)

type windowsServiceHandler struct {
	proc ManagedProcess
}

func (h *windowsServiceHandler) Execute(_ []string, r <-chan svc.ChangeRequest, changes chan<- svc.Status) (bool, uint32) {
	cmds := make(chan HostCommand, 4)
	statuses := make(chan HostStatus, 16)

	go func() {
		defer close(cmds)
		for req := range r {
			switch req.Cmd {
			case svc.Interrogate:
				cmds <- HostCmdInterrogate
			case svc.Stop:
				cmds <- HostCmdStop
				return
			case svc.Shutdown:
				cmds <- HostCmdShutdown
				return
			}
		}
	}()

	done := make(chan struct{})
	go func() {
		defer close(done)
		for st := range statuses {
			changes <- mapToSVCStatus(st)
		}
	}()

	specEC, code := RunHostStateMachine(h.proc, cmds, statuses, 2*time.Second)
	close(statuses)
	<-done
	return specEC, code
}

func mapToSVCStatus(st HostStatus) svc.Status {
	out := svc.Status{
		CheckPoint: st.CheckPoint,
		WaitHint:   uint32(st.WaitHint / time.Millisecond),
	}
	switch st.State {
	case StateStartPending:
		out.State = svc.StartPending
	case StateRunning:
		out.State = svc.Running
		out.Accepts = svc.AcceptStop | svc.AcceptShutdown
	case StateStopPending:
		out.State = svc.StopPending
	default:
		out.State = svc.Stopped
	}
	return out
}

func runPlatformServiceHost(role, dataDir string) error {
	layout := workspace.NewLayout(dataDir)
	cfg, err := config.Load(layout.ConfigFile)
	if err != nil {
		return err
	}
	names := ResolveNames(brand.Current().AppName, cfg.ServiceMode.PostgresServiceName, cfg.ServiceMode.ServerServiceName)

	var (
		svcName string
		proc    ManagedProcess
	)
	switch role {
	case RolePostgres:
		svcName = names.PostgresName
		proc = &pgManagedProcess{layout: layout}
	case RoleServer:
		svcName = names.ServerName
		proc = &serverManagedProcess{layout: layout}
	default:
		return fmt.Errorf("unknown service role: %q", role)
	}
	return svc.Run(svcName, &windowsServiceHandler{proc: proc})
}

type pgManagedProcess struct {
	layout workspace.Layout
}

func (p *pgManagedProcess) Start(ctx context.Context) (<-chan error, error) {
	cfg, err := config.Load(p.layout.ConfigFile)
	if err != nil {
		return nil, err
	}
	rotateIfLarger(p.layout.PostgresLog, 10*1024*1024, 5)

	pgCtl := filepath.Join(p.layout.PostgresBinDir, "pg_ctl.exe")
	opts := fmt.Sprintf("-p %d -h 127.0.0.1", cfg.Postgres.Port)
	cmd := exec.CommandContext(ctx, pgCtl,
		"-D", p.layout.PGDataDir,
		"-l", p.layout.PostgresLog,
		"-o", opts,
		"-w", "-t", "30",
		"start",
	)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	// Never use CombinedOutput(): postgres.exe background workers inherit pipe handles on Windows.
	if err := cmd.Run(); err != nil {
		return nil, err
	}

	if err := waitForPGReady(ctx, p.layout, cfg, 30*time.Second); err != nil {
		return nil, err
	}
	pid := readPostmasterPID(p.layout.PGDataDir)
	if pid <= 0 {
		return nil, fmt.Errorf("missing postmaster.pid after pg_ctl start")
	}
	procHandle, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return nil, fmt.Errorf("OpenProcess(postgres pid %d): %w", pid, err)
	}
	exitCh := make(chan error, 1)
	go func() {
		defer windows.CloseHandle(procHandle)
		_, werr := windows.WaitForSingleObject(procHandle, windows.INFINITE)
		exitCh <- werr
	}()
	return exitCh, nil
}

func (p *pgManagedProcess) Stop(ctx context.Context) error {
	pgCtl := filepath.Join(p.layout.PostgresBinDir, "pg_ctl.exe")
	cmd := exec.CommandContext(ctx, pgCtl, "-D", p.layout.PGDataDir, "-m", "fast", "-w", "-t", "25", "stop")
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	if err := cmd.Run(); err != nil {
		imm := exec.CommandContext(ctx, pgCtl, "-D", p.layout.PGDataDir, "-m", "immediate", "-w", "-t", "10", "stop")
		imm.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
		_ = imm.Run()
	}
	return nil
}

type serverManagedProcess struct {
	layout workspace.Layout

	mu     sync.Mutex
	cmd    *exec.Cmd
	done   chan struct{}
	job    windows.Handle
	logger *rotatingFileWriter
}

func (s *serverManagedProcess) Start(ctx context.Context) (<-chan error, error) {
	cfg, err := config.Load(s.layout.ConfigFile)
	if err != nil {
		return nil, err
	}
	if err := waitForPGReady(ctx, s.layout, cfg, 30*time.Second); err != nil {
		return nil, fmt.Errorf("postgres not ready before server start: %w", err)
	}
	logWriter, err := newRotatingFileWriter(s.layout.ServerLog, 10*1024*1024, 5)
	if err != nil {
		return nil, err
	}
	job, err := createKillOnCloseJob()
	if err != nil {
		_ = logWriter.Close()
		return nil, err
	}

	cmd := exec.Command(s.layout.ServerExe)
	cmd.Dir = s.layout.ServerDir
	cmd.Stdout = logWriter
	cmd.Stderr = logWriter
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	if err := cmd.Start(); err != nil {
		_ = windows.CloseHandle(job)
		_ = logWriter.Close()
		return nil, err
	}
	if err := assignPIDToJob(job, cmd.Process.Pid); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		_ = windows.CloseHandle(job)
		_ = logWriter.Close()
		return nil, err
	}

	done := make(chan struct{})
	exitCh := make(chan error, 1)
	s.mu.Lock()
	s.cmd = cmd
	s.done = done
	s.job = job
	s.logger = logWriter
	s.mu.Unlock()

	go func() {
		werr := cmd.Wait()
		close(done)
		exitCh <- werr
	}()

	deadline := time.Now().Add(30 * time.Second)
	for {
		if probeServerHealth(ctx, cfg.Server.Port) {
			return exitCh, nil
		}
		select {
		case werr := <-exitCh:
			s.cleanupHandles()
			return nil, fmt.Errorf("open-pos.exe exited before becoming healthy: %v", werr)
		case <-ctx.Done():
			_ = s.Stop(context.Background())
			return nil, ctx.Err()
		case <-time.After(350 * time.Millisecond):
			if time.Now().After(deadline) {
				_ = s.Stop(context.Background())
				return nil, fmt.Errorf("open-pos.exe health check timed out")
			}
		}
	}
}

func (s *serverManagedProcess) Stop(ctx context.Context) error {
	s.mu.Lock()
	cmd := s.cmd
	done := s.done
	s.mu.Unlock()

	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
		if done != nil {
			select {
			case <-done:
			case <-ctx.Done():
			case <-time.After(10 * time.Second):
			}
		}
	}
	s.cleanupHandles()
	return nil
}

func (s *serverManagedProcess) cleanupHandles() {
	s.mu.Lock()
	job := s.job
	logger := s.logger
	s.job = 0
	s.logger = nil
	s.cmd = nil
	s.mu.Unlock()

	if job != 0 {
		_ = windows.CloseHandle(job)
	}
	if logger != nil {
		_ = logger.Close()
	}
}

func waitForPGReady(ctx context.Context, layout workspace.Layout, cfg config.Config, timeout time.Duration) error {
	pgIsReady := filepath.Join(layout.PostgresBinDir, "pg_isready.exe")
	deadline := time.Now().Add(timeout)
	for {
		cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		cmd := exec.CommandContext(cctx, pgIsReady,
			"-h", "127.0.0.1",
			"-p", strconv.Itoa(cfg.Postgres.Port),
			"-U", cfg.Postgres.User,
			"-d", cfg.Postgres.Database,
		)
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
		err := cmd.Run()
		cancel()
		if err == nil {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("pg_isready timed out")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(400 * time.Millisecond):
		}
	}
}

func createKillOnCloseJob() (windows.Handle, error) {
	h, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, err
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
		return 0, err
	}
	return h, nil
}

func assignPIDToJob(job windows.Handle, pid int) error {
	proc, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(proc)
	return windows.AssignProcessToJobObject(job, proc)
}
```

Create `apps/launcher/internal/winservice/host_other.go`:

```go
//go:build !windows

package winservice

func runPlatformServiceHost(string, string) error { return ErrUnsupportedPlatform }
```

- [ ] **Step 4: Run tests to verify pass**

Run (from `apps/launcher`):
`go test ./internal/winservice -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add apps/launcher/internal/winservice/host.go apps/launcher/internal/winservice/host_windows.go apps/launcher/internal/winservice/host_other.go apps/launcher/internal/winservice/host_test.go
git commit -m "feat(launcher): add --service-host SCM runner for PostgreSQL and Open POS Server"
```

---

### Task 5: `internal/supervisor` `WindowsServiceManager` Implementing `ServiceManager`

**Files:**
- Create: `apps/launcher/internal/supervisor/winservice_manager.go`
- Test: `apps/launcher/internal/supervisor/winservice_manager_test.go`

**Interfaces:**
- Consumes: `supervisor.ServiceManager`, `supervisor.SystemSnapshot`, `supervisor.LogBuffer`, `supervisor.TailFile`, `supervisor.probeServerHealth`, `supervisor.readPostmasterPID`, `winservice.SCMClient`, `winservice.ServiceNames`, `winservice.OpenSCMReadControl`.
- Produces:
  - `NewWindowsServiceManager(layout workspace.Layout, cfg config.Config, names winservice.ServiceNames) (*WindowsServiceManager, error)`
  - `NewWindowsServiceManagerWithDeps(layout workspace.Layout, cfg config.Config, names winservice.ServiceNames, deps WinServiceManagerDeps) *WindowsServiceManager`
  - `WinServiceManagerDeps{SCM winservice.SCMClient, ProbePG func(ctx context.Context, cfg config.Config) (bool, int), ProbeServer func(ctx context.Context, cfg config.Config) (bool, string), PollInterval time.Duration, StatePollDelay time.Duration}`
  - Implements `supervisor.ServiceManager` (`StartAll`, `StopAll`, `Start`, `Stop`, `Restart`, `Snapshot`, `Subscribe`, `Logs`, `UpdateConfig`, `Close`).

- [ ] **Step 1: Write failing tests in `winservice_manager_test.go`**

Create `apps/launcher/internal/supervisor/winservice_manager_test.go`:

```go
package supervisor

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/winservice"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

type fakeManagerSCM struct {
	mu       sync.Mutex
	states   map[string]winservice.ServiceState
	starts   []string
	stops    []string
	closed   bool
}

func newFakeManagerSCM(pgState, srvState winservice.ServiceState) *fakeManagerSCM {
	return &fakeManagerSCM{
		states: map[string]winservice.ServiceState{
			"OpenPOS-PostgreSQL": pgState,
			"OpenPOS-Server":     srvState,
		},
	}
}

func (f *fakeManagerSCM) Query(_ context.Context, name string) (winservice.ServiceInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	st, ok := f.states[name]
	return winservice.ServiceInfo{Name: name, Exists: ok, State: st}, nil
}

func (f *fakeManagerSCM) Start(_ context.Context, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.starts = append(f.starts, name)
	f.states[name] = winservice.StateRunning
	return nil
}

func (f *fakeManagerSCM) Stop(_ context.Context, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stops = append(f.stops, name)
	f.states[name] = winservice.StateStopped
	return nil
}

func (f *fakeManagerSCM) CreateOrUpdate(context.Context, winservice.ServiceConfigSpec) error { return nil }
func (f *fakeManagerSCM) Delete(context.Context, string) error                                { return nil }
func (f *fakeManagerSCM) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = true
	return nil
}

func TestWindowsServiceManager_StartStopRestartAndCloseNeverStopsServices(t *testing.T) {
	layout := workspace.NewLayout(t.TempDir())
	if err := layout.EnsureDirs(); err != nil {
		t.Fatalf("EnsureDirs: %v", err)
	}
	cfg := config.Default()
	scm := newFakeManagerSCM(winservice.StateStopped, winservice.StateStopped)
	names := winservice.DefaultNames("Open POS")

	mgr := NewWindowsServiceManagerWithDeps(layout, cfg, names, WinServiceManagerDeps{
		SCM: scm,
		ProbePG: func(_ context.Context, _ config.Config) (bool, int) {
			scm.mu.Lock()
			defer scm.mu.Unlock()
			return scm.states[names.PostgresName] == winservice.StateRunning, 4242
		},
		ProbeServer: func(_ context.Context, _ config.Config) (bool, string) {
			scm.mu.Lock()
			defer scm.mu.Unlock()
			return scm.states[names.ServerName] == winservice.StateRunning, "v1.2.3"
		},
		PollInterval:   20 * time.Millisecond,
		StatePollDelay: 5 * time.Millisecond,
	})

	if err := mgr.StartAll(context.Background()); err != nil {
		t.Fatalf("StartAll: %v", err)
	}
	snap := mgr.Snapshot()
	if snap.Postgres.State != StateRunning || !snap.Postgres.Healthy || snap.Postgres.PID != 4242 {
		t.Fatalf("unexpected PG snapshot: %+v", snap.Postgres)
	}
	if snap.Server.State != StateRunning || !snap.Server.Healthy || snap.Server.Version != "v1.2.3" {
		t.Fatalf("unexpected Server snapshot: %+v", snap.Server)
	}

	if err := mgr.Stop(context.Background(), ServiceServer); err != nil {
		t.Fatalf("Stop(server): %v", err)
	}
	if mgr.Snapshot().Server.State != StateStopped {
		t.Fatalf("expected Server stopped, got %+v", mgr.Snapshot().Server)
	}
	if mgr.Snapshot().Postgres.State != StateRunning {
		t.Fatalf("expected PG still running when stopping only server")
	}

	if err := mgr.Restart(context.Background(), ServiceServer); err != nil {
		t.Fatalf("Restart(server): %v", err)
	}
	if mgr.Snapshot().Server.State != StateRunning {
		t.Fatalf("expected Server running after restart")
	}

	// Critical anti-goal: Close() must NEVER call Stop on SCM services.
	stopsBeforeClose := len(scm.stops)
	if err := mgr.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if len(scm.stops) != stopsBeforeClose {
		t.Fatalf("Close() called SCM Stop unexpectedly: stops=%v", scm.stops)
	}
	if !scm.closed {
		t.Fatal("expected SCM handle closed")
	}
}
```

- [ ] **Step 2: Run test to verify failure**

Run (from `apps/launcher`):
`go test ./internal/supervisor -run TestWindowsServiceManager -v`
Expected: FAIL (`NewWindowsServiceManagerWithDeps` undefined).

- [ ] **Step 3: Implement `winservice_manager.go`**

Create `apps/launcher/internal/supervisor/winservice_manager.go`:

```go
package supervisor

import (
	"context"
	"fmt"
	"net/http"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/winservice"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

type WinServiceManagerDeps struct {
	SCM            winservice.SCMClient
	ProbePG        func(ctx context.Context, cfg config.Config) (bool, int)
	ProbeServer    func(ctx context.Context, cfg config.Config) (bool, string)
	PollInterval   time.Duration
	StatePollDelay time.Duration
}

// WindowsServiceManager implements supervisor.ServiceManager against native Windows SCM
// services. Unlike ProcessSupervisor, Close() detaches without stopping services.
type WindowsServiceManager struct {
	layout workspace.Layout
	names  winservice.ServiceNames
	deps   WinServiceManagerDeps

	mu       sync.Mutex
	cfg      config.Config
	snap     SystemSnapshot
	subs     map[int]func(SystemSnapshot)
	nextSub  int
	closed   bool
	closeErr error

	pgLogs     *LogBuffer
	serverLogs *LogBuffer

	bgCtx    context.Context
	bgCancel context.CancelFunc
	opGate   chan struct{}
	emitWake chan struct{}
	closeOnce sync.Once
}

func NewWindowsServiceManager(layout workspace.Layout, cfg config.Config, names winservice.ServiceNames) (*WindowsServiceManager, error) {
	if err := layout.EnsureDirs(); err != nil {
		return nil, err
	}
	scm, err := winservice.OpenSCMReadControl()
	if err != nil {
		return nil, err
	}
	m := NewWindowsServiceManagerWithDeps(layout, cfg, names, WinServiceManagerDeps{SCM: scm})
	go TailFile(m.bgCtx, layout.PostgresLog, m.pgLogs)
	go TailFile(m.bgCtx, layout.ServerLog, m.serverLogs)
	return m, nil
}

func NewWindowsServiceManagerWithDeps(layout workspace.Layout, cfg config.Config, names winservice.ServiceNames, deps WinServiceManagerDeps) *WindowsServiceManager {
	if deps.PollInterval <= 0 {
		deps.PollInterval = 5 * time.Second
	}
	if deps.StatePollDelay <= 0 {
		deps.StatePollDelay = 250 * time.Millisecond
	}
	if deps.ProbePG == nil {
		deps.ProbePG = func(ctx context.Context, c config.Config) (bool, int) {
			return defaultProbePG(ctx, layout, c)
		}
	}
	if deps.ProbeServer == nil {
		deps.ProbeServer = func(ctx context.Context, c config.Config) (bool, string) {
			url := fmt.Sprintf("http://127.0.0.1:%d/health", c.Server.Port)
			return probeServerHealth(ctx, http.DefaultClient, url)
		}
	}

	bgCtx, bgCancel := context.WithCancel(context.Background())
	m := &WindowsServiceManager{
		layout: layout,
		names:  names,
		deps:   deps,
		cfg:    cfg,
		snap: SystemSnapshot{
			Postgres: ServiceStatus{ID: ServicePostgres, State: StateStopped, Port: cfg.Postgres.Port},
			Server:   ServiceStatus{ID: ServiceServer, State: StateStopped, Port: cfg.Server.Port},
		},
		subs:       make(map[int]func(SystemSnapshot)),
		pgLogs:     NewLogBuffer(1000, nil),
		serverLogs: NewLogBuffer(1000, nil),
		bgCtx:      bgCtx,
		bgCancel:   bgCancel,
		opGate:     make(chan struct{}, 1),
		emitWake:   make(chan struct{}, 1),
	}
	m.refreshOnce(context.Background())
	go m.healthLoop()
	go m.emitLoop()
	return m
}

func defaultProbePG(ctx context.Context, layout workspace.Layout, cfg config.Config) (bool, int) {
	pid := readPostmasterPID(layout.PGDataDir)
	cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	pgIsReady := filepath.Join(layout.PostgresBinDir, "pg_isready.exe")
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

func (m *WindowsServiceManager) acquireOp(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	select {
	case m.opGate <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (m *WindowsServiceManager) releaseOp() { <-m.opGate }

func (m *WindowsServiceManager) isClosed() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.closed
}

func (m *WindowsServiceManager) getConfig() config.Config {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.cfg
}

func (m *WindowsServiceManager) UpdateConfig(cfg config.Config) {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.cfg = cfg
	m.snap.Postgres.Port = cfg.Postgres.Port
	m.snap.Server.Port = cfg.Server.Port
	m.mu.Unlock()
	m.notify()
}

func (m *WindowsServiceManager) Snapshot() SystemSnapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.snap
}

func (m *WindowsServiceManager) Subscribe(fn func(SystemSnapshot)) func() {
	m.mu.Lock()
	id := m.nextSub
	m.nextSub++
	m.subs[id] = fn
	m.mu.Unlock()
	return func() {
		m.mu.Lock()
		delete(m.subs, id)
		m.mu.Unlock()
	}
}

func (m *WindowsServiceManager) Logs(id ServiceID) LogReader {
	if id == ServicePostgres {
		return m.pgLogs
	}
	return m.serverLogs
}

func (m *WindowsServiceManager) notify() {
	select {
	case m.emitWake <- struct{}{}:
	default:
	}
}

func (m *WindowsServiceManager) emitLoop() {
	for {
		select {
		case <-m.bgCtx.Done():
			return
		case <-m.emitWake:
			m.mu.Lock()
			snap := m.snap
			subs := make([]func(SystemSnapshot), 0, len(m.subs))
			for _, fn := range m.subs {
				subs = append(subs, fn)
			}
			m.mu.Unlock()
			for _, fn := range subs {
				fn(snap)
			}
		}
	}
}

func (m *WindowsServiceManager) healthLoop() {
	t := time.NewTicker(m.deps.PollInterval)
	defer t.Stop()
	for {
		select {
		case <-m.bgCtx.Done():
			return
		case <-t.C:
			m.refreshOnce(m.bgCtx)
		}
	}
}

func (m *WindowsServiceManager) refreshOnce(ctx context.Context) {
	if m.isClosed() || m.deps.SCM == nil {
		return
	}
	cfg := m.getConfig()
	now := time.Now()

	pgInfo, pgErr := m.deps.SCM.Query(ctx, m.names.PostgresName)
	srvInfo, srvErr := m.deps.SCM.Query(ctx, m.names.ServerName)

	pgState := mapSCMToSupervisorState(pgInfo.State)
	pgHealthy, pgPID := false, int(pgInfo.ProcessID)
	pgLastErr := ""
	if pgErr != nil {
		pgState = StateError
		pgLastErr = pgErr.Error()
	} else if !pgInfo.Exists {
		pgState = StateStopped
	} else if pgState == StateRunning {
		ok, pid := m.deps.ProbePG(ctx, cfg)
		pgHealthy = ok
		if pid > 0 {
			pgPID = pid
		}
	}

	srvState := mapSCMToSupervisorState(srvInfo.State)
	srvHealthy, srvVersion := false, ""
	srvLastErr := ""
	if srvErr != nil {
		srvState = StateError
		srvLastErr = srvErr.Error()
	} else if !srvInfo.Exists {
		srvState = StateStopped
	} else if srvState == StateRunning {
		ok, ver := m.deps.ProbeServer(ctx, cfg)
		srvHealthy = ok
		srvVersion = ver
	}

	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.snap.Postgres.State = pgState
	m.snap.Postgres.Port = cfg.Postgres.Port
	m.snap.Postgres.Healthy = pgHealthy
	m.snap.Postgres.PID = pgPID
	m.snap.Postgres.LastCheckedAt = now
	m.snap.Postgres.LastError = pgLastErr
	if pgState == StateRunning && m.snap.Postgres.StartedAt.IsZero() {
		m.snap.Postgres.StartedAt = now
	} else if pgState != StateRunning {
		m.snap.Postgres.StartedAt = time.Time{}
	}

	m.snap.Server.State = srvState
	m.snap.Server.Port = cfg.Server.Port
	m.snap.Server.Healthy = srvHealthy
	m.snap.Server.Version = srvVersion
	m.snap.Server.PID = int(srvInfo.ProcessID)
	m.snap.Server.LastCheckedAt = now
	m.snap.Server.LastError = srvLastErr
	if srvState == StateRunning && m.snap.Server.StartedAt.IsZero() {
		m.snap.Server.StartedAt = now
	} else if srvState != StateRunning {
		m.snap.Server.StartedAt = time.Time{}
	}
	m.mu.Unlock()
	m.notify()
}

func (m *WindowsServiceManager) StartAll(ctx context.Context) error {
	if err := m.acquireOp(ctx); err != nil {
		return err
	}
	defer m.releaseOp()
	if err := m.startLocked(ctx, ServicePostgres); err != nil {
		return err
	}
	return m.startLocked(ctx, ServiceServer)
}

func (m *WindowsServiceManager) StopAll(ctx context.Context) error {
	if err := m.acquireOp(ctx); err != nil {
		return err
	}
	defer m.releaseOp()
	if err := m.stopLocked(ctx, ServiceServer); err != nil {
		return err
	}
	return m.stopLocked(ctx, ServicePostgres)
}

func (m *WindowsServiceManager) Start(ctx context.Context, id ServiceID) error {
	if err := m.acquireOp(ctx); err != nil {
		return err
	}
	defer m.releaseOp()
	return m.startLocked(ctx, id)
}

func (m *WindowsServiceManager) Stop(ctx context.Context, id ServiceID) error {
	if err := m.acquireOp(ctx); err != nil {
		return err
	}
	defer m.releaseOp()
	return m.stopLocked(ctx, id)
}

func (m *WindowsServiceManager) Restart(ctx context.Context, id ServiceID) error {
	if err := m.acquireOp(ctx); err != nil {
		return err
	}
	defer m.releaseOp()
	if err := m.stopLocked(ctx, id); err != nil {
		return err
	}
	return m.startLocked(ctx, id)
}

func (m *WindowsServiceManager) startLocked(ctx context.Context, id ServiceID) error {
	if m.isClosed() {
		return ErrClosed
	}
	if id == ServiceServer {
		if err := m.startLocked(ctx, ServicePostgres); err != nil {
			return err
		}
	}
	name := m.serviceName(id)
	m.setState(id, StateStarting, "")

	info, err := m.deps.SCM.Query(ctx, name)
	if err != nil {
		m.setState(id, StateError, err.Error())
		return err
	}
	if !info.Exists {
		m.setState(id, StateError, winservice.ErrServiceNotInstalled.Error())
		return winservice.ErrServiceNotInstalled
	}
	if info.State != winservice.StateRunning && info.State != winservice.StateStartPending {
		if err := m.deps.SCM.Start(ctx, name); err != nil {
			m.setState(id, StateError, err.Error())
			return err
		}
	}

	deadline := time.Now().Add(30 * time.Second)
	for {
		cur, qerr := m.deps.SCM.Query(ctx, name)
		if qerr != nil {
			m.setState(id, StateError, qerr.Error())
			return qerr
		}
		if cur.State == winservice.StateRunning {
			cfg := m.getConfig()
			if id == ServicePostgres {
				if ok, _ := m.deps.ProbePG(ctx, cfg); ok {
					m.refreshOnce(ctx)
					return nil
				}
			} else {
				if ok, _ := m.deps.ProbeServer(ctx, cfg); ok {
					m.refreshOnce(ctx)
					return nil
				}
			}
		}
		if time.Now().After(deadline) {
			err := fmt.Errorf("quá thời gian chờ dịch vụ %s sẵn sàng", name)
			m.setState(id, StateError, err.Error())
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(m.deps.StatePollDelay):
		}
	}
}

func (m *WindowsServiceManager) stopLocked(ctx context.Context, id ServiceID) error {
	if m.isClosed() {
		return ErrClosed
	}
	if id == ServicePostgres {
		// Server depends on PostgreSQL in SCM: stop Server first if active.
		srvInfo, err := m.deps.SCM.Query(ctx, m.names.ServerName)
		if err == nil && srvInfo.Exists && srvInfo.State != winservice.StateStopped {
			if err := m.stopLocked(ctx, ServiceServer); err != nil {
				return err
			}
		}
	}
	name := m.serviceName(id)
	m.setState(id, StateStopping, "")

	info, err := m.deps.SCM.Query(ctx, name)
	if err != nil {
		m.setState(id, StateError, err.Error())
		return err
	}
	if !info.Exists || info.State == winservice.StateStopped {
		m.refreshOnce(ctx)
		return nil
	}
	if err := m.deps.SCM.Stop(ctx, name); err != nil {
		m.setState(id, StateError, err.Error())
		return err
	}

	timeout := 20 * time.Second
	if id == ServicePostgres {
		timeout = 35 * time.Second
	}
	deadline := time.Now().Add(timeout)
	for {
		cur, qerr := m.deps.SCM.Query(ctx, name)
		if qerr != nil {
			m.setState(id, StateError, qerr.Error())
			return qerr
		}
		if !cur.Exists || cur.State == winservice.StateStopped {
			m.refreshOnce(ctx)
			return nil
		}
		if time.Now().After(deadline) {
			err := fmt.Errorf("quá thời gian chờ dừng dịch vụ %s", name)
			m.setState(id, StateError, err.Error())
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(m.deps.StatePollDelay):
		}
	}
}

func (m *WindowsServiceManager) Close() error {
	m.closeOnce.Do(func() {
		m.mu.Lock()
		m.closed = true
		m.mu.Unlock()
		m.bgCancel()
		if m.deps.SCM != nil {
			m.closeErr = m.deps.SCM.Close()
		}
	})
	return m.closeErr
}

func (m *WindowsServiceManager) serviceName(id ServiceID) string {
	if id == ServicePostgres {
		return m.names.PostgresName
	}
	return m.names.ServerName
}

func (m *WindowsServiceManager) setState(id ServiceID, st ServiceState, lastErr string) {
	m.mu.Lock()
	if id == ServicePostgres {
		m.snap.Postgres.State = st
		m.snap.Postgres.LastError = lastErr
	} else {
		m.snap.Server.State = st
		m.snap.Server.LastError = lastErr
	}
	m.mu.Unlock()
	m.notify()
}

func mapSCMToSupervisorState(st winservice.ServiceState) ServiceState {
	switch st {
	case winservice.StateRunning:
		return StateRunning
	case winservice.StateStartPending:
		return StateStarting
	case winservice.StateStopPending:
		return StateStopping
	case winservice.StateStopped:
		return StateStopped
	default:
		return StateStopped
	}
}
```

- [ ] **Step 4: Run tests to verify pass**

Run (from `apps/launcher`):
`go test ./internal/supervisor -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add apps/launcher/internal/supervisor/winservice_manager.go apps/launcher/internal/supervisor/winservice_manager_test.go
git commit -m "feat(launcher): implement supervisor.WindowsServiceManager behind ServiceManager interface"
```

---

### Task 6: `internal/app` Service Mode Orchestration, Drift Detection, Shutdown & Uninstall Hook

**Files:**
- Create: `apps/launcher/internal/app/servicemode.go`
- Modify: `apps/launcher/internal/app/coordinator.go`
- Modify: `apps/launcher/internal/app/uninstall.go`
- Test: `apps/launcher/internal/app/servicemode_test.go`

**Interfaces:**
- Consumes: `winservice.SCMClient`, `winservice.OpenSCMReadControl`, `winservice.RunElevatedCtl`, `winservice.ResolveNames`, `winservice.MatchesWorkspaceBinaryPath`, `winservice.FilesSHA256Match`, `winservice.IsSupported`, `supervisor.NewWindowsServiceManager`, `uninstall.IsDevExecutable`, `updater.IsReleaseVersion`.
- Produces:
  - `app.ServiceModeStatus{Supported, Enabled, Active, Drifted bool, DriftReason string, ShimOutdated, Switching bool, PostgresServiceName, ServerServiceName, LastError string}`
  - `(c *Coordinator) ServiceModeStatus() ServiceModeStatus`
  - `(c *Coordinator) ServiceModeActive() bool`
  - `(c *Coordinator) EnableServiceMode(ctx context.Context) error`
  - `(c *Coordinator) DisableServiceMode(ctx context.Context) error`
  - `(c *Coordinator) SyncServiceShim(ctx context.Context) error`

- [ ] **Step 1: Write failing tests in `servicemode_test.go`**

Create `apps/launcher/internal/app/servicemode_test.go`:

```go
package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/uninstall"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/winservice"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

type svcModeFakeMgr struct {
	snap       supervisor.SystemSnapshot
	startCalls int
	stopCalls  int
	closed     bool
	isWinSvc   bool
}

func (f *svcModeFakeMgr) StartAll(context.Context) error {
	f.startCalls++
	f.snap.Postgres.State = supervisor.StateRunning
	f.snap.Postgres.Healthy = true
	f.snap.Server.State = supervisor.StateRunning
	f.snap.Server.Healthy = true
	return nil
}
func (f *svcModeFakeMgr) StopAll(context.Context) error {
	f.stopCalls++
	f.snap.Postgres.State = supervisor.StateStopped
	f.snap.Server.State = supervisor.StateStopped
	return nil
}
func (f *svcModeFakeMgr) Start(_ context.Context, id supervisor.ServiceID) error {
	if id == supervisor.ServicePostgres {
		f.snap.Postgres.State = supervisor.StateRunning
		f.snap.Postgres.Healthy = true
	} else {
		f.snap.Server.State = supervisor.StateRunning
		f.snap.Server.Healthy = true
	}
	return nil
}
func (f *svcModeFakeMgr) Stop(_ context.Context, id supervisor.ServiceID) error {
	if id == supervisor.ServicePostgres {
		f.snap.Postgres.State = supervisor.StateStopped
	} else {
		f.snap.Server.State = supervisor.StateStopped
	}
	return nil
}
func (f *svcModeFakeMgr) Restart(ctx context.Context, id supervisor.ServiceID) error {
	_ = f.Stop(ctx, id)
	return f.Start(ctx, id)
}
func (f *svcModeFakeMgr) Snapshot() supervisor.SystemSnapshot              { return f.snap }
func (f *svcModeFakeMgr) Subscribe(func(supervisor.SystemSnapshot)) func() { return func() {} }
func (f *svcModeFakeMgr) Logs(supervisor.ServiceID) supervisor.LogReader   { return supervisor.NewLogBuffer(10, nil) }
func (f *svcModeFakeMgr) UpdateConfig(config.Config)                       {}
func (f *svcModeFakeMgr) Close() error                                     { f.closed = true; return nil }

type appFakeSCM struct {
	infos map[string]winservice.ServiceInfo
}

func (a *appFakeSCM) Query(_ context.Context, name string) (winservice.ServiceInfo, error) {
	if info, ok := a.infos[name]; ok {
		return info, nil
	}
	return winservice.ServiceInfo{Name: name, Exists: false, State: winservice.StateStopped}, nil
}
func (a *appFakeSCM) Start(context.Context, string) error                          { return nil }
func (a *appFakeSCM) Stop(context.Context, string) error                           { return nil }
func (a *appFakeSCM) CreateOrUpdate(context.Context, winservice.ServiceConfigSpec) error { return nil }
func (a *appFakeSCM) Delete(context.Context, string) error                         { return nil }
func (a *appFakeSCM) Close() error                                                 { return nil }

func seedServiceModeWorkspace(t *testing.T, svcEnabled bool) (workspace.Layout, string) {
	t.Helper()
	root := t.TempDir()
	l := workspace.NewLayout(root)
	if err := l.EnsureDirs(); err != nil {
		t.Fatalf("EnsureDirs: %v", err)
	}
	_ = os.MkdirAll(l.PostgresBinDir, 0o755)
	_ = os.MkdirAll(l.PGDataDir, 0o755)
	_ = os.MkdirAll(l.ServiceDir, 0o755)
	for _, f := range []string{
		filepath.Join(l.PostgresBinDir, "pg_ctl.exe"),
		l.ServerExe,
		filepath.Join(l.PGDataDir, "PG_VERSION"),
		l.ServiceExe,
	} {
		_ = os.WriteFile(f, []byte("stub"), 0o644)
	}
	cfg := config.Default()
	cfg.ServiceMode.Enabled = svcEnabled
	if svcEnabled {
		cfg.ServiceMode.PostgresServiceName = "OpenPOS-PostgreSQL"
		cfg.ServiceMode.ServerServiceName = "OpenPOS-Server"
	}
	if err := config.Save(l.ConfigFile, cfg); err != nil {
		t.Fatalf("config.Save: %v", err)
	}
	exe := filepath.Join(t.TempDir(), "open-pos-launcher.exe")
	_ = os.WriteFile(exe, []byte("stub"), 0o755)
	return l, exe
}

func TestCoordinator_EnableServiceMode_SuccessAndUACCancelRollback(t *testing.T) {
	l, exe := seedServiceModeWorkspace(t, false)
	procMgr := &svcModeFakeMgr{snap: supervisor.SystemSnapshot{
		Postgres: supervisor.ServiceStatus{State: supervisor.StateRunning, Healthy: true},
		Server:   supervisor.ServiceStatus{State: supervisor.StateRunning, Healthy: true},
	}}
	winMgr := &svcModeFakeMgr{isWinSvc: true}

	c := NewCoordinator(HostHooks{ExeDir: filepath.Dir(exe), LauncherVersion: "v1.0.0"})
	c.newServiceManager = func(workspace.Layout, config.Config, func(string)) (supervisor.ServiceManager, error) {
		return procMgr, nil
	}
	c.svcMode.supported = func() bool { return true }
	c.svcMode.exePath = func() (string, error) { return exe, nil }
	c.svcMode.isDevExe = func(string) bool { return false }
	c.svcMode.newWinManager = func(workspace.Layout, config.Config, winservice.ServiceNames) (supervisor.ServiceManager, error) {
		return winMgr, nil
	}

	if err := c.OpenExistingWorkspace(context.Background(), l.Root); err != nil {
		t.Fatalf("OpenExistingWorkspace: %v", err)
	}

	// 1. Cancel UAC -> rolls back to ProcessSupervisor and restarts services.
	c.svcMode.runCtl = func(context.Context, string, winservice.CtlRequest) (winservice.CtlResult, error) {
		return winservice.CtlResult{}, winservice.ErrElevationCancelled
	}
	err := c.EnableServiceMode(context.Background())
	if !errors.Is(err, winservice.ErrElevationCancelled) {
		t.Fatalf("expected ErrElevationCancelled, got %v", err)
	}
	if c.ServiceModeActive() || c.Config().ServiceMode.Enabled {
		t.Fatalf("expected service mode still disabled after UAC cancel")
	}
	if procMgr.startCalls == 0 {
		t.Fatalf("expected ProcessSupervisor restarted after UAC cancel rollback")
	}

	// 2. Approve UAC -> persists enabled, attaches WindowsServiceManager, starts services.
	c.svcMode.runCtl = func(context.Context, string, winservice.CtlRequest) (winservice.CtlResult, error) {
		return winservice.CtlResult{OK: true, PostgresService: "OpenPOS-PostgreSQL", ServerService: "OpenPOS-Server"}, nil
	}
	c.svcMode.openSCM = func() (winservice.SCMClient, error) {
		return &appFakeSCM{infos: map[string]winservice.ServiceInfo{
			"OpenPOS-PostgreSQL": {Name: "OpenPOS-PostgreSQL", Exists: true, State: winservice.StateRunning, BinaryPathName: winservice.BuildServiceBinaryPath(l.ServiceExe, winservice.RolePostgres, l.Root)},
			"OpenPOS-Server":     {Name: "OpenPOS-Server", Exists: true, State: winservice.StateRunning, BinaryPathName: winservice.BuildServiceBinaryPath(l.ServiceExe, winservice.RoleServer, l.Root)},
		}}, nil
	}
	if err := c.EnableServiceMode(context.Background()); err != nil {
		t.Fatalf("EnableServiceMode: %v", err)
	}
	if !c.ServiceModeActive() || !c.Config().ServiceMode.Enabled {
		t.Fatalf("expected service mode active: %+v", c.ServiceModeStatus())
	}
	if winMgr.startCalls != 1 {
		t.Fatalf("expected WindowsServiceManager.StartAll called once, got %d", winMgr.startCalls)
	}

	// SwitchDataDir must be rejected while Service Mode is active.
	if err := c.SwitchDataDir(context.Background(), t.TempDir()); err == nil {
		t.Fatalf("expected SwitchDataDir blocked while Service Mode active")
	}

	// Shutdown in Service Mode must NOT call StopAll.
	stopsBefore := winMgr.stopCalls
	if err := c.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	if winMgr.stopCalls != stopsBefore {
		t.Fatalf("Shutdown in Service Mode must not call StopAll")
	}
}

func TestCoordinator_BootDriftFallsBackToProcessSupervisor(t *testing.T) {
	l, exe := seedServiceModeWorkspace(t, true)
	procMgr := &svcModeFakeMgr{}
	c := NewCoordinator(HostHooks{
		ExeDir: filepath.Dir(exe),
		GetPref: func(string) (string, bool) { return l.Root, true },
	})
	c.newServiceManager = func(workspace.Layout, config.Config, func(string)) (supervisor.ServiceManager, error) {
		return procMgr, nil
	}
	c.svcMode.supported = func() bool { return true }
	c.svcMode.openSCM = func() (winservice.SCMClient, error) {
		return &appFakeSCM{infos: map[string]winservice.ServiceInfo{}}, nil // services missing -> drift
	}

	if err := c.Boot(context.Background(), false); err != nil {
		t.Fatalf("Boot: %v", err)
	}
	st := c.ServiceModeStatus()
	if !st.Enabled || st.Active || !st.Drifted {
		t.Fatalf("expected drifted fallback status, got %+v", st)
	}
	// Disabling from drift with zero leftover services needs NO UAC.
	ctlCalled := false
	c.svcMode.runCtl = func(context.Context, string, winservice.CtlRequest) (winservice.CtlResult, error) {
		ctlCalled = true
		return winservice.CtlResult{OK: true}, nil
	}
	if err := c.DisableServiceMode(context.Background()); err != nil {
		t.Fatalf("DisableServiceMode from drift: %v", err)
	}
	if ctlCalled {
		t.Fatal("expected zero UAC when neither SCM service exists")
	}
	if c.Config().ServiceMode.Enabled || c.ServiceModeStatus().Drifted {
		t.Fatalf("expected clean disabled state after drift disable, got %+v", c.ServiceModeStatus())
	}
}

func TestCoordinator_UninstallAbortsIfServiceModeUACCancelled(t *testing.T) {
	l, exe := seedServiceModeWorkspace(t, true)
	winMgr := &svcModeFakeMgr{isWinSvc: true}
	c := NewCoordinator(HostHooks{ExeDir: filepath.Dir(exe)})
	c.svcMode.supported = func() bool { return true }
	c.svcMode.exePath = func() (string, error) { return exe, nil }
	c.svcMode.openSCM = func() (winservice.SCMClient, error) {
		return &appFakeSCM{infos: map[string]winservice.ServiceInfo{
			"OpenPOS-PostgreSQL": {Name: "OpenPOS-PostgreSQL", Exists: true, State: winservice.StateRunning, BinaryPathName: winservice.BuildServiceBinaryPath(l.ServiceExe, winservice.RolePostgres, l.Root)},
			"OpenPOS-Server":     {Name: "OpenPOS-Server", Exists: true, State: winservice.StateRunning, BinaryPathName: winservice.BuildServiceBinaryPath(l.ServiceExe, winservice.RoleServer, l.Root)},
		}}, nil
	}
	c.svcMode.newWinManager = func(workspace.Layout, config.Config, winservice.ServiceNames) (supervisor.ServiceManager, error) {
		return winMgr, nil
	}
	if err := c.OpenExistingWorkspace(context.Background(), l.Root); err != nil {
		t.Fatalf("OpenExistingWorkspace: %v", err)
	}

	c.svcMode.runCtl = func(context.Context, string, winservice.CtlRequest) (winservice.CtlResult, error) {
		return winservice.CtlResult{}, winservice.ErrElevationCancelled
	}
	_, err := c.Uninstall(context.Background(), uninstall.Options{DeleteAllData: false})
	if !errors.Is(err, winservice.ErrElevationCancelled) {
		t.Fatalf("expected ErrElevationCancelled aborting uninstall, got %v", err)
	}
	if _, statErr := os.Stat(l.ConfigFile); statErr != nil {
		t.Fatalf("workspace must remain untouched when uninstall UAC is cancelled: %v", statErr)
	}
}
```

- [ ] **Step 2: Run tests to verify failure**

Run (from `apps/launcher`):
`go test ./internal/app -run "TestCoordinator_EnableServiceMode|TestCoordinator_BootDrift|TestCoordinator_UninstallAbortsIfServiceMode" -v`
Expected: FAIL (`c.svcMode`, `EnableServiceMode`, `ServiceModeStatus` undefined).

- [ ] **Step 3: Create `apps/launcher/internal/app/servicemode.go` and update `coordinator.go` & `uninstall.go`**

Create `apps/launcher/internal/app/servicemode.go`:

```go
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/brand"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/uninstall"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/updater"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/winservice"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

type ServiceModeStatus struct {
	Supported           bool
	Enabled             bool
	Active              bool
	Drifted             bool
	DriftReason         string
	ShimOutdated        bool
	Switching           bool
	PostgresServiceName string
	ServerServiceName   string
	LastError           string
}

type serviceModeController struct {
	c *Coordinator

	supported     func() bool
	openSCM       func() (winservice.SCMClient, error)
	runCtl        func(ctx context.Context, launcherExe string, req winservice.CtlRequest) (winservice.CtlResult, error)
	newWinManager func(layout workspace.Layout, cfg config.Config, names winservice.ServiceNames) (supervisor.ServiceManager, error)
	exePath       func() (string, error)
	isDevExe      func(string) bool

	mu     sync.Mutex
	status ServiceModeStatus
}

func newServiceModeController(c *Coordinator) *serviceModeController {
	return &serviceModeController{
		c:         c,
		supported: winservice.IsSupported,
		openSCM:   winservice.OpenSCMReadControl,
		runCtl:    winservice.RunElevatedCtl,
		newWinManager: func(layout workspace.Layout, cfg config.Config, names winservice.ServiceNames) (supervisor.ServiceManager, error) {
			return supervisor.NewWindowsServiceManager(layout, cfg, names)
		},
		exePath:  os.Executable,
		isDevExe: uninstall.IsDevExecutable,
		status: ServiceModeStatus{
			Supported: winservice.IsSupported(),
		},
	}
}

func (s *serviceModeController) snapshot() ServiceModeStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status
}

func (s *serviceModeController) setStatus(mut func(*ServiceModeStatus)) {
	s.mu.Lock()
	mut(&s.status)
	s.mu.Unlock()
	s.c.notifyChange()
}

type scmProbeResult struct {
	pgExists    bool
	srvExists   bool
	pgMatches   bool
	srvMatches  bool
	pgRunning   bool
	srvRunning  bool
	probeErr    error
}

func (s *serviceModeController) probeWorkspaceServices(ctx context.Context, layout workspace.Layout, cfg config.Config) (winservice.ServiceNames, scmProbeResult) {
	names := winservice.ResolveNames(brand.Current().AppName, cfg.ServiceMode.PostgresServiceName, cfg.ServiceMode.ServerServiceName)
	if !s.supported() {
		return names, scmProbeResult{probeErr: winservice.ErrUnsupportedPlatform}
	}
	scm, err := s.openSCM()
	if err != nil {
		return names, scmProbeResult{probeErr: err}
	}
	defer scm.Close()

	pgInfo, pgErr := scm.Query(ctx, names.PostgresName)
	srvInfo, srvErr := scm.Query(ctx, names.ServerName)
	if pgErr != nil {
		return names, scmProbeResult{probeErr: pgErr}
	}
	if srvErr != nil {
		return names, scmProbeResult{probeErr: srvErr}
	}
	return names, scmProbeResult{
		pgExists:   pgInfo.Exists,
		srvExists:  srvInfo.Exists,
		pgMatches:  pgInfo.Exists && winservice.MatchesWorkspaceBinaryPath(pgInfo.BinaryPathName, layout.ServiceExe, winservice.RolePostgres, layout.Root),
		srvMatches: srvInfo.Exists && winservice.MatchesWorkspaceBinaryPath(srvInfo.BinaryPathName, layout.ServiceExe, winservice.RoleServer, layout.Root),
		pgRunning:  pgInfo.Exists && pgInfo.State == winservice.StateRunning,
		srvRunning: srvInfo.Exists && srvInfo.State == winservice.StateRunning,
	}
}

func (s *serviceModeController) checkShimOutdated(layout workspace.Layout) bool {
	if !updater.IsReleaseVersion(s.c.LauncherVersion()) {
		return false
	}
	exe, err := s.exePath()
	if err != nil || strings.TrimSpace(exe) == "" || s.isDevExe(exe) {
		return false
	}
	match, err := winservice.FilesSHA256Match(exe, layout.ServiceExe)
	if err != nil {
		return true
	}
	return !match
}

func (c *Coordinator) ServiceModeStatus() ServiceModeStatus {
	return c.svcMode.snapshot()
}

func (c *Coordinator) ServiceModeActive() bool {
	return c.svcMode.snapshot().Active
}

func (c *Coordinator) checkServiceModeSwitchIdle() error {
	bStatus := c.BackupStatus()
	if bStatus.Job != "" || bStatus.Restoring {
		return errors.New("đang sao lưu hoặc khôi phục dữ liệu, vui lòng chờ hoàn tất trước khi đổi chế độ dịch vụ")
	}
	if c.updater.isBusy() {
		return errors.New("đang tải hoặc cài bản cập nhật, vui lòng chờ hoàn tất trước khi đổi chế độ dịch vụ")
	}
	if c.Uninstalling() {
		return errUninstalling
	}
	return nil
}

func (c *Coordinator) EnableServiceMode(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if !c.svcMode.supported() {
		return winservice.ErrUnsupportedPlatform
	}
	if err := c.checkServiceModeSwitchIdle(); err != nil {
		return err
	}
	exe, err := c.svcMode.exePath()
	if err != nil || strings.TrimSpace(exe) == "" {
		return errors.New("không xác định được tệp thực thi Launcher")
	}
	if c.svcMode.isDevExe(exe) {
		return errors.New("chế độ Windows Service cần chạy từ bản dựng open-pos-launcher.exe (không hỗ trợ go run)")
	}

	if err := c.acquireOps(ctx); err != nil {
		return err
	}
	defer c.releaseOps()
	if c.isClosed() {
		return errCoordinatorClosed
	}
	if err := c.checkServiceModeSwitchIdle(); err != nil {
		return err
	}

	c.svcMode.setStatus(func(st *ServiceModeStatus) {
		st.Switching = true
		st.LastError = ""
	})
	defer c.svcMode.setStatus(func(st *ServiceModeStatus) { st.Switching = false })

	layout, cfg := c.Layout(), c.Config()
	snap := c.Snapshot()
	wasRunning := snap.Postgres.State == supervisor.StateRunning || snap.Server.State == supervisor.StateRunning
	names := winservice.ResolveNames(brand.Current().AppName, cfg.ServiceMode.PostgresServiceName, cfg.ServiceMode.ServerServiceName)

	if svc := c.Services(); svc != nil {
		if err := svc.StopAll(ctx); err != nil {
			c.svcMode.setStatus(func(st *ServiceModeStatus) { st.LastError = err.Error() })
			return fmt.Errorf("không thể dừng dịch vụ hiện tại trước khi bật Windows Service: %w", err)
		}
	}
	c.detachSupervisor()

	res, ctlErr := c.svcMode.runCtl(ctx, exe, winservice.CtlRequest{
		Action:          winservice.ActionInstall,
		DataDir:         layout.Root,
		SourceExe:       exe,
		PostgresService: names.PostgresName,
		ServerService:   names.ServerName,
	})
	if ctlErr != nil {
		// Rollback: re-attach ProcessSupervisor and restart if services were running.
		if aerr := c.attachProcessSupervisor(layout, cfg); aerr == nil && wasRunning {
			if svc := c.Services(); svc != nil {
				_ = svc.StartAll(context.Background())
			}
		}
		if !errors.Is(ctlErr, winservice.ErrElevationCancelled) {
			c.svcMode.setStatus(func(st *ServiceModeStatus) { st.LastError = ctlErr.Error() })
		}
		return ctlErr
	}

	nextCfg := cfg
	nextCfg.ServiceMode = config.ServiceModeConfig{
		Enabled:             true,
		PostgresServiceName: res.PostgresService,
		ServerServiceName:   res.ServerService,
	}
	if err := config.Save(layout.ConfigFile, nextCfg); err != nil {
		c.svcMode.setStatus(func(st *ServiceModeStatus) { st.LastError = err.Error() })
		return fmt.Errorf("lưu cấu hình Windows Service thất bại: %w", err)
	}

	installedNames := winservice.ResolveNames(brand.Current().AppName, res.PostgresService, res.ServerService)
	if err := c.attachWindowsServiceManager(layout, nextCfg, installedNames); err != nil {
		c.svcMode.setStatus(func(st *ServiceModeStatus) { st.LastError = err.Error() })
		return err
	}
	if svc := c.Services(); svc != nil {
		if err := svc.StartAll(ctx); err != nil {
			slog.Warn("khởi động Windows Service ngay sau khi đăng ký gặp lỗi", "error", config.RedactSecrets(err.Error()))
			c.svcMode.setStatus(func(st *ServiceModeStatus) { st.LastError = err.Error() })
			return err
		}
	}
	return nil
}

func (c *Coordinator) DisableServiceMode(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := c.checkServiceModeSwitchIdle(); err != nil {
		return err
	}
	if err := c.acquireOps(ctx); err != nil {
		return err
	}
	defer c.releaseOps()
	if c.isClosed() {
		return errCoordinatorClosed
	}
	if err := c.checkServiceModeSwitchIdle(); err != nil {
		return err
	}

	c.svcMode.setStatus(func(st *ServiceModeStatus) {
		st.Switching = true
		st.LastError = ""
	})
	defer c.svcMode.setStatus(func(st *ServiceModeStatus) { st.Switching = false })

	layout, cfg := c.Layout(), c.Config()
	st := c.ServiceModeStatus()
	names, probe := c.svcMode.probeWorkspaceServices(ctx, layout, cfg)

	// Drift with zero leftover SCM services: clear config directly with zero UAC.
	if st.Drifted && !probe.pgExists && !probe.srvExists {
		nextCfg := cfg
		nextCfg.ServiceMode = config.ServiceModeConfig{Enabled: false}
		if err := config.Save(layout.ConfigFile, nextCfg); err != nil {
			return err
		}
		c.mu.Lock()
		c.cfg = nextCfg
		c.mu.Unlock()
		c.svcMode.setStatus(func(cur *ServiceModeStatus) {
			cur.Enabled = false
			cur.Active = false
			cur.Drifted = false
			cur.DriftReason = ""
			cur.ShimOutdated = false
			cur.PostgresServiceName = ""
			cur.ServerServiceName = ""
			cur.LastError = ""
		})
		return nil
	}

	exe, err := c.svcMode.exePath()
	if err != nil || strings.TrimSpace(exe) == "" {
		return errors.New("không xác định được tệp thực thi Launcher")
	}

	snap := c.Snapshot()
	wasRunning := snap.Postgres.State == supervisor.StateRunning || snap.Server.State == supervisor.StateRunning

	if svc := c.Services(); svc != nil {
		if err := svc.StopAll(ctx); err != nil {
			slog.Warn("dừng Windows Service trước khi gỡ gặp cảnh báo", "error", config.RedactSecrets(err.Error()))
		}
	}
	c.detachSupervisor()

	_, ctlErr := c.svcMode.runCtl(ctx, exe, winservice.CtlRequest{
		Action:          winservice.ActionUninstall,
		DataDir:         layout.Root,
		PostgresService: names.PostgresName,
		ServerService:   names.ServerName,
	})
	if ctlErr != nil {
		// Rollback: re-attach previous supervisor.
		if st.Active {
			if aerr := c.attachWindowsServiceManager(layout, cfg, names); aerr == nil && wasRunning {
				if svc := c.Services(); svc != nil {
					_ = svc.StartAll(context.Background())
				}
			}
		} else if aerr := c.attachProcessSupervisor(layout, cfg); aerr == nil && wasRunning {
			if svc := c.Services(); svc != nil {
				_ = svc.StartAll(context.Background())
			}
		}
		if !errors.Is(ctlErr, winservice.ErrElevationCancelled) {
			c.svcMode.setStatus(func(cur *ServiceModeStatus) { cur.LastError = ctlErr.Error() })
		}
		return ctlErr
	}

	nextCfg := cfg
	nextCfg.ServiceMode = config.ServiceModeConfig{Enabled: false}
	if err := config.Save(layout.ConfigFile, nextCfg); err != nil {
		return err
	}
	if err := c.attachProcessSupervisor(layout, nextCfg); err != nil {
		return err
	}
	if wasRunning {
		if svc := c.Services(); svc != nil {
			_ = svc.StartAll(ctx)
		}
	}
	return nil
}

func (c *Coordinator) SyncServiceShim(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if !c.ServiceModeActive() {
		return winservice.ErrServiceNotInstalled
	}
	if err := c.checkServiceModeSwitchIdle(); err != nil {
		return err
	}
	exe, err := c.svcMode.exePath()
	if err != nil || strings.TrimSpace(exe) == "" {
		return errors.New("không xác định được tệp thực thi Launcher")
	}
	if err := c.acquireOps(ctx); err != nil {
		return err
	}
	defer c.releaseOps()

	c.svcMode.setStatus(func(st *ServiceModeStatus) {
		st.Switching = true
		st.LastError = ""
	})
	defer c.svcMode.setStatus(func(st *ServiceModeStatus) { st.Switching = false })

	layout, cfg := c.Layout(), c.Config()
	names := winservice.ResolveNames(brand.Current().AppName, cfg.ServiceMode.PostgresServiceName, cfg.ServiceMode.ServerServiceName)
	_, err = c.svcMode.runCtl(ctx, exe, winservice.CtlRequest{
		Action:          winservice.ActionSyncShim,
		DataDir:         layout.Root,
		SourceExe:       exe,
		PostgresService: names.PostgresName,
		ServerService:   names.ServerName,
	})
	if err != nil {
		if !errors.Is(err, winservice.ErrElevationCancelled) {
			c.svcMode.setStatus(func(st *ServiceModeStatus) { st.LastError = err.Error() })
		}
		return err
	}
	c.svcMode.setStatus(func(st *ServiceModeStatus) {
		st.ShimOutdated = false
		st.LastError = ""
	})
	return nil
}
```

Now update `apps/launcher/internal/app/coordinator.go`:
1. Add `svcMode *serviceModeController` field to `Coordinator` and initialize `c.svcMode = newServiceModeController(c)` in `NewCoordinator`.
2. Split `attachSupervisor` into `attachSupervisor(ctx, layout, cfg)` which:
   - If `cfg.ServiceMode.Enabled`: probes SCM via `c.svcMode.probeWorkspaceServices(ctx, layout, cfg)`.
     - If `probe.probeErr == nil && probe.pgMatches && probe.srvMatches`: calls `c.attachWindowsServiceManager(layout, cfg, names)` (sets `ServiceModeStatus{Supported: true, Enabled: true, Active: true, Drifted: false, ShimOutdated: c.svcMode.checkShimOutdated(layout), PostgresServiceName: names.PostgresName, ServerServiceName: names.ServerName}`).
     - Otherwise: falls back to `c.attachProcessSupervisor(layout, cfg)` and sets `ServiceModeStatus{Supported: c.svcMode.supported(), Enabled: true, Active: false, Drifted: true, DriftReason: "Chế độ Windows Service chưa được đăng ký trên máy này (đang chạy tạm chế độ thường)", PostgresServiceName: names.PostgresName, ServerServiceName: names.ServerName}`.
   - If `!cfg.ServiceMode.Enabled`: calls `c.attachProcessSupervisor(layout, cfg)` and resets `ServiceModeStatus` to `Enabled: false, Active: false, Drifted: false`.
3. In `Coordinator.Boot`: when `c.ServiceModeActive()` is true and `c.Snapshot().Server.State == supervisor.StateRunning`, set `autoApply = false` (so L3a boot `auto_apply` NEVER stops an already-running server!). And if both services are already `Running`, `autoStart` is a safe no-op.
4. In `Coordinator.SwitchDataDir`: right after `c.updater.isBusy()` check (both before and after `acquireOps`), reject if `c.Config().ServiceMode.Enabled`:
   ```go
   if c.Config().ServiceMode.Enabled {
       return errors.New("vui lòng tắt chế độ Windows Service trước khi chuyển thư mục dữ liệu")
   }
   ```
5. In `Coordinator.Shutdown`: before calling `svc.StopAll`, check `keepRunning := c.ServiceModeActive()`. If `keepRunning`, skip `svc.StopAll` and only call `svc.Close()`.

Now update `apps/launcher/internal/app/uninstall.go`:
- In `runUninstall`, after `c.backup.stopContext(ctx)` and BEFORE `svc.StopAll(ctx)` / `cleanWorkspace`:
  - Check whether `cfg.ServiceMode.Enabled` or `probe.pgMatches || probe.srvMatches` (for this workspace).
  - If true:
    - Detach/close `WindowsServiceManager` first so SCM handles are released, then call `c.svcMode.runCtl(ctx, exe, ActionUninstall)`.
    - If `ctlErr != nil`: re-attach supervisor (`c.attachSupervisor(context.Background(), layout, cfg)`), call `restoreLoops()`, and return `ctlErr` immediately (aborting uninstall cleanly without deleting any workspace files!).

- [ ] **Step 4: Run tests to verify pass**

Run (from `apps/launcher`):
`go test ./internal/app -v`
Expected: PASS (all existing `coordinator_test.go`, `backup_test.go`, `update_test.go`, `uninstall_test.go`, and new `servicemode_test.go` pass).

- [ ] **Step 5: Commit**

```bash
git add apps/launcher/internal/app/servicemode.go apps/launcher/internal/app/servicemode_test.go apps/launcher/internal/app/coordinator.go apps/launcher/internal/app/uninstall.go
git commit -m "feat(launcher): wire Windows Service Mode transitions, drift fallback, shutdown, and uninstall into Coordinator"
```

---

### Task 7: UI (`SettingsView`, `OverviewView`, `AppView`), Tray & `main.go` Entrypoints

**Files:**
- Modify: `apps/launcher/main.go:25-192,262-352`
- Modify: `apps/launcher/tray.go:22-160`
- Modify: `apps/launcher/internal/ui/shell.go:46-102,308-331`
- Modify: `apps/launcher/internal/ui/overview.go:70-220`
- Modify: `apps/launcher/internal/ui/settings.go:34-90,295-322`
- Test: `apps/launcher/main_test.go`
- Create: `apps/launcher/internal/ui/servicemode_test.go`

**Interfaces:**
- Consumes: `winservice.RunHostCLI`, `winservice.RunCtlCLI`, `winservice.ErrElevationCancelled`, `Coordinator.ServiceModeStatus`, `Coordinator.ServiceModeActive`, `Coordinator.EnableServiceMode`, `Coordinator.DisableServiceMode`, `Coordinator.SyncServiceShim`.
- Produces:
  - Top-of-`main()` dispatch for `--service-host` and `--service-ctl` before `RequestSingleInstanceLock()`.
  - `quitDeps.serviceModeActive func() bool` in `main.go`.
  - Dynamic Tray quit label (`"Thoát Launcher (giữ dịch vụ chạy ngầm)"` vs `"Thoát hẳn Launcher"`).
  - Overview `"Windows Service"` badge when `serviceModeSig.Get().Active` is true.
  - Settings live Windows Service Mode card (toggle with confirm dialog, registered service names, drift banner with Re-register & Disable buttons, shim sync button, busy/uninstalling guards, quiet toast on UAC cancel).

- [ ] **Step 1: Write failing tests in `main_test.go` and `internal/ui/servicemode_test.go`**

Append to `apps/launcher/main_test.go`:

```go
func TestRunQuitRequest_ServiceModeExitsImmediatelyWithoutStoppingOrPreStopBackup(t *testing.T) {
	confirmed := false
	backedUp := false
	quit := false

	runQuitRequest(quitDeps{
		serviceModeActive: func() bool { return true },
		anyRunning:        func() bool { return true },
		confirmQuit: func() bool {
			confirmed = true
			return true
		},
		preStopBackup: func(context.Context) error {
			backedUp = true
			return nil
		},
		doQuit: func() { quit = true },
		spawn:  func(fn func()) { fn() },
	})

	if !quit {
		t.Fatal("expected immediate quit in Service Mode")
	}
	if confirmed || backedUp {
		t.Fatalf("expected no confirmQuit (%v) and no preStopBackup (%v) in Service Mode", confirmed, backedUp)
	}
}
```

Create `apps/launcher/internal/ui/servicemode_test.go`:

```go
package launcherui

import (
	"testing"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/app"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestSettingsServiceModeCard_RendersActiveAndDriftStates(t *testing.T) {
	coord := app.NewCoordinator(app.HostHooks{})
	cfgSig := ui.NewSignal(config.Default())
	layoutSig := ui.NewSignal(workspace.NewLayout(t.TempDir()))
	backupSig := ui.NewSignal(app.BackupStatus{})
	updateSig := ui.NewSignal(app.UpdateStatus{})
	uninstallingSig := ui.NewSignal(false)
	svcModeSig := ui.NewSignal(app.ServiceModeStatus{
		Supported:           true,
		Enabled:             true,
		Active:              true,
		PostgresServiceName: "OpenPOS-PostgreSQL",
		ServerServiceName:   "OpenPOS-Server",
		ShimOutdated:        true,
	})

	tt := ui.NewTester(func() {
		ui.Themed(ResolveTheme(config.ThemeLight, false)).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			SettingsView(coord, cfgSig, layoutSig, backupSig, updateSig, uninstallingSig, svcModeSig, DialogHooks{}, nil)
		})
	}, 960, 2200)

	if !tt.HasText("OpenPOS-PostgreSQL") || !tt.HasText("OpenPOS-Server") {
		t.Fatalf("expected registered Windows Service names rendered in Settings, texts=%q", tt.Texts())
	}
	if !tt.HasText("Cập nhật Service Host") {
		t.Fatalf("expected shim sync button when ShimOutdated=true, texts=%q", tt.Texts())
	}

	svcModeSig.Set(app.ServiceModeStatus{
		Supported:   true,
		Enabled:     true,
		Active:      false,
		Drifted:     true,
		DriftReason: "Chế độ Windows Service chưa được đăng ký trên máy này (đang chạy tạm chế độ thường)",
	})
	tt.Frame()
	if !tt.HasText("Đăng ký lại") || !tt.HasText("Tắt chế độ Service") {
		t.Fatalf("expected drift recovery buttons in Settings, texts=%q", tt.Texts())
	}
	assertCleanTester(t, tt)
}

func TestOverviewView_ShowsWindowsServiceBadgeWhenActive(t *testing.T) {
	coord := app.NewCoordinator(app.HostHooks{})
	snapSig := ui.NewSignal(supervisor.SystemSnapshot{})
	cfgSig := ui.NewSignal(config.Default())
	layoutSig := ui.NewSignal(workspace.NewLayout(t.TempDir()))
	backupSig := ui.NewSignal(app.BackupStatus{})
	updateSig := ui.NewSignal(app.UpdateStatus{})
	uninstallingSig := ui.NewSignal(false)
	svcModeSig := ui.NewSignal(app.ServiceModeStatus{Supported: true, Enabled: true, Active: true})

	tt := ui.NewTester(func() {
		ui.Themed(ResolveTheme(config.ThemeLight, false)).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			OverviewView(coord, snapSig, cfgSig, layoutSig, backupSig, updateSig, uninstallingSig, svcModeSig, DialogHooks{}, nil, nil)
		})
	}, 960, 1200)

	if !tt.HasText("Windows Service") {
		t.Fatalf("expected Windows Service badge on Overview when active, texts=%q", tt.Texts())
	}
	assertCleanTester(t, tt)
}
```

- [ ] **Step 2: Run tests to verify failure**

Run (from `apps/launcher`):
`go test . ./internal/ui -run "TestRunQuitRequest_ServiceMode|TestSettingsServiceModeCard|TestOverviewView_ShowsWindowsServiceBadge" -v`
Expected: FAIL (extra parameter / missing `serviceModeActive` field).

- [ ] **Step 3: Wire `main.go`, `tray.go`, `shell.go`, `overview.go`, and `settings.go`**

1. **`apps/launcher/main.go`**:
   - At the very top of `main()`, BEFORE `flag.Parse()` and BEFORE `mygo.App.RequestSingleInstanceLock()`:
     ```go
     if handled, code := winservice.RunHostCLI(os.Args[1:]); handled {
         os.Exit(code)
     }
     if handled, code := winservice.RunCtlCLI(os.Args[1:]); handled {
         os.Exit(code)
     }
     ```
   - Add `serviceModeActive func() bool` to `quitDeps` and pass `serviceModeActive: coord.ServiceModeActive`.
   - In `runQuitRequest`, after checking `uninstalling`/`updating`/`restoring` guards:
     ```go
     if deps.serviceModeActive != nil && deps.serviceModeActive() {
         deps.doQuit()
         return
     }
     ```
   - `setupTray` wires `isServiceMode: coord.ServiceModeActive` on `trayController` (mirroring `isUninstalling: coord.Uninstalling`), keeping `tc.Sync(snap, st, up)` signature unchanged.

2. **`apps/launcher/tray.go`**:
   - Give the quit menu item `ID: "quit"` and store `quitItem *mygo.MenuItem` and `isServiceMode func() bool` on `trayController`.
   - In `applySync(snap, st, up)`, update `tc.quitItem.SetLabel(...)`:
     - When `tc.isServiceMode != nil && tc.isServiceMode()`: `"Thoát Launcher (giữ dịch vụ chạy ngầm)"`
     - Otherwise: `"Thoát hẳn Launcher"`

3. **`apps/launcher/internal/ui/shell.go`**:
   - Add `serviceModeSig := ui.NewSignal(coord.ServiceModeStatus())` in `AppView`, update it inside `coord.Subscribe`, and pass it to `OverviewView` and `SettingsView`.

4. **`apps/launcher/internal/ui/overview.go`**:
   - Accept optional `serviceModeSig *ui.Signal[app.ServiceModeStatus]` (fallback to `ui.NewSignal(coord.ServiceModeStatus())` if `nil` so existing tests keep working).
   - Inside the top header badge row (right after the summary status badge), render:
     ```go
     ui.Show(func() bool { return serviceModeSig.Get().Active }, func() {
         ui.Box().Style(
             s.Padding(3, 8),
             s.Radius(6),
             s.BorderWidth(1),
             s.BorderColor(s.Palette.Accent),
             s.Background(s.Palette.Background),
         ).Children(func() {
             ui.Text("Windows Service").Style(monoTextStyle, s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Accent), s.NoWrap(true))
         })
     })
     ```

5. **`apps/launcher/internal/ui/settings.go`**:
   - Accept optional `serviceModeSig *ui.Signal[app.ServiceModeStatus]` (fallback to `ui.NewSignal(coord.ServiceModeStatus())` if `nil`).
   - Remove the old disabled `l3WinService` preview switch and `"Tùy chọn dưới đây sẽ được kích hoạt ở Chặng L3b."` text.
   - Add `settingsServiceModeSection(...)` inside the `"Vận hành nâng cao"` card:
     - Computes `busy := func() bool`: true when `serviceModeSig.Get().Switching || uninstallingSig.Get() || switchingDir.Get() || backupSig.Get().Restoring || backupSig.Get().Job != "" || updateSig.Get().Applying || updateSig.Get().Staging`.
     - **Active / Off row**: displays status badge (`"Windows Service"` when active), description, and button **"Bật Windows Service"** / **"Tắt Windows Service"** (with `dialogs.ConfirmAction` confirmation before invoking `coord.EnableServiceMode` / `coord.DisableServiceMode` in a goroutine; on `errors.Is(err, winservice.ErrElevationCancelled)` shows neutral toast `"Đã hủy yêu cầu quyền Quản trị"`).
     - When `st.Active`: displays registered SCM names (`st.PostgresServiceName`, `st.ServerServiceName`) in `monoTextStyle` and helper note *"Windows SCM tự khởi động cùng máy và tự khôi phục khi gặp sự cố."*
     - When `st.Drifted`: renders warning box with `st.DriftReason` + **"Đăng ký lại"** (`EnableServiceMode`) and **"Tắt chế độ Service"** (`DisableServiceMode`).
     - When `st.Active && st.ShimOutdated`: renders subtle inline row with **"Cập nhật Service Host"** (`SyncServiceShim`).
   - Update any existing `ui` test callers of `OverviewView`/`SettingsView` to pass `nil` or a signal for `serviceModeSig`.

- [ ] **Step 4: Run full Launcher test suite & `go vet`**

Run (from `apps/launcher`):
`go test -v ./...`
`go vet ./...`
Expected: ALL tests PASS and `go vet` reports zero issues.

- [ ] **Step 5: Commit**

```bash
git add apps/launcher/main.go apps/launcher/main_test.go apps/launcher/tray.go apps/launcher/internal/ui/
git commit -m "feat(launcher): wire Windows Service Mode UI, tray quit behavior, and CLI entrypoints"
```

---

## Final Verification Gate (Before Claiming Complete)

1. Run `go test -race ./...` and `go vet ./...` inside `apps/launcher`.
2. Run `task launcher:build` to confirm `CGO_ENABLED=0` Windows production build succeeds cleanly.
3. Verify `git diff --stat` confirms zero modifications outside `apps/launcher` and `docs/`.
4. Hand over the Manual UAT Checklist from Spec §7.2 to the operator for real-host Windows SCM verification.
