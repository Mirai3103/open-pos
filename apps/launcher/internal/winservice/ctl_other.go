//go:build !windows

package winservice

import "context"

func RunElevatedCtl(context.Context, string, CtlRequest) (CtlResult, error) {
	return CtlResult{}, ErrUnsupportedPlatform
}
