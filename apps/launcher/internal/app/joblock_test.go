package app

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/backup"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/filelock"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/updater"
)

// holdLock stands in for another process holding path.
func holdLock(t *testing.T, path string) *filelock.Lock {
	t.Helper()
	lock, err := filelock.TryLock(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lock.Unlock() })
	return lock
}

func TestBackupBusyInOtherProcess(t *testing.T) {
	c, layout, svc, _, _ := newBackupTestCoordinator(t, healthySnap)
	old, err := c.BackupNow(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	staged := stageFakeUpdateOnDisk(t, layout, "1.1.0", "000028_use_uuidv7_defaults.sql")
	entries := countKind(t, layout.BackupsDir, backup.KindManual)
	calls := len(svc.snapshotOrder())
	holdLock(t, layout.JobsLock)

	_, err = c.BackupNow(context.Background())
	if !errors.Is(err, backup.ErrBusy) {
		t.Fatalf("BackupNow: %v", err)
	}
	if _, err := c.RestoreBackup(context.Background(), old.Entry.Path, false); !errors.Is(err, backup.ErrBusy) {
		t.Fatalf("RestoreBackup: %v", err)
	}
	if err := c.DeleteBackup(backup.Listed{Entry: backup.Entry{Name: "other", Path: old.Entry.Path}, OnLocal: true}); !errors.Is(err, backup.ErrBusy) {
		t.Fatalf("DeleteBackup: %v", err)
	}
	if _, err := c.ApplyStagedUpdate(context.Background(), staged); !errors.Is(err, updater.ErrUpdateBusy) {
		t.Fatalf("ApplyStagedUpdate: %v", err)
	}

	if st := c.BackupStatus(); st.ConsecutiveFailures != 0 || st.LastError != "" {
		t.Fatalf("a busy job was recorded as a failure: %+v", st)
	}
	if st := c.UpdateStatus(); st.LastApplyError != "" || st.Applying {
		t.Fatalf("a busy update was recorded as a failure: %+v", st)
	}
	if got := svc.snapshotOrder()[calls:]; len(got) != 0 {
		t.Fatalf("services were touched: %v", got)
	}
	if _, err := os.Stat(old.Entry.Path); err != nil {
		t.Fatalf("backup was deleted: %v", err)
	}
	if n := countKind(t, layout.BackupsDir, backup.KindManual); n != entries {
		t.Fatalf("backups = %d, want %d", n, entries)
	}
}

func TestStageBusyInOtherProcess(t *testing.T) {
	c, layout, _, _, _ := newBackupTestCoordinator(t, healthySnap)
	holdLock(t, layout.StageLock)

	_, err := c.StageLocalUpdate(context.Background(), layout.ServerExe)
	if !errors.Is(err, updater.ErrUpdateBusy) {
		t.Fatalf("StageLocalUpdate: %v", err)
	}
	if st := c.UpdateStatus(); st.Staging {
		t.Fatalf("still staging: %+v", st)
	}
}

func TestRecoverySkipsLiveJob(t *testing.T) {
	c, layout, _, _, _ := newBackupTestCoordinator(t, healthySnap)
	if err := updater.WriteJournal(layout.UpdateJournalFile, updater.Journal{Stage: updater.JournalStarted}); err != nil {
		t.Fatal(err)
	}
	lock := holdLock(t, layout.JobsLock)

	c.updater.recoverInterrupted(context.Background())
	c.backup.start(context.Background())
	c.backup.stop()
	if _, err := os.Stat(layout.UpdateJournalFile); err != nil {
		t.Fatalf("recovered under a live job: %v", err)
	}

	if err := lock.Unlock(); err != nil {
		t.Fatal(err)
	}
	c.updater.recoverInterrupted(context.Background())
	if _, err := os.Stat(layout.UpdateJournalFile); !os.IsNotExist(err) {
		t.Fatalf("journal left after release: %v", err)
	}
}

func TestOwnJobsReleaseTheLock(t *testing.T) {
	c, layout, _, _, _ := newBackupTestCoordinator(t, healthySnap)
	if _, err := c.BackupNow(context.Background()); err != nil {
		t.Fatal(err)
	}
	holdLock(t, layout.JobsLock)
}
