package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

const CurrentSchemaVersion = 3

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
	Backup        BackupConfig      `json:"backup"`
	Update        UpdateConfig      `json:"update"`       // Reserved for L3
	ServiceMode   ServiceModeConfig `json:"service_mode"` // Reserved for L3
	Tunnel        TunnelConfig      `json:"tunnel"`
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
	AutoEnabled      bool   `json:"auto_enabled"`
	IntervalHours    int    `json:"interval_hours"`
	BackupBeforeStop bool   `json:"backup_before_stop"`
	KeepAllHours     int    `json:"keep_all_hours"`
	KeepDailyDays    int    `json:"keep_daily_days"`
	SecondaryDir     string `json:"secondary_dir"`
}

var AllowedBackupIntervals = []int{1, 2, 4, 6, 12, 24}

func DefaultBackup() BackupConfig {
	return BackupConfig{
		AutoEnabled:      true,
		IntervalHours:    2,
		BackupBeforeStop: true,
		KeepAllHours:     48,
		KeepDailyDays:    14,
	}
}

func (b BackupConfig) Validate() error {
	if !slices.Contains(AllowedBackupIntervals, b.IntervalHours) {
		return fmt.Errorf("chu kỳ sao lưu không hợp lệ: %d giờ", b.IntervalHours)
	}
	if b.KeepAllHours < 24 || b.KeepAllHours > 168 {
		return fmt.Errorf("số giờ giữ mọi bản phải từ 24 đến 168 (nhận %d)", b.KeepAllHours)
	}
	if b.KeepDailyDays < 1 || b.KeepDailyDays > 90 {
		return fmt.Errorf("số ngày giữ bản hằng ngày phải từ 1 đến 90 (nhận %d)", b.KeepDailyDays)
	}
	if dir := strings.TrimSpace(b.SecondaryDir); dir != "" && !filepath.IsAbs(dir) {
		return fmt.Errorf("thư mục sao lưu phụ phải là đường dẫn tuyệt đối: %s", dir)
	}
	return nil
}

// ValidateLocation rejects a secondary directory equal to or inside dataRoot.
func (b BackupConfig) ValidateLocation(dataRoot string) error {
	dir := strings.TrimSpace(b.SecondaryDir)
	if dir == "" || dataRoot == "" {
		return nil
	}
	cleanRoot := filepath.Clean(dataRoot)
	cleanDir := filepath.Clean(dir)
	if runtime.GOOS == "windows" {
		cleanRoot = strings.ToLower(cleanRoot)
		cleanDir = strings.ToLower(cleanDir)
	}
	rel, err := filepath.Rel(cleanRoot, cleanDir)
	if err == nil && (rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))) {
		return fmt.Errorf("thư mục sao lưu phụ không được nằm trong thư mục dữ liệu %s", dataRoot)
	}
	return nil
}

// SameVolume reports whether two absolute paths share a volume (drive letter / UNC share).
func SameVolume(a, b string) bool {
	if strings.TrimSpace(a) == "" || strings.TrimSpace(b) == "" {
		return false
	}
	va := filepath.VolumeName(filepath.Clean(a))
	vb := filepath.VolumeName(filepath.Clean(b))
	if va == "" || vb == "" {
		return false
	}
	return strings.EqualFold(va, vb)
}

type UpdateConfig struct {
	AutoCheck bool `json:"auto_check"`
	AutoApply bool `json:"auto_apply"`
}

func DefaultUpdate() UpdateConfig {
	return UpdateConfig{
		AutoCheck: true,
		AutoApply: false,
	}
}

type ServiceModeConfig struct {
	Enabled             bool   `json:"enabled"`
	PostgresServiceName string `json:"postgres_service_name,omitempty"`
	ServerServiceName   string `json:"server_service_name,omitempty"`
	// AgentServiceName is set once the background agent is installed; the
	// Launcher then leaves background work to it.
	AgentServiceName string `json:"agent_service_name,omitempty"`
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
		Backup: DefaultBackup(),
		Update: DefaultUpdate(),
		Tunnel: DefaultTunnel(),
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
	if err := c.Backup.Validate(); err != nil {
		return err
	}
	return c.Tunnel.validate(c.Server.Port, c.Postgres.Port)
}

func Load(path string) (Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config %s: %w", path, err)
	}
	var probe struct {
		SchemaVersion int `json:"schema_version"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil {
		return Config{}, fmt.Errorf("parse config %s: %w", path, err)
	}
	if probe.SchemaVersion > CurrentSchemaVersion {
		return Config{}, fmt.Errorf("launcher.json (schema %d) được tạo bởi Launcher mới hơn; hãy cập nhật Launcher", probe.SchemaVersion)
	}
	cfg := Default()
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse config %s: %w", path, err)
	}
	if probe.SchemaVersion < 2 {
		// v1 only had a locked preview switch; its stored value was never a user choice.
		cfg.Backup = DefaultBackup()
	}
	if probe.SchemaVersion < 3 {
		cfg.Update = DefaultUpdate()
	}
	cfg.SchemaVersion = CurrentSchemaVersion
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
