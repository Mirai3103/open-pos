//go:build windows

package supervisor

import (
	"os"
	"testing"
)

func TestProcessJob_AssignPIDRejectsInvalidAndClosed(t *testing.T) {
	job, err := newKillOnCloseJob()
	if err != nil {
		t.Fatalf("newKillOnCloseJob() error = %v", err)
	}
	if err := job.AssignPID(0); err == nil {
		t.Fatal("AssignPID(0) must return an error")
	}
	if err := job.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if err := job.AssignPID(os.Getpid()); err == nil {
		t.Fatal("AssignPID after Close must return an error")
	}
	if err := job.Close(); err != nil {
		t.Fatalf("second Close() error = %v", err)
	}
	zero := &processJob{}
	if err := zero.AssignPID(os.Getpid()); err == nil {
		t.Fatal("AssignPID with zero handle must return an error")
	}
	var nilJob *processJob
	if err := nilJob.AssignPID(os.Getpid()); err == nil {
		t.Fatal("AssignPID on nil job must return an error")
	}
}
