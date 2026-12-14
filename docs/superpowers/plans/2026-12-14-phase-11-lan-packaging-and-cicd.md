# Phase 11: LAN Serving, Single-Binary Packaging, Windows Desktop Setup & CI/CD Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Package Open POS as a hardened single-binary LAN server (`open-pos` for Windows amd64 and Linux amd64/arm64) with Local Access QR and connection-lost guard, upgrade the Windows Wails desktop app (`pos-desktop`) with first-run server setup and runtime server switching, and ship an automated GitHub Actions CI/CD release pipeline with production smoke tests.

**Architecture:** `apps/server` enforces explicit `BIND_HOST` + `PORT`, production-safe defaults (no wildcard CORS, no Swagger in prod, explicit `DATABASE_URL`), build-injected version metadata (`buildinfo`), and `GET /api/v1/system/local-access` for the Local Access QR. `apps/desktop` persists the LAN server URL in `%APPDATA%\Open POS\config.json`, swaps an `atomic.Pointer`-backed reverse proxy live, and exposes local `/_desktop/*` endpoints so `apps/web` stays 100% standard React without Wails JS bindings. GitHub Actions builds the SPAs once, cross-compiles all 3 server targets, gates releases on `scripts/prod-smoke-test.ts`, builds the Windows NSIS installer, and publishes archives + installer + `SHA256SUMS.txt` on `v*` tags.

**Tech Stack:** Go 1.27 (Echo v4, `net/http/httputil`, `net/netip`, `sync/atomic`, Wails v3), React 19 + TypeScript + TanStack Router/Query + Zustand + `qrcode.react` + Bun, GitHub Actions, NSIS (`makensis`), PostgreSQL 18.

**Spec:** [`docs/superpowers/specs/2026-12-14-phase-11-lan-packaging-and-cicd-design.md`](../specs/2026-12-14-phase-11-lan-packaging-and-cicd-design.md)

## Global Constraints

- **Go toolchain:** Go 1.27 (`go.work` includes `./apps/desktop` and `./apps/server`). Pure Go (`CGO_ENABLED=0`) for all server cross-compiles and Windows desktop builds.
- **No raw Tailwind palette classes in `apps/web`:** `apps/web/src/lib/no-raw-palette.test.ts` fails if raw color utilities (e.g., `bg-red-500`, `text-green-600`) are used. Always use semantic tokens (`bg-destructive`, `text-destructive`, `text-success`, `bg-warning-soft`, `text-warning`, `bg-muted`, `border-border`, `text-foreground`, `text-muted-foreground`).
- **No offline mutation queue:** `apps/web/src/lib/query-client.ts` keeps `mutations: { retry: 0 }` and persists no queued writes.
- **Local Access QR rule (`CONTEXT.md`):** `STAFF_LAN_URL` must be an `http://` or `https://` URL with host only — no userinfo, no query string, no fragment; carries zero tokens or credentials.
- **Health privacy rule:** `GET /health` never exposes raw DB errors, DSNs, credentials, or protected business data.
- **Windows version metadata:** `VIProductVersion` in `apps/desktop/build/windows/nsis/project.nsi` appends `.0` to `INFO_PRODUCTVERSION`, so `info.json` and `INFO_PRODUCTVERSION` must be strictly 3-part numeric `MAJOR.MINOR.PATCH` (e.g., `1.2.3`), while `main.appVersion`, `VITE_APP_BUILD`, and filenames retain the full tag (e.g., `v1.2.3-rc.1`).
- **Hardware budget (ADR-076):** Applies to full `open-pos` single binary with embedded SPAs on an already-migrated PostgreSQL 18 database: `< 30 MB` RSS in all environments, `< 50 ms` cold start with `--strict-budget` on target hardware (`< 500 ms` default CI runner ceiling).
- **Windows PowerShell note:** When running shell commands on Windows locally, use `;` rather than `&&` if in Windows PowerShell 5.1.

---

## File Structure

- **Server (`apps/server`):**
  - `internal/platform/buildinfo/buildinfo.go` — ldflags-injected `Version`, `Commit`, `BuildTime` + `Summary()`
  - `internal/platform/config/config.go` & `config_test.go` — `BIND_HOST`, `APP_ENV`, `STAFF_LAN_URL`, production validation, `.env` lookup in CWD then executable dir
  - `internal/platform/system/local_access.go` & `local_access_test.go` — `GET /api/v1/system/local-access` handler + Swagger annotations
  - `internal/webui/handler.go` & `handler_test.go` — exclude `/_desktop` and `/_desktop/*` from SPA fallback
  - `cmd/api/main.go` — `--version` flag, `net.JoinHostPort`, conditional CORS/Swagger, `/health` with `version`, register `system` routes
- **Desktop (`apps/desktop`):**
  - `config.go` & `config_test.go` — `%APPDATA%\Open POS\config.json` atomic load/save, `OPENPOS_SERVER_URL` precedence, `NormalizeServerURL`
  - `routes.go` & `routes_test.go` — `DynamicProxy` (`atomic.Pointer`), `desktopConfigMiddleware` (`GET /_desktop/config`, `POST /_desktop/test`, `PUT /_desktop/config`), `spaFallback` excluding `/_desktop`
  - `main.go` — `var appVersion = "dev"`, wire `ConfigStore` + `DynamicProxy` + middleware
  - `build/windows/Taskfile.yml` — pass `APP_VERSION` ldflag and `-DINFO_PRODUCTVERSION` to `makensis`
- **Web (`apps/web`):**
  - `src/lib/desktop-config.ts` & `desktop-config.test.ts` — detect `/_desktop/config`, normalize input URL, call `POST /_desktop/test` & `PUT /_desktop/config`
  - `src/stores/use-desktop-store.ts` — Zustand store holding `isDesktop`, `serverUrl`, `lockedByEnv`, `appVersion`, `changeDialogOpen`
  - `src/stores/use-connection-store.ts` & `use-connection-store.test.ts` — tracks online/server health state & immediate probe trigger
  - `src/lib/guards.ts` — export `resetSessionHydration()` for clean re-hydration after switching Desktop server URL
  - `src/lib/api-client.ts` — notify `useConnectionStore` on network/`502`/`503` errors
  - `src/features/desktop/components/server-url-form.tsx`, `desktop-server-setup.tsx`, `change-server-dialog.tsx` — first-run setup & Settings change dialog
  - `src/components/connection-banner.tsx` — non-dismissible offline/unreachable banner with Retry (+ Change Server button in Desktop)
  - `src/features/settings/components/local-access-qr-section.tsx` — Local Access QR card with Copy & Print
  - `src/features/settings/components/settings-view.tsx` — integrate Local Access QR, server version from `/health`, Desktop server row & version-mismatch notice
  - `src/routes/__root.tsx` — run `loadDesktopConfig()` before `hydrateSession()`, gate unconfigured Desktop, mount `ConnectionBanner` & `ChangeServerDialog`
- **Scripts, CI/CD & Docs:**
  - `scripts/prod-smoke-test.ts` — reusable production binary smoke test + cold-start & RSS check
  - `scripts/stamp-desktop-version.ts` & `scripts/stamp-desktop-version.test.ts` — extract `MAJOR.MINOR.PATCH` and stamp `apps/desktop/build/windows/info.json`
  - `Taskfile.yml`, `apps/server/Taskfile.yml` — ldflags in `build`, add `smoke` task
  - `.github/workflows/ci.yml` — add `frontend`, `desktop`, `smoke` jobs
  - `.github/workflows/release.yml` — unified release DAG (`frontend` → `server-build` matrix + `smoke-test` + `desktop-windows` NSIS → `publish` GitHub Release + `SHA256SUMS.txt`)
  - `deploy/docker-compose.prod.yml`, `deploy/.env.prod.example`, `deploy/release/.env.example`, `deploy/release/README.txt`, `docs/operations/deployment.md`, `spec/decisions.md`, `ROADMAP.md`, `docs/backlog/phase-11-clients-over-lan-and-single-binary.md`

---

### Task 1: Server Build Identity (`buildinfo`) and Hardened LAN Configuration (`config`)

**Files:**
- Create: `apps/server/internal/platform/buildinfo/buildinfo.go`
- Modify: `apps/server/internal/platform/config/config.go:1-108`
- Modify: `apps/server/internal/platform/config/config_test.go:1-63`

**Interfaces:**
- Consumes: standard library (`net/netip`, `net/url`, `os`, `path/filepath`, `strings`) + `github.com/joho/godotenv`
- Produces:
  - `buildinfo.Version`, `buildinfo.Commit`, `buildinfo.BuildTime` (`string`), `buildinfo.Summary() string`
  - `config.Config` fields: `BindHost string`, `Port string`, `DatabaseURL string`, `MediaDir string`, `Environment string`, `CORSAllowedOrigins []string`, `StaffLANURL string`, timeouts
  - `config.Load() (*Config, error)`, `config.LoadFromEnv() (*Config, error)` (for deterministic tests without `.env` side effects), `config.NormalizeStaffLANURL(raw string) (string, error)`

- [ ] **Step 1: Write failing tests in `apps/server/internal/platform/config/config_test.go`**

Replace `apps/server/internal/platform/config/config_test.go` with comprehensive unit tests covering `BIND_HOST`, `APP_ENV`, production `DATABASE_URL` & `CORS_ALLOWED_ORIGINS` guards, `STAFF_LAN_URL` validation/normalization, and `.env` fallback:

```go
package config_test

import (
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
			"http://192.168.1.50:8080":       "http://192.168.1.50:8080",
			"http://192.168.1.50:8080/":      "http://192.168.1.50:8080",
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
		}
		for _, bad := range invalidCases {
			_, err := config.NormalizeStaffLANURL(bad)
			require.Error(t, err, "expected error for %q", bad)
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
```

- [ ] **Step 2: Run config tests to verify they fail**

Run from `apps/server`: `go test -v ./internal/platform/config/...`
Expected: FAIL with undefined `LoadFromEnv`, `BindHost`, `StaffLANURL`, `NormalizeStaffLANURL`, `LoadDotEnvFiles`.

- [ ] **Step 3: Create `apps/server/internal/platform/buildinfo/buildinfo.go` and update `apps/server/internal/platform/config/config.go`**

Create `apps/server/internal/platform/buildinfo/buildinfo.go`:

```go
package buildinfo

import "fmt"

// Injected at build time via -ldflags "-X .../buildinfo.<Field>=...".
var (
	Version   = "dev"
	Commit    = "unknown"
	BuildTime = "unknown"
)

// Summary returns the human-readable single-line build identity for CLI --version.
func Summary() string {
	return fmt.Sprintf("open-pos %s (commit %s, built %s)", Version, Commit, BuildTime)
}
```

Replace `apps/server/internal/platform/config/config.go`:

```go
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

const defaultDevDatabaseURL = "postgres://cafe_pos:cafe_pos_dev@localhost:5432/cafe_pos?sslmode=disable"

type Config struct {
	BindHost           string
	Port               string
	DatabaseURL        string
	MediaDir           string
	Environment        string
	CORSAllowedOrigins []string
	StaffLANURL        string
	ReadTimeout        time.Duration
	WriteTimeout       time.Duration
	IdleTimeout        time.Duration
	ReadHeaderTimeout  time.Duration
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

	cfg := &Config{
		BindHost:           strings.TrimSpace(getEnv("BIND_HOST", "127.0.0.1")),
		Port:               strings.TrimSpace(getEnv("PORT", "8080")),
		DatabaseURL:        strings.TrimSpace(getEnv("DATABASE_URL", defaultDB)),
		MediaDir:           strings.TrimSpace(getEnv("MEDIA_DIR", "./data/media")),
		Environment:        env,
		CORSAllowedOrigins: corsOrigins,
		StaffLANURL:        staffURL,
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
	if u.Host == "" {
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

	if c.Environment == "production" {
		for _, origin := range c.CORSAllowedOrigins {
			if origin == "*" {
				return fmt.Errorf("CORS_ALLOWED_ORIGINS must not contain '*' in production")
			}
			u, parseErr := url.Parse(origin)
			if parseErr != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
				return fmt.Errorf("CORS_ALLOWED_ORIGINS contains invalid origin %q", origin)
			}
		}
	}

	if c.StaffLANURL != "" {
		normalized, err := NormalizeStaffLANURL(c.StaffLANURL)
		if err != nil {
			return err
		}
		c.StaffLANURL = normalized
	}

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
```

