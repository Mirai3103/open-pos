package updater

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/backup"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

func buildTestZipBytes(t *testing.T, entries map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %q: %v", name, err)
		}
		if _, err := w.Write(content); err != nil {
			t.Fatalf("zip write %q: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}

func sha256HexBytes(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func sufficientDisk(uint64) func(string) (uint64, error) {
	return func(string) (uint64, error) {
		return MinStagingFreeBytes + 10*1024*1024, nil
	}
}

func TestStageReleaseHappyPath(t *testing.T) {
	root := t.TempDir()
	layout := workspace.NewLayout(root)
	fakeExe := []byte("MZ-fake-open-pos-v1.5.0")
	zipBytes := buildTestZipBytes(t, map[string][]byte{
		"open-pos.exe": fakeExe,
	})
	zipHash := sha256HexBytes(zipBytes)

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/SHA256SUMS.txt":
			_, _ = fmt.Fprintf(w, "%s  open-pos_v1.5.0_windows_amd64.zip\n", zipHash)
		case "/open-pos_v1.5.0_windows_amd64.zip":
			w.Header().Set("Content-Length", fmt.Sprintf("%d", len(zipBytes)))
			_, _ = w.Write(zipBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	rel := ReleaseInfo{
		TagName:           "v1.5.0",
		ServerVersion:     "v1.5.0",
		ServerArchiveName: "open-pos_v1.5.0_windows_amd64.zip",
		ServerArchiveURL:  srv.URL + "/open-pos_v1.5.0_windows_amd64.zip",
		ChecksumsURL:      srv.URL + "/SHA256SUMS.txt",
		ReleaseURL:        "https://github.com/Mirai3103/open-pos/releases/tag/v1.5.0",
	}

	var calls [][]string
	var sawDeadlines bool
	run := func(ctx context.Context, name string, args []string, env []string) ([]byte, error) {
		calls = append(calls, append([]string{name}, args...))
		if _, ok := ctx.Deadline(); ok {
			sawDeadlines = true
		}
		if len(args) == 1 && args[0] == "--version" {
			return []byte("open-pos v1.5.0 (commit abc123, built 2026-12-16)\n"), nil
		}
		if len(args) == 1 && args[0] == "--schema-version" {
			return []byte("  000030_add_loyalty.sql  \r\n"), nil
		}
		return nil, fmt.Errorf("unexpected args: %v", args)
	}

	fixedNow := time.Date(2026, 12, 16, 10, 30, 0, 0, time.UTC)
	var progressCount int
	st, err := StageRelease(
		context.Background(),
		srv.Client(),
		layout,
		rel,
		"000028_init.sql",
		run,
		sufficientDisk(0),
		func() time.Time { return fixedNow },
		func(done, total int64) { progressCount++ },
	)
	if err != nil {
		t.Fatalf("StageRelease() error = %v", err)
	}

	if st.Version != "v1.5.0" {
		t.Errorf("Version = %q, want v1.5.0", st.Version)
	}
	if st.SchemaVersion != "000030_add_loyalty.sql" {
		t.Errorf("SchemaVersion = %q, want 000030_add_loyalty.sql", st.SchemaVersion)
	}
	if st.SHA256 != sha256HexBytes(fakeExe) {
		t.Errorf("SHA256 = %q, want %q", st.SHA256, sha256HexBytes(fakeExe))
	}
	if st.Source != SourceGitHub {
		t.Errorf("Source = %q, want %q", st.Source, SourceGitHub)
	}
	if st.ReleaseURL != rel.ReleaseURL {
		t.Errorf("ReleaseURL = %q, want %q", st.ReleaseURL, rel.ReleaseURL)
	}
	if !st.StagedAt.Equal(fixedNow) {
		t.Errorf("StagedAt = %v, want %v", st.StagedAt, fixedNow)
	}
	if filepath.Dir(st.ExePath) != st.Dir || filepath.Base(st.ExePath) != "open-pos.exe" {
		t.Errorf("unexpected Dir=%q ExePath=%q", st.Dir, st.ExePath)
	}
	if progressCount == 0 {
		t.Error("expected download progress callback to be invoked")
	}
	if !sawDeadlines || len(calls) != 2 {
		t.Errorf("expected 2 preflight runner calls with deadline, got calls=%d sawDeadlines=%v", len(calls), sawDeadlines)
	}

	partPath := filepath.Join(layout.TmpDir, rel.ServerArchiveName+".part")
	if _, err := os.Stat(partPath); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("expected part file %s to be removed, stat err=%v", partPath, err)
	}
	if _, err := os.Stat(filepath.Join(st.Dir, "staged.json")); err != nil {
		t.Errorf("expected staged.json to exist: %v", err)
	}
	if err := VerifyStagedBinary(st); err != nil {
		t.Errorf("VerifyStagedBinary failed: %v", err)
	}

	loaded, ok, err := LoadBestStaged(layout.UpdatesDir)
	if err != nil || !ok {
		t.Fatalf("LoadBestStaged() = (%+v, %v, %v), want ok=true", loaded, ok, err)
	}
	if loaded.Version != st.Version || loaded.ExePath != st.ExePath || loaded.Dir != st.Dir {
		t.Errorf("loaded staged update mismatch: got %+v, want %+v", loaded, st)
	}
}

func TestStageReleaseRejectsChecksumAndVersionMismatch(t *testing.T) {
	t.Run("checksum mismatch removes partial stage", func(t *testing.T) {
		root := t.TempDir()
		layout := workspace.NewLayout(root)
		zipBytes := buildTestZipBytes(t, map[string][]byte{"open-pos.exe": []byte("exe")})

		var srv *httptest.Server
		srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/SHA256SUMS.txt":
				_, _ = fmt.Fprintf(w, "%s  open-pos_v1.5.0_windows_amd64.zip\n", strings.Repeat("0", 64))
			case "/open-pos_v1.5.0_windows_amd64.zip":
				_, _ = w.Write(zipBytes)
			}
		}))
		defer srv.Close()

		rel := ReleaseInfo{
			TagName:           "v1.5.0",
			ServerVersion:     "v1.5.0",
			ServerArchiveName: "open-pos_v1.5.0_windows_amd64.zip",
			ServerArchiveURL:  srv.URL + "/open-pos_v1.5.0_windows_amd64.zip",
			ChecksumsURL:      srv.URL + "/SHA256SUMS.txt",
		}

		run := func(ctx context.Context, name string, args []string, env []string) ([]byte, error) {
			t.Fatal("CmdRunner should not run on checksum mismatch")
			return nil, nil
		}

		_, err := StageRelease(context.Background(), srv.Client(), layout, rel, "", run, sufficientDisk(0), nil, nil)
		if !errors.Is(err, ErrChecksumMismatch) {
			t.Fatalf("StageRelease() error = %v, want ErrChecksumMismatch", err)
		}
		entries, _ := os.ReadDir(layout.UpdatesDir)
		if len(entries) != 0 {
			t.Errorf("expected empty updatesDir after failure, got %d entries", len(entries))
		}
	})

	t.Run("version mismatch removes stage directory", func(t *testing.T) {
		root := t.TempDir()
		layout := workspace.NewLayout(root)
		zipBytes := buildTestZipBytes(t, map[string][]byte{"open-pos.exe": []byte("exe")})
		zipHash := sha256HexBytes(zipBytes)

		var srv *httptest.Server
		srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/SHA256SUMS.txt":
				_, _ = fmt.Fprintf(w, "%s  open-pos_v1.5.0_windows_amd64.zip\n", zipHash)
			case "/open-pos_v1.5.0_windows_amd64.zip":
				_, _ = w.Write(zipBytes)
			}
		}))
		defer srv.Close()

		rel := ReleaseInfo{
			TagName:           "v1.5.0",
			ServerVersion:     "v1.5.0",
			ServerArchiveName: "open-pos_v1.5.0_windows_amd64.zip",
			ServerArchiveURL:  srv.URL + "/open-pos_v1.5.0_windows_amd64.zip",
			ChecksumsURL:      srv.URL + "/SHA256SUMS.txt",
		}

		run := func(ctx context.Context, name string, args []string, env []string) ([]byte, error) {
			if len(args) == 1 && args[0] == "--version" {
				return []byte("open-pos v1.4.0 (commit old)\n"), nil
			}
			return []byte("000030_schema.sql"), nil
		}

		_, err := StageRelease(context.Background(), srv.Client(), layout, rel, "000028_init.sql", run, sufficientDisk(0), nil, nil)
		if !errors.Is(err, ErrVersionMismatch) {
			t.Fatalf("StageRelease() error = %v, want ErrVersionMismatch", err)
		}
		entries, _ := os.ReadDir(layout.UpdatesDir)
		if len(entries) != 0 {
			t.Errorf("expected empty updatesDir after version mismatch, got %d entries", len(entries))
		}
	})

	t.Run("oversized checksums rejected", func(t *testing.T) {
		root := t.TempDir()
		layout := workspace.NewLayout(root)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write(bytes.Repeat([]byte("a"), (2<<20)+1024))
		}))
		defer srv.Close()

		rel := ReleaseInfo{
			TagName:           "v1.5.0",
			ServerVersion:     "v1.5.0",
			ServerArchiveName: "open-pos_v1.5.0_windows_amd64.zip",
			ServerArchiveURL:  srv.URL + "/open-pos_v1.5.0_windows_amd64.zip",
			ChecksumsURL:      srv.URL + "/SHA256SUMS.txt",
		}

		run := func(ctx context.Context, name string, args []string, env []string) ([]byte, error) {
			return nil, nil
		}
		if _, err := StageRelease(context.Background(), srv.Client(), layout, rel, "", run, sufficientDisk(0), nil, nil); err == nil {
			t.Fatal("expected error for oversized SHA256SUMS.txt")
		}
	})
}

