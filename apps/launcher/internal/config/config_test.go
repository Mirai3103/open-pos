package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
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

func TestLoad_MigratesV1BackupBlockToV2Defaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "launcher.json")
	v1 := `{"schema_version":1,"postgres":{"port":5432,"user":"cafe_pos","database":"cafe_pos"},
	"server":{"port":8080,"lan_enabled":true,"lan_ip":""},"behavior":{},"ui":{"theme":"system"},
	"backup":{"auto_enabled":false},"update":{},"service_mode":{}}`
	if err := os.WriteFile(path, []byte(v1), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.SchemaVersion != 3 {
		t.Fatalf("schema_version = %d, want 3", cfg.SchemaVersion)
	}
	if cfg.Backup != DefaultBackup() || !cfg.Backup.AutoEnabled {
		t.Fatalf("backup = %+v, want defaults with auto enabled", cfg.Backup)
	}
	if cfg.Update != DefaultUpdate() || !cfg.Update.AutoCheck || cfg.Update.AutoApply {
		t.Fatalf("update = %+v, want DefaultUpdate()", cfg.Update)
	}
}

func TestLoad_KeepsV2BackupChoices(t *testing.T) {
	path := filepath.Join(t.TempDir(), "launcher.json")
	cfg := Default()
	cfg.Backup.AutoEnabled = false
	cfg.Backup.IntervalHours = 6
	cfg.Backup.SecondaryDir = `E:\Backup`
	if err := Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Backup != cfg.Backup {
		t.Fatalf("backup = %+v, want %+v", got.Backup, cfg.Backup)
	}
}

func TestLoad_RejectsNewerSchema(t *testing.T) {
	path := filepath.Join(t.TempDir(), "launcher.json")
	raw, _ := json.Marshal(map[string]any{"schema_version": 4})
	_ = os.WriteFile(path, raw, 0o644)
	if _, err := Load(path); err == nil {
		t.Fatal("expected error for newer schema_version")
	}
}

func TestLoadMigratesV2ToV3UpdateDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "launcher.json")
	v2 := `{"schema_version":2,"postgres":{"port":5432,"user":"cafe_pos","database":"cafe_pos"},
	"server":{"port":8080,"lan_enabled":true,"lan_ip":""},"behavior":{},"ui":{"theme":"system"},
	"backup":{"auto_enabled":true,"interval_hours":2,"backup_before_stop":true,"keep_all_hours":48,"keep_daily_days":14},
	"update":{"auto_check":false,"auto_apply":false},"service_mode":{}}`
	if err := os.WriteFile(path, []byte(v2), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.SchemaVersion != 3 {
		t.Fatalf("schema_version = %d, want 3", cfg.SchemaVersion)
	}
	if !cfg.Update.AutoCheck || cfg.Update.AutoApply {
		t.Fatalf("update = %+v, want AutoCheck=true AutoApply=false", cfg.Update)
	}
}

func TestLoadV3PreservesUpdateSettingsAndRejectsV4(t *testing.T) {
	path := filepath.Join(t.TempDir(), "launcher.json")
	cfg := Default()
	cfg.SchemaVersion = 3
	cfg.Update = UpdateConfig{AutoCheck: false, AutoApply: true}
	if err := Save(path, cfg); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if got.Update != (UpdateConfig{AutoCheck: false, AutoApply: true}) {
		t.Fatalf("update = %+v, want {AutoCheck:false AutoApply:true}", got.Update)
	}

	v4Path := filepath.Join(t.TempDir(), "launcher-v4.json")
	raw, _ := json.Marshal(map[string]any{"schema_version": 4})
	if err := os.WriteFile(v4Path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(v4Path); err == nil {
		t.Fatal("expected error for schema_version 4")
	}
}

func TestBackupConfigValidate(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*BackupConfig)
		ok     bool
	}{
		{"defaults", func(*BackupConfig) {}, true},
		{"interval 3 rejected", func(b *BackupConfig) { b.IntervalHours = 3 }, false},
		{"interval 24 ok", func(b *BackupConfig) { b.IntervalHours = 24 }, true},
		{"keep_all 23 rejected", func(b *BackupConfig) { b.KeepAllHours = 23 }, false},
		{"keep_all 168 ok", func(b *BackupConfig) { b.KeepAllHours = 168 }, true},
		{"keep_daily 0 rejected", func(b *BackupConfig) { b.KeepDailyDays = 0 }, false},
		{"keep_daily 91 rejected", func(b *BackupConfig) { b.KeepDailyDays = 91 }, false},
		{"relative secondary rejected", func(b *BackupConfig) { b.SecondaryDir = `backup` }, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := DefaultBackup()
			tc.mutate(&b)
			if err := b.Validate(); (err == nil) != tc.ok {
				t.Fatalf("Validate() err = %v, ok want %v", err, tc.ok)
			}
		})
	}
}

