package updater

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/backup"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/brand"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/provision"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

const metadataCheckTimeout = 15 * time.Second

// BackupControl abstracts L2 safety backup, safety restore, and interrupted restore recovery.
type BackupControl interface {
	CreateSafety(ctx context.Context, onProgress func(backup.Progress)) (backup.Entry, error)
	RestoreSafety(ctx context.Context, safetyPath string, onProgress func(backup.Progress)) error
	RecoverInterrupted(ctx context.Context) (backup.RecoveryOutcome, error)
}

// ServiceControl abstracts PostgreSQL startup and Open POS server stop/start with /health verification.
type ServiceControl interface {
	EnsurePostgres(ctx context.Context) error
	StopServer(ctx context.Context) error
	StartServer(ctx context.Context) (runningVersion string, err error)
}

// SchemaQuerier inspects live schema_migrations metadata in PostgreSQL.
type SchemaQuerier interface {
	QueryLiveSchema(ctx context.Context) (maxVersion string, migrationCount int, err error)
}

// Stage identifies the current phase of a check, staging, apply, or rollback operation.
type Stage string

const (
	StageCheck        Stage = "check"
	StageDownload     Stage = "download"
	StageVerify       Stage = "verify"
	StageSafetyBackup Stage = "safety_backup"
	StageStopServer   Stage = "stop_server"
	StageSwap         Stage = "swap"
	StageStartServer  Stage = "start_server"
	StageRollback     Stage = "rollback"
	StageCommit       Stage = "commit"
)

// Progress reports incremental progress for an updater operation.
type Progress struct {
	Stage   Stage
	Done    int64
	Total   int64
	Message string
}

// CheckResult holds installed component probes, release metadata, and update availability flags.
type CheckResult struct {
	InstalledServerVersion   string
	InstalledServerSchema    string
	InstalledLauncherVersion string
	Release                  ReleaseInfo
	HasRelease               bool
	ServerUpdateAvailable    bool
	LauncherUpdateAvailable  bool
	NotModified              bool
}

// ApplyResult summarizes the outcome of ApplyStaged, including any automatic rollback.
type ApplyResult struct {
	FromVersion      string
	ToVersion        string
	SafetyBackupPath string
	RolledBack       bool
	DBRestored       bool
}

// RecoveryOutcome summarizes how RecoverInterrupted resolved a leftover update journal.
type RecoveryOutcome string

const (
	RecoveryNone           RecoveryOutcome = "none"
	RecoveryCleaned        RecoveryOutcome = "cleaned"
	RecoveryRestoredBinary RecoveryOutcome = "restored_binary"
	RecoveryRolledBack     RecoveryOutcome = "rolled_back"
	RecoveryCompleted      RecoveryOutcome = "completed"
)

// Deps supplies all external collaborators and platform hooks for Engine.
type Deps struct {
	Layout          workspace.Layout
	HTTP            *http.Client
	Manifest        provision.Manifest
	Runner          backup.CmdRunner
	Backup          BackupControl
	Services        ServiceControl
	Schema          SchemaQuerier
	Now             func() time.Time
	FreeBytes       func(string) (uint64, error)
	LauncherVersion string
	// BeforeStop, when set, may refuse an installation just before the server
	// is stopped; ApplyStaged then returns ErrDeferred.
	BeforeStop func(context.Context) error
}

// Engine executes release discovery, staging, journaled binary swap, smart rollback, and crash recovery.
type Engine struct {
	d            Deps
	writeJournal func(path string, j Journal) error
}

