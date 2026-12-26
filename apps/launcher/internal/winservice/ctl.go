package winservice

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/brand"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

type CtlAction string

const (
	ActionInstall   CtlAction = "install"
	ActionUninstall CtlAction = "uninstall"
	ActionSyncShim  CtlAction = "sync-shim"
)

type CtlRequest struct {
	Action          CtlAction
	DataDir         string
	SourceExe       string
	PostgresService string
	ServerService   string
	AgentService    string
	ResultFile      string
}

type CtlResult struct {
	OK              bool   `json:"ok"`
	Error           string `json:"error,omitempty"`
	Code            string `json:"code,omitempty"`
	PostgresService string `json:"postgres_service,omitempty"`
	ServerService   string `json:"server_service,omitempty"`
	AgentService    string `json:"agent_service,omitempty"`
}

type CtlDeps struct {
	OpenSCM        func() (SCMClient, error)
	GrantACLs      func(workspace.Layout) error
	GrantShim      func(string) error
	GrantAgentACLs func(layout workspace.Layout, agentAccount, secondaryBackupDir string) error
	AppName        string
	PollDelay      time.Duration
}

func (d CtlDeps) withDefaults() CtlDeps {
	if d.OpenSCM == nil {
		d.OpenSCM = OpenSCMAdmin
	}
	if d.GrantACLs == nil {
		d.GrantACLs = GrantWorkspaceACLs
	}
	if d.GrantShim == nil {
		d.GrantShim = GrantShimReadExecuteACL
	}
	if d.GrantAgentACLs == nil {
		d.GrantAgentACLs = GrantAgentACLs
	}
	if strings.TrimSpace(d.AppName) == "" {
		d.AppName = brand.Current().AppName
	}
	if d.PollDelay == 0 {
		d.PollDelay = 250 * time.Millisecond
	}
	return d
}

