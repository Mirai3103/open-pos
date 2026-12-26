package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
)

type managerRunnerFake struct {
	calls  []managerCommand
	result managerResult
	err    error
}

func (f *managerRunnerFake) run(_ context.Context, cmd managerCommand) (managerResult, error) {
	f.calls = append(f.calls, cmd)
	return f.result, f.err
}

func newManagerPINCoordinator(t *testing.T, snap supervisor.SystemSnapshot) (*Coordinator, *fakeServiceManager, *managerRunnerFake) {
	t.Helper()
	c, _, svc := newCoordinatorWithFake(t, snap)
	runner := &managerRunnerFake{}
	c.runManagerCommand = runner.run
	return c, svc, runner
}

func TestResetManagerPINSendsPINOnlyOnStdin(t *testing.T) {
	c, _, runner := newManagerPINCoordinator(t, healthySnap)
	layout := c.Layout()

	if err := c.ResetManagerPIN(context.Background(), "manager-id", "482915"); err != nil {
		t.Fatal(err)
	}

	if len(runner.calls) != 1 {
		t.Fatalf("calls = %d", len(runner.calls))
	}
	cmd := runner.calls[0]
	if !slices.Equal(cmd.Args, []string{"--reset-manager-pin"}) {
		t.Fatalf("args = %q", cmd.Args)
	}
	if cmd.Exe != layout.ServerExe || cmd.Dir != layout.ServerDir {
		t.Fatalf("exe=%q dir=%q", cmd.Exe, cmd.Dir)
	}
	if strings.Contains(strings.Join(cmd.Env, "\n"), "482915") {
		t.Fatal("PIN reached the environment")
	}
	if got := string(cmd.Stdin); got != `{"staff_id":"manager-id","pin":"482915"}` {
		t.Fatalf("stdin = %s", got)
	}
}

func TestListManagersReadsTheServerOutput(t *testing.T) {
	c, _, runner := newManagerPINCoordinator(t, healthySnap)
	runner.result.Stdout = []byte(`[{"id":"a","display_name":"Lan","login_code":"LAN"}]` + "\n")

	got, err := c.ListManagers(context.Background())

	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, []Manager{{ID: "a", DisplayName: "Lan", LoginCode: "LAN"}}) {
		t.Fatalf("managers = %+v", got)
	}
	if !slices.Equal(runner.calls[0].Args, []string{"--list-managers"}) {
		t.Fatalf("args = %q", runner.calls[0].Args)
	}
}

func TestManagerCommandsOldServer(t *testing.T) {
	c, _, runner := newManagerPINCoordinator(t, healthySnap)
	runner.result = managerResult{ExitCode: 2, Stderr: []byte("flag provided but not defined: -list-managers")}

	if _, err := c.ListManagers(context.Background()); !errors.Is(err, ErrServerTooOld) {
		t.Fatalf("list: %v", err)
	}
	if err := c.ResetManagerPIN(context.Background(), "a", "482915"); !errors.Is(err, ErrServerTooOld) {
		t.Fatalf("reset: %v", err)
	}
}

func TestResetManagerPINStartsPostgres(t *testing.T) {
	c, svc, runner := newManagerPINCoordinator(t, supervisor.SystemSnapshot{})

	if err := c.ResetManagerPIN(context.Background(), "a", "482915"); err != nil {
		t.Fatal(err)
	}

	if order := svc.snapshotOrder(); !slices.Equal(order, []string{"start"}) || len(runner.calls) != 1 {
		t.Fatalf("service calls %v, commands %d", order, len(runner.calls))
	}
}

func TestResetManagerPINErrorHidesPIN(t *testing.T) {
	c, _, runner := newManagerPINCoordinator(t, healthySnap)
	runner.result = managerResult{ExitCode: 1, Stderr: []byte("could not store 482915 for this Manager\n")}

	err := c.ResetManagerPIN(context.Background(), "a", "482915")

	if err == nil || !strings.Contains(err.Error(), "could not store") || strings.Contains(err.Error(), "482915") {
		t.Fatalf("error = %v", err)
	}
}
