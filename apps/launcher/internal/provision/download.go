package provision

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var ErrChecksumMismatch = errors.New("sha256 checksum mismatch")

type Progress struct {
	Component  string
	Stage      string
	Downloaded int64
	Total      int64
}

func DownloadWithSHA256(
	ctx context.Context,
	client *http.Client,
	rawURL string,
	destPart string,
	expectedSHA256 string,
	onProgress func(downloaded, total int64),
) error {
	if client == nil {
		client = http.DefaultClient
	}
	if err := os.MkdirAll(filepath.Dir(destPart), 0o755); err != nil {
		return fmt.Errorf("mkdir download dir: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("User-Agent", "open-pos-launcher")

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("download %s: %w", rawURL, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: unexpected status %d", rawURL, resp.StatusCode)
	}

	f, err := os.Create(destPart)
	if err != nil {
		return fmt.Errorf("create part file: %w", err)
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(destPart)
		}
	}()

	h := sha256.New()
	mw := io.MultiWriter(f, h)
	buf := make([]byte, 64*1024)
	var downloaded int64
	var lastEmit time.Time
	var lastBytes int64
	const progressInterval = 200 * time.Millisecond
	reportProgress := func(force bool) {
		if onProgress == nil {
			return
		}
		now := time.Now()
		step := int64(0)
		if resp.ContentLength > 0 {
			step = resp.ContentLength / 100
		}
		if !force && !lastEmit.IsZero() && now.Sub(lastEmit) < progressInterval && (step <= 0 || downloaded-lastBytes < step) {
			return
		}
		onProgress(downloaded, resp.ContentLength)
		lastEmit = now
		lastBytes = downloaded
	}
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := mw.Write(buf[:n]); werr != nil {
				_ = f.Close()
				return fmt.Errorf("write download: %w", werr)
			}
			downloaded += int64(n)
			reportProgress(false)
		}
		if errors.Is(rerr, io.EOF) {
			break
		}
		if rerr != nil {
			_ = f.Close()
			return fmt.Errorf("read download stream: %w", rerr)
		}
	}
	if err := f.Close(); err != nil {
		return err
	}

	gotHash := strings.ToLower(hex.EncodeToString(h.Sum(nil)))
	wantHash := strings.ToLower(strings.TrimSpace(expectedSHA256))
	if wantHash == "" || gotHash != wantHash {
		return fmt.Errorf("%w: got %s want %s", ErrChecksumMismatch, gotHash, wantHash)
	}
	reportProgress(true)
	cleanup = false
	return nil
}

type ReleaseAsset struct {
	Version      string
	ArchiveName  string
	ArchiveURL   string
	ChecksumsURL string
}

func FetchLatestOpenPOSRelease(ctx context.Context, client *http.Client, m Manifest) (ReleaseAsset, error) {
	if client == nil {
		client = http.DefaultClient
	}
	endpoint := fmt.Sprintf("%s/repos/%s/%s/releases/latest", strings.TrimRight(m.GitHubAPIBase, "/"), m.GitHubOwner, m.GitHubRepo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return ReleaseAsset{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "open-pos-launcher")

	resp, err := client.Do(req)
	if err != nil {
		return ReleaseAsset{}, fmt.Errorf("fetch latest release: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return ReleaseAsset{}, fmt.Errorf("github releases returned HTTP %d", resp.StatusCode)
	}

	var payload struct {
		TagName string `json:"tag_name"`
		Assets  []struct {
			Name               string `json:"name"`
			BrowserDownloadURL string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return ReleaseAsset{}, fmt.Errorf("decode release json: %w", err)
	}

	out := ReleaseAsset{Version: payload.TagName}
	for _, a := range payload.Assets {
		if strings.HasPrefix(a.Name, "open-pos_") && strings.HasSuffix(a.Name, "_windows_amd64.zip") {
			out.ArchiveName = a.Name
			out.ArchiveURL = a.BrowserDownloadURL
		}
		if a.Name == "SHA256SUMS.txt" {
			out.ChecksumsURL = a.BrowserDownloadURL
		}
	}
	if out.ArchiveURL == "" || out.ChecksumsURL == "" {
		return ReleaseAsset{}, fmt.Errorf("release %s missing windows zip or SHA256SUMS.txt", payload.TagName)
	}
	return out, nil
}

func ParseSHA256Sums(r io.Reader, filename string) (string, error) {
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) >= 2 && strings.TrimPrefix(fields[1], "*") == filename {
			return strings.ToLower(fields[0]), nil
		}
	}
	if err := sc.Err(); err != nil {
		return "", err
	}
	return "", fmt.Errorf("checksum for %s not found in SHA256SUMS.txt", filename)
}
