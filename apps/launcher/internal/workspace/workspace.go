package workspace

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	PrefKeyDataDir      = "data_dir"
	DefaultWindowsDir   = `C:\OpenPOS`
	minRequiredFreeByte = 500 * 1024 * 1024
	warnLowFreeByte     = 2 * 1024 * 1024 * 1024
)

// Layout defines every managed file and directory inside a workspace <DataDir>.
type Layout struct {
	Root                  string
	ConfigFile            string
	RuntimeDir            string
	TmpDir                string
	UpdatesDir            string
	PostgresDir           string
	PostgresBinDir        string
	ServerDir             string
	ServerExe             string
	ServerPrevExe         string
	ServerEnvFile         string
	ServiceDir            string
	ServiceExe            string
	UpdateJournalFile     string
	TunnelDir             string
	CloudflaredExe        string
	TunnelTokenFile       string
	TunnelConfigFile      string
	TunnelCredentialsFile string
	// AgentDir holds what the Launcher and the background agent share.
	AgentDir        string
	JobsLock        string
	StageLock       string
	OwnerLock       string
	AgentStatusFile string
	AgentLog        string
	DataDir         string
	PGDataDir       string
	MediaDir        string
	BackupsDir      string
	LogsDir         string
	LauncherLog     string
	PostgresLog     string
	ServerLog       string
}

func NewLayout(root string) Layout {
	clean := filepath.Clean(root)
	runtimeDir := filepath.Join(clean, "runtime")
	tmpDir := filepath.Join(runtimeDir, ".tmp")
	pgDir := filepath.Join(runtimeDir, "postgres")
	serverDir := filepath.Join(runtimeDir, "server")
	serviceDir := filepath.Join(runtimeDir, "service")
	tunnelDir := filepath.Join(runtimeDir, "tunnel")
	agentDir := filepath.Join(runtimeDir, "agent")
	dataDir := filepath.Join(clean, "data")
	logsDir := filepath.Join(clean, "logs")

	return Layout{
		Root:                  clean,
		ConfigFile:            filepath.Join(clean, "launcher.json"),
		RuntimeDir:            runtimeDir,
		TmpDir:                tmpDir,
		UpdatesDir:            filepath.Join(tmpDir, "updates"),
		PostgresDir:           pgDir,
		PostgresBinDir:        filepath.Join(pgDir, "bin"),
		ServerDir:             serverDir,
		ServerExe:             filepath.Join(serverDir, "open-pos.exe"),
		ServerPrevExe:         filepath.Join(serverDir, "open-pos.exe.prev"),
		ServerEnvFile:         filepath.Join(serverDir, ".env"),
		ServiceDir:            serviceDir,
		ServiceExe:            filepath.Join(serviceDir, "open-pos-service.exe"),
		UpdateJournalFile:     filepath.Join(runtimeDir, ".update-journal.json"),
		TunnelDir:             tunnelDir,
		CloudflaredExe:        filepath.Join(tunnelDir, "cloudflared.exe"),
		TunnelTokenFile:       filepath.Join(tunnelDir, "token.dat"),
		TunnelConfigFile:      filepath.Join(tunnelDir, "cloudflared.yml"),
		TunnelCredentialsFile: filepath.Join(tunnelDir, "credentials.json"),
		AgentDir:              agentDir,
		JobsLock:              filepath.Join(agentDir, "jobs.lock"),
		StageLock:             filepath.Join(agentDir, "stage.lock"),
		OwnerLock:             filepath.Join(agentDir, "owner.lock"),
		AgentStatusFile:       filepath.Join(agentDir, "status.json"),
		AgentLog:              filepath.Join(logsDir, "agent.log"),
		DataDir:               dataDir,
		PGDataDir:             filepath.Join(dataDir, "pgdata"),
		MediaDir:              filepath.Join(dataDir, "media"),
		BackupsDir:            filepath.Join(clean, "backups"),
		LogsDir:               logsDir,
		LauncherLog:           filepath.Join(logsDir, "launcher.log"),
		PostgresLog:           filepath.Join(logsDir, "postgres.log"),
		ServerLog:             filepath.Join(logsDir, "server.log"),
	}
}

func (l Layout) EnsureDirs() error {
	dirs := []string{
		l.Root,
		l.RuntimeDir,
		l.TmpDir,
		l.PostgresDir,
		l.ServerDir,
		l.AgentDir,
		l.DataDir,
		l.MediaDir,
		l.BackupsDir,
		l.LogsDir,
	}
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return fmt.Errorf("create workspace dir %s: %w", d, err)
		}
	}
	return nil
}

