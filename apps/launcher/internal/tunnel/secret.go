package tunnel

import (
	"errors"
	"fmt"
	"os"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
)

// ErrTokenUnreadable means the token was saved by another Windows account or
// machine, or the file is damaged.
var ErrTokenUnreadable = errors.New("không đọc được token Cloudflare đã lưu")

// SaveToken stores the token encrypted for the current Windows account.
func SaveToken(path, token string) error {
	sealed, err := protect([]byte(token))
	if err != nil {
		return fmt.Errorf("mã hóa token: %w", err)
	}
	return config.WriteFileAtomic(path, sealed, 0o600)
}

// LoadToken reports ok when a token file exists, even if it cannot be read.
func LoadToken(path string) (token string, ok bool, err error) {
	sealed, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", true, fmt.Errorf("%w: %v", ErrTokenUnreadable, err)
	}
	if len(sealed) == 0 {
		return "", true, ErrTokenUnreadable
	}
	raw, err := unprotect(sealed)
	if err != nil || len(raw) == 0 {
		return "", true, fmt.Errorf("%w: %v", ErrTokenUnreadable, err)
	}
	return string(raw), true, nil
}

func DeleteToken(path string) error { return removeIfExists(path) }

func removeIfExists(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