- [ ] **Step 4: Run unit tests to verify they pass**

Run from `apps/server`: `go test -v -race ./internal/platform/config/... ./internal/platform/buildinfo/...`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add apps/server/internal/platform/buildinfo/buildinfo.go apps/server/internal/platform/config/config.go apps/server/internal/platform/config/config_test.go
git commit -m "feat(server): add buildinfo metadata and hardened LAN config validation"
```

---

### Task 2: Local Access Endpoint, Hardened `/health`, Prod Swagger Gate, `--version` & `/_desktop` SPA Exclusion

**Files:**
- Create: `apps/server/internal/platform/system/local_access.go`
- Create: `apps/server/internal/platform/system/local_access_test.go`
- Modify: `apps/server/internal/webui/handler.go:30-39`
- Modify: `apps/server/internal/webui/handler_test.go:157-186`
- Modify: `apps/server/cmd/api/main.go:1-265`
- Regenerate: `apps/server/api/openapi/*` and `apps/web/src/api/generated/*`

**Interfaces:**
- Consumes: `buildinfo.Version`, `buildinfo.Summary()`, `config.Config.BindHost`, `config.Config.StaffLANURL`, `config.Config.CORSAllowedOrigins`, `auth.Middleware.RequireAuth()`
- Produces:
  - `GET /health` JSON: `{ "status": "healthy"|"unhealthy", "database": "up"|"down", "version": "<buildinfo.Version>", "time": "<rfc3339>" }`
  - `GET /api/v1/system/local-access` JSON (authenticated, any role): `{ "configured": bool, "url": string }`
  - `open-pos --version` stdout + exit 0
  - `GET /_desktop` and `GET /_desktop/*` return `404` on `apps/server`
  - Orval generated React Query hook `useGetSystemLocalAccess` in `apps/web/src/api/generated/`

- [ ] **Step 1: Write failing tests for `internal/platform/system` and `internal/webui`**

Create `apps/server/internal/platform/system/local_access_test.go`:

```go
package system_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/system"
	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLocalAccessHandler(t *testing.T) {
	t.Run("returns configured true with URL when set", func(t *testing.T) {
		e := echo.New()
		h := system.NewLocalAccessHandler("http://192.168.1.50:8080")
		e.GET("/api/v1/system/local-access", h.HandleHTTP)

		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/system/local-access", nil))

		require.Equal(t, http.StatusOK, rec.Code)
		var resp system.LocalAccessResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.True(t, resp.Configured)
		assert.Equal(t, "http://192.168.1.50:8080", resp.URL)
	})

	t.Run("returns configured false with empty URL when unset", func(t *testing.T) {
		e := echo.New()
		h := system.NewLocalAccessHandler("")
		e.GET("/api/v1/system/local-access", h.HandleHTTP)

		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/system/local-access", nil))

		require.Equal(t, http.StatusOK, rec.Code)
		var resp system.LocalAccessResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.False(t, resp.Configured)
		assert.Empty(t, resp.URL)
	})
}
```

Add `TestSPAHandlerLeavesDesktopAlone` to `apps/server/internal/webui/handler_test.go`:

```go
func TestSPAHandlerLeavesDesktopAlone(t *testing.T) {
	e := setupTestEcho(t, fstest.MapFS{"index.html": {Data: []byte("<html>pos-spa</html>")}})

	for _, p := range []string{"/_desktop", "/_desktop/", "/_desktop/config", "/_desktop/test"} {
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
		assert.Equal(t, http.StatusNotFound, rec.Code, "path: %s", p)
		assert.NotContains(t, rec.Body.String(), "pos-spa", "path: %s", p)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run from `apps/server`: `go test -v ./internal/platform/system/... ./internal/webui/...`
Expected: FAIL (`system` package missing, `TestSPAHandlerLeavesDesktopAlone` receives `200` with `pos-spa`).

- [ ] **Step 3: Implement `local_access.go`, update `webui/handler.go`, and update `cmd/api/main.go`**

Create `apps/server/internal/platform/system/local_access.go`:

```go
package system

import (
	"net/http"
	"strings"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/labstack/echo/v4"
)

// LocalAccessResponse reports the server's configured stable staff-LAN URL for
// rendering the Local Access QR. It never contains credentials or tokens.
type LocalAccessResponse struct {
	Configured bool   `json:"configured"`
	URL        string `json:"url"`
}

// LocalAccessHandler serves the configured staff-LAN URL to signed-in staff.
type LocalAccessHandler struct {
	staffLANURL string
}

func NewLocalAccessHandler(staffLANURL string) *LocalAccessHandler {
	return &LocalAccessHandler{staffLANURL: strings.TrimSpace(staffLANURL)}
}

// RegisterRoutes mounts /system/local-access for any authenticated staff member.
func RegisterRoutes(v1 *echo.Group, authn *auth.Middleware, staffLANURL string) {
	h := NewLocalAccessHandler(staffLANURL)
	v1.GET("/system/local-access", h.HandleHTTP, authn.RequireAuth())
}

// HandleHTTP godoc
// @Summary Get configured Local Access QR URL
// @Description Returns the configured stable staff-LAN URL for the Local Access QR without any credential or token.
// @Tags system
// @Produce json
// @Security BearerAuth
// @Success 200 {object} LocalAccessResponse
// @Failure 401 {object} response.ErrorResponse
// @Router /system/local-access [get]
func (h *LocalAccessHandler) HandleHTTP(c echo.Context) error {
	return c.JSON(http.StatusOK, LocalAccessResponse{
		Configured: h.staffLANURL != "",
		URL:        h.staffLANURL,
	})
}
```

Update `apps/server/internal/webui/handler.go` lines 30-38 to also exclude `/_desktop` and `/_desktop/*`:

```go
		// Never handle API, Swagger, media, guest SPA, desktop probe, or health check routes in SPA handler
		if strings.HasPrefix(reqPath, "/api") ||
			strings.HasPrefix(reqPath, "/swagger") ||
			strings.HasPrefix(reqPath, "/media") ||
			reqPath == "/guest" ||
			strings.HasPrefix(reqPath, "/guest/") ||
			reqPath == "/_desktop" ||
			strings.HasPrefix(reqPath, "/_desktop/") ||
			reqPath == "/health" {
			return echo.ErrNotFound
		}
```

Update `apps/server/cmd/api/main.go`:
1. Import `"flag"`, `"net"`, `"github.com/Mirai3103/open-pos/apps/server/internal/platform/buildinfo"`, and `"github.com/Mirai3103/open-pos/apps/server/internal/platform/system"`.
2. At top of `main()`, parse `--version`:
```go
	showVersion := flag.Bool("version", false, "print build version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println(buildinfo.Summary())
		return
	}
```
3. In `run(ctx)`:
   - Log startup with `version`, `commit`, `env`, `bind_addr` (`net.JoinHostPort(cfg.BindHost, cfg.Port)`), `staff_lan_configured` (`cfg.StaffLANURL != ""`).
   - Mount CORS middleware **only** when `len(cfg.CORSAllowedOrigins) > 0`.
   - Include `"version": buildinfo.Version` in both `503` and `200` JSON responses of `GET /health`.
   - Mount `e.GET("/swagger/*", echoSwagger.WrapHandler)` **only** when `cfg.Environment != "production"`.
   - Call `system.RegisterRoutes(v1, authSlices.Middleware, cfg.StaffLANURL)`.
   - Start Echo with `addr := net.JoinHostPort(cfg.BindHost, cfg.Port)`.

- [ ] **Step 4: Run server tests and regenerate Swagger + Orval client**

Run from repo root:
- `task server:test`
- `task server:swagger`
- `task web:codegen`
- `task web:lint`

Expected: All Go tests pass, Swagger includes `/system/local-access`, Orval generates `useGetSystemLocalAccess`, web lint passes.

- [ ] **Step 5: Commit**

```bash
git add apps/server/internal/platform/system/ apps/server/internal/webui/ apps/server/cmd/api/main.go apps/server/api/openapi/ apps/web/src/api/generated/
git commit -m "feat(server): add local-access endpoint, versioned health, prod hardening, and --version"
```

---

### Task 3: Desktop Persistent Config Store (`config.go`) & Dynamic Reverse Proxy + `/_desktop/*` Middleware (`routes.go`, `main.go`)

**Files:**
- Create: `apps/desktop/config.go`
- Create: `apps/desktop/config_test.go`
- Modify: `apps/desktop/routes.go:1-64`
- Modify: `apps/desktop/routes_test.go:1-76`
- Modify: `apps/desktop/main.go:1-59`

**Interfaces:**
- Consumes: `os.UserConfigDir`, `OPENPOS_SERVER_URL` env var, server `GET /health` JSON (`{ status, database, version }`)
- Produces:
  - `ConfigStore` (`Load() (ConfigState, error)`, `SaveServerURL(raw string) (ConfigState, error)`)
  - `NormalizeServerURL(raw string) (*url.URL, string, error)`
  - `DynamicProxy` (`NewDynamicProxy(initial *url.URL) *DynamicProxy`, `SetTarget(u *url.URL)`, `Target() *url.URL`, `Middleware() application.Middleware`)
  - `desktopConfigMiddleware(store *ConfigStore, proxy *DynamicProxy, version string, client *http.Client) application.Middleware`
  - HTTP contract:
    - `GET /_desktop/config` → `{ "isDesktop": true, "serverUrl": string|null, "lockedByEnv": bool, "appVersion": string }`
    - `POST /_desktop/test` (`{ "serverUrl": string }`) → `{ "ok": bool, "status"?: string, "database"?: string, "version"?: string, "error"?: string }`
    - `PUT /_desktop/config` (`{ "serverUrl": string }`) → `200` updated config JSON or `409` if `lockedByEnv` or `400` on invalid URL

- [ ] **Step 1: Write failing tests in `apps/desktop/config_test.go` and extend `apps/desktop/routes_test.go`**

Create `apps/desktop/config_test.go`:

```go
package main

import (
	"path/filepath"
	"testing"
)

func TestNormalizeServerURL(t *testing.T) {
	valid := map[string]string{
		"http://192.168.1.50:8080":    "http://192.168.1.50:8080",
		"http://192.168.1.50:8080/":   "http://192.168.1.50:8080",
		" https://pos.local:8443/// ": "https://pos.local:8443",
	}
	for in, want := range valid {
		_, got, err := NormalizeServerURL(in)
		if err != nil {
			t.Fatalf("NormalizeServerURL(%q) unexpected error: %v", in, err)
		}
		if got != want {
			t.Errorf("NormalizeServerURL(%q) = %q, want %q", in, got, want)
		}
	}

	invalid := []string{
		"",
		"192.168.1.50:8080",
		"ftp://192.168.1.50:8080",
		"http://user:pass@192.168.1.50:8080",
		"http://192.168.1.50:8080?x=1",
		"http://192.168.1.50:8080#frag",
		"http://",
	}
	for _, in := range invalid {
		if _, _, err := NormalizeServerURL(in); err == nil {
			t.Errorf("NormalizeServerURL(%q) expected error, got nil", in)
		}
	}
}

func TestConfigStoreLoadSaveAndEnvPrecedence(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "Open POS", "config.json")

	// Unconfigured initially
	store := NewConfigStore(cfgPath, "")
	st, err := store.Load()
	if err != nil {
		t.Fatalf("Load unconfigured: %v", err)
	}
	if st.ServerURL != "" || st.LockedByEnv {
		t.Fatalf("expected empty unlocked state, got %+v", st)
	}

	// Save persists atomically and reloads
	saved, err := store.SaveServerURL("http://192.168.1.50:8080/")
	if err != nil {
		t.Fatalf("SaveServerURL: %v", err)
	}
	if saved.ServerURL != "http://192.168.1.50:8080" {
		t.Fatalf("saved.ServerURL = %q", saved.ServerURL)
	}

	reloaded, err := NewConfigStore(cfgPath, "").Load()
	if err != nil {
		t.Fatalf("Reload: %v", err)
	}
	if reloaded.ServerURL != "http://192.168.1.50:8080" {
		t.Fatalf("reloaded.ServerURL = %q", reloaded.ServerURL)
	}

	// Env override wins and locks saves
	envStore := NewConfigStore(cfgPath, "http://10.0.0.5:8080/")
	envState, err := envStore.Load()
	if err != nil {
		t.Fatalf("Load with env: %v", err)
	}
	if envState.ServerURL != "http://10.0.0.5:8080" || !envState.LockedByEnv {
		t.Fatalf("unexpected envState: %+v", envState)
	}
	if _, err := envStore.SaveServerURL("http://192.168.1.60:8080"); err != ErrLockedByEnv {
		t.Fatalf("expected ErrLockedByEnv, got %v", err)
	}
}
```

Replace `apps/desktop/routes_test.go` to test `DynamicProxy` (configured, unconfigured `503`, hot-swap target, unreachable `502`), `/_desktop/config` GET/PUT, `/_desktop/test` (healthy, unhealthy, non-POS HTML, unreachable), and `spaFallback` excluding `/_desktop`:

```go
package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"testing"
)

func okNext(body string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, body+" "+r.URL.Path)
	})
}

func doReq(t *testing.T, h http.Handler, method, target string, body string) *httptest.ResponseRecorder {
	t.Helper()
	var r io.Reader
	if body != "" {
		r = bytes.NewBufferString(body)
	}
	req := httptest.NewRequest(method, target, r)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestDynamicProxyForwardsAndSwaps(t *testing.T) {
	up1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "up1 "+r.URL.Path+"?"+r.URL.RawQuery)
	}))
	defer up1.Close()
	up2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "up2 "+r.URL.Path)
	}))
	defer up2.Close()

	// Unconfigured returns 503 JSON for server paths, passes UI routes to next
	p := NewDynamicProxy(nil)
	h := p.Middleware()(okNext("next"))

	rec := doReq(t, h, http.MethodGet, "/api/v1/tables", "")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("unconfigured status = %d, want 503", rec.Code)
	}
	if got := doReq(t, h, http.MethodGet, "/tables", "").Body.String(); got != "next /tables" {
		t.Fatalf("UI route = %q, want next /tables", got)
	}

	// Set target to up1
	u1, _ := url.Parse(up1.URL)
	p.SetTarget(u1)
	if got := doReq(t, h, http.MethodGet, "/api/v1/menu?x=1", "").Body.String(); got != "up1 /api/v1/menu?x=1" {
		t.Fatalf("up1 proxy = %q", got)
	}

	// Hot-swap to up2
	u2, _ := url.Parse(up2.URL)
	p.SetTarget(u2)
	if got := doReq(t, h, http.MethodGet, "/health", "").Body.String(); got != "up2 /health" {
		t.Fatalf("up2 proxy = %q", got)
	}
}

func TestDesktopConfigEndpoints(t *testing.T) {
	healthy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"status":"healthy","database":"up","version":"v1.2.0"}`)
			return
		}
		_, _ = io.WriteString(w, "ok "+r.URL.Path)
	}))
	defer healthy.Close()

	notPOS := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "<html>router login</html>")
	}))
	defer notPOS.Close()

	store := NewConfigStore(filepath.Join(t.TempDir(), "config.json"), "")
	proxy := NewDynamicProxy(nil)
	mw := desktopConfigMiddleware(store, proxy, "v1.2.0", healthy.Client())
	h := mw(proxy.Middleware()(okNext("next")))

	// 1. Initial GET returns serverUrl: null
	rec := doReq(t, h, http.MethodGet, "/_desktop/config", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET config status = %d", rec.Code)
	}
	var cfgResp desktopConfigResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &cfgResp); err != nil {
		t.Fatalf("unmarshal config: %v", err)
	}
	if !cfgResp.IsDesktop || cfgResp.ServerURL != nil || cfgResp.LockedByEnv || cfgResp.AppVersion != "v1.2.0" {
		t.Fatalf("unexpected initial config: %+v", cfgResp)
	}

	// 2. POST test against healthy POS server succeeds
	rec = doReq(t, h, http.MethodPost, "/_desktop/test", `{"serverUrl":"`+healthy.URL+`"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST test status = %d", rec.Code)
	}
	var testResp desktopTestResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &testResp)
	if !testResp.OK || testResp.Version != "v1.2.0" || testResp.Database != "up" {
		t.Fatalf("unexpected healthy test response: %+v", testResp)
	}

	// 3. POST test against non-POS HTML fails cleanly
	rec = doReq(t, h, http.MethodPost, "/_desktop/test", `{"serverUrl":"`+notPOS.URL+`"}`)
	_ = json.Unmarshal(rec.Body.Bytes(), &testResp)
	if testResp.OK || testResp.Error == "" {
		t.Fatalf("expected non-POS test failure, got %+v", testResp)
	}

	// 4. PUT config saves and activates proxy immediately
	rec = doReq(t, h, http.MethodPut, "/_desktop/config", `{"serverUrl":"`+healthy.URL+`"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT config status = %d body=%s", rec.Code, rec.Body.String())
	}
	if got := doReq(t, h, http.MethodGet, "/api/v1/ping", "").Body.String(); got != "ok /api/v1/ping" {
		t.Fatalf("proxy after PUT = %q, want ok /api/v1/ping", got)
	}
}

func TestSPAFallbackExcludesDesktop(t *testing.T) {
	h := spaFallback()(okNext("next"))

	cases := map[string]string{
		"/tables":          "next /",
		"/assets/a.js":     "next /assets/a.js",
		"/wails/runtime":   "next /wails/runtime",
		"/_desktop/config": "next /_desktop/config",
	}
	for in, want := range cases {
		if got := doReq(t, h, http.MethodGet, in, "").Body.String(); got != want {
			t.Errorf("%s: got %q, want %q", in, got, want)
		}
	}
}
```

- [ ] **Step 2: Run desktop tests to verify they fail**

Run from `apps/desktop`: `go test -v ./...`
Expected: FAIL with undefined `NormalizeServerURL`, `NewConfigStore`, `NewDynamicProxy`, `desktopConfigMiddleware`.

- [ ] **Step 3: Implement `apps/desktop/config.go`, update `apps/desktop/routes.go` and `apps/desktop/main.go`**

Create `apps/desktop/config.go`:

```go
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

var ErrLockedByEnv = errors.New("server URL is locked by OPENPOS_SERVER_URL environment variable")

type persistedConfig struct {
	ServerURL string `json:"serverUrl"`
}

type ConfigState struct {
	ServerURL   string
	LockedByEnv bool
}

type ConfigStore struct {
	mu          sync.Mutex
	filePath    string
	envOverride string
}

func DefaultConfigPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve user config dir: %w", err)
	}
	return filepath.Join(dir, "Open POS", "config.json"), nil
}

func NewConfigStore(filePath, envOverride string) *ConfigStore {
	return &ConfigStore{
		filePath:    filePath,
		envOverride: strings.TrimSpace(envOverride),
	}
}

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
	if u.Host == "" {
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
```

Replace `apps/desktop/routes.go`:

```go
package main

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"path"
	"strings"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

var serverPrefixes = []string{"/api", "/swagger", "/media", "/health"}

func isServerPath(p string) bool {
	for _, prefix := range serverPrefixes {
		if p == prefix || strings.HasPrefix(p, prefix+"/") {
			return true
		}
	}
	return false
}

type proxyState struct {
	target *url.URL
	proxy  *httputil.ReverseProxy
}

// DynamicProxy forwards server paths to an atomically swappable upstream URL.
type DynamicProxy struct {
	state atomic.Pointer[proxyState]
}

func NewDynamicProxy(initial *url.URL) *DynamicProxy {
	p := &DynamicProxy{}
	if initial != nil {
		p.SetTarget(initial)
	}
	return p
}

func (p *DynamicProxy) SetTarget(target *url.URL) {
	if target == nil {
		p.state.Store(nil)
		return
	}
	cloned := *target
	rp := &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(&cloned)
			r.Out.Host = cloned.Host
		},
		Transport: &http.Transport{
			Proxy: http.ProxyFromEnvironment,
			DialContext: (&net.Dialer{
				Timeout:   5 * time.Second,
				KeepAlive: 30 * time.Second,
			}).DialContext,
			ResponseHeaderTimeout: 15 * time.Second,
			IdleConnTimeout:       60 * time.Second,
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": "server_unreachable"})
		},
	}
	p.state.Store(&proxyState{target: &cloned, proxy: rp})
}

func (p *DynamicProxy) Middleware() application.Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if isServerPath(path.Clean("/" + r.URL.Path)) {
				st := p.state.Load()
				if st == nil {
					writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "server_not_configured"})
					return
				}
				st.proxy.ServeHTTP(w, r)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

type desktopConfigResponse struct {
	IsDesktop   bool    `json:"isDesktop"`
	ServerURL   *string `json:"serverUrl"`
	LockedByEnv bool    `json:"lockedByEnv"`
	AppVersion  string  `json:"appVersion"`
}

type desktopURLRequest struct {
	ServerURL string `json:"serverUrl"`
}

type desktopTestResponse struct {
	OK       bool   `json:"ok"`
	Status   string `json:"status,omitempty"`
	Database string `json:"database,omitempty"`
	Version  string `json:"version,omitempty"`
	Error    string `json:"error,omitempty"`
}

func desktopConfigMiddleware(store *ConfigStore, proxy *DynamicProxy, version string, httpClient *http.Client) application.Middleware {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 5 * time.Second}
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p := path.Clean("/" + r.URL.Path)
			switch p {
			case "/_desktop/config":
				handleDesktopConfig(w, r, store, proxy, version)
				return
			case "/_desktop/test":
				handleDesktopTest(w, r, httpClient)
				return
			}
			if p == "/_desktop" || strings.HasPrefix(p, "/_desktop/") {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "not_found"})
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func handleDesktopConfig(w http.ResponseWriter, r *http.Request, store *ConfigStore, proxy *DynamicProxy, version string) {
	switch r.Method {
	case http.MethodGet:
		st, err := store.Load()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, toConfigResponse(st, version))
	case http.MethodPut:
		var body desktopURLRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "dữ liệu không hợp lệ"})
			return
		}
		parsed, _, err := NormalizeServerURL(body.ServerURL)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		st, err := store.SaveServerURL(body.ServerURL)
		if err != nil {
			if errors.Is(err, ErrLockedByEnv) {
				writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		proxy.SetTarget(parsed)
		writeJSON(w, http.StatusOK, toConfigResponse(st, version))
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method_not_allowed"})
	}
}

func handleDesktopTest(w http.ResponseWriter, r *http.Request, client *http.Client) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method_not_allowed"})
		return
	}
	var body desktopURLRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusOK, desktopTestResponse{OK: false, Error: "Dữ liệu yêu cầu không hợp lệ."})
		return
	}
	_, normalized, err := NormalizeServerURL(body.ServerURL)
	if err != nil {
		writeJSON(w, http.StatusOK, desktopTestResponse{OK: false, Error: err.Error()})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, normalized+"/health", nil)
	if err != nil {
		writeJSON(w, http.StatusOK, desktopTestResponse{OK: false, Error: "Không thể tạo yêu cầu kiểm tra."})
		return
	}
	resp, err := client.Do(req)
	if err != nil {
		writeJSON(w, http.StatusOK, desktopTestResponse{OK: false, Error: "Không thể kết nối tới địa chỉ này. Kiểm tra lại IP, cổng và mạng LAN."})
		return
	}
	defer func() { _ = resp.Body.Close() }()

	var health struct {
		Status   string `json:"status"`
		Database string `json:"database"`
		Version  string `json:"version"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&health); err != nil || (health.Status != "healthy" && health.Status != "unhealthy") {
		writeJSON(w, http.StatusOK, desktopTestResponse{OK: false, Error: "Địa chỉ này không phản hồi như máy chủ Open POS."})
		return
	}
	if resp.StatusCode != http.StatusOK || health.Status != "healthy" {
		writeJSON(w, http.StatusOK, desktopTestResponse{
			OK:       false,
			Status:   health.Status,
			Database: health.Database,
			Version:  health.Version,
			Error:    "Máy chủ Open POS phản hồi nhưng đang mất kết nối cơ sở dữ liệu.",
		})
		return
	}
	writeJSON(w, http.StatusOK, desktopTestResponse{
		OK:       true,
		Status:   health.Status,
		Database: health.Database,
		Version:  health.Version,
	})
}

func toConfigResponse(st ConfigState, version string) desktopConfigResponse {
	var u *string
	if st.ServerURL != "" {
		v := st.ServerURL
		u = &v
	}
	return desktopConfigResponse{
		IsDesktop:   true,
		ServerURL:   u,
		LockedByEnv: st.LockedByEnv,
		AppVersion:  version,
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func spaFallback() application.Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p := path.Clean("/" + r.URL.Path)
			if (r.Method == http.MethodGet || r.Method == http.MethodHead) &&
				path.Ext(p) == "" &&
				!strings.HasPrefix(p, "/wails") &&
				p != "/_desktop" &&
				!strings.HasPrefix(p, "/_desktop/") {
				r = r.Clone(r.Context())
				r.URL.Path = "/"
			}
			next.ServeHTTP(w, r)
		})
	}
}
```

Replace `apps/desktop/main.go`:

```go
package main

import (
	"embed"
	"log"
	"net/http"
	"net/url"
	"os"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed all:frontend/dist
var assets embed.FS

// appVersion is injected at build time via -ldflags="-X main.appVersion=<version>".
var appVersion = "dev"

func main() {
	cfgPath, err := DefaultConfigPath()
	if err != nil {
		log.Fatalf("resolve desktop config path: %v", err)
	}

	store := NewConfigStore(cfgPath, os.Getenv("OPENPOS_SERVER_URL"))
	state, err := store.Load()
	if err != nil {
		log.Fatalf("load desktop config: %v", err)
	}

	var initialTarget *url.URL
	if state.ServerURL != "" {
		parsed, _, parseErr := NormalizeServerURL(state.ServerURL)
		if parseErr != nil {
			log.Fatalf("invalid server URL %q: %v", state.ServerURL, parseErr)
		}
		initialTarget = parsed
	}

	proxy := NewDynamicProxy(initialTarget)
	probeClient := &http.Client{Timeout: 5 * time.Second}

	app := application.New(application.Options{
		Name:        "Open POS",
		Description: "Open POS desktop app",
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
			Middleware: application.ChainMiddleware(
				desktopConfigMiddleware(store, proxy, appVersion, probeClient),
				proxy.Middleware(),
				spaFallback(),
			),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:  "Open POS",
		Width:  1280,
		Height: 800,
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 50,
			Backdrop:                application.MacBackdropTranslucent,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
		URL: "/",
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
```

- [ ] **Step 4: Run desktop tests and build check**

Run from `apps/desktop`:
- `go test -v -race ./...`
- `go build -o bin/pos-desktop.exe .` (on Windows)

Expected: All tests PASS and binary compiles cleanly.

- [ ] **Step 5: Commit**

```bash
git add apps/desktop/config.go apps/desktop/config_test.go apps/desktop/routes.go apps/desktop/routes_test.go apps/desktop/main.go
git commit -m "feat(desktop): add persistent server URL config, /_desktop endpoints, and dynamic proxy"
```

---

### Task 4: Shared Web Desktop Integration (First-Run Setup, Settings Server Editor & Version Mismatch Notice)

**Files:**
- Create: `apps/web/src/lib/desktop-config.ts`
- Create: `apps/web/src/lib/desktop-config.test.ts`
- Create: `apps/web/src/stores/use-desktop-store.ts`
- Modify: `apps/web/src/lib/guards.ts:1-25`
- Create: `apps/web/src/features/desktop/components/server-url-form.tsx`
- Create: `apps/web/src/features/desktop/components/desktop-server-setup.tsx`
- Create: `apps/web/src/features/desktop/components/change-server-dialog.tsx`
- Modify: `apps/web/src/routes/__root.tsx:1-44`

**Interfaces:**
- Consumes: `/_desktop/config`, `/_desktop/test` from Task 3; `useSessionStore`, `queryClient`, `resetSessionHydration()`
- Produces:
  - `normalizeServerUrlInput(raw: string): string`
  - `fetchDesktopConfig()`, `testDesktopServerUrl(url)`, `saveDesktopServerUrl(url)`
  - `useDesktopStore`: `{ loaded, isDesktop, serverUrl, lockedByEnv, appVersion, changeDialogOpen, setConfig, openChangeDialog, closeChangeDialog }`
  - `DesktopServerSetup` (full-page gate when `isDesktop && !serverUrl`), `ChangeServerDialog` (reusable modal opened from `/settings` or `ConnectionBanner`)

- [ ] **Step 1: Write failing unit tests in `apps/web/src/lib/desktop-config.test.ts`**

```ts
import { describe, expect, it } from "bun:test";
import { normalizeServerUrlInput, parseDesktopConfigResponse } from "./desktop-config";

describe("normalizeServerUrlInput", () => {
  it("prepends http:// when scheme is omitted and trims trailing slash", () => {
    expect(normalizeServerUrlInput("192.168.1.50:8080/")).toBe("http://192.168.1.50:8080");
    expect(normalizeServerUrlInput("  http://192.168.1.50:8080///  ")).toBe("http://192.168.1.50:8080");
    expect(normalizeServerUrlInput("https://pos.local:8443/")).toBe("https://pos.local:8443");
  });

  it("returns empty string for blank input", () => {
    expect(normalizeServerUrlInput("   ")).toBe("");
  });
});

describe("parseDesktopConfigResponse", () => {
  it("detects desktop mode only on 200 JSON with isDesktop: true", async () => {
    const okRes = new Response(
      JSON.stringify({ isDesktop: true, serverUrl: null, lockedByEnv: false, appVersion: "v1.0.0" }),
      { status: 200, headers: { "Content-Type": "application/json" } },
    );
    expect(await parseDesktopConfigResponse(okRes)).toEqual({
      isDesktop: true,
      serverUrl: null,
      lockedByEnv: false,
      appVersion: "v1.0.0",
    });

    const htmlFallback = new Response("<!doctype html><html></html>", {
      status: 200,
      headers: { "Content-Type": "text/html" },
    });
    expect(await parseDesktopConfigResponse(htmlFallback)).toEqual({
      isDesktop: false,
      serverUrl: null,
      lockedByEnv: false,
      appVersion: "",
    });

    const notFound = new Response("not found", { status: 404 });
    expect(await parseDesktopConfigResponse(notFound)).toEqual({
      isDesktop: false,
      serverUrl: null,
      lockedByEnv: false,
      appVersion: "",
    });
  });
});
```

- [ ] **Step 2: Run web unit test to verify it fails**

Run from `apps/web`: `bun test src/lib/desktop-config.test.ts`
Expected: FAIL (cannot resolve `./desktop-config`).

- [ ] **Step 3: Implement `desktop-config.ts`, `use-desktop-store.ts`, `guards.ts` update, Desktop UI components, and `__root.tsx` gate**

Create `apps/web/src/lib/desktop-config.ts`:

```ts
export interface DesktopConfig {
  isDesktop: boolean;
  serverUrl: string | null;
  lockedByEnv: boolean;
  appVersion: string;
}

export interface DesktopTestResult {
  ok: boolean;
  status?: string;
  database?: string;
  version?: string;
  error?: string;
}

const NOT_DESKTOP: DesktopConfig = {
  isDesktop: false,
  serverUrl: null,
  lockedByEnv: false,
  appVersion: "",
};

/**
 * Normalizes cashier-entered LAN addresses: prepends http:// when no scheme is
 * provided and strips trailing slashes.
 */
