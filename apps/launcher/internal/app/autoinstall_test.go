package app

import (
	"context"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/backup"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/updater"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/winservice"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

func at(hour, minute int) time.Time {
	return time.Date(2026, 12, 16, hour, minute, 0, 0, time.Local)
}

func TestShouldAutoInstall(t *testing.T) {
	ready := autoInstallInput{
		Now: at(3, 30), Enabled: true, StagedNewer: true, ServerHealthy: true, ShiftKnown: true,
	}
	cases := []struct {
		name string
		edit func(*autoInstallInput)
		want bool
	}{
		{"ready", func(*autoInstallInput) {}, true},
		{"02:59", func(in *autoInstallInput) { in.Now = at(2, 59) }, false},
		{"03:00", func(in *autoInstallInput) { in.Now = at(3, 0) }, true},
		{"04:59", func(in *autoInstallInput) { in.Now = at(4, 59) }, true},
		{"05:00", func(in *autoInstallInput) { in.Now = at(5, 0) }, false},
		{"off", func(in *autoInstallInput) { in.Enabled = false }, false},
		{"nothing newer", func(in *autoInstallInput) { in.StagedNewer = false }, false},
		{"failed before", func(in *autoInstallInput) { in.PreviouslyFailed = true }, false},
		{"server not healthy", func(in *autoInstallInput) { in.ServerHealthy = false }, false},
		{"shift unreadable", func(in *autoInstallInput) { in.ShiftKnown = false }, false},
		{"shift open", func(in *autoInstallInput) { in.ShiftOpen = true }, false},
	}
	for _, tc := range cases {
		in := ready
		tc.edit(&in)
		got, reason := shouldAutoInstall(in)
		if got != tc.want || (!got && reason == "") {
			t.Errorf("%s: got %v %q", tc.name, got, reason)
		}
	}
}

// shiftPG answers the open Shift query.
type shiftPG struct {
	*updateFakePG
	open    atomic.Bool
	closing atomic.Bool // the only active Shift is being counted
	onDump  func()
}

func (p *shiftPG) Dump(ctx context.Context, db, out string) error {
	if p.onDump != nil {
		p.onDump()
	}
	return p.updateFakePG.Dump(ctx, db, out)
}

func (p *shiftPG) QueryScalar(ctx context.Context, db, sql string) (string, error) {
	if strings.Contains(sql, "sales_shifts") {
		if p.open.Load() || p.closing.Load() && strings.Contains(sql, "'CLOSING'") {
			return "t\n", nil
		}
		return "f\n", nil
	}
	return p.updateFakePG.QueryScalar(ctx, db, sql)
}

type nightRig struct {
	*agentRig
	pg       *shiftPG
	services *updateFakeService
	hour     atomic.Int32

	mu    sync.Mutex
	notes []string
}

// newNightRig is an agent with a newer update staged and a healthy server, with
// the clock at 03:10.
func newNightRig(t *testing.T) *nightRig {
	t.Helper()
	_, layout := writeUpdateWorkspace(t, "v1.2.0", "000028_init.sql", false, false, false)
	cfg := agentConfig()
	cfg.Update.AutoApply = true
	saveConfig(t, layout, cfg)
	stageFakeUpdateOnDisk(t, layout, "v1.3.0", "000029_feature.sql")

	r := &nightRig{agentRig: newAgentRig(t, layout), pg: &shiftPG{updateFakePG: newUpdateFakePG("000028_init.sql", 28)}}
	r.hour.Store(3)
	r.services = newUpdateFakeService(layout, supervisor.SystemSnapshot{
		Postgres: supervisor.ServiceStatus{ID: supervisor.ServicePostgres, State: supervisor.StateRunning, Healthy: true},
		Server:   supervisor.ServiceStatus{ID: supervisor.ServiceServer, State: supervisor.StateRunning, Healthy: true, Version: "v1.2.0"},
	})
	c := r.a.c
	c.svcMode.newWinManager = func(workspace.Layout, config.Config, winservice.ServiceNames) (supervisor.ServiceManager, error) {
		return r.services, nil
	}
	c.now = func() time.Time { return at(int(r.hour.Load()), 10) }
	c.backup.newTools = func(workspace.Layout, config.Config, string) backup.PGTools { return r.pg }
	c.backup.runner = fakeCmdRunnerForWorkspace()
	c.updater.runner = fakeCmdRunnerForWorkspace()
	c.updater.freeBytes = func(string) (uint64, error) { return updater.MinStagingFreeBytes + 50*1024*1024, nil }
	c.updater.initialDelay = time.Hour
	record := c.hooks.Notify
	c.hooks.Notify = func(title, body string) {
		r.mu.Lock()
		r.notes = append(r.notes, title+": "+body)
		r.mu.Unlock()
		record(title, body)
	}
	return r
}

func (r *nightRig) stops() int {
	n := 0
	for _, op := range r.services.snapshotOrder() {
		if op == "stop:server" {
			n++
		}
	}
	return n
}

func (r *nightRig) installed(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(r.layout.ServerExe)
	if err != nil {
		t.Fatal(err)
	}
	return parseFakeExeVersion(raw)
}

func TestAgentInstallsAtNight(t *testing.T) {
	r := newNightRig(t)
	r.hour.Store(2)
	r.start(t)
	r.waitApplied(t)
	time.Sleep(60 * time.Millisecond)
	if r.stops() != 0 {
		t.Fatal("installed before 03:00")
	}

	r.pg.open.Store(true)
	r.hour.Store(3)
	waitForCondition(t, 3*time.Second, "the waiting message", func() bool {
		return r.status(t).Update.WaitingForShift
	})
	if r.stops() != 0 {
		t.Fatal("installed with an open Shift")
	}

	r.pg.open.Store(false)
	waitForCondition(t, 5*time.Second, "the installation", func() bool {
		st := r.status(t).Update
		return r.stops() == 1 && !st.Applying && !st.StagedReady && !st.WaitingForShift
	})
	time.Sleep(60 * time.Millisecond)
	if r.stops() != 1 || r.installed(t) != "v1.3.0" {
		t.Fatalf("stops=%d installed=%s", r.stops(), r.installed(t))
	}
}

func TestAgentInstallDeferredWhenShiftOpensDuringBackup(t *testing.T) {
	r := newNightRig(t)
	r.pg.onDump = func() { r.pg.open.Store(true) }
	r.start(t)

	waitForCondition(t, 5*time.Second, "the deferral", func() bool {
		return r.status(t).Update.WaitingForShift
	})

	if r.stops() != 0 || r.installed(t) != "v1.2.0" {
		t.Fatalf("stops=%d installed=%s", r.stops(), r.installed(t))
	}
	if _, ok := updater.ReadFailedMarker(r.layout.UpdatesDir); ok {
		t.Fatal("marked as failed")
	}
	if st := r.status(t).Update; st.LastApplyError != "" || !st.StagedReady {
		t.Fatalf("status = %+v", st)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.notes) != 0 {
		t.Fatalf("notes = %v", r.notes)
	}
}

func TestAgentInstallFailureIsNotRetriedEveryMinute(t *testing.T) {
	r := newNightRig(t)
	r.pg.dumpErr = os.ErrPermission // the safety backup fails: no failed marker
	r.start(t)

	waitForCondition(t, 5*time.Second, "the failure", func() bool {
		return r.status(t).Update.LastApplyError != ""
	})
	time.Sleep(100 * time.Millisecond)

	r.pg.mu.Lock()
	defer r.pg.mu.Unlock()
	if r.pg.dumpCalls != 1 {
		t.Fatalf("attempts = %d", r.pg.dumpCalls)
	}
}

func TestAgentAppliesSettingsDuringInstall(t *testing.T) {
	r := newNightRig(t)
	r.pg.block = make(chan struct{})
	r.pg.started = make(chan struct{}, 1)
	r.start(t)
	<-r.pg.started

	cfg := agentConfig()
	cfg.Update.AutoApply = true
	cfg.Tunnel.ExposeStaff = true
	saveConfig(t, r.layout, cfg)
	r.waitApplied(t)

	close(r.pg.block)
	waitForCondition(t, 5*time.Second, "the installation", func() bool { return r.stops() == 1 && !r.a.c.Applying() })
}

func TestLauncherNeverInstallsAtNight(t *testing.T) {
	r := newNightRig(t)
	c := r.a.c
	c.isAgent = false
	// Everything else the installation needs, ownership included.
	cfg, err := config.Load(r.layout.ConfigFile)
	if err != nil {
		t.Fatal(err)
	}
	names := winservice.ServiceNames{PostgresName: "Test-PostgreSQL", ServerName: "Test-Server"}
	if err := c.attachWindowsServiceManager(r.layout, cfg, names); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		c.releaseOwnership()
		closeWorkspaceLog(r.layout.LauncherLog)
	})
	if !c.takeOwnership() {
		t.Fatal("no ownership")
	}

	c.autoInstall(context.Background())

	if r.stops() != 0 {
		t.Fatal("the launcher role installed at night")
	}
}

