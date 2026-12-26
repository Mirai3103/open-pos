package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os/exec"
	"strings"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
)

const (
	managerCommandTimeout = 30 * time.Second
	// A server without these commands rejects the flag while parsing it.
	exitUnknownFlag = 2
)

// ErrServerTooOld means the installed server cannot reset a PIN.
var ErrServerTooOld = errors.New("phiên bản server này chưa hỗ trợ đặt lại PIN; hãy cập nhật server")

// Manager is an enabled Manager whose PIN can be reset from the host.
type Manager struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
	LoginCode   string `json:"login_code"`
}

type managerCommand struct {
	Exe, Dir  string
	Args, Env []string
	Stdin     []byte
}

type managerResult struct {
	Stdout, Stderr []byte
	ExitCode       int
}

// runManagerProcess runs the server program once. A non-zero exit is a result,
// not an error.
func runManagerProcess(ctx context.Context, command managerCommand) (managerResult, error) {
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, command.Exe, command.Args...)
	supervisor.HideConsoleWindow(cmd)
	cmd.Dir, cmd.Env = command.Dir, command.Env
	cmd.Stdin, cmd.Stdout, cmd.Stderr = bytes.NewReader(command.Stdin), &stdout, &stderr
	err := cmd.Run()
	result := managerResult{Stdout: stdout.Bytes(), Stderr: stderr.Bytes()}
	var exit *exec.ExitError
	if errors.As(err, &exit) && ctx.Err() == nil {
		result.ExitCode = exit.ExitCode()
		return result, nil
	}
	return result, err
}

// ListManagers returns the enabled Managers, starting PostgreSQL if needed.
func (c *Coordinator) ListManagers(ctx context.Context) ([]Manager, error) {
	out, err := c.managerServerCommand(ctx, "--list-managers", nil, "")
	if err != nil {
		return nil, err
	}
	var managers []Manager
	if err := json.Unmarshal(out, &managers); err != nil {
		return nil, fmt.Errorf("không đọc được danh sách Quản lý: %w", err)
	}
	return managers, nil
}

// ResetManagerPIN sets a new PIN for a Manager and signs them out everywhere.
// The PIN is passed only on standard input.
func (c *Coordinator) ResetManagerPIN(ctx context.Context, id, pin string) error {
	input, err := json.Marshal(struct {
		StaffID string `json:"staff_id"`
		PIN     string `json:"pin"`
	}{id, pin})
	if err != nil {
		return errors.New("không chuẩn bị được yêu cầu đặt lại PIN")
	}
	if _, err := c.managerServerCommand(ctx, "--reset-manager-pin", input, pin); err != nil {
		return err
	}
	slog.Info("đã đặt lại mã PIN Quản lý từ Launcher", "staff_identity_id", id)
	return nil
}

// managerServerCommand runs one server command. secret is removed from any
// error it reports.
func (c *Coordinator) managerServerCommand(ctx context.Context, flag string, stdin []byte, secret string) ([]byte, error) {
	if c.Uninstalling() {
		return nil, errUninstalling
	}
	if err := c.acquireOps(ctx); err != nil {
		return nil, err
	}
	defer c.releaseOps()
	if c.isClosed() {
		return nil, errCoordinatorClosed
	}
	layout := c.Layout()
	if layout.Root == "" {
		return nil, errors.New("chưa có thư mục dữ liệu")
	}
	if err := (supervisorControl{c: c}).EnsurePostgres(ctx); err != nil {
		return nil, fmt.Errorf("không bật được PostgreSQL: %w", err)
	}

	runCtx, cancel := context.WithTimeout(ctx, managerCommandTimeout)
	defer cancel()
	res, err := c.runManagerCommand(runCtx, managerCommand{
		Exe: layout.ServerExe, Dir: layout.ServerDir, Args: []string{flag}, Stdin: stdin,
	})
	if err != nil {
		return nil, fmt.Errorf("không chạy được server: %w", err)
	}
	switch res.ExitCode {
	case 0:
		return res.Stdout, nil
	case exitUnknownFlag:
		return nil, ErrServerTooOld
	}
	message := strings.TrimSpace(string(res.Stderr))
	if secret != "" {
		message = strings.ReplaceAll(message, secret, "***")
	}
	if message == "" {
		message = fmt.Sprintf("server thoát với mã %d", res.ExitCode)
	}
	return nil, errors.New(config.RedactSecrets(message))
}
