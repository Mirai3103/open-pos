package uninstall

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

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
	mustWrite(l.TunnelTokenFile, "sealed")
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
	// Partial Layout with only Root set (empty subfields) must not falsely match CWD markers.
	if err := ValidateWorkspaceRoot(workspace.Layout{Root: t.TempDir()}); err == nil {
		t.Fatal("expected error for partial Layout{Root: dir} with empty marker paths")
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if err := ValidateWorkspaceRoot(workspace.NewLayout(home)); err == nil {
			t.Fatal("expected error for user home directory")
		}
	}

	// Non-C: system paths from Windows environment variables must also be protected.
	t.Setenv("SystemRoot", `D:\Windows`)
	t.Setenv("ProgramFiles", `D:\Program Files`)
	t.Setenv("ProgramFiles(x86)", `D:\Program Files (x86)`)
	t.Setenv("ProgramData", `D:\ProgramData`)
	t.Setenv("SystemDrive", `D:`)
	for _, sysPath := range []string{
		`D:\Windows`,
		`D:\Program Files`,
		`D:\Program Files (x86)`,
		`D:\ProgramData`,
		`D:\Users`,
	} {
		if !isProtectedSystemPath(sysPath) {
			t.Fatalf("expected isProtectedSystemPath(%q) == true", sysPath)
		}
		err := ValidateWorkspaceRoot(workspace.NewLayout(sysPath))
		if err == nil || !strings.Contains(err.Error(), "thư mục hệ thống") {
			t.Fatalf("expected protected system dir error for %q, got %v", sysPath, err)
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
	assertMissing(t, l.TunnelDir)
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
	base := []string{
		"PATH=C:\\Windows",
		"openpos_uninstall_pid=999",
		"OpenPos_Uninstall_Exe=C:\\stale\\launcher.exe",
		"OPENPOS_UNINSTALL_DIR=C:\\stale",
	}
	env := buildSelfDeleteEnv(base, 4242, exe, dir)
	joined := strings.Join(env, "\n")
	for _, want := range []string{
		"PATH=C:\\Windows",
		"OPENPOS_UNINSTALL_PID=4242",
		"OPENPOS_UNINSTALL_EXE=" + filepath.Clean(exe),
		"OPENPOS_UNINSTALL_DIR=" + filepath.Clean(dir),
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("expected env to contain %q, got:\n%s", want, joined)
		}
	}
	for _, stale := range []string{"999", `C:\stale`} {
		if strings.Contains(joined, stale) {
			t.Fatalf("expected stale pre-existing var %q to be replaced, got:\n%s", stale, joined)
		}
	}

	// Empty emptyDir must omit OPENPOS_UNINSTALL_DIR completely (and strip any inherited one).
	noDirEnv := buildSelfDeleteEnv(base, 4242, exe, "   ")
	for _, kv := range noDirEnv {
		if strings.HasPrefix(strings.ToUpper(kv), "OPENPOS_UNINSTALL_DIR=") {
			t.Fatalf("expected OPENPOS_UNINSTALL_DIR omitted when emptyDir is blank, got %q", kv)
		}
	}
}

func TestScheduleSelfDelete_EmptyPath(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("ScheduleSelfDelete is Windows-only")
	}
	if err := ScheduleSelfDelete("", ""); err == nil {
		t.Fatal("expected error for empty exePath")
	}
	if err := ScheduleSelfDelete("   ", ""); err == nil {
		t.Fatal("expected error for whitespace exePath")
	}
}

func TestRemovePathWithRetry(t *testing.T) {
	origCount := removeRetryCount
	origDelay := removeRetryDelay
	origRemoveAll := removeAllFn
	t.Cleanup(func() {
		removeRetryCount = origCount
		removeRetryDelay = origDelay
		removeAllFn = origRemoveAll
	})
	removeRetryCount = 3
	removeRetryDelay = time.Millisecond

	t.Run("missing path returns existed=false without calling remove", func(t *testing.T) {
		calls := 0
		removeAllFn = func(p string) error {
			calls++
			return os.RemoveAll(p)
		}
		existed, err := removePathWithRetry(filepath.Join(t.TempDir(), "does-not-exist"))
		if err != nil || existed || calls != 0 {
			t.Fatalf("got existed=%v err=%v calls=%d, want false/nil/0", existed, err, calls)
		}
	})

	t.Run("retries transient error and succeeds", func(t *testing.T) {
		target := filepath.Join(t.TempDir(), "locked.txt")
		if err := os.WriteFile(target, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		calls := 0
		removeAllFn = func(p string) error {
			calls++
			if calls < 3 {
				return errors.New("sharing violation")
			}
			return os.RemoveAll(p)
		}
		existed, err := removePathWithRetry(target)
		if err != nil || !existed || calls != 3 {
			t.Fatalf("got existed=%v err=%v calls=%d, want true/nil/3", existed, err, calls)
		}
		assertMissing(t, target)
	})

	t.Run("exhausts retries and returns last error", func(t *testing.T) {
		target := filepath.Join(t.TempDir(), "still-locked.txt")
		if err := os.WriteFile(target, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		calls := 0
		removeAllFn = func(string) error {
			calls++
			return errors.New("access denied")
		}
		existed, err := removePathWithRetry(target)
		if err == nil || !strings.Contains(err.Error(), "access denied") || !existed || calls != 3 {
			t.Fatalf("got existed=%v err=%v calls=%d, want true/access denied/3", existed, err, calls)
		}
		assertExists(t, target)
	})
}
