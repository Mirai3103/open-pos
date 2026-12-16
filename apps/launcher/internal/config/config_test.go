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

func TestServerEnvPasswordWithSpecialCharactersRoundTrip(t *testing.T) {
	pw := "p@ss:w/rd +%?#"
	envPath := filepath.Join(t.TempDir(), ".env")
	if err := WriteServerEnv(envPath, Default(), "/tmp/media", pw); err != nil {
		t.Fatalf("WriteServerEnv() error = %v", err)
	}
	got, err := ReadDBPassword(envPath)
	if err != nil {
		t.Fatalf("ReadDBPassword() error = %v", err)
	}
	if got != pw {
		t.Fatalf("ReadDBPassword() = %q, want %q", got, pw)
	}
}

func TestRedactSecrets(t *testing.T) {
	in := "failed connecting postgres://cafe_pos:SuperSecret123@127.0.0.1:5432/cafe_pos?sslmode=disable"
	out := RedactSecrets(in)
	if strings.Contains(out, "SuperSecret123") {
		t.Errorf("secret leaked: %q", out)
	}
}
