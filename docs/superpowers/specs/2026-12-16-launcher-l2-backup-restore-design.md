# Open POS Windows Launcher — Phase L2 (Backup & Restore) Design

**Date:** 2026-12-16
**Status:** Draft (pending user review)
**Scope:** Functional Phase L2 of `apps/launcher` — 1-click manual backup, scheduled automatic backup, pre-stop backup, tiered retention, secondary (USB / other drive) destination, and safe in-place restore with automatic rollback and crash recovery.
**Predecessors:**
- [`2026-12-15-launcher-l1-core-design.md`](2026-12-15-launcher-l1-core-design.md) (Workspace `<DataDir>`, `ProcessSupervisor`, Coordinator, Native UI, reserved `backup` config block)
- [`2026-12-14-phase-11-lan-packaging-and-cicd-design.md`](2026-12-14-phase-11-lan-packaging-and-cicd-design.md) (`open-pos.exe` single binary, `--version`, `/health`)
**Domain authority:** [`CONTEXT.md`](../../../CONTEXT.md)
**Related backlog:** [Phase 12 — Back up, restore, update, verify readiness](../../backlog/phase-12-backup-restore-update-readiness.md)

---

## 1. Goal & Boundary with Phase 12

A cafe operator must be able to protect and recover the Open POS database and catalog images without a terminal, without knowing PostgreSQL, and without risking the live data when a restore goes wrong.

L2 delivers the **mechanism** inside the Launcher. Phase 12 owns the **operational guarantees** and builds on top of this mechanism.

| Concern | L2 (this spec) | Phase 12 (later) |
| --- | --- | --- |
| Manual 1-click backup & restore | Yes | — |
| Scheduled automatic backup while services run | Yes (interval 1–24 h) | Tightens to 15-minute RPO via WAL archiving / physical backup |
| Physically separate destination | Secondary folder (USB / other drive), best-effort | Required and monitored |
| Retention | Tiered: all within 48 h + one per day for 14 days | 7 local / 35 daily / 12 month-end targets |
| Secrets excluded from backups | Yes (`.env`, DB password, `launcher.json` never archived) | Recovery Custody Pack for keys |
| Encrypted off-site backup | No | Yes |
| Restore drill with dated evidence | No (restore works; drill is procedure) | Yes |
| Orphan media cleanup job | No | Yes |
| Version/schema compatibility | Restore refuses backups from a newer schema | Startup refuses writes on incompatible schema (own ADR) |

### Explicit Non-Goals for L2
- No WAL archiving, `pg_basebackup`, or point-in-time recovery.
- No encryption, cloud, or network-share upload logic beyond copying to a user-chosen folder path.
- No backup while the Launcher is closed (Windows Service Mode arrives in L3).
- No updater integration (L3 calls `backup.Engine.Create` as its pre-update backup).
- No changes to `apps/web`, `apps/guest`, or `apps/desktop`. The only `apps/server` change is the read-only `--schema-version` flag (§2.3).

---

## 2. Architecture & Package Layout

### 2.1 New package `internal/backup`
Pure Go, zero `mygo/ui` imports, `CGO_ENABLED=0`, explicit `context.Context`, `log/slog`, wrapped sentinel errors — the same rules as every L1 `internal/*` package.

```text
apps/launcher/internal/backup/
├── archive.go      # .opbak writer/reader (zip, Store method), manifest, streaming SHA256, Zip Slip guard
├── manifest.go     # Manifest type, format_version, schema_version comparison
├── pgtools.go      # PGTools interface + exec implementation (pg_dump / pg_restore / psql)
├── engine.go       # Engine: Create, Verify, Inspect, Restore; progress events
├── journal.go      # Restore journal (atomic JSON) + RecoverInterrupted
├── catalog.go      # Scan local + secondary dirs into []Entry
├── retention.go    # Prune(entries, now, policy) []Entry — pure function
├── schedule.go     # Scheduler with injected Clock; NextDue pure function
└── *_test.go
```

Key types:

