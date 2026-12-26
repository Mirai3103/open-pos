//go:build windows

package winservice

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/brand"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
)

type windowsServiceHandler struct {
	proc ManagedProcess
}

func (h *windowsServiceHandler) Execute(_ []string, r <-chan svc.ChangeRequest, changes chan<- svc.Status) (bool, uint32) {
	cmds := make(chan HostCommand, 4)
	statuses := make(chan HostStatus, 16)
	execDone := make(chan struct{})
	defer close(execDone)

	go func() {
		defer close(cmds)
		for {
			select {
			case <-execDone:
				return
			case req, ok := <-r:
				if !ok {
					return
				}
				var mapped HostCommand
				var terminal bool
				switch req.Cmd {
				case svc.Interrogate:
					mapped = HostCmdInterrogate
				case svc.Stop:
					mapped = HostCmdStop
					terminal = true
				case svc.Shutdown:
					mapped = HostCmdShutdown
					terminal = true
				default:
					continue
				}
				select {
				case cmds <- mapped:
					if terminal {
						return
					}
				case <-execDone:
					return
				}
			}
		}
	}()

	done := make(chan struct{})
	go func() {
		defer close(done)
		for st := range statuses {
			if st.State == StateStopped {
				continue
			}
			changes <- mapToSVCStatus(st)
		}
	}()

	specEC, code := RunHostStateMachine(h.proc, cmds, statuses, 2*time.Second)
	close(statuses)
	<-done
	return specEC, code
}

func mapToSVCStatus(st HostStatus) svc.Status {
	var out svc.Status
	switch st.State {
	case StateStartPending:
		out.State = svc.StartPending
		out.CheckPoint = st.CheckPoint
		out.WaitHint = uint32(st.WaitHint / time.Millisecond)
	case StateRunning:
		out.State = svc.Running
		out.Accepts = svc.AcceptStop | svc.AcceptShutdown
	case StateStopPending:
		out.State = svc.StopPending
		out.CheckPoint = st.CheckPoint
		out.WaitHint = uint32(st.WaitHint / time.Millisecond)
	default:
		out.State = svc.Stopped
	}
	return out
}

func runPlatformServiceHost(role, dataDir string, newAgent func(string) ManagedProcess) error {
	layout := workspace.NewLayout(dataDir)
	cfg, err := config.Load(layout.ConfigFile)
	if err != nil {
		return err
	}
	mode := cfg.ServiceMode
	names := ResolveNames(brand.Current().AppName, mode.PostgresServiceName, mode.ServerServiceName, mode.AgentServiceName)

	var (
		svcName string
		proc    ManagedProcess
	)
	switch role {
	case RolePostgres:
		svcName = names.PostgresName
		proc = &pgManagedProcess{layout: layout}
	case RoleServer:
		svcName = names.ServerName
		proc = &serverManagedProcess{layout: layout}
	case RoleAgent:
		if newAgent == nil {
			return fmt.Errorf("no agent in this build")
		}
		svcName = names.AgentName
		proc = newAgent(layout.Root)
	default:
		return fmt.Errorf("unknown service role: %q", role)
	}
	return svc.Run(svcName, &windowsServiceHandler{proc: proc})
}

type pgManagedProcess struct {
	layout workspace.Layout
}

func (p *pgManagedProcess) Start(ctx context.Context) (<-chan error, error) {
	cfg, err := config.Load(p.layout.ConfigFile)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(p.layout.LogsDir, 0o755); err != nil {
		return nil, fmt.Errorf("tạo thư mục logs: %w", err)
	}
	rotateIfLarger(p.layout.PostgresLog, 10*1024*1024, 5)

	pgCtl := filepath.Join(p.layout.PostgresBinDir, "pg_ctl.exe")
	opts := fmt.Sprintf("-p %d -h 127.0.0.1", cfg.Postgres.Port)
	cmd := exec.CommandContext(ctx, pgCtl,
		"-D", p.layout.PGDataDir,
		"-l", p.layout.PostgresLog,
		"-o", opts,
		"-w", "-t", "30",
		"start",
	)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	// Never use CombinedOutput(): postgres.exe background workers inherit pipe handles on Windows.
	if err := cmd.Run(); err != nil {
		return nil, err
	}

	if err := waitForPGReady(ctx, p.layout, cfg, 30*time.Second); err != nil {
		_ = p.Stop(context.Background())
		return nil, err
	}
	pid := readPostmasterPID(p.layout.PGDataDir)
	if pid <= 0 {
		_ = p.Stop(context.Background())
		return nil, fmt.Errorf("missing postmaster.pid after pg_ctl start")
	}
	procHandle, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		_ = p.Stop(context.Background())
		return nil, fmt.Errorf("OpenProcess(postgres pid %d): %w", pid, err)
	}
	exitCh := make(chan error, 1)
	go func() {
		defer windows.CloseHandle(procHandle)
		_, werr := windows.WaitForSingleObject(procHandle, windows.INFINITE)
		exitCh <- werr
	}()
	return exitCh, nil
}

