package app

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/winservice"
)

// stoppingSCM accepts a stop request; the service stays stop-pending until set.
type stoppingSCM struct {
	agentSCM
	state *atomic.Int32
}

func (s stoppingSCM) Query(_ context.Context, name string) (winservice.ServiceInfo, error) {
	return winservice.ServiceInfo{Name: name, Exists: true, State: winservice.ServiceState(s.state.Load())}, nil
}

func (s stoppingSCM) Stop(context.Context, string) error {
	s.state.CompareAndSwap(int32(winservice.StateRunning), int32(winservice.StateStopPending))
	return nil
}

func TestStopAgentWaitsForTheServiceToStop(t *testing.T) {
	r := newLauncherRig(t, writeAgentWorkspace(t, agentConfig()))
	var state atomic.Int32
	state.Store(int32(winservice.StateRunning))
	r.c.svcMode.openSCM = func() (winservice.SCMClient, error) { return stoppingSCM{state: &state}, nil }
	r.open(t)
	r.c.confirmTimeout = 100 * time.Millisecond

	if err := r.c.StopAgent(context.Background()); !errors.Is(err, ErrAgentUnconfirmed) {
		t.Fatalf("still stopping: %v", err)
	}

	r.c.confirmTimeout = 3 * time.Second
	done := make(chan error, 1)
	go func() { done <- r.c.StopAgent(context.Background()) }()
	select {
	case err := <-done:
		t.Fatalf("reported before the service stopped: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	state.Store(int32(winservice.StateStopped))
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestAgentStopClosesTheTunnelBeforeWaiting(t *testing.T) {
	r := newNightRig(t)
	cfg := agentConfig()
	cfg.Update.AutoApply = true
	cfg.Tunnel.Enabled = true
	saveConfig(t, r.layout, cfg)
	r.pg.block = make(chan struct{})
	r.pg.started = make(chan struct{}, 1)
	release := func() { close(r.pg.block) }
	r.start(t)
	<-r.pg.started // an installation the stop has to wait for
	waitForCondition(t, 3*time.Second, "the tunnel", func() bool { return r.tunnel.running.Load() == 1 })

	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = r.a.Stop(ctx)
	}()
	defer func() {
		release()
		<-stopped
	}()

	waitForCondition(t, 2*time.Second, "the tunnel to close", func() bool { return r.tunnel.running.Load() == 0 })
	select {
	case <-stopped:
		t.Fatal("did not wait for the running installation")
	default:
	}
	r.a.c.tunnel.start()
	time.Sleep(100 * time.Millisecond)
	if r.tunnel.running.Load() != 0 {
		t.Fatal("reopened while stopping")
	}
}

func TestTunnelOffIgnoresAnOlderReport(t *testing.T) {
	cfg := agentConfig()
	cfg.Tunnel.Enabled = true
	r := newLauncherRig(t, writeAgentWorkspace(t, cfg))
	r.open(t)
	ctx := context.Background()
	saved := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	r.c.now = func() time.Time { return saved }
	r.c.confirmTimeout = 100 * time.Millisecond

	// The agent once reported exactly these settings, then access went on again.
	if err := r.c.SetTunnelEnabled(ctx, false); !errors.Is(err, ErrAgentUnconfirmed) {
		t.Fatal(err)
	}
	writeStatus(t, r.layout, saved.Add(-time.Millisecond), nil)
	if err := r.c.SetTunnelEnabled(ctx, false); !errors.Is(err, ErrAgentUnconfirmed) {
		t.Fatalf("confirmed by a report from before the save: %v", err)
	}

	// A coarse clock puts the save and the report on the same tick.
	writeStatus(t, r.layout, saved, nil)
	if err := r.c.SetTunnelEnabled(ctx, false); err != nil {
		t.Fatalf("same tick: %v", err)
	}
}

func TestTurningOffDoesNotWaitForTheLaunchersOwnJob(t *testing.T) {
	for name, turnOff := range map[string]func(c *Coordinator) error{
		"internet": func(c *Coordinator) error { return c.SetTunnelEnabled(context.Background(), false) },
		"staff":    func(c *Coordinator) error { return c.SetTunnelExposeStaff(context.Background(), false) },
		"forget":   func(c *Coordinator) error { return c.ClearTunnelCredentials(context.Background()) },
	} {
		t.Run(name, func(t *testing.T) {
			cfg := agentConfig()
			cfg.Tunnel.Enabled, cfg.Tunnel.ExposeStaff = true, true
			r := newLauncherRig(t, writeAgentWorkspace(t, cfg))
			r.open(t)
			r.c.confirmTimeout = 100 * time.Millisecond
			if err := r.c.acquireOps(context.Background()); err != nil { // a restore, say
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() { done <- turnOff(r.c) }()

			var err error
			select {
			case err = <-done:
				r.c.releaseOps()
			case <-time.After(2 * time.Second):
				r.c.releaseOps()
				<-done
				t.Fatal("waited for the long job")
			}
			if !errors.Is(err, ErrOffNotSaved) || !errors.Is(err, ErrAgentUnconfirmed) {
				t.Fatalf("err = %v", err)
			}
		})
	}
}