```go
type Kind string

const (
    KindManual  Kind = "manual"
    KindAuto    Kind = "auto"
    KindPreStop Kind = "prestop"
    KindSafety  Kind = "safety"
)

type Entry struct {
    Path          string
    Location      Location // LocationLocal | LocationSecondary
    Kind          Kind
    CreatedAt     time.Time
    SizeBytes     int64
    AppVersion    string
    SchemaVersion string
}

type PGTools interface {
    Dump(ctx context.Context, db, outFile string) error
    ListArchive(ctx context.Context, dumpFile string) error
    RestoreInto(ctx context.Context, db, dumpFile string) error
    Exec(ctx context.Context, db, sql string) error          // via psql -v ON_ERROR_STOP=1
    QueryScalar(ctx context.Context, db, sql string) (string, error)
}

type Progress struct {
    Stage   Stage   // StageDump, StageMedia, StageVerify, StageSecondary, StageSafety, StageRestoreDB, StageSwap, StageHealth...
    Done    int64
    Total   int64
    Message string  // Vietnamese status text for the UI
}
```

`PGTools` runs binaries from `<DataDir>/runtime/postgres/bin` with `CREATE_NO_WINDOW`, `-h 127.0.0.1 -p <pgPort> -U <user>`, and passes the password **only** through the `PGPASSWORD` environment variable (read via `config.ReadDBPassword`). Passwords never appear in command lines, `slog` output, or error strings (all errors pass through `config.RedactSecrets`).

### 2.2 Changes to existing launcher packages
- **`internal/config`**: `CurrentSchemaVersion = 2`; `BackupConfig` expanded (§5.4); `Load` migrates v1 → v2.
- **`internal/app` (Coordinator)**:
  - New methods: `BackupNow(ctx)`, `CancelBackup()`, `ListBackups()`, `InspectBackup(path)`, `Restore(ctx, path, opts)`, `SaveBackupSettings(cfg)`, `BackupStatus()` (snapshot subscribed by UI).
  - A dedicated `backupMu` serializes backups (one at a time) without blocking Start/Stop; backups run while services are up.
  - `Restore` holds the existing exclusive `ops` lock, waits for any in-flight backup, and pauses the scheduler.
  - `StopAll` initiated from UI/tray (and "Thoát hẳn Launcher" while running) is preceded by the pre-stop backup (§5.3).
  - On workspace open, before auto-start: `backup.RecoverInterrupted` (§6.3) and stale `.partial` cleanup (§4.4).
- **`internal/ui`**: new `backup.go` view and sidebar tab **"Sao lưu"** between "Mạng LAN & QR" and "Cài đặt"; sidebar telemetry footer and tray menu additions (§7).
- **`internal/provision`**: L1 startup runtime detection is **unchanged**. Missing `pg_dump.exe` / `pg_restore.exe` / `psql.exe` only disables backup features with a clear error in the "Sao lưu" tab; it never sends the Launcher back to the Wizard. (The pinned EDB archive ships all three.)

### 2.3 `apps/server` change: `--schema-version`
The flag is a small, read-only, machine-readable contract between two apps, implemented the same way as the existing `--version`:

- **Single source of truth**: `internal/platform/database` adds `LatestEmbeddedMigration() (string, error)`, computed from the **same** `//go:embed migrations/*.sql` FS and the same sorted `fs.ReadDir` listing that `runMigrations` uses, so the reported value can never drift from what the migrator applies. It returns the filename exactly as stored in `schema_migrations.version` (e.g. `000028_use_uuidv7_defaults.sql`), making backup manifests directly comparable to live databases. An empty listing returns a wrapped error.
- **No side effects**: `cmd/api/main.go` registers `flag.Bool("schema-version", …)` next to `-version` using the stdlib `flag` package, and handles it right after `flag.Parse()` — before logger setup, `.env` loading, database connection, or migrations. It prints the value plus a newline to **stdout** and exits `0`; on error it prints to **stderr** and exits `1`. Both `-schema-version` and `--schema-version` work (stdlib `flag` behavior).
- **Stable output**: exactly one line, no prose, no JSON, so the Launcher can parse it with `strings.TrimSpace`. The format is documented in the flag usage string and in the ADR below.
- **`/health` is unchanged**: schema identity is not exposed on the unauthenticated endpoint (no operational need in L2; avoids widening the public surface).
- **Tests**: a unit test in `database` asserts `LatestEmbeddedMigration()` equals the last entry of `fs.ReadDir(migrationFS, "migrations")` and matches the `^\d{6}_.+\.sql$` pattern; a test in `cmd/api` runs the flag handler and asserts stdout/exit code without any environment variables set.
- **ADR**: append an entry to `spec/decisions.md` recording the `--schema-version` CLI contract (consumer: Launcher restore compatibility; future consumers: Phase 12 startup compatibility check, L3 updater), its output format, and the comparison rule (6-digit numeric prefix).
- **Launcher side**: the call runs `open-pos.exe --schema-version` with `CREATE_NO_WINDOW` and a 5-second timeout, validates the output against the same pattern, and caches the result per binary path + modification time.

