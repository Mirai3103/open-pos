package updater

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/provision"
)

func TestFetchLatestReleaseIncrementalAssets(t *testing.T) {
	var gotPath, gotAccept, gotUA, gotIfNoneMatch string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAccept = r.Header.Get("Accept")
		gotUA = r.Header.Get("User-Agent")
		gotIfNoneMatch = r.Header.Get("If-None-Match")

		w.Header().Set("ETag", `"rel-v1.5.0"`)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name":     "v1.5.0",
			"draft":        false,
			"prerelease":   false,
			"body":         "  Cập nhật sửa lỗi in hóa đơn.\n  ",
			"html_url":     "https://github.com/Mirai3103/open-pos/releases/tag/v1.5.0",
			"published_at": "2026-12-16T08:30:00Z",
			"assets": []map[string]any{
				{
					"name":                 "open-pos_v1.4.0_linux_amd64.tar.gz",
					"browser_download_url": "https://example.invalid/linux.tar.gz",
				},
				{
					"name":                 "open-pos_v1.4.0_windows_amd64.zip",
					"browser_download_url": "https://example.invalid/open-pos_v1.4.0_windows_amd64.zip",
				},
				{
					"name":                 "open-pos-launcher_v1.2.0_windows_amd64.exe",
					"browser_download_url": "https://example.invalid/open-pos-launcher_v1.2.0_windows_amd64.exe",
				},
				{
					"name":                 "SHA256SUMS.txt",
					"browser_download_url": "https://example.invalid/SHA256SUMS.txt",
				},
			},
		})
	}))
	defer srv.Close()

	m := provision.Manifest{
		GitHubAPIBase: srv.URL,
		GitHubOwner:   "Mirai3103",
		GitHubRepo:    "open-pos",
	}

	got, err := FetchLatestRelease(context.Background(), srv.Client(), m, "", "")
	if err != nil {
		t.Fatalf("FetchLatestRelease failed: %v", err)
	}

	if gotPath != "/repos/Mirai3103/open-pos/releases/latest" {
		t.Errorf("request path = %q", gotPath)
	}
	if gotAccept != "application/vnd.github+json" {
		t.Errorf("Accept = %q", gotAccept)
	}
	if gotUA != "open-pos-launcher" {
		t.Errorf("default User-Agent = %q, want open-pos-launcher", gotUA)
	}
	if gotIfNoneMatch != "" {
		t.Errorf("unexpected If-None-Match = %q", gotIfNoneMatch)
	}

	if got.TagName != "v1.5.0" {
		t.Errorf("TagName = %q, want v1.5.0", got.TagName)
	}
	if got.ServerVersion != "v1.4.0" {
		t.Errorf("ServerVersion = %q, want v1.4.0", got.ServerVersion)
	}
	if got.ServerArchiveName != "open-pos_v1.4.0_windows_amd64.zip" {
		t.Errorf("ServerArchiveName = %q", got.ServerArchiveName)
	}
	if got.ServerArchiveURL != "https://example.invalid/open-pos_v1.4.0_windows_amd64.zip" {
		t.Errorf("ServerArchiveURL = %q", got.ServerArchiveURL)
	}
	if got.ChecksumsURL != "https://example.invalid/SHA256SUMS.txt" {
		t.Errorf("ChecksumsURL = %q", got.ChecksumsURL)
	}
	if got.LauncherVersion != "v1.2.0" {
		t.Errorf("LauncherVersion = %q, want v1.2.0", got.LauncherVersion)
	}
	if got.ReleaseNotes != "Cập nhật sửa lỗi in hóa đơn." {
		t.Errorf("ReleaseNotes = %q", got.ReleaseNotes)
	}
	if got.ReleaseURL != "https://github.com/Mirai3103/open-pos/releases/tag/v1.5.0" {
		t.Errorf("ReleaseURL = %q", got.ReleaseURL)
	}
	if got.ETag != `"rel-v1.5.0"` {
		t.Errorf("ETag = %q", got.ETag)
	}
	wantPub := time.Date(2026, 12, 16, 8, 30, 0, 0, time.UTC)
	if !got.PublishedAt.Equal(wantPub) {
		t.Errorf("PublishedAt = %v, want %v", got.PublishedAt, wantPub)
	}
}

