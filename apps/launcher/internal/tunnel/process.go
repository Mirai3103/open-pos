package tunnel

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"sync"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
)

const maxLogLine = 64 << 10

// StartProcess runs cloudflared with homeDir as its profile. cloudflared reads
// TUNNEL_* variables and ~/.cloudflared/config.yml; either could point this
// tunnel somewhere the gateway does not guard.
func StartProcess(homeDir string) StartFunc {
	return func(exe string, args []string, onLine func(string)) (func() error, <-chan error, error) {
		cmd := exec.Command(exe, args...)
		cmd.Dir = homeDir
		for _, kv := range os.Environ() {
			name, _, _ := strings.Cut(strings.ToUpper(kv), "=")
			if strings.HasPrefix(name, "TUNNEL_") || name == "HOME" || name == "USERPROFILE" {
				continue
			}
			cmd.Env = append(cmd.Env, kv)
		}
		cmd.Env = append(cmd.Env, "HOME="+homeDir, "USERPROFILE="+homeDir)
		w := &lineWriter{emit: onLine}
		cmd.Stdout, cmd.Stderr = w, w

		closeJob, err := supervisor.StartInJob(cmd)
		if err != nil {
			return nil, nil, err
		}
		done := make(chan error, 1)
		go func() {
			err := cmd.Wait()
			_ = closeJob()
			done <- err
		}()
		return closeJob, done, nil
	}
}

type lineWriter struct {
	mu   sync.Mutex
	buf  []byte
	emit func(string)
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.buf = append(w.buf, p...)
	for {
		i := bytes.IndexByte(w.buf, '\n')
		if i < 0 {
			break
		}
		w.emit(strings.TrimRight(string(w.buf[:i]), "\r"))
		w.buf = w.buf[i+1:]
	}
	if len(w.buf) > maxLogLine {
		w.buf = nil
	}
	return len(p), nil
}
