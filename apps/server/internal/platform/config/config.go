package config

import (
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

const defaultDevDatabaseURL = "postgres://cafe_pos:cafe_pos_dev@localhost:5432/cafe_pos?sslmode=disable" //nolint:gosec // Local development default only; never used when APP_ENV=production.

type Config struct {
	BindHost           string
	Port               string
	DatabaseURL        string
	MediaDir           string
	Environment        string
	CORSAllowedOrigins []string
	StaffLANURL        string
	// TrustedProxies are the reverse proxies whose X-Forwarded-For names the
	// client. Empty means every client connects directly.
	TrustedProxies    []netip.Prefix
	ReadTimeout       time.Duration
	WriteTimeout      time.Duration
	IdleTimeout       time.Duration
	ReadHeaderTimeout time.Duration
}

// Load discovers a .env file (working directory first, then alongside the
// running executable) without overriding existing OS environment variables,
// then parses and validates the resulting configuration.
func Load() (*Config, error) {
	candidates := []string{".env"}
	if exe, err := os.Executable(); err == nil && exe != "" {
		exeEnv := filepath.Join(filepath.Dir(exe), ".env")
		candidates = append(candidates, exeEnv)
	}
	LoadDotEnvFiles(candidates...)
	return LoadFromEnv()
}

// LoadDotEnvFiles loads the first existing .env file from candidates.
// Existing OS environment variables are never overwritten.
func LoadDotEnvFiles(candidates ...string) {
	for _, path := range candidates {
		if path == "" {
			continue
		}
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			_ = godotenv.Load(path)
			return
		}
	}
}

// LoadFromEnv reads configuration solely from process environment variables.
func LoadFromEnv() (*Config, error) {
	env := strings.ToLower(strings.TrimSpace(getEnv("APP_ENV", "development")))

	defaultDB := defaultDevDatabaseURL
	if env == "production" {
		defaultDB = ""
	}

	var corsOrigins []string
	if raw, ok := os.LookupEnv("CORS_ALLOWED_ORIGINS"); ok && strings.TrimSpace(raw) != "" {
		for _, part := range strings.Split(raw, ",") {
			if trimmed := strings.TrimSpace(part); trimmed != "" {
				corsOrigins = append(corsOrigins, trimmed)
			}
		}
	} else if env != "production" {
		corsOrigins = []string{"*"}
	}

	rawStaffURL := strings.TrimSpace(getEnv("STAFF_LAN_URL", ""))
	staffURL := ""
	if rawStaffURL != "" {
		normalized, err := NormalizeStaffLANURL(rawStaffURL)
		if err != nil {
			return nil, fmt.Errorf("config validation failed: %w", err)
		}
		staffURL = normalized
	}

	trustedProxies, err := parseTrustedProxies(getEnv("TRUSTED_PROXIES", ""))
	if err != nil {
		return nil, fmt.Errorf("config validation failed: %w", err)
	}

	cfg := &Config{
		BindHost:           strings.TrimSpace(getEnv("BIND_HOST", "127.0.0.1")),
		Port:               strings.TrimSpace(getEnv("PORT", "8080")),
		DatabaseURL:        strings.TrimSpace(getEnv("DATABASE_URL", defaultDB)),
		MediaDir:           strings.TrimSpace(getEnv("MEDIA_DIR", "./data/media")),
		Environment:        env,
		CORSAllowedOrigins: corsOrigins,
		StaffLANURL:        staffURL,
		TrustedProxies:     trustedProxies,
		ReadTimeout:        getEnvDuration("HTTP_READ_TIMEOUT", 15*time.Second),
		WriteTimeout:       getEnvDuration("HTTP_WRITE_TIMEOUT", 15*time.Second),
		IdleTimeout:        getEnvDuration("HTTP_IDLE_TIMEOUT", 60*time.Second),
		ReadHeaderTimeout:  getEnvDuration("HTTP_READ_HEADER_TIMEOUT", 5*time.Second),
	}

	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("config validation failed: %w", err)
	}

	return cfg, nil
}

// parseTrustedProxies reads comma-separated IP addresses and CIDR ranges.
func parseTrustedProxies(raw string) ([]netip.Prefix, error) {
	var proxies []netip.Prefix
	for part := range strings.SplitSeq(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		prefix, err := netip.ParsePrefix(part)
		if err != nil {
			addr, addrErr := netip.ParseAddr(part)
			if addrErr != nil {
				return nil, fmt.Errorf("TRUSTED_PROXIES contains %q, which is neither an IP address nor a CIDR range", part)
			}
			prefix = netip.PrefixFrom(addr, addr.BitLen())
		}
		// Trusting everyone would let any client pick its own address.
		if prefix.Bits() == 0 {
			return nil, fmt.Errorf("TRUSTED_PROXIES must not trust every address, got: %q", part)
		}
		proxies = append(proxies, prefix.Masked())
	}
	return proxies, nil
}

