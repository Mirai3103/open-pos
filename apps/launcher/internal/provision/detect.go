package provision

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

type SourceKind string

const (
	SourceInstalled     SourceKind = "installed"
	SourceSibling       SourceKind = "sibling"
	SourceLocalOverride SourceKind = "local"
	SourceOnline        SourceKind = "online"
)

type ComponentDetection struct {
	Kind      SourceKind
	LocalPath string
	Detail    string
}

type Detection struct {
	Postgres ComponentDetection
	Server   ComponentDetection
}

func Detect(layout workspace.Layout, exeDir string) Detection {
	insp := workspace.Inspect(layout.Root)
	var det Detection

	if insp.HasPostgresBin {
		det.Postgres = ComponentDetection{
			Kind:      SourceInstalled,
			LocalPath: layout.PostgresDir,
			Detail:    "Đã cài sẵn trong thư mục dữ liệu",
		}
	} else if sib := findSiblingPostgres(exeDir); sib != "" {
		det.Postgres = ComponentDetection{
			Kind:      SourceSibling,
			LocalPath: sib,
			Detail:    "Tìm thấy cạnh Launcher: " + filepath.Base(sib),
		}
	} else {
		det.Postgres = ComponentDetection{
			Kind:   SourceOnline,
			Detail: "Tải tự động PostgreSQL 18 (EnterpriseDB)",
		}
	}

	if insp.HasServerExe {
		det.Server = ComponentDetection{
			Kind:      SourceInstalled,
			LocalPath: layout.ServerExe,
			Detail:    "Đã cài sẵn trong thư mục dữ liệu",
		}
	} else if sib := findSiblingServer(exeDir); sib != "" {
		det.Server = ComponentDetection{
			Kind:      SourceSibling,
			LocalPath: sib,
			Detail:    "Tìm thấy cạnh Launcher: " + filepath.Base(sib),
		}
	} else {
		det.Server = ComponentDetection{
			Kind:   SourceOnline,
			Detail: "Tải bản mới nhất từ GitHub Releases",
		}
	}

	return det
}

func findSiblingPostgres(exeDir string) string {
	if exeDir == "" {
		return ""
	}
	if entries, err := os.ReadDir(exeDir); err == nil {
		for _, e := range entries {
			name := strings.ToLower(e.Name())
			if !e.IsDir() && strings.HasPrefix(name, "postgresql-18") && strings.HasSuffix(name, ".zip") {
				return filepath.Join(exeDir, e.Name())
			}
		}
	}
	pgDir := filepath.Join(exeDir, "postgres")
	if st, err := os.Stat(filepath.Join(pgDir, "bin", "pg_ctl.exe")); err == nil && !st.IsDir() {
		return pgDir
	}
	return ""
}

func findSiblingServer(exeDir string) string {
	if exeDir == "" {
		return ""
	}
	direct := filepath.Join(exeDir, "open-pos.exe")
	if st, err := os.Stat(direct); err == nil && !st.IsDir() {
		return direct
	}
	if entries, err := os.ReadDir(exeDir); err == nil {
		for _, e := range entries {
			name := strings.ToLower(e.Name())
			if !e.IsDir() && strings.HasPrefix(name, "open-pos_") && strings.HasSuffix(name, "_windows_amd64.zip") {
				return filepath.Join(exeDir, e.Name())
			}
		}
	}
	return ""
}
