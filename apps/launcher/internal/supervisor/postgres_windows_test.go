//go:build windows

package supervisor

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

func buildFakePGCtl(t *testing.T, outExe string) {
	t.Helper()
	srcDir := t.TempDir()
	src := `package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

func main() {
	if len(os.Args) >= 2 && os.Args[1] == "--child" {
		time.Sleep(15 * time.Second)
		return
	}
	var pgData string
	for i := 1; i < len(os.Args)-1; i++ {
		if os.Args[i] == "-D" {
			pgData = os.Args[i+1]
		}
	}
	if os.Getenv("FAKE_PGCTL_FAIL") == "1" {
		os.Exit(1)
	}
	self, err := os.Executable()
	if err != nil {
		os.Exit(2)
	}
	// Spawn a background grandchild inheriting Stdout/Stderr, matching Windows pg_ctl -> postgres.exe behavior.
	child := exec.Command(self, "--child")
	child.Stdout = os.Stdout
	child.Stderr = os.Stderr
	if err := child.Start(); err != nil {
		os.Exit(3)
	}
	if pgData != "" {
		_ = os.WriteFile(filepath.Join(pgData, "postmaster.pid"), []byte(fmt.Sprintf("%d\n", child.Process.Pid)), 0o644)
	}
	os.Exit(0)
}
`
	srcFile := filepath.Join(srcDir, "main.go")
	if err := os.WriteFile(srcFile, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "build", "-o", outExe, srcFile)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build fake pg_ctl: %v\n%s", err, out)
	}
}

func TestLocalBackend_StartPGDoesNotHangOnInheritedStdio(t *testing.T) {
	layout := workspace.NewLayout(t.TempDir())
	if err := layout.EnsureDirs(); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(layout.PostgresBinDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(layout.PGDataDir, 0o755); err != nil {
		t.Fatal(err)
	}

	buildFakePGCtl(t, filepath.Join(layout.PostgresBinDir, "pg_ctl.exe"))

	lb := &localBackend{
		layout:     layout,
		cfg:        config.Default(),
		serverLogs: NewLogBuffer(10, nil),
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	start := time.Now()
	pid, err := lb.startPG(ctx)
	elapsed := time.Since(start)
	if pid > 0 {
		t.Cleanup(func() {
			if p, perr := os.FindProcess(pid); perr == nil {
				_ = p.Kill()
			}
		})
	}
	if err != nil {
		t.Fatalf("startPG() returned error (likely hung waiting on inherited stdout/stderr pipe): %v", err)
	}
	if elapsed > 2*time.Second {
		t.Fatalf("startPG() took %v (> 2s) — waited on grandchild inheriting stdout/stderr pipe", elapsed)
	}
	if pid <= 0 {
		t.Fatalf("startPG() returned pid=%d, want > 0", pid)
	}
}

func TestLocalBackend_StartPGErrorIncludesPostgresLogTail(t *testing.T) {
	layout := workspace.NewLayout(t.TempDir())
	if err := layout.EnsureDirs(); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(layout.PostgresBinDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(layout.PGDataDir, 0o755); err != nil {
		t.Fatal(err)
	}

	buildFakePGCtl(t, filepath.Join(layout.PostgresBinDir, "pg_ctl.exe"))
	if err := os.WriteFile(layout.PostgresLog, []byte("line 1\nFATAL: could not bind IPv4 port "+strconv.Itoa(15432)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_PGCTL_FAIL", "1")

	lb := &localBackend{
		layout:     layout,
		cfg:        config.Default(),
		serverLogs: NewLogBuffer(10, nil),
	}

	_, err := lb.startPG(context.Background())
	if err == nil {
		t.Fatal("startPG() expected error, got nil")
	}
	if !strings.Contains(err.Error(), "could not bind IPv4 port 15432") {
		t.Fatalf("startPG() error = %q, want postgres.log tail included", err.Error())
	}
}
