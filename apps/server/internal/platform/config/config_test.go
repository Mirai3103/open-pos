package config_test

import (
	"net/netip"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func validBaseConfig(env string) *config.Config {
	return &config.Config{
		BindHost:          "127.0.0.1",
		Port:              "8080",
		DatabaseURL:       "postgres://cafe_pos:secret@localhost:5432/cafe_pos?sslmode=disable",
		MediaDir:          "./data/media",
		Environment:       env,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
		ReadHeaderTimeout: 5 * time.Second,
	}
}

func TestConfigLoadDefaults(t *testing.T) {
	t.Run("development defaults are valid", func(t *testing.T) {
		t.Setenv("APP_ENV", "development")
		t.Setenv("BIND_HOST", "")
		t.Setenv("PORT", "")
		t.Setenv("DATABASE_URL", "")
		t.Setenv("CORS_ALLOWED_ORIGINS", "")
		t.Setenv("STAFF_LAN_URL", "")

		cfg, err := config.LoadFromEnv()
		require.NoError(t, err)
		assert.Equal(t, "127.0.0.1", cfg.BindHost)
		assert.Equal(t, "8080", cfg.Port)
		assert.NotEmpty(t, cfg.DatabaseURL)
		assert.Equal(t, []string{"*"}, cfg.CORSAllowedOrigins)
		assert.Empty(t, cfg.StaffLANURL)
	})

	t.Run("production requires explicit DATABASE_URL and defaults CORS to empty", func(t *testing.T) {
		t.Setenv("APP_ENV", "production")
		t.Setenv("DATABASE_URL", "")
		t.Setenv("CORS_ALLOWED_ORIGINS", "")

		_, err := config.LoadFromEnv()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "DATABASE_URL")

		t.Setenv("DATABASE_URL", "postgres://cafe_pos:prodpass@127.0.0.1:5432/cafe_pos?sslmode=disable")
		cfg, err := config.LoadFromEnv()
		require.NoError(t, err)
		assert.Equal(t, "127.0.0.1", cfg.BindHost)
		assert.Empty(t, cfg.CORSAllowedOrigins)
	})

	t.Run("production rejects wildcard CORS", func(t *testing.T) {
		t.Setenv("APP_ENV", "production")
		t.Setenv("DATABASE_URL", "postgres://cafe_pos:prodpass@127.0.0.1:5432/cafe_pos?sslmode=disable")
		t.Setenv("CORS_ALLOWED_ORIGINS", "*")

		_, err := config.LoadFromEnv()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "CORS_ALLOWED_ORIGINS")
	})

	t.Run("production accepts explicit CORS origins", func(t *testing.T) {
		t.Setenv("APP_ENV", "production")
		t.Setenv("DATABASE_URL", "postgres://cafe_pos:prodpass@127.0.0.1:5432/cafe_pos?sslmode=disable")
		t.Setenv("CORS_ALLOWED_ORIGINS", "http://192.168.1.50:8080, https://pos.local")

		cfg, err := config.LoadFromEnv()
		require.NoError(t, err)
		assert.Equal(t, []string{"http://192.168.1.50:8080", "https://pos.local"}, cfg.CORSAllowedOrigins)
	})
}

