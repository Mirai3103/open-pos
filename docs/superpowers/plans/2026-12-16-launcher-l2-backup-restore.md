# Open POS Launcher L2 (Backup & Restore) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add 1-click and scheduled backup (`.opbak` = `pg_dump` + media + manifest), tiered retention, secondary destination, pre-stop backup, and safe in-place restore with rollback and crash recovery to `apps/launcher`, plus a read-only `--schema-version` flag on `apps/server`.

**Architecture:** A new pure-Go package `apps/launcher/internal/backup` owns the archive format, `PGTools` (pg_dump/pg_restore/psql wrapper), retention, scheduling decisions, the restore journal, and an `Engine` (`Create`, `Inspect`, `Restore`, `RecoverInterrupted`). `internal/app` gets a `backupController` that adapts the engine to the Coordinator (status, scheduler goroutine, pre-stop hook, restore exclusivity). `internal/ui` gets a "Sao lưu" tab; `main.go`/`tray.go` get tray/quit integration.

**Tech Stack:** Go 1.27, stdlib `archive/zip`, `crypto/sha256`, `os/exec`; MyGo v1.0 Native UI (`github.com/egoist/mygo`); PostgreSQL 18 client binaries from the EDB runtime; server side stdlib `flag` + testify.

**Spec:** [`docs/superpowers/specs/2026-12-16-launcher-l2-backup-restore-design.md`](../specs/2026-12-16-launcher-l2-backup-restore-design.md)

## Global Constraints

- `CGO_ENABLED=0`; `internal/backup` must not import `github.com/egoist/mygo/...`.
- PostgreSQL password only via `PGPASSWORD` env; never in args, `slog`, or returned error strings (pass through `config.RedactSecrets` and literal password replacement).
- Archive entries use `zip.Store`; entry names: `db.dump`, `media/<rel-with-forward-slashes>`, `manifest.json` (written last).
- File name: `openpos-<YYYYMMDD>-<HHMMSS>-<kind>.opbak`, host local time; kinds `manual|auto|prestop|safety`.
- `manifest.format_version = 1`; `schema_version` matches `^\d{6}_.+\.sql$`, compared by 6-digit prefix.
- Never archive `.env`, DB password, `launcher.json`, runtimes, logs, `pgdata`.
- Config `schema_version: 2`; backup defaults `auto_enabled=true, interval_hours=2, backup_before_stop=true, keep_all_hours=48, keep_daily_days=14, secondary_dir=""`; intervals `{1,2,4,6,12,24}`; `keep_all_hours` 24–168; `keep_daily_days` 1–90; v1→v2 sets `auto_enabled=true`.
- Scheduler: tick 1 min, startup grace 2 min, retry 15 min after failure, notify at 3 consecutive failures, pre-stop skipped if success < 10 min ago.
- Retention only after a successful backup; only `auto`/`prestop`; never delete newest successful entry in a location.
- Restore: refuse newer schema; safety backup first; temp DB `<db>_restore`; prev DB `<db>_prev_<YYYYMMDDHHMMSS>`; journal `backups/.restore-journal.json`; server start uses the supervisor's 30 s health timeout.
- All UI strings Vietnamese, exactly as in the spec. Zero emoji. MyGo rules: state in `ui.Signal`/`ui.NewSignalFunc`, background updates via `c.Post`, cleanup via `ui.OnCleanup`.
- Launcher tests: stdlib `testing` (match existing style). Server tests: testify (match existing style).
- Run launcher commands from `apps/launcher`, server commands from `apps/server`.

---

## File Map

| Path | Action | Responsibility |
| --- | --- | --- |
| `apps/server/internal/platform/database/migrations_info.go` | Create | `LatestEmbeddedMigration()` |
| `apps/server/internal/platform/database/migrations_info_test.go` | Create | Unit tests (no build tag) |
| `apps/server/cmd/api/main.go` | Modify | `handleCLIFlags` with `-version` and `-schema-version` |
| `apps/server/cmd/api/main_test.go` | Modify | Flag tests |
| `spec/decisions.md` | Modify | ADR-078 |
| `apps/launcher/internal/config/config.go` | Modify | Schema v2, `BackupConfig`, validation, migration |
| `apps/launcher/internal/config/config_test.go` | Modify | v2 tests |
| `apps/launcher/internal/workspace/workspace.go` | Modify | Export `FreeDiskSpace` |
| `apps/launcher/internal/backup/errors.go` | Create | Sentinel errors |
| `apps/launcher/internal/backup/manifest.go` | Create | `Kind`, file naming, `Manifest`, schema compare |
| `apps/launcher/internal/backup/archive.go` | Create | `Writer`, `Reader`, Zip Slip guard |
| `apps/launcher/internal/backup/retention.go` | Create | `Policy`, `Prune` |
| `apps/launcher/internal/backup/schedule.go` | Create | `ShouldRunAuto`, `NextDue`, `Scheduler` |
| `apps/launcher/internal/backup/pgtools.go` | Create | `PGTools`, `ExecPGTools`, `CmdRunner` |
| `apps/launcher/internal/backup/catalog.go` | Create | `Entry`, `Scan`, `Merge`, `NewestSuccess`, `CleanupPartials` |
| `apps/launcher/internal/backup/engine.go` | Create | `Engine`, `Deps`, `Create`, `Progress` |
| `apps/launcher/internal/backup/inspect.go` | Create | `Inspect`, `SchemaProbe`, `BinarySchemaProbe` |
| `apps/launcher/internal/backup/journal.go` | Create | `Journal`, read/write |
| `apps/launcher/internal/backup/restore.go` | Create | `Restore`, `RecoverInterrupted`, `ServiceControl` |
| `apps/launcher/internal/backup/*_test.go` | Create | Unit tests with fakes |
| `apps/launcher/internal/backup/integration_test.go` | Create | `//go:build integration` real PG 18 |
| `apps/launcher/internal/app/cmdrunner.go` | Create | Shared hidden-console runner |
| `apps/launcher/internal/app/wizard.go` | Modify | Use shared runner |
| `apps/launcher/internal/app/backup.go` | Create | `backupController`, `BackupStatus`, Coordinator methods |
| `apps/launcher/internal/app/backup_test.go` | Create | Controller tests |
| `apps/launcher/internal/app/coordinator.go` | Modify | Own controller, lifecycle hooks |
| `apps/launcher/internal/ui/backup.go` | Create | "Sao lưu" tab + restore screen |
| `apps/launcher/internal/ui/backup_format.go` | Create | Pure label/format helpers |
| `apps/launcher/internal/ui/backup_test.go` | Create | Headless UI + formatter tests |
| `apps/launcher/internal/ui/icons.go` | Modify | `IconArchive` |
| `apps/launcher/internal/ui/wizard.go` | Modify | `DialogHooks.ConfirmAction` |
| `apps/launcher/internal/ui/shell.go` | Modify | Nav item, footer row, restore lock |
| `apps/launcher/internal/ui/overview.go` | Modify | "Dừng tất cả" → `StopAllServices`, disable during restore |
| `apps/launcher/internal/ui/settings.go` | Modify | Replace L2 preview with link |
| `apps/launcher/tray.go` | Modify | "Sao lưu ngay", stop via coordinator, tooltip |
| `apps/launcher/main.go` | Modify | `ConfirmAction`, quit pre-stop backup |
| `ROADMAP.md` | Modify | L2 delivered line |

---

### Task 1: Server `--schema-version` flag + ADR-078

**Files:**
- Create: `apps/server/internal/platform/database/migrations_info.go`
- Create: `apps/server/internal/platform/database/migrations_info_test.go`
- Modify: `apps/server/cmd/api/main.go:52-58`
- Modify: `apps/server/cmd/api/main_test.go`
- Modify: `spec/decisions.md` (append)

**Interfaces:**
- Produces: `database.LatestEmbeddedMigration() (string, error)`; CLI `open-pos.exe --schema-version` → one stdout line `000028_use_uuidv7_defaults.sql`, exit 0; error → stderr, exit 1.

- [ ] **Step 1: Write the failing database test**

`apps/server/internal/platform/database/migrations_info_test.go`:

```go
package database

import (
	"io/fs"
	"regexp"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLatestMigration_PicksLexicallyGreatestSQLFile(t *testing.T) {
	fsys := fstest.MapFS{
		"migrations/000001_init.sql":     {Data: []byte("--")},
		"migrations/000010_tables.sql":   {Data: []byte("--")},
		"migrations/000002_auth.sql":     {Data: []byte("--")},
		"migrations/README.md":           {Data: []byte("x")},
		"migrations/zz_dir/ignored.sql":  {Data: []byte("--")},
	}
	got, err := latestMigration(fsys)
	require.NoError(t, err)
	assert.Equal(t, "000010_tables.sql", got)
}

func TestLatestMigration_EmptyIsError(t *testing.T) {
	_, err := latestMigration(fstest.MapFS{"migrations/README.md": {Data: []byte("x")}})
	require.Error(t, err)
}

func TestLatestEmbeddedMigration_MatchesLastEmbeddedFile(t *testing.T) {
	entries, err := fs.ReadDir(migrationFS, "migrations")
	require.NoError(t, err)
	var last string
	for _, e := range entries {
		if !e.IsDir() {
			last = e.Name()
		}
	}
	got, err := LatestEmbeddedMigration()
	require.NoError(t, err)
	assert.Equal(t, last, got)
	assert.Regexp(t, regexp.MustCompile(`^\d{6}_.+\.sql$`), got)
}
```

- [ ] **Step 2: Run it to verify it fails**

Run: `go test ./internal/platform/database/ -run LatestMigration -v` (from `apps/server`)
Expected: FAIL — `undefined: latestMigration`.

- [ ] **Step 3: Implement**

`apps/server/internal/platform/database/migrations_info.go`:

```go
package database

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"
)

// LatestEmbeddedMigration returns the newest embedded migration filename,
// exactly as runMigrations records it in schema_migrations.version
// (for example "000028_use_uuidv7_defaults.sql"). It reads the same embedded
// FS and sorted listing the migrator uses, so it cannot drift from what is
// applied. It never touches a database.
func LatestEmbeddedMigration() (string, error) {
	return latestMigration(migrationFS)
}

func latestMigration(fsys fs.FS) (string, error) {
	entries, err := fs.ReadDir(fsys, "migrations")
	if err != nil {
		return "", fmt.Errorf("read embedded migrations: %w", err)
	}
	latest := ""
	for _, e := range entries { // fs.ReadDir returns entries sorted by filename
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".sql") {
			continue
		}
		latest = e.Name()
	}
	if latest == "" {
		return "", errors.New("no embedded migrations found")
	}
	return latest, nil
}
```

- [ ] **Step 4: Run database tests**

Run: `go test ./internal/platform/database/ -run LatestMigration -v`
Expected: PASS (3 tests).

- [ ] **Step 5: Write the failing CLI test**

Append to `apps/server/cmd/api/main_test.go` (add `"bytes"`, `"strings"` and the `database` import to the import block):

```go
func TestHandleCLIFlags(t *testing.T) {
	t.Run("schema-version prints latest embedded migration and exits 0 without env", func(t *testing.T) {
		t.Setenv("DATABASE_URL", "")
		var out, errOut bytes.Buffer
		handled, code := handleCLIFlags([]string{"--schema-version"}, &out, &errOut)
		require.True(t, handled)
		assert.Equal(t, 0, code)
		want, err := database.LatestEmbeddedMigration()
		require.NoError(t, err)
		assert.Equal(t, want+"\n", out.String())
		assert.Empty(t, errOut.String())
	})

	t.Run("single-dash form works", func(t *testing.T) {
		var out, errOut bytes.Buffer
		handled, code := handleCLIFlags([]string{"-schema-version"}, &out, &errOut)
		require.True(t, handled)
		assert.Equal(t, 0, code)
		assert.Equal(t, 1, strings.Count(out.String(), "\n"))
	})

	t.Run("version keeps its existing output", func(t *testing.T) {
		var out, errOut bytes.Buffer
		handled, code := handleCLIFlags([]string{"--version"}, &out, &errOut)
		require.True(t, handled)
		assert.Equal(t, 0, code)
		assert.Equal(t, buildinfo.Summary()+"\n", out.String())
	})

	t.Run("no flags continues to server startup", func(t *testing.T) {
		var out, errOut bytes.Buffer
		handled, _ := handleCLIFlags(nil, &out, &errOut)
		assert.False(t, handled)
		assert.Empty(t, out.String())
	})

	t.Run("unknown flag exits 2", func(t *testing.T) {
		var out, errOut bytes.Buffer
		handled, code := handleCLIFlags([]string{"--nope"}, &out, &errOut)
		require.True(t, handled)
		assert.Equal(t, 2, code)
	})
}
```

Import path for database: `github.com/Mirai3103/open-pos/apps/server/internal/platform/database` (already imported by `main.go`; verify with `Select-String -Path cmd\api\main.go -Pattern 'platform/database'`).

- [ ] **Step 6: Run to verify it fails**

Run: `go test ./cmd/api/ -run TestHandleCLIFlags -v`
Expected: FAIL — `undefined: handleCLIFlags`.

- [ ] **Step 7: Implement `handleCLIFlags` and use it in `main`**

In `apps/server/cmd/api/main.go`, replace lines 53-58 (the `showVersion` block) with:

```go
	if handled, code := handleCLIFlags(os.Args[1:], os.Stdout, os.Stderr); handled {
		os.Exit(code)
	}
```

and add below `main` (add `"io"` and `"errors"` imports if missing):

```go
// handleCLIFlags processes informational flags before any side effect
// (logger, .env, database). handled=true means the process must exit with code.
func handleCLIFlags(args []string, stdout, stderr io.Writer) (handled bool, code int) {
	fs := flag.NewFlagSet("open-pos", flag.ContinueOnError)
	fs.SetOutput(stderr)
	showVersion := fs.Bool("version", false, "print build version and exit")
	showSchema := fs.Bool("schema-version", false,
		"print the newest embedded database migration (one line, e.g. 000028_use_uuidv7_defaults.sql) and exit")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return true, 0
		}
		return true, 2
	}
	switch {
	case *showVersion:
		fmt.Fprintln(stdout, buildinfo.Summary())
		return true, 0
	case *showSchema:
		v, err := database.LatestEmbeddedMigration()
		if err != nil {
			fmt.Fprintln(stderr, err)
			return true, 1
		}
		fmt.Fprintln(stdout, v)
		return true, 0
	}
	return false, 0
}
```

Remove the now-unused global `flag.Parse()` usage. Keep the `flag` import (used by `flag.NewFlagSet`).

- [ ] **Step 8: Run server tests and build**

Run: `go test ./cmd/api/ ./internal/platform/database/ -v` then `go build ./...` then `go run ./cmd/api --schema-version`
Expected: PASS; build ok; prints the last migration filename.

- [ ] **Step 9: Append ADR-078 to `spec/decisions.md`**

```markdown
## ADR-078: `open-pos --schema-version` CLI contract for launcher restore compatibility

* **Decision Date:** 2026-12-16
* **Status:** Accepted
* **Context:** Launcher L2 restores `.opbak` backups produced by possibly different `open-pos.exe` versions. The migrator skips applied migrations but does not reject databases containing migrations unknown to the binary, so restoring a backup from a newer build onto an older binary would silently run on an incompatible schema.
* **Decision:** `open-pos.exe --schema-version` (and `-schema-version`) prints exactly one line to stdout — the newest embedded migration filename as stored in `schema_migrations.version` (e.g. `000028_use_uuidv7_defaults.sql`) — and exits `0`; failures print to stderr and exit `1`. It is handled before logger setup, `.env` loading, and database access. The value comes from `database.LatestEmbeddedMigration()`, which reads the same embedded FS and sorted listing as `runMigrations`. Versions compare by their 6-digit numeric prefix. `/health` does not expose schema identity.
* **Rejected:** Adding schema identity to `/health` (unauthenticated surface, server must be running); comparing against the live database's max migration only (wrong when the live DB is empty or damaged — kept only as the Launcher's fallback for older binaries).
* **Consequences:** The Launcher refuses restoring backups from newer schemas. Phase 12's startup compatibility check and the L3 updater reuse the same function and comparison rule.
```

- [ ] **Step 10: Commit**

```bash
git add apps/server/internal/platform/database/migrations_info.go apps/server/internal/platform/database/migrations_info_test.go apps/server/cmd/api/main.go apps/server/cmd/api/main_test.go spec/decisions.md
git commit -m "feat(server): add --schema-version CLI flag (ADR-078)"
```

---

### Task 2: Launcher config schema v2 + exported disk helper

**Files:**
- Modify: `apps/launcher/internal/config/config.go`
- Modify: `apps/launcher/internal/config/config_test.go`
- Modify: `apps/launcher/internal/workspace/workspace.go` (append exported wrapper)

**Interfaces:**
- Produces:
  - `config.CurrentSchemaVersion = 2`
  - `config.BackupConfig{AutoEnabled bool; IntervalHours int; BackupBeforeStop bool; KeepAllHours int; KeepDailyDays int; SecondaryDir string}`
  - `config.DefaultBackup() BackupConfig`, `config.AllowedBackupIntervals = []int{1,2,4,6,12,24}`
  - `(BackupConfig) Validate() error`, `(BackupConfig) ValidateLocation(dataRoot string) error`, `config.SameVolume(a, b string) bool`
  - `workspace.FreeDiskSpace(dir string) (uint64, error)`

- [ ] **Step 1: Write failing tests** — append to `config_test.go` (add `"encoding/json"` import):

```go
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
	if cfg.SchemaVersion != 2 {
		t.Fatalf("schema_version = %d, want 2", cfg.SchemaVersion)
	}
	if cfg.Backup != DefaultBackup() || !cfg.Backup.AutoEnabled {
		t.Fatalf("backup = %+v, want defaults with auto enabled", cfg.Backup)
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
	raw, _ := json.Marshal(map[string]any{"schema_version": 3})
	_ = os.WriteFile(path, raw, 0o644)
	if _, err := Load(path); err == nil {
		t.Fatal("expected error for newer schema_version")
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
```

- [ ] **Step 2: Run to verify failure**

Run: `go test ./internal/config/ -v`
Expected: FAIL — `undefined: DefaultBackup` (compile error).

- [ ] **Step 3: Implement in `config.go`**

Replace `const CurrentSchemaVersion = 1` with `2`. Replace the `BackupConfig` type with:

```go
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
	rel, err := filepath.Rel(filepath.Clean(dataRoot), filepath.Clean(dir))
	if err == nil && (rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))) {
		return fmt.Errorf("thư mục sao lưu phụ không được nằm trong thư mục dữ liệu %s", dataRoot)
	}
	return nil
}

// SameVolume reports whether two absolute paths share a volume (drive letter / UNC share).
func SameVolume(a, b string) bool {
	return strings.EqualFold(filepath.VolumeName(filepath.Clean(a)), filepath.VolumeName(filepath.Clean(b)))
}
```

Add imports `"path/filepath"`, `"slices"`, `"strings"`. In `Default()` add `Backup: DefaultBackup(),`. In `Validate()` add before `return nil`:

```go
	if err := c.Backup.Validate(); err != nil {
		return err
	}
```

Replace `Load` with:

```go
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
	cfg.SchemaVersion = CurrentSchemaVersion
	if cfg.UI.Theme == "" {
		cfg.UI.Theme = ThemeSystem
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}
```

- [ ] **Step 4: Export the disk helper** — append to `apps/launcher/internal/workspace/workspace.go`:

```go
// FreeDiskSpace returns bytes available to the current user on dir's volume.
func FreeDiskSpace(dir string) (uint64, error) { return freeDiskSpace(dir) }
```

- [ ] **Step 5: Run all launcher tests**

Run: `go test ./...`
Expected: PASS. If any existing test asserts `SchemaVersion == 1` or compares a full `Config` literal lacking backup defaults, update it to use `CurrentSchemaVersion` / `Default()`.

- [ ] **Step 6: Commit**

```bash
git add apps/launcher/internal/config apps/launcher/internal/workspace/workspace.go
git commit -m "feat(launcher): launcher.json schema v2 with backup settings"
```

---

### Task 3: Backup kinds, file naming, manifest, sentinel errors

**Files:**
- Create: `apps/launcher/internal/backup/errors.go`
- Create: `apps/launcher/internal/backup/manifest.go`
- Test: `apps/launcher/internal/backup/manifest_test.go`

**Interfaces:**
- Produces:
  - `type Kind string`; `KindManual, KindAuto, KindPreStop, KindSafety`; `(Kind) Valid() bool`; `(Kind) Retained() bool` (auto/prestop); `(Kind) CountsAsSuccess() bool` (not safety)
  - `const FileExt = ".opbak"`; `FileName(kind Kind, at time.Time) string`; `ParseFileName(name string, loc *time.Location) (Kind, time.Time, bool)`
  - `const FormatVersion = 1`; `EntryManifest = "manifest.json"`, `EntryDump = "db.dump"`, `MediaPrefix = "media/"`
  - `type ManifestFile struct{Path string; Size int64; SHA256 string}`
  - `type Manifest struct{FormatVersion int; Kind Kind; CreatedAt time.Time; CreatedAtLocal string; AppVersion, SchemaVersion, PGVersion, Database string; MediaCount int; MediaBytes int64; Files []ManifestFile}`; `(Manifest) Validate() error`; `(Manifest) File(path string) (ManifestFile, bool)`
  - `SchemaSeq(v string) (int, error)`; `CompareSchema(a, b string) (int, error)`; `ValidSchemaVersion(v string) bool`
  - Errors: `ErrUnsupportedFormat, ErrChecksumMismatch, ErrUnsafePath, ErrNewerSchema, ErrUnknownInstalledSchema, ErrMissingTools, ErrPostgresNotRunning, ErrInsufficientSpace, ErrVerifyFailed, ErrBusy, ErrSafetyBackupFailed, ErrRestoreRolledBack, ErrProtectedBackup`

- [ ] **Step 1: Write failing tests** — `manifest_test.go`:

```go
package backup

import (
	"errors"
	"testing"
	"time"
)

func TestFileNameRoundTrip(t *testing.T) {
	loc := time.FixedZone("ICT", 7*3600)
	at := time.Date(2026, 12, 16, 23, 59, 0, 0, loc)
	name := FileName(KindAuto, at)
	if name != "openpos-20261216-235900-auto.opbak" {
		t.Fatalf("name = %q", name)
	}
	kind, got, ok := ParseFileName(name, loc)
	if !ok || kind != KindAuto || !got.Equal(at) {
		t.Fatalf("parse = %v %v %v", kind, got, ok)
	}
}

func TestParseFileNameRejectsForeignNames(t *testing.T) {
	loc := time.UTC
	for _, n := range []string{"notes.txt", "openpos-2026-auto.opbak", "openpos-20261216-235900-weird.opbak", "openpos-20261216-235900-auto.opbak.part"} {
		if _, _, ok := ParseFileName(n, loc); ok {
			t.Errorf("ParseFileName(%q) ok, want false", n)
		}
	}
}

func TestKindPredicates(t *testing.T) {
	if !KindAuto.Retained() || !KindPreStop.Retained() || KindManual.Retained() || KindSafety.Retained() {
		t.Fatal("Retained mismatch")
	}
	if KindSafety.CountsAsSuccess() || !KindManual.CountsAsSuccess() {
		t.Fatal("CountsAsSuccess mismatch")
	}
	if Kind("x").Valid() {
		t.Fatal("unknown kind valid")
	}
}

func TestCompareSchema(t *testing.T) {
	c, err := CompareSchema("000028_a.sql", "000027_b.sql")
	if err != nil || c != 1 {
		t.Fatalf("got %d %v", c, err)
	}
	c, _ = CompareSchema("000027_b.sql", "000027_c.sql")
	if c != 0 {
		t.Fatalf("same prefix compare = %d", c)
	}
	if _, err := CompareSchema("bad", "000001_x.sql"); err == nil {
		t.Fatal("expected error")
	}
}

func validManifest() Manifest {
	return Manifest{
		FormatVersion: FormatVersion, Kind: KindManual, CreatedAt: time.Now().UTC(),
		SchemaVersion: "000028_use_uuidv7_defaults.sql", Database: "cafe_pos",
		Files: []ManifestFile{{Path: EntryDump, Size: 1, SHA256: "00"}},
	}
}

func TestManifestValidate(t *testing.T) {
	if err := validManifest().Validate(); err != nil {
		t.Fatalf("valid manifest: %v", err)
	}
	m := validManifest()
	m.FormatVersion = 2
	if err := m.Validate(); !errors.Is(err, ErrUnsupportedFormat) {
		t.Fatalf("want ErrUnsupportedFormat, got %v", err)
	}
	m = validManifest()
	m.SchemaVersion = ""
	if err := m.Validate(); !errors.Is(err, ErrUnsupportedFormat) {
		t.Fatalf("missing schema: %v", err)
	}
	m = validManifest()
	m.Files = nil
	if err := m.Validate(); !errors.Is(err, ErrUnsupportedFormat) {
		t.Fatalf("missing dump: %v", err)
	}
}
```

- [ ] **Step 2: Run to verify failure**

Run: `go test ./internal/backup/ -v`
Expected: FAIL — package has no non-test Go files / undefined symbols.

- [ ] **Step 3: Implement `errors.go`**

```go
package backup

import "errors"

var (
	ErrUnsupportedFormat      = errors.New("định dạng bản sao lưu không được hỗ trợ")
	ErrChecksumMismatch       = errors.New("bản sao lưu bị hỏng (sai mã kiểm tra)")
	ErrUnsafePath             = errors.New("bản sao lưu chứa đường dẫn không an toàn")
	ErrNewerSchema            = errors.New("bản sao lưu được tạo bởi Open POS mới hơn. Hãy cập nhật Open POS trước khi khôi phục")
	ErrUnknownInstalledSchema = errors.New("không xác định được phiên bản dữ liệu của Open POS đang cài")
	ErrMissingTools           = errors.New("thiếu công cụ PostgreSQL (pg_dump.exe, pg_restore.exe, psql.exe)")
	ErrPostgresNotRunning     = errors.New("cần bật PostgreSQL trước khi sao lưu")
	ErrInsufficientSpace      = errors.New("không đủ dung lượng đĩa")
	ErrVerifyFailed           = errors.New("bản sao lưu vừa tạo không vượt qua bước kiểm tra")
	ErrBusy                   = errors.New("đang có thao tác sao lưu hoặc khôi phục khác")
	ErrSafetyBackupFailed     = errors.New("không tạo được bản an toàn trước khi khôi phục")
	ErrRestoreRolledBack      = errors.New("khôi phục thất bại, đã quay về dữ liệu trước đó")
	ErrProtectedBackup        = errors.New("không thể xóa bản sao lưu thành công mới nhất")
)
```

- [ ] **Step 4: Implement `manifest.go`**