Schema versions are compared by their 6-digit numeric prefix. Phase 12's startup compatibility check reuses this function.

**Older binaries without the flag** (exit code ≠ 0 or non-matching output): the Launcher falls back to `SELECT max(version) FROM schema_migrations` on the live database as the installed schema, and the restore confirmation shows an extra warning *"Không xác định chính xác phiên bản Open POS; nên cập nhật Open POS trước khi khôi phục."* If the live database is also unreadable, restore is refused.

---

## 3. The `.opbak` Archive Format

### 3.1 File naming
`openpos-<YYYYMMDD>-<HHMMSS>-<kind>.opbak` using host local time, e.g. `openpos-20261216-235900-auto.opbak`. Files live directly in `<DataDir>/backups/` and in the configured secondary directory. Files whose names do not parse are ignored by the catalog (never deleted).

### 3.2 Contents
A standard zip archive; every entry uses the **Store** method (the custom-format dump is already compressed, images are already compressed).

```text
db.dump          pg_dump -Fc --no-owner --no-privileges <database>
media/...        full tree of <DataDir>/data/media (relative paths, forward slashes)
manifest.json    written last
```

`manifest.json`:

```json
{
  "format_version": 1,
  "kind": "auto",
  "created_at": "2026-12-16T16:59:00Z",
  "created_at_local": "2026-12-16T23:59:00+07:00",
  "app_version": "v0.12.0",
  "schema_version": "000028_use_uuidv7_defaults.sql",
  "pg_version": "18.1",
  "database": "cafe_pos",
  "media_count": 214,
  "media_bytes": 48211934,
  "files": [
    { "path": "db.dump", "size": 3145728, "sha256": "…" },
    { "path": "media/items/01J….webp", "size": 81234, "sha256": "…" }
  ]
}
```

### 3.3 What is never archived
`runtime/server/.env`, the PostgreSQL password, `launcher.json`, runtimes, logs, and `pgdata`. A restore replaces **data only** (database + media); host configuration and secrets of the target machine are untouched.

---

## 4. Backup Pipeline (`Engine.Create`)

### 4.1 Preconditions
- PostgreSQL is running and healthy (`pg_isready`). A pre-stop backup always runs before PostgreSQL is stopped, so it satisfies this. A manual backup with PostgreSQL stopped fails with *"Cần bật PostgreSQL trước khi sao lưu"* and offers "Khởi động tất cả".
- `pg_dump.exe`, `pg_restore.exe`, `psql.exe` exist.
- Free space on the backups volume ≥ 2 × (current database size via `pg_database_size` + media bytes).

### 4.2 Steps
1. `pg_dump` into `<DataDir>/runtime/.tmp/<name>.dump`.
2. Query `SELECT max(version) FROM schema_migrations` → `schema_version`; `app_version` from the supervisor snapshot (`/health` version), falling back to `open-pos.exe --version` when the server is stopped.
3. Write the zip to `<DataDir>/backups/.partial/<name>.opbak.part`: `db.dump`, then `media/`, then `manifest.json`, computing SHA256 while streaming. `Sync`, close, atomic rename to `<DataDir>/backups/<name>.opbak`. Delete the temp dump.
4. **Verify**: reopen the archive, recompute every SHA256 against the manifest, extract `db.dump` to `.tmp` and run `pg_restore --list`. On failure: delete the archive, return `ErrVerifyFailed`.
5. **Secondary copy** (if `secondary_dir` is set): copy to `<secondary>/<name>.opbak.part`, compare whole-file SHA256, atomic rename. Failure (drive absent, full, removed mid-copy) is a **warning** recorded in status; the local backup still counts as successful. Older backups missing from the secondary are not backfilled — only the newest successful backup is copied each time.
6. **Retention** on both locations (§5.2).

