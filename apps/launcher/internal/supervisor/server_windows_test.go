//go:build windows

package supervisor

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

func TestLocalBackend_StartServerAssignPIDFailureCleansChild(t *testing.T) {
	sysRoot := os.Getenv("SystemRoot")
	if sysRoot == "" {
		sysRoot = `C:\Windows`
	}
	exe := filepath.Join(sysRoot, "System32", "whoami.exe")
	if _, err := os.Stat(exe); err != nil {
		t.Skipf("whoami.exe not found: %v", err)
	}
	layout := workspace.NewLayout(t.TempDir())
	if err := layout.EnsureDirs(); err != nil {
		t.Fatal(err)
	}
	layout.ServerExe = exe
	lb := &localBackend{
		layout:     layout,
		cfg:        config.Default(),
		serverLogs: NewLogBuffer(10, nil),
		job:        &processJob{closed: true},
	}
	pid, err := lb.startServer(context.Background(), nil)
	if err == nil || pid != 0 {
		t.Fatalf("startServer() = (pid=%d, err=%v), want error with AssignPID failure", pid, err)
	}
	lb.mu.Lock()
	defer lb.mu.Unlock()
	if lb.serverCmd != nil || lb.serverDone != nil {
		t.Fatalf("server state not cleared: cmd=%v done=%v", lb.serverCmd, lb.serverDone)
	}
}