func TestBackupConfigValidateLocation_RejectsInsideDataDir(t *testing.T) {
	root := t.TempDir()
	b := DefaultBackup()
	b.SecondaryDir = filepath.Join(root, "backups-copy")
	if err := b.ValidateLocation(root); err == nil {
		t.Fatal("expected error for secondary inside data dir")
	}
	b.SecondaryDir = root
	if err := b.ValidateLocation(root); err == nil {
		t.Fatal("expected error for secondary equal to data dir")
	}
	b.SecondaryDir = filepath.Join(filepath.Dir(root), "elsewhere-"+filepath.Base(root))
	if err := b.ValidateLocation(root); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestBackupConfigValidateLocation_WindowsMixedCase(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("windows-only case-insensitive path test")
	}
	b := DefaultBackup()
	b.SecondaryDir = `C:\OpenPOS\sub`
	if err := b.ValidateLocation(`c:\openpos`); err == nil {
		t.Fatal("expected error for mixed-case secondary inside data dir")
	}
	b.SecondaryDir = `C:\OpenPOS`
	if err := b.ValidateLocation(`c:\openpos`); err == nil {
		t.Fatal("expected error for mixed-case secondary equal to data dir")
	}
	b.SecondaryDir = `C:\OpenPOS-backups`
	if err := b.ValidateLocation(`c:\openpos`); err != nil {
		t.Fatalf("unexpected error for sibling dir: %v", err)
	}
}

func TestSameVolume(t *testing.T) {
	if SameVolume("", "") {
		t.Fatal("expected false for empty paths")
	}
	if SameVolume("relative/a", "relative/b") {
		t.Fatal("expected false for relative paths")
	}
	if SameVolume(`C:\OpenPOS`, "relative") {
		t.Fatal("expected false when one path has empty volume")
	}
	if runtime.GOOS == "windows" {
		if !SameVolume(`c:\openpos`, `C:\Backup`) {
			t.Fatal("expected true for same Windows drive with different case")
		}
		if SameVolume(`c:\openpos`, `D:\Backup`) {
			t.Fatal("expected false for different Windows drives")
		}
	}
}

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

func TestTunnelConfig_DefaultsForOlderFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "launcher.json")
	legacy := `{"schema_version":3,"postgres":{"port":5432,"user":"cafe_pos","database":"cafe_pos"},"server":{"port":8790}}`
	if err := os.WriteFile(path, []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("a shop already using port 8790 must still open: %v", err)
	}
	if cfg.Tunnel != (TunnelConfig{GatewayPort: 8790}) {
		t.Fatalf("tunnel=%+v", cfg.Tunnel)
	}
}

func TestTunnelConfig_Validate(t *testing.T) {
	for name, edit := range map[string]func(*Config){
		"server port clash":   func(c *Config) { c.Tunnel.Enabled = true; c.Server.Port = 8790 },
		"postgres port clash": func(c *Config) { c.Tunnel.Enabled = true; c.Postgres.Port = 8790 },
		"port out of range":   func(c *Config) { c.Tunnel.GatewayPort = 0 },
		"bad hostname":        func(c *Config) { c.Tunnel.Hostname = "a b" },
	} {
		cfg := Default()
		edit(&cfg)
		if cfg.Validate() == nil {
			t.Errorf("%s accepted", name)
		}
	}
	cfg := Default()
	cfg.Tunnel = TunnelConfig{Enabled: true, ExposeStaff: true, Hostname: "order.quan.vn", GatewayPort: 8790}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestNormalizeHostname(t *testing.T) {
	for in, want := range map[string]string{
		" https://Order.Quan.vn/ ": "order.quan.vn",
		"order.quan.vn":            "order.quan.vn",
		"http://a-1.example.com":   "a-1.example.com",
	} {
		if got, err := NormalizeHostname(in); err != nil || got != want {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
	for _, in := range []string{"", "https://", "order.quan.vn/pos", "order.quan.vn:8080", "192.168.1.5", "localhost", "-a.vn", "a..vn", "quán.vn", "a b.vn", "u@a.vn", "a.vn?x=1"} {
		if got, err := NormalizeHostname(in); err == nil {
			t.Errorf("%q accepted as %q", in, got)
		}
	}
}
