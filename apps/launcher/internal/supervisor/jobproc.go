package supervisor

import (
	"fmt"
	"os/exec"
)

// StartInJob starts cmd without a console window inside its own
// kill-on-close job, so it can never outlive the launcher. closeJob kills the
// process tree; the caller still owns cmd.Wait.
func StartInJob(cmd *exec.Cmd) (closeJob func() error, err error) {
	job, err := newKillOnCloseJob()
	if err != nil {
		return nil, err
	}
	HideConsoleWindow(cmd)
	if err := cmd.Start(); err != nil {
		_ = job.Close()
		return nil, err
	}
	if err := job.AssignPID(cmd.Process.Pid); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		_ = job.Close()
		return nil, fmt.Errorf("gán tiến trình vào job object: %w", err)
	}
	return job.Close, nil
}
