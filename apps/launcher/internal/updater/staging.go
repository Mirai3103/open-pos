package updater

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/backup"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/provision"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

const (
	// MinStagingFreeBytes is the minimum free disk space required before staging an update.
	MinStagingFreeBytes uint64 = 150 * 1024 * 1024

	// SourceGitHub identifies an update staged from a GitHub Release.
	SourceGitHub = "github"
	// SourceLocal identifies an update staged from a local .zip or .exe package.
	SourceLocal = "local"

	serverExeName    = "open-pos.exe"
	stagedMetaFile   = "staged.json"
	failedMarkerFile = "failed.json"
	preflightTimeout = 5 * time.Second
)

// StagedUpdate describes a verified server binary ready to be swapped in.
type StagedUpdate struct {
	Version       string    `json:"version"`
	SchemaVersion string    `json:"schema_version"`
	SHA256        string    `json:"sha256"`
	Source        string    `json:"source"`
	ReleaseURL    string    `json:"release_url,omitempty"`
	StagedAt      time.Time `json:"staged_at"`
	Dir           string    `json:"-"`
	ExePath       string    `json:"-"`
}

// FailedMarker records a failed update attempt to prevent repeated auto-update loops.
type FailedMarker struct {
	Version  string    `json:"version"`
	FailedAt time.Time `json:"failed_at"`
	Error    string    `json:"error"`
}

// StageRelease downloads, verifies, extracts, and preflight-checks a GitHub Release server archive.
func StageRelease(
	ctx context.Context,
	client *http.Client,
	layout workspace.Layout,
	rel ReleaseInfo,
	currentSchema string,
	run backup.CmdRunner,
	freeBytes func(string) (uint64, error),
	now func() time.Time,
	onProgress func(done, total int64),
) (StagedUpdate, error) {
	if client == nil {
		client = http.DefaultClient
	}
	if now == nil {
		now = time.Now
	}
	if run == nil {
		return StagedUpdate{}, errors.New("thiếu trình chạy lệnh để kiểm tra gói cập nhật")
	}
	if strings.TrimSpace(rel.ServerArchiveURL) == "" ||
		strings.TrimSpace(rel.ChecksumsURL) == "" ||
		strings.TrimSpace(rel.ServerArchiveName) == "" ||
		strings.TrimSpace(rel.ServerVersion) == "" {
		return StagedUpdate{}, fmt.Errorf("%w: thiếu thông tin bản phát hành để tải xuống", ErrInvalidPackage)
	}
	if err := checkStagingFreeSpace(layout.Root, freeBytes); err != nil {
		return StagedUpdate{}, err
	}

	wantHash, err := fetchExpectedChecksum(ctx, client, rel.ChecksumsURL, rel.ServerArchiveName)
	if err != nil {
		return StagedUpdate{}, err
	}

	partPath := filepath.Join(layout.TmpDir, filepath.Base(rel.ServerArchiveName)+".part")
	defer func() { _ = os.Remove(partPath) }()

	if err := provision.DownloadWithSHA256(ctx, client, rel.ServerArchiveURL, partPath, wantHash, onProgress); err != nil {
		if errors.Is(err, provision.ErrChecksumMismatch) {
			return StagedUpdate{}, fmt.Errorf("%w: %s", ErrChecksumMismatch, config.RedactSecrets(err.Error()))
		}
		return StagedUpdate{}, fmt.Errorf("không thể tải gói cập nhật: %s", config.RedactSecrets(err.Error()))
	}

	extractDir, extractedExe, err := extractServerZipToTemp(layout.TmpDir, partPath)
	if extractDir != "" {
		defer func() { _ = os.RemoveAll(extractDir) }()
	}
	if err != nil {
		return StagedUpdate{}, err
	}

	stageDir := filepath.Join(layout.UpdatesDir, sanitizeStageDirName(rel.ServerVersion))
	if err := os.RemoveAll(stageDir); err != nil {
		return StagedUpdate{}, fmt.Errorf("không thể dọn thư mục tạm cập nhật: %s", config.RedactSecrets(err.Error()))
	}
	if err := os.MkdirAll(stageDir, 0o755); err != nil {
		return StagedUpdate{}, fmt.Errorf("không thể tạo thư mục tạm cập nhật: %s", config.RedactSecrets(err.Error()))
	}
	cleanupStage := true
	defer func() {
		if cleanupStage {
			_ = os.RemoveAll(stageDir)
		}
	}()

	exePath := filepath.Join(stageDir, serverExeName)
	if err := moveOrCopyFile(extractedExe, exePath); err != nil {
		return StagedUpdate{}, fmt.Errorf("không thể chuẩn bị %s: %s", serverExeName, config.RedactSecrets(err.Error()))
	}

	st, err := finalizeStagedBinary(ctx, stageDir, exePath, rel.ServerVersion, currentSchema, SourceGitHub, rel.ReleaseURL, now(), run)
	if err != nil {
		return StagedUpdate{}, err
	}
	cleanupStage = false
	return st, nil
}

