package agentstatus

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func fingerprint(t *testing.T, config, token string) string {
	t.Helper()
	dir := t.TempDir()
	configFile, tokenFile := filepath.Join(dir, "launcher.json"), filepath.Join(dir, "token.bin")
	write(t, configFile, config)
	if token != "" {
		write(t, tokenFile, token)
	}
	got, err := Fingerprint(configFile, tokenFile)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestFingerprintFollowsBothFiles(t *testing.T) {
	base := fingerprint(t, "ab", "cd")
	if base != fingerprint(t, "ab", "cd") {
		t.Fatal("not stable")
	}
	for name, other := range map[string]string{
		"config":   fingerprint(t, "aX", "cd"),
		"token":    fingerprint(t, "ab", "cX"),
		"boundary": fingerprint(t, "abc", "d"),
		"no token": fingerprint(t, "ab", ""),
	} {
		if other == base {
			t.Fatalf("%s change not seen", name)
		}
	}
	if _, err := Fingerprint(filepath.Join(t.TempDir(), "missing.json"), "missing.bin"); err == nil {
		t.Fatal("a missing launcher.json must fail")
	}
}

func TestWriteKeepsNewestNotices(t *testing.T) {
	path := filepath.Join(t.TempDir(), "agent", "status.json")
	f := File{WrittenAt: time.Now(), Version: "1.0.0"}
	for i := range 25 {
		f.Notices = append(f.Notices, Notice{ID: string(rune('a' + i))})
	}

	if err := Write(path, f); err != nil {
		t.Fatal(err)
	}
	got, err := Read(path)

	if err != nil {
		t.Fatal(err)
	}
	if len(got.Notices) != 20 || got.Notices[0].ID != "f" || got.Notices[19].ID != "y" || got.Version != "1.0.0" {
		t.Fatalf("file = %+v", got)
	}
}