```go
package backup

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type Kind string

const (
	KindManual  Kind = "manual"
	KindAuto    Kind = "auto"
	KindPreStop Kind = "prestop"
	KindSafety  Kind = "safety"
)

func (k Kind) Valid() bool {
	switch k {
	case KindManual, KindAuto, KindPreStop, KindSafety:
		return true
	}
	return false
}

// Retained reports whether retention may delete backups of this kind.
func (k Kind) Retained() bool { return k == KindAuto || k == KindPreStop }

// CountsAsSuccess reports whether a backup of this kind resets the schedule.
func (k Kind) CountsAsSuccess() bool { return k.Valid() && k != KindSafety }

const (
	FileExt        = ".opbak"
	FormatVersion  = 1
	EntryManifest  = "manifest.json"
	EntryDump      = "db.dump"
	MediaPrefix    = "media/"
	nameTimeLayout = "20060102-150405"
)

var fileNameRe = regexp.MustCompile(`^openpos-(\d{8}-\d{6})-([a-z]+)\.opbak$`)

func FileName(kind Kind, at time.Time) string {
	return "openpos-" + at.Format(nameTimeLayout) + "-" + string(kind) + FileExt
}

func ParseFileName(name string, loc *time.Location) (Kind, time.Time, bool) {
	m := fileNameRe.FindStringSubmatch(name)
	if m == nil {
		return "", time.Time{}, false
	}
	kind := Kind(m[2])
	if !kind.Valid() {
		return "", time.Time{}, false
	}
	at, err := time.ParseInLocation(nameTimeLayout, m[1], loc)
	if err != nil {
		return "", time.Time{}, false
	}
	return kind, at, true
}

type ManifestFile struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

type Manifest struct {
	FormatVersion  int            `json:"format_version"`
	Kind           Kind           `json:"kind"`
	CreatedAt      time.Time      `json:"created_at"`
	CreatedAtLocal string         `json:"created_at_local"`
	AppVersion     string         `json:"app_version"`
	SchemaVersion  string         `json:"schema_version"`
	PGVersion      string         `json:"pg_version"`
	Database       string         `json:"database"`
	MediaCount     int            `json:"media_count"`
	MediaBytes     int64          `json:"media_bytes"`
	Files          []ManifestFile `json:"files"`
}

func (m Manifest) File(path string) (ManifestFile, bool) {
	for _, f := range m.Files {
		if f.Path == path {
			return f, true
		}
	}
	return ManifestFile{}, false
}

func (m Manifest) Validate() error {
	if m.FormatVersion != FormatVersion {
		return fmt.Errorf("%w: format_version %d", ErrUnsupportedFormat, m.FormatVersion)
	}
	if !m.Kind.Valid() {
		return fmt.Errorf("%w: kind %q", ErrUnsupportedFormat, m.Kind)
	}
	if !ValidSchemaVersion(m.SchemaVersion) {
		return fmt.Errorf("%w: thiếu hoặc sai schema_version", ErrUnsupportedFormat)
	}
	if _, ok := m.File(EntryDump); !ok {
		return fmt.Errorf("%w: thiếu %s", ErrUnsupportedFormat, EntryDump)
	}
	return nil
}

var schemaRe = regexp.MustCompile(`^(\d{6})_.+\.sql$`)

func ValidSchemaVersion(v string) bool { return schemaRe.MatchString(strings.TrimSpace(v)) }

func SchemaSeq(v string) (int, error) {
	m := schemaRe.FindStringSubmatch(strings.TrimSpace(v))
	if m == nil {
		return 0, fmt.Errorf("schema version không hợp lệ: %q", v)
	}
	return strconv.Atoi(m[1])
}

// CompareSchema returns -1, 0, +1 comparing a to b by numeric prefix.
func CompareSchema(a, b string) (int, error) {
	sa, err := SchemaSeq(a)
	if err != nil {
		return 0, err
	}
	sb, err := SchemaSeq(b)
	if err != nil {
		return 0, err
	}
	switch {
	case sa < sb:
		return -1, nil
	case sa > sb:
		return 1, nil
	}
	return 0, nil
}
```

- [ ] **Step 5: Run tests**

Run: `go test ./internal/backup/ -v`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add apps/launcher/internal/backup
git commit -m "feat(launcher/backup): kinds, file naming, manifest and errors"
```

---

### Task 4: `.opbak` archive writer/reader with Zip Slip guard

**Files:**
- Create: `apps/launcher/internal/backup/archive.go`
- Test: `apps/launcher/internal/backup/archive_test.go`

**Interfaces:**
- Consumes: `Manifest`, `ManifestFile`, entry constants, errors (Task 3)
- Produces:
  - `NewWriter(path string) (*Writer, error)`; `(*Writer) AddFile(name string, src io.Reader) (ManifestFile, error)`; `(*Writer) Files() []ManifestFile`; `(*Writer) Finish(m Manifest) error` (sets `m.Files = w.Files()`); `(*Writer) Abort()`
  - `OpenArchive(path string) (*Reader, error)`; `(*Reader) Manifest() Manifest`; `(*Reader) Verify(progress func(done, total int64)) error`; `(*Reader) ExtractFile(name, dst string) error`; `(*Reader) ExtractMedia(destDir string, progress func(done, total int64)) error`; `(*Reader) Close() error`
  - `validEntryName(name string) bool`; `safeJoin(root, rel string) (string, error)`

- [ ] **Step 1: Write failing tests** — `archive_test.go`:

```go
package backup

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeSample(t *testing.T, path string) Manifest {
	t.Helper()
	w, err := NewWriter(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.AddFile(EntryDump, strings.NewReader("DUMPDATA")); err != nil {
		t.Fatal(err)
	}
	if _, err := w.AddFile("media/items/a.webp", bytes.NewReader([]byte{1, 2, 3})); err != nil {
		t.Fatal(err)
	}
	m := validManifest()
	m.MediaCount, m.MediaBytes = 1, 3
	if err := w.Finish(m); err != nil {
		t.Fatal(err)
	}
	r, err := OpenArchive(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	return r.Manifest()
}

func TestArchiveRoundTripAndVerify(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.opbak")
	m := writeSample(t, path)
	if len(m.Files) != 2 || m.Files[0].Path != EntryDump || m.Files[0].Size != 8 || len(m.Files[0].SHA256) != 64 {
		t.Fatalf("manifest files = %+v", m.Files)
	}
	r, err := OpenArchive(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if err := r.Verify(nil); err != nil {
		t.Fatalf("Verify: %v", err)
	}
	for _, f := range r.zr.File {
		if f.Method != zip.Store {
			t.Errorf("%s method = %d, want Store", f.Name, f.Method)
		}
	}
	if r.zr.File[len(r.zr.File)-1].Name != EntryManifest {
		t.Error("manifest must be the last entry")
	}
	dest := t.TempDir()
	if err := r.ExtractMedia(dest, nil); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(dest, "items", "a.webp"))
	if !bytes.Equal(got, []byte{1, 2, 3}) {
		t.Fatalf("media = %v", got)
	}
	dump := filepath.Join(t.TempDir(), "db.dump")
	if err := r.ExtractFile(EntryDump, dump); err != nil {
		t.Fatal(err)
	}
}

// buildRawZip writes entries verbatim, plus a manifest describing manifestFiles.
func buildRawZip(t *testing.T, path string, entries map[string][]byte, manifestFiles []ManifestFile) {
	t.Helper()
	f, _ := os.Create(path)
	zw := zip.NewWriter(f)
	for name, data := range entries {
		w, _ := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store, Modified: time.Now()})
		_, _ = w.Write(data)
	}
	m := validManifest()
	m.Files = manifestFiles
	raw, _ := json.Marshal(m)
	w, _ := zw.CreateHeader(&zip.FileHeader{Name: EntryManifest, Method: zip.Store})
	_, _ = w.Write(raw)
	_ = zw.Close()
	_ = f.Close()
}

func TestOpenArchiveRejectsZipSlip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "evil.opbak")
	buildRawZip(t, path, map[string][]byte{"../evil.txt": []byte("x"), EntryDump: []byte("d")},
		[]ManifestFile{{Path: EntryDump, Size: 1, SHA256: sha256Hex([]byte("d"))}})
	if _, err := OpenArchive(path); !errors.Is(err, ErrUnsafePath) {
		t.Fatalf("want ErrUnsafePath, got %v", err)
	}
}

func TestVerifyDetectsTampering(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.opbak")
	buildRawZip(t, path, map[string][]byte{EntryDump: []byte("tampered")},
		[]ManifestFile{{Path: EntryDump, Size: 8, SHA256: sha256Hex([]byte("original"))}})
	r, err := OpenArchive(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if err := r.Verify(nil); !errors.Is(err, ErrChecksumMismatch) {
		t.Fatalf("want ErrChecksumMismatch, got %v", err)
	}
}

func TestVerifyRejectsUndeclaredEntries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "extra.opbak")
	buildRawZip(t, path, map[string][]byte{EntryDump: []byte("d"), "media/x.png": []byte("p")},
		[]ManifestFile{{Path: EntryDump, Size: 1, SHA256: sha256Hex([]byte("d"))}})
	r, err := OpenArchive(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if err := r.Verify(nil); !errors.Is(err, ErrChecksumMismatch) {
		t.Fatalf("want ErrChecksumMismatch for undeclared entry, got %v", err)
	}
}

func TestOpenArchiveRejectsMissingManifest(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nomanifest.opbak")
	f, _ := os.Create(path)
	zw := zip.NewWriter(f)
	w, _ := zw.Create(EntryDump)
	_, _ = w.Write([]byte("d"))
	_ = zw.Close()
	_ = f.Close()
	if _, err := OpenArchive(path); !errors.Is(err, ErrUnsupportedFormat) {
		t.Fatalf("want ErrUnsupportedFormat, got %v", err)
	}
}

func TestValidEntryName(t *testing.T) {
	good := []string{"db.dump", "media/a/b.png", "manifest.json"}
	bad := []string{"../x", "/abs", `media\win.png`, "media/../../x", "C:/x", "", "media//x", "./x"}
	for _, n := range good {
		if !validEntryName(n) {
			t.Errorf("%q should be valid", n)
		}
	}
	for _, n := range bad {
		if validEntryName(n) {
			t.Errorf("%q should be invalid", n)
		}
	}
}
```

- [ ] **Step 2: Run to verify failure**

Run: `go test ./internal/backup/ -run 'Archive|ZipSlip|Verify|EntryName|Manifest' -v`
Expected: FAIL — `undefined: NewWriter`.

- [ ] **Step 3: Implement `archive.go`**

```go
package backup

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

type Writer struct {
	path  string
	f     *os.File
	zw    *zip.Writer
	files []ManifestFile
	done  bool
}

// NewWriter creates path exclusively; callers write to a ".part" path and rename after Finish.
func NewWriter(p string) (*Writer, error) {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, fmt.Errorf("tạo tệp sao lưu: %w", err)
	}
	return &Writer{path: p, f: f, zw: zip.NewWriter(f)}, nil
}

func (w *Writer) AddFile(name string, src io.Reader) (ManifestFile, error) {
	if !validEntryName(name) || name == EntryManifest {
		return ManifestFile{}, fmt.Errorf("%w: %q", ErrUnsafePath, name)
	}
	dst, err := w.zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store, Modified: time.Now()})
	if err != nil {
		return ManifestFile{}, err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(dst, h), src)
	if err != nil {
		return ManifestFile{}, fmt.Errorf("ghi %s: %w", name, err)
	}
	mf := ManifestFile{Path: name, Size: n, SHA256: hex.EncodeToString(h.Sum(nil))}
	w.files = append(w.files, mf)
	return mf, nil
}

func (w *Writer) Files() []ManifestFile { return append([]ManifestFile(nil), w.files...) }

// Finish writes manifest.json last, flushes, fsyncs and closes the file.
func (w *Writer) Finish(m Manifest) error {
	m.Files = w.Files()
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	dst, err := w.zw.CreateHeader(&zip.FileHeader{Name: EntryManifest, Method: zip.Store, Modified: time.Now()})
	if err != nil {
		return err
	}
	if _, err := dst.Write(raw); err != nil {
		return err
	}
	if err := w.zw.Close(); err != nil {
		return err
	}
	if err := w.f.Sync(); err != nil {
		return err
	}
	w.done = true
	return w.f.Close()
}

// Abort closes and removes an unfinished archive. Safe to call after Finish (no-op).
func (w *Writer) Abort() {
	if w.done {
		return
	}
	_ = w.zw.Close()
	_ = w.f.Close()
	_ = os.Remove(w.path)
	w.done = true
}

type Reader struct {
	zr       *zip.ReadCloser
	manifest Manifest
	entries  map[string]*zip.File
}

func OpenArchive(p string) (*Reader, error) {
	zr, err := zip.OpenReader(p)
	if err != nil {
		if errors.Is(err, zip.ErrInsecurePath) {
			if zr != nil {
				_ = zr.Close()
			}
			return nil, fmt.Errorf("%w: %v", ErrUnsafePath, err)
		}
		return nil, fmt.Errorf("%w: %v", ErrUnsupportedFormat, err)
	}
	r := &Reader{zr: zr, entries: make(map[string]*zip.File, len(zr.File))}
	for _, f := range zr.File {
		if !validEntryName(f.Name) {
			_ = zr.Close()
			return nil, fmt.Errorf("%w: %q", ErrUnsafePath, f.Name)
		}
		if _, dup := r.entries[f.Name]; dup {
			_ = zr.Close()
			return nil, fmt.Errorf("%w: trùng mục %q", ErrUnsupportedFormat, f.Name)
		}
		r.entries[f.Name] = f
	}
	mf, ok := r.entries[EntryManifest]
	if !ok {
		_ = zr.Close()
		return nil, fmt.Errorf("%w: thiếu %s", ErrUnsupportedFormat, EntryManifest)
	}
	rc, err := mf.Open()
	if err != nil {
		_ = zr.Close()
		return nil, err
	}
	defer rc.Close()
	if err := json.NewDecoder(io.LimitReader(rc, 64<<20)).Decode(&r.manifest); err != nil {
		_ = zr.Close()
		return nil, fmt.Errorf("%w: manifest: %v", ErrUnsupportedFormat, err)
	}
	if err := r.manifest.Validate(); err != nil {
		_ = zr.Close()
		return nil, err
	}
	for _, f := range r.manifest.Files {
		if !validEntryName(f.Path) {
			_ = zr.Close()
			return nil, fmt.Errorf("%w: %q", ErrUnsafePath, f.Path)
		}
	}
	return r, nil
}

func (r *Reader) Manifest() Manifest { return r.manifest }
func (r *Reader) Close() error       { return r.zr.Close() }

func (r *Reader) totalBytes() int64 {
	var t int64
	for _, f := range r.manifest.Files {
		t += f.Size
	}
	return t
}

// Verify checks every declared file exists with matching size and SHA256 and
// that the archive holds no undeclared entries.
func (r *Reader) Verify(progress func(done, total int64)) error {
	declared := make(map[string]bool, len(r.manifest.Files)+1)
	declared[EntryManifest] = true
	total, done := r.totalBytes(), int64(0)
	for _, mf := range r.manifest.Files {
		declared[mf.Path] = true
		n, err := r.hashEntry(mf, io.Discard)
		if err != nil {
			return err
		}
		done += n
		if progress != nil {
			progress(done, total)
		}
	}
	for name := range r.entries {
		if !declared[name] {
			return fmt.Errorf("%w: mục không khai báo %q", ErrChecksumMismatch, name)
		}
	}
	return nil
}

func (r *Reader) hashEntry(mf ManifestFile, dst io.Writer) (int64, error) {
	zf, ok := r.entries[mf.Path]
	if !ok {
		return 0, fmt.Errorf("%w: thiếu %q", ErrChecksumMismatch, mf.Path)
	}
	rc, err := zf.Open()
	if err != nil {
		return 0, err
	}
	defer rc.Close()
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(dst, h), rc)
	if err != nil {
		if errors.Is(err, zip.ErrChecksum) {
			return n, fmt.Errorf("%w: %s", ErrChecksumMismatch, mf.Path)
		}
		return n, err
	}
	if n != mf.Size || hex.EncodeToString(h.Sum(nil)) != mf.SHA256 {
		return n, fmt.Errorf("%w: %s", ErrChecksumMismatch, mf.Path)
	}
	return n, nil
}

// ExtractFile streams one declared entry to dst, verifying its checksum.
func (r *Reader) ExtractFile(name, dst string) error {
	mf, ok := r.manifest.File(name)
	if !ok {
		return fmt.Errorf("%w: thiếu %q", ErrUnsupportedFormat, name)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := r.hashEntry(mf, f); err != nil {
		_ = f.Close()
		_ = os.Remove(dst)
		return err
	}
	return f.Close()
}

// ExtractMedia writes every media/ entry under destDir (Zip Slip guarded).
func (r *Reader) ExtractMedia(destDir string, progress func(done, total int64)) error {
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return err
	}
	var total, done int64
	for _, mf := range r.manifest.Files {
		if strings.HasPrefix(mf.Path, MediaPrefix) {
			total += mf.Size
		}
	}
	for _, mf := range r.manifest.Files {
		rel, ok := strings.CutPrefix(mf.Path, MediaPrefix)
		if !ok {
			continue
		}
		target, err := safeJoin(destDir, rel)
		if err != nil {
			return err
		}
		if err := r.ExtractFile(mf.Path, target); err != nil {
			return err
		}
		done += mf.Size
		if progress != nil {
			progress(done, total)
		}
	}
	return nil
}

func validEntryName(name string) bool {
	if name == "" || strings.ContainsAny(name, `\:`) || strings.HasPrefix(name, "/") {
		return false
	}
	if path.Clean(name) != name {
		return false
	}
	for _, seg := range strings.Split(name, "/") {
		if seg == ".." || seg == "." || seg == "" {
			return false
		}
	}
	return true
}

func safeJoin(root, rel string) (string, error) {
	if !validEntryName(rel) {
		return "", fmt.Errorf("%w: %q", ErrUnsafePath, rel)
	}
	target := filepath.Join(root, filepath.FromSlash(rel))
	r, err := filepath.Rel(root, target)
	if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) || filepath.IsAbs(r) {
		return "", fmt.Errorf("%w: %q", ErrUnsafePath, rel)
	}
	return target, nil
}

func sha256Hex(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
```

- [ ] **Step 4: Run tests**

Run: `go test ./internal/backup/ -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add apps/launcher/internal/backup
git commit -m "feat(launcher/backup): .opbak archive writer/reader with checksum and Zip Slip guard"
```

---

### Task 5: Retention (`Prune`) and catalog entry type

**Files:**
- Create: `apps/launcher/internal/backup/catalog.go` (types only in this task; scanning in Task 7)
- Create: `apps/launcher/internal/backup/retention.go`
- Test: `apps/launcher/internal/backup/retention_test.go`

**Interfaces:**
- Produces:
  - `type Location string`; `LocationLocal = "local"`, `LocationSecondary = "secondary"`
  - `type Entry struct{Path string; Name string; Location Location; Kind Kind; CreatedAt time.Time; SizeBytes int64; AppVersion string; SchemaVersion string; MediaCount int; Broken bool; BrokenReason string}`
  - `NewestSuccess(entries []Entry) (Entry, bool)` (ignores `Broken` and non-success kinds)
  - `type Policy struct{KeepAll time.Duration; KeepDailyDays int}`; `PolicyFromConfig(b config.BackupConfig) Policy`
  - `Prune(entries []Entry, now time.Time, loc *time.Location, p Policy) []Entry`

- [ ] **Step 1: Write failing tests** — `retention_test.go`:

```go
package backup

import (
	"slices"
	"testing"
	"time"
)

var ict = time.FixedZone("ICT", 7*3600)

func entryAt(kind Kind, at time.Time) Entry {
	return Entry{Name: FileName(kind, at), Path: FileName(kind, at), Kind: kind, CreatedAt: at, Location: LocationLocal}
}

func names(es []Entry) []string {
	out := make([]string, 0, len(es))
	for _, e := range es {
		out = append(out, e.Name)
	}
	slices.Sort(out)
	return out
}

func TestPrune_KeepsEverythingInsideKeepAllWindow(t *testing.T) {
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, ict)
	var es []Entry
	for h := 0; h < 48; h += 2 {
		es = append(es, entryAt(KindAuto, now.Add(-time.Duration(h)*time.Hour)))
	}
	if got := Prune(es, now, ict, Policy{KeepAll: 48 * time.Hour, KeepDailyDays: 14}); len(got) != 0 {
		t.Fatalf("pruned %v, want none", names(got))
	}
}

func TestPrune_KeepsNewestPerDayThenDeletesOlderThanWindow(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, ict)
	p := Policy{KeepAll: 48 * time.Hour, KeepDailyDays: 4} // daily slots: 20th, 19th, 18th, 17th
	d17a := entryAt(KindAuto, time.Date(2026, 12, 17, 22, 0, 0, 0, ict)) // older than 48h, newest of the 17th -> kept
	d17b := entryAt(KindAuto, time.Date(2026, 12, 17, 8, 0, 0, 0, ict))  // second of the 17th -> deleted
	d16 := entryAt(KindPreStop, time.Date(2026, 12, 16, 23, 0, 0, 0, ict)) // 4 calendar days ago -> outside window
	recent := entryAt(KindAuto, now.Add(-time.Hour))
	got := Prune([]Entry{recent, d17a, d17b, d16}, now, ict, p)
	want := names([]Entry{d17b, d16})
	if !slices.Equal(names(got), want) {
		t.Fatalf("pruned %v, want %v", names(got), want)
	}
}

func TestPrune_NeverTouchesManualOrSafety(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, ict)
	old := now.AddDate(0, -2, 0)
	got := Prune([]Entry{entryAt(KindManual, old), entryAt(KindSafety, old), entryAt(KindAuto, now)}, now, ict,
		Policy{KeepAll: 24 * time.Hour, KeepDailyDays: 1})
	if len(got) != 0 {
		t.Fatalf("pruned %v", names(got))
	}
}

func TestPrune_NeverDeletesNewestSuccessEvenIfAncient(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, ict)
	only := entryAt(KindAuto, now.AddDate(0, -3, 0))
	if got := Prune([]Entry{only}, now, ict, Policy{KeepAll: 24 * time.Hour, KeepDailyDays: 1}); len(got) != 0 {
		t.Fatalf("pruned newest success: %v", names(got))
	}
}

func TestPrune_IgnoresBrokenWhenPickingNewest(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, ict)
	broken := entryAt(KindAuto, now.Add(-time.Hour))
	broken.Broken = true
	good := entryAt(KindAuto, now.AddDate(0, -1, 0))
	got := Prune([]Entry{broken, good}, now, ict, Policy{KeepAll: 24 * time.Hour, KeepDailyDays: 1})
	if slices.Contains(names(got), good.Name) {
		t.Fatal("newest non-broken success must be kept")
	}
}

func TestNewestSuccess(t *testing.T) {
	now := time.Now()
	safety := entryAt(KindSafety, now)
	manual := entryAt(KindManual, now.Add(-time.Minute))
	e, ok := NewestSuccess([]Entry{safety, manual})
	if !ok || e.Name != manual.Name {
		t.Fatalf("NewestSuccess = %v %v", e.Name, ok)
	}
	if _, ok := NewestSuccess(nil); ok {
		t.Fatal("empty must be false")
	}
}
```

- [ ] **Step 2: Run to verify failure**

Run: `go test ./internal/backup/ -run 'Prune|NewestSuccess' -v`
Expected: FAIL — `undefined: Entry`.

- [ ] **Step 3: Implement `catalog.go` (types + NewestSuccess)**

```go
package backup

import "time"

type Location string

const (
	LocationLocal     Location = "local"
	LocationSecondary Location = "secondary"
)

type Entry struct {
	Path          string
	Name          string
	Location      Location
	Kind          Kind
	CreatedAt     time.Time
	SizeBytes     int64
	AppVersion    string
	SchemaVersion string
	MediaCount    int
	Broken        bool
	BrokenReason  string
}

// NewestSuccess returns the newest non-broken entry whose kind counts as success.
func NewestSuccess(entries []Entry) (Entry, bool) {
	var best Entry
	found := false
	for _, e := range entries {
		if e.Broken || !e.Kind.CountsAsSuccess() {
			continue
		}
		if !found || e.CreatedAt.After(best.CreatedAt) {
			best, found = e, true
		}
	}
	return best, found
}
```

- [ ] **Step 4: Implement `retention.go`**

```go
package backup

import (
	"math"
	"sort"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
)

type Policy struct {
	KeepAll       time.Duration
	KeepDailyDays int
}

func PolicyFromConfig(b config.BackupConfig) Policy {
	return Policy{KeepAll: time.Duration(b.KeepAllHours) * time.Hour, KeepDailyDays: b.KeepDailyDays}
}

func dayStart(t time.Time, loc *time.Location) time.Time {
	y, m, d := t.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, loc)
}

// Prune returns the entries of one location that retention should delete.
// Only auto/prestop entries are candidates; the newest successful entry is never returned.
func Prune(entries []Entry, now time.Time, loc *time.Location, p Policy) []Entry {
	newest, hasNewest := NewestSuccess(entries)
	keptDays := map[time.Time]bool{}
	if hasNewest {
		keptDays[dayStart(newest.CreatedAt, loc)] = true
	}
	var cands []Entry
	for _, e := range entries {
		if !e.Kind.Retained() || (hasNewest && e.Path == newest.Path) {
			continue
		}
		cands = append(cands, e)
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].CreatedAt.After(cands[j].CreatedAt) })

	today := dayStart(now, loc)
	var del []Entry
	for _, e := range cands {
		day := dayStart(e.CreatedAt, loc)
		if now.Sub(e.CreatedAt) < p.KeepAll {
			keptDays[day] = true
			continue
		}
		daysAgo := int(math.Round(today.Sub(day).Hours() / 24))
		if daysAgo < p.KeepDailyDays && !keptDays[day] {
			keptDays[day] = true
			continue
		}
		del = append(del, e)
	}
	return del
}
```

- [ ] **Step 5: Run tests**

Run: `go test ./internal/backup/ -v`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add apps/launcher/internal/backup
git commit -m "feat(launcher/backup): tiered retention policy"
```

---

### Task 6: Scheduling decisions and `Scheduler` loop

**Files:**
- Create: `apps/launcher/internal/backup/schedule.go`
- Test: `apps/launcher/internal/backup/schedule_test.go`

**Interfaces:**
- Produces:
  - `type Clock interface{ Now() time.Time }`; `type SystemClock struct{}`
  - Constants `SchedulerTick = time.Minute`, `StartupGrace = 2*time.Minute`, `RetryAfterFailure = 15*time.Minute`, `FailureNotifyThreshold = 3`, `PreStopFreshness = 10*time.Minute`
  - `type ScheduleInput struct{Now time.Time; Enabled bool; HealthySince time.Time; Busy bool; LastSuccess time.Time; LastFailure time.Time; ConsecutiveFailures int; Interval time.Duration}`
  - `NextDue(lastSuccess time.Time, interval time.Duration) time.Time` (zero when no success yet)
  - `ShouldRunAuto(in ScheduleInput) bool`
  - `NewScheduler(tick time.Duration, state func() ScheduleInput, run func(context.Context)) *Scheduler`; `(*Scheduler) Start()`; `(*Scheduler) Stop()`

- [ ] **Step 1: Write failing tests** — `schedule_test.go`:

```go
package backup

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

func TestShouldRunAuto(t *testing.T) {
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	base := ScheduleInput{
		Now: now, Enabled: true, HealthySince: now.Add(-10 * time.Minute),
		LastSuccess: now.Add(-3 * time.Hour), Interval: 2 * time.Hour,
	}
	cases := []struct {
		name   string
		mutate func(*ScheduleInput)
		want   bool
	}{
		{"due", func(*ScheduleInput) {}, true},
		{"disabled", func(in *ScheduleInput) { in.Enabled = false }, false},
		{"busy", func(in *ScheduleInput) { in.Busy = true }, false},
		{"not healthy", func(in *ScheduleInput) { in.HealthySince = time.Time{} }, false},
		{"inside startup grace", func(in *ScheduleInput) { in.HealthySince = now.Add(-90 * time.Second) }, false},
		{"exactly at grace", func(in *ScheduleInput) { in.HealthySince = now.Add(-StartupGrace) }, true},
		{"not yet due", func(in *ScheduleInput) { in.LastSuccess = now.Add(-time.Hour) }, false},
		{"exactly due", func(in *ScheduleInput) { in.LastSuccess = now.Add(-2 * time.Hour) }, true},
		{"never backed up", func(in *ScheduleInput) { in.LastSuccess = time.Time{} }, true},
		{"catch-up after long sleep", func(in *ScheduleInput) { in.LastSuccess = now.Add(-72 * time.Hour) }, true},
		{"recent failure waits 15m", func(in *ScheduleInput) {
			in.ConsecutiveFailures, in.LastFailure = 1, now.Add(-5*time.Minute)
		}, false},
		{"failure retry after 15m", func(in *ScheduleInput) {
			in.ConsecutiveFailures, in.LastFailure = 2, now.Add(-15*time.Minute)
		}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := base
			tc.mutate(&in)
			if got := ShouldRunAuto(in); got != tc.want {
				t.Fatalf("ShouldRunAuto = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestNextDue(t *testing.T) {
	if !NextDue(time.Time{}, time.Hour).IsZero() {
		t.Fatal("no success must give zero NextDue")
	}
	last := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	if got := NextDue(last, 2*time.Hour); !got.Equal(last.Add(2 * time.Hour)) {
		t.Fatalf("NextDue = %v", got)
	}
}

func TestSchedulerRunsWhenDueAndStopsCleanly(t *testing.T) {
	var runs atomic.Int32
	ctxSeen := make(chan context.Context, 1)
	s := NewScheduler(5*time.Millisecond, func() ScheduleInput {
		return ScheduleInput{Now: time.Now(), Enabled: true, HealthySince: time.Now().Add(-time.Hour), Interval: time.Hour}
	}, func(ctx context.Context) {
		if runs.Add(1) == 1 {
			ctxSeen <- ctx
		}
	})
	s.Start()
	deadline := time.After(2 * time.Second)
	for runs.Load() == 0 {
		select {
		case <-deadline:
			t.Fatal("scheduler never ran")
		case <-time.After(5 * time.Millisecond):
		}
	}
	ctx := <-ctxSeen
	s.Stop()
	if ctx.Err() == nil {
		t.Fatal("run context must be cancelled after Stop")
	}
	s.Stop() // idempotent
}

func TestSchedulerStopWithoutStartDoesNotBlock(t *testing.T) {
	s := NewScheduler(time.Hour, func() ScheduleInput { return ScheduleInput{} }, func(context.Context) {})
	done := make(chan struct{})
	go func() { s.Stop(); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Stop blocked")
	}
}
```

