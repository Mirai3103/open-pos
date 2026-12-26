package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/backup"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

// brokenPG fails every statement while fail is set, so a rollback cannot finish.
type brokenPG struct {
	appFakePG
	fail atomic.Bool
}

func (p *brokenPG) Exec(context.Context, string, string) error {
	if p.fail.Load() {
		return errors.New("statement failed")
	}
	return nil
}

// recoveryRig is a launcher, in agent mode, reopened after a crash mid-restore.
type recoveryRig struct {
	*launcherRig
	svc *fakeServiceManager
	pg  *brokenPG
}

func newRecoveryRig(t *testing.T, stage backup.JournalStage) *recoveryRig {
	t.Helper()
	_, layout := writeUpdateWorkspace(t, "v1.2.0", "000028_init.sql", false, false, false)
	cfg := agentConfig()
	cfg.Behavior.AutoStartServices = true
	saveConfig(t, layout, cfg)
	writeRestoreJournal(t, layout, stage)

	r := &recoveryRig{launcherRig: newLauncherRig(t, layout), svc: newFakeServiceManager(supervisor.SystemSnapshot{}), pg: &brokenPG{}}
	r.prefs[workspace.PrefKeyDataDir] = layout.Root
	r.c.newServiceManager = func(workspace.Layout, config.Config, func(string)) (supervisor.ServiceManager, error) {
		return r.svc, nil
	}
	r.c.backup.newTools = func(workspace.Layout, config.Config, string) backup.PGTools { return r.pg }
	r.c.backup.runner = func(context.Context, string, []string, []string) ([]byte, error) { return nil, nil }
	r.c.updater.runner = fakeCmdRunnerForWorkspace()
	return r
}

func writeRestoreJournal(t *testing.T, layout workspace.Layout, stage backup.JournalStage) {
	t.Helper()
	media := filepath.Join(layout.Root, "data", "media")
	if err := backup.WriteJournal(backup.JournalPath(layout), backup.Journal{
		Stage: stage, Database: "cafe_pos", PrevDB: "cafe_pos_prev", TempDB: "cafe_pos_tmp",
		MediaDir: media, MediaPrev: media + ".prev", MediaStaging: media + ".staging",
	}); err != nil {
		t.Fatal(err)
	}
}

func (r *recoveryRig) boot(t *testing.T) {
	t.Helper()
	if err := r.c.Boot(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	r.c.mu.Lock()
	done := r.c.autoStartDone
	r.c.mu.Unlock()
	if done != nil {
		<-done
	}
}

func (r *recoveryRig) called(op string) bool {
	r.svc.mu.Lock()
	defer r.svc.mu.Unlock()
	return slices.Contains(r.svc.order, op)
}

func journalExists(layout workspace.Layout) bool {
	_, err := os.Stat(backup.JournalPath(layout))
	return err == nil
}

func TestBootRecoversBeforeAutoStartWithAgent(t *testing.T) {
	r := newRecoveryRig(t, backup.JournalSwapped)

	r.boot(t)

	if journalExists(r.layout) {
		t.Fatal("started without recovering first")
	}
	if !r.called("start-all") {
		t.Fatal("not started after the recovery")
	}
}

func TestBootDoesNotStartWhenRecoveryFails(t *testing.T) {
	r := newRecoveryRig(t, backup.JournalSwapped)
	r.pg.fail.Store(true)

	r.boot(t)

	if !journalExists(r.layout) {
		t.Fatal("journal gone although the rollback failed")
	}
	if r.called("start-all") {
		t.Fatal("started the server over an unfinished restore")
	}
	if !r.notified(ErrRecoveryPending.Error()) {
		t.Fatalf("user not told: %v", r.notes)
	}
}

func TestStartRefusedWhileAnotherProcessHoldsTheJob(t *testing.T) {
	r := newRecoveryRig(t, backup.JournalSwapped)
	holdLock(t, r.layout.JobsLock)
	ctx := context.Background()

	r.boot(t)

	if r.called("start-all") {
		t.Fatal("auto-start during another process's job")
	}
	svc := r.c.Services()
	for name, start := range map[string]func() error{
		"all":     func() error { return svc.StartAll(ctx) },
		"server":  func() error { return svc.Start(ctx, supervisor.ServiceServer) },
		"restart": func() error { return svc.Restart(ctx, supervisor.ServiceServer) },
	} {
		if err := start(); !errors.Is(err, ErrRecoveryPending) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if err := svc.Start(ctx, supervisor.ServicePostgres); err != nil {
		t.Fatalf("PostgreSQL alone is harmless: %v", err)
	}
	// The restore and update flows start the server while their journal exists.
	if err := (supervisorControl{r.c}).StartServer(ctx); err != nil {
		t.Fatalf("own restore flow: %v", err)
	}
	if _, err := (updaterServiceControl{r.c}).StartServer(ctx); err != nil {
		t.Fatalf("own update flow: %v", err)
	}

	// Saving with a restart would stop the server and then fail to start it.
	next := r.c.Config()
	next.Server.Port++
	if err := r.c.ApplySettings(ctx, next, true); !errors.Is(err, ErrRecoveryPending) || r.called("stop-all") {
		t.Fatalf("restart to apply settings: %v, stopped=%v", err, r.called("stop-all"))
	}
	if err := os.Remove(backup.JournalPath(r.layout)); err != nil {
		t.Fatal(err)
	}
	if err := svc.StartAll(ctx); err != nil {
		t.Fatalf("after the journal is gone: %v", err)
	}
}

func TestCommittedJournalDoesNotBlockStart(t *testing.T) {
	r := newRecoveryRig(t, backup.JournalCommitted)
	holdLock(t, r.layout.JobsLock)

	r.boot(t)

	if !r.called("start-all") {
		t.Fatal("a committed restore is never rolled back, so it must not block")
	}
}

func TestFailedRecoveryNotifiesOnce(t *testing.T) {
	r := newRecoveryRig(t, backup.JournalSwapped)
	r.pg.fail.Store(true)
	r.boot(t)
	ctx := context.Background()
	count := func() int {
		r.mu.Lock()
		defer r.mu.Unlock()
		n := 0
		for _, note := range r.notes {
			if len(note) >= len("Khôi phục cập nhật thất bại") && note[:len("Khôi phục cập nhật thất bại")] == "Khôi phục cập nhật thất bại" {
				n++
			}
		}
		return n
	}

	for range 3 {
		r.c.updater.recoverInterrupted(ctx)
	}
	if n := count(); n != 1 {
		t.Fatalf("same failure notified %d times", n)
	}

	r.pg.fail.Store(false)
	r.c.updater.recoverInterrupted(ctx)
	r.pg.fail.Store(true)
	writeRestoreJournal(t, r.layout, backup.JournalSwapped)
	r.c.updater.recoverInterrupted(ctx)
	time.Sleep(10 * time.Millisecond)
	if n := count(); n != 2 {
		t.Fatalf("a failure after a success must notify again, got %d", n)
	}
}
