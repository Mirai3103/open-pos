//go:build !windows

package supervisor

import (
	"fmt"
	"os/exec"
	"sync"
)

type processJob struct {
	mu     sync.Mutex
	closed bool
}

func newKillOnCloseJob() (*processJob, error) { return &processJob{}, nil }

func (j *processJob) AssignPID(pid int) error {
	if j == nil {
		return fmt.Errorf("process job is not initialized")
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.closed {
		return fmt.Errorf("process job is closed")
	}
	if pid <= 0 {
		return fmt.Errorf("invalid process id %d", pid)
	}
	return nil
}

func (j *processJob) Close() error {
	if j == nil {
		return nil
	}
	j.mu.Lock()
	j.closed = true
	j.mu.Unlock()
	return nil
}

func HideConsoleWindow(*exec.Cmd) {}
func isPIDAlive(pid int) bool     { return pid > 0 }