// StageLocalFile validates, stages, and preflight-checks an offline .zip or .exe update package.
func StageLocalFile(
	ctx context.Context,
	layout workspace.Layout,
	filePath, currentSchema string,
	run backup.CmdRunner,
	freeBytes func(string) (uint64, error),
	now func() time.Time,
) (StagedUpdate, error) {
	if now == nil {
		now = time.Now
	}
	if run == nil {
		return StagedUpdate{}, errors.New("thiếu trình chạy lệnh để kiểm tra gói cập nhật")
	}
	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(filePath)))
	if ext != ".zip" && ext != ".exe" {
		return StagedUpdate{}, fmt.Errorf("%w: chỉ hỗ trợ tệp .zip hoặc .exe", ErrInvalidPackage)
	}
	info, err := os.Stat(filePath)
	if err != nil {
		return StagedUpdate{}, fmt.Errorf("%w: không đọc được tệp cập nhật: %s", ErrInvalidPackage, config.RedactSecrets(err.Error()))
	}
	if !info.Mode().IsRegular() {
		return StagedUpdate{}, fmt.Errorf("%w: đường dẫn đã chọn không phải tệp hợp lệ", ErrInvalidPackage)
	}
	if err := checkStagingFreeSpace(layout.Root, freeBytes); err != nil {
		return StagedUpdate{}, err
	}

	ts := now().UTC()
	stageDir, err := createUniqueLocalStageDir(layout.UpdatesDir, ts)
	if err != nil {
		return StagedUpdate{}, fmt.Errorf("không thể tạo thư mục tạm cập nhật: %s", config.RedactSecrets(err.Error()))
	}
	cleanupStage := true
	defer func() {
		if cleanupStage {
			_ = os.RemoveAll(stageDir)
		}
	}()

	exePath := filepath.Join(stageDir, serverExeName)
	switch ext {
	case ".zip":
		extractDir, extractedExe, err := extractServerZipToTemp(layout.TmpDir, filePath)
		if extractDir != "" {
			defer func() { _ = os.RemoveAll(extractDir) }()
		}
		if err != nil {
			return StagedUpdate{}, err
		}
		if err := moveOrCopyFile(extractedExe, exePath); err != nil {
			return StagedUpdate{}, fmt.Errorf("không thể chuẩn bị %s: %s", serverExeName, config.RedactSecrets(err.Error()))
		}
	case ".exe":
		if err := copyFile(filePath, exePath, 0o755); err != nil {
			return StagedUpdate{}, fmt.Errorf("không thể sao chép %s: %s", serverExeName, config.RedactSecrets(err.Error()))
		}
	}

	st, err := finalizeStagedBinary(ctx, stageDir, exePath, "", currentSchema, SourceLocal, "", ts, run)
	if err != nil {
		return StagedUpdate{}, err
	}
	cleanupStage = false
	return st, nil
}

// VerifyStagedBinary recomputes the SHA-256 digest of st.ExePath and checks it against st.SHA256.
func VerifyStagedBinary(st StagedUpdate) error {
	want := strings.ToLower(strings.TrimSpace(st.SHA256))
	if strings.TrimSpace(st.ExePath) == "" || want == "" {
		return fmt.Errorf("%w: thiếu thông tin tệp đã chuẩn bị", ErrChecksumMismatch)
	}
	got, err := fileSHA256(st.ExePath)
	if err != nil {
		return fmt.Errorf("%w: %s", ErrChecksumMismatch, config.RedactSecrets(err.Error()))
	}
	if got != want {
		return fmt.Errorf("%w: tệp %s đã bị thay đổi", ErrChecksumMismatch, filepath.Base(st.ExePath))
	}
	return nil
}

