//go:build !windows

package uninstall

// ScheduleSelfDelete is a no-op on non-Windows platforms.
func ScheduleSelfDelete(_ string, _ string) error { return nil }