export function normalizeServerUrlInput(raw: string): string {
  const trimmed = raw.trim();
  if (!trimmed) return "";
  const withScheme = /^https?:\/\//i.test(trimmed) ? trimmed : `http://${trimmed}`;
  return withScheme.replace(/\/+$/, "");
}

export async function parseDesktopConfigResponse(res: Response): Promise<DesktopConfig> {
  if (!res.ok) return NOT_DESKTOP;
  const contentType = res.headers.get("content-type") ?? "";
  if (!contentType.toLowerCase().includes("application/json")) {
    return NOT_DESKTOP;
  }
  try {
    const data = (await res.json()) as Partial<DesktopConfig>;
    if (data.isDesktop !== true) return NOT_DESKTOP;
    return {
      isDesktop: true,
      serverUrl: typeof data.serverUrl === "string" && data.serverUrl.length > 0 ? data.serverUrl : null,
      lockedByEnv: Boolean(data.lockedByEnv),
      appVersion: typeof data.appVersion === "string" ? data.appVersion : "dev",
    };
  } catch {
    return NOT_DESKTOP;
  }
}

export async function fetchDesktopConfig(): Promise<DesktopConfig> {
  try {
    const res = await fetch("/_desktop/config", { cache: "no-store" });
    return await parseDesktopConfigResponse(res);
  } catch {
    return NOT_DESKTOP;
  }
}

