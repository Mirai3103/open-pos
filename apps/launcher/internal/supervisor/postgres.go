package supervisor

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

type localBackend struct {
	mu         sync.Mutex
	layout     workspace.Layout
	cfg        config.Config
	serverLogs *LogBuffer
	job        *processJob
	serverCmd  *exec.Cmd
	serverDone chan struct{}
}

func newLocalBackend(layout workspace.Layout, cfg config.Config, serverLogs *LogBuffer) (*localBackend, error) {
	job, err := newKillOnCloseJob()
	if err != nil {
		return nil, err
	}
	return &localBackend{
		layout:     layout,
		cfg:        cfg,
		serverLogs: serverLogs,
		job:        job,
	}, nil
}

func (b *localBackend) updateConfig(cfg config.Config) {
	b.mu.Lock()
	b.cfg = cfg
	b.mu.Unlock()
}

func (b *localBackend) getConfig() config.Config {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.cfg
}

func (b *localBackend) close() error {
	return b.job.Close()
}

func (b *localBackend) startPG(ctx context.Context) (int, error) {
	cfg := b.getConfig()
	// Adopt running instance if postmaster.pid belongs to an active process and pg_isready succeeds.
	if pid := readPostmasterPID(b.layout.PGDataDir); pid > 0 && isPIDAlive(pid) {
		if ok, _ := b.checkPG(ctx); ok {
			return pid, nil
		}
	}
	_ = RotateIfLarger(b.layout.PostgresLog, 10*1024*1024, 5)

	pgCtl := filepath.Join(b.layout.PostgresBinDir, "pg_ctl.exe")
	opts := fmt.Sprintf("-p %d -h 127.0.0.1", cfg.Postgres.Port)
	cmd := exec.CommandContext(ctx, pgCtl,
		"-D", b.layout.PGDataDir,
		"-l", b.layout.PostgresLog,
		"-o", opts,
		"-w", "-t", "30",
		"start",
	)
	HideConsoleWindow(cmd)
	// Never use CombinedOutput() here: on Windows, pg_ctl spawns postgres.exe and its
	// background workers which inherit stdout/stderr pipe handles, causing Go's pipe
	// reader goroutine to hang indefinitely until PostgreSQL stops.
	if err := cmd.Run(); err != nil {
		if tail := readLogTail(b.layout.PostgresLog, 6); tail != "" {
			return 0, fmt.Errorf("pg_ctl start failed: %w (%s)", err, config.RedactSecrets(tail))
		}
		return 0, fmt.Errorf("pg_ctl start failed: %w", err)
	}
	return readPostmasterPID(b.layout.PGDataDir), nil
}

func readLogTail(path string, maxLines int) string {
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return ""
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if maxLines > 0 && len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
	}
	for i, l := range lines {
		lines[i] = strings.TrimSpace(l)
	}
	return strings.TrimSpace(strings.Join(lines, " | "))
}

func (b *localBackend) stopPG(ctx context.Context) error {
	if pid := readPostmasterPID(b.layout.PGDataDir); pid <= 0 || !isPIDAlive(pid) {
		return nil
	}
	pgCtl := filepath.Join(b.layout.PostgresBinDir, "pg_ctl.exe")
	cmd := exec.CommandContext(ctx, pgCtl, "-D", b.layout.PGDataDir, "-m", "fast", "-w", "-t", "15", "stop")
	HideConsoleWindow(cmd)
	if err := cmd.Run(); err != nil {
		imm := exec.CommandContext(ctx, pgCtl, "-D", b.layout.PGDataDir, "-m", "immediate", "-w", "-t", "10", "stop")
		HideConsoleWindow(imm)
		if out, ierr := imm.CombinedOutput(); ierr != nil {
			return fmt.Errorf("pg_ctl stop failed: %w (%s)", ierr, strings.TrimSpace(string(out)))
		}
	}
	return nil
}

func (b *localBackend) checkPG(ctx context.Context) (bool, int) {
	cfg := b.getConfig()
	pid := readPostmasterPID(b.layout.PGDataDir)
	cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	pgIsReady := filepath.Join(b.layout.PostgresBinDir, "pg_isready.exe")
	cmd := exec.CommandContext(cctx, pgIsReady,
		"-h", "127.0.0.1",
		"-p", strconv.Itoa(cfg.Postgres.Port),
		"-U", cfg.Postgres.User,
		"-d", cfg.Postgres.Database,
	)
	HideConsoleWindow(cmd)
	if err := cmd.Run(); err != nil {
		return false, pid
	}
	return true, pid
}

func readPostmasterPID(pgDataDir string) int {
	f, err := os.Open(filepath.Join(pgDataDir, "postmaster.pid"))
	if err != nil {
		return 0
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	if !sc.Scan() {
		return 0
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(sc.Text()))
	return pid
}
