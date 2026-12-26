package tunnel

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/provision"
)

func binaryFixture(t *testing.T) (b Binary, exe string, hits *int) {
	t.Helper()
	hits = new(int)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		*hits++
		_, _ = w.Write([]byte("binary"))
	}))
	t.Cleanup(srv.Close)
	sum := sha256.Sum256([]byte("binary"))
	return Binary{URL: srv.URL, SHA256: hex.EncodeToString(sum[:])}, filepath.Join(t.TempDir(), "tunnel", "cloudflared.exe"), hits
}

func TestEnsureBinary_DownloadsOnceAndReuses(t *testing.T) {
	b, exe, hits := binaryFixture(t)
	for range 2 {
		if err := EnsureBinary(context.Background(), nil, b, exe, nil); err != nil {
			t.Fatal(err)
		}
	}
	if got, _ := os.ReadFile(exe); string(got) != "binary" || *hits != 1 {
		t.Fatalf("content=%q hits=%d", got, *hits)
	}
}

func TestEnsureBinary_ReplacesTamperedFile(t *testing.T) {
	b, exe, hits := binaryFixture(t)
	_ = os.MkdirAll(filepath.Dir(exe), 0o755)
	if err := os.WriteFile(exe, []byte("tampered"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := EnsureBinary(context.Background(), nil, b, exe, nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(exe); string(got) != "binary" || *hits != 1 {
		t.Fatalf("content=%q hits=%d", got, *hits)
	}
}

func TestEnsureBinary_ChecksumMismatchLeavesNothing(t *testing.T) {
	b, exe, _ := binaryFixture(t)
	b.SHA256 = "00"
	if err := EnsureBinary(context.Background(), nil, b, exe, nil); !errors.Is(err, provision.ErrChecksumMismatch) {
		t.Fatalf("err=%v", err)
	}
	if left, _ := os.ReadDir(filepath.Dir(exe)); len(left) != 0 {
		t.Fatalf("left behind: %v", left)
	}
}

func TestDefaultBinary_Pinned(t *testing.T) {
	want := Binary{
		URL:    "https://github.com/cloudflare/cloudflared/releases/download/2026.12.0/cloudflared-windows-amd64.exe",
		SHA256: "d0e5ea55d46d0d28e5b55029f5a960b08751594634eb75e43652aeeb0082bcba",
	}
	if DefaultBinary() != want {
		t.Fatalf("got %+v", DefaultBinary())
	}
}
