//go:build windows

package uninstall

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func TestBuildSelfDeleteCmd_WindowsFlagsAndEnv(t *testing.T) {
	exe := `E:\Quán Cà Phê & POS\open-pos-launcher.exe`
	dir := `E:\Quán Cà Phê & POS`

	cmd := buildSelfDeleteCmd(4242, exe, dir)
	if cmd == nil {
		t.Fatal("expected non-nil *exec.Cmd")
	}
	if cmd.Dir != os.TempDir() {
		t.Fatalf("Dir = %q, want %q", cmd.Dir, os.TempDir())
	}
	if cmd.SysProcAttr == nil {
		t.Fatal("expected non-nil SysProcAttr")
	}
	if !cmd.SysProcAttr.HideWindow {
		t.Fatal("expected SysProcAttr.HideWindow == true")
	}
	wantFlags := uint32(windows.CREATE_NO_WINDOW | windows.CREATE_NEW_PROCESS_GROUP)
	if cmd.SysProcAttr.CreationFlags != wantFlags {
		t.Fatalf("SysProcAttr.CreationFlags = 0x%x, want 0x%x", cmd.SysProcAttr.CreationFlags, wantFlags)
	}

	joined := strings.Join(cmd.Env, "\n")
	for _, want := range []string{
		"OPENPOS_UNINSTALL_PID=4242",
		"OPENPOS_UNINSTALL_EXE=" + filepath.Clean(exe),
		"OPENPOS_UNINSTALL_DIR=" + filepath.Clean(dir),
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("expected cmd.Env to contain %q, got:\n%s", want, joined)
		}
	}
}
