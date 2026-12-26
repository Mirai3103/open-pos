package uninstall

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/brand"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

// Options controls what data the uninstall operation removes.
type Options struct {
	DeleteAllData bool
}

// CleanReport summarizes what CleanWorkspace deleted inside <DataDir>.
type CleanReport struct {
	RemovedPaths []string
	RemovedRoot  bool
}

// Result is returned by Coordinator.Uninstall after host and workspace cleanup.
type Result struct {
	DataDir        string
	DeletedAllData bool
	RemovedRoot    bool
	Warnings       []string
}

var (
	removeRetryCount = 20
	removeRetryDelay = 100 * time.Millisecond
	removeAllFn      = os.RemoveAll
)

// ValidateWorkspaceRoot ensures layout.Root is a legitimate Launcher workspace
// and never a filesystem root, OS system folder, or user home directory.
func ValidateWorkspaceRoot(layout workspace.Layout) error {
	root := strings.TrimSpace(layout.Root)
	if root == "" {
		return fmt.Errorf("chưa có thư mục dữ liệu để gỡ cài đặt")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return fmt.Errorf("đường dẫn thư mục dữ liệu không hợp lệ: %w", err)
	}
	clean := filepath.Clean(abs)
	if filepath.Dir(clean) == clean {
		return fmt.Errorf("không thể gỡ cài đặt trên thư mục gốc của ổ đĩa (%s)", clean)
	}
	if isProtectedSystemPath(clean) {
		return fmt.Errorf("không thể gỡ cài đặt trên thư mục hệ thống (%s)", clean)
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if strings.EqualFold(clean, filepath.Clean(home)) {
			return fmt.Errorf("không thể gỡ cài đặt trên thư mục cá nhân (%s)", clean)
		}
	}

	if !hasLauncherMarker(layout) {
		return fmt.Errorf("thư mục %s không chứa dấu vết cài đặt %s hợp lệ", clean, brand.Current().AppName)
	}
	return nil
}

func isProtectedSystemPath(clean string) bool {
	normalize := func(p string) string {
		trimmed := strings.TrimSpace(p)
		if trimmed == "" {
			return ""
		}
		return strings.ToLower(strings.TrimRight(filepath.Clean(trimmed), `\/`))
	}
	lower := normalize(clean)
	protected := []string{
		`c:\windows`,
		`c:\program files`,
		`c:\program files (x86)`,
		`c:\programdata`,
		`c:\users`,
	}
	for _, envKey := range []string{"SystemRoot", "ProgramFiles", "ProgramFiles(x86)", "ProgramData"} {
		if v := normalize(os.Getenv(envKey)); v != "" {
			protected = append(protected, v)
		}
	}
	if sd := strings.TrimRight(strings.TrimSpace(os.Getenv("SystemDrive")), `\/`); sd != "" {
		if v := normalize(filepath.Join(sd+string(os.PathSeparator), "Users")); v != "" {
			protected = append(protected, v)
		}
	}
	for _, p := range protected {
		if lower == p {
			return true
		}
	}
	return false
}

func hasLauncherMarker(layout workspace.Layout) bool {
	markers := []string{
		layout.ConfigFile,
		layout.RuntimeDir,
		layout.DataDir,
		layout.BackupsDir,
		layout.LogsDir,
	}
	if strings.TrimSpace(layout.PGDataDir) != "" {
		markers = append(markers, filepath.Join(layout.PGDataDir, "PG_VERSION"))
	}
	for _, p := range markers {
		if strings.TrimSpace(p) == "" {
			continue
		}
		if _, err := os.Stat(p); err == nil {
			return true
		}
	}
	return false
}

// CleanWorkspace removes only explicit Launcher-managed entries inside layout.Root.
// When opts.DeleteAllData is false, runtime binaries and logs are removed while
// data/, backups/, launcher.json, and runtime/server/.env are preserved.
// When opts.DeleteAllData is true, all managed entries are removed and layout.Root
// itself is removed only if empty.
func CleanWorkspace(layout workspace.Layout, opts Options) (CleanReport, error) {
	if err := ValidateWorkspaceRoot(layout); err != nil {
		return CleanReport{}, err
	}

	var targets []string
	if opts.DeleteAllData {
		targets = []string{
			layout.RuntimeDir,
			layout.DataDir,
			layout.BackupsDir,
			layout.LogsDir,
			layout.ConfigFile,
		}
	} else {
		targets = []string{
			layout.PostgresDir,
			layout.ServerExe,
			layout.ServerPrevExe,
			layout.TmpDir,
			layout.UpdateJournalFile,
			layout.TunnelDir,
			layout.AgentDir,
			layout.LogsDir,
		}
	}

	var rep CleanReport
	for _, target := range targets {
		if strings.TrimSpace(target) == "" {
			continue
		}
		existed, err := removePathWithRetry(target)
		if err != nil {
			return rep, fmt.Errorf("không thể xóa %s (hãy đóng các cửa sổ/ứng dụng đang mở thư mục dữ liệu rồi thử lại): %w", target, err)
		}
		if existed {
			rep.RemovedPaths = append(rep.RemovedPaths, target)
		}
	}

	if opts.DeleteAllData {
		if err := os.Remove(layout.Root); err == nil {
			rep.RemovedRoot = true
		} else if errors.Is(err, os.ErrNotExist) {
			rep.RemovedRoot = true
		}
	}
	return rep, nil
}

func removePathWithRetry(path string) (existed bool, err error) {
	if _, statErr := os.Lstat(path); errors.Is(statErr, os.ErrNotExist) {
		return false, nil
	}
	attempts := removeRetryCount
	if attempts < 1 {
		attempts = 1
	}
	var lastErr error
	for i := 0; i < attempts; i++ {
		lastErr = removeAllFn(path)
		if lastErr == nil {
			return true, nil
		}
		if _, statErr := os.Lstat(path); errors.Is(statErr, os.ErrNotExist) {
			return true, nil
		}
		if i+1 < attempts && removeRetryDelay > 0 {
			time.Sleep(removeRetryDelay)
		}
	}
	return true, lastErr
}
