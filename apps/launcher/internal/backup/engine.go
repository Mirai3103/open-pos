package backup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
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

// Stage identifies the current phase of a backup or restore operation.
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

// Progress reports incremental progress for a running backup or restore stage.
type Progress struct {
	Stage   Stage
	Done    int64
	Total   int64
	Message string
}

// Deps holds dependencies required by Engine.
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

// Engine executes backup creation, verification, secondary replication, and retention pruning.
type Engine struct {
	d            Deps
	writeJournal func(path string, j Journal) error
}

// NewEngine constructs an Engine with sensible defaults for optional dependencies.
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

// CreateOptions configures a single backup run.
type CreateOptions struct {
	Kind         Kind
	SecondaryDir string
	Policy       Policy
	Prune        bool
	Progress     func(Progress)
}

// CreateResult describes the verified local archive and optional secondary/prune outcomes.
type CreateResult struct {
	Entry         Entry
	SecondaryPath string
	SecondaryErr  error
	Pruned        []Entry
}

// PartialDir returns the staging directory used while writing in-progress archives.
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

// Create dumps the database, packs media into a verified .opbak archive, optionally copies to SecondaryDir, and prunes old backups.
func (e *Engine) Create(ctx context.Context, o CreateOptions) (CreateResult, error) {
	var res CreateResult
	if !o.Kind.Valid() {
		return res, fmt.Errorf("loại sao lưu không hợp lệ: %q", o.Kind)
	}
	if err := ctx.Err(); err != nil {
		return res, err
	}
	report(o.Progress, StagePrepare, 0, 0, "Đang chuẩn bị…")
	if e.d.Tools == nil {
		return res, ErrMissingTools
	}
	if err := e.d.Tools.Available(); err != nil {
		return res, err
	}
	db := e.d.Database
	sizeStr, err := e.d.Tools.QueryScalar(ctx, db, "SELECT pg_database_size(current_database())")
	if err != nil {
		return res, fmt.Errorf("%w: %w", ErrPostgresNotRunning, err)
	}
	dbSize, _ := strconv.ParseInt(sizeStr, 10, 64)
	media, mediaBytes, err := listMedia(e.d.Layout.MediaDir)
	if err != nil {
		return res, err
	}
	if err := os.MkdirAll(e.d.Layout.BackupsDir, 0o755); err != nil {
		return res, err
	}
	need := uint64(2 * (dbSize + mediaBytes))
	if free, ferr := e.d.FreeBytes(e.d.Layout.BackupsDir); ferr == nil && free < need {
		return res, fmt.Errorf("%w: cần %s, còn trống %s", ErrInsufficientSpace, HumanBytes(need), HumanBytes(free))
	}
	schema, err := e.d.Tools.QueryScalar(ctx, db, "SELECT COALESCE(max(version), '') FROM schema_migrations")
	if err != nil {
		return res, fmt.Errorf("không đọc được phiên bản dữ liệu (schema_migrations): %w", err)
	}
	if !ValidSchemaVersion(schema) {
		if schema == "" {
			return res, errors.New("không đọc được phiên bản dữ liệu (schema_migrations): chưa có phiên bản")
		}
		return res, fmt.Errorf("không đọc được phiên bản dữ liệu (schema_migrations): %q", schema)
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
		return res, fmt.Errorf("%w: %w", ErrVerifyFailed, err)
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

// HumanBytes formats n in binary KiB/MiB/... units using 1024-byte steps.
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
