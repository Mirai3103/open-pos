package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
)

// How long WriteFileAtomic keeps trying while another process has the target
// open, and how long it pauses between attempts.
const (
	replaceTimeout = time.Second
	replacePause   = 20 * time.Millisecond
)

// WriteFileAtomic writes data to a temp file in the same directory, syncs it,
// and atomically renames it over path.
func WriteFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("mkdir %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return fmt.Errorf("create temp in %s: %w", dir, err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod temp: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync temp: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp: %w", err)
	}
	if err := replaceFile(tmpName, path); err != nil {
		return fmt.Errorf("rename %s -> %s: %w", tmpName, path, err)
	}
	cleanup = false
	return nil
}

// replaceFile renames src over dst. Windows refuses while any process has dst
// open, such as an antivirus scan or a reader of the same settings, so a
// refused rename is retried for a moment before it counts as a failure.
func replaceFile(src, dst string) error {
	deadline := time.Now().Add(replaceTimeout)
	for {
		err := os.Rename(src, dst)
		if err == nil || !isFileInUse(err) || time.Now().After(deadline) {
			return err
		}
		time.Sleep(replacePause)
	}
}

func isFileInUse(err error) bool {
	const (
		accessDenied     = syscall.Errno(5)
		sharingViolation = syscall.Errno(32)
	)
	return runtime.GOOS == "windows" &&
		(errors.Is(err, accessDenied) || errors.Is(err, sharingViolation))
}
