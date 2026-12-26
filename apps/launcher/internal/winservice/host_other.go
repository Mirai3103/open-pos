//go:build !windows

package winservice

func runPlatformServiceHost(string, string, func(string) ManagedProcess) error {
	return ErrUnsupportedPlatform
}