// LoadBestStaged scans updatesDir for staged.json entries and returns the highest-version valid candidate.
func LoadBestStaged(updatesDir string) (StagedUpdate, bool, error) {
	if strings.TrimSpace(updatesDir) == "" {
		return StagedUpdate{}, false, nil
	}
	entries, err := os.ReadDir(updatesDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return StagedUpdate{}, false, nil
		}
		return StagedUpdate{}, false, fmt.Errorf("không đọc được thư mục cập nhật: %s", config.RedactSecrets(err.Error()))
	}

	var best StagedUpdate
	found := false
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		dir := filepath.Join(updatesDir, entry.Name())
		cand, ok := loadValidStagedDir(dir)
		if !ok {
			continue
		}
		if !found || isBetterStaged(cand, best) {
			best = cand
			found = true
		}
	}
	return best, found, nil
}

// WriteFailedMarker atomically records a failed update marker in updatesDir/failed.json.
func WriteFailedMarker(updatesDir string, m FailedMarker) error {
	m.Error = config.RedactSecrets(m.Error)
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return fmt.Errorf("không thể mã hóa dấu vết lỗi cập nhật: %s", config.RedactSecrets(err.Error()))
	}
	data = append(data, '\n')
	if err := config.WriteFileAtomic(filepath.Join(updatesDir, failedMarkerFile), data, 0o644); err != nil {
		return fmt.Errorf("không thể lưu dấu vết lỗi cập nhật: %s", config.RedactSecrets(err.Error()))
	}
	return nil
}

// ReadFailedMarker reads updatesDir/failed.json and returns false if absent or invalid.
func ReadFailedMarker(updatesDir string) (FailedMarker, bool) {
	if strings.TrimSpace(updatesDir) == "" {
		return FailedMarker{}, false
	}
	data, err := os.ReadFile(filepath.Join(updatesDir, failedMarkerFile))
	if err != nil {
		return FailedMarker{}, false
	}
	var m FailedMarker
	if err := json.Unmarshal(data, &m); err != nil {
		return FailedMarker{}, false
	}
	if strings.TrimSpace(m.Version) == "" {
		return FailedMarker{}, false
	}
	return m, true
}

// ClearFailedMarker removes updatesDir/failed.json, ignoring missing-file errors.
func ClearFailedMarker(updatesDir string) error {
	if strings.TrimSpace(updatesDir) == "" {
		return nil
	}
	err := os.Remove(filepath.Join(updatesDir, failedMarkerFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("không thể xóa dấu vết lỗi cập nhật: %s", config.RedactSecrets(err.Error()))
	}
	return nil
}

// CleanupStaging removes all subdirectories inside updatesDir except keepDir while preserving failed.json.
func CleanupStaging(updatesDir, keepDir string) error {
	if strings.TrimSpace(updatesDir) == "" {
		return nil
	}
	entries, err := os.ReadDir(updatesDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("không thể dọn thư mục cập nhật: %s", config.RedactSecrets(err.Error()))
	}

	keepInfo, keepStatErr := os.Stat(keepDir)
	absKeep := ""
	if strings.TrimSpace(keepDir) != "" {
		absKeep, _ = filepath.Abs(keepDir)
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		subDir := filepath.Join(updatesDir, entry.Name())
		if shouldKeepStageDir(subDir, entry.Name(), keepDir, absKeep, keepInfo, keepStatErr) {
			continue
		}
		if err := os.RemoveAll(subDir); err != nil {
			return fmt.Errorf("không thể xóa thư mục tạm %s: %s", entry.Name(), config.RedactSecrets(err.Error()))
		}
	}
	return nil
}

func checkStagingFreeSpace(root string, freeBytes func(string) (uint64, error)) error {
	if freeBytes == nil {
		freeBytes = workspace.FreeDiskSpace
	}
	free, err := freeBytes(root)
	if err != nil {
		return fmt.Errorf("không kiểm tra được dung lượng đĩa trống: %s", config.RedactSecrets(err.Error()))
	}
	if free < MinStagingFreeBytes {
		return fmt.Errorf("%w: cần tối thiểu %d MB trống", ErrInsufficientSpace, MinStagingFreeBytes/(1024*1024))
	}
	return nil
}

func fetchExpectedChecksum(ctx context.Context, client *http.Client, checksumsURL, archiveName string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, checksumsURL, nil)
	if err != nil {
		return "", fmt.Errorf("không thể tạo yêu cầu tải mã kiểm tra: %s", config.RedactSecrets(err.Error()))
	}
	req.Header.Set("User-Agent", "open-pos-launcher")

	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("không thể tải SHA256SUMS.txt: %s", config.RedactSecrets(err.Error()))
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("tải SHA256SUMS.txt thất bại (HTTP %d)", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxMetadataBytes+1))
	if err != nil {
		return "", fmt.Errorf("không đọc được SHA256SUMS.txt: %s", config.RedactSecrets(err.Error()))
	}
	if len(body) > maxMetadataBytes {
		return "", fmt.Errorf("%w: tệp SHA256SUMS.txt vượt quá giới hạn %d byte", ErrInvalidPackage, maxMetadataBytes)
	}

	sum, err := provision.ParseSHA256Sums(bytes.NewReader(body), archiveName)
	if err != nil {
		return "", fmt.Errorf("%w: %s", ErrInvalidPackage, config.RedactSecrets(err.Error()))
	}
	return sum, nil
}

