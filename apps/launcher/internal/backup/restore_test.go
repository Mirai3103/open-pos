package backup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

type fakeServices struct {
	mu       sync.Mutex
	log      []string
	startErr func(n int) error
	starts   int
}

func (f *fakeServices) EnsurePostgres(context.Context) error { f.add("ensure_pg"); return nil }
func (f *fakeServices) StopServer(context.Context) error     { f.add("stop_server"); return nil }
func (f *fakeServices) StartServer(context.Context) error {
	f.mu.Lock()
	f.starts++
	n := f.starts
	f.log = append(f.log, "start_server")
	fn := f.startErr
	f.mu.Unlock()
	if fn != nil {
		return fn(n)
	}
	return nil
}
func (f *fakeServices) add(s string) { f.mu.Lock(); f.log = append(f.log, s); f.mu.Unlock() }

const installed = "000028_use_uuidv7_defaults.sql"

func setupRestore(t *testing.T) (*Engine, *fakeTools, string) {
	t.Helper()
	tools := newFakeTools()
	e, l := newTestEngine(t, tools)
	src := makeBackup(t, e, tools, "000027_prev.sql") // backup holds SNAPSHOT + IMG-A
	tools.setDB("cafe_pos", installed+"|LIVE-NEWER")
	_ = os.WriteFile(filepath.Join(l.MediaDir, "items", "a.webp"), []byte("IMG-CHANGED"), 0o644)
	_ = os.WriteFile(filepath.Join(l.MediaDir, "new.png"), []byte("NEW"), 0o644)
	return e, tools, src
}

func TestRestore_SwapsDataAndMediaAndCleansUp(t *testing.T) {
	e, tools, src := setupRestore(t)
	svc := &fakeServices{}
	res, err := e.Restore(context.Background(), src, RestoreOptions{Probe: probeOf(installed, nil), Services: svc})
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := tools.content("cafe_pos"); v != "000027_prev.sql|SNAPSHOT" {
		t.Fatalf("db = %q", v)
	}
	for name := range tools.dbs {
		if strings.Contains(name, "_prev_") || strings.HasSuffix(name, "_restore") {
			t.Fatalf("leftover db %q", name)
		}
	}
	l := e.d.Layout
	if got, _ := os.ReadFile(filepath.Join(l.MediaDir, "items", "a.webp")); string(got) != "IMG-A" {
		t.Fatalf("media = %q", got)
	}
	if _, err := os.Stat(filepath.Join(l.MediaDir, "new.png")); !os.IsNotExist(err) {
		t.Fatal("media from after the backup must be replaced")
	}
	if _, err := os.Stat(l.MediaDir + ".prev"); !os.IsNotExist(err) {
		t.Fatal("media.prev must be removed")
	}
	if _, ok, _ := ReadJournal(JournalPath(l)); ok {
		t.Fatal("journal must be removed")
	}
	if res.Safety == nil || res.Safety.Kind != KindSafety {
		t.Fatalf("safety = %+v", res.Safety)
	}
	if strings.Join(svc.log, ",") != "ensure_pg,stop_server,start_server" {
		t.Fatalf("service calls = %v", svc.log)
	}
}

func TestRestore_StaleMediaPrevRemovedBeforeSwap(t *testing.T) {
	e, tools, src := setupRestore(t)
	l := e.d.Layout
	stalePrev := l.MediaDir + ".prev"
	if err := os.MkdirAll(filepath.Join(stalePrev, "stale"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stalePrev, "stale", "old.txt"), []byte("STALE"), 0o644); err != nil {
		t.Fatal(err)
	}
	svc := &fakeServices{}
	if _, err := e.Restore(context.Background(), src, RestoreOptions{Probe: probeOf(installed, nil), Services: svc}); err != nil {
		t.Fatalf("restore failed with stale media.prev: %v", err)
	}
	if v, _ := tools.content("cafe_pos"); v != "000027_prev.sql|SNAPSHOT" {
		t.Fatalf("db = %q", v)
	}
	if _, err := os.Stat(stalePrev); !os.IsNotExist(err) {
		t.Fatal("stale media.prev must be removed")
	}
}

