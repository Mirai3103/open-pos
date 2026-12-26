package winservice

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

type HostCommand int

const (
	HostCmdInterrogate HostCommand = iota
	HostCmdStop
	HostCmdShutdown
)

type HostStatus struct {
	State      ServiceState
	CheckPoint uint32
	WaitHint   time.Duration
}

type ManagedProcess interface {
	Start(ctx context.Context) (exitCh <-chan error, err error)
	Stop(ctx context.Context) error
}

// RunHostStateMachine drives a ManagedProcess through StartPending -> Running ->
// StopPending -> Stopped while emitting periodic checkpoint heartbeats so Windows SCM
// never times out during PostgreSQL WAL flush or startup.
func RunHostStateMachine(proc ManagedProcess, cmds <-chan HostCommand, statusCh chan<- HostStatus, heartbeat time.Duration) (svcSpecificEC bool, exitCode uint32) {
	if heartbeat <= 0 {
		heartbeat = 2 * time.Second
	}
	var cp uint32 = 1
	emit := func(st ServiceState, waitHint time.Duration) {
		statusCh <- HostStatus{State: st, CheckPoint: cp, WaitHint: waitHint}
		cp++
	}

	emit(StateStartPending, 35*time.Second)

	startDone := make(chan struct{})
	var exitCh <-chan error
	var startErr error
	go func() {
		defer close(startDone)
		ctx, cancel := context.WithTimeout(context.Background(), 65*time.Second)
		defer cancel()
		exitCh, startErr = proc.Start(ctx)
	}()

	startTick := time.NewTicker(heartbeat)
	for {
		select {
		case <-startDone:
			startTick.Stop()
			goto started
		case <-startTick.C:
			emit(StateStartPending, 35*time.Second)
		}
	}

started:
	if startErr != nil {
		emit(StateStopped, 0)
		return true, 1
	}

	emit(StateRunning, 0)

	for {
		select {
		case <-exitCh:
			// Child exited unexpectedly: return non-zero so Windows SCM triggers Recovery Actions.
			emit(StateStopped, 0)
			return true, 1
		case cmd, ok := <-cmds:
			if !ok {
				emit(StateStopped, 0)
				return false, 0
			}
			switch cmd {
			case HostCmdInterrogate:
				emit(StateRunning, 0)
			case HostCmdStop, HostCmdShutdown:
				emit(StateStopPending, 30*time.Second)
				stopDone := make(chan struct{})
				go func() {
					defer close(stopDone)
					ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
					defer cancel()
					_ = proc.Stop(ctx)
				}()
				stopTick := time.NewTicker(heartbeat)
				for {
					select {
					case <-stopDone:
						stopTick.Stop()
						emit(StateStopped, 0)
						return false, 0
					case <-stopTick.C:
						emit(StateStopPending, 30*time.Second)
					}
				}
			}
		}
	}
}

// RunHostCLI checks argv for --service-host. Returns handled=true when running under SCM.
// newAgent builds the process behind the agent role.
func RunHostCLI(args []string, newAgent func(dataDir string) ManagedProcess) (handled bool, exitCode int) {
	hasHost := false
	for _, a := range args {
		if a == "--service-host" || strings.HasPrefix(a, "--service-host=") {
			hasHost = true
			break
		}
	}
	if !hasHost {
		return false, 0
	}

	fs := flag.NewFlagSet("service-host", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var (
		isHost  bool
		role    string
		dataDir string
	)
	fs.BoolVar(&isHost, "service-host", false, "run as Windows Service host")
	fs.StringVar(&role, "role", "", "postgres|server|agent")
	fs.StringVar(&dataDir, "data-dir", "", "workspace root")
	if err := fs.Parse(args); err != nil || !isHost {
		return true, 2
	}
	if err := runPlatformServiceHost(role, dataDir, newAgent); err != nil {
		return true, 1
	}
	return true, 0
}

// rotatingFileWriter is a lightweight self-contained rotating file writer so
// internal/winservice stays free of any internal/supervisor import.
type rotatingFileWriter struct {
	mu       sync.Mutex
	path     string
	maxBytes int64
	maxFiles int
	file     *os.File
	size     int64
	closed   bool
}

func newRotatingFileWriter(path string, maxBytes int64, maxFiles int) (*rotatingFileWriter, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	w := &rotatingFileWriter{path: path, maxBytes: maxBytes, maxFiles: maxFiles}
	if err := w.open(); err != nil {
		return nil, err
	}
	return w, nil
}

func (w *rotatingFileWriter) open() error {
	f, err := os.OpenFile(w.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	info, _ := f.Stat()
	var sz int64
	if info != nil {
		sz = info.Size()
	}
	w.file = f
	w.size = sz
	return nil
}

func (w *rotatingFileWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return 0, os.ErrClosed
	}
	if w.file == nil {
		if err := w.open(); err != nil {
			return 0, err
		}
	}
	if w.maxBytes > 0 && w.size+int64(len(p)) > w.maxBytes {
		_ = w.file.Close()
		w.file = nil
		rotateLogFile(w.path, w.maxFiles)
		if err := w.open(); err != nil {
			return 0, err
		}
	}
	n, err := w.file.Write(p)
	w.size += int64(n)
	return n, err
}

func (w *rotatingFileWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.closed = true
	if w.file == nil {
		return nil
	}
	err := w.file.Close()
	w.file = nil
	return err
}

func rotateLogFile(path string, maxFiles int) {
	for i := maxFiles; i >= 1; i-- {
		dst := fmt.Sprintf("%s.%d", path, i)
		src := path
		if i > 1 {
			src = fmt.Sprintf("%s.%d", path, i-1)
		}
		if _, err := os.Stat(src); err == nil {
			_ = os.Remove(dst)
			_ = os.Rename(src, dst)
		}
	}
}

func rotateIfLarger(path string, maxBytes int64, maxFiles int) {
	if info, err := os.Stat(path); err == nil && info.Size() > maxBytes {
		rotateLogFile(path, maxFiles)
	}
}

func readPostmasterPID(pgDataDir string) int {
	raw, err := os.ReadFile(filepath.Join(pgDataDir, "postmaster.pid"))
	if err != nil {
		return 0
	}
	lines := strings.SplitN(string(raw), "\n", 2)
	if len(lines) == 0 {
		return 0
	}
	pid, err := strconv.Atoi(strings.TrimSpace(lines[0]))
	if err != nil || pid <= 0 {
		return 0
	}
	return pid
}

func probeServerHealth(ctx context.Context, port int) bool {
	cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(cctx, http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d/health", port), nil)
	if err != nil {
		return false
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	var payload struct {
		Status   string `json:"status"`
		Database string `json:"database"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&payload)
	return resp.StatusCode == http.StatusOK && payload.Status == "healthy" && payload.Database == "up"
}
