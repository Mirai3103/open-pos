//go:build !windows

package winservice

func IsSupported() bool { return false }

func OpenSCMReadControl() (SCMClient, error) { return nil, ErrUnsupportedPlatform }

func OpenSCMAdmin() (SCMClient, error) { return nil, ErrUnsupportedPlatform }
