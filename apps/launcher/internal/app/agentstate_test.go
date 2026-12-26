package app

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/agentstatus"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/winservice"
)

func TestNewerCheckKeepsTheAgentsJobState(t *testing.T) {
	r := newLauncherRig(t, writeAgentWorkspace(t, agentConfig()))
	r.open(t)
	now := time.Now()
	writeStatus(t, r.layout, now, func(f *agentstatus.File) {
		f.Update.LastCheckedAt = now.Add(-time.Hour)
		f.Update.LatestServerVersion = "v1.2.0"
		f.Update.Staging, f.Update.Applying, f.Update.WaitingForShift = true, true, true
	})
	// The user just pressed "check for updates".
	r.c.updater.update(func(st *UpdateStatus) {
		st.LastCheckedAt, st.LatestServerVersion, st.ServerUpdateAvailable = now, "v1.3.0", true
	})

	st := r.c.UpdateStatus()

	if !st.Staging || !st.Applying || !st.WaitingForShift {
		t.Fatalf("agent's job hidden: %+v", st)
	}
	if st.LatestServerVersion != "v1.3.0" || !st.ServerUpdateAvailable || !st.LastCheckedAt.Equal(now) {
		t.Fatalf("newer release facts lost: %+v", st)
	}
	if err := r.c.checkServiceModeSwitchIdle(); err == nil {
		t.Fatal("service mode switch allowed during the agent's installation")
	}
}

func TestSubscribersHearThatAStaleAgentStopped(t *testing.T) {
	r := newLauncherRig(t, writeAgentWorkspace(t, agentConfig()))
	var state atomic.Int32
	state.Store(int32(winservice.StateRunning))
	r.c.svcMode.openSCM = func() (winservice.SCMClient, error) { return stoppingSCM{state: &state}, nil }
	writeStatus(t, r.layout, time.Now().Add(-time.Minute), nil) // hung
	var notified atomic.Int32
	r.c.Subscribe(func() { notified.Add(1) })
	r.open(t)
	time.Sleep(100 * time.Millisecond)
	if r.c.BackgroundStatus().Mode != BackgroundAgent {
		t.Fatal("expected a running agent that does not answer")
	}
	before := notified.Load()

	state.Store(int32(winservice.StateStopped))

	waitForCondition(t, 2*time.Second, "the refresh", func() bool { return notified.Load() > before })
}