func TestFetchLatestReleaseETag304(t *testing.T) {
	var gotIfNoneMatch, gotUA string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotIfNoneMatch = r.Header.Get("If-None-Match")
		gotUA = r.Header.Get("User-Agent")
		w.WriteHeader(http.StatusNotModified)
	}))
	defer srv.Close()

	m := provision.Manifest{
		GitHubAPIBase: srv.URL,
		GitHubOwner:   "Mirai3103",
		GitHubRepo:    "open-pos",
	}

	_, err := FetchLatestRelease(context.Background(), srv.Client(), m, `"cached-etag"`, "open-pos-launcher/1.2.0")
	if !errors.Is(err, ErrNotModified) {
		t.Fatalf("FetchLatestRelease() error = %v, want ErrNotModified", err)
	}
	if gotIfNoneMatch != `"cached-etag"` {
		t.Errorf("If-None-Match = %q, want %q", gotIfNoneMatch, `"cached-etag"`)
	}
	if gotUA != "open-pos-launcher/1.2.0" {
		t.Errorf("User-Agent = %q, want open-pos-launcher/1.2.0", gotUA)
	}
}

func TestFetchLatestReleaseRejectsDraftPrereleaseAndMissingAssets(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   map[string]any
	}{
		{
			name:   "draft release",
			status: http.StatusOK,
			body: map[string]any{
				"tag_name": "v1.5.0",
				"draft":    true,
				"assets": []map[string]any{
					{"name": "open-pos_v1.5.0_windows_amd64.zip", "browser_download_url": "https://example.invalid/a.zip"},
					{"name": "SHA256SUMS.txt", "browser_download_url": "https://example.invalid/sums.txt"},
				},
			},
		},
		{
			name:   "prerelease",
			status: http.StatusOK,
			body: map[string]any{
				"tag_name":   "v1.5.0-rc.1",
				"prerelease": true,
				"assets": []map[string]any{
					{"name": "open-pos_v1.5.0-rc.1_windows_amd64.zip", "browser_download_url": "https://example.invalid/a.zip"},
					{"name": "SHA256SUMS.txt", "browser_download_url": "https://example.invalid/sums.txt"},
				},
			},
		},
		{
			name:   "missing windows zip",
			status: http.StatusOK,
			body: map[string]any{
				"tag_name": "v1.5.0",
				"assets": []map[string]any{
					{"name": "open-pos_v1.5.0_linux_amd64.tar.gz", "browser_download_url": "https://example.invalid/a.tar.gz"},
					{"name": "SHA256SUMS.txt", "browser_download_url": "https://example.invalid/sums.txt"},
				},
			},
		},
		{
			name:   "missing SHA256SUMS.txt",
			status: http.StatusOK,
			body: map[string]any{
				"tag_name": "v1.5.0",
				"assets": []map[string]any{
					{"name": "open-pos_v1.5.0_windows_amd64.zip", "browser_download_url": "https://example.invalid/a.zip"},
				},
			},
		},
		{
			name:   "http 503 error",
			status: http.StatusServiceUnavailable,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.status != http.StatusOK {
					w.WriteHeader(tc.status)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(tc.body)
			}))
			defer srv.Close()

			m := provision.Manifest{
				GitHubAPIBase: srv.URL,
				GitHubOwner:   "Mirai3103",
				GitHubRepo:    "open-pos",
			}
			if _, err := FetchLatestRelease(context.Background(), srv.Client(), m, "", ""); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}

func TestFetchLatestReleaseRejectsOversizedBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		// Write > 2 MiB JSON payload.
		padding := strings.Repeat("x", (2<<20)+1024)
		_, _ = w.Write([]byte(`{"tag_name":"v1.5.0","body":"` + padding + `"}`))
	}))
	defer srv.Close()

	m := provision.Manifest{
		GitHubAPIBase: srv.URL,
		GitHubOwner:   "Mirai3103",
		GitHubRepo:    "open-pos",
	}

	if _, err := FetchLatestRelease(context.Background(), srv.Client(), m, "", ""); err == nil {
		t.Fatal("expected error for oversized response body, got nil")
	}
}
