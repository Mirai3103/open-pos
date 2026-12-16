package backup

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestScanParsesValidAndMarksBroken(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, FileName(KindManual, time.Date(2026, 12, 16, 9, 0, 0, 0, ict)))
	writeSample(t, good)
	broken := filepath.Join(dir, FileName(KindAuto, time.Date(2026, 12, 16, 10, 0, 0, 0, ict)))
	_ = os.WriteFile(broken, []byte("not a zip"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "readme.txt"), []byte("x"), 0o644)

	es, err := Scan(dir, LocationLocal, ict)
	if err != nil {
		t.Fatal(err)
	}
	if len(es) != 2 || es[0].Path != broken || !es[0].Broken || es[1].Broken {
		t.Fatalf("entries = %+v", es)
	}
	if es[1].SchemaVersion == "" || es[1].Kind != KindManual || es[1].SizeBytes == 0 {
		t.Fatalf("good entry = %+v", es[1])
	}
}

func TestScanMissingDir(t *testing.T) {
	es, err := Scan(filepath.Join(t.TempDir(), "nope"), LocationLocal, ict)
	if err != nil || es != nil {
		t.Fatalf("got %v %v", es, err)
	}
}

func TestMergeFlagsLocations(t *testing.T) {
	at := time.Date(2026, 12, 16, 9, 0, 0, 0, ict)
	a := entryAt(KindAuto, at)
	b := entryAt(KindAuto, at.Add(time.Hour))
	sec := a
	sec.Location, sec.Path = LocationSecondary, `E:\b\`+a.Name
	got := Merge([]Entry{a, b}, []Entry{sec})
	if len(got) != 2 || got[0].Name != b.Name || got[0].OnSecondary || !got[1].OnLocal || !got[1].OnSecondary || got[1].SecondaryPath != sec.Path {
		t.Fatalf("merge = %+v", got)
	}
}

func TestCleanupPartialsRemovesOnlyOldPartFiles(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "a.opbak.part")
	fresh := filepath.Join(dir, "b.opbak.part")
	keep := filepath.Join(dir, "c.opbak")
	for _, p := range []string{old, fresh, keep} {
		_ = os.WriteFile(p, []byte("x"), 0o644)
	}
	past := time.Now().Add(-2 * time.Hour)
	_ = os.Chtimes(old, past, past)
	CleanupPartials(time.Now(), time.Hour, dir, filepath.Join(dir, "missing"))
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Error("old .part not removed")
	}
	for _, p := range []string{fresh, keep} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s removed", p)
		}
	}
}