func TestConfigValidate(t *testing.T) {
	t.Run("invalid APP_ENV", func(t *testing.T) {
		cfg := validBaseConfig("staging")
		err := cfg.Validate()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "APP_ENV")
	})

	t.Run("invalid BIND_HOST", func(t *testing.T) {
		for _, bad := range []string{"", "not-an-ip", "http://127.0.0.1", "127.0.0.1:8080"} {
			cfg := validBaseConfig("production")
			cfg.BindHost = bad
			err := cfg.Validate()
			require.Error(t, err, "host=%q", bad)
			assert.Contains(t, err.Error(), "BIND_HOST")
		}
	})

	t.Run("valid BIND_HOST values", func(t *testing.T) {
		for _, good := range []string{"127.0.0.1", "0.0.0.0", "192.168.1.50", "::1", "localhost"} {
			cfg := validBaseConfig("production")
			cfg.BindHost = good
			require.NoError(t, cfg.Validate(), "host=%q", good)
		}
	})

	t.Run("invalid port", func(t *testing.T) {
		for _, bad := range []string{"invalid-port", "0", "70000"} {
			cfg := validBaseConfig("development")
			cfg.Port = bad
			err := cfg.Validate()
			require.Error(t, err)
			assert.Contains(t, err.Error(), "PORT")
		}
	})

	t.Run("invalid media dir", func(t *testing.T) {
		cfg := validBaseConfig("development")
		cfg.MediaDir = " "
		err := cfg.Validate()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "MEDIA_DIR")
	})

	t.Run("STAFF_LAN_URL validation and normalization", func(t *testing.T) {
		validCases := map[string]string{
			"http://192.168.1.50:8080":        "http://192.168.1.50:8080",
			"http://192.168.1.50:8080/":       "http://192.168.1.50:8080",
			"  https://pos.cafe.lan:8443/// ": "https://pos.cafe.lan:8443",
		}
		for in, want := range validCases {
			got, err := config.NormalizeStaffLANURL(in)
			require.NoError(t, err, "in=%q", in)
			assert.Equal(t, want, got)
		}

		invalidCases := []string{
			"192.168.1.50:8080",
			"ftp://192.168.1.50:8080",
			"http://user:pass@192.168.1.50:8080",
			"http://192.168.1.50:8080?token=abc",
			"http://192.168.1.50:8080#pin=1234",
			"http://",
			"http://:8080",
		}
		for _, bad := range invalidCases {
			_, err := config.NormalizeStaffLANURL(bad)
			require.Error(t, err, "expected error for %q", bad)
		}
	})

	t.Run("CORS_ALLOWED_ORIGINS validation across environments", func(t *testing.T) {
		for _, env := range []string{"development", "test"} {
			cfg := validBaseConfig(env)
			cfg.CORSAllowedOrigins = []string{"*"}
			require.NoError(t, cfg.Validate(), "wildcard should be allowed in %s", env)
		}

		invalidOrigins := []string{
			"not-a-url",
			"ftp://pos.local",
			"http://",
			"http://:8080",
			"http://user:pass@pos.local:8080",
			"http://pos.local:8080/",
			"http://pos.local:8080/app",
			"http://pos.local:8080?foo=bar",
			"http://pos.local:8080?",
			"http://pos.local:8080#frag",
		}
		for _, env := range []string{"development", "test", "production"} {
			for _, bad := range invalidOrigins {
				cfg := validBaseConfig(env)
				cfg.CORSAllowedOrigins = []string{bad}
				err := cfg.Validate()
				require.Error(t, err, "expected error for env=%s origin=%q", env, bad)
				assert.Contains(t, err.Error(), "CORS_ALLOWED_ORIGINS")
			}
		}

		for _, env := range []string{"development", "test", "production"} {
			cfg := validBaseConfig(env)
			cfg.CORSAllowedOrigins = []string{"http://192.168.1.50:8080", "https://pos.local"}
			require.NoError(t, cfg.Validate(), "valid origins should be allowed in %s", env)
		}
	})
}

func TestLoadDotEnvCandidates(t *testing.T) {
	dir := t.TempDir()
	envPath := filepath.Join(dir, ".env")
	require.NoError(t, os.WriteFile(envPath, []byte("BIND_HOST=192.168.1.99\nSTAFF_LAN_URL=http://192.168.1.99:8080/\n"), 0o600))

	t.Setenv("BIND_HOST", "")
	t.Setenv("STAFF_LAN_URL", "")
	t.Setenv("APP_ENV", "development")

	// Unset so godotenv can populate them for this subtest.
	require.NoError(t, os.Unsetenv("BIND_HOST"))
	require.NoError(t, os.Unsetenv("STAFF_LAN_URL"))

	config.LoadDotEnvFiles(filepath.Join(dir, "missing.env"), envPath)
	cfg, err := config.LoadFromEnv()
	require.NoError(t, err)
	assert.Equal(t, "192.168.1.99", cfg.BindHost)
	assert.Equal(t, "http://192.168.1.99:8080", cfg.StaffLANURL)
}

func TestTrustedProxies(t *testing.T) {
	load := func(t *testing.T, raw string) (*config.Config, error) {
		t.Helper()
		t.Setenv("APP_ENV", "development")
		t.Setenv("TRUSTED_PROXIES", raw)
		return config.LoadFromEnv()
	}

	t.Run("nothing is trusted by default", func(t *testing.T) {
		cfg, err := load(t, "")
		require.NoError(t, err)
		assert.Empty(t, cfg.TrustedProxies)
	})

	t.Run("addresses and ranges", func(t *testing.T) {
		cfg, err := load(t, " 127.0.0.1, ::1 ,172.18.0.5/16,")
		require.NoError(t, err)
		assert.Equal(t, []netip.Prefix{
			netip.MustParsePrefix("127.0.0.1/32"),
			netip.MustParsePrefix("::1/128"),
			netip.MustParsePrefix("172.18.0.0/16"),
		}, cfg.TrustedProxies)
	})

	for _, raw := range []string{"proxy.local", "127.0.0.1/40", "0.0.0.0/0", "::/0"} {
		t.Run("rejects "+raw, func(t *testing.T) {
			_, err := load(t, raw)
			require.ErrorContains(t, err, "TRUSTED_PROXIES")
		})
	}
}
