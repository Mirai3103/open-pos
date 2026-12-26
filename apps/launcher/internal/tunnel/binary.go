package tunnel

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/provision"
)

// Binary pins one cloudflared build.
type Binary struct{ URL, SHA256 string }

func DefaultBinary() Binary {
	return Binary{
		URL:    "https://github.com/cloudflare/cloudflared/releases/download/2026.12.0/cloudflared-windows-amd64.exe",
		SHA256: "d0e5ea55d46d0d28e5b55029f5a960b08751594634eb75e43652aeeb0082bcba",
	}
}

// EnsureBinary leaves the pinned build at exe, downloading it only when the
// file is missing or does not match the checksum.
func EnsureBinary(ctx context.Context, client *http.Client, b Binary, exe string, onProgress func(done, total int64)) error {
	if sum, err := fileSHA256(exe); err == nil && strings.EqualFold(sum, b.SHA256) {
		return nil
	}
	part := exe + ".part"
	if err := provision.DownloadWithSHA256(ctx, client, b.URL, part, b.SHA256, onProgress); err != nil {
		return err
	}
	if err := os.Rename(part, exe); err != nil {
		_ = os.Remove(part)
		return fmt.Errorf("lưu cloudflared.exe: %w", err)
	}
	return nil
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