- [ ] **Step 2: Run to verify failure**

Run: `go test ./internal/backup/ -run 'ShouldRunAuto|NextDue|Scheduler' -v`
Expected: FAIL — `undefined: ScheduleInput`.

- [ ] **Step 3: Implement `schedule.go`**

```go
package backup

import (
	"context"
	"sync"
	"sync/atomic"
	"time"
)

type Clock interface{ Now() time.Time }

type SystemClock struct{}

func (SystemClock) Now() time.Time { return time.Now() }

const (
	SchedulerTick          = time.Minute
	StartupGrace           = 2 * time.Minute
	RetryAfterFailure      = 15 * time.Minute
	FailureNotifyThreshold = 3
	PreStopFreshness       = 10 * time.Minute
)

type ScheduleInput struct {
	Now                 time.Time
	Enabled             bool
	HealthySince        time.Time // zero when services are not both running and healthy
	Busy                bool
	LastSuccess         time.Time
	LastFailure         time.Time
	ConsecutiveFailures int
	Interval            time.Duration
}

func NextDue(lastSuccess time.Time, interval time.Duration) time.Time {
	if lastSuccess.IsZero() {
		return time.Time{}
	}
	return lastSuccess.Add(interval)
}

func ShouldRunAuto(in ScheduleInput) bool {
	if !in.Enabled || in.Busy || in.HealthySince.IsZero() {
		return false
	}
	if in.Now.Sub(in.HealthySince) < StartupGrace {
		return false
	}
	if in.ConsecutiveFailures > 0 && in.Now.Sub(in.LastFailure) < RetryAfterFailure {
		return false
	}
	due := NextDue(in.LastSuccess, in.Interval)
	return due.IsZero() || !in.Now.Before(due)
}

type Scheduler struct {
	tick    time.Duration
	state   func() ScheduleInput
	run     func(context.Context)
	ctx     context.Context
	cancel  context.CancelFunc
	done    chan struct{}
	started atomic.Bool
	once    sync.Once
}

func NewScheduler(tick time.Duration, state func() ScheduleInput, run func(context.Context)) *Scheduler {
	ctx, cancel := context.WithCancel(context.Background())
	return &Scheduler{tick: tick, state: state, run: run, ctx: ctx, cancel: cancel, done: make(chan struct{})}
}

func (s *Scheduler) Start() {
	if s.started.CompareAndSwap(false, true) {
		go s.loop()
	}
}

func (s *Scheduler) loop() {
	defer close(s.done)
	t := time.NewTicker(s.tick)
	defer t.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-t.C:
			if ShouldRunAuto(s.state()) {
				s.run(s.ctx)
			}
		}
	}
}

// Stop cancels the loop (and any running job's context) and waits for it to exit.
func (s *Scheduler) Stop() {
	s.once.Do(s.cancel)
	if s.started.Load() {
		<-s.done
	}
}
```

- [ ] **Step 4: Run tests**

Run: `go test -race ./internal/backup/ -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add apps/launcher/internal/backup
git commit -m "feat(launcher/backup): schedule decisions and scheduler loop"
```

---

### Task 7: `PGTools`, catalog scanning, shared command runner

**Files:**
- Create: `apps/launcher/internal/backup/pgtools.go`
- Modify: `apps/launcher/internal/backup/catalog.go` (append scanning)
- Create: `apps/launcher/internal/app/cmdrunner.go`
- Modify: `apps/launcher/internal/app/wizard.go:132-139`
- Test: `apps/launcher/internal/backup/pgtools_test.go`, `apps/launcher/internal/backup/catalog_test.go`

**Interfaces:**
- Consumes: `Entry`, `OpenArchive`, `ParseFileName` (Tasks 3–5)
- Produces:
  - `type CmdRunner func(ctx context.Context, name string, args []string, env []string) ([]byte, error)`
  - `type PGTools interface{ Available() error; Dump(ctx, db, outFile string) error; ListArchive(ctx, dumpFile string) error; RestoreInto(ctx, db, dumpFile string) error; Exec(ctx, db, sql string) error; QueryScalar(ctx, db, sql string) (string, error) }`
  - `type ExecPGTools struct{BinDir, User, Password string; Port int; Run CmdRunner}` implementing `PGTools`
  - `QuoteIdent(s string) string`, `QuoteLiteral(s string) string`
  - `Scan(dir string, loc Location, tz *time.Location) ([]Entry, error)` (sorted newest first; missing dir → nil, nil)
  - `ReadEntry(path string, loc Location, tz *time.Location) (Entry, bool)`
  - `type Listed struct{Entry; OnLocal, OnSecondary bool; SecondaryPath string}`; `Merge(local, secondary []Entry) []Listed`
  - `CleanupPartials(now time.Time, olderThan time.Duration, dirs ...string)`
  - `app.hiddenCmdRunner(ctx, name string, args, env []string) ([]byte, error)`

- [ ] **Step 1: Write failing `pgtools_test.go`**

```go
package backup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type recordedCall struct {
	name string
	args []string
	env  []string
}

func newRecordingTools(t *testing.T, out string, err error) (*ExecPGTools, *[]recordedCall) {
	t.Helper()
	var calls []recordedCall
	return &ExecPGTools{
		BinDir: `C:\OpenPOS\runtime\postgres\bin`, User: "cafe_pos", Password: "S3cretPassw0rd", Port: 5433,
		Run: func(_ context.Context, name string, args, env []string) ([]byte, error) {
			calls = append(calls, recordedCall{name, args, env})
			return []byte(out), err
		},
	}, &calls
}

func TestExecPGTools_DumpArgsAndPasswordOnlyInEnv(t *testing.T) {
	tools, calls := newRecordingTools(t, "", nil)
	if err := tools.Dump(context.Background(), "cafe_pos", `C:\tmp\x.dump`); err != nil {
		t.Fatal(err)
	}
	c := (*calls)[0]
	if filepath.Base(c.name) != "pg_dump.exe" {
		t.Fatalf("exe = %s", c.name)
	}
	for _, want := range []string{"-h", "127.0.0.1", "-p", "5433", "-U", "cafe_pos", "-w", "-Fc", "--no-owner", "--no-privileges", "-f", `C:\tmp\x.dump`, "cafe_pos"} {
		if !slices.Contains(c.args, want) {
			t.Errorf("args missing %q: %v", want, c.args)
		}
	}
	if strings.Contains(strings.Join(c.args, " "), "S3cretPassw0rd") {
		t.Fatal("password leaked into args")
	}
	if !slices.Contains(c.env, "PGPASSWORD=S3cretPassw0rd") {
		t.Fatal("PGPASSWORD not set in env")
	}
}

func TestExecPGTools_RestoreIntoArgs(t *testing.T) {
	tools, calls := newRecordingTools(t, "", nil)
	_ = tools.RestoreInto(context.Background(), "cafe_pos_restore", "x.dump")
	args := strings.Join((*calls)[0].args, " ")
	for _, want := range []string{"--no-owner", "--role=cafe_pos", "--exit-on-error", "--single-transaction", "-d cafe_pos_restore", "x.dump"} {
		if !strings.Contains(args, want) {
			t.Errorf("missing %q in %q", want, args)
		}
	}
}

func TestExecPGTools_ErrorsRedactPassword(t *testing.T) {
	tools, _ := newRecordingTools(t, "FATAL: password S3cretPassw0rd rejected for postgres://cafe_pos:S3cretPassw0rd@127.0.0.1/x", errors.New("exit status 2"))
	err := tools.Exec(context.Background(), "postgres", "SELECT 1")
	if err == nil || strings.Contains(err.Error(), "S3cretPassw0rd") {
		t.Fatalf("error must exist and be redacted: %v", err)
	}
}

func TestExecPGTools_QueryScalarTakesLastLine(t *testing.T) {
	tools, calls := newRecordingTools(t, "\n000028_use_uuidv7_defaults.sql\n", nil)
	got, err := tools.QueryScalar(context.Background(), "cafe_pos", "SELECT 1")
	if err != nil || got != "000028_use_uuidv7_defaults.sql" {
		t.Fatalf("got %q %v", got, err)
	}
	args := strings.Join((*calls)[0].args, " ")
	if !strings.Contains(args, "-At") || !strings.Contains(args, "ON_ERROR_STOP=1") {
		t.Fatalf("psql args = %q", args)
	}
}

func TestExecPGTools_AvailableReportsMissing(t *testing.T) {
	dir := t.TempDir()
	tools := &ExecPGTools{BinDir: dir}
	if err := tools.Available(); !errors.Is(err, ErrMissingTools) {
		t.Fatalf("want ErrMissingTools, got %v", err)
	}
	for _, n := range []string{"pg_dump.exe", "pg_restore.exe", "psql.exe"} {
		_ = os.WriteFile(filepath.Join(dir, n), []byte("x"), 0o755)
	}
	if err := tools.Available(); err != nil {
		t.Fatal(err)
	}
}

func TestQuoting(t *testing.T) {
	if QuoteIdent(`a"b`) != `"a""b"` || QuoteLiteral(`it's`) != `'it''s'` {
		t.Fatal("quoting mismatch")
	}
}
```

- [ ] **Step 2: Write failing `catalog_test.go`**

```go
package backup

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestScanParsesValidAndMarksBroken(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, FileName(KindManual, time.Date(2026, 12, 16, 9, 0, 0, 0, ict)))
	writeSample(t, good)
	broken := filepath.Join(dir, FileName(KindAuto, time.Date(2026, 12, 16, 10, 0, 0, 0, ict)))
	_ = os.WriteFile(broken, []byte("not a zip"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "readme.txt"), []byte("x"), 0o644)

	es, err := Scan(dir, LocationLocal, ict)
	if err != nil {
		t.Fatal(err)
	}
	if len(es) != 2 || es[0].Path != broken || !es[0].Broken || es[1].Broken {
		t.Fatalf("entries = %+v", es)
	}
	if es[1].SchemaVersion == "" || es[1].Kind != KindManual || es[1].SizeBytes == 0 {
		t.Fatalf("good entry = %+v", es[1])
	}
}

func TestScanMissingDir(t *testing.T) {
	es, err := Scan(filepath.Join(t.TempDir(), "nope"), LocationLocal, ict)
	if err != nil || es != nil {
		t.Fatalf("got %v %v", es, err)
	}
}

func TestMergeFlagsLocations(t *testing.T) {
	at := time.Date(2026, 12, 16, 9, 0, 0, 0, ict)
	a := entryAt(KindAuto, at)
	b := entryAt(KindAuto, at.Add(time.Hour))
	sec := a
	sec.Location, sec.Path = LocationSecondary, `E:\b\`+a.Name
	got := Merge([]Entry{a, b}, []Entry{sec})
	if len(got) != 2 || got[0].Name != b.Name || got[0].OnSecondary || !got[1].OnLocal || !got[1].OnSecondary || got[1].SecondaryPath != sec.Path {
		t.Fatalf("merge = %+v", got)
	}
}

func TestCleanupPartialsRemovesOnlyOldPartFiles(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "a.opbak.part")
	fresh := filepath.Join(dir, "b.opbak.part")
	keep := filepath.Join(dir, "c.opbak")
	for _, p := range []string{old, fresh, keep} {
		_ = os.WriteFile(p, []byte("x"), 0o644)
	}
	past := time.Now().Add(-2 * time.Hour)
	_ = os.Chtimes(old, past, past)
	CleanupPartials(time.Now(), time.Hour, dir, filepath.Join(dir, "missing"))
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Error("old .part not removed")
	}
	for _, p := range []string{fresh, keep} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s removed", p)
		}
	}
}
```

- [ ] **Step 3: Run to verify failure**

Run: `go test ./internal/backup/ -run 'ExecPGTools|Quoting|Scan|Merge|CleanupPartials' -v`
Expected: FAIL — `undefined: ExecPGTools`.

- [ ] **Step 4: Implement `pgtools.go`**

```go
package backup

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
)

type CmdRunner func(ctx context.Context, name string, args []string, env []string) ([]byte, error)

type PGTools interface {
	Available() error
	Dump(ctx context.Context, db, outFile string) error
	ListArchive(ctx context.Context, dumpFile string) error
	RestoreInto(ctx context.Context, db, dumpFile string) error
	Exec(ctx context.Context, db, sql string) error
	QueryScalar(ctx context.Context, db, sql string) (string, error)
}

type ExecPGTools struct {
	BinDir   string
	User     string
	Password string
	Port     int
	Run      CmdRunner
}

var requiredTools = []string{"pg_dump.exe", "pg_restore.exe", "psql.exe"}

func (t *ExecPGTools) exe(name string) string { return filepath.Join(t.BinDir, name) }

func (t *ExecPGTools) Available() error {
	var missing []string
	for _, n := range requiredTools {
		if _, err := os.Stat(t.exe(n)); err != nil {
			missing = append(missing, n)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("%w: thiếu %s", ErrMissingTools, strings.Join(missing, ", "))
	}
	return nil
}

func (t *ExecPGTools) conn() []string {
	return []string{"-h", "127.0.0.1", "-p", strconv.Itoa(t.Port), "-U", t.User, "-w"}
}

func (t *ExecPGTools) env() []string {
	return append(os.Environ(), "PGPASSWORD="+t.Password, "PGCONNECT_TIMEOUT=10", "PGCLIENTENCODING=UTF8")
}

func (t *ExecPGTools) redact(s string) string {
	if t.Password != "" {
		s = strings.ReplaceAll(s, t.Password, "***")
	}
	s = config.RedactSecrets(strings.TrimSpace(s))
	if len(s) > 2000 {
		s = s[len(s)-2000:]
	}
	return s
}

func (t *ExecPGTools) run(ctx context.Context, tool string, args []string) (string, error) {
	out, err := t.Run(ctx, t.exe(tool), args, t.env())
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", fmt.Errorf("%s thất bại: %s (%s)", tool, t.redact(err.Error()), t.redact(string(out)))
	}
	return string(out), nil
}

func (t *ExecPGTools) Dump(ctx context.Context, db, outFile string) error {
	args := append(t.conn(), "-Fc", "--no-owner", "--no-privileges", "-f", outFile, db)
	_, err := t.run(ctx, "pg_dump.exe", args)
	return err
}

func (t *ExecPGTools) ListArchive(ctx context.Context, dumpFile string) error {
	_, err := t.run(ctx, "pg_restore.exe", []string{"--list", dumpFile})
	return err
}

func (t *ExecPGTools) RestoreInto(ctx context.Context, db, dumpFile string) error {
	args := append(t.conn(), "--no-owner", "--role="+t.User, "--exit-on-error", "--single-transaction", "-d", db, dumpFile)
	_, err := t.run(ctx, "pg_restore.exe", args)
	return err
}

func (t *ExecPGTools) psqlArgs(db, sql string, tuplesOnly bool) []string {
	args := append(t.conn(), "-X", "-q", "-v", "ON_ERROR_STOP=1", "-d", db)
	if tuplesOnly {
		args = append(args, "-At")
	}
	return append(args, "-c", sql)
}

func (t *ExecPGTools) Exec(ctx context.Context, db, sql string) error {
	_, err := t.run(ctx, "psql.exe", t.psqlArgs(db, sql, false))
	return err
}

func (t *ExecPGTools) QueryScalar(ctx context.Context, db, sql string) (string, error) {
	out, err := t.run(ctx, "psql.exe", t.psqlArgs(db, sql, true))
	if err != nil {
		return "", err
	}
	lines := strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if v := strings.TrimSpace(lines[i]); v != "" {
			return v, nil
		}
	}
	return "", nil
}

func QuoteIdent(s string) string   { return `"` + strings.ReplaceAll(s, `"`, `""`) + `"` }
func QuoteLiteral(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
```

- [ ] **Step 5: Append scanning to `catalog.go`**

Add imports `"os"`, `"path/filepath"`, `"sort"`, `"strings"`, then:

```go
// ReadEntry builds an Entry from a file whose name parses as a backup name.
// Unreadable archives are returned with Broken=true.
func ReadEntry(path string, loc Location, tz *time.Location) (Entry, bool) {
	name := filepath.Base(path)
	kind, at, ok := ParseFileName(name, tz)
	if !ok {
		return Entry{}, false
	}
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return Entry{}, false
	}
	e := Entry{Path: path, Name: name, Location: loc, Kind: kind, CreatedAt: at, SizeBytes: info.Size()}
	r, err := OpenArchive(path)
	if err != nil {
		e.Broken, e.BrokenReason = true, err.Error()
		return e, true
	}
	m := r.Manifest()
	_ = r.Close()
	e.AppVersion, e.SchemaVersion, e.MediaCount = m.AppVersion, m.SchemaVersion, m.MediaCount
	return e, true
}

func Scan(dir string, loc Location, tz *time.Location) ([]Entry, error) {
	des, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []Entry
	for _, de := range des {
		if de.IsDir() {
			continue
		}
		if e, ok := ReadEntry(filepath.Join(dir, de.Name()), loc, tz); ok {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

type Listed struct {
	Entry
	OnLocal       bool
	OnSecondary   bool
	SecondaryPath string
}

// Merge joins local and secondary entries by file name, newest first.
func Merge(local, secondary []Entry) []Listed {
	byName := map[string]*Listed{}
	var order []*Listed
	for _, e := range local {
		l := &Listed{Entry: e, OnLocal: true}
		byName[e.Name] = l
		order = append(order, l)
	}
	for _, e := range secondary {
		if l, ok := byName[e.Name]; ok {
			l.OnSecondary, l.SecondaryPath = true, e.Path
			continue
		}
		l := &Listed{Entry: e, OnSecondary: true, SecondaryPath: e.Path}
		byName[e.Name] = l
		order = append(order, l)
	}
	sort.SliceStable(order, func(i, j int) bool { return order[i].CreatedAt.After(order[j].CreatedAt) })
	out := make([]Listed, len(order))
	for i, l := range order {
		out[i] = *l
	}
	return out
}

// CleanupPartials removes *.part files older than olderThan from each dir (non-recursive).
func CleanupPartials(now time.Time, olderThan time.Duration, dirs ...string) {
	for _, dir := range dirs {
		des, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, de := range des {
			if de.IsDir() || !strings.HasSuffix(de.Name(), ".part") {
				continue
			}
			info, err := de.Info()
			if err == nil && now.Sub(info.ModTime()) > olderThan {
				_ = os.Remove(filepath.Join(dir, de.Name()))
			}
		}
	}
}
```

- [ ] **Step 6: Create the shared runner** — `apps/launcher/internal/app/cmdrunner.go`:

```go
package app

import (
	"context"
	"os/exec"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
)

// hiddenCmdRunner runs a child process without a console window and returns combined output.
func hiddenCmdRunner(ctx context.Context, name string, args []string, env []string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	supervisor.HideConsoleWindow(cmd)
	if len(env) > 0 {
		cmd.Env = env
	}
	return cmd.CombinedOutput()
}
```

In `apps/launcher/internal/app/wizard.go`, replace the `cmdRunner := func(...) {...}` closure (lines 132-139) with `cmdRunner := hiddenCmdRunner` and remove the now-unused `os/exec` import if the compiler reports it.

- [ ] **Step 7: Run tests**

Run: `go test -race ./internal/backup/ ./internal/app/ -v`
Expected: PASS.

- [ ] **Step 8: Commit**

```bash
git add apps/launcher/internal/backup apps/launcher/internal/app/cmdrunner.go apps/launcher/internal/app/wizard.go
git commit -m "feat(launcher/backup): PGTools wrapper, catalog scanning, shared hidden runner"
```

---

### Task 8: `Engine.Create` (backup pipeline, verify, secondary copy, prune)

**Files:**
- Create: `apps/launcher/internal/backup/engine.go`
- Create: `apps/launcher/internal/backup/fake_tools_test.go`
- Test: `apps/launcher/internal/backup/engine_test.go`

**Interfaces:**
- Consumes: `PGTools`, `Writer`, `OpenArchive`, `Scan`, `ReadEntry`, `Prune`, `Policy`, `workspace.Layout`, `workspace.FreeDiskSpace`
- Produces:
  - `type Stage string` with `StagePrepare, StageDump, StageMedia, StageVerify, StageSecondary, StagePrune, StageStopServer, StageSafety, StageRestoreDB, StageRestoreMedia, StageSwap, StageStartServer, StageCommit`
  - `type Progress struct{Stage Stage; Done, Total int64; Message string}`
  - `type Deps struct{Layout workspace.Layout; Database, DBUser string; Tools PGTools; Now func() time.Time; Loc *time.Location; AppVersion func(context.Context) string; FreeBytes func(string) (uint64, error)}`
  - `NewEngine(d Deps) *Engine`
  - `type CreateOptions struct{Kind Kind; SecondaryDir string; Policy Policy; Prune bool; Progress func(Progress)}`
  - `type CreateResult struct{Entry Entry; SecondaryPath string; SecondaryErr error; Pruned []Entry}`
  - `(*Engine) Create(ctx context.Context, o CreateOptions) (CreateResult, error)`
  - `PartialDir(l workspace.Layout) string` (= `<BackupsDir>/.partial`)
  - `HumanBytes(n uint64) string`

- [ ] **Step 1: Write the fake `PGTools`** — `fake_tools_test.go` (shared by Tasks 8–10):

```go
package backup

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"sync"
)

// fakeDB simulates databases as name -> "schema|content".
type fakeTools struct {
	mu        sync.Mutex
	dbs       map[string]string
	missing   error
	dumpErr   func(db string) error
	restoreFn func(db string) error
	execLog   []string
}

func newFakeTools() *fakeTools {
	return &fakeTools{dbs: map[string]string{"postgres": "", "cafe_pos": "000028_use_uuidv7_defaults.sql|ORIGINAL"}}
}

func (f *fakeTools) Available() error { return f.missing }

func (f *fakeTools) Dump(ctx context.Context, db, out string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.dumpErr != nil {
		if err := f.dumpErr(db); err != nil {
			return err
		}
	}
	v, ok := f.dbs[db]
	if !ok {
		return fmt.Errorf("database %q does not exist", db)
	}
	return os.WriteFile(out, []byte("DUMP:"+v), 0o644)
}

func (f *fakeTools) ListArchive(_ context.Context, file string) error {
	raw, err := os.ReadFile(file)
	if err != nil || !strings.HasPrefix(string(raw), "DUMP:") {
		return errors.New("pg_restore: input file does not appear to be a valid archive")
	}
	return nil
}

func (f *fakeTools) RestoreInto(_ context.Context, db, file string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.restoreFn != nil {
		if err := f.restoreFn(db); err != nil {
			return err
		}
	}
	if _, ok := f.dbs[db]; !ok {
		return fmt.Errorf("database %q does not exist", db)
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	f.dbs[db] = strings.TrimPrefix(string(raw), "DUMP:")
	return nil
}

var (
	reDrop   = regexp.MustCompile(`^DROP DATABASE IF EXISTS "(.+)" WITH \(FORCE\)$`)
	reCreate = regexp.MustCompile(`^CREATE DATABASE "(.+)" TEMPLATE template0 ENCODING 'UTF8' OWNER "(.+)"$`)
	reRename = regexp.MustCompile(`^ALTER DATABASE "(.+)" RENAME TO "(.+)"$`)
	reExists = regexp.MustCompile(`^SELECT 1 FROM pg_database WHERE datname = '(.+)'$`)
)

func (f *fakeTools) Exec(_ context.Context, db, sql string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.execLog = append(f.execLog, sql)
	switch {
	case strings.HasPrefix(sql, "SELECT pg_terminate_backend"):
		return nil
	case reDrop.MatchString(sql):
		delete(f.dbs, reDrop.FindStringSubmatch(sql)[1])
	case reCreate.MatchString(sql):
		name := reCreate.FindStringSubmatch(sql)[1]
		if _, ok := f.dbs[name]; ok {
			return fmt.Errorf("database %q already exists", name)
		}
		f.dbs[name] = "|"
	case reRename.MatchString(sql):
		m := reRename.FindStringSubmatch(sql)
		v, ok := f.dbs[m[1]]
		if !ok {
			return fmt.Errorf("database %q does not exist", m[1])
		}
		if _, taken := f.dbs[m[2]]; taken {
			return fmt.Errorf("database %q already exists", m[2])
		}
		delete(f.dbs, m[1])
		f.dbs[m[2]] = v
	default:
		return fmt.Errorf("fake: unexpected SQL %q", sql)
	}
	return nil
}

func (f *fakeTools) QueryScalar(_ context.Context, db, sql string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if m := reExists.FindStringSubmatch(sql); m != nil {
		if _, ok := f.dbs[m[1]]; ok {
			return "1", nil
		}
		return "", nil
	}
	v, ok := f.dbs[db]
	if !ok {
		return "", fmt.Errorf("database %q does not exist", db)
	}
	switch {
	case strings.Contains(sql, "pg_database_size"):
		return "1000", nil
	case strings.Contains(sql, "schema_migrations"):
		return strings.SplitN(v, "|", 2)[0], nil
	case strings.Contains(sql, "server_version"):
		return "18.1", nil
	}
	return "", fmt.Errorf("fake: unexpected query %q", sql)
}

func (f *fakeTools) content(db string) (string, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	v, ok := f.dbs[db]
	return v, ok
}

func (f *fakeTools) setDB(db, v string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.dbs[db] = v
}
```

- [ ] **Step 2: Write failing `engine_test.go`**

```go
package backup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

func newTestEngine(t *testing.T, tools PGTools) (*Engine, workspace.Layout) {
	t.Helper()
	l := workspace.NewLayout(t.TempDir())
	for _, d := range []string{l.BackupsDir, l.TmpDir, l.MediaDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.MkdirAll(filepath.Join(l.MediaDir, "items"), 0o755)
	_ = os.WriteFile(filepath.Join(l.MediaDir, "items", "a.webp"), []byte("IMG-A"), 0o644)
	clock := time.Date(2026, 12, 16, 12, 0, 0, 0, ict)
	e := NewEngine(Deps{
		Layout: l, Database: "cafe_pos", DBUser: "cafe_pos", Tools: tools, Loc: ict,
		Now:        func() time.Time { clock = clock.Add(time.Second); return clock },
		AppVersion: func(context.Context) string { return "v0.12.0" },
		FreeBytes:  func(string) (uint64, error) { return 1 << 40, nil },
	})
	return e, l
}

func TestCreate_WritesVerifiedArchiveWithManifestAndMedia(t *testing.T) {
	tools := newFakeTools()
	e, l := newTestEngine(t, tools)
	var stages []Stage
	res, err := e.Create(context.Background(), CreateOptions{Kind: KindManual, Progress: func(p Progress) { stages = append(stages, p.Stage) }})
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(res.Entry.Path) != l.BackupsDir || res.Entry.Kind != KindManual || res.Entry.Broken {
		t.Fatalf("entry = %+v", res.Entry)
	}
	r, err := OpenArchive(res.Entry.Path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if err := r.Verify(nil); err != nil {
		t.Fatal(err)
	}
	m := r.Manifest()
	if m.SchemaVersion != "000028_use_uuidv7_defaults.sql" || m.AppVersion != "v0.12.0" || m.PGVersion != "18.1" ||
		m.MediaCount != 1 || m.MediaBytes != 5 || m.Database != "cafe_pos" {
		t.Fatalf("manifest = %+v", m)
	}
	if _, ok := m.File("media/items/a.webp"); !ok {
		t.Fatal("media file missing from manifest")
	}
	if des, _ := os.ReadDir(PartialDir(l)); len(des) != 0 {
		t.Fatalf("partial dir not empty: %v", des)
	}
	if des, _ := os.ReadDir(l.TmpDir); len(des) != 0 {
		t.Fatalf("tmp dir not cleaned: %v", des)
	}
	if len(stages) == 0 || stages[0] != StagePrepare {
		t.Fatalf("stages = %v", stages)
	}
}

func TestCreate_CopiesToSecondaryAndReportsMissingSecondary(t *testing.T) {
	tools := newFakeTools()
	e, _ := newTestEngine(t, tools)
	sec := filepath.Join(t.TempDir(), "usb")
	res, err := e.Create(context.Background(), CreateOptions{Kind: KindAuto, SecondaryDir: sec})
	if err != nil || res.SecondaryErr != nil {
		t.Fatalf("err=%v secErr=%v", err, res.SecondaryErr)
	}
	a, _ := os.ReadFile(res.Entry.Path)
	b, _ := os.ReadFile(res.SecondaryPath)
	if sha256Hex(a) != sha256Hex(b) {
		t.Fatal("secondary copy differs")
	}

	blocker := filepath.Join(t.TempDir(), "file-not-dir")
	_ = os.WriteFile(blocker, []byte("x"), 0o644)
	res, err = e.Create(context.Background(), CreateOptions{Kind: KindAuto, SecondaryDir: filepath.Join(blocker, "sub")})
	if err != nil || res.SecondaryErr == nil {
		t.Fatalf("want local success + secondary error, got err=%v secErr=%v", err, res.SecondaryErr)
	}
}

func TestCreate_FailuresLeaveNoArchive(t *testing.T) {
	cases := map[string]func(*fakeTools, *Engine) (context.Context, error){
		"dump fails": func(f *fakeTools, _ *Engine) (context.Context, error) {
			f.dumpErr = func(string) error { return errors.New("pg_dump boom") }
			return context.Background(), nil
		},
		"cancelled": func(_ *fakeTools, _ *Engine) (context.Context, error) {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			return ctx, context.Canceled
		},
		"tools missing": func(f *fakeTools, _ *Engine) (context.Context, error) {
			f.missing = ErrMissingTools
			return context.Background(), ErrMissingTools
		},
		"no space": func(_ *fakeTools, e *Engine) (context.Context, error) {
			e.d.FreeBytes = func(string) (uint64, error) { return 10, nil }
			return context.Background(), ErrInsufficientSpace
		},
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			tools := newFakeTools()
			e, l := newTestEngine(t, tools)
			ctx, wantErr := setup(tools, e)
			_, err := e.Create(ctx, CreateOptions{Kind: KindManual})
			if err == nil || (wantErr != nil && !errors.Is(err, wantErr)) {
				t.Fatalf("err = %v, want %v", err, wantErr)
			}
			es, _ := Scan(l.BackupsDir, LocationLocal, ict)
			if len(es) != 0 {
				t.Fatalf("archives left behind: %+v", es)
			}
			if des, _ := os.ReadDir(PartialDir(l)); len(des) != 0 {
				t.Fatalf("partials left behind: %v", des)
			}
		})
	}
}

func TestCreate_PrunesOldAutoBackupsAfterSuccess(t *testing.T) {
	tools := newFakeTools()
	e, l := newTestEngine(t, tools)
	old := filepath.Join(l.BackupsDir, FileName(KindAuto, time.Date(2026, 10, 1, 8, 0, 0, 0, ict)))
	manual := filepath.Join(l.BackupsDir, FileName(KindManual, time.Date(2026, 10, 1, 9, 0, 0, 0, ict)))
	_ = os.WriteFile(old, []byte("x"), 0o644)
	_ = os.WriteFile(manual, []byte("x"), 0o644)
	res, err := e.Create(context.Background(), CreateOptions{Kind: KindAuto, Prune: true, Policy: Policy{KeepAll: 48 * time.Hour, KeepDailyDays: 14}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("old auto backup should be pruned")
	}
	if _, err := os.Stat(manual); err != nil {
		t.Fatal("manual backup must never be pruned")
	}
	if len(res.Pruned) != 1 {
		t.Fatalf("pruned = %+v", res.Pruned)
	}
}
```

- [ ] **Step 3: Run to verify failure**

Run: `go test ./internal/backup/ -run Create -v`
Expected: FAIL — `undefined: NewEngine`.

- [ ] **Step 4: Implement `engine.go`**

```go
package backup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

type Stage string

const (
	StagePrepare      Stage = "prepare"
	StageDump         Stage = "dump"
	StageMedia        Stage = "media"
	StageVerify       Stage = "verify"
	StageSecondary    Stage = "secondary"
	StagePrune        Stage = "prune"
	StageStopServer   Stage = "stop_server"
	StageSafety       Stage = "safety"
	StageRestoreDB    Stage = "restore_db"
	StageRestoreMedia Stage = "restore_media"
	StageSwap         Stage = "swap"
	StageStartServer  Stage = "start_server"
	StageCommit       Stage = "commit"
)

type Progress struct {
	Stage   Stage
	Done    int64
	Total   int64
	Message string
}

type Deps struct {
	Layout     workspace.Layout
	Database   string
	DBUser     string
	Tools      PGTools
	Now        func() time.Time
	Loc        *time.Location
	AppVersion func(context.Context) string
	FreeBytes  func(dir string) (uint64, error)
}

type Engine struct{ d Deps }

func NewEngine(d Deps) *Engine {
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.Loc == nil {
		d.Loc = time.Local
	}
	if d.AppVersion == nil {
		d.AppVersion = func(context.Context) string { return "" }
	}
	if d.FreeBytes == nil {
		d.FreeBytes = workspace.FreeDiskSpace
	}
	return &Engine{d: d}
}

type CreateOptions struct {
	Kind         Kind
	SecondaryDir string
	Policy       Policy
	Prune        bool
	Progress     func(Progress)
}

type CreateResult struct {
	Entry         Entry
	SecondaryPath string
	SecondaryErr  error
	Pruned        []Entry
}

func PartialDir(l workspace.Layout) string { return filepath.Join(l.BackupsDir, ".partial") }

func report(fn func(Progress), st Stage, done, total int64, msg string) {
	if fn != nil {
		fn(Progress{Stage: st, Done: done, Total: total, Message: msg})
	}
}

type mediaFile struct {
	abs, rel string
	size     int64
}

func listMedia(dir string) ([]mediaFile, int64, error) {
	var out []mediaFile
	var total int64
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) && p == dir {
				return filepath.SkipDir
			}
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, rerr := filepath.Rel(dir, p)
		if rerr != nil {
			return rerr
		}
		rel = filepath.ToSlash(rel)
		if !validEntryName(MediaPrefix + rel) {
			slog.Warn("bỏ qua tệp media có tên không hợp lệ", "path", rel)
			return nil
		}
		info, ierr := d.Info()
		if ierr != nil {
			return ierr
		}
		out = append(out, mediaFile{abs: p, rel: rel, size: info.Size()})
		total += info.Size()
		return nil
	})
	if err != nil && !os.IsNotExist(err) {
		return nil, 0, fmt.Errorf("đọc thư mục media: %w", err)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].rel < out[j].rel })
	return out, total, nil
}