Progress events are emitted per stage with byte counts; manual and automatic backups are cancellable via context (cancellation deletes partial files and is not counted as a failure).

### 4.3 Consistency trade-off
The dump is a consistent PostgreSQL snapshot; media is copied afterwards and is not part of that snapshot. Images uploaded after the dump become harmless extra files. An image deleted between the two steps would be missing on restore and render as a placeholder. Accepted for L2.

### 4.4 Housekeeping
On workspace open, delete `backups/.partial/*.part` and `<secondary>/*.opbak.part` older than one hour.

### 4.5 Status without extra state files
"Last successful backup" is derived from the catalog (newest non-`safety` local entry). The last error, consecutive-failure count, and secondary warning are kept in memory and logged to `launcher.log`.

---

## 5. Scheduling, Pre-Stop Backup & Retention

### 5.1 Scheduler
A Coordinator-owned goroutine active while in Control Panel mode, evaluating every minute through an injected `Clock`.

An automatic backup runs when **all** hold:
- `backup.auto_enabled` is `true`;
- PostgreSQL and Open POS Server are both `Running` and healthy, and have been healthy for at least **2 minutes** (startup grace);
- no backup or restore is in progress;
- `NextDue(lastSuccess, interval, now)` is due, i.e. `now − lastSuccess ≥ interval_hours`. Any successful non-`safety` backup (including manual) resets the timer.

Because due-ness compares wall-clock time, catch-up after the Launcher was closed, or after sleep/hibernate, needs no special code path.

Failures: retry after **15 minutes** instead of waiting a full interval. After **3 consecutive failures**, emit a Windows Notification and switch the tray tooltip to *"Open POS Launcher — Sao lưu lỗi"*; retries continue. A success resets the counter.

### 5.2 Retention (`Prune`)
Runs per location, **only immediately after a successful backup**. A failed backup never deletes anything.
1. Candidates are `auto` and `prestop` entries only. `manual` and `safety` are never auto-deleted.
2. Keep every candidate younger than `keep_all_hours`.
3. For older candidates: group by local calendar day; keep the newest per day for days within `keep_daily_days`; delete the rest and anything older.
4. Never delete the newest successful backup in that location.

With defaults (2 h interval, 48 h, 14 days) each location holds about 38 files.

### 5.3 Pre-stop backup
Triggered when the user chooses **"Dừng tất cả"** (UI or tray) or confirms **"Thoát hẳn Launcher"** while services are running, and `backup_before_stop` is `true`.
- Skipped when a successful backup finished within the last **10 minutes**.
- If a backup is already in progress, wait for it; it satisfies the 10-minute rule.
- The UI shows progress with **"Bỏ qua & Dừng ngay"**, which cancels the backup and proceeds with `StopAll`.
- A pre-stop backup failure is recorded in the backup status, shown as an error toast, and `StopAll` proceeds immediately (stopping is never blocked by backup).
- **Not** run on Windows logoff/shutdown (`SessionEnding`), on individual service Stop, or on Restart.

### 5.4 Configuration (`launcher.json`, `schema_version: 2`)

```json
"backup": {
  "auto_enabled": true,
  "interval_hours": 2,
  "backup_before_stop": true,
  "keep_all_hours": 48,
  "keep_daily_days": 14,
  "secondary_dir": ""
}
```

| Field | Default | Valid range |
| --- | --- | --- |
| `auto_enabled` | `true` | — |
| `interval_hours` | `2` | one of `1, 2, 4, 6, 12, 24` |
| `backup_before_stop` | `true` | — |
| `keep_all_hours` | `48` | `24`–`168` |
| `keep_daily_days` | `14` | `1`–`90` |
| `secondary_dir` | `""` | empty, or an absolute path **not** inside `<DataDir>` |