func TestRestore_StaleMediaPrevDoesNotOverwriteLiveMediaOnDBSwapError(t *testing.T) {
	e, tools, src := setupRestore(t)
	l := e.d.Layout
	stalePrev := l.MediaDir + ".prev"
	if err := os.MkdirAll(filepath.Join(stalePrev, "items"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stalePrev, "items", "a.webp"), []byte("STALE-PREV"), 0o644); err != nil {
		t.Fatal(err)
	}
	tools.execErr = func(_, sql string) error {
		if strings.HasPrefix(sql, "ALTER DATABASE") {
			return errors.New("rename boom")
		}
		return nil
	}
	svc := &fakeServices{}
	res, err := e.Restore(context.Background(), src, RestoreOptions{Probe: probeOf(installed, nil), Services: svc})
	if !errors.Is(err, ErrRestoreRolledBack) || !res.RolledBack {
		t.Fatalf("want rollback error, got res=%+v err=%v", res, err)
	}
	if got, _ := os.ReadFile(filepath.Join(l.MediaDir, "items", "a.webp")); string(got) != "IMG-CHANGED" {
		t.Fatalf("live media overwritten: got %q, want %q", got, "IMG-CHANGED")
	}
	if _, err := os.Stat(filepath.Join(l.MediaDir, "new.png")); err != nil {
		t.Fatalf("live media file missing after rollback: %v", err)
	}
}

func TestRestore_SafetyFailureAbortsUntouched(t *testing.T) {
	e, tools, src := setupRestore(t)
	tools.dumpErr = func(string) error { return errors.New("dump boom") }
	svc := &fakeServices{}
	_, err := e.Restore(context.Background(), src, RestoreOptions{Probe: probeOf(installed, nil), Services: svc})
	if !errors.Is(err, ErrSafetyBackupFailed) {
		t.Fatalf("want ErrSafetyBackupFailed, got %v", err)
	}
	if v, _ := tools.content("cafe_pos"); v != installed+"|LIVE-NEWER" {
		t.Fatalf("db changed: %q", v)
	}
	if svc.log[len(svc.log)-1] != "start_server" {
		t.Fatalf("server must be restarted, log=%v", svc.log)
	}
	if _, ok, _ := ReadJournal(JournalPath(e.d.Layout)); ok {
		t.Fatal("journal must be removed")
	}
	if _, err := e.Restore(context.Background(), src, RestoreOptions{Probe: probeOf(installed, nil), Services: svc, AllowWithoutSafety: true}); err != nil {
		t.Fatalf("AllowWithoutSafety restore failed: %v", err)
	}
}

func TestRestore_PgRestoreFailureKeepsLiveData(t *testing.T) {
	e, tools, src := setupRestore(t)
	tools.restoreFn = func(string) error { return errors.New("pg_restore: error") }
	svc := &fakeServices{}
	if _, err := e.Restore(context.Background(), src, RestoreOptions{Probe: probeOf(installed, nil), Services: svc}); err == nil {
		t.Fatal("expected error")
	}
	if v, _ := tools.content("cafe_pos"); v != installed+"|LIVE-NEWER" {
		t.Fatalf("db changed: %q", v)
	}
	if _, ok := tools.content("cafe_pos_restore"); ok {
		t.Fatal("temp db must be dropped")
	}
}

func TestRestore_UnhealthyAfterSwapRollsBack(t *testing.T) {
	e, tools, src := setupRestore(t)
	svc := &fakeServices{startErr: func(n int) error {
		if n == 1 {
			return errors.New("health timeout")
		}
		return nil
	}}
	res, err := e.Restore(context.Background(), src, RestoreOptions{Probe: probeOf(installed, nil), Services: svc})
	if !errors.Is(err, ErrRestoreRolledBack) || !res.RolledBack {
		t.Fatalf("want rollback, got res=%+v err=%v", res, err)
	}
	if v, _ := tools.content("cafe_pos"); v != installed+"|LIVE-NEWER" {
		t.Fatalf("db not rolled back: %q", v)
	}
	l := e.d.Layout
	if got, _ := os.ReadFile(filepath.Join(l.MediaDir, "items", "a.webp")); string(got) != "IMG-CHANGED" {
		t.Fatalf("media not rolled back: %q", got)
	}
	if _, ok, _ := ReadJournal(JournalPath(l)); ok {
		t.Fatal("journal must be removed after rollback")
	}
}

func TestRecoverInterrupted_CrashBetweenDatabaseRenames(t *testing.T) {
	tools := newFakeTools()
	e, l := newTestEngine(t, tools)
	j := e.newJournal("x.opbak")
	tools.setDB(j.PrevDB, installed+"|LIVE") // cafe_pos renamed to prev...
	tools.setDB(j.TempDB, "000027|RESTORED") // ...but temp not yet renamed to cafe_pos
	delete(tools.dbs, "cafe_pos")
	_ = os.MkdirAll(j.MediaStaging, 0o755)
	j.Stage = JournalMediaStaged
	if err := WriteJournal(JournalPath(l), j); err != nil {
		t.Fatal(err)
	}
	out, err := e.RecoverInterrupted(context.Background(), &fakeServices{})
	if err != nil || out != RecoveryRolledBack {
		t.Fatalf("out=%v err=%v", out, err)
	}
	if v, _ := tools.content("cafe_pos"); v != installed+"|LIVE" {
		t.Fatalf("db = %q", v)
	}
	if _, ok := tools.content(j.TempDB); ok {
		t.Fatal("temp db must be dropped")
	}
	if _, err := os.Stat(j.MediaStaging); !os.IsNotExist(err) {
		t.Fatal("staging must be removed")
	}
}