export async function testDesktopServerUrl(serverUrl: string): Promise<DesktopTestResult> {
  const res = await fetch("/_desktop/test", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ serverUrl }),
  });
  return (await res.json()) as DesktopTestResult;
}

export async function saveDesktopServerUrl(serverUrl: string): Promise<DesktopConfig> {
  const res = await fetch("/_desktop/config", {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ serverUrl }),
  });
  const data = (await res.json()) as Partial<DesktopConfig> & { error?: string };
  if (!res.ok) {
    throw new Error(data.error ?? "Không thể lưu địa chỉ máy chủ.");
  }
  return {
    isDesktop: true,
    serverUrl: typeof data.serverUrl === "string" ? data.serverUrl : null,
    lockedByEnv: Boolean(data.lockedByEnv),
    appVersion: typeof data.appVersion === "string" ? data.appVersion : "dev",
  };
}
```

Create `apps/web/src/stores/use-desktop-store.ts`:

```ts
import { create } from "zustand";
import { fetchDesktopConfig, type DesktopConfig } from "@/lib/desktop-config";

interface DesktopStoreState extends DesktopConfig {
  loaded: boolean;
  changeDialogOpen: boolean;
  setConfig: (cfg: DesktopConfig) => void;
  openChangeDialog: () => void;
  closeChangeDialog: () => void;
}

export const useDesktopStore = create<DesktopStoreState>((set) => ({
  loaded: false,
  isDesktop: false,
  serverUrl: null,
  lockedByEnv: false,
  appVersion: "",
  changeDialogOpen: false,
  setConfig: (cfg) => set({ ...cfg, loaded: true }),
  openChangeDialog: () => set({ changeDialogOpen: true }),
  closeChangeDialog: () => set({ changeDialogOpen: false }),
}));

let loadPromise: Promise<DesktopConfig> | null = null;

export function ensureDesktopConfigLoaded(): Promise<DesktopConfig> {
  if (!loadPromise) {
    loadPromise = fetchDesktopConfig().then((cfg) => {
      useDesktopStore.getState().setConfig(cfg);
      return cfg;
    });
  }
  return loadPromise;
}
```

Update `apps/web/src/lib/guards.ts`: add `resetSessionHydration()`:

```ts
export function resetSessionHydration(): void {
  hydration = null;
}
```

Create `apps/web/src/features/desktop/components/server-url-form.tsx` (using only semantic Tailwind tokens — no raw palette colors!):

```tsx
import { useState, type FormEvent, type ReactElement } from "react";
import { CheckCircle2, Loader2, Server, XCircle } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import {
  normalizeServerUrlInput,
  saveDesktopServerUrl,
  testDesktopServerUrl,
  type DesktopConfig,
  type DesktopTestResult,
} from "@/lib/desktop-config";