**v1 → v2 migration** (in `config.Load`, persisted on next save): fill new fields with defaults and set `auto_enabled = true`. Rationale: the L1 switch was a locked preview, so the stored `false` was never a user choice.

---

## 6. Restore Pipeline (`Engine.Restore`)

Sources: an entry from the list, or **"Chọn file .opbak…"** (USB, another machine).

### 6.1 Preflight (read-only)
0. PostgreSQL must be running; if it is stopped, the Launcher starts it (PostgreSQL only) before preflight continues.
1. Open the archive: supported `format_version`, Zip Slip check on every entry, all SHA256 values match, `pg_restore --list` succeeds.
2. **Compatibility**: compare `manifest.schema_version` against `open-pos.exe --schema-version` by numeric prefix.
   - Backup newer than the installed binary → refuse: *"Bản sao lưu được tạo bởi Open POS mới hơn. Hãy cập nhật Open POS trước khi khôi phục."*
   - Equal or older → allowed (the server applies pending migrations on start).
   - Missing `schema_version` → refuse.
3. Free space ≥ 3 × `db.dump` size + `media_bytes`.
4. Native confirmation showing backup time, kind, app version, image count, and: *"Dữ liệu phát sinh sau thời điểm này sẽ bị thay thế. Launcher sẽ tạo bản an toàn trước khi khôi phục."* with a danger-styled **"Khôi phục"** button.

### 6.2 Execution
Holds the `ops` lock; scheduler paused; Start/Stop controls and sidebar navigation locked. `<db>` is `postgres.database` from the **local** `launcher.json` regardless of `manifest.database`. All `ALTER/CREATE/DROP DATABASE` statements connect to the `postgres` maintenance database (the `initdb` superuser role owns the cluster).

1. **Stop Open POS Server** (PostgreSQL keeps running).
2. **Safety backup** (`kind = safety`) of current data via `Engine.Create`.
   - Failure → abort, restart the server, nothing changed.
   - If the current database cannot be dumped (corrupt/missing), a second explicit confirmation *"Tiếp tục mà không có bản an toàn"* allows proceeding.
3. **Restore into a temporary database**: `DROP DATABASE IF EXISTS <db>_restore`; `CREATE DATABASE <db>_restore TEMPLATE template0 ENCODING 'UTF8'`; `pg_restore --no-owner --role=<user> --exit-on-error --single-transaction -d <db>_restore db.dump`. Failure → drop the temp DB, restart the server, report.
4. **Extract media** into `data/media.restore-staging` (Zip Slip guarded, SHA256 checked).
5. **Swap**:
   - `pg_terminate_backend` any remaining connections to `<db>`;
   - `ALTER DATABASE <db> RENAME TO <db>_prev_<ts>`; `ALTER DATABASE <db>_restore RENAME TO <db>`;
   - rename `data/media` → `data/media.prev`, `data/media.restore-staging` → `data/media`.
6. **Start Open POS Server** (always, even if it was stopped before the restore, because health verification requires it; it is left running afterwards) and wait for `/health` `healthy` + `database: up` using the supervisor's existing L1 start path (30-second health timeout; pending migrations run inside it).
7. **Commit**: drop `<db>_prev_<ts>`, delete `data/media.prev`, delete the journal, resume scheduler, toast + notification *"Khôi phục thành công"*.
   **Rollback** (step 6 failed): stop server, drop the restored `<db>`, rename `<db>_prev_<ts>` → `<db>` and `media.prev` → `media`, start server, report the error with **"Xem nhật ký"**. The safety backup remains as a second safety net.

Restoring also reverts staff sessions to the backup moment; staff devices may need to sign in again. The UI states this after success.

### 6.3 Restore journal & crash recovery
Before each step, `backups/.restore-journal.json` is written atomically:

```json
{ "stage": "swapped", "database": "cafe_pos", "temp_db": "cafe_pos_restore",
  "prev_db": "cafe_pos_prev_20261216131200", "media_staging": "…", "media_prev": "…",
  "source": "openpos-20261216-090000-manual.opbak", "safety": "openpos-20261216-131158-safety.opbak" }
```

