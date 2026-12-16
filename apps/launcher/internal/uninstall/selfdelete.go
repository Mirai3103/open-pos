package uninstall

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// IsDevExecutable reports whether exePath looks like a temporary `go run` or
// `go test` binary that should never be self-deleted.
func IsDevExecutable(exePath string) bool {
	trimmed := strings.TrimSpace(exePath)
	if trimmed == "" {
		return true
	}
	clean := filepath.Clean(trimmed)
	lower := strings.ToLower(clean)
	base := strings.ToLower(filepath.Base(clean))
	if strings.HasSuffix(base, ".test.exe") || strings.HasSuffix(base, ".test") {
		return true
	}
	if strings.Contains(lower, "go-build") {
		return true
	}
	tempDir := strings.ToLower(filepath.Clean(os.TempDir()))
	if tempDir != "" {
		prefix := tempDir + string(os.PathSeparator)
		if strings.HasPrefix(lower, prefix) || lower == tempDir {
			return true
		}
	}
	return false
}

// ResolveEmptyDirTarget returns the DataDir path that the post-exit helper
// should attempt to remove (non-recursively, only if empty) after deleting
// exePath. This applies only when DeleteAllData is true, the root was not
// already removed in-process, and exePath resides directly inside DataDir
// (portable sibling layout).
func ResolveEmptyDirTarget(exePath string, res Result) string {
	if !res.DeletedAllData || res.RemovedRoot {
		return ""
	}
	if strings.TrimSpace(exePath) == "" || strings.TrimSpace(res.DataDir) == "" {
		return ""
	}
	exeDir := filepath.Clean(filepath.Dir(exePath))
	dataDir := filepath.Clean(res.DataDir)
	if !strings.EqualFold(exeDir, dataDir) {
		return ""
	}
	return dataDir
}

func buildSelfDeleteEnv(base []string, pid int, exePath, emptyDir string) []string {
	out := make([]string, 0, len(base)+3)
	for _, kv := range base {
		upper := strings.ToUpper(kv)
		if strings.HasPrefix(upper, "OPENPOS_UNINSTALL_PID=") ||
			strings.HasPrefix(upper, "OPENPOS_UNINSTALL_EXE=") ||
			strings.HasPrefix(upper, "OPENPOS_UNINSTALL_DIR=") {
			continue
		}
		out = append(out, kv)
	}
	out = append(out,
		"OPENPOS_UNINSTALL_PID="+strconv.Itoa(pid),
		"OPENPOS_UNINSTALL_EXE="+filepath.Clean(exePath),
	)
	if strings.TrimSpace(emptyDir) != "" {
		out = append(out, "OPENPOS_UNINSTALL_DIR="+filepath.Clean(emptyDir))
	}
	return out
}
