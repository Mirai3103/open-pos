//go:build !windows

package provision

import "os/exec"

func hideConsoleWindow(*exec.Cmd) {}