interface ServerUrlFormProps {
  initialUrl?: string | null;
  submitLabel: string;
  onSaved: (cfg: DesktopConfig) => void;
  onCancel?: () => void;
}

export function ServerUrlForm({ initialUrl, submitLabel, onSaved, onCancel }: ServerUrlFormProps): ReactElement {
  const [rawUrl, setRawUrl] = useState(initialUrl ?? "");
  const [testing, setTesting] = useState(false);
  const [saving, setSaving] = useState(false);
  const [testResult, setTestResult] = useState<DesktopTestResult | null>(null);
  const [saveError, setSaveError] = useState<string | null>(null);

  const normalized = normalizeServerUrlInput(rawUrl);

  async function handleTest(): Promise<DesktopTestResult | null> {
    if (!normalized) return null;
    setTesting(true);
    setSaveError(null);
    try {
      const res = await testDesktopServerUrl(normalized);
      setTestResult(res);
      return res;
    } catch {
      const fallback: DesktopTestResult = { ok: false, error: "Không thể thực hiện kiểm tra kết nối." };
      setTestResult(fallback);
      return fallback;
    } finally {
      setTesting(false);
    }
  }

  async function persistNormalized(): Promise<void> {
    if (!normalized) return;
    setSaving(true);
    setSaveError(null);
    try {
      const cfg = await saveDesktopServerUrl(normalized);
      onSaved(cfg);
    } catch (err) {
      setSaveError(err instanceof Error ? err.message : "Không thể lưu địa chỉ máy chủ.");
    } finally {
      setSaving(false);
    }
  }

  async function handleSubmit(e: FormEvent): Promise<void> {
    e.preventDefault();
    if (!normalized) return;
    const result = await handleTest();
    if (result?.ok) {
      await persistNormalized();
    }
  }

  return (
    <form onSubmit={(e) => void handleSubmit(e)} className="space-y-4">
      <div className="space-y-2">
        <label htmlFor="desktop-server-url" className="text-sm font-semibold text-foreground">
          Địa chỉ máy chủ Open POS
        </label>
        <div className="relative">
          <Server className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
          <Input
            id="desktop-server-url"
            type="text"
            inputMode="url"
            autoComplete="off"
            placeholder="http://192.168.1.50:8080"
            value={rawUrl}
            onChange={(e) => {
              setRawUrl(e.target.value);
              setTestResult(null);
              setSaveError(null);
            }}
            className="h-12 pl-9 font-mono text-sm"
          />
        </div>
        {normalized && normalized !== rawUrl.trim() && (
          <p className="text-xs text-muted-foreground">
            Sẽ lưu dưới dạng: <span className="font-mono text-foreground">{normalized}</span>
          </p>
        )}
      </div>

      {testResult && (
        <div
          className={`flex items-start gap-2 rounded-lg border p-3 text-sm ${
            testResult.ok
              ? "border-success/30 bg-success-soft text-success"
              : "border-destructive/30 bg-destructive-soft text-destructive"
          }`}
        >
          {testResult.ok ? (
            <CheckCircle2 className="mt-0.5 h-4 w-4 shrink-0" />
          ) : (
            <XCircle className="mt-0.5 h-4 w-4 shrink-0" />
          )}
          <div className="space-y-1">
            {testResult.ok ? (
              <p className="font-medium">
                Kết nối thành công{testResult.version ? ` (máy chủ ${testResult.version})` : ""}.
              </p>
            ) : (
              <>
                <p className="font-medium">{testResult.error ?? "Không thể kết nối tới máy chủ."}</p>
                <button
                  type="button"
                  disabled={saving}
                  onClick={() => void persistNormalized()}
                  className="text-xs font-semibold underline underline-offset-2"
                >
                  Vẫn lưu địa chỉ này để kết nối sau
                </button>
              </>
            )}
          </div>
        </div>
      )}

      {saveError && (
        <p className="rounded-lg border border-destructive/30 bg-destructive-soft p-3 text-sm text-destructive">
          {saveError}
        </p>
      )}

      <div className="flex flex-wrap items-center justify-end gap-2 pt-2">
        {onCancel && (
          <Button type="button" variant="outline" onClick={onCancel} disabled={testing || saving}>
            Hủy
          </Button>
        )}
        <Button
          type="button"
          variant="outline"
          disabled={!normalized || testing || saving}
          onClick={() => void handleTest()}
        >
          {testing && <Loader2 className="mr-2 h-4 w-4 animate-spin" />}
          Kiểm tra kết nối
        </Button>
        <Button type="submit" disabled={!normalized || testing || saving}>
          {(testing || saving) && <Loader2 className="mr-2 h-4 w-4 animate-spin" />}
          {submitLabel}
        </Button>
      </div>
    </form>
  );
}
```

Create `apps/web/src/features/desktop/components/desktop-server-setup.tsx`:

```tsx
import type { ReactElement } from "react";
import { useRouter } from "@tanstack/react-router";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { ServerUrlForm } from "./server-url-form";
import { useDesktopStore } from "@/stores/use-desktop-store";
import { useSessionStore } from "@/stores/use-session-store";
import { queryClient } from "@/lib/query-client";
import { resetSessionHydration } from "@/lib/guards";