type ValidationResult struct {
	Valid     bool
	FreeBytes uint64
	Error     string
	Warnings  []string
}

func ValidateTarget(dir string) ValidationResult {
	trimmed := strings.TrimSpace(dir)
	if trimmed == "" {
		return ValidationResult{Error: "Vui lòng chọn thư mục dữ liệu."}
	}
	abs, err := filepath.Abs(trimmed)
	if err != nil {
		return ValidationResult{Error: fmt.Sprintf("Đường dẫn không hợp lệ: %v", err)}
	}

	probeDir := ""
	cur := abs
	for {
		st, err := os.Stat(cur)
		if err == nil {
			if !st.IsDir() {
				if cur == abs {
					return ValidationResult{Error: fmt.Sprintf("Đường dẫn %q đã tồn tại nhưng là tệp tin, không phải thư mục.", abs)}
				}
				return ValidationResult{Error: fmt.Sprintf("Không thể dùng %q làm thư mục dữ liệu vì %q là tệp tin.", abs, cur)}
			}
			probeDir = cur
			break
		}
		if !os.IsNotExist(err) {
			return ValidationResult{Error: fmt.Sprintf("Không kiểm tra được đường dẫn %q: %v", cur, err)}
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return ValidationResult{Error: "Ổ đĩa hoặc thư mục cha không tồn tại."}
		}
		cur = parent
	}

	// Probe write permissions without leaving artifacts behind.
	checkDir := probeDir
	if err := probeWritable(checkDir); err != nil {
		return ValidationResult{Error: fmt.Sprintf("Không có quyền ghi vào thư mục này: %v", err)}
	}

	freeBytes, err := freeDiskSpace(checkDir)
	if err != nil {
		return ValidationResult{Error: fmt.Sprintf("Không kiểm tra được dung lượng đĩa trống: %v", err)}
	}
	if freeBytes < minRequiredFreeByte {
		return ValidationResult{
			FreeBytes: freeBytes,
			Error:     "Dung lượng ổ đĩa trống dưới 500 MB. Vui lòng chọn ổ đĩa khác.",
		}
	}

	var warnings []string
	if freeBytes < warnLowFreeByte {
		warnings = append(warnings, "Ổ đĩa còn dưới 2 GB trống; nên chọn ổ đĩa rộng hơn cho dữ liệu quán.")
	}
	lower := strings.ToLower(abs)
	for _, risky := range []string{`\program files`, `\windows`, `\downloads`, `\temp`, `/downloads`, `/tmp`} {
		if strings.Contains(lower, risky) {
			warnings = append(warnings, "Không nên lưu dữ liệu quán trong Program Files, Windows, Downloads hoặc Temp.")
			break
		}
	}

	return ValidationResult{
		Valid:     true,
		FreeBytes: freeBytes,
		Warnings:  warnings,
	}
}

type Inspection struct {
	HasConfig               bool
	HasPGData               bool
	HasPostgresBin          bool
	HasServerExe            bool
	HasExistingInstallation bool
}

func Inspect(dir string) Inspection {
	l := NewLayout(dir)
	insp := Inspection{
		HasConfig:      fileExists(l.ConfigFile),
		HasPGData:      fileExists(filepath.Join(l.PGDataDir, "PG_VERSION")),
		HasPostgresBin: hasPostgresExecutables(l.PostgresBinDir),
		HasServerExe:   fileExists(l.ServerExe),
	}
	insp.HasExistingInstallation = insp.HasConfig && insp.HasPGData
	return insp
}

// ResolvePointer picks portable sibling launcher.json first, else preferences pointer.
func ResolvePointer(exeDir string, getPref func(key string) (string, bool)) (string, bool) {
	if exeDir != "" && fileExists(filepath.Join(exeDir, "launcher.json")) {
		return filepath.Clean(exeDir), true
	}
	if getPref != nil {
		if dir, ok := getPref(PrefKeyDataDir); ok && strings.TrimSpace(dir) != "" && dirExists(dir) {
			return filepath.Clean(dir), false
		}
	}
	return "", false
}

func hasPostgresExecutables(binDir string) bool {
	for _, name := range []string{"pg_ctl.exe", "initdb.exe", "postgres.exe", "pg_isready.exe", "createdb.exe"} {
		if !fileExists(filepath.Join(binDir, name)) {
			return false
		}
	}
	return true
}

func dirExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func probeWritable(dir string) error {
	f, err := os.CreateTemp(dir, ".openpos-write-probe-*")
	if err != nil {
		return err
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return nil
}

// FreeDiskSpace returns bytes available to the current user on dir's volume.
func FreeDiskSpace(dir string) (uint64, error) { return freeDiskSpace(dir) }
