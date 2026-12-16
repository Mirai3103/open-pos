//go:build !windows

package winservice

func runPlatformServiceHost(string, string) error { return ErrUnsupportedPlatform }
