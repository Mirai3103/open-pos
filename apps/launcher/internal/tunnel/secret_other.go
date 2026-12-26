//go:build !windows

package tunnel

import "errors"

var errWindowsOnly = errors.New("chỉ hỗ trợ Windows")

func protect([]byte, Scope) ([]byte, error) { return nil, errWindowsOnly }
func unprotect([]byte) ([]byte, error)      { return nil, errWindowsOnly }