func TestAgentDoesNotInstallWhileAShiftIsClosing(t *testing.T) {
	r := newNightRig(t)
	r.pg.closing.Store(true)
	r.start(t)

	waitForCondition(t, 3*time.Second, "the waiting message", func() bool {
		return r.status(t).Update.WaitingForShift
	})
	if r.stops() != 0 {
		t.Fatal("installed while staff count cash")
	}
}

func TestAgentDoesNotStopTheServerAfterTheWindow(t *testing.T) {
	r := newNightRig(t)
	dumped := make(chan struct{}, 8)
	var late atomic.Bool
	late.Store(true)
	r.pg.onDump = func() {
		if late.Load() {
			r.hour.Store(5) // the safety backup ran past the window
		}
		dumped <- struct{}{}
	}
	r.start(t)
	<-dumped
	waitForCondition(t, 3*time.Second, "the installation to end", func() bool {
		return !r.a.c.Applying() && !fileExists(r.layout.UpdateJournalFile)
	})

	if r.stops() != 0 || r.installed(t) != "v1.2.0" {
		t.Fatalf("stops=%d installed=%s", r.stops(), r.installed(t))
	}
	if _, ok := updater.ReadFailedMarker(r.layout.UpdatesDir); ok {
		t.Fatal("marked as failed")
	}
	if st := r.a.c.updater.snapshot(); st.LastApplyError != "" || st.WaitingForShift {
		t.Fatalf("status = %+v", st)
	}

	// Not an attempt either: the same night may still install.
	late.Store(false)
	r.hour.Store(3)
	waitForCondition(t, 5*time.Second, "the installation", func() bool { return r.stops() == 1 })
}
