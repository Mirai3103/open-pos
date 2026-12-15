package provision

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

func buildTestZip(t *testing.T, files map[string]string) ([]byte, string) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(buf.Bytes())
	return buf.Bytes(), hex.EncodeToString(sum[:])
}

func TestExtractZipSafe_RejectsZipSlip(t *testing.T) {
	zipBytes, _ := buildTestZip(t, map[string]string{
		"../../evil.txt": "pwned",
	})
	zipPath := filepath.Join(t.TempDir(), "evil.zip")
	if err := os.WriteFile(zipPath, zipBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	err := ExtractZipSafe(zipPath, filepath.Join(t.TempDir(), "out"))
	if err == nil {
		t.Fatalf("expected Zip Slip error, got nil")
	}
}

func TestDownloadWithSHA256_VerifiesAndDeletesOnMismatch(t *testing.T) {
	payload := []byte("hello open-pos binary payload")
	sum := sha256.Sum256(payload)
	goodHash := hex.EncodeToString(sum[:])

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "29")
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	dest := filepath.Join(t.TempDir(), "file.part")
	if err := DownloadWithSHA256(context.Background(), srv.Client(), srv.URL, dest, goodHash, nil); err != nil {
		t.Fatalf("DownloadWithSHA256 good hash failed: %v", err)
	}

	badDest := filepath.Join(t.TempDir(), "bad.part")
	err := DownloadWithSHA256(context.Background(), srv.Client(), srv.URL, badDest, strings.Repeat("0", 64), nil)
	if !errors.Is(err, ErrChecksumMismatch) {
		t.Fatalf("expected ErrChecksumMismatch, got %v", err)
	}
	if _, statErr := os.Stat(badDest); !os.IsNotExist(statErr) {
		t.Errorf("expected bad .part file to be deleted")
	}
}

func TestDownloadWithSHA256_EmitsFinalProgress(t *testing.T) {
	payload := []byte("final progress payload")
	sum := sha256.Sum256(payload)
	goodHash := hex.EncodeToString(sum[:])

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	dest := filepath.Join(t.TempDir(), "file.part")
	var lastDownloaded, lastTotal int64
	var calls int
	err := DownloadWithSHA256(context.Background(), srv.Client(), srv.URL, dest, goodHash, func(d, tot int64) {
		calls++
		lastDownloaded, lastTotal = d, tot
	})
	if err != nil {
		t.Fatalf("DownloadWithSHA256 failed: %v", err)
	}
	if calls == 0 || lastDownloaded != int64(len(payload)) || lastTotal != int64(len(payload)) {
		t.Fatalf("final progress = (%d, %d) calls=%d, want (%d, %d)", lastDownloaded, lastTotal, calls, len(payload), len(payload))
	}
}

func TestInstallReplacing_ReplacesAndRestoresOnFailure(t *testing.T) {
	root := t.TempDir()
	dst := filepath.Join(root, "runtime", "postgres")
	if err := os.MkdirAll(filepath.Join(dst, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dst, "bin", "old.txt"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(root, "runtime", ".tmp", "postgres-stage")
	if err := os.MkdirAll(filepath.Join(src, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "bin", "new.txt"), []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := installReplacing(src, dst); err != nil {
		t.Fatalf("installReplacing replace failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dst, "bin", "new.txt")); err != nil {
		t.Fatalf("new tree not installed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dst, "bin", "old.txt")); !os.IsNotExist(err) {
		t.Fatalf("old tree still present: %v", err)
	}
	if _, err := os.Stat(dst + ".bak"); !os.IsNotExist(err) {
		t.Fatalf("backup not cleaned up: %v", err)
	}

	// Missing src: existing dst must be restored from backup.
	if err := installReplacing(filepath.Join(root, "missing-src"), dst); err == nil {
		t.Fatal("expected error for missing src")
	}
	if _, err := os.Stat(filepath.Join(dst, "bin", "new.txt")); err != nil {
		t.Fatalf("existing dst not restored after failed install: %v", err)
	}
	if _, err := os.Stat(dst + ".bak"); !os.IsNotExist(err) {
		t.Fatalf("backup left behind after restore: %v", err)
	}

	// File replacement (server exe).
	fileDst := filepath.Join(root, "runtime", "server", "open-pos.exe")
	if err := os.MkdirAll(filepath.Dir(fileDst), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fileDst, []byte("old-exe"), 0o755); err != nil {
		t.Fatal(err)
	}
	fileSrc := filepath.Join(root, "runtime", ".tmp", "server-stage", "open-pos.exe")
	if err := os.MkdirAll(filepath.Dir(fileSrc), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fileSrc, []byte("new-exe"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := installReplacing(fileSrc, fileDst); err != nil {
		t.Fatalf("installReplacing file failed: %v", err)
	}
	got, err := os.ReadFile(fileDst)
	if err != nil || string(got) != "new-exe" {
		t.Fatalf("installed exe = (%q, %v), want new-exe", got, err)
	}
}

func TestParseSHA256SumsAndPGMajorVersion(t *testing.T) {
	sums := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa  open-pos_v1.0.0_windows_amd64.zip\n"
	got, err := ParseSHA256Sums(strings.NewReader(sums), "open-pos_v1.0.0_windows_amd64.zip")
	if err != nil || got != strings.Repeat("a", 64) {
		t.Fatalf("ParseSHA256Sums() = (%q, %v)", got, err)
	}

	major, err := ParsePGMajorVersion("postgres (PostgreSQL) 18.4")
	if err != nil || major != 18 {
		t.Fatalf("ParsePGMajorVersion() = (%d, %v)", major, err)
	}
}

func TestDetect_PrefersInstalledThenSiblingThenOnline(t *testing.T) {
	layout := workspace.NewLayout(t.TempDir())
	_ = layout.EnsureDirs()
	exeDir := t.TempDir()

	// Empty -> both online.
	det := Detect(layout, exeDir)
	if det.Postgres.Kind != SourceOnline || det.Server.Kind != SourceOnline {
		t.Fatalf("expected online fallback, got %+v", det)
	}

	// Sibling open-pos.exe -> detected as sibling.
	siblingServer := filepath.Join(exeDir, "open-pos.exe")
	_ = os.WriteFile(siblingServer, []byte("stub"), 0o755)
	det = Detect(layout, exeDir)
	if det.Server.Kind != SourceSibling || det.Server.LocalPath != siblingServer {
		t.Fatalf("expected server sibling, got %+v", det.Server)
	}
}
