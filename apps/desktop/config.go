package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// ErrLockedByEnv is returned when attempting to save a server URL while
// OPENPOS_SERVER_URL overrides and locks configuration.
var ErrLockedByEnv = errors.New("server URL is locked by OPENPOS_SERVER_URL environment variable")

type persistedConfig struct {
	ServerURL string `json:"serverUrl"`
}

// ConfigState represents the resolved desktop server URL configuration.
type ConfigState struct {
	ServerURL   string
	LockedByEnv bool
}

// ConfigStore loads and persists the desktop app's Open POS server URL.
type ConfigStore struct {
	mu          sync.Mutex
	filePath    string
	envOverride string
}

// DefaultConfigPath returns the OS-standard per-user path for Open POS config.json.
func DefaultConfigPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve user config dir: %w", err)
	}
	return filepath.Join(dir, "Open POS", "config.json"), nil
}

// NewConfigStore constructs a ConfigStore backed by filePath with an optional env override.
func NewConfigStore(filePath, envOverride string) *ConfigStore {
	return &ConfigStore{
		filePath:    filePath,
		envOverride: strings.TrimSpace(envOverride),
	}
}

// NormalizeServerURL validates and normalizes a base http/https server URL.
func NormalizeServerURL(raw string) (*url.URL, string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, "", fmt.Errorf("địa chỉ máy chủ không được để trống")
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return nil, "", fmt.Errorf("địa chỉ máy chủ không hợp lệ: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, "", fmt.Errorf("địa chỉ máy chủ phải bắt đầu bằng http:// hoặc https://")
	}
	if u.Host == "" || u.Hostname() == "" {
		return nil, "", fmt.Errorf("địa chỉ máy chủ phải có tên miền hoặc IP")
	}
	if u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return nil, "", fmt.Errorf("địa chỉ máy chủ chỉ được chứa giao thức, địa chỉ và cổng")
	}
	u.Path = strings.TrimRight(u.Path, "/")
	normalized := u.String()
	parsed, _ := url.Parse(normalized)
	return parsed, normalized, nil
}

// Load resolves the active configuration, preferring envOverride over config.json.
func (s *ConfigStore) Load() (ConfigState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.envOverride != "" {
		_, normalized, err := NormalizeServerURL(s.envOverride)
		if err != nil {
			return ConfigState{}, fmt.Errorf("OPENPOS_SERVER_URL: %w", err)
		}
		return ConfigState{ServerURL: normalized, LockedByEnv: true}, nil
	}

	raw, err := os.ReadFile(s.filePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ConfigState{}, nil
		}
		return ConfigState{}, fmt.Errorf("read desktop config: %w", err)
	}

	var cfg persistedConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return ConfigState{}, nil
	}
	if strings.TrimSpace(cfg.ServerURL) == "" {
		return ConfigState{}, nil
	}
	_, normalized, err := NormalizeServerURL(cfg.ServerURL)
	if err != nil {
		return ConfigState{}, nil
	}
	return ConfigState{ServerURL: normalized, LockedByEnv: false}, nil
}

// SaveServerURL validates, normalizes, and atomically persists raw to config.json.
func (s *ConfigStore) SaveServerURL(raw string) (ConfigState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.envOverride != "" {
		return ConfigState{}, ErrLockedByEnv
	}

	_, normalized, err := NormalizeServerURL(raw)
	if err != nil {
		return ConfigState{}, err
	}

	if err := os.MkdirAll(filepath.Dir(s.filePath), 0o700); err != nil {
		return ConfigState{}, fmt.Errorf("create config directory: %w", err)
	}

	payload, err := json.MarshalIndent(persistedConfig{ServerURL: normalized}, "", "  ")
	if err != nil {
		return ConfigState{}, fmt.Errorf("marshal desktop config: %w", err)
	}
	payload = append(payload, '\n')

	tmpPath := s.filePath + ".tmp"
	if err := os.WriteFile(tmpPath, payload, 0o600); err != nil {
		return ConfigState{}, fmt.Errorf("write temp config: %w", err)
	}
	if err := os.Rename(tmpPath, s.filePath); err != nil {
		_ = os.Remove(tmpPath)
		return ConfigState{}, fmt.Errorf("replace desktop config: %w", err)
	}

	return ConfigState{ServerURL: normalized, LockedByEnv: false}, nil
}
