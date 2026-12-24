package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The Launcher rewrites .env on every settings save. TRUSTED_PROXIES has no
// Launcher setting, so an operator adds it by hand and must not lose it.
func TestWriteServerEnvKeepsTrustedProxies(t *testing.T) {
	envPath := filepath.Join(t.TempDir(), ".env")
	write := func() string {
		t.Helper()
		if err := WriteServerEnv(envPath, Default(), "/media", "secret"); err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(envPath)
		if err != nil {
			t.Fatal(err)
		}
		return string(got)
	}

	if first := write(); !strings.Contains(first, "\nTRUSTED_PROXIES=\n") {
		t.Fatalf("a new file must offer an empty TRUSTED_PROXIES, got:\n%s", first)
	}
	edited := strings.Replace(write(), "TRUSTED_PROXIES=", "TRUSTED_PROXIES=127.0.0.1,10.0.0.0/8", 1)
	if err := os.WriteFile(envPath, []byte(edited), 0o600); err != nil {
		t.Fatal(err)
	}
	if again := write(); again != edited {
		t.Fatalf("rewritten file =\n%s\nwant\n%s", again, edited)
	}
}