func (e *Engine) uniqueName(kind Kind, at time.Time) (string, time.Time) {
	for {
		name := FileName(kind, at.In(e.d.Loc))
		if _, err := os.Stat(filepath.Join(e.d.Layout.BackupsDir, name)); os.IsNotExist(err) {
			return name, at
		}
		at = at.Add(time.Second)
	}
}

func (e *Engine) Create(ctx context.Context, o CreateOptions) (CreateResult, error) {
	var res CreateResult
	if !o.Kind.Valid() {
		return res, fmt.Errorf("loại sao lưu không hợp lệ: %q", o.Kind)
	}
	if err := ctx.Err(); err != nil {
		return res, err
	}
	report(o.Progress, StagePrepare, 0, 0, "Đang chuẩn bị…")
	if err := e.d.Tools.Available(); err != nil {
		return res, err
	}
	db := e.d.Database
	sizeStr, err := e.d.Tools.QueryScalar(ctx, db, "SELECT pg_database_size(current_database())")
	if err != nil {
		return res, fmt.Errorf("%w: %v", ErrPostgresNotRunning, err)
	}
	dbSize, _ := strconv.ParseInt(sizeStr, 10, 64)
	media, mediaBytes, err := listMedia(e.d.Layout.MediaDir)
	if err != nil {
		return res, err
	}
	need := uint64(2 * (dbSize + mediaBytes))
	if free, ferr := e.d.FreeBytes(e.d.Layout.BackupsDir); ferr == nil && free < need {
		return res, fmt.Errorf("%w: cần %s, còn trống %s", ErrInsufficientSpace, HumanBytes(need), HumanBytes(free))
	}
	schema, err := e.d.Tools.QueryScalar(ctx, db, "SELECT COALESCE(max(version), '') FROM schema_migrations")
	if err != nil || !ValidSchemaVersion(schema) {
		return res, fmt.Errorf("không đọc được phiên bản dữ liệu (schema_migrations): %v", err)
	}
	pgVersion, _ := e.d.Tools.QueryScalar(ctx, db, "SHOW server_version")

	name, at := e.uniqueName(o.Kind, e.d.Now())
	if err := os.MkdirAll(e.d.Layout.TmpDir, 0o755); err != nil {
		return res, err
	}
	dumpPath := filepath.Join(e.d.Layout.TmpDir, name+".dump")
	defer os.Remove(dumpPath)
	report(o.Progress, StageDump, 0, 0, "Đang xuất dữ liệu…")
	if err := e.d.Tools.Dump(ctx, db, dumpPath); err != nil {
		return res, err
	}

	manifest := Manifest{
		FormatVersion: FormatVersion, Kind: o.Kind, CreatedAt: at.UTC(),
		CreatedAtLocal: at.In(e.d.Loc).Format(time.RFC3339), AppVersion: e.d.AppVersion(ctx),
		SchemaVersion: schema, PGVersion: pgVersion, Database: db,
		MediaCount: len(media), MediaBytes: mediaBytes,
	}
	final := filepath.Join(e.d.Layout.BackupsDir, name)
	if err := e.writeArchive(ctx, final, dumpPath, media, mediaBytes, manifest, o.Progress); err != nil {
		return res, err
	}

	report(o.Progress, StageVerify, 0, 0, "Đang kiểm tra…")
	if err := e.verifyArchive(ctx, final); err != nil {
		_ = os.Remove(final)
		return res, fmt.Errorf("%w: %v", ErrVerifyFailed, err)
	}
	entry, ok := ReadEntry(final, LocationLocal, e.d.Loc)
	if !ok || entry.Broken {
		_ = os.Remove(final)
		return res, fmt.Errorf("%w: %s", ErrVerifyFailed, entry.BrokenReason)
	}
	res.Entry = entry

	if o.SecondaryDir != "" {
		report(o.Progress, StageSecondary, 0, 0, "Đang chép sang đích phụ…")
		res.SecondaryPath, res.SecondaryErr = copyVerified(ctx, final, o.SecondaryDir)
	}
	if o.Prune {
		report(o.Progress, StagePrune, 0, 0, "Đang dọn bản sao lưu cũ…")
		now := e.d.Now()
		res.Pruned = append(res.Pruned, e.pruneDir(e.d.Layout.BackupsDir, LocationLocal, now, o.Policy)...)
		if o.SecondaryDir != "" && res.SecondaryErr == nil {
			res.Pruned = append(res.Pruned, e.pruneDir(o.SecondaryDir, LocationSecondary, now, o.Policy)...)
		}
	}
	return res, nil
}

func (e *Engine) writeArchive(ctx context.Context, final, dumpPath string, media []mediaFile, mediaBytes int64, m Manifest, progress func(Progress)) (err error) {
	partial := filepath.Join(PartialDir(e.d.Layout), filepath.Base(final)+".part")
	_ = os.Remove(partial)
	w, err := NewWriter(partial)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			w.Abort()
			_ = os.Remove(partial)
		}
	}()
	df, err := os.Open(dumpPath)
	if err != nil {
		return err
	}
	_, err = w.AddFile(EntryDump, df)
	_ = df.Close()
	if err != nil {
		return err
	}
	var done int64
	report(progress, StageMedia, 0, mediaBytes, "Đang đóng gói ảnh…")
	for _, mf := range media {
		if err = ctx.Err(); err != nil {
			return err
		}
		var f *os.File
		if f, err = os.Open(mf.abs); err != nil {
			return err
		}
		_, err = w.AddFile(MediaPrefix+mf.rel, f)
		_ = f.Close()
		if err != nil {
			return err
		}
		done += mf.size
		report(progress, StageMedia, done, mediaBytes, "Đang đóng gói ảnh…")
	}
	if err = w.Finish(m); err != nil {
		return err
	}
	if err = os.Rename(partial, final); err != nil {
		return err
	}
	return nil
}

func (e *Engine) verifyArchive(ctx context.Context, path string) error {
	r, err := OpenArchive(path)
	if err != nil {
		return err
	}
	defer r.Close()
	if err := r.Verify(nil); err != nil {
		return err
	}
	tmp := filepath.Join(e.d.Layout.TmpDir, filepath.Base(path)+".verify.dump")
	defer os.Remove(tmp)
	if err := r.ExtractFile(EntryDump, tmp); err != nil {
		return err
	}
	return e.d.Tools.ListArchive(ctx, tmp)
}

func (e *Engine) pruneDir(dir string, loc Location, now time.Time, p Policy) []Entry {
	entries, err := Scan(dir, loc, e.d.Loc)
	if err != nil {
		slog.Warn("không quét được thư mục sao lưu", "dir", dir, "error", err)
		return nil
	}
	var removed []Entry
	for _, victim := range Prune(entries, now, e.d.Loc, p) {
		if err := os.Remove(victim.Path); err != nil {
			slog.Warn("không xoá được bản sao lưu cũ", "path", victim.Path, "error", err)
			continue
		}
		removed = append(removed, victim)
	}
	return removed
}

// copyVerified copies src into dir via a .part file, compares whole-file SHA256, then renames.
func copyVerified(ctx context.Context, src, dir string) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("không truy cập được thư mục sao lưu phụ: %w", err)
	}
	dst := filepath.Join(dir, filepath.Base(src))
	part := dst + ".part"
	srcHash, err := copyHash(ctx, src, part)
	if err != nil {
		_ = os.Remove(part)
		return "", err
	}
	dstHash, err := fileHash(part)
	if err != nil || dstHash != srcHash {
		_ = os.Remove(part)
		if err == nil {
			err = ErrChecksumMismatch
		}
		return "", fmt.Errorf("chép sang thư mục phụ không khớp: %w", err)
	}
	if err := os.Rename(part, dst); err != nil {
		_ = os.Remove(part)
		return "", err
	}
	return dst, nil
}

type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

