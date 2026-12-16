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

func TestValidateTarget_RejectsExistingFileAndFileAncestor(t *testing.T) {
	root := t.TempDir()
	filePath := filepath.Join(root, "not-a-dir")
	if err := os.WriteFile(filePath, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	res := ValidateTarget(filePath)
	if res.Valid || res.Error == "" {
		t.Fatalf("expected file target to be invalid, got %+v", res)
	}

	res = ValidateTarget(filepath.Join(filePath, "child"))
	if res.Valid || res.Error == "" {
		t.Fatalf("expected file ancestor target to be invalid, got %+v", res)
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

func TestLayoutUpdaterPaths(t *testing.T) {
	l := NewLayout(`C:\OpenPOS`)
	if l.UpdatesDir != filepath.Join(l.TmpDir, "updates") {
		t.Errorf("UpdatesDir = %q, want %q", l.UpdatesDir, filepath.Join(l.TmpDir, "updates"))
	}
	if l.ServerPrevExe != filepath.Join(l.ServerDir, "open-pos.exe.prev") {
		t.Errorf("ServerPrevExe = %q, want %q", l.ServerPrevExe, filepath.Join(l.ServerDir, "open-pos.exe.prev"))
	}
	if l.UpdateJournalFile != filepath.Join(l.RuntimeDir, ".update-journal.json") {
		t.Errorf("UpdateJournalFile = %q, want %q", l.UpdateJournalFile, filepath.Join(l.RuntimeDir, ".update-journal.json"))
	}
}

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
