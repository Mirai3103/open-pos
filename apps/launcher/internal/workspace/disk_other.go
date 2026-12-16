//go:build !windows

package workspace

func freeDiskSpace(_ string) (uint64, error) {
	return 10 * 1024 * 1024 * 1024, nil
}
