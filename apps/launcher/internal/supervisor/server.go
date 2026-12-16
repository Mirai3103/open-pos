package supervisor

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os/exec"
	"time"
)

func (b *localBackend) startServer(_ context.Context, onExit func(error)) (int, error) {
	b.mu.Lock()
	if b.serverCmd != nil && b.serverCmd.Process != nil {
		pid := b.serverCmd.Process.Pid
		b.mu.Unlock()
		return pid, nil
	}
	cmd := exec.Command(b.layout.ServerExe)
	cmd.Dir = b.layout.ServerDir
	cmd.Stdout = b.serverLogs
	cmd.Stderr = b.serverLogs
	HideConsoleWindow(cmd)

	if err := cmd.Start(); err != nil {
		b.mu.Unlock()
		return 0, fmt.Errorf("start open-pos.exe: %w", err)
	}
	pid := cmd.Process.Pid
	if err := b.job.AssignPID(pid); err != nil {
		_ = cmd.Process.Kill()
		b.mu.Unlock()
		_ = cmd.Wait()
		return 0, fmt.Errorf("gán open-pos.exe vào job object: %w", err)
	}
	done := make(chan struct{})
	b.serverCmd = cmd
	b.serverDone = done
	b.mu.Unlock()

	go func() {
		err := cmd.Wait()
		b.mu.Lock()
		if b.serverCmd == cmd {
			b.serverCmd = nil
		}
		close(done)
		b.mu.Unlock()
		if onExit != nil {
			onExit(err)
		}
	}()
	return pid, nil
}

func (b *localBackend) stopServer(ctx context.Context) error {
	b.mu.Lock()
	cmd := b.serverCmd
	done := b.serverDone
	b.mu.Unlock()
	if cmd == nil || cmd.Process == nil {
		return nil
	}
	_ = cmd.Process.Kill()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(10 * time.Second):
		return fmt.Errorf("timed out waiting for open-pos.exe to exit")
	}
}

func (b *localBackend) checkServer(ctx context.Context) (bool, string) {
	cfg := b.getConfig()
	url := fmt.Sprintf("http://127.0.0.1:%d/health", cfg.Server.Port)
	return probeServerHealth(ctx, http.DefaultClient, url)
}

func probeServerHealth(ctx context.Context, client *http.Client, healthURL string) (bool, string) {
	cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(cctx, http.MethodGet, healthURL, nil)
	if err != nil {
		return false, ""
	}
	resp, err := client.Do(req)
	if err != nil {
		return false, ""
	}
	defer resp.Body.Close()

	var payload struct {
		Status   string `json:"status"`
		Database string `json:"database"`
		Version  string `json:"version"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&payload)
	healthy := resp.StatusCode == http.StatusOK && payload.Status == "healthy" && payload.Database == "up"
	return healthy, payload.Version
}
