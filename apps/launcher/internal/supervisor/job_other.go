//go:build !windows

package supervisor

import "os/exec"

type processJob struct{}

func newKillOnCloseJob() (*processJob, error) { return &processJob{}, nil }
func (j *processJob) AssignPID(int) error     { return nil }
func (j *processJob) Close() error            { return nil }
func HideConsoleWindow(*exec.Cmd)             {}
func isPIDAlive(pid int) bool                 { return pid > 0 }