func extractServerZipToTemp(tmpDir, zipPath string) (string, string, error) {
	if err := os.MkdirAll(tmpDir, 0o755); err != nil {
		return "", "", fmt.Errorf("không thể tạo thư mục tạm giải nén: %s", config.RedactSecrets(err.Error()))
	}
	extractDir, err := os.MkdirTemp(tmpDir, "extract-*")
	if err != nil {
		return "", "", fmt.Errorf("không thể tạo thư mục giải nén: %s", config.RedactSecrets(err.Error()))
	}
	if err := provision.ExtractZipSafe(zipPath, extractDir); err != nil {
		return extractDir, "", fmt.Errorf("%w: %s", ErrInvalidPackage, config.RedactSecrets(err.Error()))
	}
	exePath, err := findServerExeInExtractedDir(extractDir)
	if err != nil {
		return extractDir, "", err
	}
	return extractDir, exePath, nil
}

func findServerExeInExtractedDir(dir string) (string, error) {
	rootExe := filepath.Join(dir, serverExeName)
	if isRegularFile(rootExe) {
		return rootExe, nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", fmt.Errorf("%w: %s", ErrInvalidPackage, config.RedactSecrets(err.Error()))
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		nestedExe := filepath.Join(dir, entry.Name(), serverExeName)
		if isRegularFile(nestedExe) {
			return nestedExe, nil
		}
	}
	return "", fmt.Errorf("%w: không tìm thấy %s trong gói cập nhật", ErrInvalidPackage, serverExeName)
}

func finalizeStagedBinary(
	ctx context.Context,
	stageDir, exePath, expectedVersion, currentSchema, source, releaseURL string,
	stagedAt time.Time,
	run backup.CmdRunner,
) (StagedUpdate, error) {
	vCtx, vCancel := context.WithTimeout(ctx, preflightTimeout)
	defer vCancel()
	vOut, err := run(vCtx, exePath, []string{"--version"}, nil)
	if err != nil {
		return StagedUpdate{}, fmt.Errorf("%w: không kiểm tra được phiên bản %s: %s", ErrInvalidPackage, serverExeName, config.RedactSecrets(err.Error()))
	}
	parsedVer, err := ParseServerVersionOutput(string(vOut))
	if err != nil {
		return StagedUpdate{}, err
	}
	normVer := NormalizeVersion(parsedVer)
	if source == SourceGitHub && normVer != NormalizeVersion(expectedVersion) {
		return StagedUpdate{}, fmt.Errorf("%w: mong đợi %s nhưng nhận được %s", ErrVersionMismatch, NormalizeVersion(expectedVersion), normVer)
	}

	sCtx, sCancel := context.WithTimeout(ctx, preflightTimeout)
	defer sCancel()
	sOut, err := run(sCtx, exePath, []string{"--schema-version"}, nil)
	if err != nil {
		return StagedUpdate{}, fmt.Errorf("%w: không kiểm tra được lược đồ cơ sở dữ liệu: %s", ErrInvalidPackage, config.RedactSecrets(err.Error()))
	}
	candidateSchema := strings.TrimSpace(string(sOut))
	if !backup.ValidSchemaVersion(candidateSchema) {
		return StagedUpdate{}, fmt.Errorf("%w: phiên bản lược đồ cơ sở dữ liệu không hợp lệ: %q", ErrInvalidPackage, config.RedactSecrets(candidateSchema))
	}

	if strings.TrimSpace(currentSchema) != "" {
		cmp, err := backup.CompareSchema(candidateSchema, currentSchema)
		if err != nil {
			return StagedUpdate{}, fmt.Errorf("không thể so sánh lược đồ cơ sở dữ liệu: %s", config.RedactSecrets(err.Error()))
		}
		if cmp < 0 {
			return StagedUpdate{}, fmt.Errorf("%w (%s < %s)", ErrSchemaDowngrade, candidateSchema, currentSchema)
		}
	}

	sum, err := fileSHA256(exePath)
	if err != nil {
		return StagedUpdate{}, fmt.Errorf("không tính được mã SHA-256 của %s: %s", serverExeName, config.RedactSecrets(err.Error()))
	}

	st := StagedUpdate{
		Version:       normVer,
		SchemaVersion: candidateSchema,
		SHA256:        sum,
		Source:        source,
		ReleaseURL:    releaseURL,
		StagedAt:      stagedAt.UTC(),
		Dir:           stageDir,
		ExePath:       exePath,
	}

	metaBytes, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return StagedUpdate{}, fmt.Errorf("không thể mã hóa thông tin gói đã chuẩn bị: %s", config.RedactSecrets(err.Error()))
	}
	metaBytes = append(metaBytes, '\n')
	if err := config.WriteFileAtomic(filepath.Join(stageDir, stagedMetaFile), metaBytes, 0o644); err != nil {
		return StagedUpdate{}, fmt.Errorf("không thể lưu staged.json: %s", config.RedactSecrets(err.Error()))
	}
	return st, nil
}