Stages, in order: `started` → `safety_done` → `restored_temp` → `media_staged` → `swapped` → `committed`. A stage is recorded **after** its step completes, except `swapped`, which is recorded after the database rename and updated (`swapped_media`) after the media rename, so recovery knows which renames happened.

`RecoverInterrupted` runs on workspace open, **before** auto-start (starting PostgreSQL only if needed):
- Any stage other than `committed` → one generic, existence-driven rollback (the journal is written at `started` with every name precomputed, so a crash between two renames is covered even before `swapped` is recorded):
  - if `prev_db` exists: drop `database` if it exists, rename `prev_db` → `database`;
  - drop `temp_db` if it exists;
  - if `media_prev` exists: remove `media` if it exists, rename `media_prev` → `media`;
  - remove `media_staging`; delete the journal.
  - If `prev_db` or `media_prev` existed, notify *"Khôi phục bị gián đoạn, đã quay về dữ liệu trước đó."*; otherwise the cleanup is silent.
- Stage `committed` → finish cleanup of `prev_db` / `media_prev`, delete journal.

Every recovery action is idempotent (checks existence before rename/drop), so a crash during recovery is itself recoverable.

---

## 7. Native UI

Uses the L1 design system unchanged (The MAY Coffee Light/Dark tokens, zero emoji, status = icon + label, one primary CTA per view, monospace metrics) and MyGo constraints (`ui.Signal` / `ui.NewSignalFunc`, `ui.Show`, `ui.For`, `ui.List`, background updates via `c.Post`, cleanup via `ui.OnCleanup`).

### 7.1 Tab "Sao lưu"
1. **Header band**: `SAO LƯU & KHÔI PHỤC`; status badge `Đã sao lưu · 35 phút trước` / `Quá hạn` / `Lỗi` / `Tự động đang tắt`; primary CTA **"Sao lưu ngay"**; secondary "Khôi phục từ file…", "Mở thư mục".
2. **Three status cards**:
   - `LẦN GẦN NHẤT` — time, kind, size, `Đã kiểm tra`.
   - `LẦN TIẾP THEO` — countdown, `Chờ dịch vụ chạy`, or `Đang tắt`.
   - `ĐÍCH PHỤ` — path + `Đã đồng bộ` / `Không tìm thấy ổ` / `Chưa cấu hình`.
3. **Progress panel** (`ui.Show` while a job runs): stage text (`Đang xuất dữ liệu…`, `Đang đóng gói ảnh…`, `Đang kiểm tra…`, `Đang chép sang đích phụ…`), progress bar, **"Hủy"** for backups.
4. **Backup list** (`ui.List`, keyed by path): segmented filter `Tất cả / Thủ công / Tự động / An toàn`; row = local time (monospace), kind badge (`Thủ công` / `Tự động` / `Trước khi dừng` / `An toàn`), app version, size, location icons (local / secondary); actions **Khôi phục**, **Hiện trong thư mục**, **Xóa** (confirmation; disabled for the newest successful backup).
5. **"Cài đặt sao lưu" section**: switch auto backup; `ui.Select` interval; switch "Sao lưu trước khi Dừng tất cả"; secondary folder input + "Chọn thư mục…" + "Bỏ" (inline error if inside `<DataDir>`; non-blocking warning *"Nên chọn ổ khác hoặc USB để phòng hỏng ổ cứng."* if on the same volume); `ui.Collapsible` "Giữ bản sao lưu" with the two numeric fields; **"Lưu"** applies immediately (no service restart).

### 7.2 Restore screen
A step list matching Wizard Step 4 styling: `Dừng Server` → `Tạo bản an toàn` → `Khôi phục dữ liệu` → `Khôi phục ảnh` → `Hoán đổi` → `Khởi động & kiểm tra`, each with pending / running / done / failed icon. Navigation, Start/Stop, and tray start/stop items are disabled during restore; tray tooltip shows *"Đang khôi phục…"*.