// NewEngine constructs an Engine with safe defaults for optional dependencies.
func NewEngine(d Deps) *Engine {
	if d.HTTP == nil {
		d.HTTP = &http.Client{Timeout: 10 * time.Minute}
	}
	if d.Manifest == (provision.Manifest{}) {
		d.Manifest = provision.DefaultManifest()
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.FreeBytes == nil {
		d.FreeBytes = workspace.FreeDiskSpace
	}
	return &Engine{
		d:            d,
		writeJournal: WriteJournal,
	}
}

// ProbeInstalled returns the installed Server version and schema version.
// It prefers a non-empty runningVersion before probing Layout.ServerExe --version.
func (e *Engine) ProbeInstalled(ctx context.Context, runningVersion string) (serverVer, serverSchema string) {
	if rv := strings.TrimSpace(runningVersion); rv != "" {
		if parsed, err := ParseServerVersionOutput(rv); err == nil {
			serverVer = NormalizeVersion(parsed)
		} else {
			serverVer = NormalizeVersion(rv)
		}
	} else if e.d.Runner != nil && strings.TrimSpace(e.d.Layout.ServerExe) != "" {
		vCtx, vCancel := context.WithTimeout(ctx, preflightTimeout)
		out, err := e.d.Runner(vCtx, e.d.Layout.ServerExe, []string{"--version"}, nil)
		vCancel()
		if err == nil {
			if parsed, perr := ParseServerVersionOutput(string(out)); perr == nil {
				serverVer = NormalizeVersion(parsed)
			}
		}
	}

	if e.d.Runner != nil && strings.TrimSpace(e.d.Layout.ServerExe) != "" {
		sCtx, sCancel := context.WithTimeout(ctx, preflightTimeout)
		out, err := e.d.Runner(sCtx, e.d.Layout.ServerExe, []string{"--schema-version"}, nil)
		sCancel()
		if err == nil {
			cand := strings.TrimSpace(string(out))
			if backup.ValidSchemaVersion(cand) {
				serverSchema = cand
			}
		}
	}
	return serverVer, serverSchema
}

// Check queries GitHub Releases for the latest stable release and computes update availability
// for both Server and Launcher components.
func (e *Engine) Check(ctx context.Context, installedServerVersion, lastETag string) (CheckResult, error) {
	serverVer, serverSchema := e.ProbeInstalled(ctx, installedServerVersion)
	launcherRaw := strings.TrimSpace(e.d.LauncherVersion)
	installedLauncher := launcherRaw
	if IsReleaseVersion(launcherRaw) {
		installedLauncher = NormalizeVersion(launcherRaw)
	}

	res := CheckResult{
		InstalledServerVersion:   serverVer,
		InstalledServerSchema:    serverSchema,
		InstalledLauncherVersion: installedLauncher,
	}

	userAgent := "open-pos-launcher"
	if launcherRaw != "" {
		userAgent = "open-pos-launcher/" + strings.TrimPrefix(launcherRaw, "v")
	}

	cCtx, cancel := context.WithTimeout(ctx, metadataCheckTimeout)
	defer cancel()

	rel, err := FetchLatestRelease(cCtx, e.d.HTTP, e.d.Manifest, lastETag, userAgent)
	if errors.Is(err, ErrNotModified) {
		res.NotModified = true
		return res, nil
	}
	if err != nil {
		return res, redactSentinelError(err, ErrInvalidPackage)
	}

	res.Release = rel
	res.HasRelease = true

	if IsReleaseVersion(serverVer) && IsValidSemver(rel.ServerVersion) {
		if cmp, cerr := CompareSemver(rel.ServerVersion, serverVer); cerr == nil && cmp > 0 {
			res.ServerUpdateAvailable = true
		}
	}
	if IsReleaseVersion(launcherRaw) && IsValidSemver(rel.LauncherVersion) {
		if cmp, cerr := CompareSemver(rel.LauncherVersion, launcherRaw); cerr == nil && cmp > 0 {
			res.LauncherUpdateAvailable = true
		}
	}
	return res, nil
}

// StageRelease downloads, verifies, and preflight-checks a GitHub Release server archive.
func (e *Engine) StageRelease(ctx context.Context, rel ReleaseInfo, onProgress func(Progress)) (StagedUpdate, error) {
	currentSchema := e.resolveCurrentSchema(ctx)
	emitProgress(onProgress, StageDownload, 0, 0, "Đang chuẩn bị tải gói cập nhật...")
	return StageRelease(
		ctx,
		e.d.HTTP,
		e.d.Layout,
		rel,
		currentSchema,
		e.d.Runner,
		e.d.FreeBytes,
		e.d.Now,
		func(done, total int64) {
			emitProgress(onProgress, StageDownload, done, total, "Đang tải gói cập nhật...")
		},
	)
}

// StageLocalFile validates, stages, and preflight-checks an offline .zip or .exe update package.
func (e *Engine) StageLocalFile(ctx context.Context, filePath string) (StagedUpdate, error) {
	currentSchema := e.resolveCurrentSchema(ctx)
	return StageLocalFile(ctx, e.d.Layout, filePath, currentSchema, e.d.Runner, e.d.FreeBytes, e.d.Now)
}

// ApplyStaged applies a staged server binary through a journaled safety backup, binary swap,
// /health + version verification, and schema-aware automatic rollback.
func (e *Engine) ApplyStaged(ctx context.Context, st StagedUpdate, onProgress func(Progress)) (ApplyResult, error) {
	var res ApplyResult
	if e.d.Backup == nil {
		return res, errors.New("thiếu bộ điều khiển sao lưu")
	}
	if e.d.Services == nil {
		return res, errors.New("thiếu bộ điều khiển dịch vụ")
	}
	if e.d.Schema == nil {
		return res, errors.New("thiếu bộ truy vấn lược đồ cơ sở dữ liệu")
	}
	if err := CheckUnresolvedJournals(e.d.Layout); err != nil {
		return res, err
	}

	// 1. Re-verify staged artifact before touching Server, PG, or safety backup.
	emitProgress(onProgress, StageVerify, 0, 0, "Đang kiểm tra tính toàn vẹn tệp cập nhật...")
	if err := VerifyStagedBinary(st); err != nil {
		e.removeStageDir(st.Dir)
		return res, err
	}

	// 2. Ensure PostgreSQL is running.
	if err := e.d.Services.EnsurePostgres(ctx); err != nil {
		return res, redactWrap("không bật được PostgreSQL để cập nhật", err)
	}

	// 3. Snapshot live DB migration state and re-check schema downgrade guard.
	preDBSchema, preDBCount, err := e.d.Schema.QueryLiveSchema(ctx)
	if err != nil {
		return res, redactWrap("không đọc được trạng thái lược đồ cơ sở dữ liệu", err)
	}
	preDBSchema = strings.TrimSpace(preDBSchema)
	if preDBSchema != "" {
		cmp, cerr := backup.CompareSchema(st.SchemaVersion, preDBSchema)
		if cerr != nil {
			return res, redactWrap("không thể so sánh lược đồ cơ sở dữ liệu", cerr)
		}
		if cmp < 0 {
			return res, fmt.Errorf("%w (%s < %s)", ErrSchemaDowngrade, st.SchemaVersion, preDBSchema)
		}
	}

	// 4. Probe installed binary metadata and persist JournalStarted.
	fromVer, fromSchema := e.ProbeInstalled(ctx, "")
	toVer := NormalizeVersion(st.Version)
	res.FromVersion = fromVer
	res.ToVersion = toVer

	j := Journal{
		Stage:               JournalStarted,
		FromVersion:         fromVer,
		ToVersion:           toVer,
		FromSchema:          fromSchema,
		ToSchema:            strings.TrimSpace(st.SchemaVersion),
		PreDBSchema:         preDBSchema,
		PreDBMigrationCount: preDBCount,
		ServerExe:           e.d.Layout.ServerExe,
		PrevExe:             e.d.Layout.ServerPrevExe,
		StagedExe:           st.ExePath,
	}
	if err := e.saveJournal(j); err != nil {
		return res, redactWrap("không thể ghi nhật ký cập nhật", err)
	}

	// 5. Mandatory pre-update L2 safety backup.
	emitProgress(onProgress, StageSafetyBackup, 0, 0, "Đang tạo bản sao lưu an toàn trước khi cập nhật...")
	entry, err := e.d.Backup.CreateSafety(ctx, forwardBackupProgress(StageSafetyBackup, onProgress))
	if err != nil {
		_ = removeIfExists(e.d.Layout.UpdateJournalFile)
		return res, fmt.Errorf("%w: %s", ErrSafetyBackupFailed, config.RedactSecrets(err.Error()))
	}
	j.SafetyBackup = entry.Path
	res.SafetyBackupPath = entry.Path

	// 6. Checkpoint JournalSafetyDone.
	j.Stage = JournalSafetyDone
	if err := e.saveJournal(j); err != nil {
		_ = removeIfExists(e.d.Layout.UpdateJournalFile)
		return res, redactWrap("không thể cập nhật nhật ký sao lưu an toàn", err)
	}

	// The last chance to leave the running server alone: nothing is changed yet,
	// and the staged files stay for a later attempt.
	if e.d.BeforeStop != nil {
		if err := e.d.BeforeStop(ctx); err != nil {
			_ = removeIfExists(e.d.Layout.UpdateJournalFile)
			return res, fmt.Errorf("%w: %s", ErrDeferred, config.RedactSecrets(err.Error()))
		}
	}

	// 7. Stop Server.
	appName := brand.Current().AppName
	emitProgress(onProgress, StageStopServer, 0, 0, fmt.Sprintf("Đang dừng máy chủ %s...", appName))
	if err := e.d.Services.StopServer(ctx); err != nil {
		_ = removeIfExists(e.d.Layout.UpdateJournalFile)
		return res, redactWrap(fmt.Sprintf("không dừng được máy chủ %s", appName), err)
	}

	// 8. Swap binary with JournalSwapping checkpoint written before modifying ServerExe.
	emitProgress(onProgress, StageSwap, 0, 0, fmt.Sprintf("Đang thay thế tệp thực thi %s...", appName))
	keepJournal, err := e.swapBinary(j, st.ExePath)
	if err != nil {
		if !keepJournal {
			_ = removeIfExists(e.d.Layout.UpdateJournalFile)
		}
		return res, err
	}
	j.Stage = JournalSwapped
	if err := e.saveJournal(j); err != nil {
		if rerr := e.restorePrevBinary(j); rerr == nil {
			_ = removeIfExists(e.d.Layout.UpdateJournalFile)
		} else {
			slog.Warn("không khôi phục được tệp thực thi sau lỗi ghi nhật ký swapped", "error", config.RedactSecrets(rerr.Error()))
		}
		return res, redactWrap("không thể ghi nhật ký sau khi hoán đổi", err)
	}

	// 9. Start new Server and verify /health + reported version.
	emitProgress(onProgress, StageStartServer, 0, 0, "Đang khởi động bản mới và kiểm tra /health...")
	gotVer, startErr := e.d.Services.StartServer(ctx)
	if cause := verifyStartedVersion(st.Version, gotVer, startErr); cause != nil {
		// 11. Smart Automatic Rollback.
		rollbackCtx := context.WithoutCancel(ctx)
		emitProgress(onProgress, StageRollback, 0, 0, "Cập nhật thất bại, đang tự động hoàn tác...")
		_ = e.d.Services.StopServer(rollbackCtx)

		if berr := e.restorePrevBinary(j); berr != nil {
			e.recordFailedAttempt(j, st.Dir, cause)
			return res, formatRollbackFailedError(cause, berr, j.SafetyBackup)
		}

		dbRestored, rbErr := e.rollbackDatabaseOrFastStart(rollbackCtx, j, onProgress)
		e.recordFailedAttempt(j, st.Dir, cause)
		if rbErr != nil {
			return res, formatRollbackFailedError(cause, rbErr, j.SafetyBackup)
		}
		_ = removeIfExists(e.d.Layout.UpdateJournalFile)
		res.RolledBack = true
		res.DBRestored = dbRestored
		return res, formatRollbackSuccessError(cause, j.FromVersion, dbRestored)
	}

	// 10. Commit and clean up temporary artifacts.
	emitProgress(onProgress, StageCommit, 0, 0, "Đang hoàn tất cập nhật...")
	j.Stage = JournalCommitted
	if err := e.saveJournal(j); err != nil {
		slog.Warn("không thể ghi nhật ký hoàn tất cập nhật", "error", config.RedactSecrets(err.Error()))
	}
	_ = removeIfExists(firstNonEmpty(j.PrevExe, e.d.Layout.ServerPrevExe))
	_ = CleanupStaging(e.d.Layout.UpdatesDir, "")
	_ = ClearFailedMarker(e.d.Layout.UpdatesDir)
	_ = removeIfExists(e.d.Layout.UpdateJournalFile)
	return res, nil
}

// RecoverInterrupted resolves any leftover update journal left by a crash, coordinating
// with L2 backup recovery per Spec §6.4.
func (e *Engine) RecoverInterrupted(ctx context.Context) (RecoveryOutcome, error) {
	j, ok, err := ReadJournal(e.d.Layout.UpdateJournalFile)
	if err != nil {
		return RecoveryNone, err
	}
	if !ok {
		if e.d.Backup != nil {
			if _, berr := e.d.Backup.RecoverInterrupted(ctx); berr != nil {
				return RecoveryNone, redactWrap("không thể xử lý nhật ký sao lưu dở dang", berr)
			}
		}
		return RecoveryNone, nil
	}

	switch j.Stage {
	case JournalStarted, JournalSafetyDone:
		if err := removeIfExists(e.d.Layout.UpdateJournalFile); err != nil {
			return RecoveryNone, redactWrap("không thể xóa nhật ký cập nhật", err)
		}
		if e.d.Backup != nil {
			if _, berr := e.d.Backup.RecoverInterrupted(ctx); berr != nil {
				return RecoveryNone, redactWrap("không thể xử lý nhật ký sao lưu dở dang", berr)
			}
		}
		return RecoveryCleaned, nil

	case JournalSwapping:
		if err := e.restorePrevBinary(j); err != nil {
			return RecoveryNone, err
		}
		if err := removeIfExists(e.d.Layout.UpdateJournalFile); err != nil {
			return RecoveryNone, redactWrap("không thể xóa nhật ký cập nhật", err)
		}
		if e.d.Backup != nil {
			if _, berr := e.d.Backup.RecoverInterrupted(ctx); berr != nil {
				return RecoveryNone, redactWrap("không thể xử lý nhật ký sao lưu dở dang", berr)
			}
		}
		return RecoveryRestoredBinary, nil

	case JournalCommitted:
		_ = removeIfExists(firstNonEmpty(j.PrevExe, e.d.Layout.ServerPrevExe))
		_ = CleanupStaging(e.d.Layout.UpdatesDir, "")
		_ = ClearFailedMarker(e.d.Layout.UpdatesDir)
		if err := removeIfExists(e.d.Layout.UpdateJournalFile); err != nil {
			return RecoveryNone, redactWrap("không thể xóa nhật ký cập nhật", err)
		}
		if e.d.Backup != nil {
			if _, berr := e.d.Backup.RecoverInterrupted(ctx); berr != nil {
				return RecoveryNone, redactWrap("không thể xử lý nhật ký sao lưu dở dang", berr)
			}
		}
		return RecoveryCompleted, nil

	case JournalSwapped:
		cause := errors.New("cập nhật bị gián đoạn khi đang khởi động phiên bản mới")
		if err := e.restorePrevBinary(j); err != nil {
			return RecoveryNone, formatRollbackFailedError(cause, err, j.SafetyBackup)
		}
		if e.d.Backup == nil {
			return RecoveryNone, errors.New("thiếu bộ điều khiển sao lưu")
		}
		out, berr := e.d.Backup.RecoverInterrupted(ctx)
		if berr != nil {
			return RecoveryNone, redactWrap("không thể xử lý nhật ký sao lưu dở dang", berr)
		}
		if out == backup.RecoveryCompleted {
			_ = CleanupStaging(e.d.Layout.UpdatesDir, "")
			if err := removeIfExists(e.d.Layout.UpdateJournalFile); err != nil {
				return RecoveryNone, redactWrap("không thể xóa nhật ký cập nhật", err)
			}
			return RecoveryCompleted, nil
		}

		if e.d.Services == nil || e.d.Schema == nil {
			return RecoveryNone, formatRollbackFailedError(cause, errors.New("thiếu dịch vụ hoặc bộ truy vấn lược đồ để hoàn tác"), j.SafetyBackup)
		}
		_, rbErr := e.rollbackDatabaseOrFastStart(ctx, j, nil)
		e.recordFailedAttempt(j, "", cause)
		if rbErr != nil {
			return RecoveryNone, formatRollbackFailedError(cause, rbErr, j.SafetyBackup)
		}
		if err := removeIfExists(e.d.Layout.UpdateJournalFile); err != nil {
			return RecoveryNone, redactWrap("không thể xóa nhật ký cập nhật", err)
		}
		return RecoveryRolledBack, nil

	default:
		return RecoveryNone, fmt.Errorf("trạng thái nhật ký cập nhật không hợp lệ: %q", j.Stage)
	}
}

func (e *Engine) resolveCurrentSchema(ctx context.Context) string {
	if e.d.Schema != nil {
		if schema, _, err := e.d.Schema.QueryLiveSchema(ctx); err == nil {
			trimmed := strings.TrimSpace(schema)
			if backup.ValidSchemaVersion(trimmed) {
				return trimmed
			}
		}
	}
	_, schema := e.ProbeInstalled(ctx, "")
	return schema
}

func (e *Engine) saveJournal(j Journal) error {
	fn := e.writeJournal
	if fn == nil {
		fn = WriteJournal
	}
	return fn(e.d.Layout.UpdateJournalFile, j)
}

func (e *Engine) swapBinary(j Journal, stagedExe string) (keepJournal bool, err error) {
	serverExe := firstNonEmpty(j.ServerExe, e.d.Layout.ServerExe)
	prevExe := firstNonEmpty(j.PrevExe, e.d.Layout.ServerPrevExe)

	j.Stage = JournalSwapping
	if err := e.saveJournal(j); err != nil {
		return false, redactWrap("không thể ghi nhật ký hoán đổi", err)
	}
	if err := removeIfExists(prevExe); err != nil {
		return false, redactWrap("không thể xóa bản sao thực thi cũ", err)
	}
	if isRegularFile(serverExe) {
		if err := os.Rename(serverExe, prevExe); err != nil {
			return false, redactWrap("không thể di chuyển tệp thực thi hiện tại", err)
		}
	}
	if err := installBinary(stagedExe, serverExe); err != nil {
		if rerr := e.restorePrevBinary(j); rerr != nil {
			slog.Warn("không khôi phục được tệp thực thi sau lỗi hoán đổi", "error", config.RedactSecrets(rerr.Error()))
			return true, redactWrap("không thể cài đặt tệp thực thi mới", err)
		}
		return false, redactWrap("không thể cài đặt tệp thực thi mới", err)
	}
	return false, nil
}

func (e *Engine) restorePrevBinary(j Journal) error {
	serverExe := firstNonEmpty(j.ServerExe, e.d.Layout.ServerExe)
	prevExe := firstNonEmpty(j.PrevExe, e.d.Layout.ServerPrevExe)
	if !isRegularFile(prevExe) {
		return nil
	}
	if err := removeIfExists(serverExe); err != nil {
		return fmt.Errorf("không thể xóa %s bị lỗi: %s", filepath.Base(serverExe), config.RedactSecrets(err.Error()))
	}
	if err := os.Rename(prevExe, serverExe); err != nil {
		return fmt.Errorf("không thể khôi phục %s: %s", filepath.Base(prevExe), config.RedactSecrets(err.Error()))
	}
	return nil
}

func (e *Engine) rollbackDatabaseOrFastStart(ctx context.Context, j Journal, onProgress func(Progress)) (bool, error) {
	pgErr := e.d.Services.EnsurePostgres(ctx)
	var liveSchema string
	var liveCount int
	var queryErr error
	if pgErr == nil {
		liveSchema, liveCount, queryErr = e.d.Schema.QueryLiveSchema(ctx)
	}

	drifted := pgErr != nil ||
		queryErr != nil ||
		strings.TrimSpace(liveSchema) != strings.TrimSpace(j.PreDBSchema) ||
		liveCount != j.PreDBMigrationCount

	if !drifted {
		if _, startErr := e.d.Services.StartServer(ctx); startErr == nil {
			return false, nil
		}
	}

	if strings.TrimSpace(j.SafetyBackup) == "" {
		return false, errors.New("thiếu đường dẫn bản sao lưu an toàn")
	}
	if err := e.d.Backup.RestoreSafety(ctx, j.SafetyBackup, forwardBackupProgress(StageRollback, onProgress)); err != nil {
		return false, err
	}
	return true, nil
}

func (e *Engine) recordFailedAttempt(j Journal, stageDir string, cause error) {
	dir := strings.TrimSpace(stageDir)
	if dir == "" {
		dir = stageDirFromJournal(e.d.Layout, j)
	}
	e.removeStageDir(dir)

	if strings.TrimSpace(j.ToVersion) != "" && strings.TrimSpace(e.d.Layout.UpdatesDir) != "" {
		errText := "cập nhật thất bại"
		if cause != nil {
			errText = config.RedactSecrets(cause.Error())
		}
		if err := WriteFailedMarker(e.d.Layout.UpdatesDir, FailedMarker{
			Version:  j.ToVersion,
			FailedAt: e.d.Now().UTC(),
			Error:    errText,
		}); err != nil {
			slog.Warn("không thể ghi dấu vết lỗi cập nhật", "error", config.RedactSecrets(err.Error()))
		}
	}
}

func (e *Engine) removeStageDir(dir string) {
	trimmed := strings.TrimSpace(dir)
	if trimmed == "" {
		return
	}
	cleanDir := filepath.Clean(trimmed)
	if updates := strings.TrimSpace(e.d.Layout.UpdatesDir); updates != "" {
		cleanUpdates := filepath.Clean(updates)
		if runtime.GOOS == "windows" {
			if strings.EqualFold(cleanDir, cleanUpdates) {
				return
			}
		} else if cleanDir == cleanUpdates {
			return
		}
	}
	if err := os.RemoveAll(cleanDir); err != nil {
		slog.Warn("không thể xóa thư mục tạm cập nhật", "dir", cleanDir, "error", config.RedactSecrets(err.Error()))
	}
}

func stageDirFromJournal(layout workspace.Layout, j Journal) string {
	stagedExe := strings.TrimSpace(j.StagedExe)
	updatesDir := strings.TrimSpace(layout.UpdatesDir)
	if stagedExe == "" || updatesDir == "" {
		return ""
	}
	cleanUpdates := filepath.Clean(updatesDir)
	cleanStage := filepath.Dir(filepath.Clean(stagedExe))
	cmpUpdates, cmpStage := cleanUpdates, cleanStage
	if runtime.GOOS == "windows" {
		cmpUpdates = strings.ToLower(cmpUpdates)
		cmpStage = strings.ToLower(cmpStage)
	}
	rel, err := filepath.Rel(cmpUpdates, cmpStage)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return ""
	}
	return cleanStage
}