func TestStageLocalFileZipAndExe(t *testing.T) {
	okRunner := func(ver, schema string) backup.CmdRunner {
		return func(ctx context.Context, name string, args []string, env []string) ([]byte, error) {
			if len(args) == 1 && args[0] == "--version" {
				return []byte("open-pos " + ver + " (commit local)\n"), nil
			}
			if len(args) == 1 && args[0] == "--schema-version" {
				return []byte(schema + "\n"), nil
			}
			return nil, fmt.Errorf("unexpected args: %v", args)
		}
	}

	t.Run("zip with binary at root", func(t *testing.T) {
		root := t.TempDir()
		layout := workspace.NewLayout(root)
		zipPath := filepath.Join(t.TempDir(), "pkg.zip")
		exeBytes := []byte("root-exe-content")
		if err := os.WriteFile(zipPath, buildTestZipBytes(t, map[string][]byte{
			"open-pos.exe": exeBytes,
			"README.txt":   []byte("notes"),
		}), 0o644); err != nil {
			t.Fatal(err)
		}

		fixedNow := time.Date(2026, 12, 16, 11, 22, 33, 0, time.UTC)
		st, err := StageLocalFile(context.Background(), layout, zipPath, "000028_init.sql", okRunner("v1.5.0", "000029_new.sql"), sufficientDisk(0), func() time.Time { return fixedNow })
		if err != nil {
			t.Fatalf("StageLocalFile(zip root) error = %v", err)
		}
		if st.Source != SourceLocal || st.ReleaseURL != "" {
			t.Errorf("unexpected Source=%q ReleaseURL=%q", st.Source, st.ReleaseURL)
		}
		if st.SHA256 != sha256HexBytes(exeBytes) {
			t.Errorf("SHA256 mismatch")
		}
		if filepath.Base(st.Dir) != "local-20261216-112233" {
			t.Errorf("Dir base = %q, want local-20261216-112233", filepath.Base(st.Dir))
		}
	})

	t.Run("zip with binary nested 1 level", func(t *testing.T) {
		root := t.TempDir()
		layout := workspace.NewLayout(root)
		zipPath := filepath.Join(t.TempDir(), "nested.zip")
		exeBytes := []byte("nested-exe-content")
		if err := os.WriteFile(zipPath, buildTestZipBytes(t, map[string][]byte{
			"open-pos_v1.6.0_windows_amd64/open-pos.exe": exeBytes,
		}), 0o644); err != nil {
			t.Fatal(err)
		}

		st, err := StageLocalFile(context.Background(), layout, zipPath, "", okRunner("1.6.0", "000030_x.sql"), sufficientDisk(0), nil)
		if err != nil {
			t.Fatalf("StageLocalFile(zip nested) error = %v", err)
		}
		if st.Version != "v1.6.0" {
			t.Errorf("Version = %q, want v1.6.0", st.Version)
		}
		if st.SHA256 != sha256HexBytes(exeBytes) {
			t.Errorf("SHA256 mismatch")
		}
	})

	t.Run("direct exe and same-second uniqueness", func(t *testing.T) {
		root := t.TempDir()
		layout := workspace.NewLayout(root)
		exePath := filepath.Join(t.TempDir(), "open-pos-custom.exe")
		exeBytes := []byte("direct-exe-bytes")
		if err := os.WriteFile(exePath, exeBytes, 0o755); err != nil {
			t.Fatal(err)
		}

		fixedNow := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
		nowFn := func() time.Time { return fixedNow }

		st1, err := StageLocalFile(context.Background(), layout, exePath, "", okRunner("v1.5.0", "000028_a.sql"), sufficientDisk(0), nowFn)
		if err != nil {
			t.Fatalf("first StageLocalFile(.exe) error = %v", err)
		}
		st2, err := StageLocalFile(context.Background(), layout, exePath, "", okRunner("v1.5.1", "000029_b.sql"), sufficientDisk(0), nowFn)
		if err != nil {
			t.Fatalf("second StageLocalFile(.exe) error = %v", err)
		}
		if st1.Dir == st2.Dir {
			t.Errorf("expected unique stage directories in same second, both were %q", st1.Dir)
		}
		if filepath.Base(st2.ExePath) != "open-pos.exe" {
			t.Errorf("ExePath base = %q, want open-pos.exe", filepath.Base(st2.ExePath))
		}
	})

	t.Run("zip slip rejected", func(t *testing.T) {
		root := t.TempDir()
		layout := workspace.NewLayout(root)
		zipPath := filepath.Join(t.TempDir(), "evil.zip")
		if err := os.WriteFile(zipPath, buildTestZipBytes(t, map[string][]byte{
			"../escaped.txt": []byte("pwn"),
			"open-pos.exe":   []byte("exe"),
		}), 0o644); err != nil {
			t.Fatal(err)
		}

		_, err := StageLocalFile(context.Background(), layout, zipPath, "", okRunner("v1.5.0", "000028_a.sql"), sufficientDisk(0), nil)
		if !errors.Is(err, ErrInvalidPackage) {
			t.Fatalf("StageLocalFile(zip slip) error = %v, want ErrInvalidPackage", err)
		}
		if _, statErr := os.Stat(filepath.Join(layout.TmpDir, "escaped.txt")); !errors.Is(statErr, os.ErrNotExist) {
			t.Errorf("Zip Slip wrote file outside target dir")
		}
		entries, _ := os.ReadDir(layout.UpdatesDir)
		if len(entries) != 0 {
			t.Errorf("expected empty updatesDir after zip slip failure, got %d entries", len(entries))
		}
	})

	t.Run("zip missing open-pos.exe returns ErrInvalidPackage", func(t *testing.T) {
		root := t.TempDir()
		layout := workspace.NewLayout(root)
		zipPath := filepath.Join(t.TempDir(), "empty.zip")
		if err := os.WriteFile(zipPath, buildTestZipBytes(t, map[string][]byte{
			"other.exe":               []byte("nope"),
			"a/b/open-pos.exe":        []byte("too-deep"),
		}), 0o644); err != nil {
			t.Fatal(err)
		}

		_, err := StageLocalFile(context.Background(), layout, zipPath, "", okRunner("v1.5.0", "000028_a.sql"), sufficientDisk(0), nil)
		if !errors.Is(err, ErrInvalidPackage) {
			t.Fatalf("StageLocalFile(missing exe) error = %v, want ErrInvalidPackage", err)
		}
		entries, _ := os.ReadDir(layout.UpdatesDir)
		if len(entries) != 0 {
			t.Errorf("expected empty updatesDir, got %d entries", len(entries))
		}
	})

	t.Run("unsupported extension returns ErrInvalidPackage", func(t *testing.T) {
		root := t.TempDir()
		layout := workspace.NewLayout(root)
		txtPath := filepath.Join(t.TempDir(), "update.tar.gz")
		if err := os.WriteFile(txtPath, []byte("not-supported"), 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := StageLocalFile(context.Background(), layout, txtPath, "", okRunner("v1.5.0", "000028_a.sql"), sufficientDisk(0), nil)
		if !errors.Is(err, ErrInvalidPackage) {
			t.Fatalf("StageLocalFile(unsupported ext) error = %v, want ErrInvalidPackage", err)
		}
	})
}

func TestStagingRejectsSchemaDowngradeAndLowSpace(t *testing.T) {
	t.Run("schema downgrade refused and stage dir removed", func(t *testing.T) {
		root := t.TempDir()
		layout := workspace.NewLayout(root)
		exePath := filepath.Join(t.TempDir(), "open-pos.exe")
		if err := os.WriteFile(exePath, []byte("exe"), 0o755); err != nil {
			t.Fatal(err)
		}

		run := func(ctx context.Context, name string, args []string, env []string) ([]byte, error) {
			if len(args) == 1 && args[0] == "--version" {
				return []byte("open-pos v1.5.0\n"), nil
			}
			return []byte("000027_older.sql\n"), nil
		}

		_, err := StageLocalFile(context.Background(), layout, exePath, "000028_current.sql", run, sufficientDisk(0), nil)
		if !errors.Is(err, ErrSchemaDowngrade) {
			t.Fatalf("StageLocalFile() error = %v, want ErrSchemaDowngrade", err)
		}
		entries, _ := os.ReadDir(layout.UpdatesDir)
		if len(entries) != 0 {
			t.Errorf("expected empty updatesDir after schema downgrade rejection, got %d entries", len(entries))
		}
	})

	t.Run("low disk space refused before download or copy", func(t *testing.T) {
		root := t.TempDir()
		layout := workspace.NewLayout(root)
		exePath := filepath.Join(t.TempDir(), "open-pos.exe")
		if err := os.WriteFile(exePath, []byte("exe"), 0o755); err != nil {
			t.Fatal(err)
		}

		lowDisk := func(string) (uint64, error) {
			return MinStagingFreeBytes - 1, nil
		}
		hitServer := false
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hitServer = true
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer srv.Close()

		rel := ReleaseInfo{
			TagName:           "v1.5.0",
			ServerVersion:     "v1.5.0",
			ServerArchiveName: "open-pos_v1.5.0_windows_amd64.zip",
			ServerArchiveURL:  srv.URL + "/a.zip",
			ChecksumsURL:      srv.URL + "/sums.txt",
		}
		run := func(ctx context.Context, name string, args []string, env []string) ([]byte, error) {
			return nil, nil
		}

		if _, err := StageRelease(context.Background(), srv.Client(), layout, rel, "", run, lowDisk, nil, nil); !errors.Is(err, ErrInsufficientSpace) {
			t.Fatalf("StageRelease(low disk) error = %v, want ErrInsufficientSpace", err)
		}
		if hitServer {
			t.Error("expected low disk check to abort before hitting HTTP server")
		}
		if _, err := StageLocalFile(context.Background(), layout, exePath, "", run, lowDisk, nil); !errors.Is(err, ErrInsufficientSpace) {
			t.Fatalf("StageLocalFile(low disk) error = %v, want ErrInsufficientSpace", err)
		}
	})
}

func TestVerifyStagedBinaryDetectsTampering(t *testing.T) {
	dir := t.TempDir()
	exePath := filepath.Join(dir, "open-pos.exe")
	orig := []byte("original-binary-payload")
	if err := os.WriteFile(exePath, orig, 0o755); err != nil {
		t.Fatal(err)
	}

	st := StagedUpdate{
		Version:       "v1.5.0",
		SchemaVersion: "000028_init.sql",
		SHA256:        sha256HexBytes(orig),
		Source:        SourceGitHub,
		ExePath:       exePath,
		Dir:           dir,
	}

	if err := VerifyStagedBinary(st); err != nil {
		t.Fatalf("VerifyStagedBinary(valid) error = %v", err)
	}

	if err := os.WriteFile(exePath, []byte("tampered-binary-payload"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := VerifyStagedBinary(st); !errors.Is(err, ErrChecksumMismatch) {
		t.Fatalf("VerifyStagedBinary(tampered) error = %v, want ErrChecksumMismatch", err)
	}

	if err := os.Remove(exePath); err != nil {
		t.Fatal(err)
	}
	if err := VerifyStagedBinary(st); !errors.Is(err, ErrChecksumMismatch) {
		t.Fatalf("VerifyStagedBinary(missing) error = %v, want ErrChecksumMismatch", err)
	}
}

func TestFailedMarkerRoundTripAndCleanup(t *testing.T) {
	updatesDir := filepath.Join(t.TempDir(), "updates")

	if _, ok := ReadFailedMarker(updatesDir); ok {
		t.Fatal("expected ReadFailedMarker on missing dir to return false")
	}

	failedAt := time.Date(2026, 12, 16, 13, 0, 0, 0, time.UTC)
	marker := FailedMarker{
		Version:  "v1.5.0",
		FailedAt: failedAt,
		Error:    "db error postgres://openpos:supersecret@127.0.0.1:5432/openpos",
	}
	if err := WriteFailedMarker(updatesDir, marker); err != nil {
		t.Fatalf("WriteFailedMarker error = %v", err)
	}

	got, ok := ReadFailedMarker(updatesDir)
	if !ok {
		t.Fatal("expected ReadFailedMarker to return true")
	}
	if got.Version != "v1.5.0" || !got.FailedAt.Equal(failedAt) {
		t.Errorf("ReadFailedMarker mismatch: %+v", got)
	}
	if strings.Contains(got.Error, "supersecret") {
		t.Errorf("expected FailedMarker.Error to be redacted, got %q", got.Error)
	}

	// LoadBestStaged ranking + ignoring incomplete dirs.
	v120Dir := filepath.Join(updatesDir, "v1.2.0")
	v1100Dir := filepath.Join(updatesDir, "v1.10.0")
	incompleteDir := filepath.Join(updatesDir, "v9.9.9")
	corruptDir := filepath.Join(updatesDir, "corrupt")
	for _, d := range []string{v120Dir, v1100Dir, incompleteDir, corruptDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.WriteFile(filepath.Join(v120Dir, "open-pos.exe"), []byte("120"), 0o755)
	_ = os.WriteFile(filepath.Join(v120Dir, "staged.json"), []byte(`{"version":"v1.2.0","schema_version":"000028_a.sql","sha256":"`+sha256HexBytes([]byte("120"))+`","source":"github","staged_at":"2026-12-16T10:00:00Z"}`), 0o644)

	_ = os.WriteFile(filepath.Join(v1100Dir, "open-pos.exe"), []byte("1100"), 0o755)
	_ = os.WriteFile(filepath.Join(v1100Dir, "staged.json"), []byte(`{"version":"v1.10.0","schema_version":"000029_b.sql","sha256":"`+sha256HexBytes([]byte("1100"))+`","source":"github","staged_at":"2026-12-16T09:00:00Z"}`), 0o644)

	// Incomplete dir has staged.json but no open-pos.exe.
	_ = os.WriteFile(filepath.Join(incompleteDir, "staged.json"), []byte(`{"version":"v9.9.9","schema_version":"000099_z.sql","sha256":"abc","source":"github","staged_at":"2026-12-16T12:00:00Z"}`), 0o644)
	_ = os.WriteFile(filepath.Join(corruptDir, "staged.json"), []byte("{not-json"), 0o644)

	best, ok, err := LoadBestStaged(updatesDir)
	if err != nil || !ok {
		t.Fatalf("LoadBestStaged() = (%+v, %v, %v), want ok=true", best, ok, err)
	}
	if best.Version != "v1.10.0" || best.Dir != v1100Dir {
		t.Errorf("LoadBestStaged() picked %+v, want v1.10.0 in %q", best, v1100Dir)
	}

	// CleanupStaging keeps keepDir and top-level failed.json.
	if err := CleanupStaging(updatesDir, v1100Dir); err != nil {
		t.Fatalf("CleanupStaging error = %v", err)
	}
	if _, err := os.Stat(v1100Dir); err != nil {
		t.Errorf("expected keepDir %s to remain: %v", v1100Dir, err)
	}
	for _, removed := range []string{v120Dir, incompleteDir, corruptDir} {
		if _, err := os.Stat(removed); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("expected %s to be removed, stat err=%v", removed, err)
		}
	}
	if _, ok := ReadFailedMarker(updatesDir); !ok {
		t.Error("expected failed.json to be preserved by CleanupStaging")
	}

	if err := ClearFailedMarker(updatesDir); err != nil {
		t.Fatalf("ClearFailedMarker error = %v", err)
	}
	if _, ok := ReadFailedMarker(updatesDir); ok {
		t.Error("expected failed.json to be gone after ClearFailedMarker")
	}
	if err := ClearFailedMarker(updatesDir); err != nil {
		t.Fatalf("second ClearFailedMarker error = %v", err)
	}
}