func (p *pgManagedProcess) Stop(ctx context.Context) error {
	pgCtl := filepath.Join(p.layout.PostgresBinDir, "pg_ctl.exe")
	cmd := exec.CommandContext(ctx, pgCtl, "-D", p.layout.PGDataDir, "-m", "fast", "-w", "-t", "25", "stop")
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	if err := cmd.Run(); err != nil {
		immCtx, immCancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer immCancel()
		imm := exec.CommandContext(immCtx, pgCtl, "-D", p.layout.PGDataDir, "-m", "immediate", "-w", "-t", "10", "stop")
		imm.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
		_ = imm.Run()
	}
	return nil
}

type serverManagedProcess struct {
	layout workspace.Layout

	mu     sync.Mutex
	cmd    *exec.Cmd
	done   chan struct{}
	job    windows.Handle
	logger *rotatingFileWriter
}

func (s *serverManagedProcess) Start(ctx context.Context) (<-chan error, error) {
	cfg, err := config.Load(s.layout.ConfigFile)
	if err != nil {
		return nil, err
	}
	if err := waitForPGReady(ctx, s.layout, cfg, 30*time.Second); err != nil {
		return nil, fmt.Errorf("postgres not ready before server start: %w", err)
	}
	logWriter, err := newRotatingFileWriter(s.layout.ServerLog, 10*1024*1024, 5)
	if err != nil {
		return nil, err
	}
	job, err := createKillOnCloseJob()
	if err != nil {
		_ = logWriter.Close()
		return nil, err
	}

	cmd := exec.Command(s.layout.ServerExe)
	cmd.Dir = s.layout.ServerDir
	cmd.Stdout = logWriter
	cmd.Stderr = logWriter
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	if err := cmd.Start(); err != nil {
		_ = windows.CloseHandle(job)
		_ = logWriter.Close()
		return nil, err
	}
	if err := assignPIDToJob(job, cmd.Process.Pid); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		_ = windows.CloseHandle(job)
		_ = logWriter.Close()
		return nil, err
	}

	done := make(chan struct{})
	exitCh := make(chan error, 1)
	s.mu.Lock()
	s.cmd = cmd
	s.done = done
	s.job = job
	s.logger = logWriter
	s.mu.Unlock()

	go func() {
		werr := cmd.Wait()
		close(done)
		s.cleanupHandles()
		exitCh <- werr
	}()

	deadline := time.Now().Add(30 * time.Second)
	for {
		if probeServerHealth(ctx, cfg.Server.Port) {
			return exitCh, nil
		}
		select {
		case werr := <-exitCh:
			s.cleanupHandles()
			return nil, fmt.Errorf("open-pos.exe exited before becoming healthy: %v", werr)
		case <-ctx.Done():
			_ = s.Stop(context.Background())
			return nil, ctx.Err()
		case <-time.After(350 * time.Millisecond):
			if time.Now().After(deadline) {
				_ = s.Stop(context.Background())
				return nil, fmt.Errorf("open-pos.exe health check timed out")
			}
		}
	}
}

func (s *serverManagedProcess) Stop(ctx context.Context) error {
	s.mu.Lock()
	cmd := s.cmd
	done := s.done
	s.mu.Unlock()

	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
		if done != nil {
			select {
			case <-done:
			case <-ctx.Done():
			case <-time.After(10 * time.Second):
			}
		}
	}
	s.cleanupHandles()
	return nil
}

func (s *serverManagedProcess) cleanupHandles() {
	s.mu.Lock()
	job := s.job
	logger := s.logger
	s.job = 0
	s.logger = nil
	s.cmd = nil
	s.mu.Unlock()

	if job != 0 {
		_ = windows.CloseHandle(job)
	}
	if logger != nil {
		_ = logger.Close()
	}
}

func waitForPGReady(ctx context.Context, layout workspace.Layout, cfg config.Config, timeout time.Duration) error {
	pgIsReady := filepath.Join(layout.PostgresBinDir, "pg_isready.exe")
	deadline := time.Now().Add(timeout)
	for {
		cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		cmd := exec.CommandContext(cctx, pgIsReady,
			"-h", "127.0.0.1",
			"-p", strconv.Itoa(cfg.Postgres.Port),
			"-U", cfg.Postgres.User,
			"-d", cfg.Postgres.Database,
		)
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
		err := cmd.Run()
		cancel()
		if err == nil {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("pg_isready timed out")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(400 * time.Millisecond):
		}
	}
}

func createKillOnCloseJob() (windows.Handle, error) {
	h, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, err
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	_, err = windows.SetInformationJobObject(
		h,
		windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)),
		uint32(unsafe.Sizeof(info)),
	)
	runtime.KeepAlive(&info)
	if err != nil {
		_ = windows.CloseHandle(h)
		return 0, err
	}
	return h, nil
}

func assignPIDToJob(job windows.Handle, pid int) error {
	proc, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(proc)
	return windows.AssignProcessToJobObject(job, proc)
}