// RunCtlCLI inspects process argv for --service-ctl. Returns handled=true when the
// launcher was invoked as the elevated control helper and must exit immediately.
func RunCtlCLI(args []string) (handled bool, exitCode int) {
	hasCtl := false
	for _, a := range args {
		if a == "--service-ctl" || strings.HasPrefix(a, "--service-ctl=") {
			hasCtl = true
			break
		}
	}
	if !hasCtl {
		return false, 0
	}

	fs := flag.NewFlagSet("service-ctl", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var (
		actionStr  string
		dataDir    string
		sourceExe  string
		pgService  string
		srvService string
		agService  string
		resultFile string
	)
	fs.StringVar(&actionStr, "service-ctl", "", "install|uninstall|sync-shim")
	fs.StringVar(&dataDir, "data-dir", "", "workspace root")
	fs.StringVar(&sourceExe, "source-exe", "", "launcher exe path")
	fs.StringVar(&pgService, "pg-service", "", "postgres service name")
	fs.StringVar(&srvService, "server-service", "", "server service name")
	fs.StringVar(&agService, "agent-service", "", "background agent service name")
	fs.StringVar(&resultFile, "result-file", "", "result json file")

	if err := fs.Parse(args); err != nil {
		if strings.TrimSpace(resultFile) == "" {
			resultFile = findFlagValue(args, "result-file")
		}
		writeCtlResult(resultFile, CtlResult{
			OK:    false,
			Error: config.RedactSecrets(err.Error()),
			Code:  "invalid_args",
		})
		return true, 2
	}
	if sourceExe == "" {
		sourceExe, _ = os.Executable()
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	res := ExecuteCtl(ctx, CtlRequest{
		Action:          CtlAction(strings.TrimSpace(actionStr)),
		DataDir:         dataDir,
		SourceExe:       sourceExe,
		PostgresService: pgService,
		ServerService:   srvService,
		AgentService:    agService,
		ResultFile:      resultFile,
	}, CtlDeps{})
	writeCtlResult(resultFile, res)
	if !res.OK {
		return true, 1
	}
	return true, 0
}

func findFlagValue(args []string, name string) string {
	prefixes := []string{"--" + name, "-" + name}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		for _, p := range prefixes {
			if arg == p && i+1 < len(args) {
				return args[i+1]
			}
			if strings.HasPrefix(arg, p+"=") {
				return arg[len(p)+1:]
			}
		}
	}
	return ""
}

func writeCtlResult(path string, res CtlResult) {
	if strings.TrimSpace(path) == "" {
		return
	}
	raw, err := json.Marshal(res)
	if err != nil {
		return
	}
	_ = config.WriteFileAtomic(path, raw, 0o600)
}

func ctlFailure(code string, err error) CtlResult {
	return CtlResult{
		OK:    false,
		Code:  code,
		Error: config.RedactSecrets(err.Error()),
	}
}

func ExecuteCtl(ctx context.Context, req CtlRequest, deps CtlDeps) CtlResult {
	deps = deps.withDefaults()
	if strings.TrimSpace(req.DataDir) == "" {
		return ctlFailure("invalid_data_dir", errors.New("thiếu thư mục dữ liệu"))
	}
	layout := workspace.NewLayout(req.DataDir)
	names := ResolveNames(deps.AppName, req.PostgresService, req.ServerService, req.AgentService)

	scm, err := deps.OpenSCM()
	if err != nil {
		return ctlFailure("open_scm", err)
	}
	defer scm.Close()

	switch req.Action {
	case ActionInstall:
		return execInstall(ctx, layout, req.SourceExe, names, scm, deps)
	case ActionUninstall:
		return execUninstall(ctx, layout, names, scm, deps)
	case ActionSyncShim:
		return execSyncShim(ctx, layout, req.SourceExe, names, scm, deps)
	default:
		return ctlFailure("unknown_action", fmt.Errorf("hành động không hợp lệ: %q", req.Action))
	}
}

func execInstall(ctx context.Context, layout workspace.Layout, sourceExe string, names ServiceNames, scm SCMClient, deps CtlDeps) CtlResult {
	if err := validateInstallWorkspace(layout); err != nil {
		return ctlFailure("validate_workspace", err)
	}
	if err := stopAll(ctx, names, scm, deps); err != nil {
		return ctlFailure("stop_services", err)
	}
	if err := CopyShimAtomic(sourceExe, layout.ServiceExe); err != nil {
		return ctlFailure("copy_shim", err)
	}
	if err := deps.GrantACLs(layout); err != nil {
		return ctlFailure("grant_acls", err)
	}
	if err := deps.GrantShim(layout.ServiceExe); err != nil {
		return ctlFailure("grant_shim", err)
	}

	// The agent first: the other permissions name its account, which Windows
	// resolves only once the service exists.
	created := createdServices{ctx: ctx, scm: scm}
	steps := []struct {
		code string
		spec ServiceConfigSpec
	}{
		{"create_agent_service", agentSpec(layout, names)},
		{"create_pg_service", pgSpec(layout, names)},
		{"create_server_service", serverSpec(layout, names)},
	}
	fail := func(code string, err error) CtlResult {
		created.rollback()
		if !anyExists(ctx, scm, names.PostgresName, names.ServerName, names.AgentName) {
			_ = removeWithRetry(layout.ServiceExe, 5, deps.PollDelay)
			_ = os.Remove(layout.ServiceDir)
		}
		return ctlFailure(code, err)
	}
	for _, step := range steps {
		if err := created.create(step.spec); err != nil {
			return fail(step.code, err)
		}
	}
	if err := grantAgent(layout, names, deps); err != nil {
		return fail("grant_agent_acls", err)
	}
	return ctlSuccess(names)
}

func ctlSuccess(names ServiceNames) CtlResult {
	return CtlResult{
		OK:              true,
		PostgresService: names.PostgresName,
		ServerService:   names.ServerName,
		AgentService:    names.AgentName,
	}
}

func pgSpec(layout workspace.Layout, names ServiceNames) ServiceConfigSpec {
	return ServiceConfigSpec{
		Name:            names.PostgresName,
		DisplayName:     names.PostgresDisplay,
		Description:     names.PostgresDescription,
		ExePath:         layout.ServiceExe,
		Args:            ServiceHostArgs(RolePostgres, layout.Root),
		StartName:       ServiceAccountNetworkService,
		ControlAccounts: []string{AgentAccount(names.AgentName)},
	}
}

func serverSpec(layout workspace.Layout, names ServiceNames) ServiceConfigSpec {
	return ServiceConfigSpec{
		Name:            names.ServerName,
		DisplayName:     names.ServerDisplay,
		Description:     names.ServerDescription,
		ExePath:         layout.ServiceExe,
		Args:            ServiceHostArgs(RoleServer, layout.Root),
		StartName:       ServiceAccountNetworkService,
		Dependencies:    []string{names.PostgresName},
		ControlAccounts: []string{AgentAccount(names.AgentName)},
	}
}

func agentSpec(layout workspace.Layout, names ServiceNames) ServiceConfigSpec {
	return ServiceConfigSpec{
		Name:        names.AgentName,
		DisplayName: names.AgentDisplay,
		Description: names.AgentDescription,
		ExePath:     layout.ServiceExe,
		Args:        ServiceHostArgs(RoleAgent, layout.Root),
		StartName:   AgentAccount(names.AgentName),
	}
}

// createdServices remembers which services this run added, to remove them again
// when a later step fails.
type createdServices struct {
	ctx   context.Context
	scm   SCMClient
	names []string
}

func (c *createdServices) create(spec ServiceConfigSpec) error {
	before, err := c.scm.Query(c.ctx, spec.Name)
	if err != nil {
		return err
	}
	// Registered before the call: it can fail after the service exists.
	if !before.Exists {
		c.names = append(c.names, spec.Name)
	}
	if err := c.scm.CreateOrUpdate(c.ctx, spec); err != nil {
		if !before.Exists {
			if now, qerr := c.scm.Query(c.ctx, spec.Name); qerr == nil && !now.Exists {
				c.names = c.names[:len(c.names)-1]
			}
		}
		return err
	}
	return nil
}

// rollback deletes the added services, newest first.
func (c *createdServices) rollback() {
	for i := len(c.names) - 1; i >= 0; i-- {
		_ = c.scm.Delete(context.Background(), c.names[i])
	}
}

// anyExists reports whether one of the services may still run the program file.
func anyExists(ctx context.Context, scm SCMClient, names ...string) bool {
	for _, name := range names {
		if info, err := scm.Query(ctx, name); err != nil || info.Exists {
			return true
		}
	}
	return false
}

func grantAgent(layout workspace.Layout, names ServiceNames, deps CtlDeps) error {
	secondary := ""
	if cfg, err := config.Load(layout.ConfigFile); err == nil {
		secondary = strings.TrimSpace(cfg.Backup.SecondaryDir)
	}
	return deps.GrantAgentACLs(layout, AgentAccount(names.AgentName), secondary)
}

// stopAll stops the agent first: it must not restart what is stopped next.
func stopAll(ctx context.Context, names ServiceNames, scm SCMClient, deps CtlDeps) error {
	if err := stopAndWait(ctx, scm, names.AgentName, 40*time.Second, deps.PollDelay); err != nil {
		return err
	}
	if err := stopAndWait(ctx, scm, names.ServerName, 20*time.Second, deps.PollDelay); err != nil {
		return err
	}
	return stopAndWait(ctx, scm, names.PostgresName, 35*time.Second, deps.PollDelay)
}

func execUninstall(ctx context.Context, layout workspace.Layout, names ServiceNames, scm SCMClient, deps CtlDeps) CtlResult {
	for _, s := range []struct {
		name    string
		timeout time.Duration
	}{{names.AgentName, 40 * time.Second}, {names.ServerName, 20 * time.Second}, {names.PostgresName, 35 * time.Second}} {
		if err := stopAndWait(ctx, scm, s.name, s.timeout, deps.PollDelay); err != nil {
			return ctlFailure("stop_service", err)
		}
		if err := scm.Delete(ctx, s.name); err != nil {
			return ctlFailure("delete_service", err)
		}
	}
	_ = removeWithRetry(layout.ServiceExe, 5, deps.PollDelay)
	_ = os.Remove(layout.ServiceDir) // removes only if empty
	return ctlSuccess(names)
}

func execSyncShim(ctx context.Context, layout workspace.Layout, sourceExe string, names ServiceNames, scm SCMClient, deps CtlDeps) CtlResult {
	var exists, running [3]bool
	services := []string{names.PostgresName, names.ServerName, names.AgentName}
	for i, name := range services {
		info, err := scm.Query(ctx, name)
		if err != nil {
			return ctlFailure("query_service", err)
		}
		exists[i] = info.Exists
		running[i] = info.Exists && info.State == StateRunning
	}
	restart := func() error {
		for i, name := range services {
			if running[i] {
				if err := scm.Start(ctx, name); err != nil {
					return err
				}
			}
		}
		return nil
	}

	// Whatever fails from here on, what was running is started again.
	abort := func(code string, err error) CtlResult {
		_ = restart()
		return ctlFailure(code, err)
	}
	if err := stopAll(ctx, names, scm, deps); err != nil {
		return abort("stop_services", err)
	}
	if err := CopyShimAtomic(sourceExe, layout.ServiceExe); err != nil {
		return abort("copy_shim", err)
	}
	if err := deps.GrantShim(layout.ServiceExe); err != nil {
		return abort("grant_shim", err)
	}

	// An installation from before the agent gains it here.
	created := createdServices{ctx: ctx, scm: scm}
	fail := func(code string, err error) CtlResult {
		created.rollback()
		_ = restart()
		return ctlFailure(code, err)
	}
	if exists[0] && exists[1] {
		if !exists[2] {
			if err := created.create(agentSpec(layout, names)); err != nil {
				return fail("create_agent_service", err)
			}
		}
		// Lets the agent control services registered without it.
		for _, spec := range []ServiceConfigSpec{pgSpec(layout, names), serverSpec(layout, names)} {
			if err := scm.CreateOrUpdate(ctx, spec); err != nil {
				return fail("update_service", err)
			}
		}
		if err := grantAgent(layout, names, deps); err != nil {
			return fail("grant_agent_acls", err)
		}
	}

	if err := restart(); err != nil {
		return ctlFailure("restart_service", err)
	}
	return ctlSuccess(names)
}

func validateInstallWorkspace(layout workspace.Layout) error {
	required := []string{
		layout.ConfigFile,
		filepath.Join(layout.PostgresBinDir, "pg_ctl.exe"),
		layout.ServerExe,
		filepath.Join(layout.PGDataDir, "PG_VERSION"),
	}
	for _, p := range required {
		if _, err := os.Stat(p); err != nil {
			return fmt.Errorf("thiếu tệp hệ thống bắt buộc (%s): %w", filepath.Base(p), err)
		}
	}
	return nil
}

func stopAndWait(ctx context.Context, scm SCMClient, name string, timeout, pollDelay time.Duration) error {
	info, err := scm.Query(ctx, name)
	if err != nil {
		return err
	}
	if !info.Exists || info.State == StateStopped {
		return nil
	}
	if info.State != StateStopPending {
		if err := scm.Stop(ctx, name); err != nil {
			return err
		}
	}
	deadline := time.Now().Add(timeout)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		cur, qerr := scm.Query(ctx, name)
		if qerr != nil {
			return qerr
		}
		if !cur.Exists || cur.State == StateStopped {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("quá thời gian chờ dừng service %s", name)
		}
		if pollDelay > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(pollDelay):
			}
		}
	}
}