func copyHash(ctx context.Context, src, dst string) (string, error) {
	in, err := os.Open(src)
	if err != nil {
		return "", err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	if _, err := io.Copy(io.MultiWriter(out, h), ctxReader{ctx, in}); err != nil {
		_ = out.Close()
		return "", err
	}
	if err := out.Sync(); err != nil {
		_ = out.Close()
		return "", err
	}
	if err := out.Close(); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func fileHash(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func HumanBytes(n uint64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := uint64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}
```

- [ ] **Step 5: Run tests**

Run: `go test -race ./internal/backup/ -v`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add apps/launcher/internal/backup
git commit -m "feat(launcher/backup): backup engine with verification, secondary copy and pruning"
```

---

### Task 9: Restore preflight (`Inspect`) and binary schema probe

**Files:**
- Create: `apps/launcher/internal/backup/inspect.go`
- Test: `apps/launcher/internal/backup/inspect_test.go`

**Interfaces:**
- Consumes: `Engine`, `OpenArchive`, `CompareSchema`, `CmdRunner`
- Produces:
  - `type SchemaProbe func(ctx context.Context) (string, error)`
  - `BinarySchemaProbe(run CmdRunner, serverExe string) SchemaProbe` (5 s timeout; caches by exe mod time)
  - `type Inspection struct{Path string; Manifest Manifest; InstalledSchema string; SchemaFromLiveDB bool; RequiredBytes, FreeBytes uint64}`
  - `(*Engine) Inspect(ctx context.Context, path string, probe SchemaProbe) (Inspection, error)`

- [ ] **Step 1: Write failing tests** — `inspect_test.go`:

```go
package backup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func makeBackup(t *testing.T, e *Engine, tools *fakeTools, schema string) string {
	t.Helper()
	tools.setDB("cafe_pos", schema+"|SNAPSHOT")
	res, err := e.Create(context.Background(), CreateOptions{Kind: KindManual})
	if err != nil {
		t.Fatal(err)
	}
	return res.Entry.Path
}

func probeOf(v string, err error) SchemaProbe {
	return func(context.Context) (string, error) { return v, err }
}

func TestInspect_RefusesNewerSchema(t *testing.T) {
	tools := newFakeTools()
	e, _ := newTestEngine(t, tools)
	p := makeBackup(t, e, tools, "000030_future.sql")
	_, err := e.Inspect(context.Background(), p, probeOf("000028_use_uuidv7_defaults.sql", nil))
	if !errors.Is(err, ErrNewerSchema) {
		t.Fatalf("want ErrNewerSchema, got %v", err)
	}
}

func TestInspect_AllowsOlderAndEqual(t *testing.T) {
	tools := newFakeTools()
	e, _ := newTestEngine(t, tools)
	p := makeBackup(t, e, tools, "000020_old.sql")
	ins, err := e.Inspect(context.Background(), p, probeOf("000028_use_uuidv7_defaults.sql", nil))
	if err != nil || ins.SchemaFromLiveDB || ins.InstalledSchema != "000028_use_uuidv7_defaults.sql" || ins.RequiredBytes == 0 {
		t.Fatalf("ins=%+v err=%v", ins, err)
	}
}

func TestInspect_FallsBackToLiveDBWhenProbeFails(t *testing.T) {
	tools := newFakeTools()
	e, _ := newTestEngine(t, tools)
	p := makeBackup(t, e, tools, "000020_old.sql")
	tools.setDB("cafe_pos", "000028_use_uuidv7_defaults.sql|LIVE")
	ins, err := e.Inspect(context.Background(), p, probeOf("", errors.New("flag provided but not defined")))
	if err != nil || !ins.SchemaFromLiveDB || ins.InstalledSchema != "000028_use_uuidv7_defaults.sql" {
		t.Fatalf("ins=%+v err=%v", ins, err)
	}
	tools.setDB("cafe_pos", "|BROKEN")
	if _, err := e.Inspect(context.Background(), p, probeOf("", errors.New("x"))); !errors.Is(err, ErrUnknownInstalledSchema) {
		t.Fatalf("want ErrUnknownInstalledSchema, got %v", err)
	}
}

func TestInspect_RejectsTamperedArchiveAndLowSpace(t *testing.T) {
	tools := newFakeTools()
	e, _ := newTestEngine(t, tools)
	p := makeBackup(t, e, tools, "000020_old.sql")
	e.d.FreeBytes = func(string) (uint64, error) { return 1, nil }
	if _, err := e.Inspect(context.Background(), p, probeOf("000028_x.sql", nil)); !errors.Is(err, ErrInsufficientSpace) {
		t.Fatalf("want ErrInsufficientSpace, got %v", err)
	}
	bad := filepath.Join(t.TempDir(), filepath.Base(p))
	buildRawZip(t, bad, map[string][]byte{EntryDump: []byte("x")}, []ManifestFile{{Path: EntryDump, Size: 1, SHA256: "00"}})
	if _, err := e.Inspect(context.Background(), bad, probeOf("000028_x.sql", nil)); !errors.Is(err, ErrChecksumMismatch) {
		t.Fatalf("want ErrChecksumMismatch, got %v", err)
	}
}

func TestBinarySchemaProbe_ValidatesAndCaches(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "open-pos.exe")
	_ = os.WriteFile(exe, []byte("stub"), 0o755)
	var calls atomic.Int32
	probe := BinarySchemaProbe(func(_ context.Context, name string, args, _ []string) ([]byte, error) {
		calls.Add(1)
		if name != exe || len(args) != 1 || args[0] != "--schema-version" {
			t.Fatalf("unexpected call %s %v", name, args)
		}
		return []byte("000028_use_uuidv7_defaults.sql\r\n"), nil
	}, exe)
	for range 2 {
		v, err := probe(context.Background())
		if err != nil || v != "000028_use_uuidv7_defaults.sql" {
			t.Fatalf("v=%q err=%v", v, err)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("calls = %d, want cached", calls.Load())
	}
	bad := BinarySchemaProbe(func(context.Context, string, []string, []string) ([]byte, error) {
		return []byte("open-pos v0.11 (commit x)"), nil
	}, exe)
	if _, err := bad(context.Background()); err == nil {
		t.Fatal("non-matching output must error")
	}
}
```

- [ ] **Step 2: Run to verify failure**

Run: `go test ./internal/backup/ -run 'Inspect|BinarySchemaProbe' -v`
Expected: FAIL — `undefined: SchemaProbe`.

- [ ] **Step 3: Implement `inspect.go`**

```go
package backup

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type SchemaProbe func(ctx context.Context) (string, error)

func BinarySchemaProbe(run CmdRunner, serverExe string) SchemaProbe {
	var mu sync.Mutex
	var cachedMod time.Time
	var cached string
	return func(ctx context.Context) (string, error) {
		st, err := os.Stat(serverExe)
		if err != nil {
			return "", err
		}
		mu.Lock()
		defer mu.Unlock()
		if cached != "" && st.ModTime().Equal(cachedMod) {
			return cached, nil
		}
		cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		out, err := run(cctx, serverExe, []string{"--schema-version"}, nil)
		if err != nil {
			return "", fmt.Errorf("open-pos.exe --schema-version: %w", err)
		}
		lines := strings.Fields(string(out))
		if len(lines) == 0 || !ValidSchemaVersion(lines[len(lines)-1]) {
			return "", fmt.Errorf("open-pos.exe --schema-version trả về giá trị không hợp lệ")
		}
		cached, cachedMod = lines[len(lines)-1], st.ModTime()
		return cached, nil
	}
}

type Inspection struct {
	Path             string
	Manifest         Manifest
	InstalledSchema  string
	SchemaFromLiveDB bool
	RequiredBytes    uint64
	FreeBytes        uint64
}

// Inspect runs every read-only restore preflight check from spec §6.1.
func (e *Engine) Inspect(ctx context.Context, path string, probe SchemaProbe) (Inspection, error) {
	ins := Inspection{Path: path}
	r, err := OpenArchive(path)
	if err != nil {
		return ins, err
	}
	defer r.Close()
	if err := r.Verify(nil); err != nil {
		return ins, err
	}
	ins.Manifest = r.Manifest()
	if err := os.MkdirAll(e.d.Layout.TmpDir, 0o755); err != nil {
		return ins, err
	}
	tmp := filepath.Join(e.d.Layout.TmpDir, filepath.Base(path)+".inspect.dump")
	defer os.Remove(tmp)
	if err := r.ExtractFile(EntryDump, tmp); err != nil {
		return ins, err
	}
	if err := e.d.Tools.ListArchive(ctx, tmp); err != nil {
		return ins, fmt.Errorf("%w: %v", ErrUnsupportedFormat, err)
	}

	installed := ""
	if probe != nil {
		if v, perr := probe(ctx); perr == nil && ValidSchemaVersion(v) {
			installed = v
		}
	}
	if installed == "" {
		v, qerr := e.d.Tools.QueryScalar(ctx, e.d.Database, "SELECT COALESCE(max(version), '') FROM schema_migrations")
		if qerr != nil || !ValidSchemaVersion(v) {
			return ins, ErrUnknownInstalledSchema
		}
		installed, ins.SchemaFromLiveDB = v, true
	}
	ins.InstalledSchema = installed
	cmp, err := CompareSchema(ins.Manifest.SchemaVersion, installed)
	if err != nil {
		return ins, fmt.Errorf("%w: %v", ErrUnsupportedFormat, err)
	}
	if cmp > 0 {
		return ins, ErrNewerSchema
	}

	dump, _ := ins.Manifest.File(EntryDump)
	ins.RequiredBytes = uint64(3*dump.Size + ins.Manifest.MediaBytes)
	if free, ferr := e.d.FreeBytes(e.d.Layout.DataDir); ferr == nil {
		ins.FreeBytes = free
		if free < ins.RequiredBytes {
			return ins, fmt.Errorf("%w: cần %s, còn trống %s", ErrInsufficientSpace, HumanBytes(ins.RequiredBytes), HumanBytes(free))
		}
	}
	return ins, nil
}
```

- [ ] **Step 4: Run tests**

Run: `go test -race ./internal/backup/ -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add apps/launcher/internal/backup
git commit -m "feat(launcher/backup): restore preflight inspection and schema probe"
```

---

### Task 10: Restore journal, `Restore`, and `RecoverInterrupted`

**Files:**
- Create: `apps/launcher/internal/backup/journal.go`
- Create: `apps/launcher/internal/backup/restore.go`
- Test: `apps/launcher/internal/backup/restore_test.go`

**Interfaces:**
- Consumes: `Engine`, `Inspect`, `Create`, `OpenArchive`, `QuoteIdent`, `QuoteLiteral`, `config.WriteFileAtomic`
- Produces:
  - `type JournalStage string`: `JournalStarted "started"`, `JournalSafetyDone "safety_done"`, `JournalRestoredTemp "restored_temp"`, `JournalMediaStaged "media_staged"`, `JournalSwapped "swapped"`, `JournalSwappedMedia "swapped_media"`, `JournalCommitted "committed"`
  - `type Journal struct{Stage JournalStage; Database, TempDB, PrevDB, MediaDir, MediaStaging, MediaPrev, Source, Safety string; UpdatedAt time.Time}`
  - `JournalPath(l workspace.Layout) string`; `WriteJournal(path string, j Journal) error`; `ReadJournal(path string) (Journal, bool, error)`
  - `type ServiceControl interface{ EnsurePostgres(ctx) error; StopServer(ctx) error; StartServer(ctx) error }`
  - `type RestoreOptions struct{AllowWithoutSafety bool; Probe SchemaProbe; Services ServiceControl; Progress func(Progress)}`
  - `type RestoreResult struct{Safety *Entry; RolledBack bool}`
  - `(*Engine) Restore(ctx, path string, o RestoreOptions) (RestoreResult, error)`
  - `type RecoveryOutcome string`: `RecoveryNone, RecoveryCleaned, RecoveryRolledBack, RecoveryCompleted`
  - `(*Engine) RecoverInterrupted(ctx context.Context, svc ServiceControl) (RecoveryOutcome, error)`

- [ ] **Step 1: Write failing tests** — `restore_test.go`:

```go
package backup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

type fakeServices struct {
	mu       sync.Mutex
	log      []string
	startErr func(n int) error
	starts   int
}

func (f *fakeServices) EnsurePostgres(context.Context) error { f.add("ensure_pg"); return nil }
func (f *fakeServices) StopServer(context.Context) error     { f.add("stop_server"); return nil }
func (f *fakeServices) StartServer(context.Context) error {
	f.mu.Lock()
	f.starts++
	n := f.starts
	f.log = append(f.log, "start_server")
	fn := f.startErr
	f.mu.Unlock()
	if fn != nil {
		return fn(n)
	}
	return nil
}
func (f *fakeServices) add(s string) { f.mu.Lock(); f.log = append(f.log, s); f.mu.Unlock() }

const installed = "000028_use_uuidv7_defaults.sql"

func setupRestore(t *testing.T) (*Engine, *fakeTools, string) {
	t.Helper()
	tools := newFakeTools()
	e, l := newTestEngine(t, tools)
	src := makeBackup(t, e, tools, "000027_prev.sql") // backup holds SNAPSHOT + IMG-A
	tools.setDB("cafe_pos", installed+"|LIVE-NEWER")
	_ = os.WriteFile(filepath.Join(l.MediaDir, "items", "a.webp"), []byte("IMG-CHANGED"), 0o644)
	_ = os.WriteFile(filepath.Join(l.MediaDir, "new.png"), []byte("NEW"), 0o644)
	return e, tools, src
}

func TestRestore_SwapsDataAndMediaAndCleansUp(t *testing.T) {
	e, tools, src := setupRestore(t)
	svc := &fakeServices{}
	res, err := e.Restore(context.Background(), src, RestoreOptions{Probe: probeOf(installed, nil), Services: svc})
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := tools.content("cafe_pos"); v != "000027_prev.sql|SNAPSHOT" {
		t.Fatalf("db = %q", v)
	}
	for name := range tools.dbs {
		if strings.Contains(name, "_prev_") || strings.HasSuffix(name, "_restore") {
			t.Fatalf("leftover db %q", name)
		}
	}
	l := e.d.Layout
	if got, _ := os.ReadFile(filepath.Join(l.MediaDir, "items", "a.webp")); string(got) != "IMG-A" {
		t.Fatalf("media = %q", got)
	}
	if _, err := os.Stat(filepath.Join(l.MediaDir, "new.png")); !os.IsNotExist(err) {
		t.Fatal("media from after the backup must be replaced")
	}
	if _, err := os.Stat(l.MediaDir + ".prev"); !os.IsNotExist(err) {
		t.Fatal("media.prev must be removed")
	}
	if _, ok, _ := ReadJournal(JournalPath(l)); ok {
		t.Fatal("journal must be removed")
	}
	if res.Safety == nil || res.Safety.Kind != KindSafety {
		t.Fatalf("safety = %+v", res.Safety)
	}
	if strings.Join(svc.log, ",") != "ensure_pg,stop_server,start_server" {
		t.Fatalf("service calls = %v", svc.log)
	}
}

func TestRestore_SafetyFailureAbortsUntouched(t *testing.T) {
	e, tools, src := setupRestore(t)
	tools.dumpErr = func(string) error { return errors.New("dump boom") }
	svc := &fakeServices{}
	_, err := e.Restore(context.Background(), src, RestoreOptions{Probe: probeOf(installed, nil), Services: svc})
	if !errors.Is(err, ErrSafetyBackupFailed) {
		t.Fatalf("want ErrSafetyBackupFailed, got %v", err)
	}
	if v, _ := tools.content("cafe_pos"); v != installed+"|LIVE-NEWER" {
		t.Fatalf("db changed: %q", v)
	}
	if svc.log[len(svc.log)-1] != "start_server" {
		t.Fatalf("server must be restarted, log=%v", svc.log)
	}
	if _, ok, _ := ReadJournal(JournalPath(e.d.Layout)); ok {
		t.Fatal("journal must be removed")
	}
	if _, err := e.Restore(context.Background(), src, RestoreOptions{Probe: probeOf(installed, nil), Services: svc, AllowWithoutSafety: true}); err != nil {
		t.Fatalf("AllowWithoutSafety restore failed: %v", err)
	}
}

func TestRestore_PgRestoreFailureKeepsLiveData(t *testing.T) {
	e, tools, src := setupRestore(t)
	tools.restoreFn = func(string) error { return errors.New("pg_restore: error") }
	svc := &fakeServices{}
	if _, err := e.Restore(context.Background(), src, RestoreOptions{Probe: probeOf(installed, nil), Services: svc}); err == nil {
		t.Fatal("expected error")
	}
	if v, _ := tools.content("cafe_pos"); v != installed+"|LIVE-NEWER" {
		t.Fatalf("db changed: %q", v)
	}
	if _, ok := tools.content("cafe_pos_restore"); ok {
		t.Fatal("temp db must be dropped")
	}
}

func TestRestore_UnhealthyAfterSwapRollsBack(t *testing.T) {
	e, tools, src := setupRestore(t)
	svc := &fakeServices{startErr: func(n int) error {
		if n == 1 {
			return errors.New("health timeout")
		}
		return nil
	}}
	res, err := e.Restore(context.Background(), src, RestoreOptions{Probe: probeOf(installed, nil), Services: svc})
	if !errors.Is(err, ErrRestoreRolledBack) || !res.RolledBack {
		t.Fatalf("want rollback, got res=%+v err=%v", res, err)
	}
	if v, _ := tools.content("cafe_pos"); v != installed+"|LIVE-NEWER" {
		t.Fatalf("db not rolled back: %q", v)
	}
	l := e.d.Layout
	if got, _ := os.ReadFile(filepath.Join(l.MediaDir, "items", "a.webp")); string(got) != "IMG-CHANGED" {
		t.Fatalf("media not rolled back: %q", got)
	}
	if _, ok, _ := ReadJournal(JournalPath(l)); ok {
		t.Fatal("journal must be removed after rollback")
	}
}

func TestRecoverInterrupted_CrashBetweenDatabaseRenames(t *testing.T) {
	tools := newFakeTools()
	e, l := newTestEngine(t, tools)
	j := e.newJournal("x.opbak")
	tools.setDB(j.PrevDB, installed+"|LIVE") // cafe_pos renamed to prev...
	tools.setDB(j.TempDB, "000027|RESTORED") // ...but temp not yet renamed to cafe_pos
	delete(tools.dbs, "cafe_pos")
	_ = os.MkdirAll(j.MediaStaging, 0o755)
	j.Stage = JournalMediaStaged
	if err := WriteJournal(JournalPath(l), j); err != nil {
		t.Fatal(err)
	}
	out, err := e.RecoverInterrupted(context.Background(), &fakeServices{})
	if err != nil || out != RecoveryRolledBack {
		t.Fatalf("out=%v err=%v", out, err)
	}
	if v, _ := tools.content("cafe_pos"); v != installed+"|LIVE" {
		t.Fatalf("db = %q", v)
	}
	if _, ok := tools.content(j.TempDB); ok {
		t.Fatal("temp db must be dropped")
	}
	if _, err := os.Stat(j.MediaStaging); !os.IsNotExist(err) {
		t.Fatal("staging must be removed")
	}
}

func TestRecoverInterrupted_CommittedFinishesCleanup(t *testing.T) {
	tools := newFakeTools()
	e, l := newTestEngine(t, tools)
	j := e.newJournal("x.opbak")
	tools.setDB(j.PrevDB, "old")
	_ = os.MkdirAll(j.MediaPrev, 0o755)
	j.Stage = JournalCommitted
	_ = WriteJournal(JournalPath(l), j)
	out, err := e.RecoverInterrupted(context.Background(), &fakeServices{})
	if err != nil || out != RecoveryCompleted {
		t.Fatalf("out=%v err=%v", out, err)
	}
	if _, ok := tools.content(j.PrevDB); ok {
		t.Fatal("prev db must be dropped")
	}
	if v, _ := tools.content("cafe_pos"); !strings.HasSuffix(v, "ORIGINAL") {
		t.Fatalf("live db touched: %q", v)
	}
}

func TestRecoverInterrupted_NoJournal(t *testing.T) {
	tools := newFakeTools()
	e, _ := newTestEngine(t, tools)
	out, err := e.RecoverInterrupted(context.Background(), &fakeServices{})
	if err != nil || out != RecoveryNone {
		t.Fatalf("out=%v err=%v", out, err)
	}
}
```

- [ ] **Step 2: Run to verify failure**

Run: `go test ./internal/backup/ -run 'Restore|Recover' -v`
Expected: FAIL — `undefined: RestoreOptions`.

- [ ] **Step 3: Implement `journal.go`**

```go
package backup

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

type JournalStage string

const (
	JournalStarted      JournalStage = "started"
	JournalSafetyDone   JournalStage = "safety_done"
	JournalRestoredTemp JournalStage = "restored_temp"
	JournalMediaStaged  JournalStage = "media_staged"
	JournalSwapped      JournalStage = "swapped"
	JournalSwappedMedia JournalStage = "swapped_media"
	JournalCommitted    JournalStage = "committed"
)

type Journal struct {
	Stage        JournalStage `json:"stage"`
	Database     string       `json:"database"`
	TempDB       string       `json:"temp_db"`
	PrevDB       string       `json:"prev_db"`
	MediaDir     string       `json:"media_dir"`
	MediaStaging string       `json:"media_staging"`
	MediaPrev    string       `json:"media_prev"`
	Source       string       `json:"source"`
	Safety       string       `json:"safety"`
	UpdatedAt    time.Time    `json:"updated_at"`
}

func JournalPath(l workspace.Layout) string { return filepath.Join(l.BackupsDir, ".restore-journal.json") }

func WriteJournal(path string, j Journal) error {
	j.UpdatedAt = time.Now().UTC()
	raw, err := json.MarshalIndent(j, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return config.WriteFileAtomic(path, raw, 0o644)
}

func ReadJournal(path string) (Journal, bool, error) {
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return Journal{}, false, nil
	}
	if err != nil {
		return Journal{}, false, err
	}
	var j Journal
	if err := json.Unmarshal(raw, &j); err != nil {
		return Journal{}, false, fmt.Errorf("nhật ký khôi phục hỏng: %w", err)
	}
	return j, true, nil
}
```

- [ ] **Step 4: Implement `restore.go`**

```go
package backup

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
)

type ServiceControl interface {
	EnsurePostgres(ctx context.Context) error
	StopServer(ctx context.Context) error
	StartServer(ctx context.Context) error // returns nil only once /health is healthy
}

type RestoreOptions struct {
	AllowWithoutSafety bool
	Probe              SchemaProbe
	Services           ServiceControl
	Progress           func(Progress)
}

type RestoreResult struct {
	Safety     *Entry
	RolledBack bool
}

type RecoveryOutcome string

const (
	RecoveryNone       RecoveryOutcome = "none"
	RecoveryCleaned    RecoveryOutcome = "cleaned"
	RecoveryRolledBack RecoveryOutcome = "rolled_back"
	RecoveryCompleted  RecoveryOutcome = "completed"
)

const adminDB = "postgres"

func (e *Engine) newJournal(source string) Journal {
	ts := e.d.Now().In(e.d.Loc).Format("20060102150405")
	media := e.d.Layout.MediaDir
	return Journal{
		Stage: JournalStarted, Database: e.d.Database,
		TempDB: e.d.Database + "_restore", PrevDB: e.d.Database + "_prev_" + ts,
		MediaDir: media, MediaStaging: media + ".restore-staging", MediaPrev: media + ".prev",
		Source: filepath.Base(source),
	}
}

func (e *Engine) dbExists(ctx context.Context, name string) (bool, error) {
	v, err := e.d.Tools.QueryScalar(ctx, adminDB, "SELECT 1 FROM pg_database WHERE datname = "+QuoteLiteral(name))
	return v == "1", err
}

func (e *Engine) dropDB(ctx context.Context, name string) error {
	return e.d.Tools.Exec(ctx, adminDB, "DROP DATABASE IF EXISTS "+QuoteIdent(name)+" WITH (FORCE)")
}

func (e *Engine) renameDB(ctx context.Context, from, to string) error {
	return e.d.Tools.Exec(ctx, adminDB, "ALTER DATABASE "+QuoteIdent(from)+" RENAME TO "+QuoteIdent(to))
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

// rollback is existence-driven and idempotent (spec §6.3).
func (e *Engine) rollback(ctx context.Context, j Journal) (restored bool, err error) {
	var errs []error
	if ok, qerr := e.dbExists(ctx, j.PrevDB); qerr != nil {
		errs = append(errs, qerr)
	} else if ok {
		restored = true
		if derr := e.dropDB(ctx, j.Database); derr != nil {
			errs = append(errs, derr)
		} else if rerr := e.renameDB(ctx, j.PrevDB, j.Database); rerr != nil {
			errs = append(errs, rerr)
		}
	}
	if derr := e.dropDB(ctx, j.TempDB); derr != nil {
		errs = append(errs, derr)
	}
	if exists(j.MediaPrev) {
		restored = true
		if rerr := os.RemoveAll(j.MediaDir); rerr != nil {
			errs = append(errs, rerr)
		} else if rerr := os.Rename(j.MediaPrev, j.MediaDir); rerr != nil {
			errs = append(errs, rerr)
		}
	}
	if rerr := os.RemoveAll(j.MediaStaging); rerr != nil {
		errs = append(errs, rerr)
	}
	return restored, errors.Join(errs...)
}

func (e *Engine) Restore(ctx context.Context, path string, o RestoreOptions) (RestoreResult, error) {
	var res RestoreResult
	svc := o.Services
	if svc == nil {
		return res, errors.New("thiếu bộ điều khiển dịch vụ")
	}
	if err := svc.EnsurePostgres(ctx); err != nil {
		return res, fmt.Errorf("không bật được PostgreSQL: %w", err)
	}
	if _, err := e.Inspect(ctx, path, o.Probe); err != nil {
		return res, err
	}
	jpath := JournalPath(e.d.Layout)
	j := e.newJournal(path)
	step := func(stage JournalStage) error {
		j.Stage = stage
		return WriteJournal(jpath, j)
	}
	abort := func(cause error) (RestoreResult, error) {
		// Live data untouched: clean temp artifacts, restart server, forget the journal.
		_ = e.dropDB(context.Background(), j.TempDB)
		_ = os.RemoveAll(j.MediaStaging)
		_ = os.Remove(jpath)
		if serr := svc.StartServer(context.Background()); serr != nil {
			slog.Warn("không bật lại được Open POS sau khi huỷ khôi phục", "error", serr)
		}
		return res, cause
	}
	if err := step(JournalStarted); err != nil {
		return res, err
	}

	report(o.Progress, StageStopServer, 0, 0, "Đang dừng Open POS Server…")
	if err := svc.StopServer(ctx); err != nil {
		return abort(fmt.Errorf("không dừng được Open POS Server: %w", err))
	}

	report(o.Progress, StageSafety, 0, 0, "Đang tạo bản an toàn…")
	safety, serr := e.Create(ctx, CreateOptions{Kind: KindSafety})
	if serr != nil {
		if !o.AllowWithoutSafety {
			return abort(fmt.Errorf("%w: %v", ErrSafetyBackupFailed, serr))
		}
		slog.Warn("khôi phục tiếp tục không có bản an toàn", "error", serr)
	} else {
		res.Safety = &safety.Entry
		j.Safety = safety.Entry.Name
	}
	if err := step(JournalSafetyDone); err != nil {
		return abort(err)
	}

	report(o.Progress, StageRestoreDB, 0, 0, "Đang khôi phục dữ liệu…")
	r, err := OpenArchive(path)
	if err != nil {
		return abort(err)
	}
	defer r.Close()
	dumpTmp := filepath.Join(e.d.Layout.TmpDir, filepath.Base(path)+".restore.dump")
	defer os.Remove(dumpTmp)
	if err := r.ExtractFile(EntryDump, dumpTmp); err != nil {
		return abort(err)
	}
	if err := e.dropDB(ctx, j.TempDB); err != nil {
		return abort(err)
	}
	create := "CREATE DATABASE " + QuoteIdent(j.TempDB) + " TEMPLATE template0 ENCODING 'UTF8' OWNER " + QuoteIdent(e.d.DBUser)
	if err := e.d.Tools.Exec(ctx, adminDB, create); err != nil {
		return abort(err)
	}
	if err := e.d.Tools.RestoreInto(ctx, j.TempDB, dumpTmp); err != nil {
		return abort(err)
	}
	if err := step(JournalRestoredTemp); err != nil {
		return abort(err)
	}

	report(o.Progress, StageRestoreMedia, 0, r.Manifest().MediaBytes, "Đang khôi phục ảnh…")
	_ = os.RemoveAll(j.MediaStaging)
	if err := r.ExtractMedia(j.MediaStaging, func(done, total int64) {
		report(o.Progress, StageRestoreMedia, done, total, "Đang khôi phục ảnh…")
	}); err != nil {
		return abort(err)
	}
	if err := step(JournalMediaStaged); err != nil {
		return abort(err)
	}

	// Past this point live data moves: failures roll back instead of aborting.
	report(o.Progress, StageSwap, 0, 0, "Đang hoán đổi dữ liệu…")
	failSwap := func(cause error) (RestoreResult, error) {
		_ = svc.StopServer(context.Background())
		if _, rerr := e.rollback(context.Background(), j); rerr != nil {
			slog.Error("hoàn tác khôi phục gặp lỗi", "error", rerr)
			return res, fmt.Errorf("%w; hoàn tác cũng lỗi: %v", cause, rerr)
		}
		_ = os.Remove(jpath)
		if serr := svc.StartServer(context.Background()); serr != nil {
			slog.Warn("không bật lại được Open POS sau khi hoàn tác", "error", serr)
		}
		res.RolledBack = true
		return res, fmt.Errorf("%w: %v", ErrRestoreRolledBack, cause)
	}
	terminate := "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = " + QuoteLiteral(j.Database) + " AND pid <> pg_backend_pid()"
	if err := e.d.Tools.Exec(ctx, adminDB, terminate); err != nil {
		return failSwap(err)
	}
	if err := e.renameDB(ctx, j.Database, j.PrevDB); err != nil {
		return failSwap(err)
	}
	if err := step(JournalSwapped); err != nil {
		return failSwap(err)
	}
	if err := e.renameDB(ctx, j.TempDB, j.Database); err != nil {
		return failSwap(err)
	}
	if exists(j.MediaDir) {
		if err := os.Rename(j.MediaDir, j.MediaPrev); err != nil {
			return failSwap(err)
		}
	}
	if err := os.Rename(j.MediaStaging, j.MediaDir); err != nil {
		return failSwap(err)
	}
	if err := step(JournalSwappedMedia); err != nil {
		return failSwap(err)
	}

	report(o.Progress, StageStartServer, 0, 0, "Đang khởi động & kiểm tra…")
	if err := svc.StartServer(ctx); err != nil {
		return failSwap(fmt.Errorf("Open POS không khỏe sau khi khôi phục: %w", err))
	}

	report(o.Progress, StageCommit, 0, 0, "Đang hoàn tất…")
	if err := step(JournalCommitted); err != nil {
		slog.Warn("không ghi được nhật ký hoàn tất", "error", err)
	}
	e.finishCommit(context.Background(), j)
	return res, nil
}

func (e *Engine) finishCommit(ctx context.Context, j Journal) {
	if err := e.dropDB(ctx, j.PrevDB); err != nil {
		slog.Warn("không xoá được cơ sở dữ liệu cũ", "db", j.PrevDB, "error", err)
		return // keep the journal so the next start finishes cleanup
	}
	if err := os.RemoveAll(j.MediaPrev); err != nil {
		slog.Warn("không xoá được media cũ", "error", err)
		return
	}
	_ = os.Remove(JournalPath(e.d.Layout))
}

// RecoverInterrupted resolves a restore journal left by a crash. Call it before auto-start.
func (e *Engine) RecoverInterrupted(ctx context.Context, svc ServiceControl) (RecoveryOutcome, error) {
	jpath := JournalPath(e.d.Layout)
	j, ok, err := ReadJournal(jpath)
	if err != nil {
		return RecoveryNone, err
	}
	if !ok {
		return RecoveryNone, nil
	}
	if svc != nil {
		if err := svc.EnsurePostgres(ctx); err != nil {
			return RecoveryNone, fmt.Errorf("không bật được PostgreSQL để xử lý khôi phục dở dang: %w", err)
		}
	}
	if j.Stage == JournalCommitted {
		e.finishCommit(ctx, j)
		return RecoveryCompleted, nil
	}
	restored, err := e.rollback(ctx, j)
	if err != nil {
		return RecoveryNone, err
	}
	_ = os.Remove(jpath)
	if restored {
		return RecoveryRolledBack, nil
	}
	return RecoveryCleaned, nil
}
```

Note on `RecoveryCompleted` + `finishCommit` failure: the journal is kept and the next start retries.

- [ ] **Step 5: Run tests**

Run: `go test -race ./internal/backup/ -v`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add apps/launcher/internal/backup
git commit -m "feat(launcher/backup): journaled in-place restore with rollback and crash recovery"
```

---

### Task 11: App `backupController` and Coordinator integration

**Files:**
- Create: `apps/launcher/internal/app/backup.go`
- Modify: `apps/launcher/internal/app/coordinator.go` (struct field, `NewCoordinator`, `openExistingWorkspaceLocked`, `detachSupervisor`, `Shutdown`)
- Test: `apps/launcher/internal/app/backup_test.go`

**Interfaces:**
- Consumes: everything exported from `internal/backup`; `config.BackupConfig.Validate/ValidateLocation`; `Coordinator.ApplySettings`
- Produces (all on `*Coordinator`):
  - `BackupStatus() BackupStatus`
  - `ListBackups() ([]backup.Listed, error)`
  - `BackupNow(ctx context.Context) (backup.CreateResult, error)`
  - `CancelBackup()`
  - `DeleteBackup(item backup.Listed) error`
  - `InspectBackup(ctx context.Context, path string) (backup.Inspection, error)`
  - `RestoreBackup(ctx context.Context, path string, allowWithoutSafety bool) (backup.RestoreResult, error)`
  - `SaveBackupSettings(ctx context.Context, b config.BackupConfig) error`
  - `StopAllServices(ctx context.Context) (preStopWarning error, err error)`
  - `PreStopBackup(ctx context.Context) error`
  - Types: `BackupStatus{Job backup.Kind; Restoring bool; Progress backup.Progress; LastSuccess backup.Entry; HasLastSuccess bool; LastError string; LastErrorAt time.Time; ConsecutiveFailures int; AutoEnabled bool; NextDue time.Time; SecondaryDir string; SecondaryState SecondaryState; SecondaryDetail string; ToolsError string}`; `SecondaryState` = `SecondaryUnset | SecondaryOK | SecondaryMissing`

- [ ] **Step 1: Write failing tests** — `apps/launcher/internal/app/backup_test.go`:

```go
package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/backup"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

type appFakePG struct {
	mu      sync.Mutex
	dumpErr error
	block   chan struct{}
	started chan struct{}
}

func (f *appFakePG) Available() error { return nil }
func (f *appFakePG) Dump(ctx context.Context, _ string, out string) error {
	f.mu.Lock()
	block, started, derr := f.block, f.started, f.dumpErr
	f.mu.Unlock()
	if started != nil {
		select {
		case started <- struct{}{}:
		default:
		}
	}
	if block != nil {
		select {
		case <-block:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if derr != nil {
		return derr
	}
	return os.WriteFile(out, []byte("DUMP"), 0o644)
}
func (f *appFakePG) ListArchive(context.Context, string) error         { return nil }
func (f *appFakePG) RestoreInto(context.Context, string, string) error { return nil }
func (f *appFakePG) Exec(context.Context, string, string) error        { return nil }
func (f *appFakePG) QueryScalar(_ context.Context, _ string, sql string) (string, error) {
	switch {
	case strings.Contains(sql, "pg_database_size"):
		return "1000", nil
	case strings.Contains(sql, "schema_migrations"):
		return "000028_use_uuidv7_defaults.sql", nil
	case strings.Contains(sql, "server_version"):
		return "18.1", nil
	}
	return "", nil
}

type stepClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *stepClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(time.Second)
	return c.t
}

var healthySnap = supervisor.SystemSnapshot{
	Postgres: supervisor.ServiceStatus{ID: supervisor.ServicePostgres, State: supervisor.StateRunning, Healthy: true},
	Server:   supervisor.ServiceStatus{ID: supervisor.ServiceServer, State: supervisor.StateRunning, Healthy: true, Version: "v0.12.0"},
}

func newBackupTestCoordinator(t *testing.T, snap supervisor.SystemSnapshot) (*Coordinator, workspace.Layout, *fakeServiceManager, *appFakePG, *[]string) {
	t.Helper()
	c, layout, svc := newCoordinatorWithFake(t, snap)
	pg := &appFakePG{}
	var notes []string
	var mu sync.Mutex
	c.hooks.Notify = func(title, body string) { mu.Lock(); notes = append(notes, title+": "+body); mu.Unlock() }
	c.backup.clock = &stepClock{t: time.Date(2026, 12, 16, 12, 0, 0, 0, time.Local)}
	c.backup.newTools = func(workspace.Layout, config.Config, string) backup.PGTools { return pg }
	c.backup.runner = func(context.Context, string, []string, []string) ([]byte, error) {
		return []byte("000028_use_uuidv7_defaults.sql\n"), nil
	}
	return c, layout, svc, pg, &notes
}

func TestBackupNow_RecordsSuccess(t *testing.T) {
	c, layout, _, _, _ := newBackupTestCoordinator(t, healthySnap)
	changed := 0
	unsub := c.Subscribe(func() { changed++ })
	defer unsub()
	res, err := c.BackupNow(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(res.Entry.Path) != layout.BackupsDir || res.Entry.Kind != backup.KindManual {
		t.Fatalf("entry = %+v", res.Entry)
	}
	st := c.BackupStatus()
	if !st.HasLastSuccess || st.LastSuccess.Name != res.Entry.Name || st.ConsecutiveFailures != 0 || st.Job != "" {
		t.Fatalf("status = %+v", st)
	}
	if changed == 0 {
		t.Fatal("subscribers not notified")
	}
}

func TestBackupNow_FailsWhenPostgresStoppedAndNotifiesAtThreshold(t *testing.T) {
	stopped := supervisor.SystemSnapshot{}
	c, _, _, _, notes := newBackupTestCoordinator(t, stopped)
	for i := 1; i <= backup.FailureNotifyThreshold; i++ {
		if _, err := c.BackupNow(context.Background()); !errors.Is(err, backup.ErrPostgresNotRunning) {
			t.Fatalf("attempt %d: want ErrPostgresNotRunning, got %v", i, err)
		}
	}
	st := c.BackupStatus()
	if st.ConsecutiveFailures != backup.FailureNotifyThreshold || st.LastError == "" {
		t.Fatalf("status = %+v", st)
	}
	if len(*notes) != 1 || !strings.HasPrefix((*notes)[0], "Sao lưu thất bại") {
		t.Fatalf("notes = %v", *notes)
	}
}

func TestBackupNow_BusyWhileRestoring(t *testing.T) {
	c, _, _, _, _ := newBackupTestCoordinator(t, healthySnap)
	c.backup.mu.Lock()
	c.backup.status.Restoring = true
	c.backup.mu.Unlock()
	if _, err := c.BackupNow(context.Background()); !errors.Is(err, backup.ErrBusy) {
		t.Fatalf("want ErrBusy, got %v", err)
	}
}

func countKind(t *testing.T, dir string, kind backup.Kind) int {
	t.Helper()
	es, _ := backup.Scan(dir, backup.LocationLocal, time.Local)
	n := 0
	for _, e := range es {
		if e.Kind == kind {
			n++
		}
	}
	return n
}

func TestStopAllServices_RunsPreStopBackupFirst(t *testing.T) {
	c, layout, svc, _, _ := newBackupTestCoordinator(t, healthySnap)
	warn, err := c.StopAllServices(context.Background())
	if err != nil || warn != nil {
		t.Fatalf("warn=%v err=%v", warn, err)
	}
	if countKind(t, layout.BackupsDir, backup.KindPreStop) != 1 {
		t.Fatal("expected one prestop backup")
	}
	if order := svc.snapshotOrder(); len(order) == 0 || order[len(order)-1] != "stop-all" {
		t.Fatalf("order = %v", order)
	}
}

func TestStopAllServices_SkipsWhenFreshBackupExists(t *testing.T) {
	c, layout, _, _, _ := newBackupTestCoordinator(t, healthySnap)
	if _, err := c.BackupNow(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := c.StopAllServices(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := countKind(t, layout.BackupsDir, backup.KindPreStop); n != 0 {
		t.Fatalf("prestop count = %d, want 0 (fresh manual backup)", n)
	}
}

func TestStopAllServices_SkipButtonCancelsWithoutFailure(t *testing.T) {
	c, _, svc, pg, _ := newBackupTestCoordinator(t, healthySnap)
	pg.block, pg.started = make(chan struct{}), make(chan struct{}, 1)
	go func() {
		<-pg.started
		c.CancelBackup()
	}()
	warn, err := c.StopAllServices(context.Background())
	if err != nil || warn != nil {
		t.Fatalf("warn=%v err=%v", warn, err)
	}
	if c.BackupStatus().ConsecutiveFailures != 0 {
		t.Fatal("skip must not count as failure")
	}
	if order := svc.snapshotOrder(); order[len(order)-1] != "stop-all" {
		t.Fatalf("order = %v", order)
	}
}

func TestStopAllServices_PreStopFailureStillStops(t *testing.T) {
	c, _, svc, pg, _ := newBackupTestCoordinator(t, healthySnap)
	pg.dumpErr = errors.New("disk on fire")
	warn, err := c.StopAllServices(context.Background())
	if err != nil || warn == nil {
		t.Fatalf("want warning and nil err, got warn=%v err=%v", warn, err)
	}
	if order := svc.snapshotOrder(); order[len(order)-1] != "stop-all" {
		t.Fatalf("order = %v", order)
	}
}

func TestSaveBackupSettings_PersistsAndValidates(t *testing.T) {
	c, layout, _, _, _ := newBackupTestCoordinator(t, healthySnap)
	nb := config.DefaultBackup()
	nb.IntervalHours = 6
	nb.SecondaryDir = filepath.Join(filepath.Dir(layout.Root), "usb-"+filepath.Base(layout.Root))
	if err := c.SaveBackupSettings(context.Background(), nb); err != nil {
		t.Fatal(err)
	}
	got, _ := config.Load(layout.ConfigFile)
	if got.Backup != nb {
		t.Fatalf("persisted %+v", got.Backup)
	}
	nb.SecondaryDir = filepath.Join(layout.Root, "inside")
	if err := c.SaveBackupSettings(context.Background(), nb); err == nil {
		t.Fatal("secondary inside data dir must be rejected")
	}
}

func TestDeleteBackup_ProtectsNewest(t *testing.T) {
	c, _, _, _, _ := newBackupTestCoordinator(t, healthySnap)
	first, _ := c.BackupNow(context.Background())
	second, _ := c.BackupNow(context.Background())
	items, err := c.ListBackups()
	if err != nil || len(items) != 2 {
		t.Fatalf("items=%v err=%v", items, err)
	}
	for _, it := range items {
		err := c.DeleteBackup(it)
		switch it.Name {
		case second.Entry.Name:
			if !errors.Is(err, backup.ErrProtectedBackup) {
				t.Fatalf("newest delete err = %v", err)
			}
		case first.Entry.Name:
			if err != nil {
				t.Fatalf("older delete err = %v", err)
			}
		}
	}
}

func TestRestoreBackup_StopsAndStartsServerAndNotifies(t *testing.T) {
	c, _, svc, _, notes := newBackupTestCoordinator(t, healthySnap)
	src, err := c.BackupNow(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.RestoreBackup(context.Background(), src.Entry.Path, false); err != nil {
		t.Fatal(err)
	}
	order := strings.Join(svc.snapshotOrder(), ",")
	if !strings.Contains(order, "stop") || !strings.HasSuffix(order, "start") {
		t.Fatalf("order = %s", order)
	}
	if c.BackupStatus().Restoring {
		t.Fatal("Restoring must be cleared")
	}
	if len(*notes) == 0 || !strings.HasPrefix((*notes)[len(*notes)-1], "Khôi phục thành công") {
		t.Fatalf("notes = %v", *notes)
	}
}

func TestScheduleInput_TracksHealthySinceAndBusy(t *testing.T) {
	c, _, svc, _, _ := newBackupTestCoordinator(t, healthySnap)
	in := c.backup.scheduleInput()
	if in.HealthySince.IsZero() || !in.Enabled || in.Interval != 2*time.Hour {
		t.Fatalf("input = %+v", in)
	}
	svc.mu.Lock()
	svc.snap = supervisor.SystemSnapshot{}
	svc.mu.Unlock()
	if in := c.backup.scheduleInput(); !in.HealthySince.IsZero() {
		t.Fatal("HealthySince must reset when unhealthy")
	}
}
```

- [ ] **Step 2: Run to verify failure**

Run: `go test ./internal/app/ -run 'Backup|StopAllServices|SaveBackupSettings|DeleteBackup|RestoreBackup|ScheduleInput' -v`
Expected: FAIL — `c.backup undefined`.

- [ ] **Step 3: Implement `apps/launcher/internal/app/backup.go`**

```go
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/backup"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

type SecondaryState string

const (
	SecondaryUnset   SecondaryState = "unset"
	SecondaryOK      SecondaryState = "ok"
	SecondaryMissing SecondaryState = "missing"
)

type BackupStatus struct {
	Job                 backup.Kind // "" when idle
	Restoring           bool
	Progress            backup.Progress
	LastSuccess         backup.Entry
	HasLastSuccess      bool
	LastError           string
	LastErrorAt         time.Time
	ConsecutiveFailures int
	AutoEnabled         bool
	NextDue             time.Time
	SecondaryDir        string
	SecondaryState      SecondaryState
	SecondaryDetail     string
	ToolsError          string
}

type backupController struct {
	c        *Coordinator
	clock    backup.Clock
	runner   backup.CmdRunner
	tick     time.Duration
	newTools func(l workspace.Layout, cfg config.Config, password string) backup.PGTools

	runMu sync.Mutex // one backup/restore job at a time (spec "backupMu")

	mu           sync.Mutex
	status       BackupStatus
	cancel       context.CancelFunc
	healthySince time.Time
	lastFailure  time.Time
	sched        *backup.Scheduler
	probe        backup.SchemaProbe
	probeExe     string
}

func newBackupController(c *Coordinator) *backupController {
	b := &backupController{c: c, clock: backup.SystemClock{}, runner: hiddenCmdRunner, tick: backup.SchedulerTick}
	b.newTools = func(l workspace.Layout, cfg config.Config, pw string) backup.PGTools {
		return &backup.ExecPGTools{BinDir: l.PostgresBinDir, User: cfg.Postgres.User, Password: pw, Port: cfg.Postgres.Port, Run: b.runner}
	}
	b.status.SecondaryState = SecondaryUnset
	return b
}

// ---- engine wiring ----

func (b *backupController) engine() (*backup.Engine, workspace.Layout, config.Config, error) {
	layout, cfg := b.c.Layout(), b.c.Config()
	if layout.Root == "" {
		return nil, layout, cfg, errors.New("chưa có thư mục dữ liệu")
	}
	pw, err := config.ReadDBPassword(layout.ServerEnvFile)
	if err != nil {
		return nil, layout, cfg, fmt.Errorf("không đọc được mật khẩu cơ sở dữ liệu: %s", config.RedactSecrets(err.Error()))
	}
	e := backup.NewEngine(backup.Deps{
		Layout: layout, Database: cfg.Postgres.Database, DBUser: cfg.Postgres.User,
		Tools: b.newTools(layout, cfg, pw), Now: b.clock.Now, Loc: time.Local, AppVersion: b.appVersion,
	})
	return e, layout, cfg, nil
}

func (b *backupController) appVersion(ctx context.Context) string {
	if v := strings.TrimSpace(b.c.Snapshot().Server.Version); v != "" {
		return v
	}
	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out, err := b.runner(cctx, b.c.Layout().ServerExe, []string{"--version"}, nil)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func (b *backupController) schemaProbe(l workspace.Layout) backup.SchemaProbe {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.probe == nil || b.probeExe != l.ServerExe {
		b.probe, b.probeExe = backup.BinarySchemaProbe(b.runner, l.ServerExe), l.ServerExe
	}
	return b.probe
}

type supervisorControl struct{ c *Coordinator }

func (s supervisorControl) svc() (supervisor.ServiceManager, error) {
	if svc := s.c.Services(); svc != nil {
		return svc, nil
	}
	return nil, errors.New("dịch vụ chưa sẵn sàng")
}

func (s supervisorControl) EnsurePostgres(ctx context.Context) error {
	svc, err := s.svc()
	if err != nil {
		return err
	}
	if snap := svc.Snapshot(); snap.Postgres.State == supervisor.StateRunning && snap.Postgres.Healthy {
		return nil
	}
	return svc.Start(ctx, supervisor.ServicePostgres)
}

func (s supervisorControl) StopServer(ctx context.Context) error {
	svc, err := s.svc()
	if err != nil {
		return err
	}
	return svc.Stop(ctx, supervisor.ServiceServer)
}

func (s supervisorControl) StartServer(ctx context.Context) error {
	svc, err := s.svc()
	if err != nil {
		return err
	}
	return svc.Start(ctx, supervisor.ServiceServer)
}

// ---- status ----

func (b *backupController) snapshot() BackupStatus {
	cfg := b.c.Config()
	b.mu.Lock()
	st := b.status
	b.mu.Unlock()
	st.AutoEnabled = cfg.Backup.AutoEnabled
	st.SecondaryDir = strings.TrimSpace(cfg.Backup.SecondaryDir)
	if st.SecondaryDir == "" {
		st.SecondaryState, st.SecondaryDetail = SecondaryUnset, ""
	}
	if st.HasLastSuccess {
		st.NextDue = backup.NextDue(st.LastSuccess.CreatedAt, time.Duration(cfg.Backup.IntervalHours)*time.Hour)
	}
	return st
}

func (b *backupController) update(fn func(st *BackupStatus)) {
	b.mu.Lock()
	fn(&b.status)
	b.mu.Unlock()
	b.c.notifyChange()
}

func (b *backupController) setProgress(p backup.Progress) {
	b.update(func(st *BackupStatus) { st.Progress = p })
}

// refresh rescans the local catalog and tool availability.
func (b *backupController) refresh() {
	layout := b.c.Layout()
	if layout.Root == "" {
		return
	}
	entries, err := backup.Scan(layout.BackupsDir, backup.LocationLocal, time.Local)
	if err != nil {
		slog.Warn("không quét được thư mục sao lưu", "error", err)
	}
	last, ok := backup.NewestSuccess(entries)
	toolsErr := ""
	if err := (&backup.ExecPGTools{BinDir: layout.PostgresBinDir}).Available(); err != nil {
		toolsErr = err.Error()
	}
	secState, secDetail := SecondaryUnset, ""
	if d := strings.TrimSpace(b.c.Config().Backup.SecondaryDir); d != "" {
		if _, err := os.Stat(d); err != nil {
			secState, secDetail = SecondaryMissing, "Không truy cập được "+d
		} else if ok {
			if p := filepath.Join(d, last.Name); fileExists(p) {
				secState, secDetail = SecondaryOK, p
			}
		}
	}
	b.update(func(st *BackupStatus) {
		st.LastSuccess, st.HasLastSuccess, st.ToolsError = last, ok, toolsErr
		st.SecondaryState, st.SecondaryDetail = secState, secDetail
	})
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }

func (b *backupController) recordSuccess(res backup.CreateResult, secondaryDir string) {
	b.update(func(st *BackupStatus) {
		st.LastSuccess, st.HasLastSuccess = res.Entry, true
		st.LastError, st.ConsecutiveFailures = "", 0
		switch {
		case secondaryDir == "":
			st.SecondaryState, st.SecondaryDetail = SecondaryUnset, ""
		case res.SecondaryErr != nil:
			st.SecondaryState, st.SecondaryDetail = SecondaryMissing, res.SecondaryErr.Error()
		default:
			st.SecondaryState, st.SecondaryDetail = SecondaryOK, res.SecondaryPath
		}
	})
	b.mu.Lock()
	b.lastFailure = time.Time{}
	b.mu.Unlock()
	slog.Info("backup created", "kind", string(res.Entry.Kind), "file", res.Entry.Name, "bytes", res.Entry.SizeBytes, "pruned", len(res.Pruned))
	if res.SecondaryErr != nil {
		slog.Warn("secondary backup copy failed", "error", res.SecondaryErr)
	}
}

func (b *backupController) recordFailure(kind backup.Kind, err error) {
	now := b.clock.Now()
	msg := config.RedactSecrets(err.Error())
	var n int
	b.mu.Lock()
	b.lastFailure = now
	b.status.ConsecutiveFailures++
	n = b.status.ConsecutiveFailures
	b.status.LastError, b.status.LastErrorAt = msg, now
	b.mu.Unlock()
	b.c.notifyChange()
	slog.Warn("backup failed", "kind", string(kind), "consecutive", n, "error", msg)
	if n == backup.FailureNotifyThreshold && b.c.hooks.Notify != nil {
		b.c.hooks.Notify("Sao lưu thất bại", fmt.Sprintf("Sao lưu đã lỗi %d lần liên tiếp: %s", n, msg))
	}
}

// ---- jobs ----

func (b *backupController) run(ctx context.Context, kind backup.Kind) (backup.CreateResult, error) {
	b.runMu.Lock()
	defer b.runMu.Unlock()
	return b.runLocked(ctx, kind)
}

func (b *backupController) runLocked(ctx context.Context, kind backup.Kind) (backup.CreateResult, error) {
	var res backup.CreateResult
	b.mu.Lock()
	restoring := b.status.Restoring
	b.mu.Unlock()
	if restoring {
		return res, backup.ErrBusy
	}
	if snap := b.c.Snapshot(); snap.Postgres.State != supervisor.StateRunning || !snap.Postgres.Healthy {
		b.recordFailure(kind, backup.ErrPostgresNotRunning)
		return res, backup.ErrPostgresNotRunning
	}
	e, _, cfg, err := b.engine()
	if err != nil {
		b.recordFailure(kind, err)
		return res, err
	}
	jobCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	b.update(func(st *BackupStatus) { st.Job, st.Progress = kind, backup.Progress{} })
	b.mu.Lock()
	b.cancel = cancel
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		b.cancel = nil
		b.mu.Unlock()
		b.update(func(st *BackupStatus) { st.Job, st.Progress = "", backup.Progress{} })
	}()

	secondary := strings.TrimSpace(cfg.Backup.SecondaryDir)
	res, err = e.Create(jobCtx, backup.CreateOptions{
		Kind: kind, SecondaryDir: secondary, Policy: backup.PolicyFromConfig(cfg.Backup),
		Prune: kind != backup.KindSafety, Progress: b.setProgress,
	})
	if err != nil {
		if jobCtx.Err() != nil {
			slog.Info("backup cancelled", "kind", string(kind))
			return res, context.Canceled
		}
		b.recordFailure(kind, err)
		return res, err
	}
	b.recordSuccess(res, secondary)
	return res, nil
}

func (b *backupController) cancelJob() {
	b.mu.Lock()
	cancel := b.cancel
	b.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (b *backupController) freshSuccess() bool {
	st := b.snapshot()
	return st.HasLastSuccess && b.clock.Now().Sub(st.LastSuccess.CreatedAt) < backup.PreStopFreshness
}

func (b *backupController) preStop(ctx context.Context) error {
	if !b.c.Config().Backup.BackupBeforeStop {
		return nil
	}
	if snap := b.c.Snapshot(); snap.Postgres.State != supervisor.StateRunning || !snap.Postgres.Healthy {
		return nil
	}
	if b.freshSuccess() {
		return nil
	}
	b.runMu.Lock() // waits for an in-flight backup, which then satisfies freshness
	defer b.runMu.Unlock()
	if b.freshSuccess() {
		return nil
	}
	_, err := b.runLocked(ctx, backup.KindPreStop)
	if errors.Is(err, context.Canceled) {
		return nil // "Bỏ qua & Dừng ngay"
	}
	return err
}

func (b *backupController) restore(ctx context.Context, path string, allow bool) (backup.RestoreResult, error) {
	b.runMu.Lock()
	defer b.runMu.Unlock()
	e, layout, _, err := b.engine()
	if err != nil {
		return backup.RestoreResult{}, err
	}
	b.update(func(st *BackupStatus) { st.Restoring, st.Progress = true, backup.Progress{} })
	defer b.update(func(st *BackupStatus) { st.Restoring, st.Progress = false, backup.Progress{} })

	res, err := e.Restore(ctx, path, backup.RestoreOptions{
		AllowWithoutSafety: allow, Probe: b.schemaProbe(layout), Services: supervisorControl{b.c}, Progress: b.setProgress,
	})
	b.refresh()
	notify := b.c.hooks.Notify
	switch {
	case err == nil:
		slog.Info("restore completed", "source", path)
		if notify != nil {
			notify("Khôi phục thành công", "Dữ liệu đã được khôi phục. Các máy trạm có thể cần đăng nhập lại.")
		}
	case errors.Is(err, backup.ErrSafetyBackupFailed):
		slog.Warn("restore aborted: safety backup failed", "error", config.RedactSecrets(err.Error()))
	default:
		slog.Error("restore failed", "rolled_back", res.RolledBack, "error", config.RedactSecrets(err.Error()))
		if notify != nil {
			notify("Khôi phục thất bại", config.RedactSecrets(err.Error()))
		}
	}
	return res, err
}

// ---- scheduler & lifecycle ----

func (b *backupController) scheduleInput() backup.ScheduleInput {
	now := b.clock.Now()
	snap := b.c.Snapshot()
	cfg := b.c.Config()
	healthy := snap.Postgres.State == supervisor.StateRunning && snap.Postgres.Healthy &&
		snap.Server.State == supervisor.StateRunning && snap.Server.Healthy
	b.mu.Lock()
	defer b.mu.Unlock()
	if healthy {
		if b.healthySince.IsZero() {
			b.healthySince = now
		}
	} else {
		b.healthySince = time.Time{}
	}
	in := backup.ScheduleInput{
		Now: now, Enabled: cfg.Backup.AutoEnabled, HealthySince: b.healthySince,
		Busy:        b.status.Job != "" || b.status.Restoring,
		LastFailure: b.lastFailure, ConsecutiveFailures: b.status.ConsecutiveFailures,
		Interval: time.Duration(cfg.Backup.IntervalHours) * time.Hour,
	}
	if b.status.HasLastSuccess {
		in.LastSuccess = b.status.LastSuccess.CreatedAt
	}
	return in
}

// start runs after a workspace opens: crash recovery, housekeeping, catalog refresh, scheduler.
func (b *backupController) start(ctx context.Context) {
	b.stop()
	if e, layout, cfg, err := b.engine(); err == nil {
		out, rerr := e.RecoverInterrupted(ctx, supervisorControl{b.c})
		switch {
		case rerr != nil:
			slog.Error("không xử lý được lần khôi phục dở dang", "error", config.RedactSecrets(rerr.Error()))
		case out == backup.RecoveryRolledBack && b.c.hooks.Notify != nil:
			b.c.hooks.Notify("Open POS Launcher", "Khôi phục bị gián đoạn, đã quay về dữ liệu trước đó.")
		}
		dirs := []string{backup.PartialDir(layout)}
		if d := strings.TrimSpace(cfg.Backup.SecondaryDir); d != "" {
			dirs = append(dirs, d)
		}
		backup.CleanupPartials(b.clock.Now(), time.Hour, dirs...)
	} else {
		slog.Warn("sao lưu chưa sẵn sàng", "error", err)
	}
	b.refresh()
	sched := backup.NewScheduler(b.tick, b.scheduleInput, func(ctx context.Context) {
		_, _ = b.run(ctx, backup.KindAuto)
	})
	b.mu.Lock()
	b.sched = sched
	b.healthySince = time.Time{}
	b.mu.Unlock()
	sched.Start()
}

func (b *backupController) stop() {
	b.mu.Lock()
	sched := b.sched
	b.sched = nil
	b.mu.Unlock()
	b.cancelJob()
	if sched != nil {
		sched.Stop()
	}
}

// ---- Coordinator API ----

func (c *Coordinator) BackupStatus() BackupStatus { return c.backup.snapshot() }

func (c *Coordinator) BackupNow(ctx context.Context) (backup.CreateResult, error) {
	return c.backup.run(ctx, backup.KindManual)
}

func (c *Coordinator) CancelBackup() { c.backup.cancelJob() }

func (c *Coordinator) PreStopBackup(ctx context.Context) error { return c.backup.preStop(ctx) }

// StopAllServices runs the pre-stop backup (spec §5.3) and then StopAll. A backup
// failure never blocks stopping; it is returned as preStopWarning.
func (c *Coordinator) StopAllServices(ctx context.Context) (preStopWarning error, err error) {
	preStopWarning = c.backup.preStop(ctx)
	if svc := c.Services(); svc != nil {
		err = svc.StopAll(ctx)
	}
	return preStopWarning, err
}

func (c *Coordinator) ListBackups() ([]backup.Listed, error) {
	layout, cfg := c.Layout(), c.Config()
	local, err := backup.Scan(layout.BackupsDir, backup.LocationLocal, time.Local)
	if err != nil {
		return nil, err
	}
	var secondary []backup.Entry
	if d := strings.TrimSpace(cfg.Backup.SecondaryDir); d != "" {
		secondary, _ = backup.Scan(d, backup.LocationSecondary, time.Local)
	}
	return backup.Merge(local, secondary), nil
}

func (c *Coordinator) DeleteBackup(item backup.Listed) error {
	local, err := backup.Scan(c.Layout().BackupsDir, backup.LocationLocal, time.Local)
	if err != nil {
		return err
	}
	if newest, ok := backup.NewestSuccess(local); ok && newest.Name == item.Name {
		return backup.ErrProtectedBackup
	}
	var errs []error
	if item.OnLocal {
		if err := os.Remove(item.Path); err != nil && !os.IsNotExist(err) {
			errs = append(errs, err)
		}
	}
	if item.OnSecondary && item.SecondaryPath != "" {
		if err := os.Remove(item.SecondaryPath); err != nil && !os.IsNotExist(err) {
			errs = append(errs, err)
		}
	}
	c.backup.refresh()
	return errors.Join(errs...)
}

func (c *Coordinator) InspectBackup(ctx context.Context, path string) (backup.Inspection, error) {
	e, layout, _, err := c.backup.engine()
	if err != nil {
		return backup.Inspection{}, err
	}
	return e.Inspect(ctx, path, c.backup.schemaProbe(layout))
}

func (c *Coordinator) RestoreBackup(ctx context.Context, path string, allowWithoutSafety bool) (backup.RestoreResult, error) {
	if err := c.acquireOps(ctx); err != nil {
		return backup.RestoreResult{}, err
	}
	defer c.releaseOps()
	if c.isClosed() {
		return backup.RestoreResult{}, errCoordinatorClosed
	}
	return c.backup.restore(ctx, path, allowWithoutSafety)
}

func (c *Coordinator) SaveBackupSettings(ctx context.Context, nb config.BackupConfig) error {
	nb.SecondaryDir = strings.TrimSpace(nb.SecondaryDir)
	if err := nb.Validate(); err != nil {
		return err
	}
	if err := nb.ValidateLocation(c.Layout().Root); err != nil {
		return err
	}
	next := c.Config()
	next.Backup = nb
	return c.ApplySettings(ctx, next, false)
}
```

- [ ] **Step 4: Wire into `coordinator.go`**

1. Add field to `Coordinator`: `backup *backupController` (after `autoStartDone`).
2. In `NewCoordinator`, build the struct into a variable, then `c.backup = newBackupController(c)` and return `c`:

```go
func NewCoordinator(hooks HostHooks) *Coordinator {
	c := &Coordinator{
		hooks: hooks,
		mode:  ModeWizard,
		cfg:   config.Default(),
		subs:  make(map[int]func()),
		ops:   make(chan struct{}, 1),
	}
	c.backup = newBackupController(c)
	return c
}
```

3. Change `func (c *Coordinator) openExistingWorkspaceLocked(_ context.Context, dir string) error` to take `ctx context.Context`, and after the final `c.notifyChange()` add `c.backup.start(ctx)` before `return nil`.
4. At the top of `detachSupervisor()` add `c.backup.stop()`.
5. In `Shutdown`, right after the auto-start wait block and **before** `c.acquireOps(ctx)`, add `c.backup.stop()`.

- [ ] **Step 5: Run tests**

Run: `go test -race ./internal/app/ ./internal/ui/ -v`
Expected: PASS (existing UI tests open workspaces; `start` finds no journal and tools missing, which only sets `ToolsError`).

- [ ] **Step 6: Commit**

```bash
git add apps/launcher/internal/app
git commit -m "feat(launcher/app): backup controller, scheduler lifecycle, pre-stop hook and restore exclusivity"
```

---

### Task 12: UI — "Sao lưu" tab, formatter helpers, restore screen

**Files:**
- Create: `apps/launcher/internal/ui/backup_format.go`
- Create: `apps/launcher/internal/ui/backup.go`
- Modify: `apps/launcher/internal/ui/icons.go` (add `IconArchive`)
- Modify: `apps/launcher/internal/ui/wizard.go:22-26` (`DialogHooks.ConfirmAction`)
- Test: `apps/launcher/internal/ui/backup_test.go`

**Interfaces:**
- Consumes: `app.BackupStatus`, Coordinator backup API (Task 11), `backup.Listed`, `backup.Inspection`
- Produces:
  - `DialogHooks.ConfirmAction func(title, message, detail, actionLabel string) bool`; helper `confirmAction(d DialogHooks, title, message, detail, action string) bool`
  - `BackupView(coord *app.Coordinator, statusSig *ui.Signal[app.BackupStatus], snapSig *ui.Signal[supervisor.SystemSnapshot], cfgSig *ui.Signal[config.Config], dialogs DialogHooks)`
  - Pure helpers: `backupKindLabel(backup.Kind) string`, `relativeAgo(now, t time.Time) string`, `shortAgo(now, t time.Time) string`, `type badgeTone int` (`toneMuted, toneSuccess, toneWarning, toneDanger, toneInfo`), `backupBadge(st app.BackupStatus, now time.Time) (string, badgeTone)`, `nextDueLabel(st app.BackupStatus, snap supervisor.SystemSnapshot, now time.Time) string`, `secondaryLabel(st app.BackupStatus) string`, `restoreStepTitles []string`, `restoreStepIndex(stage backup.Stage) int`, `restoreConfirmDetail(ins backup.Inspection) string`, `toneColor(t badgeTone) s.Color`
  - `IconArchive *ui.SVG`

- [ ] **Step 1: Write failing formatter + view tests** — `backup_test.go`:

```go
package launcherui

import (
	"strings"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/app"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/backup"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
)

func TestRelativeAgo(t *testing.T) {
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.Local)
	cases := map[time.Duration]string{
		20 * time.Second: "vừa xong",
		35 * time.Minute: "35 phút trước",
		3 * time.Hour:    "3 giờ trước",
		50 * time.Hour:   "2 ngày trước",
	}
	for d, want := range cases {
		if got := relativeAgo(now, now.Add(-d)); got != want {
			t.Errorf("relativeAgo(%v) = %q, want %q", d, got, want)
		}
	}
	if got := shortAgo(now, now.Add(-35*time.Minute)); got != "35p trước" {
		t.Errorf("shortAgo = %q", got)
	}
}

func TestBackupBadge(t *testing.T) {
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.Local)
	ok := app.BackupStatus{AutoEnabled: true, HasLastSuccess: true,
		LastSuccess: backup.Entry{CreatedAt: now.Add(-35 * time.Minute)}, NextDue: now.Add(85 * time.Minute)}
	cases := []struct {
		name string
		st   app.BackupStatus
		text string
		tone badgeTone
	}{
		{"healthy", ok, "Đã sao lưu · 35 phút trước", toneSuccess},
		{"restoring", func() app.BackupStatus { s := ok; s.Restoring = true; return s }(), "Đang khôi phục…", toneWarning},
		{"running", func() app.BackupStatus { s := ok; s.Job = backup.KindAuto; return s }(), "Đang sao lưu…", toneInfo},
		{"error", func() app.BackupStatus { s := ok; s.ConsecutiveFailures, s.LastError = 1, "x"; return s }(), "Lỗi", toneDanger},
		{"auto off", func() app.BackupStatus { s := ok; s.AutoEnabled = false; return s }(), "Tự động đang tắt", toneMuted},
		{"never", app.BackupStatus{AutoEnabled: true}, "Chưa có bản sao lưu", toneWarning},
		{"overdue", func() app.BackupStatus { s := ok; s.NextDue = now.Add(-2 * time.Hour); return s }(), "Quá hạn", toneWarning},
	}
	for _, tc := range cases {
		text, tone := backupBadge(tc.st, now)
		if text != tc.text || tone != tc.tone {
			t.Errorf("%s: got %q/%v want %q/%v", tc.name, text, tone, tc.text, tc.tone)
		}
	}
}

func TestNextDueAndSecondaryLabels(t *testing.T) {
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.Local)
	healthy := supervisor.SystemSnapshot{
		Postgres: supervisor.ServiceStatus{State: supervisor.StateRunning, Healthy: true},
		Server:   supervisor.ServiceStatus{State: supervisor.StateRunning, Healthy: true},
	}
	st := app.BackupStatus{AutoEnabled: true, NextDue: now.Add(85 * time.Minute)}
	if got := nextDueLabel(st, healthy, now); got != "sau 1 giờ 25 phút" {
		t.Errorf("nextDue = %q", got)
	}
	if got := nextDueLabel(st, supervisor.SystemSnapshot{}, now); got != "Chờ dịch vụ chạy" {
		t.Errorf("nextDue stopped = %q", got)
	}
	st.AutoEnabled = false
	if got := nextDueLabel(st, healthy, now); got != "Đang tắt" {
		t.Errorf("nextDue off = %q", got)
	}
	for state, want := range map[app.SecondaryState]string{app.SecondaryUnset: "Chưa cấu hình", app.SecondaryOK: "Đã đồng bộ", app.SecondaryMissing: "Không tìm thấy ổ"} {
		if got := secondaryLabel(app.BackupStatus{SecondaryState: state}); got != want {
			t.Errorf("secondary %s = %q", state, got)
		}
	}
}

func TestRestoreStepIndex(t *testing.T) {
	want := map[backup.Stage]int{
		backup.StageStopServer: 0, backup.StageSafety: 1, backup.StageDump: 1, backup.StageRestoreDB: 2,
		backup.StageRestoreMedia: 3, backup.StageSwap: 4, backup.StageStartServer: 5, backup.StageCommit: 5,
	}
	for st, idx := range want {
		if got := restoreStepIndex(st); got != idx {
			t.Errorf("restoreStepIndex(%s) = %d, want %d", st, got, idx)
		}
	}
	if len(restoreStepTitles) != 6 || restoreStepTitles[5] != "Khởi động & kiểm tra" {
		t.Fatalf("titles = %v", restoreStepTitles)
	}
}

func TestRestoreConfirmDetailWarnsOnLiveDBFallback(t *testing.T) {
	ins := backup.Inspection{Manifest: backup.Manifest{Kind: backup.KindManual, AppVersion: "v0.12.0", MediaCount: 214,
		CreatedAt: time.Date(2026, 12, 16, 2, 0, 0, 0, time.UTC)}, SchemaFromLiveDB: true}
	d := restoreConfirmDetail(ins)
	for _, want := range []string{"Thủ công", "v0.12.0", "214 ảnh", "Dữ liệu phát sinh sau thời điểm này sẽ bị thay thế", "nên cập nhật Open POS"} {
		if !strings.Contains(d, want) {
			t.Errorf("detail missing %q:\n%s", want, d)
		}
	}
}

```

(The headless tab tests live in Task 13 because they need the sidebar wiring.)

- [ ] **Step 2: Run to verify failure**

Run: `go test ./internal/ui/ -run 'RelativeAgo|BackupBadge|NextDue|RestoreStep|RestoreConfirm|BackupTab' -v`
Expected: FAIL — `undefined: relativeAgo`.

- [ ] **Step 3: Add `ConfirmAction` to `DialogHooks`** in `wizard.go`:

```go
type DialogHooks struct {
	PickDir       func(title string) string
	PickFile      func(title string, exts []string) string
	Confirm       func(title, message, detail string) bool
	ConfirmAction func(title, message, detail, actionLabel string) bool
}
```

The `confirmAction` helper that falls back to `Confirm` is defined in `backup_format.go` (Step 5).

- [ ] **Step 4: Add the icon** to `icons.go` var block:

```go
	IconArchive    = mustIcon(`<rect x="2" y="3" width="20" height="5" rx="1"/><path d="M4 8v11a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8"/><line x1="10" y1="12" x2="14" y2="12"/>`)
```

- [ ] **Step 5: Implement `backup_format.go`**

```go
package launcherui

import (
	"fmt"
	"strings"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/app"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/backup"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	s "github.com/egoist/mygo/style"
)

type badgeTone int

const (
	toneMuted badgeTone = iota
	toneSuccess
	toneWarning
	toneDanger
	toneInfo
)

func toneColor(t badgeTone) s.Color {
	switch t {
	case toneSuccess:
		return s.Palette.Success
	case toneWarning:
		return s.Palette.Warning
	case toneDanger:
		return s.Palette.Danger
	case toneInfo:
		return s.Palette.Accent
	}
	return s.Palette.TextMuted
}

func backupKindLabel(k backup.Kind) string {
	switch k {
	case backup.KindManual:
		return "Thủ công"
	case backup.KindAuto:
		return "Tự động"
	case backup.KindPreStop:
		return "Trước khi dừng"
	case backup.KindSafety:
		return "An toàn"
	}
	return string(k)
}

func relativeAgo(now, t time.Time) string {
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return "vừa xong"
	case d < time.Hour:
		return fmt.Sprintf("%d phút trước", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%d giờ trước", int(d.Hours()))
	}
	return fmt.Sprintf("%d ngày trước", int(d.Hours()/24))
}

func shortAgo(now, t time.Time) string {
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return "vừa xong"
	case d < time.Hour:
		return fmt.Sprintf("%dp trước", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dg trước", int(d.Hours()))
	}
	return fmt.Sprintf("%dn trước", int(d.Hours()/24))
}

const overdueSlack = 30 * time.Minute

func backupBadge(st app.BackupStatus, now time.Time) (string, badgeTone) {
	switch {
	case st.Restoring:
		return "Đang khôi phục…", toneWarning
	case st.Job != "":
		return "Đang sao lưu…", toneInfo
	case st.ConsecutiveFailures > 0 && st.LastError != "":
		return "Lỗi", toneDanger
	case !st.AutoEnabled:
		return "Tự động đang tắt", toneMuted
	case !st.HasLastSuccess:
		return "Chưa có bản sao lưu", toneWarning
	case !st.NextDue.IsZero() && now.After(st.NextDue.Add(overdueSlack)):
		return "Quá hạn", toneWarning
	}
	return "Đã sao lưu · " + relativeAgo(now, st.LastSuccess.CreatedAt), toneSuccess
}

func servicesHealthy(snap supervisor.SystemSnapshot) bool {
	return snap.Postgres.State == supervisor.StateRunning && snap.Postgres.Healthy &&
		snap.Server.State == supervisor.StateRunning && snap.Server.Healthy
}

func nextDueLabel(st app.BackupStatus, snap supervisor.SystemSnapshot, now time.Time) string {
	switch {
	case !st.AutoEnabled:
		return "Đang tắt"
	case !servicesHealthy(snap):
		return "Chờ dịch vụ chạy"
	case st.NextDue.IsZero() || !now.Before(st.NextDue):
		return "Sắp chạy"
	}
	d := st.NextDue.Sub(now).Round(time.Minute)
	h, m := int(d.Hours()), int(d.Minutes())%60
	if h == 0 {
		return fmt.Sprintf("sau %d phút", m)
	}
	return fmt.Sprintf("sau %d giờ %d phút", h, m)
}

func secondaryLabel(st app.BackupStatus) string {
	switch st.SecondaryState {
	case app.SecondaryOK:
		return "Đã đồng bộ"
	case app.SecondaryMissing:
		return "Không tìm thấy ổ"
	}
	return "Chưa cấu hình"
}

var restoreStepTitles = []string{"Dừng Server", "Tạo bản an toàn", "Khôi phục dữ liệu", "Khôi phục ảnh", "Hoán đổi", "Khởi động & kiểm tra"}

func restoreStepIndex(stage backup.Stage) int {
	switch stage {
	case backup.StageStopServer:
		return 0
	case backup.StageSafety, backup.StagePrepare, backup.StageDump, backup.StageMedia, backup.StageVerify:
		return 1
	case backup.StageRestoreDB:
		return 2
	case backup.StageRestoreMedia:
		return 3
	case backup.StageSwap:
		return 4
	case backup.StageStartServer, backup.StageCommit:
		return 5
	}
	return 0
}

func restoreConfirmDetail(ins backup.Inspection) string {
	m := ins.Manifest
	lines := []string{
		"Thời điểm sao lưu: " + m.CreatedAt.In(time.Local).Format("15:04 02/01/2006"),
		"Loại: " + backupKindLabel(m.Kind),
		"Phiên bản Open POS: " + valueOr(m.AppVersion, "không rõ"),
		fmt.Sprintf("Ảnh món: %d ảnh", m.MediaCount),
		"",
		"Dữ liệu phát sinh sau thời điểm này sẽ bị thay thế. Launcher sẽ tạo bản an toàn trước khi khôi phục.",
	}
	if ins.SchemaFromLiveDB {
		lines = append(lines, "", "Không xác định chính xác phiên bản Open POS; nên cập nhật Open POS trước khi khôi phục.")
	}
	return strings.Join(lines, "\n")
}

func valueOr(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

func confirmAction(d DialogHooks, title, message, detail, action string) bool {
	if d.ConfirmAction != nil {
		return d.ConfirmAction(title, message, detail, action)
	}
	if d.Confirm != nil {
		return d.Confirm(title, message, detail)
	}
	return false
}
```

If `s.Color` is not the exported name of the palette color type, check `go doc github.com/egoist/mygo/style Palette` and use that type in `toneColor`'s signature.

- [ ] **Step 6: Implement `backup.go` (view)**

```go
package launcherui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/app"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/backup"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func listedEqual(a, b []backup.Listed) bool {
	return slices.EqualFunc(a, b, func(x, y backup.Listed) bool {
		return x.Name == y.Name && x.OnLocal == y.OnLocal && x.OnSecondary == y.OnSecondary && x.SizeBytes == y.SizeBytes && x.Broken == y.Broken
	})
}

type restoreStepView struct {
	Index int
	Title string
	State string // "pending" | "running" | "done"
}

func BackupView(coord *app.Coordinator, statusSig *ui.Signal[app.BackupStatus], snapSig *ui.Signal[supervisor.SystemSnapshot], cfgSig *ui.Signal[config.Config], dialogs DialogHooks) {
	c := ui.Current()
	alive := true
	done := make(chan struct{})
	ui.OnCleanup(func() { alive = false; close(done) })

	nowSig := ui.NewSignal(time.Now())
	go func() {
		t := time.NewTicker(30 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case now := <-t.C:
				c.Post(func() {
					if alive {
						nowSig.Set(now)
					}
				})
			}
		}
	}()

	listSig := ui.NewSignalFunc([]backup.Listed(nil), listedEqual)
	filterIdx := ui.NewSignal(0) // 0 all, 1 manual, 2 auto (+prestop), 3 safety
	reload := func() {
		go func() {
			items, err := coord.ListBackups()
			c.Post(func() {
				if !alive {
					return
				}
				if err != nil {
					c.AddToast(ui.Toast{Title: "Không đọc được danh sách sao lưu", Description: err.Error(), Type: "error"})
					return
				}
				listSig.Set(items)
			})
		}()
	}
	ui.Watch(func() string {
		st := statusSig.Get()
		return st.LastSuccess.Path + "|" + string(st.Job) + "|" + strconv.FormatBool(st.Restoring)
	}, func(_, _ string) { reload() })

	filtered := ui.NewMemoFunc(func() []backup.Listed {
		items := listSig.Get()
		f := filterIdx.Get()
		out := make([]backup.Listed, 0, len(items))
		for _, it := range items {
			switch {
			case f == 1 && it.Kind != backup.KindManual,
				f == 2 && it.Kind != backup.KindAuto && it.Kind != backup.KindPreStop,
				f == 3 && it.Kind != backup.KindSafety:
				continue
			}
			out = append(out, it)
		}
		return out
	}, listedEqual)

	backupNow := func() {
		go func() {
			res, err := coord.BackupNow(context.Background())
			c.Post(func() {
				if !alive {
					return
				}
				switch {
				case errors.Is(err, context.Canceled):
					c.Toast("Đã huỷ sao lưu")
				case err != nil:
					c.AddToast(ui.Toast{Title: "Sao lưu thất bại", Description: err.Error(), Type: "error"})
				case res.SecondaryErr != nil:
					c.AddToast(ui.Toast{Title: "Đã sao lưu, nhưng chưa chép được sang đích phụ", Description: res.SecondaryErr.Error(), Type: "error"})
				default:
					c.Toast("Đã sao lưu " + res.Entry.Name)
				}
			})
		}()
	}

	var runRestore func(path string, allow bool)
	runRestore = func(path string, allow bool) {
		go func() {
			_, err := coord.RestoreBackup(context.Background(), path, allow)
			c.Post(func() {
				if !alive {
					return
				}
				if errors.Is(err, backup.ErrSafetyBackupFailed) && !allow {
					if confirmAction(dialogs, "Không tạo được bản an toàn", "Tiếp tục mà không có bản an toàn",
						"Dữ liệu hiện tại có thể đã hỏng nên không sao lưu được. Nếu tiếp tục, dữ liệu hiện tại sẽ bị thay thế và không thể lấy lại.",
						"Tiếp tục mà không có bản an toàn") {
						runRestore(path, true)
					}
					return
				}
				if err != nil {
					c.AddToast(ui.Toast{Title: "Khôi phục thất bại", Description: err.Error(), Type: "error"})
					return
				}
				c.AddToast(ui.Toast{Title: "Khôi phục thành công", Description: "Các máy trạm có thể cần đăng nhập lại."})
			})
		}()
	}
	startRestore := func(path string) {
		go func() {
			ins, err := coord.InspectBackup(context.Background(), path)
			c.Post(func() {
				if !alive {
					return
				}
				if err != nil {
					c.AddToast(ui.Toast{Title: "Không thể khôi phục", Description: err.Error(), Type: "error"})
					return
				}
				if !confirmAction(dialogs, "Khôi phục dữ liệu", "Khôi phục từ bản sao lưu này?", restoreConfirmDetail(ins), "Khôi phục") {
					return
				}
				runRestore(path, false)
			})
		}()
	}
	deleteItem := func(it backup.Listed) {
		if dialogs.Confirm != nil && !dialogs.Confirm("Xóa bản sao lưu", "Xóa "+it.Name+"?", "Tệp sẽ bị xóa khỏi máy (và khỏi đích phụ nếu có). Không thể hoàn tác.") {
			return
		}
		go func() {
			err := coord.DeleteBackup(it)
			c.Post(func() {
				if !alive {
					return
				}
				if err != nil {
					c.AddToast(ui.Toast{Title: "Không xóa được", Description: err.Error(), Type: "error"})
					return
				}
				c.Toast("Đã xóa bản sao lưu")
				reload()
			})
		}()
	}

	// Settings form state.
	cur := cfgSig.Peek().Backup
	autoSig := ui.NewSignal(cur.AutoEnabled)
	intervalSig := ui.NewSignal(cur.IntervalHours)
	intervalOpts := ui.NewSignalFunc(slices.Clone(config.AllowedBackupIntervals), slices.Equal)
	beforeStopSig := ui.NewSignal(cur.BackupBeforeStop)
	secondarySig := ui.NewSignal(cur.SecondaryDir)
	keepAllStr := ui.NewSignal(strconv.Itoa(cur.KeepAllHours))
	keepDailyStr := ui.NewSignal(strconv.Itoa(cur.KeepDailyDays))
	retentionOpen := ui.NewSignal(false)
	settingsErr := ui.NewSignal("")
	saving := ui.NewSignal(false)
	sameVolume := ui.NewMemo(func() bool {
		d := strings.TrimSpace(secondarySig.Get())
		return d != "" && config.SameVolume(d, coord.Layout().Root)
	})
	saveSettings := func() {
		ka, e1 := strconv.Atoi(strings.TrimSpace(keepAllStr.Peek()))
		kd, e2 := strconv.Atoi(strings.TrimSpace(keepDailyStr.Peek()))
		if e1 != nil || e2 != nil {
			settingsErr.Set("Số giờ và số ngày giữ bản sao lưu phải là số nguyên.")
			return
		}
		nb := config.BackupConfig{
			AutoEnabled: autoSig.Peek(), IntervalHours: intervalSig.Peek(), BackupBeforeStop: beforeStopSig.Peek(),
			KeepAllHours: ka, KeepDailyDays: kd, SecondaryDir: strings.TrimSpace(secondarySig.Peek()),
		}
		if err := nb.Validate(); err != nil {
			settingsErr.Set(err.Error())
			return
		}
		if err := nb.ValidateLocation(coord.Layout().Root); err != nil {
			settingsErr.Set(err.Error())
			return
		}
		settingsErr.Set("")
		saving.Set(true)
		go func() {
			err := coord.SaveBackupSettings(context.Background(), nb)
			c.Post(func() {
				if !alive {
					return
				}
				saving.Set(false)
				if err != nil {
					c.AddToast(ui.Toast{Title: "Lưu cài đặt sao lưu thất bại", Description: err.Error(), Type: "error"})
					return
				}
				c.Toast("Đã lưu cài đặt sao lưu")
			})
		}()
	}

	restoreSteps := ui.NewMemoFunc(func() []restoreStepView {
		idx := restoreStepIndex(statusSig.Get().Progress.Stage)
		out := make([]restoreStepView, len(restoreStepTitles))
		for i, title := range restoreStepTitles {
			state := "pending"
			switch {
			case i < idx:
				state = "done"
			case i == idx:
				state = "running"
			}
			out[i] = restoreStepView{Index: i, Title: title, State: state}
		}
		return out
	}, slices.Equal)

	statusCard := func(title string, value func() string, detail func() string) {
		ui.Column().Style(cardStyle).Children(func() {
			ui.Text(title).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted))
			ui.Text(value).Style(monoTextStyle, s.FontWeight(s.Semibold), s.MaxLines(1))
			ui.Text(detail).Style(mutedTextStyle, s.MaxLines(2))
		})
	}

	ui.Show(func() bool { return statusSig.Get().Restoring }, func() {
		// Restore screen.
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(24), s.Gap(16)).Children(func() {
			ui.Text("Đang khôi phục dữ liệu").Style(pageTitleStyle)
			ui.Text("Vui lòng không tắt máy. Open POS sẽ tạm ngưng phục vụ trong lúc khôi phục.").Style(mutedTextStyle)
			Card(func() {
				ui.For(restoreSteps, func(v restoreStepView) int { return v.Index }, func(v restoreStepView) {
					ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Padding(6, 0)).Children(func() {
						switch v.State {
						case "done":
							ui.Icon(IconCheck).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.Success))
						case "running":
							ui.Icon(IconRefresh).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.Accent))
						default:
							ui.Icon(IconSquare).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.TextMuted))
						}
						ui.Text(v.Title).Style(s.FontSize(14))
					})
				})
				ui.Text(func() string { return statusSig.Get().Progress.Message }).Style(mutedTextStyle)
			})
		})
	}, func() {
		ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(24), s.Gap(16)).Children(func() {
				// Header band.
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12), s.Wrap(true)).Children(func() {
					ui.Column().Style(s.Gap(4)).Children(func() {
						ui.Text("SAO LƯU & KHÔI PHỤC").Style(pageTitleStyle)
						ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Padding(4, 10), s.Radius(999), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.SurfaceHover)).Children(func() {
							ui.Box().Style(s.Dynamic(func() s.Attr {
								_, tone := backupBadge(statusSig.Get(), nowSig.Get())
								return s.Of(s.Width(8), s.Height(8), s.Radius(4), s.Background(toneColor(tone)))
							}))
							ui.Text(func() string {
								text, _ := backupBadge(statusSig.Get(), nowSig.Get())
								return text
							}).Style(s.FontSize(12), s.FontWeight(s.Medium), s.NoWrap(true))
						})
					})
					ui.Row().Style(s.Gap(8)).Children(func() {
						ui.PrimaryButton("Sao lưu ngay").Style(wizardBtnShadow).Disabled(func() bool {
							st := statusSig.Get()
							return st.Job != "" || st.Restoring || st.ToolsError != ""
						}).OnClick(backupNow)
						ui.Button("Khôi phục từ file…").Disabled(func() bool { return statusSig.Get().Job != "" }).OnClick(func() {
							if dialogs.PickFile == nil {
								return
							}
							if p := dialogs.PickFile("Chọn bản sao lưu Open POS", []string{"opbak"}); p != "" {
								startRestore(p)
							}
						})
						ui.Button("Mở thư mục").OnClick(func() {
							if coord.Hooks().OpenPath != nil {
								_ = coord.Hooks().OpenPath(coord.Layout().BackupsDir)
							}
						})
					})
				})

				// Missing tools.
				ui.Show(func() bool { return statusSig.Get().ToolsError != "" }, func() {
					Card(func() {
						ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
							ui.Icon(IconAlert).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.Danger))
							ui.Text("Chưa thể sao lưu").Style(sectionHeadStyle)
						})
						ui.Text(func() string { return statusSig.Get().ToolsError }).Style(mutedTextStyle)
					})
				})

				// Three status cards.
				ui.Box().Style(s.Columns(s.Repeat(3, s.Fr(1))), s.Gap(12), s.Width(s.Fill)).Children(func() {
					statusCard("LẦN GẦN NHẤT", func() string {
						st := statusSig.Get()
						if !st.HasLastSuccess {
							return "—"
						}
						return st.LastSuccess.CreatedAt.Format("15:04 02/01")
					}, func() string {
						st := statusSig.Get()
						if !st.HasLastSuccess {
							return "Chưa có bản sao lưu"
						}
						return backupKindLabel(st.LastSuccess.Kind) + " · " + backup.HumanBytes(uint64(st.LastSuccess.SizeBytes)) + " · Đã kiểm tra"
					})
					statusCard("LẦN TIẾP THEO", func() string {
						return nextDueLabel(statusSig.Get(), snapSig.Get(), nowSig.Get())
					}, func() string {
						return fmt.Sprintf("Mỗi %d giờ khi dịch vụ đang chạy", cfgSig.Get().Backup.IntervalHours)
					})
					statusCard("ĐÍCH PHỤ", func() string { return secondaryLabel(statusSig.Get()) }, func() string {
						st := statusSig.Get()
						if st.SecondaryState == app.SecondaryMissing {
							return st.SecondaryDetail
						}
						return valueOr(st.SecondaryDir, "Chọn USB hoặc ổ khác bên dưới")
					})
				})

				// Last error.
				ui.Show(func() bool { return statusSig.Get().LastError != "" }, func() {
					ui.Text(func() string { return "Lỗi gần nhất: " + statusSig.Get().LastError }).Style(s.FontSize(12), s.TextColor(s.Palette.Danger))
				})

				// Progress panel.
				ui.Show(func() bool { return statusSig.Get().Job != "" }, func() {
					Card(func() {
						ui.Text(func() string { return valueOr(statusSig.Get().Progress.Message, "Đang sao lưu…") }).Style(labelStyle)
						ui.DynamicOn(func() float64 {
							p := statusSig.Get().Progress
							if p.Total <= 0 {
								return 0
							}
							return float64(p.Done) / float64(p.Total)
						}, func(v float64) {
							ui.ProgressBar(v).Label("Tiến trình sao lưu")
						})
						ui.Row().Style(s.Justify(s.End), s.Width(s.Fill)).Children(func() {
							ui.Button(func() string {
								if statusSig.Get().Job == backup.KindPreStop {
									return "Bỏ qua & Dừng ngay"
								}
								return "Hủy"
							}).OnClick(coord.CancelBackup)
						})
					})
				})

				// Backup list.
				Card(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
						ui.Text("Các bản sao lưu").Style(sectionHeadStyle)
						ui.Segmented(filterIdx, "Tất cả", "Thủ công", "Tự động", "An toàn").Label("Lọc bản sao lưu")
					})
					ui.Box().Style(s.Width(s.Fill), s.Height(280)).Children(func() {
						ui.List(filtered, func(it backup.Listed) string { return it.Name }, func(it backup.Listed, _ ui.ListRow) {
							ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center), s.Padding(4, 6)).Children(func() {
								ui.Text(it.CreatedAt.Format("15:04 02/01/2006")).Style(monoTextStyle)
								ui.Badge(backupKindLabel(it.Kind))
								ui.Text(valueOr(it.AppVersion, "—")).Style(mutedTextStyle, s.Width(90), s.MaxLines(1))
								ui.Text(backup.HumanBytes(uint64(it.SizeBytes))).Style(monoTextStyle, s.Width(80))
								ui.Row().Style(s.Gap(4), s.Grow(1)).Children(func() {
									if it.OnLocal {
										ui.Icon(IconDatabase).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted))
									}
									if it.OnSecondary {
										ui.Icon(IconFolder).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted))
									}
									if it.Broken {
										ui.Text("Hỏng").Style(s.FontSize(12), s.TextColor(s.Palette.Danger))
									}
								})
								path := it.Path
								item := it
								ui.Button("Khôi phục").Style(s.Padding(4, 8)).Disabled(it.Broken).OnClick(func() { startRestore(path) })
								ui.Button("Hiện trong thư mục").Style(s.Padding(4, 8)).OnClick(func() {
									if coord.Hooks().OpenPath != nil {
										_ = coord.Hooks().OpenPath(filepathDir(path))
									}
								})
								ui.Button("Xóa").Style(s.Padding(4, 8)).Disabled(func() bool {
									st := statusSig.Get()
									return st.HasLastSuccess && st.LastSuccess.Name == item.Name
								}).OnClick(func() { deleteItem(item) })
							})
						}).RowHeight(40).Label("Danh sách bản sao lưu").Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
							ui.Text("Chưa có bản sao lưu nào.").Style(mutedTextStyle, s.Padding(16))
						})
					})
				})

				// Settings.
				Card(func() {
					ui.Text("Cài đặt sao lưu").Style(sectionHeadStyle)
					SettingSwitchRow("Tự động sao lưu theo lịch", "Chạy khi PostgreSQL và Open POS đang hoạt động.", autoSig, false, "")
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
						ui.Text("Chu kỳ").Style(labelStyle)
						ui.SelectNamed(intervalSig, intervalOpts, func(h int) string { return fmt.Sprintf("Mỗi %d giờ", h) }).Label("Chu kỳ sao lưu").Style(s.Width(160))
					})
					SettingSwitchRow("Sao lưu trước khi Dừng tất cả", "Tạo một bản sao lưu cuối ngày trước khi dừng dịch vụ.", beforeStopSig, false, "")
					ui.Column().Style(s.Gap(4), s.Width(s.Fill)).Children(func() {
						ui.Text("Đích phụ (USB hoặc ổ khác)").Style(labelStyle)
						ui.Row().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
							ui.TextInput(secondarySig).Label("Đích phụ").Style(s.Grow(1))
							ui.Button("Chọn thư mục…").OnClick(func() {
								if dialogs.PickDir != nil {
									if p := dialogs.PickDir("Chọn thư mục sao lưu phụ"); p != "" {
										secondarySig.Set(p)
									}
								}
							})
							ui.Button("Bỏ").OnClick(func() { secondarySig.Set("") })
						})
						ui.Show(sameVolume.Get, func() {
							ui.Text("Nên chọn ổ khác hoặc USB để phòng hỏng ổ cứng.").Style(s.FontSize(12), s.TextColor(warningTextColor))
						})
					})
					ui.Collapsible("Giữ bản sao lưu", retentionOpen, func() {
						ui.Row().Style(s.Gap(12), s.Padding(8, 0)).Children(func() {
							ui.Column().Style(s.Width(200), s.Gap(4)).Children(func() {
								ui.Text("Giữ mọi bản trong (giờ)").Style(labelStyle)
								ui.TextInput(keepAllStr).Label("Giữ mọi bản trong (giờ)").Style(s.Width(s.Fill))
							})
							ui.Column().Style(s.Width(200), s.Gap(4)).Children(func() {
								ui.Text("Giữ 1 bản mỗi ngày trong (ngày)").Style(labelStyle)
								ui.TextInput(keepDailyStr).Label("Giữ 1 bản mỗi ngày trong (ngày)").Style(s.Width(s.Fill))
							})
						})
					})
					FieldError(settingsErr.Get)
					ui.Row().Style(s.Justify(s.End), s.Width(s.Fill)).Children(func() {
						ui.PrimaryButton("Lưu").Label("Lưu cài đặt sao lưu").Disabled(saving).OnClick(saveSettings)
					})
				})
			})
		})
	})
}