export function DesktopServerSetup(): ReactElement {
  const router = useRouter();
  const setConfig = useDesktopStore((s) => s.setConfig);

  return (
    <div className="flex min-h-screen items-center justify-center bg-background p-4">
      <Card className="w-full max-w-lg">
        <CardHeader>
          <CardTitle className="font-display text-2xl">Kết nối máy chủ Open POS</CardTitle>
          <CardDescription>
            Nhập địa chỉ mạng LAN của máy chủ POS trong quán (ví dụ <span className="font-mono">http://192.168.1.50:8080</span>).
            Bạn có thể thay đổi lại bất cứ lúc nào trong mục Cài đặt.
          </CardDescription>
        </CardHeader>
        <CardContent>
          <ServerUrlForm
            submitLabel="Lưu & Kết nối"
            onSaved={(cfg) => {
              setConfig(cfg);
              useSessionStore.getState().clear();
              resetSessionHydration();
              queryClient.clear();
              void router.navigate({ to: "/auth/login" });
            }}
          />
        </CardContent>
      </Card>
    </div>
  );
}
```

Create `apps/web/src/features/desktop/components/change-server-dialog.tsx`:

```tsx
import type { ReactElement } from "react";
import { useRouter } from "@tanstack/react-router";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { ServerUrlForm } from "./server-url-form";
import { useDesktopStore } from "@/stores/use-desktop-store";
import { useSessionStore } from "@/stores/use-session-store";
import { queryClient } from "@/lib/query-client";
import { resetSessionHydration } from "@/lib/guards";

export function ChangeServerDialog(): ReactElement | null {
  const router = useRouter();
  const { isDesktop, serverUrl, changeDialogOpen, setConfig, closeChangeDialog } = useDesktopStore();

  if (!isDesktop) return null;

  return (
    <Dialog open={changeDialogOpen} onOpenChange={(open) => (!open ? closeChangeDialog() : undefined)}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Đổi địa chỉ máy chủ POS</DialogTitle>
          <DialogDescription>
            Sau khi đổi máy chủ, phiên đăng nhập hiện tại sẽ được đăng xuất để kết nối lại với máy chủ mới.
          </DialogDescription>
        </DialogHeader>
        <ServerUrlForm
          initialUrl={serverUrl}
          submitLabel="Lưu & Chuyển máy chủ"
          onCancel={closeChangeDialog}
          onSaved={(cfg) => {
            setConfig(cfg);
            closeChangeDialog();
            useSessionStore.getState().clear();
            resetSessionHydration();
            queryClient.clear();
            void router.navigate({ to: "/auth/login" });
          }}
        />
      </DialogContent>
    </Dialog>
  );
}
```

Update `apps/web/src/routes/__root.tsx`:
- In `beforeLoad`: call `const desktop = await ensureDesktopConfigLoaded(); if (desktop.isDesktop && !desktop.serverUrl) return; await hydrateSession();`
- In `RootComponent`: if `isDesktop && !serverUrl`, render `<DesktopServerSetup />` directly (inside `<ThemeProvider>` and `<QueryClientProvider>`). Otherwise render `<ChangeServerDialog />` + `<Outlet />`.

- [ ] **Step 4: Run web tests, lint, and build**

Run from `apps/web`:
- `bun test` (verifies `desktop-config.test.ts` AND `no-raw-palette.test.ts`!)
- `bun run lint`
- `bun run build`

Expected: All tests PASS (including `no-raw-palette.test.ts`), lint clean, TypeScript + Vite build succeeds.

- [ ] **Step 5: Commit**

```bash
git add apps/web/src/lib/desktop-config.ts apps/web/src/lib/desktop-config.test.ts apps/web/src/stores/use-desktop-store.ts apps/web/src/lib/guards.ts apps/web/src/features/desktop/ apps/web/src/routes/__root.tsx
git commit -m "feat(web): add Desktop first-run server setup and Settings server-switch dialog"
```

---

### Task 5: Connection-Lost Guard Banner, Local Access QR Card & Settings Version Info (`apps/web`)

**Files:**
- Create: `apps/web/src/stores/use-connection-store.ts`
- Create: `apps/web/src/stores/use-connection-store.test.ts`
- Modify: `apps/web/src/lib/api-client.ts:40-53`
- Create: `apps/web/src/components/connection-banner.tsx`
- Modify: `apps/web/src/routes/__root.tsx`
- Create: `apps/web/src/features/settings/components/local-access-qr-section.tsx`
- Modify: `apps/web/src/features/settings/components/settings-view.tsx:1-196`

**Interfaces:**
- Consumes: `GET /health` (`{ status, database, version }`), Orval hook `useGetSystemLocalAccess`, `useDesktopStore`, `qrcode.react` (`QRCodeSVG`)
- Produces:
  - `useConnectionStore` (`status: "connected" | "server_unreachable" | "database_down"`, `serverVersion: string | null`, `probeNow()`)
  - `ConnectionBanner` (mounted globally in `__root.tsx`)
  - `LocalAccessQrSection` (mounted in `/settings` for all signed-in staff)

- [ ] **Step 1: Write failing tests in `apps/web/src/stores/use-connection-store.test.ts`**

```ts
import { describe, expect, it } from "bun:test";
import { classifyHealthOutcome, shouldReportNetworkDisruption } from "./use-connection-store";

describe("classifyHealthOutcome", () => {
  it("returns connected when status is healthy", () => {
    expect(classifyHealthOutcome(200, { status: "healthy", database: "up", version: "v1.0.0" })).toEqual({
      status: "connected",
      serverVersion: "v1.0.0",
    });
  });

  it("returns database_down when health reports database down", () => {
    expect(classifyHealthOutcome(503, { status: "unhealthy", database: "down", version: "v1.0.0" })).toEqual({
      status: "database_down",
      serverVersion: "v1.0.0",
    });
  });

  it("returns server_unreachable on network failure or unknown body", () => {
    expect(classifyHealthOutcome(0, null)).toEqual({
      status: "server_unreachable",
      serverVersion: null,
    });
    expect(classifyHealthOutcome(502, { error: "server_unreachable" })).toEqual({
      status: "server_unreachable",
      serverVersion: null,
    });
  });
});

describe("shouldReportNetworkDisruption", () => {
  it("flags status 0, 502, 503 only", () => {
    expect(shouldReportNetworkDisruption(0)).toBe(true);
    expect(shouldReportNetworkDisruption(502)).toBe(true);
    expect(shouldReportNetworkDisruption(503)).toBe(true);
    expect(shouldReportNetworkDisruption(401)).toBe(false);
    expect(shouldReportNetworkDisruption(409)).toBe(false);
    expect(shouldReportNetworkDisruption(500)).toBe(false);
  });
});
```

- [ ] **Step 2: Run test to verify it fails**

Run from `apps/web`: `bun test src/stores/use-connection-store.test.ts`
Expected: FAIL (cannot resolve `./use-connection-store`).

- [ ] **Step 3: Implement `use-connection-store.ts`, wire `api-client.ts`, create `connection-banner.tsx`, `local-access-qr-section.tsx`, and update `settings-view.tsx` + `__root.tsx`**

Create `apps/web/src/stores/use-connection-store.ts`:

```ts
import { create } from "zustand";

export type ConnectionStatus = "connected" | "server_unreachable" | "database_down";

export interface HealthProbePayload {
  status?: string;
  database?: string;
  version?: string;
}

export function classifyHealthOutcome(
  httpStatus: number,
  body: HealthProbePayload | null,
): { status: ConnectionStatus; serverVersion: string | null } {
  const version = typeof body?.version === "string" && body.version ? body.version : null;
  if (httpStatus === 200 && body?.status === "healthy") {
    return { status: "connected", serverVersion: version };
  }
  if (body?.database === "down") {
    return { status: "database_down", serverVersion: version };
  }
  return { status: "server_unreachable", serverVersion: version };
}

export function shouldReportNetworkDisruption(httpStatus: number): boolean {
  return httpStatus === 0 || httpStatus === 502 || httpStatus === 503;
}

interface ConnectionStore {
  status: ConnectionStatus;
  serverVersion: string | null;
  checking: boolean;
  probeHealth: () => Promise<void>;
  markBrowserOffline: () => void;
}

export const useConnectionStore = create<ConnectionStore>((set, get) => ({
  status: "connected",
  serverVersion: null,
  checking: false,
  markBrowserOffline: () => set({ status: "server_unreachable" }),
  probeHealth: async () => {
    if (get().checking) return;
    set({ checking: true });
    try {
      const res = await fetch("/health", { cache: "no-store" });
      let body: HealthProbePayload | null = null;
      try {
        body = (await res.json()) as HealthProbePayload;
      } catch {
        body = null;
      }
      const outcome = classifyHealthOutcome(res.status, body);
      set({
        status: outcome.status,
        serverVersion: outcome.serverVersion ?? get().serverVersion,
        checking: false,
      });
    } catch {
      set({ status: "server_unreachable", checking: false });
    }
  },
}));
```

Update `apps/web/src/lib/api-client.ts` response error interceptor (around lines 44-50):
```ts
    if (shouldReportNetworkDisruption(apiError.status)) {
      void useConnectionStore.getState().probeHealth();
    }
```

Create `apps/web/src/components/connection-banner.tsx`:

```tsx
import { useEffect, type ReactElement } from "react";
import { RefreshCw, Server, WifiOff } from "lucide-react";
import { Button } from "@/components/ui/button";
import { useConnectionStore } from "@/stores/use-connection-store";
import { useDesktopStore } from "@/stores/use-desktop-store";

export function ConnectionBanner(): ReactElement | null {
  const { status, checking, probeHealth, markBrowserOffline } = useConnectionStore();
  const { isDesktop, lockedByEnv, openChangeDialog } = useDesktopStore();

  useEffect(() => {
    void probeHealth();
    const timer = window.setInterval(() => {
      if (document.visibilityState === "visible") {
        void probeHealth();
      }
    }, 10_000);

    const onOffline = () => markBrowserOffline();
    const onOnline = () => void probeHealth();
    window.addEventListener("offline", onOffline);
    window.addEventListener("online", onOnline);

    return () => {
      window.clearInterval(timer);
      window.removeEventListener("offline", onOffline);
      window.removeEventListener("online", onOnline);
    };
  }, [probeHealth, markBrowserOffline]);

  if (status === "connected") return null;

  const message =
    status === "database_down"
      ? "Máy chủ POS đang mất kết nối cơ sở dữ liệu — trình duyệt không lưu đơn tạm. Kiểm tra máy chủ hoặc dùng phiếu giấy đánh số nếu sự cố kéo dài quá 5 phút."
      : "Mất kết nối máy chủ POS — trình duyệt không lưu đơn tạm khi mất mạng. Kiểm tra Wi-Fi nội bộ/máy chủ, hoặc chuyển sang phiếu giấy đánh số nếu sự cố kéo dài quá 5 phút.";

  return (
    <div
      role="alert"
      className="sticky top-0 z-50 flex flex-wrap items-center justify-between gap-3 border-b border-destructive/30 bg-destructive px-4 py-2.5 text-sm text-destructive-foreground print:hidden"
    >
      <div className="flex items-center gap-2.5">
        <WifiOff className="h-4 w-4 shrink-0" />
        <span className="font-medium">{message}</span>
      </div>
      <div className="flex items-center gap-2">
        {isDesktop && !lockedByEnv && (
          <Button size="sm" variant="secondary" onClick={openChangeDialog}>
            <Server className="mr-1.5 h-3.5 w-3.5" />
            Đổi địa chỉ máy chủ
          </Button>
        )}
        <Button size="sm" variant="secondary" disabled={checking} onClick={() => void probeHealth()}>
          <RefreshCw className={`mr-1.5 h-3.5 w-3.5 ${checking ? "animate-spin" : ""}`} />
          Thử kết nối lại
        </Button>
      </div>
    </div>
  );
}
```

Mount `<ConnectionBanner />` in `apps/web/src/routes/__root.tsx` directly above `<Outlet />` (when Desktop is configured or in browser mode).

Create `apps/web/src/features/settings/components/local-access-qr-section.tsx`:

```tsx
import { useState, type ReactElement } from "react";
import { QRCodeSVG } from "qrcode.react";
import { Check, Copy, Printer } from "lucide-react";
import { Button } from "@/components/ui/button";
import { useGetSystemLocalAccess } from "@/api/generated/endpoints/system/system";

export function LocalAccessQrSection(): ReactElement {
  const { data, isPending } = useGetSystemLocalAccess();
  const [copied, setCopied] = useState(false);

  if (isPending) {
    return <p className="text-sm text-muted-foreground">Đang tải địa chỉ mạng LAN…</p>;
  }

  if (!data?.configured || !data.url) {
    return (
      <div className="space-y-1 text-sm text-muted-foreground">
        <p className="font-medium text-foreground">Chưa cấu hình Local Access QR</p>
        <p>
          Đặt biến môi trường <code className="rounded bg-muted px-1.5 py-0.5 font-mono text-xs text-foreground">STAFF_LAN_URL</code> (ví dụ{" "}
          <code className="rounded bg-muted px-1.5 py-0.5 font-mono text-xs text-foreground">http://192.168.1.50:8080</code>) trong tệp{" "}
          <code className="rounded bg-muted px-1.5 py-0.5 font-mono text-xs text-foreground">.env</code> trên máy chủ để hiển thị mã QR cho điện thoại nhân viên.
        </p>
      </div>
    );
  }

  const url = data.url;

  async function handleCopy(): Promise<void> {
    try {
      await navigator.clipboard.writeText(url);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 2000);
    } catch {
      // Clipboard unavailable on insecure HTTP origin in some browsers; URL remains selectable.
    }
  }

  return (
    <div className="flex flex-col items-start gap-5 sm:flex-row sm:items-center">
      <div className="rounded-xl border border-border bg-card p-3 shadow-xs">
        <QRCodeSVG value={url} size={148} level="M" includeMargin />
      </div>
      <div className="min-w-0 flex-1 space-y-3">
        <div className="space-y-1">
          <p className="text-sm font-semibold text-foreground">Quét để mở Open POS trên mạng Wi-Fi nội bộ</p>
          <p className="text-xs text-muted-foreground">
            Mã QR chỉ chứa địa chỉ máy chủ LAN, không kèm mật khẩu hay phiên đăng nhập. Mỗi nhân viên vẫn đăng nhập bằng mã PIN riêng.
          </p>
        </div>
        <div className="select-all truncate rounded-lg border border-border bg-muted px-3 py-2 font-mono text-sm text-foreground">
          {url}
        </div>
        <div className="flex flex-wrap gap-2 print:hidden">
          <Button type="button" variant="outline" size="sm" onClick={() => void handleCopy()}>
            {copied ? <Check className="mr-1.5 h-3.5 w-3.5" /> : <Copy className="mr-1.5 h-3.5 w-3.5" />}
            {copied ? "Đã sao chép" : "Sao chép địa chỉ"}
          </Button>
          <Button type="button" variant="outline" size="sm" onClick={() => window.print()}>
            <Printer className="mr-1.5 h-3.5 w-3.5" />
            In mã QR
          </Button>
        </div>
      </div>
    </div>
  );
}
```

Update `apps/web/src/features/settings/components/settings-view.tsx`:
- Add `<Section icon={<QrCode className="h-4 w-4" />} title="Truy cập qua mạng LAN" scope="store"><LocalAccessQrSection /></Section>` visible to all signed-in staff.
- Under **Thông tin**:
  - Show server version from `useConnectionStore((s) => s.serverVersion)` alongside `import.meta.env.VITE_APP_BUILD ?? "dev"`.
  - When `isDesktop === true`:
    - Display `serverUrl` in the **Máy chủ** row with a **"Đổi địa chỉ máy chủ"** button calling `openChangeDialog()` (disabled with hint if `lockedByEnv`).
    - When `appVersion !== "dev"` and `serverVersion` is present and `serverVersion !== "dev"` and `appVersion !== serverVersion`, show a subtle `border-warning/30 bg-warning-soft text-warning` notice warning that Desktop (`appVersion`) differs from Server (`serverVersion`).

- [ ] **Step 4: Run web tests, lint, and build**

Run from `apps/web`:
- `bun test`
- `bun run lint`
- `bun run build`

Expected: All tests pass (including `no-raw-palette.test.ts` and `use-connection-store.test.ts`), lint clean, build succeeds.

- [ ] **Step 5: Commit**

```bash
git add apps/web/src/stores/use-connection-store.ts apps/web/src/stores/use-connection-store.test.ts apps/web/src/lib/api-client.ts apps/web/src/components/connection-banner.tsx apps/web/src/routes/__root.tsx apps/web/src/features/settings/
git commit -m "feat(web): add connection-lost guard banner, Local Access QR card, and version mismatch notice"
```

---

### Task 6: Production Smoke Test, Desktop Version Stamping, Taskfile & Deployment Docs

**Files:**
- Create: `scripts/stamp-desktop-version.ts`
- Create: `scripts/stamp-desktop-version.test.ts`
- Create: `scripts/prod-smoke-test.ts`
- Modify: `Taskfile.yml`
- Modify: `apps/server/Taskfile.yml`
- Modify: `apps/desktop/build/windows/Taskfile.yml`
- Modify: `deploy/docker-compose.prod.yml`
- Modify: `deploy/.env.prod.example`
- Create: `deploy/release/.env.example`
- Create: `deploy/release/README.txt`
- Create: `docs/operations/deployment.md`

**Interfaces:**
- Consumes: built `open-pos` binary, PostgreSQL 18 (`TEST_DATABASE_URL` or `SMOKE_DATABASE_URL`)
- Produces:
  - `extractWindowsNumericVersion(tag: string): string` (e.g. `v1.2.3-rc.1` → `1.2.3`, `dev` → `0.0.0`)
  - `bun run scripts/stamp-desktop-version.ts <version>` updates `apps/desktop/build/windows/info.json` and prints the numeric version to stdout
  - `bun run scripts/prod-smoke-test.ts --binary <path> --version <ver> [--strict-budget]` verifies CLI `--version`, production config refusal, `/health`, disabled `/swagger`, `/_desktop` 404, embedded `/` + `/tables` + `/guest/`, anonymous 401, bootstrap + login + protected reads (`/api/v1/tables`, `/api/v1/system/local-access`), clean `SIGTERM` exit, warm-DB cold start ms, and RSS MiB.

- [ ] **Step 1: Write failing test `scripts/stamp-desktop-version.test.ts`**

```ts
import { describe, expect, it } from "bun:test";
import { extractWindowsNumericVersion } from "./stamp-desktop-version";

describe("extractWindowsNumericVersion", () => {
  it("extracts 3-part numeric semver from release and prerelease tags", () => {
    expect(extractWindowsNumericVersion("v1.2.3")).toBe("1.2.3");
    expect(extractWindowsNumericVersion("1.2.3")).toBe("1.2.3");
    expect(extractWindowsNumericVersion("v2.0.1-rc.1")).toBe("2.0.1");
    expect(extractWindowsNumericVersion("v0.0.0-dev.abc123")).toBe("0.0.0");
  });

  it("falls back to 0.0.0 for non-semver labels", () => {
    expect(extractWindowsNumericVersion("dev")).toBe("0.0.0");
    expect(extractWindowsNumericVersion("")).toBe("0.0.0");
  });
});
```

- [ ] **Step 2: Run test to verify it fails**

Run from repo root: `bun test scripts/stamp-desktop-version.test.ts`
Expected: FAIL.

- [ ] **Step 3: Implement `scripts/stamp-desktop-version.ts` and `scripts/prod-smoke-test.ts`**

Create `scripts/stamp-desktop-version.ts`:

```ts
import { readFileSync, writeFileSync } from "node:fs";
import { resolve } from "node:path";

export function extractWindowsNumericVersion(raw: string): string {
  const match = raw.trim().match(/^v?(\d+\.\d+\.\d+)/);
  return match ? match[1] : "0.0.0";
}

if (import.meta.main) {
  const rawVersion = process.argv[2] ?? "0.0.0";
  const numeric = extractWindowsNumericVersion(rawVersion);
  const infoPath = resolve(import.meta.dir, "../apps/desktop/build/windows/info.json");
  const info = JSON.parse(readFileSync(infoPath, "utf8")) as {
    fixed: { file_version: string; product_version: string };
    info: Record<string, { FileVersion: string; ProductVersion: string }>;
  };
  info.fixed.file_version = numeric;
  info.fixed.product_version = numeric;
  for (const locale of Object.values(info.info)) {
    locale.FileVersion = numeric;
    locale.ProductVersion = numeric;
  }
  writeFileSync(infoPath, JSON.stringify(info, null, "\t") + "\n", "utf8");
  console.log(numeric);
}
```

Create `scripts/prod-smoke-test.ts`:

```ts
import { mkdtempSync, readFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { createServer } from "node:net";

function parseArgs(argv: string[]) {
  let binary = "";
  let expectedVersion = "dev";
  let strictBudget = false;
  for (let i = 0; i < argv.length; i++) {
    if (argv[i] === "--binary" && argv[i + 1]) binary = argv[++i];
    else if (argv[i] === "--version" && argv[i + 1]) expectedVersion = argv[++i];
    else if (argv[i] === "--strict-budget") strictBudget = true;
  }
  if (!binary) {
    throw new Error("Usage: bun run scripts/prod-smoke-test.ts --binary <path> --version <ver> [--strict-budget]");
  }
  return { binary, expectedVersion, strictBudget };
}

function getFreePort(): Promise<number> {
  return new Promise((resolvePort, reject) => {
    const srv = createServer();
    srv.listen(0, "127.0.0.1", () => {
      const addr = srv.address();
      if (!addr || typeof addr === "string") {
        srv.close(() => reject(new Error("failed to resolve free port")));
        return;
      }
      const port = addr.port;
      srv.close(() => resolvePort(port));
    });
    srv.on("error", reject);
  });
}

function readRssMiB(pid: number): number | null {
  if (process.platform === "linux") {
    try {
      const status = readFileSync(`/proc/${pid}/status`, "utf8");
      const match = status.match(/^VmRSS:\s+(\d+)\s+kB$/m);
      return match ? Number(match[1]) / 1024 : null;
    } catch {
      return null;
    }
  }
  if (process.platform === "win32") {
    const out = Bun.spawnSync(["powershell", "-NoProfile", "-Command", `(Get-Process -Id ${pid}).WorkingSet64`]);
    const bytes = Number(out.stdout.toString().trim());
    return Number.isFinite(bytes) && bytes > 0 ? bytes / (1024 * 1024) : null;
  }
  return null;
}

async function waitForHealth(baseUrl: string, timeoutMs = 10_000): Promise<{ elapsedMs: number; json: Record<string, unknown> }> {
  const start = performance.now();
  while (performance.now() - start < timeoutMs) {
    try {
      const res = await fetch(`${baseUrl}/health`);
      if (res.status === 200) {
        const elapsedMs = Math.round((performance.now() - start) * 10) / 10;
        const json = (await res.json()) as Record<string, unknown>;
        return { elapsedMs, json };
      }
    } catch {
      // Server still starting
    }
    await Bun.sleep(5);
  }
  throw new Error(`Timed out waiting for ${baseUrl}/health after ${timeoutMs}ms`);
}

function assert(cond: unknown, msg: string): asserts cond {
  if (!cond) throw new Error(`Smoke assertion failed: ${msg}`);
}

async function main() {
  const { binary, expectedVersion, strictBudget } = parseArgs(process.argv.slice(2));
  const dbUrl =
    process.env.SMOKE_DATABASE_URL ??
    process.env.TEST_DATABASE_URL ??
    "postgres://cafe_pos:cafe_pos_dev@localhost:5432/cafe_pos_test?sslmode=disable";

  // 1. CLI --version check
  const verRun = Bun.spawnSync([binary, "--version"]);
  assert(verRun.exitCode === 0, `--version exited with ${verRun.exitCode}`);
  const verOut = verRun.stdout.toString().trim();
  assert(verOut.includes(expectedVersion), `--version output "${verOut}" missing "${expectedVersion}"`);
  console.log(`✓ --version: ${verOut}`);

  // 2. Production hardening refusal checks
  const noDbRun = Bun.spawnSync([binary], {
    env: { ...process.env, APP_ENV: "production", DATABASE_URL: "", BIND_HOST: "127.0.0.1" },
  });
  assert(noDbRun.exitCode !== 0, "expected non-zero exit when DATABASE_URL missing in production");

  const wildcardCorsRun = Bun.spawnSync([binary], {
    env: { ...process.env, APP_ENV: "production", DATABASE_URL: dbUrl, CORS_ALLOWED_ORIGINS: "*", BIND_HOST: "127.0.0.1" },
  });
  assert(wildcardCorsRun.exitCode !== 0, "expected non-zero exit when CORS_ALLOWED_ORIGINS=* in production");
  console.log("✓ Production config guards enforced");

  const mediaDir = mkdtempSync(join(tmpdir(), "open-pos-smoke-"));
  const staffLanUrl = "http://192.168.1.50:8080";

  try {
    // 3. Pass 1: boot in production, verify routes, auth, local-access, and graceful shutdown
    const port1 = await getFreePort();
    const base1 = `http://127.0.0.1:${port1}`;
    const proc1 = Bun.spawn([binary], {
      env: {
        ...process.env,
        APP_ENV: "production",
        BIND_HOST: "127.0.0.1",
        PORT: String(port1),
        DATABASE_URL: dbUrl,
        MEDIA_DIR: mediaDir,
        STAFF_LAN_URL: staffLanUrl,
        CORS_ALLOWED_ORIGINS: "",
      },
      stdout: "pipe",
      stderr: "pipe",
    });

    try {
      const h1 = await waitForHealth(base1);
      assert(h1.json.status === "healthy", `health status=${String(h1.json.status)}`);
      assert(h1.json.database === "up", `health database=${String(h1.json.database)}`);
      assert(h1.json.version === expectedVersion, `health version=${String(h1.json.version)} want=${expectedVersion}`);
      assert(!JSON.stringify(h1.json).includes("cafe_pos_dev"), "health leaked credentials");

      // Disabled routes in production
      const swg = await fetch(`${base1}/swagger/index.html`);
      assert(swg.status === 404, `expected /swagger/index.html 404 in prod, got ${swg.status}`);
      const desk = await fetch(`${base1}/_desktop/config`);
      assert(desk.status === 404, `expected /_desktop/config 404 on server, got ${desk.status}`);

      // Embedded SPAs & SPA fallback
      for (const route of ["/", "/tables", "/guest/"]) {
        const r = await fetch(`${base1}${route}`);
        assert(r.status === 200, `expected 200 for ${route}, got ${r.status}`);
        assert((r.headers.get("content-type") ?? "").includes("text/html"), `expected HTML for ${route}`);
      }

      // Anonymous access rejected
      const anon = await fetch(`${base1}/api/v1/tables`);
      assert(anon.status === 401, `expected 401 for anonymous /api/v1/tables, got ${anon.status}`);

      // Bootstrap manager (may already exist if run on non-fresh DB) + sign in
      const loginCode = "SMOKE01";
      const pin = "246810";
      const boot = await fetch(`${base1}/api/v1/auth/bootstrap`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ displayName: "Smoke Manager", loginCode, pin }),
      });
      assert(boot.status === 201 || boot.status === 409, `bootstrap status=${boot.status}`);

      const login = await fetch(`${base1}/api/v1/auth/login`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ loginCode, pin, workspace: "manager" }),
      });
      assert(login.status === 200, `login status=${login.status}`);
      const loginData = (await login.json()) as { token?: string };
      assert(typeof loginData.token === "string" && loginData.token.length > 0, "login returned no token");

      const authHeaders = { Authorization: `Bearer ${loginData.token}` };
      const tables = await fetch(`${base1}/api/v1/tables`, { headers: authHeaders });
      assert(tables.status === 200, `authenticated /api/v1/tables status=${tables.status}`);

      const localAccess = await fetch(`${base1}/api/v1/system/local-access`, { headers: authHeaders });
      assert(localAccess.status === 200, `/api/v1/system/local-access status=${localAccess.status}`);
      const laJson = (await localAccess.json()) as { configured: boolean; url: string };
      assert(laJson.configured === true && laJson.url === staffLanUrl, `unexpected local-access: ${JSON.stringify(laJson)}`);
      console.log("✓ Production routes, SPA embedding, auth, and Local Access QR verified");
    } finally {
      proc1.kill("SIGTERM");
      const code1 = await proc1.exited;
      if (process.platform !== "win32") {
        assert(code1 === 0, `Pass 1 graceful shutdown exited with ${code1}`);
      }
    }

    // 4. Pass 2: warm-migrated DB cold start & RSS measurement
    const port2 = await getFreePort();
    const base2 = `http://127.0.0.1:${port2}`;
    const proc2 = Bun.spawn([binary], {
      env: {
        ...process.env,
        APP_ENV: "production",
        BIND_HOST: "127.0.0.1",
        PORT: String(port2),
        DATABASE_URL: dbUrl,
        MEDIA_DIR: mediaDir,
        STAFF_LAN_URL: staffLanUrl,
        CORS_ALLOWED_ORIGINS: "",
      },
      stdout: "pipe",
      stderr: "pipe",
    });

    try {
      const h2 = await waitForHealth(base2);
      const login2 = await fetch(`${base2}/api/v1/auth/login`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ loginCode: "SMOKE01", pin: "246810", workspace: "manager" }),
      });
      assert(login2.status === 200, `Pass 2 login status=${login2.status}`);
      const { token } = (await login2.json()) as { token: string };
      const tables2 = await fetch(`${base2}/api/v1/tables`, { headers: { Authorization: `Bearer ${token}` } });
      assert(tables2.status === 200, `Pass 2 protected read status=${tables2.status}`);

      const rssMiB = readRssMiB(proc2.pid);
      const maxStartMs = strictBudget ? 50 : 500;
      const maxRssMiB = 30;
      console.log(`✓ Metrics: cold_start_ms=${h2.elapsedMs} (limit ${maxStartMs}ms), rss_mib=${rssMiB?.toFixed(2) ?? "n/a"} (limit ${maxRssMiB} MiB)`);
      assert(h2.elapsedMs <= maxStartMs, `cold_start_ms ${h2.elapsedMs} exceeded limit ${maxStartMs}ms`);
      if (rssMiB !== null) {
        assert(rssMiB <= maxRssMiB, `rss_mib ${rssMiB.toFixed(2)} exceeded limit ${maxRssMiB} MiB`);
      }
    } finally {
      proc2.kill("SIGTERM");
      await proc2.exited;
    }
  } finally {
    rmSync(mediaDir, { recursive: true, force: true });
  }
}