func removeWithRetry(path string, attempts int, delay time.Duration) error {
	var lastErr error
	for i := 0; i < attempts; i++ {
		err := os.Remove(path)
		if err == nil || os.IsNotExist(err) {
			return nil
		}
		lastErr = err
		if delay > 0 {
			time.Sleep(delay)
		}
	}
	return lastErr
}

// CopyShimAtomic copies srcExe into dstExe via temp file + atomic replace.
func CopyShimAtomic(srcExe, dstExe string) error {
	return copyShimAtomicWithRetry(srcExe, dstExe, os.Rename, 8, 150*time.Millisecond)
}

func copyShimAtomicWithRetry(srcExe, dstExe string, renameFn func(oldpath, newpath string) error, attempts int, delay time.Duration) error {
	if attempts < 1 {
		attempts = 1
	}
	if err := os.MkdirAll(filepath.Dir(dstExe), 0o755); err != nil {
		return fmt.Errorf("tạo thư mục service shim: %w", err)
	}
	src, err := os.Open(srcExe)
	if err != nil {
		return fmt.Errorf("mở tệp nguồn launcher: %w", err)
	}
	defer src.Close()

	tmpPath := dstExe + ".tmp"
	dst, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return fmt.Errorf("tạo tệp tạm service shim: %w", err)
	}
	if _, err := io.Copy(dst, src); err != nil {
		_ = dst.Close()
		_ = os.Remove(tmpPath)
		return fmt.Errorf("sao chép service shim: %w", err)
	}
	if err := dst.Sync(); err != nil {
		_ = dst.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := dst.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	var lastErr error
	for i := 0; i < attempts; i++ {
		if err := renameFn(tmpPath, dstExe); err == nil {
			return nil
		} else {
			lastErr = err
		}
		if i < attempts-1 && delay > 0 {
			time.Sleep(delay)
		}
	}
	_ = os.Remove(tmpPath)
	return fmt.Errorf("hoán đổi service shim: %w", lastErr)
}

// FilesSHA256Match compares the SHA256 digest of two files.
func FilesSHA256Match(pathA, pathB string) (bool, error) {
	ha, err := fileSHA256(pathA)
	if err != nil {
		return false, err
	}
	hb, err := fileSHA256(pathB)
	if err != nil {
		return false, err
	}
	return ha == hb, nil
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
