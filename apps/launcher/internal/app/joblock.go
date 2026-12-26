package app

import (
	"errors"
	"fmt"
	"log/slog"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/filelock"
)

// jobBusyError reports a job held by another process. kind is the busy error of
// the area that was refused.
type jobBusyError struct{ kind error }

func (e jobBusyError) Error() string {
	return "đang có tác vụ chạy nền trên máy này, vui lòng thử lại sau ít phút"
}

func (e jobBusyError) Unwrap() error { return e.kind }

// lockShared takes a lock shared with the background agent (ADR-084). busy is
// what the caller reports when the other process holds it. release may be called
// more than once.
func lockShared(path string, busy error) (release func(), err error) {
	lock, err := filelock.TryLock(path)
	if errors.Is(err, filelock.ErrHeld) {
		return nil, jobBusyError{busy}
	}
	if err != nil {
		return nil, fmt.Errorf("không khóa được tác vụ: %s", config.RedactSecrets(err.Error()))
	}
	return func() {
		if err := lock.Unlock(); err != nil {
			slog.Warn("không mở được khóa tác vụ", "error", err)
		}
	}, nil
}
