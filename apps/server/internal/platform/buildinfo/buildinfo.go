package buildinfo

import "fmt"

// Injected at build time via -ldflags "-X .../buildinfo.<Field>=...".
var (
	Version               = "dev"
	Commit                = "unknown"
	BuildTime             = "unknown"
	DefaultStoreName      = "The MAY Coffee"
	DefaultTransferPrefix = "MAY"
)

// Summary returns the human-readable single-line build identity for CLI --version.
func Summary() string {
	return fmt.Sprintf("open-pos %s (commit %s, built %s)", Version, Commit, BuildTime)
}