await main();
```

- [ ] **Step 4: Update Taskfiles, Docker prod config, release templates, and `docs/operations/deployment.md`**

1. Update `apps/server/Taskfile.yml` `build` task to accept `VERSION` (default `dev`), `COMMIT` (default `unknown`), `BUILD_TIME` (default `unknown`) and pass `-trimpath -ldflags="-s -w -X github.com/Mirai3103/open-pos/apps/server/internal/platform/buildinfo.Version={{.VERSION}} -X github.com/Mirai3103/open-pos/apps/server/internal/platform/buildinfo.Commit={{.COMMIT}} -X github.com/Mirai3103/open-pos/apps/server/internal/platform/buildinfo.BuildTime={{.BUILD_TIME}}"`.
2. Add `smoke` task to root `Taskfile.yml`:
   ```yaml
   smoke:
     desc: Build the single binary and run the production smoke test against local Postgres
     cmds:
       - task: build
       - bun run scripts/prod-smoke-test.ts --binary build/open-pos{{exeExt}} --version dev
   ```
3. Update `apps/desktop/build/windows/Taskfile.yml`: support `APP_VERSION` in `-ldflags="-w -s -H windowsgui -X main.appVersion={{.APP_VERSION | default \"dev\"}}"` and optional `PRODUCT_VERSION` passed to `makensis` as `-DINFO_PRODUCTVERSION={{.PRODUCT_VERSION}}`.
4. Update `deploy/docker-compose.prod.yml` and `deploy/.env.prod.example`:
   - Add `BIND_HOST: 0.0.0.0` inside the `app` container service.
   - Add `STAFF_LAN_URL: ${STAFF_LAN_URL:-}` to `app` environment and `deploy/.env.prod.example`.
   - Remove `CORS_ALLOWED_ORIGINS=*` from `deploy/.env.prod.example` and default `CORS_ALLOWED_ORIGINS: ${CORS_ALLOWED_ORIGINS:-}` in `deploy/docker-compose.prod.yml`.
5. Create `deploy/release/.env.example`, `deploy/release/README.txt`, and `docs/operations/deployment.md` documenting all runtime environment variables (`APP_ENV`, `BIND_HOST`, `PORT`, `DATABASE_URL`, `MEDIA_DIR`, `STAFF_LAN_URL`, `CORS_ALLOWED_ORIGINS`, timeouts), first-run bootstrap (`POST /api/v1/auth/bootstrap`), Local Access QR setup, Windows Desktop installation & server URL setup, and version verification (`open-pos --version` / `GET /health`).

- [ ] **Step 5: Run tests & local smoke test**

Run from repo root:
- `bun test scripts/`
- `task db:up`
- `task smoke`

Expected: `stamp-desktop-version.test.ts` passes and `task smoke` passes end-to-end against local PostgreSQL 18.

- [ ] **Step 6: Commit**

```bash
git add scripts/stamp-desktop-version.ts scripts/stamp-desktop-version.test.ts scripts/prod-smoke-test.ts Taskfile.yml apps/server/Taskfile.yml apps/desktop/build/windows/Taskfile.yml deploy/ docs/operations/deployment.md
git commit -m "feat(packaging): add prod smoke test, desktop version stamping, and deployment docs"
```

---

### Task 7: CI/CD Workflows (`.github/workflows/ci.yml` & `release.yml`), ADRs & Roadmap Update

**Files:**
- Modify: `.github/workflows/ci.yml`
- Create: `.github/workflows/release.yml`
- Modify: `spec/decisions.md` (append ADR-076 and ADR-077)
- Modify: `ROADMAP.md`
- Modify: `docs/backlog/phase-11-clients-over-lan-and-single-binary.md`

**Interfaces:**
- Consumes: `scripts/copy-web-dist.ts`, `scripts/prod-smoke-test.ts`, `scripts/stamp-desktop-version.ts`, `deploy/release/.env.example`, `deploy/release/README.txt`, `apps/desktop/build/windows/nsis/project.nsi`
- Produces:
  - CI checks for Go server (`unit`, `integration`, `lint`), Bun SPAs + scripts (`frontend`), Windows Wails desktop (`desktop`), and full single-binary production smoke test (`smoke`)
  - Release artifacts on `v*` tag push (or downloadable dry-run artifacts on `workflow_dispatch`):
    - `open-pos_<version>_windows_amd64.zip`
    - `open-pos_<version>_linux_amd64.tar.gz`
    - `open-pos_<version>_linux_arm64.tar.gz`
    - `open-pos-desktop-setup_<version>_windows_amd64.exe`
    - `SHA256SUMS.txt`

- [ ] **Step 1: Extend `.github/workflows/ci.yml`**

Add three jobs alongside `unit`, `integration`, and `lint`:
- `frontend` (`ubuntu-latest`): `oven-sh/setup-bun@v2`, `bun install --frozen-lockfile`, lint + test + build for `apps/web` and `apps/guest`, `bun test scripts/`, upload `web-dist` & `guest-dist` artifacts (retention 1 day).
- `desktop` (`windows-latest`): `actions/setup-go@v6` (`1.27.x`), `go test -v -race ./...` and `go build -o bin/pos-desktop.exe .` in `apps/desktop`.
- `smoke` (`ubuntu-latest`, `needs: [frontend, unit]`, `postgres:18-alpine` service): download `web-dist` + `guest-dist` into `apps/server/internal/webui/dist` and `apps/server/internal/guestui/dist`, build `open-pos` with `CGO_ENABLED=0` and `Version=ci`, run `bun run scripts/prod-smoke-test.ts --binary build/open-pos --version ci`.

- [ ] **Step 2: Create `.github/workflows/release.yml`**

Write `.github/workflows/release.yml` with `permissions: contents: write`:
- `on:`: `push: tags: ['v*']` and `workflow_dispatch` with optional `version` string input.
- Resolve `VERSION` (`github.ref_name` on tag push, or input / `v0.0.0-dev.<short-sha>` on `workflow_dispatch`) and `BUILD_TIME` (`date -u +%Y-%m-%dT%H:%M:%SZ`) in `frontend` job outputs.
- Job 1 **`frontend`** (`ubuntu-latest`): `bun install --frozen-lockfile`, build `apps/web` (`VITE_APP_BUILD=$VERSION`) and `apps/guest`, upload `web-dist` & `guest-dist`.
- Job 2 **`server-build`** (`ubuntu-latest`, `needs: [frontend]`, strategy matrix `{ goos: linux, goarch: amd64, ext: "", archive: tar.gz }`, `{ goos: linux, goarch: arm64, ext: "", archive: tar.gz }`, `{ goos: windows, goarch: amd64, ext: ".exe", archive: zip }`):
  - Download `web-dist` & `guest-dist` into `apps/server/internal/webui/dist` and `apps/server/internal/guestui/dist`.
  - Cross-compile `CGO_ENABLED=0 GOOS=${{ matrix.goos }} GOARCH=${{ matrix.goarch }} go build -trimpath -ldflags="-s -w -X github.com/Mirai3103/open-pos/apps/server/internal/platform/buildinfo.Version=${VERSION} -X github.com/Mirai3103/open-pos/apps/server/internal/platform/buildinfo.Commit=${GITHUB_SHA::12} -X github.com/Mirai3103/open-pos/apps/server/internal/platform/buildinfo.BuildTime=${BUILD_TIME}" -o ... ./cmd/api`.
  - If `linux/amd64`, run `./open-pos --version` to verify injection.
  - Stage binary + `deploy/release/.env.example` + `deploy/release/README.txt`, archive as `open-pos_${VERSION}_${GOOS}_${GOARCH}.${ARCHIVE}`, upload artifact.
- Job 3 **`smoke-test`** (`ubuntu-latest`, `needs: [frontend, server-build]`, `postgres:18-alpine` service):
  - Download & extract `open-pos_${VERSION}_linux_amd64.tar.gz`.
  - Run `bun run scripts/prod-smoke-test.ts --binary ./dist/open-pos --version "${VERSION}"` and write output to `$GITHUB_STEP_SUMMARY`.
- Job 4 **`desktop-windows`** (`windows-latest`, `needs: [frontend]`):
  - Setup Go `1.27.x` + Bun.
  - Download `web-dist` into `apps/desktop/frontend/dist`.
  - Run `go test -v ./...` in `apps/desktop`.
  - Install pinned Wails v3 CLI (`go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`, matching `apps/desktop/go.mod`).
  - Ensure `makensis` is on PATH (check `Get-Command makensis`, install via `choco install nsis -y` if missing).
  - Run `$NUMERIC_VER = bun run scripts/stamp-desktop-version.ts $env:VERSION`.
  - Generate `.syso` (`wails3 generate syso`) and WebView2 bootstrapper (`wails3 generate webview2bootstrapper`).
  - Build `apps/desktop/bin/pos-desktop.exe` (`CGO_ENABLED=0`, `-tags production -trimpath -buildvcs=false -ldflags="-w -s -H windowsgui -X main.appVersion=$env:VERSION"`).
  - Run `makensis -DINFO_PRODUCTVERSION=$NUMERIC_VER -DARG_WAILS_AMD64_BINARY=...\bin\pos-desktop.exe project.nsi`.
  - Rename installer to `open-pos-desktop-setup_${VERSION}_windows_amd64.exe` and upload artifact.
- Job 5 **`publish`** (`ubuntu-latest`, `needs: [frontend, server-build, smoke-test, desktop-windows]`):
  - Download all 4 release files into `release-assets/`.
  - Generate `SHA256SUMS.txt` (`sha256sum open-pos* > SHA256SUMS.txt`).
  - If `startsWith(github.ref, 'refs/tags/v')`: run `softprops/action-gh-release@v2` with `files: release-assets/*`, `generate_release_notes: true`, `prerelease: ${{ contains(github.ref_name, '-') }}`.
  - Else (`workflow_dispatch`): upload `release-assets/*` via `actions/upload-artifact@v4` named `open-pos-release-dry-run`.

- [ ] **Step 3: Record ADR-076 and ADR-077 in `spec/decisions.md` and update `ROADMAP.md` & ticket**

Append to `spec/decisions.md`:
- **ADR-076:** Production LAN binding (`BIND_HOST` explicit, default `127.0.0.1`), production hardening (explicit `DATABASE_URL`, no wildcard CORS, Swagger disabled in prod), build-injected version identity (`buildinfo` on `--version` and `/health`), and settled single-binary hardware budget (`< 30 MB` RSS, `< 50 ms` warm-DB cold start on target terminal).
- **ADR-077:** Desktop server URL configuration via `%APPDATA%\Open POS\config.json`, local `/_desktop/*` middleware, and `atomic.Pointer` dynamic reverse proxy (keeping `apps/web` decoupled from Wails JS bindings; `/_desktop/*` excluded from `apps/server` SPA fallback).

Update `ROADMAP.md` and `docs/backlog/phase-11-clients-over-lan-and-single-binary.md` to link the Phase 11 spec and record acceptance criteria status.

- [ ] **Step 4: Run full local verification suite**

Run from repo root:
- `task check`
- `task server:test-integration`
- `cd apps/desktop; go test -race ./...`
- `task smoke`

Expected: All Go unit, integration, desktop, web, guest, script tests, linters, and production smoke test pass with zero errors.

- [ ] **Step 5: Commit**

```bash
git add .github/workflows/ci.yml .github/workflows/release.yml spec/decisions.md ROADMAP.md docs/backlog/phase-11-clients-over-lan-and-single-binary.md
git commit -m "ci: add multi-platform server & Windows desktop release pipeline and record ADR-076/077"
```
