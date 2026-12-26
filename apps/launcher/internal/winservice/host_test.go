package winservice

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type fakeManagedProc struct {
	startErr      error
	startDeadline time.Time
	stopDelay     time.Duration
	exitCh        chan error
	stopped       bool
}

func (f *fakeManagedProc) Start(ctx context.Context) (<-chan error, error) {
	if dl, ok := ctx.Deadline(); ok {
		f.startDeadline = dl
	}
	if f.startErr != nil {
		return nil, f.startErr
	}
	return f.exitCh, nil
}

func (f *fakeManagedProc) Stop(context.Context) error {
	if f.stopDelay > 0 {
		time.Sleep(f.stopDelay)
	}
	f.stopped = true
	return nil
}

func TestRunHostStateMachine_NormalStopAndHeartbeat(t *testing.T) {
	proc := &fakeManagedProc{
		exitCh:    make(chan error, 1),
		stopDelay: 45 * time.Millisecond,
	}
	cmds := make(chan HostCommand, 1)
	statuses := make(chan HostStatus, 32)

	done := make(chan struct{})
	var specEC bool
	var code uint32
	go func() {
		specEC, code = RunHostStateMachine(proc, cmds, statuses, 15*time.Millisecond)
		close(done)
	}()

	// Wait for Running status.
	gotRunning := false
	for !gotRunning {
		st := <-statuses
		if st.State == StateRunning {
			gotRunning = true
		}
	}

	cmds <- HostCmdShutdown
	<-done

	if specEC || code != 0 {
		t.Fatalf("expected clean exit (false, 0), got (%v, %d)", specEC, code)
	}
	if !proc.stopped {
		t.Fatal("expected proc.Stop called")
	}

	stopPendingCount := 0
	for len(statuses) > 0 {
		if (<-statuses).State == StateStopPending {
			stopPendingCount++
		}
	}
	if stopPendingCount < 2 {
		t.Fatalf("expected StopPending heartbeats during slow stop, got %d", stopPendingCount)
	}
}

func TestRunHostStateMachine_UnexpectedChildExitSignalsSCMRecovery(t *testing.T) {
	proc := &fakeManagedProc{exitCh: make(chan error, 1)}
	cmds := make(chan HostCommand, 1)
	statuses := make(chan HostStatus, 16)

	done := make(chan struct{})
	var specEC bool
	var code uint32
	go func() {
		specEC, code = RunHostStateMachine(proc, cmds, statuses, 20*time.Millisecond)
		close(done)
	}()

	for (<-statuses).State != StateRunning {
	}
	proc.exitCh <- errors.New("boom")
	<-done

	if !specEC || code != 1 {
		t.Fatalf("expected abnormal SCM exit (true, 1), got (%v, %d)", specEC, code)
	}
}

func TestRunHostStateMachine_StartErrorReturnsAbnormalExit(t *testing.T) {
	proc := &fakeManagedProc{startErr: errors.New("start failed")}
	cmds := make(chan HostCommand, 1)
	statuses := make(chan HostStatus, 16)

	specEC, code := RunHostStateMachine(proc, cmds, statuses, 20*time.Millisecond)
	if !specEC || code != 1 {
		t.Fatalf("expected abnormal SCM exit (true, 1) on start error, got (%v, %d)", specEC, code)
	}

	var got []ServiceState
	for len(statuses) > 0 {
		got = append(got, (<-statuses).State)
	}
	if len(got) < 2 || got[0] != StateStartPending || got[len(got)-1] != StateStopped {
		t.Fatalf("unexpected state sequence on start failure: %v", got)
	}
	if remaining := time.Until(proc.startDeadline); remaining < 60*time.Second || remaining > 66*time.Second {
		t.Fatalf("expected ~65s startup context budget, got remaining %v", remaining)
	}
}

func TestRunHostCLI(t *testing.T) {
	nonMatching := [][]string{
		nil,
		{"--help"},
		{"--service-ctl=install", "--data-dir", `C:\pos`},
	}
	for _, args := range nonMatching {
		handled, code := RunHostCLI(args, nil)
		if handled || code != 0 {
			t.Fatalf("RunHostCLI(%v) = (%v, %d), want (false, 0)", args, handled, code)
		}
	}

	invalid := [][]string{
		{"--service-host", "--unknown-flag"},
		{"--service-host=false", "--role=postgres", "--data-dir", `C:\pos`},
	}
	for _, args := range invalid {
		handled, code := RunHostCLI(args, nil)
		if !handled || code != 2 {
			t.Fatalf("RunHostCLI(%v) = (%v, %d), want (true, 2)", args, handled, code)
		}
	}
}

func TestRotatingFileWriter_RotationAndClose(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "logs", "server.log")

	w, err := newRotatingFileWriter(logPath, 10, 2)
	if err != nil {
		t.Fatalf("newRotatingFileWriter: %v", err)
	}

	writes := []string{"123456\n", "abcdef\n", "ghijkl\n", "mnopqr\n"}
	for _, msg := range writes {
		n, err := w.Write([]byte(msg))
		if err != nil {
			t.Fatalf("Write(%q): %v", msg, err)
		}
		if n != len(msg) {
			t.Fatalf("Write(%q) wrote %d bytes, want %d", msg, n, len(msg))
		}
	}

	if err := w.Close(); err != nil {
		t.Fatalf("Close(): %v", err)
	}
	// Idempotent second close.
	if err := w.Close(); err != nil {
		t.Fatalf("second Close(): %v", err)
	}

	wantContents := map[string]string{
		logPath:        "mnopqr\n",
		logPath + ".1": "ghijkl\n",
		logPath + ".2": "abcdef\n",
	}
	for p, want := range wantContents {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("ReadFile(%s): %v", p, err)
		}
		if string(raw) != want {
			t.Fatalf("%s content = %q, want %q", p, string(raw), want)
		}
	}
	if _, err := os.Stat(logPath + ".3"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected %s to not exist, got err=%v", logPath+".3", err)
	}

	// Verify file handle was released by removing the active log file.
	if err := os.Remove(logPath); err != nil {
		t.Fatalf("expected active log file handle to be released after Close, Remove failed: %v", err)
	}

	// Verify Write after Close fails with os.ErrClosed and does not reopen the file.
	if n, err := w.Write([]byte("after-close\n")); !errors.Is(err, os.ErrClosed) || n != 0 {
		t.Fatalf("Write after Close = (%d, %v), want (0, os.ErrClosed)", n, err)
	}
	if _, err := os.Stat(logPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected %s to remain absent after Write on closed writer, got err=%v", logPath, err)
	}
}
