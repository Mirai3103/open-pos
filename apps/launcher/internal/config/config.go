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
