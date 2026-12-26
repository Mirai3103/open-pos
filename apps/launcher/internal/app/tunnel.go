package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/tunnel"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

const (
	tunnelDownloadRetry  = time.Minute
	msgTunnelTokenNeeded = "Hãy nhập lại token Cloudflare trên máy này."
)

// TunnelStatus is a snapshot of Internet access for the UI.
type TunnelStatus struct {
	tunnel.RunStatus
	HasToken bool
}

// tunnelController owns the gateway and the cloudflared process.
type tunnelController struct {
	c *Coordinator

	startGateway func(port int, opts tunnel.GatewayOptions) (io.Closer, error)
	ensureBinary func(ctx context.Context, exe string, onProgress func(done, total int64)) error
	run          func(ctx context.Context, spec tunnel.RunSpec, onStatus func(tunnel.RunStatus)) error
	retryDelay   time.Duration

	// expose is what the gateway obeys; it closes before the config is saved.
	expose atomic.Bool

	halted    atomic.Bool // the agent is stopping
	lifecycle sync.Mutex  // serializes start and stop
	cancel    context.CancelFunc
	done      chan struct{}

	mu     sync.Mutex
	status TunnelStatus
}

func newTunnelController(c *Coordinator) *tunnelController {
	return &tunnelController{
		c: c,
		startGateway: func(port int, opts tunnel.GatewayOptions) (io.Closer, error) {
			g, err := tunnel.StartGateway(port, opts)
			if err != nil {
				return nil, err
			}
			return g, nil
		},
		ensureBinary: func(ctx context.Context, exe string, onProgress func(done, total int64)) error {
			return tunnel.EnsureBinary(ctx, nil, tunnel.DefaultBinary(), exe, onProgress)
		},
		run: func(ctx context.Context, spec tunnel.RunSpec, onStatus func(tunnel.RunStatus)) error {
			return tunnel.NewRunner(tunnel.StartProcess(c.Layout().TunnelDir)).Run(ctx, spec, onStatus)
		},
		retryDelay: tunnelDownloadRetry,
		status:     TunnelStatus{RunStatus: tunnel.RunStatus{State: tunnel.StateOff}},
	}
}

func (t *tunnelController) snapshot() TunnelStatus {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.status
}

func (t *tunnelController) setRun(st tunnel.RunStatus) {
	t.mu.Lock()
	t.status.RunStatus = st
	t.mu.Unlock()
	t.c.notifyChange()
}

func (t *tunnelController) fail(message string) {
	slog.Warn("truy cập từ Internet không chạy được", "error", message)
	t.setRun(tunnel.RunStatus{State: tunnel.StateError, Message: message})
}

