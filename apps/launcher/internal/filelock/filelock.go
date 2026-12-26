// Package filelock holds advisory locks that separate processes can see. The
// operating system releases a lock when its owner exits or crashes.
package filelock

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// ErrHeld means another owner holds the lock.
var ErrHeld = errors.New("lock is held by another owner")

// Lock is a held file lock. The file stays on disk after release: deleting it
// could let two owners lock two different files of the same name.
type Lock struct{ file *os.File }

// TryLock takes the lock on path without waiting, creating the file if needed.
func TryLock(path string) (*Lock, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("create lock directory: %w", err)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, fmt.Errorf("open lock file: %w", err)
	}
	if err := lockFile(f); err != nil {
		_ = f.Close()
		return nil, err
	}
	return &Lock{file: f}, nil
}

// Unlock releases the lock. A second call does nothing.
func (l *Lock) Unlock() error {
	if l == nil || l.file == nil {
		return nil
	}
	f := l.file
	l.file = nil
	return errors.Join(unlockFile(f), f.Close())
}
