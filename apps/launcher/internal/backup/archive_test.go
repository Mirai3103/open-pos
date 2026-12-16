package backup

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeSample(t *testing.T, path string) Manifest {
	t.Helper()
	w, err := NewWriter(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.AddFile(EntryDump, strings.NewReader("DUMPDATA")); err != nil {
		t.Fatal(err)
	}
	if _, err := w.AddFile("media/items/a.webp", bytes.NewReader([]byte{1, 2, 3})); err != nil {
		t.Fatal(err)
	}
	m := validManifest()
	m.MediaCount, m.MediaBytes = 1, 3
	if err := w.Finish(m); err != nil {
		t.Fatal(err)
	}
	r, err := OpenArchive(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	return r.Manifest()
}

func TestArchiveRoundTripAndVerify(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.opbak")
	m := writeSample(t, path)
	if len(m.Files) != 2 || m.Files[0].Path != EntryDump || m.Files[0].Size != 8 || len(m.Files[0].SHA256) != 64 {
		t.Fatalf("manifest files = %+v", m.Files)
	}
	r, err := OpenArchive(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if err := r.Verify(nil); err != nil {
		t.Fatalf("Verify: %v", err)
	}
	for _, f := range r.zr.File {
		if f.Method != zip.Store {
			t.Errorf("%s method = %d, want Store", f.Name, f.Method)
		}
	}
	if r.zr.File[len(r.zr.File)-1].Name != EntryManifest {
		t.Error("manifest must be the last entry")
	}
	dest := t.TempDir()
	if err := r.ExtractMedia(dest, nil); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(dest, "items", "a.webp"))
	if !bytes.Equal(got, []byte{1, 2, 3}) {
		t.Fatalf("media = %v", got)
	}
	dump := filepath.Join(t.TempDir(), "db.dump")
	if err := r.ExtractFile(EntryDump, dump); err != nil {
		t.Fatal(err)
	}
}

// buildRawZip writes entries verbatim, plus a manifest describing manifestFiles.
func buildRawZip(t *testing.T, path string, entries map[string][]byte, manifestFiles []ManifestFile) {
	t.Helper()
	f, _ := os.Create(path)
	zw := zip.NewWriter(f)
	for name, data := range entries {
		w, _ := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store, Modified: time.Now()})
		_, _ = w.Write(data)
	}
	m := validManifest()
	m.Files = manifestFiles
	raw, _ := json.Marshal(m)
	w, _ := zw.CreateHeader(&zip.FileHeader{Name: EntryManifest, Method: zip.Store})
	_, _ = w.Write(raw)
	_ = zw.Close()
	_ = f.Close()
}

func TestOpenArchiveRejectsZipSlip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "evil.opbak")
	buildRawZip(t, path, map[string][]byte{"../evil.txt": []byte("x"), EntryDump: []byte("d")},
		[]ManifestFile{{Path: EntryDump, Size: 1, SHA256: sha256Hex([]byte("d"))}})
	if _, err := OpenArchive(path); !errors.Is(err, ErrUnsafePath) {
		t.Fatalf("want ErrUnsafePath, got %v", err)
	}
}

func TestVerifyDetectsTampering(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.opbak")
	buildRawZip(t, path, map[string][]byte{EntryDump: []byte("tampered")},
		[]ManifestFile{{Path: EntryDump, Size: 8, SHA256: sha256Hex([]byte("original"))}})
	r, err := OpenArchive(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if err := r.Verify(nil); !errors.Is(err, ErrChecksumMismatch) {
		t.Fatalf("want ErrChecksumMismatch, got %v", err)
	}
}

func TestVerifyRejectsUndeclaredEntries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "extra.opbak")
	buildRawZip(t, path, map[string][]byte{EntryDump: []byte("d"), "media/x.png": []byte("p")},
		[]ManifestFile{{Path: EntryDump, Size: 1, SHA256: sha256Hex([]byte("d"))}})
	r, err := OpenArchive(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if err := r.Verify(nil); !errors.Is(err, ErrChecksumMismatch) {
		t.Fatalf("want ErrChecksumMismatch for undeclared entry, got %v", err)
	}
}

func TestOpenArchiveRejectsMissingManifest(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nomanifest.opbak")
	f, _ := os.Create(path)
	zw := zip.NewWriter(f)
	w, _ := zw.Create(EntryDump)
	_, _ = w.Write([]byte("d"))
	_ = zw.Close()
	_ = f.Close()
	if _, err := OpenArchive(path); !errors.Is(err, ErrUnsupportedFormat) {
		t.Fatalf("want ErrUnsupportedFormat, got %v", err)
	}
}

func TestValidEntryName(t *testing.T) {
	good := []string{"db.dump", "media/a/b.png", "manifest.json"}
	bad := []string{"../x", "/abs", `media\win.png`, "media/../../x", "C:/x", "", "media//x", "./x"}
	for _, n := range good {
		if !validEntryName(n) {
			t.Errorf("%q should be valid", n)
		}
	}
	for _, n := range bad {
		if validEntryName(n) {
			t.Errorf("%q should be invalid", n)
		}
	}
}

func TestWriterAbortAndRejectsBadEntry(t *testing.T) {
	dir := t.TempDir()
	part := filepath.Join(dir, "aborted.opbak.part")
	w, err := NewWriter(part)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.AddFile(EntryManifest, strings.NewReader("{}")); !errors.Is(err, ErrUnsafePath) {
		t.Fatalf("want ErrUnsafePath for manifest.json, got %v", err)
	}
	if _, err := w.AddFile("../escape", strings.NewReader("x")); !errors.Is(err, ErrUnsafePath) {
		t.Fatalf("want ErrUnsafePath for ../escape, got %v", err)
	}
	w.Abort()
	w.Abort() // idempotent
	if _, err := os.Stat(part); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected %s to be removed after Abort, stat err = %v", part, err)
	}
}

func TestExtractFileRemovesPartialOnChecksumMismatch(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "tampered.opbak")
	buildRawZip(t, path, map[string][]byte{EntryDump: []byte("tampered")},
		[]ManifestFile{{Path: EntryDump, Size: 8, SHA256: sha256Hex([]byte("original"))}})
	r, err := OpenArchive(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	out := filepath.Join(dir, "out", "db.dump")
	if err := r.ExtractFile(EntryDump, out); !errors.Is(err, ErrChecksumMismatch) {
		t.Fatalf("want ErrChecksumMismatch, got %v", err)
	}
	if _, err := os.Stat(out); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected failed ExtractFile to remove %s, stat err = %v", out, err)
	}
}

func TestSafeJoin(t *testing.T) {
	root := filepath.Join(t.TempDir(), "media")
	got, err := safeJoin(root, "items/a.webp")
	if err != nil {
		t.Fatalf("safeJoin valid: %v", err)
	}
	if got != filepath.Join(root, "items", "a.webp") {
		t.Fatalf("got %q", got)
	}
	for _, bad := range []string{"../x", `items\a.webp`, "C:/x", "/abs", ""} {
		if _, err := safeJoin(root, bad); !errors.Is(err, ErrUnsafePath) {
			t.Errorf("safeJoin(%q) err = %v, want ErrUnsafePath", bad, err)
		}
	}
}