// start (re)starts the tunnel to match the saved config.
func (t *tunnelController) start() {
	t.lifecycle.Lock()
	defer t.lifecycle.Unlock()
	t.stopLocked()

	layout, cfg := t.c.Layout(), t.c.Config().Tunnel
	if t.halted.Load() || t.c.isClosed() || layout.Root == "" {
		return
	}
	t.expose.Store(cfg.ExposeStaff)
	token, hasToken, tokenErr := tunnel.LoadToken(layout.TunnelTokenFile)
	t.mu.Lock()
	t.status.HasToken = hasToken
	t.mu.Unlock()
	if err := tunnel.CleanRuntimeFiles(layout.TunnelConfigFile, layout.TunnelCredentialsFile); err != nil {
		slog.Warn("không dọn được tệp tunnel cũ", "error", err)
	}
	if !cfg.Enabled {
		t.c.notifyChange()
		return
	}
	// A fixed address was set up; a temporary one must not silently replace it.
	if tokenErr != nil || hasToken != (cfg.Hostname != "") {
		t.fail(msgTunnelTokenNeeded)
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	t.cancel, t.done = cancel, done
	go func() {
		defer close(done)
		t.serve(ctx, layout, cfg, token)
	}()
}

func (t *tunnelController) serve(ctx context.Context, layout workspace.Layout, cfg config.TunnelConfig, token string) {
	t.setRun(tunnel.RunStatus{State: tunnel.StateConnecting})
	gateway, err := t.startGateway(cfg.GatewayPort, tunnel.GatewayOptions{
		ServerPort:  func() int { return t.c.Config().Server.Port },
		ExposeStaff: t.expose.Load,
	})
	if err != nil {
		slog.Warn("không mở được cổng truy cập Internet", "error", err)
		t.fail(fmt.Sprintf("Cổng %d đang bị chương trình khác sử dụng. Hãy đóng chương trình đó rồi bật lại.", cfg.GatewayPort))
		return
	}
	defer gateway.Close()

	for {
		err := t.ensureBinary(ctx, layout.CloudflaredExe, func(done, total int64) {
			t.setRun(tunnel.RunStatus{State: tunnel.StateDownloading, Downloaded: done, Total: total})
		})
		if err == nil {
			break
		}
		if ctx.Err() != nil {
			return
		}
		slog.Warn("tải cloudflared thất bại", "error", err)
		t.fail("Không tải được cloudflared. Kiểm tra Internet hoặc phần mềm diệt virus. Sẽ thử lại.")
		select {
		case <-ctx.Done():
			return
		case <-time.After(t.retryDelay):
		}
	}
	if ctx.Err() != nil {
		return
	}
	if err := t.run(ctx, tunnel.RunSpec{
		Exe:             layout.CloudflaredExe,
		ConfigFile:      layout.TunnelConfigFile,
		CredentialsFile: layout.TunnelCredentialsFile,
		Token:           token,
		Hostname:        cfg.Hostname,
		GatewayPort:     cfg.GatewayPort,
	}, t.setRun); err != nil && ctx.Err() == nil {
		slog.Error("tunnel dừng hẳn", "error", err)
	}
}

// halt stops the tunnel for good: no later start opens it again.
func (t *tunnelController) halt() {
	t.halted.Store(true)
	t.stop()
}

// stop returns once the process and the gateway are gone.
func (t *tunnelController) stop() {
	t.lifecycle.Lock()
	defer t.lifecycle.Unlock()
	t.stopLocked()
}

func (t *tunnelController) stopLocked() {
	if t.cancel != nil {
		t.cancel()
		<-t.done
		t.cancel, t.done = nil, nil
	}
	if t.snapshot().State != tunnel.StateOff {
		t.setRun(tunnel.RunStatus{State: tunnel.StateOff})
	}
}

// ---- Coordinator API ----

// updateTunnelConfigLocked changes only the tunnel section. Callers hold ops.
func (c *Coordinator) updateTunnelConfigLocked(edit func(*config.TunnelConfig)) error {
	c.mu.Lock()
	closed, uninstalling := c.closed, c.uninstalling
	path, next := c.layout.ConfigFile, c.cfg
	hasRoot := c.layout.Root != ""
	c.mu.Unlock()
	switch {
	case closed:
		return errCoordinatorClosed
	case uninstalling:
		return errUninstalling
	case !hasRoot:
		return errors.New("chưa có thư mục dữ liệu")
	}
	edit(&next.Tunnel)
	if err := config.Save(path, next); err != nil {
		return err
	}
	c.mu.Lock()
	c.cfg.Tunnel = next.Tunnel
	c.mu.Unlock()
	c.notifyChange()
	return nil
}

// acquireOpsFor takes ops to change access. With an agent, closing does not
// queue behind this process's own long job: access would stay open in silence.
// Saving without ops is not safe, as that job may write launcher.json itself.
func (c *Coordinator) acquireOpsFor(ctx context.Context, on bool) error {
	if on || !c.agentOwns() {
		return c.acquireOps(ctx)
	}
	wait, cancel := context.WithTimeout(ctx, c.confirmTimeout)
	defer cancel()
	err := c.acquireOps(wait)
	if err != nil && ctx.Err() == nil {
		return ErrOffNotSaved
	}
	return err
}

func (c *Coordinator) SetTunnelEnabled(ctx context.Context, on bool) error {
	if err := c.setTunnelEnabled(ctx, on); err != nil || on {
		return err
	}
	return c.confirmAccessClosed(ctx)
}

func (c *Coordinator) setTunnelEnabled(ctx context.Context, on bool) error {
	if !on {
		// Close first: neither a busy launcher nor a full disk may delay it.
		c.tunnel.stop()
	}
	if err := c.acquireOpsFor(ctx, on); err != nil {
		return err
	}
	defer c.releaseOps()
	if err := c.updateTunnelConfigLocked(func(t *config.TunnelConfig) { t.Enabled = on }); err != nil {
		return err
	}
	c.restartTunnel()
	return nil
}

// SetTunnelExposeStaff opens or closes the staff POS to the Internet without
// reconnecting the tunnel.
func (c *Coordinator) SetTunnelExposeStaff(ctx context.Context, on bool) error {
	if err := c.setTunnelExposeStaff(ctx, on); err != nil || on {
		return err
	}
	return c.confirmAccessClosed(ctx)
}

func (c *Coordinator) setTunnelExposeStaff(ctx context.Context, on bool) error {
	if !on {
		c.tunnel.expose.Store(false)
	}
	if err := c.acquireOpsFor(ctx, on); err != nil {
		return err
	}
	defer c.releaseOps()
	if err := c.updateTunnelConfigLocked(func(t *config.TunnelConfig) { t.ExposeStaff = on }); err != nil {
		return err
	}
	c.tunnel.expose.Store(on)
	slog.Info("đổi quyền truy cập trang nhân viên từ Internet", "exposed", on)
	return nil
}

// SaveTunnelCredentials sets the fixed address. An empty token keeps the saved
// one; the whole command shown by Cloudflare may be pasted as the token.
func (c *Coordinator) SaveTunnelCredentials(ctx context.Context, token, hostname string) error {
	host, err := config.NormalizeHostname(hostname)
	if err != nil {
		return err
	}
	if words := strings.Fields(token); len(words) > 0 {
		token = words[len(words)-1]
		if _, err := tunnel.DecodeToken(token); err != nil {
			return err
		}
	} else {
		token = ""
	}

	if err := c.acquireOps(ctx); err != nil {
		return err
	}
	defer c.releaseOps()
	tokenFile := c.Layout().TunnelTokenFile
	if token == "" {
		if _, _, err := tunnel.LoadToken(tokenFile); err != nil {
			return errors.New(msgTunnelTokenNeeded)
		} else if !c.hasTunnelToken() {
			return errors.New("Hãy dán token Cloudflare Tunnel.")
		}
	}
	oldHost := c.Config().Tunnel.Hostname
	if err := c.updateTunnelConfigLocked(func(t *config.TunnelConfig) { t.Hostname = host }); err != nil {
		return err
	}
	if token != "" {
		if err := tunnel.SaveToken(tokenFile, token, c.tokenScope()); err != nil {
			_ = c.updateTunnelConfigLocked(func(t *config.TunnelConfig) { t.Hostname = oldHost })
			return err
		}
	}
	c.restartTunnel()
	return nil
}

// tokenScope is who must be able to read the token.
func (c *Coordinator) tokenScope() tunnel.Scope {
	if c.agentOwns() {
		return tunnel.ScopeMachine
	}
	return tunnel.ScopeUser
}

// rescopeToken encrypts the saved token again for scope. A token that cannot be
// read stays as it is: the tunnel then asks for it again.
func (c *Coordinator) rescopeToken(scope tunnel.Scope) {
	path := c.Layout().TunnelTokenFile
	token, ok, err := tunnel.LoadToken(path)
	if ok && err == nil {
		err = tunnel.SaveToken(path, token, scope)
	}
	if err != nil {
		slog.Warn("không chuyển được token Cloudflare, cần nhập lại", "error", err)
	}
}

func (c *Coordinator) hasTunnelToken() bool {
	_, ok, _ := tunnel.LoadToken(c.Layout().TunnelTokenFile)
	return ok
}

// ClearTunnelCredentials forgets the fixed address and turns access off, so a
// temporary address never appears by surprise.
func (c *Coordinator) ClearTunnelCredentials(ctx context.Context) error {
	if err := c.clearTunnelCredentials(ctx); err != nil {
		return err
	}
	return c.confirmAccessClosed(ctx)
}

func (c *Coordinator) clearTunnelCredentials(ctx context.Context) error {
	if err := c.acquireOpsFor(ctx, false); err != nil {
		return err
	}
	defer c.releaseOps()
	if err := c.updateTunnelConfigLocked(func(t *config.TunnelConfig) { t.Hostname, t.Enabled = "", false }); err != nil {
		return err
	}
	err := tunnel.DeleteToken(c.Layout().TunnelTokenFile)
	c.restartTunnel()
	return err
}