### 7.3 Elsewhere
- Sidebar telemetry footer adds `SAO LƯU  35p trước` (warning tone when overdue, danger tone on error).
- Tray menu adds **"Sao lưu ngay"** above the start/stop group.
- Settings → *Vận hành nâng cao*: the `Chặng L2` preview switch is replaced with a link *"Sao lưu tự động → mở tab Sao lưu"*; the two L3 previews remain.
- Windows Notifications: 3 consecutive backup failures; restore finished (success or rollback); interrupted restore recovered.

---

## 8. Error Handling Matrix

| Failure Scenario | Behavior & Recovery Path |
| --- | --- |
| PostgreSQL stopped on manual backup | *"Cần bật PostgreSQL trước khi sao lưu"* + "Khởi động tất cả". |
| `pg_dump` / `pg_restore` / `psql` missing | "Sao lưu" tab shows a blocking error card; the rest of the Launcher works. |
| Insufficient disk space | Refused before starting, stating required vs available space. |
| Self-verification fails (SHA / `--list`) | Archive deleted; counts as a failure; retry in 15 minutes. |
| Secondary drive absent / full / removed | Warning on the `ĐÍCH PHỤ` card; local backup succeeds; next success copies only the newest. |
| Corrupt or tampered `.opbak` | Refused at preflight; live data untouched. |
| Backup from a newer schema | Refused with guidance to update Open POS first. |
| Safety backup fails | Restore aborted, server restarted (or explicit second confirmation if current DB is broken). |
| `pg_restore` fails | Temp DB dropped, server restarted; live DB never touched. |
| Server unhealthy after swap (30 s supervisor timeout) | Automatic rollback to `prev`; error shown with "Xem nhật ký". |
| Power loss / crash mid-restore | Journal-driven recovery on next open, before auto-start. |
| Backup running when "Dừng tất cả" pressed | Wait for it (it satisfies pre-stop) or "Bỏ qua & Dừng ngay". |
| 3 consecutive automatic failures | Windows Notification + tray tooltip; retries continue. |

---

## 9. Testing & Verification Strategy

1. **Pure-Go unit tests** (`cd apps/launcher && go test -race ./...`):
   - `backup/archive`: round-trip, SHA mismatch, Zip Slip entries, missing manifest, unknown `format_version`, Store method.
   - `backup/retention`: table cases for 48 h + 14 days, local-day boundaries, never deleting the newest, ignoring `manual`/`safety`, no-op after failure.
   - `backup/schedule`: fake clock — due computation, catch-up after sleep, 2-minute startup grace, 15-minute retry, 3-failure notification threshold, reset on success.
   - `backup/engine`: fake `PGTools` — create pipeline ordering and cleanup on cancel/failure; restore step ordering; rollback at every failure point; journal recovery for each stage; password never present in args, logs, or errors.
   - `config`: v1 → v2 migration, field validation, `secondary_dir` inside `<DataDir>` rejected.
   - `app`: backup/restore mutual exclusion, pre-stop backup before `StopAll`, skip within 10 minutes, "Bỏ qua & Dừng ngay", stop proceeds after pre-stop failure.
   - `apps/server`: `--schema-version` equals the last embedded migration and does not require `.env`.
2. **Integration tests** (build tag `integration`, real PostgreSQL 18 from a provisioned runtime): backup → insert rows + media → restore → data and media match the backup; forced unhealthy server after swap → rollback restores pre-restore data; simulated crash at `swapped` → `RecoverInterrupted` returns to `prev`.
3. **Headless UI tests** (`ui.NewTester`): "Sao lưu" tab states (never backed up, healthy, overdue, error, running with progress), settings save/validation, list filter, restore screen locking navigation; each asserts `len(tt.Untracked()) == 0`, `len(tt.StaticEffects()) == 0`, `len(tt.OwnedWrites()) == 0`.
4. **Static analysis & build**: `go tool mygo vet` clean; `go build` and `go build -tags e2e` succeed with `CGO_ENABLED=0`; Light/Dark screenshots via `go tool mygo-automation`.
5. **Manual Windows smoke test**: manual backup → create a new order → restore → new order gone, images intact; unplug USB during secondary copy; power off a VM mid-restore → reopen, data returned to `prev`; restore a backup produced on another machine.
