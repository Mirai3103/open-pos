package app

import (
	"context"
	"os/exec"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
)

// hiddenCmdRunner runs a child process without a console window and returns combined output.
func hiddenCmdRunner(ctx context.Context, name string, args []string, env []string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	supervisor.HideConsoleWindow(cmd)
	if len(env) > 0 {
		cmd.Env = env
	}
	return cmd.CombinedOutput()
}
