//go:build windows

package uninstall

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

const selfDeletePowerShellScript = `
$pidVal = [int]$env:OPENPOS_UNINSTALL_PID
$exe = $env:OPENPOS_UNINSTALL_EXE
$dir = $env:OPENPOS_UNINSTALL_DIR
for ($i = 0; $i -lt 60; $i++) {
  if (-not (Get-Process -Id $pidVal -ErrorAction SilentlyContinue)) { break }
  Start-Sleep -Milliseconds 250
}
for ($i = 0; $i -lt 40; $i++) {
  if ([string]::IsNullOrWhiteSpace($exe) -or -not (Test-Path -LiteralPath $exe)) { break }
  try {
    Remove-Item -LiteralPath $exe -Force -ErrorAction Stop
    break
  } catch {
    Start-Sleep -Milliseconds 250
  }
}
if (-not [string]::IsNullOrWhiteSpace($dir) -and (Test-Path -LiteralPath $dir)) {
  try { [System.IO.Directory]::Delete($dir, $false) } catch {}
}
`

// ScheduleSelfDelete spawns a detached, hidden PowerShell process rooted in
// os.TempDir() that waits for the current process to exit, deletes exePath,
// and optionally removes removeDirIfEmpty if it is empty.
func ScheduleSelfDelete(exePath string, removeDirIfEmpty string) error {
	if strings.TrimSpace(exePath) == "" {
		return fmt.Errorf("missing executable path")
	}
	absExe, err := filepath.Abs(exePath)
	if err != nil {
		return err
	}
	absDir := ""
	if strings.TrimSpace(removeDirIfEmpty) != "" {
		absDir, err = filepath.Abs(removeDirIfEmpty)
		if err != nil {
			return err
		}
	}

	cmd := buildSelfDeleteCmd(os.Getpid(), absExe, absDir)
	if err := cmd.Start(); err != nil {
		return err
	}
	if cmd.Process != nil {
		_ = cmd.Process.Release()
	}
	return nil
}

func buildSelfDeleteCmd(pid int, exePath, emptyDir string) *exec.Cmd {
	cmd := exec.Command("powershell.exe",
		"-NoProfile",
		"-NonInteractive",
		"-WindowStyle", "Hidden",
		"-Command", selfDeletePowerShellScript,
	)
	cmd.Dir = os.TempDir()
	cmd.Env = buildSelfDeleteEnv(os.Environ(), pid, exePath, emptyDir)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: windows.CREATE_NO_WINDOW | windows.CREATE_NEW_PROCESS_GROUP,
	}
	return cmd
}
