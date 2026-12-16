package provision

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/brand"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

var pgVersionRe = regexp.MustCompile(`PostgreSQL\)\s+(\d+)`)

func ParsePGMajorVersion(output string) (int, error) {
	m := pgVersionRe.FindStringSubmatch(output)
	if len(m) < 2 {
		return 0, fmt.Errorf("cannot parse PostgreSQL version from %q", strings.TrimSpace(output))
	}
	return strconv.Atoi(m[1])
}

func verifyPostgresDir(ctx context.Context, pgDir string) error {
	exe := filepath.Join(pgDir, "bin", "postgres.exe")
	cmd := exec.CommandContext(ctx, exe, "--version")
	hideConsoleWindow(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("verify postgres.exe: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	major, err := ParsePGMajorVersion(string(out))
	if err != nil {
		return err
	}
	if major != 18 {
		return fmt.Errorf("yêu cầu PostgreSQL 18, nhưng tệp được chọn là phiên bản %d", major)
	}
	return nil
}

func verifyServerExe(ctx context.Context, serverExe string) error {
	cmd := exec.CommandContext(ctx, serverExe, "--version")
	hideConsoleWindow(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("verify open-pos.exe: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	if !strings.Contains(strings.ToLower(string(out)), "open-pos") {
		return fmt.Errorf("tệp không phải open-pos.exe hợp lệ: %s", strings.TrimSpace(string(out)))
	}
	return nil
}

func ProvisionPostgres(
	ctx context.Context,
	client *http.Client,
	m Manifest,
	layout workspace.Layout,
	localOverride string,
	onProgress func(Progress),
) error {
	if err := layout.EnsureDirs(); err != nil {
		return err
	}
	if workspace.Inspect(layout.Root).HasPostgresBin && localOverride == "" {
		return verifyPostgresDir(ctx, layout.PostgresDir)
	}

	stageDir := filepath.Join(layout.TmpDir, "postgres-stage")
	_ = os.RemoveAll(stageDir)
	defer os.RemoveAll(stageDir)

	var zipPath string
	if localOverride != "" {
		st, err := os.Stat(localOverride)
		if err != nil {
			return fmt.Errorf("local postgres path: %w", err)
		}
		if st.IsDir() {
			if onProgress != nil {
				onProgress(Progress{Component: "postgres", Stage: "Đang sao chép PostgreSQL 18..."})
			}
			if err := copyDir(localOverride, stageDir); err != nil {
				return err
			}
		} else {
			zipPath = localOverride
		}
	} else {
		part := filepath.Join(layout.TmpDir, "postgresql-18.zip.part")
		if onProgress != nil {
			onProgress(Progress{Component: "postgres", Stage: "Đang tải PostgreSQL 18 portable..."})
		}
		err := DownloadWithSHA256(ctx, client, m.PGDownloadURL, part, m.PGSHA256, func(d, tot int64) {
			if onProgress != nil {
				onProgress(Progress{Component: "postgres", Stage: "Đang tải PostgreSQL 18 portable...", Downloaded: d, Total: tot})
			}
		})
		if err != nil {
			return err
		}
		defer os.Remove(part)
		zipPath = part
	}

	if zipPath != "" {
		if onProgress != nil {
			onProgress(Progress{Component: "postgres", Stage: "Đang giải nén PostgreSQL 18..."})
		}
		if err := ExtractZipSafe(zipPath, stageDir); err != nil {
			return err
		}
	}

	// EDB archive unpacks into a top-level "pgsql/" directory.
	srcRoot := stageDir
	if st, err := os.Stat(filepath.Join(stageDir, "pgsql", "bin", "pg_ctl.exe")); err == nil && !st.IsDir() {
		srcRoot = filepath.Join(stageDir, "pgsql")
	}
	if err := verifyPostgresDir(ctx, srcRoot); err != nil {
		return err
	}
	return installReplacing(srcRoot, layout.PostgresDir)
}

func ProvisionServer(
	ctx context.Context,
	client *http.Client,
	m Manifest,
	layout workspace.Layout,
	localOverride string,
	onProgress func(Progress),
) error {
	if err := layout.EnsureDirs(); err != nil {
		return err
	}
	if workspace.Inspect(layout.Root).HasServerExe && localOverride == "" {
		return verifyServerExe(ctx, layout.ServerExe)
	}

	stageDir := filepath.Join(layout.TmpDir, "server-stage")
	_ = os.RemoveAll(stageDir)
	defer os.RemoveAll(stageDir)

	var candidateExe string
	if localOverride != "" && strings.HasSuffix(strings.ToLower(localOverride), ".exe") {
		candidateExe = filepath.Join(stageDir, "open-pos.exe")
		if err := copyFile(localOverride, candidateExe, 0o755); err != nil {
			return err
		}
	} else {
		appName := brand.Current().AppName
		zipPath := localOverride
		if zipPath == "" {
			if onProgress != nil {
				onProgress(Progress{Component: "server", Stage: fmt.Sprintf("Đang kiểm tra phiên bản %s mới nhất...", appName)})
			}
			rel, err := FetchLatestOpenPOSRelease(ctx, client, m)
			if err != nil {
				return err
			}
			sumsResp, err := httpGet(ctx, client, rel.ChecksumsURL)
			if err != nil {
				return err
			}
			defer sumsResp.Body.Close()
			wantHash, err := ParseSHA256Sums(sumsResp.Body, rel.ArchiveName)
			if err != nil {
				return err
			}
			part := filepath.Join(layout.TmpDir, rel.ArchiveName+".part")
			err = DownloadWithSHA256(ctx, client, rel.ArchiveURL, part, wantHash, func(d, tot int64) {
				if onProgress != nil {
					onProgress(Progress{Component: "server", Stage: fmt.Sprintf("Đang tải %s %s...", appName, rel.Version), Downloaded: d, Total: tot})
				}
			})
			if err != nil {
				return err
			}
			defer os.Remove(part)
			zipPath = part
		}
		if onProgress != nil {
			onProgress(Progress{Component: "server", Stage: fmt.Sprintf("Đang giải nén %s Server...", appName)})
		}
		if err := ExtractZipSafe(zipPath, stageDir); err != nil {
			return err
		}
		candidateExe = filepath.Join(stageDir, "open-pos.exe")
	}

	if err := verifyServerExe(ctx, candidateExe); err != nil {
		return err
	}
	return installReplacing(candidateExe, layout.ServerExe)
}

// installReplacing moves src into dst, backing up any existing dst first so a
// failed move leaves the previous installation intact. src and dst must be on
// the same filesystem for os.Rename to be atomic.
func installReplacing(src, dst string) error {
	backup := dst + ".bak"
	if err := os.RemoveAll(backup); err != nil {
		return fmt.Errorf("remove stale backup %s: %w", backup, err)
	}

	hadExisting := false
	if _, err := os.Lstat(dst); err == nil {
		if err := os.Rename(dst, backup); err != nil {
			return fmt.Errorf("move existing %s to backup: %w", dst, err)
		}
		hadExisting = true
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("stat existing %s: %w", dst, err)
	}

	if err := os.Rename(src, dst); err != nil {
		if hadExisting {
			if rerr := os.Rename(backup, dst); rerr != nil {
				return fmt.Errorf("install %s: %w (restore backup failed: %v)", dst, err, rerr)
			}
		}
		return fmt.Errorf("install %s: %w", dst, err)
	}

	if hadExisting {
		if err := os.RemoveAll(backup); err != nil {
			return fmt.Errorf("remove backup %s: %w", backup, err)
		}
	}
	return nil
}

func httpGet(ctx context.Context, client *http.Client, rawURL string) (*http.Response, error) {
	if client == nil {
		client = http.DefaultClient
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "open-pos-launcher")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("GET %s returned HTTP %d", rawURL, resp.StatusCode)
	}
	return resp, nil
}