func filepathDir(p string) string {
	if i := strings.LastIndexAny(p, `\/`); i > 0 {
		return p[:i]
	}
	return p
}
```

If `ui.Button` does not accept a `func() string` label (check `go doc github.com/egoist/mygo/ui Button`), render two buttons inside `ui.Show(func() bool { return statusSig.Get().Job == backup.KindPreStop }, ...)` instead. If `ui.List` requires a `uint64` key (as in `logs.go`), key by `uint64(it.CreatedAt.UnixNano())` combined with a hash of `it.Name` via `hash/fnv`.

- [ ] **Step 7: Run tests and vet**

Run: `go test ./internal/ui/ -v` then `go tool mygo vet`
Expected: PASS (the view compiles; it is mounted in Task 13); vet exits 0.

- [ ] **Step 8: Commit**

```bash
git add apps/launcher/internal/ui/backup.go apps/launcher/internal/ui/backup_format.go apps/launcher/internal/ui/backup_test.go apps/launcher/internal/ui/icons.go apps/launcher/internal/ui/wizard.go
git commit -m "feat(launcher/ui): backup tab, restore screen and formatting helpers"
```

---

### Task 13: UI integration — sidebar tab, footer, Overview stop, Settings link

**Files:**
- Modify: `apps/launcher/internal/ui/shell.go`
- Modify: `apps/launcher/internal/ui/overview.go` (signature + "Dừng tất cả" + restore lock + pre-stop banner)
- Modify: `apps/launcher/internal/ui/settings.go` (signature + L2 link)
- Modify: `apps/launcher/internal/ui/shell_test.go` (tab count test name/expectations)

**Interfaces:**
- Consumes: `BackupView`, `app.BackupStatus`, `coord.StopAllServices`, `coord.CancelBackup`
- Produces: `OverviewView(coord, snapSig, cfgSig, layoutSig, statusSig *ui.Signal[app.BackupStatus], onViewLogs func())`; `SettingsView(coord, cfgSig, layoutSig, dialogs, openBackup func())`

- [ ] **Step 1: Write failing shell tests** — append to `shell_test.go`:

```go
func TestControlPanelShell_HasBackupTabAndFooter(t *testing.T) {
	coord := newConfiguredCoordinator(t)
	tt := ui.NewTester(func() { AppView(coord, DialogHooks{}) }, 960, 640)
	if !tt.HasText("SAO LƯU") {
		t.Fatalf("footer row missing; texts=%q", tt.Texts())
	}
	if err := tt.Click("Sao lưu"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("SAO LƯU & KHÔI PHỤC") {
		t.Fatalf("backup tab not shown; texts=%q", tt.Texts())
	}
	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 || len(tt.OwnedWrites()) != 0 {
		t.Fatal("reactivity violations")
	}
}

func TestBackupTab_RendersStatusAndSettings(t *testing.T) {
	coord := newConfiguredCoordinator(t)
	tt := ui.NewTester(func() { AppView(coord, DialogHooks{}) }, 960, 640)
	if err := tt.Click("Sao lưu"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"SAO LƯU & KHÔI PHỤC", "LẦN GẦN NHẤT", "LẦN TIẾP THEO", "ĐÍCH PHỤ", "Cài đặt sao lưu", "Các bản sao lưu"} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q; texts=%q", want, tt.Texts())
		}
	}
	// The stub workspace has no pg_dump.exe, so the missing-tools card is shown.
	if !tt.HasText("Chưa thể sao lưu") {
		t.Fatalf("expected missing-tools card; texts=%q", tt.Texts())
	}
	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 || len(tt.OwnedWrites()) != 0 {
		t.Fatalf("reactivity violations: untracked=%v static=%v owned=%v", tt.Untracked(), tt.StaticEffects(), tt.OwnedWrites())
	}
}

