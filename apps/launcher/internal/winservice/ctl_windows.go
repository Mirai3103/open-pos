//go:build windows

package winservice

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
	"golang.org/x/sys/windows"
)

var (
	modShell32          = windows.NewLazySystemDLL("shell32.dll")
	procShellExecuteExW = modShell32.NewProc("ShellExecuteExW")
)

const (
	seeMaskNoCloseProcess = 0x00000040
	seeMaskNoAsync        = 0x00000100
)

type shellExecuteInfoW struct {
	cbSize         uint32
	fMask          uint32
	hwnd           uintptr
	lpVerb         *uint16
	lpFile         *uint16
	lpParameters   *uint16
	lpDirectory    *uint16
	nShow          int32
	hInstApp       uintptr
	lpIDList       uintptr
	lpClass        *uint16
	hkeyClass      uintptr
	dwHotKey       uint32
	hIconOrMonitor uintptr
	hProcess       windows.Handle
}

// RunElevatedCtl launches launcherExe elevated via ShellExecuteExW("runas"), waits
// synchronously for completion, and reads the structured CtlResult JSON.
func RunElevatedCtl(ctx context.Context, launcherExe string, req CtlRequest) (CtlResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return CtlResult{}, err
	}
	layout := workspace.NewLayout(req.DataDir)
	_ = os.MkdirAll(layout.TmpDir, 0o755)
	var rnd [8]byte
	_, _ = rand.Read(rnd[:])
	resultPath := filepath.Join(layout.TmpDir, "svc-ctl-"+hex.EncodeToString(rnd[:])+".json")
	defer os.Remove(resultPath)

	args := []string{
		"--service-ctl=" + string(req.Action),
		"--data-dir", layout.Root,
		"--source-exe", launcherExe,
		"--result-file", resultPath,
	}
	if strings.TrimSpace(req.PostgresService) != "" {
		args = append(args, "--pg-service", req.PostgresService)
	}
	if strings.TrimSpace(req.ServerService) != "" {
		args = append(args, "--server-service", req.ServerService)
	}
	if strings.TrimSpace(req.AgentService) != "" {
		args = append(args, "--agent-service", req.AgentService)
	}
	paramLine := joinWindowsArgs(args)

	verbPtr, err := windows.UTF16PtrFromString("runas")
	if err != nil {
		return CtlResult{}, err
	}
	exePtr, err := windows.UTF16PtrFromString(launcherExe)
	if err != nil {
		return CtlResult{}, err
	}
	paramsPtr, err := windows.UTF16PtrFromString(paramLine)
	if err != nil {
		return CtlResult{}, err
	}

	sei := shellExecuteInfoW{
		cbSize:       uint32(unsafe.Sizeof(shellExecuteInfoW{})),
		fMask:        seeMaskNoCloseProcess | seeMaskNoAsync,
		lpVerb:       verbPtr,
		lpFile:       exePtr,
		lpParameters: paramsPtr,
		nShow:        windows.SW_HIDE,
	}
	r1, _, callErr := procShellExecuteExW.Call(uintptr(unsafe.Pointer(&sei)))
	runtime.KeepAlive(&sei)
	runtime.KeepAlive(verbPtr)
	runtime.KeepAlive(exePtr)
	runtime.KeepAlive(paramsPtr)
	if r1 == 0 {
		if errors.Is(callErr, syscall.Errno(windows.ERROR_CANCELLED)) {
			return CtlResult{}, ErrElevationCancelled
		}
		return CtlResult{}, fmt.Errorf("không thể nâng quyền quản trị (UAC): %w", callErr)
	}
	if sei.hProcess != 0 {
		defer windows.CloseHandle(sei.hProcess)
		for {
			event, werr := windows.WaitForSingleObject(sei.hProcess, 100)
			if event == windows.WAIT_OBJECT_0 {
				break
			}
			if event == uint32(windows.WAIT_TIMEOUT) {
				if cerr := ctx.Err(); cerr != nil {
					return CtlResult{}, cerr
				}
				continue
			}
			if werr != nil {
				return CtlResult{}, fmt.Errorf("chờ tiến trình quản trị: %w", werr)
			}
			return CtlResult{}, fmt.Errorf("chờ tiến trình quản trị thất bại (trạng thái %d)", event)
		}
	}

	raw, err := os.ReadFile(resultPath)
	if err != nil {
		return CtlResult{}, fmt.Errorf("%w: không đọc được kết quả cài đặt (%v)", ErrHelperFailed, err)
	}
	var res CtlResult
	if err := json.Unmarshal(raw, &res); err != nil {
		return CtlResult{}, fmt.Errorf("%w: phản hồi không hợp lệ (%v)", ErrHelperFailed, err)
	}
	if !res.OK {
		return res, fmt.Errorf("%w: %s", ErrHelperFailed, res.Error)
	}
	return res, nil
}

func joinWindowsArgs(args []string) string {
	escaped := make([]string, len(args))
	for i, a := range args {
		escaped[i] = windows.EscapeArg(a)
	}
	return strings.Join(escaped, " ")
}
