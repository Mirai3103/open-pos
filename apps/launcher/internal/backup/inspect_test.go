package backup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
)

func makeBackup(t *testing.T, e *Engine, tools *fakeTools, schema string) string {
	t.Helper()
	tools.setDB("cafe_pos", schema+"|SNAPSHOT")
	res, err := e.Create(context.Background(), CreateOptions{Kind: KindManual})
	if err != nil {
		t.Fatal(err)
	}
	return res.Entry.Path
}

func probeOf(v string, err error) SchemaProbe {
	return func(context.Context) (string, error) { return v, err }
}

func TestInspect_RefusesNewerSchema(t *testing.T) {
	tools := newFakeTools()
	e, _ := newTestEngine(t, tools)
	p := makeBackup(t, e, tools, "000030_future.sql")
	_, err := e.Inspect(context.Background(), p, probeOf("000028_use_uuidv7_defaults.sql", nil))
	if !errors.Is(err, ErrNewerSchema) {
		t.Fatalf("want ErrNewerSchema, got %v", err)
	}
}

func TestInspect_AllowsOlderAndEqual(t *testing.T) {
	tools := newFakeTools()
	e, _ := newTestEngine(t, tools)
	pOlder := makeBackup(t, e, tools, "000020_old.sql")
	ins, err := e.Inspect(context.Background(), pOlder, probeOf("000028_use_uuidv7_defaults.sql", nil))
	if err != nil || ins.SchemaFromLiveDB || ins.InstalledSchema != "000028_use_uuidv7_defaults.sql" || ins.RequiredBytes == 0 {
		t.Fatalf("older: ins=%+v err=%v", ins, err)
	}
	pEqual := makeBackup(t, e, tools, "000028_use_uuidv7_defaults.sql")
	insEq, err := e.Inspect(context.Background(), pEqual, probeOf("000028_use_uuidv7_defaults.sql", nil))
	if err != nil || insEq.SchemaFromLiveDB || insEq.InstalledSchema != "000028_use_uuidv7_defaults.sql" || insEq.RequiredBytes == 0 {
		t.Fatalf("equal: ins=%+v err=%v", insEq, err)
	}
}

func TestInspect_FallsBackToLiveDBWhenProbeFails(t *testing.T) {
	tools := newFakeTools()
	e, _ := newTestEngine(t, tools)
	p := makeBackup(t, e, tools, "000020_old.sql")
	tools.setDB("cafe_pos", "000028_use_uuidv7_defaults.sql|LIVE")
	ins, err := e.Inspect(context.Background(), p, probeOf("", errors.New("flag provided but not defined")))
	if err != nil || !ins.SchemaFromLiveDB || ins.InstalledSchema != "000028_use_uuidv7_defaults.sql" {
		t.Fatalf("ins=%+v err=%v", ins, err)
	}

	// Multiline stdout from binary probe must also be rejected and fall back to live DB.
	exe := filepath.Join(t.TempDir(), "open-pos.exe")
	_ = os.WriteFile(exe, []byte("stub"), 0o755)
	noisyProbe := BinarySchemaProbe(func(context.Context, string, []string, []string) ([]byte, error) {
		return []byte("WARN: noisy output\n000028_use_uuidv7_defaults.sql\n"), nil
	}, exe)
	insNoisy, err := e.Inspect(context.Background(), p, noisyProbe)
	if err != nil || !insNoisy.SchemaFromLiveDB || insNoisy.InstalledSchema != "000028_use_uuidv7_defaults.sql" {
		t.Fatalf("noisy fallback: ins=%+v err=%v", insNoisy, err)
	}

	tools.setDB("cafe_pos", "|BROKEN")
	if _, err := e.Inspect(context.Background(), p, probeOf("", errors.New("x"))); !errors.Is(err, ErrUnknownInstalledSchema) {
		t.Fatalf("want ErrUnknownInstalledSchema, got %v", err)
	}
}