func TestBackupTab_SavesSettings(t *testing.T) {
	coord := newConfiguredCoordinator(t)
	tt := ui.NewTester(func() { AppView(coord, DialogHooks{}) }, 960, 640)
	_ = tt.Click("Sao lưu")
	tt.Frame()
	// Toggle the switch the same way existing settings tests toggle switches
	// (check shell_test.go); clicking by its accessible label is the default.
	if err := tt.Click("Sao lưu trước khi Dừng tất cả"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Lưu cài đặt sao lưu"); err != nil {
		t.Fatal(err)
	}
	waitToast(t, tt, "Đã lưu cài đặt sao lưu")
	if coord.Config().Backup.BackupBeforeStop {
		t.Fatal("backup_before_stop should be false after toggle + save")
	}
}

func TestSettings_L2PreviewReplacedByLink(t *testing.T) {
	coord := newConfiguredCoordinator(t)
	tt := ui.NewTester(func() { AppView(coord, DialogHooks{}) }, 960, 640)
	_ = tt.Click("Cài đặt")
	tt.Frame()
	if tt.HasText("Chặng L2") {
		t.Fatal("L2 preview badge must be gone")
	}
	if err := tt.Click("Mở tab Sao lưu"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("SAO LƯU & KHÔI PHỤC") {
		t.Fatal("link must open the backup tab")
	}
}
```

- [ ] **Step 2: Run to verify failure**

Run: `go test ./internal/ui/ -run 'HasBackupTab|BackupTab|L2PreviewReplaced' -v`
Expected: FAIL — no "Sao lưu" nav item.

- [ ] **Step 3: Modify `shell.go`**

1. Insert into `shellNavItems` before settings: `{id: "backup", icon: IconArchive, label: "Sao lưu"},`.
2. Add after `snapSig`: `statusSig := ui.NewSignal(coord.BackupStatus())` and inside the `coord.Subscribe` post callback add `statusSig.Set(coord.BackupStatus())`.
3. Add after `activeNav` declaration:

```go
	ui.Watch(func() bool { return statusSig.Get().Restoring }, func(_, restoring bool) {
		if restoring {
			activeNav.Set("backup")
		}
	})
```

4. In the nav item `OnClick`, guard: `if statusSig.Peek().Restoring { return }` before `activeNav.Set(it.id)`.
5. In the telemetry footer, after the `LAN IP` row, add:

```go
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(6)).Children(func() {
							ui.Text("SAO LƯU").Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted))
							ui.Text(func() string {
								st := statusSig.Get()
								switch {
								case st.Restoring:
									return "Đang khôi phục"
								case st.Job != "":
									return "Đang chạy"
								case st.ConsecutiveFailures > 0 && st.LastError != "":
									return "Lỗi"
								case !st.HasLastSuccess:
									return "—"
								}
								return shortAgo(time.Now(), st.LastSuccess.CreatedAt)
							}).Style(monoTextStyle, s.FontSize(11), s.FontWeight(s.Semibold), s.Dynamic(func() s.Attr {
								_, tone := backupBadge(statusSig.Get(), time.Now())
								if tone == toneSuccess || tone == toneInfo {
									return s.TextColor(s.Palette.Text)
								}
								return s.TextColor(toneColor(tone))
							}))
						})
