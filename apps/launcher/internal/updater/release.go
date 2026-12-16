package updater

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/provision"
)

const maxMetadataBytes = 2 << 20 // 2 MiB

// ReleaseInfo describes a published GitHub Release with resolved Windows assets.
type ReleaseInfo struct {
	TagName           string
	ServerVersion     string
	ServerArchiveName string
	ServerArchiveURL  string
	ChecksumsURL      string
	LauncherVersion   string
	ReleaseNotes      string
	ReleaseURL        string
	ETag              string
	PublishedAt       time.Time
}

// FetchLatestRelease queries GitHub Releases for the latest stable release and
// extracts asset versions from asset filenames.
func FetchLatestRelease(
	ctx context.Context,
	client *http.Client,
	m provision.Manifest,
	etag, userAgent string,
) (ReleaseInfo, error) {
	if client == nil {
		client = http.DefaultClient
	}
	if strings.TrimSpace(userAgent) == "" {
		userAgent = "open-pos-launcher"
	}

	apiBase := strings.TrimRight(strings.TrimSpace(m.GitHubAPIBase), "/")
	owner := strings.TrimSpace(m.GitHubOwner)
	repo := strings.TrimSpace(m.GitHubRepo)
	if apiBase == "" || owner == "" || repo == "" {
		return ReleaseInfo{}, fmt.Errorf("%w: thiếu thông tin kho phát hành GitHub", ErrInvalidPackage)
	}

	endpoint := fmt.Sprintf("%s/repos/%s/%s/releases/latest", apiBase, owner, repo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return ReleaseInfo{}, fmt.Errorf("không thể tạo yêu cầu kiểm tra cập nhật: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", userAgent)
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}

	resp, err := client.Do(req)
	if err != nil {
		return ReleaseInfo{}, fmt.Errorf("không thể kiểm tra bản phát hành mới: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotModified {
		return ReleaseInfo{}, ErrNotModified
	}
	if resp.StatusCode != http.StatusOK {
		return ReleaseInfo{}, fmt.Errorf("máy chủ phát hành trả về mã HTTP %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxMetadataBytes+1))
	if err != nil {
		return ReleaseInfo{}, fmt.Errorf("không đọc được phản hồi phát hành: %w", err)
	}
	if len(body) > maxMetadataBytes {
		return ReleaseInfo{}, fmt.Errorf("phản hồi thông tin phát hành vượt quá giới hạn %d byte", maxMetadataBytes)
	}

	var payload struct {
		TagName     string    `json:"tag_name"`
		Draft       bool      `json:"draft"`
		Prerelease  bool      `json:"prerelease"`
		Body        string    `json:"body"`
		HTMLURL     string    `json:"html_url"`
		PublishedAt time.Time `json:"published_at"`
		Assets      []struct {
			Name               string `json:"name"`
			BrowserDownloadURL string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return ReleaseInfo{}, fmt.Errorf("dữ liệu phát hành không hợp lệ: %w", err)
	}

	if payload.Draft || payload.Prerelease {
		return ReleaseInfo{}, fmt.Errorf("%w: bỏ qua bản nháp hoặc bản thử nghiệm %q", ErrInvalidPackage, payload.TagName)
	}

	info := ReleaseInfo{
		TagName:      payload.TagName,
		ReleaseNotes: strings.TrimSpace(payload.Body),
		ReleaseURL:   payload.HTMLURL,
		ETag:         resp.Header.Get("ETag"),
		PublishedAt:  payload.PublishedAt,
	}

	for _, a := range payload.Assets {
		if ver, ok := ParseServerAssetVersion(a.Name); ok {
			info.ServerVersion = ver
			info.ServerArchiveName = a.Name
			info.ServerArchiveURL = a.BrowserDownloadURL
		}
		if ver, ok := ParseLauncherAssetVersion(a.Name); ok {
			info.LauncherVersion = ver
		}
		if a.Name == "SHA256SUMS.txt" {
			info.ChecksumsURL = a.BrowserDownloadURL
		}
	}

	if info.ServerArchiveURL == "" || info.ChecksumsURL == "" {
		return ReleaseInfo{}, fmt.Errorf("%w: bản phát hành %s thiếu gói Windows hoặc SHA256SUMS.txt", ErrInvalidPackage, payload.TagName)
	}

	return info, nil
}