func TestInspect_MissingTools(t *testing.T) {
	tools := newFakeTools()
	e, _ := newTestEngine(t, tools)
	p := makeBackup(t, e, tools, "000020_old.sql")

	tools.missing = ErrMissingTools
	if _, err := e.Inspect(context.Background(), p, probeOf("000028_x.sql", nil)); !errors.Is(err, ErrMissingTools) {
		t.Fatalf("want ErrMissingTools when Tools.Available fails, got %v", err)
	}

	eNilTools, _ := newTestEngine(t, nil)
	if _, err := eNilTools.Inspect(context.Background(), p, probeOf("000028_x.sql", nil)); !errors.Is(err, ErrMissingTools) {
		t.Fatalf("want ErrMissingTools when Tools is nil, got %v", err)
	}
}

func TestInspect_RejectsTamperedArchiveAndLowSpace(t *testing.T) {
	tools := newFakeTools()
	e, _ := newTestEngine(t, tools)
	p := makeBackup(t, e, tools, "000020_old.sql")
	e.d.FreeBytes = func(string) (uint64, error) { return 1, nil }
	if _, err := e.Inspect(context.Background(), p, probeOf("000028_x.sql", nil)); !errors.Is(err, ErrInsufficientSpace) {
		t.Fatalf("want ErrInsufficientSpace, got %v", err)
	}
	bad := filepath.Join(t.TempDir(), filepath.Base(p))
	buildRawZip(t, bad, map[string][]byte{EntryDump: []byte("x")}, []ManifestFile{{Path: EntryDump, Size: 1, SHA256: "00"}})
	if _, err := e.Inspect(context.Background(), bad, probeOf("000028_x.sql", nil)); !errors.Is(err, ErrChecksumMismatch) {
		t.Fatalf("want ErrChecksumMismatch, got %v", err)
	}
}

func TestBinarySchemaProbe_ValidatesAndCaches(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "open-pos.exe")
	_ = os.WriteFile(exe, []byte("stub"), 0o755)
	var calls atomic.Int32
	probe := BinarySchemaProbe(func(_ context.Context, name string, args, _ []string) ([]byte, error) {
		calls.Add(1)
		if name != exe || len(args) != 1 || args[0] != "--schema-version" {
			t.Fatalf("unexpected call %s %v", name, args)
		}
		return []byte("000028_use_uuidv7_defaults.sql\r\n"), nil
	}, exe)
	for range 2 {
		v, err := probe(context.Background())
		if err != nil || v != "000028_use_uuidv7_defaults.sql" {
			t.Fatalf("v=%q err=%v", v, err)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("calls = %d, want cached", calls.Load())
	}

	bad := BinarySchemaProbe(func(context.Context, string, []string, []string) ([]byte, error) {
		return []byte("open-pos v0.11 (commit x)"), nil
	}, exe)
	if _, err := bad(context.Background()); err == nil {
		t.Fatal("non-matching output must error")
	}

	multiline := BinarySchemaProbe(func(context.Context, string, []string, []string) ([]byte, error) {
		return []byte("info line\n000028_use_uuidv7_defaults.sql\n"), nil
	}, exe)
	if _, err := multiline(context.Background()); err == nil {
		t.Fatal("multiline output must error")
	}
}

func TestInspect_ConcurrentUsesDistinctTempFiles(t *testing.T) {
	tools := newFakeTools()
	e, l := newTestEngine(t, tools)
	p := makeBackup(t, e, tools, "000020_old.sql")

	const n = 6
	var mu sync.Mutex
	seen := make(map[string]struct{}, n)
	bothEntered := make(chan struct{})
	var waiting atomic.Int32
	tools.listErr = func(file string) error {
		mu.Lock()
		seen[file] = struct{}{}
		mu.Unlock()
		if waiting.Add(1) == n {
			close(bothEntered)
		}
		<-bothEntered
		return nil
	}

	var wg sync.WaitGroup
	errs := make(chan error, n)
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := e.Inspect(context.Background(), p, probeOf("000028_x.sql", nil))
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent Inspect failed: %v", err)
		}
	}
	if len(seen) != n {
		t.Fatalf("distinct temp dump paths = %d, want %d (%v)", len(seen), n, seen)
	}
	leftover, err := os.ReadDir(l.TmpDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(leftover) != 0 {
		t.Fatalf("temp files left behind in %s: %v", l.TmpDir, leftover)
	}
}