func loadValidStagedDir(dir string) (StagedUpdate, bool) {
	data, err := os.ReadFile(filepath.Join(dir, stagedMetaFile))
	if err != nil {
		return StagedUpdate{}, false
	}
	var st StagedUpdate
	if err := json.Unmarshal(data, &st); err != nil {
		return StagedUpdate{}, false
	}
	if strings.TrimSpace(st.Version) == "" ||
		strings.TrimSpace(st.SHA256) == "" ||
		!backup.ValidSchemaVersion(st.SchemaVersion) {
		return StagedUpdate{}, false
	}
	exePath := filepath.Join(dir, serverExeName)
	if !isRegularFile(exePath) {
		return StagedUpdate{}, false
	}
	st.Dir = dir
	st.ExePath = exePath
	return st, true
}

func isBetterStaged(cand, best StagedUpdate) bool {
	candSem := IsValidSemver(cand.Version)
	bestSem := IsValidSemver(best.Version)
	switch {
	case candSem && !bestSem:
		return true
	case !candSem && bestSem:
		return false
	case candSem && bestSem:
		cmp, err := CompareSemver(cand.Version, best.Version)
		if err == nil && cmp != 0 {
			return cmp > 0
		}
	}
	if !cand.StagedAt.Equal(best.StagedAt) {
		return cand.StagedAt.After(best.StagedAt)
	}
	return cand.Dir > best.Dir
}

func createUniqueLocalStageDir(updatesDir string, ts time.Time) (string, error) {
	if err := os.MkdirAll(updatesDir, 0o755); err != nil {
		return "", err
	}
	base := "local-" + ts.Format("20060102-150405")
	candidate := filepath.Join(updatesDir, base)
	if err := os.Mkdir(candidate, 0o755); err == nil {
		return candidate, nil
	} else if !os.IsExist(err) {
		return "", err
	}
	for i := 1; i <= 1000; i++ {
		candidate = filepath.Join(updatesDir, fmt.Sprintf("%s-%d", base, i))
		if err := os.Mkdir(candidate, 0o755); err == nil {
			return candidate, nil
		} else if !os.IsExist(err) {
			return "", err
		}
	}
	return "", fmt.Errorf("không thể tạo thư mục tạm duy nhất cho %s", base)
}

func sanitizeStageDirName(version string) string {
	trimmed := strings.TrimSpace(version)
	var b strings.Builder
	b.Grow(len(trimmed))
	for i := 0; i < len(trimmed); i++ {
		c := trimmed[i]
		isSafe := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '.' || c == '_' || c == '-'
		if isSafe {
			b.WriteByte(c)
		} else {
			b.WriteByte('-')
		}
	}
	out := strings.Trim(b.String(), ".-_")
	if out == "" || out == "." || out == ".." {
		return "unknown"
	}
	return out
}

func shouldKeepStageDir(subDir, entryName, keepDir, absKeep string, keepInfo os.FileInfo, keepStatErr error) bool {
	if strings.TrimSpace(keepDir) == "" {
		return false
	}
	if !strings.ContainsAny(keepDir, `/\`) && entryName == keepDir {
		return true
	}
	if keepStatErr == nil {
		if subInfo, err := os.Stat(subDir); err == nil && os.SameFile(keepInfo, subInfo) {
			return true
		}
	}
	absSub, err := filepath.Abs(subDir)
	return err == nil && absKeep != "" && strings.EqualFold(absSub, absKeep)
}

func moveOrCopyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	return copyFile(src, dst, 0o755)
}

func copyFile(src, dst string, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return strings.ToLower(hex.EncodeToString(h.Sum(nil))), nil
}

func isRegularFile(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.Mode().IsRegular()
}