func verifyStartedVersion(expectedVersion, gotVersion string, startErr error) error {
	if startErr != nil {
		return fmt.Errorf("%w: %s", ErrHealthCheckFailed, config.RedactSecrets(startErr.Error()))
	}
	want := strings.TrimPrefix(strings.TrimSpace(expectedVersion), "v")
	got := strings.TrimPrefix(strings.TrimSpace(gotVersion), "v")
	if want != "" && !strings.EqualFold(want, "dev") && got != "" && got != want {
		return fmt.Errorf("%w: %w (mong đợi %s, nhận %s)",
			ErrHealthCheckFailed, ErrVersionMismatch, NormalizeVersion(expectedVersion), strings.TrimSpace(gotVersion))
	}
	return nil
}

func installBinary(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if config.SameVolume(src, dst) {
		if err := os.Rename(src, dst); err == nil {
			return nil
		}
	}
	return copyToTempAndRename(src, dst)
}

func copyToTempAndRename(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	tmp, err := os.CreateTemp(filepath.Dir(dst), ".open-pos-swap-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if err := tmp.Chmod(0o755); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := io.Copy(tmp, in); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, dst); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func removeIfExists(path string) error {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	err := os.Remove(path)
	if err == nil || errors.Is(err, os.ErrNotExist) || os.IsNotExist(err) {
		return nil
	}
	return err
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

func emitProgress(fn func(Progress), stage Stage, done, total int64, msg string) {
	if fn != nil {
		fn(Progress{Stage: stage, Done: done, Total: total, Message: msg})
	}
}

func forwardBackupProgress(stage Stage, fn func(Progress)) func(backup.Progress) {
	if fn == nil {
		return nil
	}
	return func(p backup.Progress) {
		fn(Progress{Stage: stage, Done: p.Done, Total: p.Total, Message: p.Message})
	}
}

func redactWrap(prefix string, err error) error {
	if err == nil {
		return nil
	}
	raw := err.Error()
	redacted := config.RedactSecrets(raw)
	if redacted == raw {
		return fmt.Errorf("%s: %w", prefix, err)
	}
	return fmt.Errorf("%s: %s", prefix, redacted)
}

func redactSentinelError(err error, sentinels ...error) error {
	if err == nil {
		return nil
	}
	raw := err.Error()
	redacted := config.RedactSecrets(raw)
	if redacted == raw {
		return err
	}
	for _, s := range sentinels {
		if errors.Is(err, s) {
			return fmt.Errorf("%w: %s", s, redacted)
		}
	}
	return errors.New(redacted)
}

func formatRollbackSuccessError(cause error, fromVersion string, dbRestored bool) error {
	target := strings.TrimSpace(fromVersion)
	if target == "" {
		target = "phiên bản trước"
	}
	if dbRestored {
		return fmt.Errorf("cập nhật thất bại (%w); đã tự động hoàn tác về %s và khôi phục cơ sở dữ liệu từ bản sao lưu an toàn", cause, target)
	}
	return fmt.Errorf("cập nhật thất bại (%w); đã tự động hoàn tác về %s", cause, target)
}

func formatRollbackFailedError(cause, rbErr error, safetyPath string) error {
	causeMsg := ""
	if cause != nil {
		causeMsg = config.RedactSecrets(cause.Error())
	}
	rbMsg := ""
	if rbErr != nil {
		rbMsg = config.RedactSecrets(rbErr.Error())
	}
	if strings.TrimSpace(safetyPath) != "" {
		return fmt.Errorf("%w (nguyên nhân: %s; lỗi hoàn tác: %s). Bản sao lưu an toàn: %s",
			ErrRollbackFailed, causeMsg, rbMsg, safetyPath)
	}
	return fmt.Errorf("%w (nguyên nhân: %s; lỗi hoàn tác: %s)", ErrRollbackFailed, causeMsg, rbMsg)
}