func TestRecoverInterrupted_CommittedFinishesCleanup(t *testing.T) {
	tools := newFakeTools()
	e, l := newTestEngine(t, tools)
	j := e.newJournal("x.opbak")
	tools.setDB(j.PrevDB, "old")
	_ = os.MkdirAll(j.MediaPrev, 0o755)
	j.Stage = JournalCommitted
	_ = WriteJournal(JournalPath(l), j)
	out, err := e.RecoverInterrupted(context.Background(), &fakeServices{})
	if err != nil || out != RecoveryCompleted {
		t.Fatalf("out=%v err=%v", out, err)
	}
	if _, ok := tools.content(j.PrevDB); ok {
		t.Fatal("prev db must be dropped")
	}
	if v, _ := tools.content("cafe_pos"); !strings.HasSuffix(v, "ORIGINAL") {
		t.Fatalf("live db touched: %q", v)
	}
}

func TestRecoverInterrupted_NoJournal(t *testing.T) {
	tools := newFakeTools()
	e, _ := newTestEngine(t, tools)
	out, err := e.RecoverInterrupted(context.Background(), &fakeServices{})
	if err != nil || out != RecoveryNone {
		t.Fatalf("out=%v err=%v", out, err)
	}
}

func TestRestore_JournalCommittedFailureRollsBack(t *testing.T) {
	e, tools, src := setupRestore(t)
	e.writeJournal = func(path string, j Journal) error {
		if j.Stage == JournalCommitted {
			return errors.New("disk full")
		}
		return WriteJournal(path, j)
	}
	svc := &fakeServices{}
	res, err := e.Restore(context.Background(), src, RestoreOptions{Probe: probeOf(installed, nil), Services: svc})
	if !errors.Is(err, ErrRestoreRolledBack) || !res.RolledBack {
		t.Fatalf("want rollback, got res=%+v err=%v", res, err)
	}
	if v, _ := tools.content("cafe_pos"); v != installed+"|LIVE-NEWER" {
		t.Fatalf("db not rolled back: %q", v)
	}
	l := e.d.Layout
	if got, _ := os.ReadFile(filepath.Join(l.MediaDir, "items", "a.webp")); string(got) != "IMG-CHANGED" {
		t.Fatalf("media not rolled back: %q", got)
	}
	if _, ok, _ := ReadJournal(JournalPath(l)); ok {
		t.Fatal("journal must be removed after rollback")
	}
	if strings.Join(svc.log, ",") != "ensure_pg,stop_server,start_server,stop_server,start_server" {
		t.Fatalf("service calls = %v", svc.log)
	}
}

func TestRestore_MissingDatabaseSucceedsWithAllowWithoutSafety(t *testing.T) {
	e, tools, src := setupRestore(t)
	delete(tools.dbs, "cafe_pos")
	svc := &fakeServices{}
	res, err := e.Restore(context.Background(), src, RestoreOptions{
		AllowWithoutSafety: true,
		Probe:              probeOf(installed, nil),
		Services:           svc,
	})
	if err != nil {
		t.Fatalf("Restore with missing db failed: %v", err)
	}
	if res.Safety != nil {
		t.Fatalf("expected nil safety when db missing, got %+v", res.Safety)
	}
	if v, ok := tools.content("cafe_pos"); !ok || v != "000027_prev.sql|SNAPSHOT" {
		t.Fatalf("restored db = %q (ok=%v)", v, ok)
	}
	if _, ok, _ := ReadJournal(JournalPath(e.d.Layout)); ok {
		t.Fatal("journal must be removed")
	}
}

func TestRestoreSkipSafetyBackup(t *testing.T) {
	e, tools, src := setupRestore(t)
	svc := &fakeServices{}
	res, err := e.Restore(context.Background(), src, RestoreOptions{
		SkipSafetyBackup: true,
		Probe:            probeOf(installed, nil),
		Services:         svc,
	})
	if err != nil {
		t.Fatalf("Restore() error = %v", err)
	}
	if res.Safety != nil {
		t.Fatalf("expected res.Safety == nil, got %+v", res.Safety)
	}
	if v, _ := tools.content("cafe_pos"); v != "000027_prev.sql|SNAPSHOT" {
		t.Fatalf("db = %q, want restored snapshot", v)
	}
	matches, err := filepath.Glob(filepath.Join(e.d.Layout.BackupsDir, "*-safety.opbak"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 0 {
		t.Fatalf("expected zero *-safety.opbak files, got %v", matches)
	}
}