```

(add `"time"` import).

6. Main content pane: pass `statusSig` to Overview, add the backup tab, and pass the settings link:

```go
					ui.Show(func() bool { return activeNav.Get() == "overview" }, func() {
						OverviewView(coord, snapSig, cfgSig, layoutSig, statusSig, func() { activeNav.Set("logs") })
					})
					// logs, lan unchanged
					ui.Show(func() bool { return activeNav.Get() == "backup" }, func() {
						ui.DynamicOn(func() string { return layoutSig.Get().Root }, func(string) {
							BackupView(coord, statusSig, snapSig, cfgSig, dialogs)
						})
					})
					ui.Show(func() bool { return activeNav.Get() == "settings" }, func() {
						ui.DynamicOn(func() string { return layoutSig.Get().Root }, func(string) {
							SettingsView(coord, cfgSig, layoutSig, dialogs, func() { activeNav.Set("backup") })
						})
					})
```

- [ ] **Step 4: Modify `overview.go`**

1. Change signature to `func OverviewView(coord *app.Coordinator, snap *ui.Signal[supervisor.SystemSnapshot], cfgSig *ui.Signal[config.Config], layoutSig *ui.Signal[workspace.Layout], statusSig *ui.Signal[app.BackupStatus], onViewLogs func())` (keep the existing parameter names used in the body; only insert `statusSig` before the callback).
2. Make every header/service-card action button also disabled while restoring: for `busy`-driven buttons replace `.Disabled(busy)` with `.Disabled(func() bool { return busy.Get() || statusSig.Get().Restoring })`, and add `|| statusSig.Get().Restoring` inside the existing "Dừng tất cả" disabled func.
3. Replace the "Dừng tất cả" click body with:

```go
					runAction(func(ctx context.Context) error {
						warn, err := coord.StopAllServices(ctx)
						if warn != nil {
							c.Post(func() {
								c.AddToast(ui.Toast{Title: "Sao lưu trước khi dừng thất bại", Description: warn.Error(), Type: "error"})
							})
						}
						return err
					}, "Đã dừng dịch vụ")
```

(`c` is the view's `ui.Current()`; if the view names it differently, use that name.)

4. Directly under the header band (before the scroll view), add the pre-stop banner:

```go
		ui.Show(func() bool { return statusSig.Get().Job == backup.KindPreStop }, func() {
			ui.Row().Style(s.Width(s.Fill), s.Padding(10, 24), s.Gap(12), s.Align(s.Center), s.Background(s.Palette.SurfaceHover)).Children(func() {
				ui.Text(func() string {
					return valueOr(statusSig.Get().Progress.Message, "Đang sao lưu trước khi dừng…")
				}).Style(labelStyle, s.Grow(1))
				ui.Button("Bỏ qua & Dừng ngay").OnClick(coord.CancelBackup)
			})
		})
```

(add the `backup` import).

- [ ] **Step 5: Modify `settings.go`**

1. Signature: `func SettingsView(coord *app.Coordinator, cfgSig *ui.Signal[config.Config], layoutSig *ui.Signal[workspace.Layout], dialogs DialogHooks, openBackup func())`.
2. Delete `l2AutoBackup := ui.NewSignal(cur.Backup.AutoEnabled)` and update the comment to "L3 preview switches".
3. Replace the advanced card body with:

```go
			Card(func() {
				ui.Text("Vận hành nâng cao").Style(sectionHeadStyle)
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12), s.Padding(6, 0)).Children(func() {
					ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
						ui.Text("Sao lưu tự động (DB + Media)").Style(s.FontSize(14), s.FontWeight(s.Medium))
						ui.Text("Lịch tự động, đích phụ và khôi phục nằm ở tab Sao lưu.").Style(mutedTextStyle)
					})
					ui.Button("Mở tab Sao lưu").OnClick(func() {
						if openBackup != nil {
							openBackup()
						}
					})
				})
				ui.Text("Các tùy chọn dưới đây sẽ được kích hoạt ở Chặng L3.").Style(mutedTextStyle)
				SettingSwitchRow("Tự động kiểm tra & cập nhật Open POS", "Tải bản mới từ GitHub Releases kèm sao lưu và tự hoàn tác khi lỗi.", l3AutoUpdate, true, "Chặng L3")
				SettingSwitchRow("Chạy ở chế độ Windows Service", "Tự chạy PostgreSQL và Open POS trước cả khi đăng nhập Windows.", l3WinService, true, "Chặng L3")
			})
```

4. Fix any other `SettingsView(...)`/`OverviewView(...)` call sites found by `Select-String -Path internal\ui\*.go -Pattern 'SettingsView\(|OverviewView\('` (tests included).

- [ ] **Step 6: Run all UI tests and vet**

Run: `go test -race ./internal/ui/ -v` then `go tool mygo vet`
Expected: PASS, including the `BackupTab_*` tests; vet exits 0. Rename `TestControlPanelShell_NavigatesAllFourTabsCleanly` to `...AllTabsCleanly` and add a click on "Sao lưu" asserting `SAO LƯU & KHÔI PHỤC`.

- [ ] **Step 7: Commit**

```bash
git add apps/launcher/internal/ui
git commit -m "feat(launcher/ui): wire backup tab into shell, overview stop flow and settings"
```

---

### Task 14: Tray, quit flow and native confirm dialog

**Files:**
- Modify: `apps/launcher/tray.go`
- Modify: `apps/launcher/main.go`
- Modify: `apps/launcher/main_test.go`

**Interfaces:**
- Consumes: `coord.BackupNow`, `coord.StopAllServices`, `coord.PreStopBackup`, `coord.BackupStatus`, `DialogHooks.ConfirmAction`
- Produces: `trayTooltip(snap supervisor.SystemSnapshot, st app.BackupStatus) string`; `(*trayController) Sync(snap supervisor.SystemSnapshot, st app.BackupStatus)`

- [ ] **Step 1: Write failing test** — append to `apps/launcher/main_test.go` (add imports `app`, `supervisor` if missing):

```go
func TestTrayTooltip(t *testing.T) {
	running := supervisor.SystemSnapshot{Server: supervisor.ServiceStatus{State: supervisor.StateRunning, Healthy: true, Port: 8080}}
	cases := []struct {
		name string
		snap supervisor.SystemSnapshot
		st   app.BackupStatus
		want string
	}{
		{"running", running, app.BackupStatus{}, "Open POS Launcher — Đang chạy (Cổng 8080)"},
		{"restoring wins", running, app.BackupStatus{Restoring: true}, "Open POS Launcher — Đang khôi phục..."},
		{"backup failing", running, app.BackupStatus{ConsecutiveFailures: 3}, "Open POS Launcher — Sao lưu lỗi"},
		{"stopped", supervisor.SystemSnapshot{}, app.BackupStatus{}, "Open POS Launcher — Đã dừng"},
	}
	for _, tc := range cases {
		if got := trayTooltip(tc.snap, tc.st); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}
```

- [ ] **Step 2: Run to verify failure**

Run: `go test . -run TestTrayTooltip -v`
Expected: FAIL — `undefined: trayTooltip`.

- [ ] **Step 3: Modify `tray.go`**

1. Add fields `backupItem *mygo.MenuItem` and `pendingBackup app.BackupStatus` to `trayController`.
2. Menu: after the `open-pos` item insert:

```go
		{ID: "backup-now", Label: "Sao lưu ngay", Disabled: true, Click: func(*mygo.MenuItem, *mygo.Window) {
			go func() {
				if _, err := coord.BackupNow(context.Background()); err != nil && !errors.Is(err, context.Canceled) {
					slog.Warn("tray backup failed", "error", err)
				}
			}()
		}},
```

3. Replace the `stop-all` click body with `go func() { _, _ = coord.StopAllServices(context.Background()) }()`.
4. After `tc.stopItem = ...` add `tc.backupItem = menu.ItemByID("backup-now")`; change the initial call to `tc.Sync(coord.Snapshot(), coord.BackupStatus())`.
5. `Sync(snap supervisor.SystemSnapshot, st app.BackupStatus)` stores both (`tc.pending, tc.pendingBackup = snap, st`); `syncLoop` passes both to `applySync(snap, st)`.
6. Add the pure tooltip function and use it in `applySync`:

```go
func trayTooltip(snap supervisor.SystemSnapshot, st app.BackupStatus) string {
	switch {
	case st.Restoring:
		return "Open POS Launcher — Đang khôi phục..."
	case st.ConsecutiveFailures >= backup.FailureNotifyThreshold:
		return "Open POS Launcher — Sao lưu lỗi"
	case snap.Server.State == supervisor.StateRunning && snap.Server.Healthy:
		return fmt.Sprintf("Open POS Launcher — Đang chạy (Cổng %d)", snap.Server.Port)
	case snap.Server.State == supervisor.StateError || snap.Postgres.State == supervisor.StateError:
		return "Open POS Launcher — Gặp lỗi"
	case snap.Server.State == supervisor.StateStarting || snap.Postgres.State == supervisor.StateStarting:
		return "Open POS Launcher — Đang khởi động..."
	}
	return "Open POS Launcher — Đã dừng"
}

func (tc *trayController) applySync(snap supervisor.SystemSnapshot, st app.BackupStatus) {
	if tc == nil || tc.tray == nil || tc.stopped.Load() {
		return
	}
	running := snap.Server.State == supervisor.StateRunning && snap.Server.Healthy
	anyRunning := snap.Server.State == supervisor.StateRunning || snap.Postgres.State == supervisor.StateRunning
	pgHealthy := snap.Postgres.State == supervisor.StateRunning && snap.Postgres.Healthy
	tc.tray.SetToolTip(trayTooltip(snap, st))
	if tc.openPOS != nil {
		tc.openPOS.SetEnabled(running)
	}
	if tc.startItem != nil {
		tc.startItem.SetEnabled(!running && !st.Restoring)
	}
	if tc.stopItem != nil {
		tc.stopItem.SetEnabled(anyRunning && !st.Restoring)
	}
	if tc.backupItem != nil {
		tc.backupItem.SetEnabled(pgHealthy && st.Job == "" && !st.Restoring)
	}
}
```

Add imports `"errors"` and `"github.com/Mirai3103/open-pos/apps/launcher/internal/backup"`.

- [ ] **Step 4: Modify `main.go`**

1. In the `coord.Subscribe` callback: `tc.Sync(coord.Snapshot(), coord.BackupStatus())`.
2. Add `ConfirmAction` to `dialogs`:

```go
			ConfirmAction: func(title, message, detail, action string) bool {
				res, err := mygo.Dialog.Message(mygo.MessageOptions{
					Parent: mainWin, Type: mygo.MessageWarning, Title: title, Message: message, Detail: detail,
					Buttons: []string{"Hủy", action}, CancelButton: 0, DestructiveButtons: []int{1},
				})
				return err == nil && res.Button == 1
			},
```

3. In `requestQuit`, inside the goroutine after the user confirms ("Dừng & Thoát") and before `explicitQuit.Store(true)`:

```go
				ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
				if err := coord.PreStopBackup(ctx); err != nil {
					slog.Warn("pre-stop backup before quit failed", "error", err)
				}
				cancel()
```

The progress (with "Bỏ qua & Dừng ngay") is visible in the Overview banner and the "Sao lưu" tab if the window is open. `OnBeforeQuit` with `SessionEnding` is unchanged, so logoff/shutdown never backs up.

- [ ] **Step 5: Run tests and build**

Run: `go test -race ./... ; go tool mygo vet ; go build -o build/open-pos-launcher.exe . ; go build -tags e2e -o build/open-pos-launcher-e2e.exe .` (PowerShell: run each and check `$LASTEXITCODE`)
Expected: all PASS / exit 0.

- [ ] **Step 6: Commit**

```bash
git add apps/launcher/tray.go apps/launcher/main.go apps/launcher/main_test.go
git commit -m "feat(launcher): tray backup action, pre-stop backup on quit, destructive confirm dialog"
```

---

### Task 15: Integration test against real PostgreSQL 18 (Windows)

**Files:**
- Create: `apps/launcher/internal/backup/integration_test.go`

**Interfaces:**
- Consumes: `ExecPGTools`, `NewEngine`, `Create`, `Restore`, `RecoverInterrupted`, `newJournal`, `WriteJournal`

- [ ] **Step 1: Write the test**

```go
//go:build integration && windows

package backup

import (
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

type integrationServices struct{ startErrs []error }

func (s *integrationServices) EnsurePostgres(context.Context) error { return nil }
func (s *integrationServices) StopServer(context.Context) error     { return nil }
func (s *integrationServices) StartServer(context.Context) error {
	if len(s.startErrs) == 0 {
		return nil
	}
	err := s.startErrs[0]
	s.startErrs = s.startErrs[1:]
	return err
}

func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

func run(ctx context.Context, name string, args, env []string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	if len(env) > 0 {
		cmd.Env = env
	}
	return cmd.CombinedOutput()
}

func TestIntegration_BackupRestoreRollbackRecovery(t *testing.T) {
	bin := os.Getenv("OPENPOS_PG_BIN")
	if bin == "" {
		t.Skip("set OPENPOS_PG_BIN to a PostgreSQL 18 bin directory (e.g. C:\\OpenPOS\\runtime\\postgres\\bin)")
	}
	ctx := context.Background()
	l := workspace.NewLayout(t.TempDir())
	if err := l.EnsureDirs(); err != nil {
		t.Fatal(err)
	}
	const pw = "IntegrationPassw0rd"
	pwFile := filepath.Join(l.TmpDir, "pw")
	_ = os.MkdirAll(l.TmpDir, 0o755)
	_ = os.WriteFile(pwFile, []byte(pw), 0o600)
	if out, err := run(ctx, filepath.Join(bin, "initdb.exe"), []string{"-D", l.PGDataDir, "-U", "cafe_pos", "--pwfile=" + pwFile,
		"--encoding=UTF8", "--locale-provider=builtin", "--builtin-locale=C.UTF-8", "--auth=scram-sha-256"}, nil); err != nil {
		t.Fatalf("initdb: %v %s", err, out)
	}
	port := freePort(t)
	pgctl := filepath.Join(bin, "pg_ctl.exe")
	if out, err := run(ctx, pgctl, []string{"-D", l.PGDataDir, "-l", filepath.Join(l.LogsDir, "pg.log"),
		"-o", "-p " + strconv.Itoa(port) + " -h 127.0.0.1", "-w", "start"}, nil); err != nil {
		t.Fatalf("pg_ctl start: %v %s", err, out)
	}
	t.Cleanup(func() { _, _ = run(context.Background(), pgctl, []string{"-D", l.PGDataDir, "-m", "fast", "-w", "stop"}, nil) })

	tools := &ExecPGTools{BinDir: bin, User: "cafe_pos", Password: pw, Port: port, Run: run}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	count := func() string {
		t.Helper()
		v, err := tools.QueryScalar(ctx, "cafe_pos", "SELECT count(*) FROM sales")
		must(err)
		return v
	}
	must(tools.Exec(ctx, "postgres", `CREATE DATABASE "cafe_pos"`))
	must(tools.Exec(ctx, "cafe_pos", "CREATE TABLE schema_migrations(version varchar(255) PRIMARY KEY); "+
		"INSERT INTO schema_migrations VALUES ('000028_use_uuidv7_defaults.sql'); "+
		"CREATE TABLE sales(id int PRIMARY KEY); INSERT INTO sales VALUES (1),(2);"))
	_ = os.MkdirAll(filepath.Join(l.MediaDir, "items"), 0o755)
	_ = os.WriteFile(filepath.Join(l.MediaDir, "items", "a.webp"), []byte("IMG-A"), 0o644)

	e := NewEngine(Deps{Layout: l, Database: "cafe_pos", DBUser: "cafe_pos", Tools: tools})
	probe := func(context.Context) (string, error) { return "000028_use_uuidv7_defaults.sql", nil }

	// 1. Round trip.
	b1, err := e.Create(ctx, CreateOptions{Kind: KindManual})
	must(err)
	must(tools.Exec(ctx, "cafe_pos", "INSERT INTO sales VALUES (3)"))
	_ = os.WriteFile(filepath.Join(l.MediaDir, "items", "a.webp"), []byte("IMG-CHANGED"), 0o644)
	_, err = e.Restore(ctx, b1.Entry.Path, RestoreOptions{Probe: probe, Services: &integrationServices{}})
	must(err)
	if count() != "2" {
		t.Fatalf("after restore count = %s, want 2", count())
	}
	if got, _ := os.ReadFile(filepath.Join(l.MediaDir, "items", "a.webp")); string(got) != "IMG-A" {
		t.Fatalf("media = %q", got)
	}

	// 2. Unhealthy after swap -> rollback keeps newer data.
	must(tools.Exec(ctx, "cafe_pos", "INSERT INTO sales VALUES (4)"))
	_, err = e.Restore(ctx, b1.Entry.Path, RestoreOptions{Probe: probe, Services: &integrationServices{startErrs: []error{errors.New("health timeout")}}})
	if !errors.Is(err, ErrRestoreRolledBack) {
		t.Fatalf("want ErrRestoreRolledBack, got %v", err)
	}
	if count() != "3" {
		t.Fatalf("after rollback count = %s, want 3", count())
	}

	// 3. Crash after the first rename -> recovery returns to prev.
	j := e.newJournal(b1.Entry.Path)
	must(tools.Exec(ctx, "postgres", "CREATE DATABASE "+QuoteIdent(j.TempDB)))
	must(tools.Exec(ctx, "postgres", "ALTER DATABASE "+QuoteIdent(j.Database)+" RENAME TO "+QuoteIdent(j.PrevDB)))
	j.Stage = JournalMediaStaged
	must(WriteJournal(JournalPath(l), j))
	out, err := e.RecoverInterrupted(ctx, &integrationServices{})
	if err != nil || out != RecoveryRolledBack {
		t.Fatalf("recover out=%v err=%v", out, err)
	}
	if count() != "3" {
		t.Fatalf("after recovery count = %s, want 3", count())
	}
	if ok, _ := e.dbExists(ctx, j.TempDB); ok {
		t.Fatal("temp db must be dropped")
	}
}
```

- [ ] **Step 2: Run it**

Run (PowerShell, from `apps/launcher`): `$env:OPENPOS_PG_BIN='C:\OpenPOS\runtime\postgres\bin'; go test -tags integration ./internal/backup/ -run Integration -v`
Expected: PASS (or SKIP when the variable is unset). Without PG 18 locally, extract the pinned EDB ZIP from `internal/provision/manifest.go` into a temp folder and point the variable at its `bin`.

- [ ] **Step 3: Commit**

```bash
git add apps/launcher/internal/backup/integration_test.go
git commit -m "test(launcher/backup): PostgreSQL 18 integration test for restore, rollback and recovery"
```

---

### Task 16: Verification, screenshots, docs

**Files:**
- Modify: `ROADMAP.md`
- Modify: `docs/superpowers/specs/2026-12-16-launcher-l2-backup-restore-design.md` (Status line)

- [ ] **Step 1: Full automated verification** (from `apps/launcher`, then `apps/server`)

```powershell
go test -race ./... ; if ($LASTEXITCODE) { exit 1 }
go tool mygo vet ; if ($LASTEXITCODE) { exit 1 }
$env:CGO_ENABLED='0'; go build -o build/open-pos-launcher.exe . ; go build -tags e2e -o build/open-pos-launcher-e2e.exe .
cd ..\server ; go test ./... ; go build ./...
```

Expected: everything exits 0.

- [ ] **Step 2: Visual check with the e2e build**

Launch `build/open-pos-launcher-e2e.exe` against a configured workspace and drive it with `go tool mygo-automation` (see `.agents/skills/mygo-skills/SKILL.md` for the exact commands the pinned MyGo version exposes). Capture the "Sao lưu" tab in Light and Dark themes, the progress panel during "Sao lưu ngay", and the restore step screen. Check: no emoji, every status has icon + label, one primary CTA, no horizontal scroll at 800×540.

- [ ] **Step 3: Manual Windows smoke test** (record results in the PR description)

1. Fresh workspace → "Sao lưu ngay" → file appears in `C:\OpenPOS\backups`, status "Đã sao lưu · vừa xong".
2. Create an order in Open POS → restore the backup → order gone, images intact, staff re-login works.
3. Configure a USB secondary → backup → file on USB; unplug USB → backup → local succeeds, `ĐÍCH PHỤ` shows "Không tìm thấy ổ".
4. "Dừng tất cả" → pre-stop progress banner → "Bỏ qua & Dừng ngay" stops immediately.
5. In a VM: power off during "Khôi phục dữ liệu"/"Hoán đổi" → boot → Launcher notifies "Khôi phục bị gián đoạn, đã quay về dữ liệu trước đó." and data equals pre-restore.
6. Restore a backup produced on another machine (different DB password) → succeeds.
7. Leave services running > 2 h → automatic backup appears; check retention after editing system clock forward (VM only).

- [ ] **Step 4: Update docs**

In the spec header change `**Status:** Draft (pending user review)` to `**Status:** Approved (implemented)`.
In `ROADMAP.md`, after the BA-5 delivered line, add:

```markdown
Open POS Launcher L2, backup and restore (`.opbak` manual/scheduled/pre-stop backups, tiered retention, secondary destination, journaled in-place restore with rollback; server `--schema-version`, ADR-078): [spec](docs/superpowers/specs/2026-12-16-launcher-l2-backup-restore-design.md).
```

- [ ] **Step 5: Commit**

```bash
git add ROADMAP.md docs/superpowers/specs/2026-12-16-launcher-l2-backup-restore-design.md
git commit -m "docs: mark Launcher L2 backup and restore delivered"
```
