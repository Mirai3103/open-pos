package config

import (
	"bufio"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"net/url"
	"os"
	"regexp"
	"strings"
)

const passwordAlphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

var pgURLSecretRe = regexp.MustCompile(`postgres(?:ql)?://([^:@\s]+):([^@\s]+)@`)

// GenerateDBPassword creates a 32-character URL-safe alphanumeric secret.
func GenerateDBPassword() (string, error) {
	const length = 32
	var b strings.Builder
	b.Grow(length)
	max := big.NewInt(int64(len(passwordAlphabet)))
	for range length {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", fmt.Errorf("generate password: %w", err)
		}
		b.WriteByte(passwordAlphabet[n.Int64()])
	}
	return b.String(), nil
}

func StaffLANURL(cfg Config) string {
	if !cfg.Server.LANEnabled || strings.TrimSpace(cfg.Server.LANIP) == "" {
		return ""
	}
	return fmt.Sprintf("http://%s:%d", strings.TrimSpace(cfg.Server.LANIP), cfg.Server.Port)
}

// trustedProxiesKey names the reverse proxies whose client address the server
// believes. It has no Launcher setting: an operator adds it to .env by hand.
const trustedProxiesKey = "TRUSTED_PROXIES="

// WriteServerEnv regenerates the server's .env from the Launcher settings. The
// only line it carries over from an existing file is TRUSTED_PROXIES.
func WriteServerEnv(envPath string, cfg Config, mediaDir string, dbPassword string) error {
	if dbPassword == "" {
		return fmt.Errorf("database password is required")
	}
	trustedProxies, err := readTrustedProxies(envPath)
	if err != nil {
		return err
	}
	bindHost := "127.0.0.1"
	if cfg.Server.LANEnabled {
		bindHost = "0.0.0.0"
	}
	dsn := (&url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(cfg.Postgres.User, dbPassword),
		Host:     fmt.Sprintf("127.0.0.1:%d", cfg.Postgres.Port),
		Path:     "/" + cfg.Postgres.Database,
		RawQuery: "sslmode=disable",
	}).String()
	content := strings.Join([]string{
		"# Managed by Open POS Launcher — do not share this file.",
		"APP_ENV=production",
		"BIND_HOST=" + bindHost,
		fmt.Sprintf("PORT=%d", cfg.Server.Port),
		"DATABASE_URL=" + dsn,
		"MEDIA_DIR=" + mediaDir,
		"STAFF_LAN_URL=" + StaffLANURL(cfg),
		"CORS_ALLOWED_ORIGINS=",
		trustedProxiesKey + trustedProxies,
		"",
	}, "\n")
	return WriteFileAtomic(envPath, []byte(content), 0o600)
}

func readTrustedProxies(envPath string) (string, error) {
	data, err := os.ReadFile(envPath)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read existing env file: %w", err)
	}
	for line := range strings.Lines(string(data)) {
		if value, ok := strings.CutPrefix(strings.TrimSpace(line), trustedProxiesKey); ok {
			return value, nil
		}
	}
	return "", nil
}

// ReadDBPassword extracts the password from DATABASE_URL inside an existing .env file.
func ReadDBPassword(envPath string) (string, error) {
	f, err := os.Open(envPath)
	if err != nil {
		return "", fmt.Errorf("open env file: %w", err)
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "#") || line == "" {
			continue
		}
		if raw, ok := strings.CutPrefix(line, "DATABASE_URL="); ok {
			u, err := url.Parse(strings.Trim(raw, `"'`))
			if err != nil {
				return "", fmt.Errorf("parse DATABASE_URL: %w", err)
			}
			if u.User == nil {
				return "", fmt.Errorf("DATABASE_URL missing userinfo")
			}
			pw, ok := u.User.Password()
			if !ok || pw == "" {
				return "", fmt.Errorf("DATABASE_URL missing password")
			}
			return pw, nil
		}
	}
	if err := sc.Err(); err != nil {
		return "", err
	}
	return "", fmt.Errorf("DATABASE_URL not found in %s", envPath)
}

// RedactSecrets masks credentials in PostgreSQL URLs before logging.
func RedactSecrets(s string) string {
	return pgURLSecretRe.ReplaceAllString(s, "postgres://$1:***@")
}
