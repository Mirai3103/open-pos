package backup

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/brand"
)

// ServiceControl coordinates PostgreSQL and the Open POS server around restore and crash recovery.
type ServiceControl interface {
	EnsurePostgres(ctx context.Context) error
	StopServer(ctx context.Context) error
	StartServer(ctx context.Context) error // returns nil only once /health is healthy
}

// RestoreOptions configures a journaled in-place restore run.
type RestoreOptions struct {
	AllowWithoutSafety bool
	SkipSafetyBackup   bool
	Probe              SchemaProbe
	Services           ServiceControl
	Progress           func(Progress)
}

// RestoreResult describes the safety backup produced and whether a post-swap rollback occurred.
type RestoreResult struct {
	Safety     *Entry
	RolledBack bool
}

// RecoveryOutcome summarizes how RecoverInterrupted resolved a leftover restore journal.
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

// Restore validates the archive, takes a safety backup, restores into a temp DB and staging media dir, swaps in place, and rolls back if the server fails health check.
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
	writeJ := e.writeJournal
	if writeJ == nil {
		writeJ = WriteJournal
	}
	step := func(stage JournalStage) error {
		j.Stage = stage
		return writeJ(jpath, j)
	}
	abort := func(cause error) (RestoreResult, error) {
		// Live data untouched: clean temp artifacts, restart server, forget the journal.
		_ = e.dropDB(context.Background(), j.TempDB)
		_ = os.RemoveAll(j.MediaStaging)
		_ = os.Remove(jpath)
		if serr := svc.StartServer(context.Background()); serr != nil {
			slog.Warn(fmt.Sprintf("không bật lại được %s sau khi huỷ khôi phục", brand.Current().AppName), "error", serr)
		}
		return res, cause
	}
	if err := os.RemoveAll(j.MediaPrev); err != nil {
		return res, fmt.Errorf("xóa media.prev cũ: %w", err)
	}
	if err := step(JournalStarted); err != nil {
		return res, err
	}

	report(o.Progress, StageStopServer, 0, 0, fmt.Sprintf("Đang dừng %s Server…", brand.Current().AppName))
	if err := svc.StopServer(ctx); err != nil {
		return abort(fmt.Errorf("không dừng được %s Server: %w", brand.Current().AppName, err))
	}

	if !o.SkipSafetyBackup {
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
			slog.Warn(fmt.Sprintf("không bật lại được %s sau khi hoàn tác", brand.Current().AppName), "error", serr)
		}
		res.RolledBack = true
		return res, fmt.Errorf("%w: %v", ErrRestoreRolledBack, cause)
	}
	terminate := "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = " + QuoteLiteral(j.Database) + " AND pid <> pg_backend_pid()"
	if err := e.d.Tools.Exec(ctx, adminDB, terminate); err != nil {
		return failSwap(err)
	}
	if ok, err := e.dbExists(ctx, j.Database); err != nil {
		return failSwap(err)
	} else if ok {
		if err := e.renameDB(ctx, j.Database, j.PrevDB); err != nil {
			return failSwap(err)
		}
	}
	if err := step(JournalSwapped); err != nil {
		return failSwap(err)
	}
	if err := e.renameDB(ctx, j.TempDB, j.Database); err != nil {
		return failSwap(err)
	}
	// Remove any stale media.prev before renaming so Windows os.Rename cannot fail on an existing destination.
	_ = os.RemoveAll(j.MediaPrev)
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
		return failSwap(fmt.Errorf("%s không khỏe sau khi khôi phục: %w", brand.Current().AppName, err))
	}

	report(o.Progress, StageCommit, 0, 0, "Đang hoàn tất…")
	if err := step(JournalCommitted); err != nil {
		return failSwap(err)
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