// NormalizeStaffLANURL validates that raw is an http(s) URL with a host and no
// credentials, query string, or fragment (per CONTEXT.md Local Access QR), and
// trims trailing slashes.
func NormalizeStaffLANURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	u, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("STAFF_LAN_URL is invalid: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf("STAFF_LAN_URL must use http or https scheme, got: %q", u.Scheme)
	}
	if u.Hostname() == "" {
		return "", fmt.Errorf("STAFF_LAN_URL must include a host")
	}
	if u.User != nil {
		return "", fmt.Errorf("STAFF_LAN_URL must not contain credentials")
	}
	if u.RawQuery != "" || u.ForceQuery {
		return "", fmt.Errorf("STAFF_LAN_URL must not contain a query string")
	}
	if u.Fragment != "" {
		return "", fmt.Errorf("STAFF_LAN_URL must not contain a fragment")
	}
	u.Path = strings.TrimRight(u.Path, "/")
	return u.String(), nil
}

func (c *Config) Validate() error {
	switch c.Environment {
	case "development", "production", "test":
	default:
		return fmt.Errorf("APP_ENV must be one of development, production, test; got: %q", c.Environment)
	}

	if err := validateBindHost(c.BindHost); err != nil {
		return err
	}

	if c.DatabaseURL == "" {
		return fmt.Errorf("DATABASE_URL must not be empty")
	}

	if strings.TrimSpace(c.MediaDir) == "" {
		return fmt.Errorf("MEDIA_DIR must not be empty")
	}

	portNum, err := strconv.Atoi(c.Port)
	if err != nil || portNum < 1 || portNum > 65535 {
		return fmt.Errorf("PORT must be a valid port number (1-65535), got: %s", c.Port)
	}

	for _, origin := range c.CORSAllowedOrigins {
		if origin == "*" {
			if c.Environment == "production" {
				return fmt.Errorf("CORS_ALLOWED_ORIGINS must not contain '*' in production")
			}
			continue
		}
		u, parseErr := url.Parse(origin)
		if parseErr != nil ||
			(u.Scheme != "http" && u.Scheme != "https") ||
			u.Hostname() == "" ||
			u.User != nil ||
			u.Path != "" ||
			u.RawQuery != "" ||
			u.ForceQuery ||
			u.Fragment != "" {
			return fmt.Errorf("CORS_ALLOWED_ORIGINS contains invalid origin %q", origin)
		}
	}

	if c.StaffLANURL != "" {
		normalized, err := NormalizeStaffLANURL(c.StaffLANURL)
		if err != nil {
			return err
		}
		c.StaffLANURL = normalized
	}

	// A non-positive timeout means "no timeout" in net/http, which silently
	// removes the protection these settings exist to provide.
	for _, t := range []struct {
		name  string
		value time.Duration
	}{
		{"HTTP_READ_TIMEOUT", c.ReadTimeout},
		{"HTTP_WRITE_TIMEOUT", c.WriteTimeout},
		{"HTTP_IDLE_TIMEOUT", c.IdleTimeout},
		{"HTTP_READ_HEADER_TIMEOUT", c.ReadHeaderTimeout},
	} {
		if t.value <= 0 {
			return fmt.Errorf("%s must be a positive duration, got: %s", t.name, t.value)
		}
	}

	return nil
}

func validateBindHost(host string) error {
	h := strings.TrimSpace(host)
	if h == "" {
		return fmt.Errorf("BIND_HOST must not be empty")
	}
	if strings.EqualFold(h, "localhost") {
		return nil
	}
	if _, err := netip.ParseAddr(h); err != nil {
		return fmt.Errorf("BIND_HOST must be a valid IP address or localhost, got: %q", host)
	}
	return nil
}

// getEnvDuration reads a Go duration string such as "15s" or "2m". An
// unparseable value falls back to the default rather than failing startup: the
// Validate pass below is what rejects genuinely unusable values.
func getEnvDuration(key string, defaultValue time.Duration) time.Duration {
	raw, ok := os.LookupEnv(key)
	if !ok || raw == "" {
		return defaultValue
	}
	parsed, err := time.ParseDuration(raw)
	if err != nil {
		return defaultValue
	}
	return parsed
}

func getEnv(key, defaultValue string) string {
	if val, ok := os.LookupEnv(key); ok && val != "" {
		return val
	}
	return defaultValue
}
