package winservice

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

type fakeSCM struct {
	services       map[string]ServiceInfo
	failCreateName string
	stopState      ServiceState
	onQuery        func(name string, call int)
	onStop         func(name string)
	failStopName   string
	onCreate       func(name string)
	queryCalls     int
	created        []ServiceConfigSpec
	deleted        []string
	stopped        []string
	started        []string
}

func newFakeSCM() *fakeSCM {
	return &fakeSCM{services: make(map[string]ServiceInfo)}
}

func (f *fakeSCM) Query(_ context.Context, name string) (ServiceInfo, error) {
	f.queryCalls++
	if f.onQuery != nil {
		f.onQuery(name, f.queryCalls)
	}
	if info, ok := f.services[name]; ok {
		return info, nil
	}
	return ServiceInfo{Name: name, Exists: false, State: StateStopped}, nil
}

func (f *fakeSCM) Start(_ context.Context, name string) error {
	f.started = append(f.started, name)
	info := f.services[name]
	info.State = StateRunning
	f.services[name] = info
	return nil
}

func (f *fakeSCM) Stop(_ context.Context, name string) error {
	if f.onStop != nil {
		f.onStop(name)
	}
	if name == f.failStopName {
		return errors.New("stop refused")
	}
	f.stopped = append(f.stopped, name)
	info := f.services[name]
	if f.stopState != StateUnknown {
		info.State = f.stopState
	} else {
		info.State = StateStopped
	}
	f.services[name] = info
	return nil
}

func (f *fakeSCM) CreateOrUpdate(_ context.Context, spec ServiceConfigSpec) error {
	if f.onCreate != nil {
		f.onCreate(spec.Name)
	}
	if spec.Name == f.failCreateName {
		return errors.New("simulated create failure")
	}
	f.created = append(f.created, spec)
	f.services[spec.Name] = ServiceInfo{
		Name:           spec.Name,
		Exists:         true,
		State:          StateStopped,
		BinaryPathName: BuildServiceBinaryPath(spec.ExePath, extractRole(spec.Args), extractDataDir(spec.Args)),
	}
	return nil
}

func (f *fakeSCM) Delete(_ context.Context, name string) error {
	f.deleted = append(f.deleted, name)
	delete(f.services, name)
	return nil
}

func (f *fakeSCM) Close() error { return nil }

func extractRole(args []string) string {
	for _, a := range args {
		if len(a) > 7 && a[:7] == "--role=" {
			return a[7:]
		}
	}
	return ""
}

func extractDataDir(args []string) string {
	for i := 0; i < len(args)-1; i++ {
		if args[i] == "--data-dir" {
			return args[i+1]
		}
	}
	return ""
}

func seedFakeWorkspace(t *testing.T) (workspace.Layout, string) {
	t.Helper()
	root := t.TempDir()
	l := workspace.NewLayout(root)
	if err := l.EnsureDirs(); err != nil {
		t.Fatalf("EnsureDirs: %v", err)
	}
	for _, dir := range []string{l.PostgresBinDir, l.PGDataDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("MkdirAll: %v", err)
		}
	}
	if err := config.Save(l.ConfigFile, config.Default()); err != nil {
		t.Fatalf("config.Save: %v", err)
	}
	for _, f := range []string{
		filepath.Join(l.PostgresBinDir, "pg_ctl.exe"),
		l.ServerExe,
		filepath.Join(l.PGDataDir, "PG_VERSION"),
	} {
		if err := os.WriteFile(f, []byte("stub"), 0o644); err != nil {
			t.Fatalf("WriteFile %s: %v", f, err)
		}
	}
	srcExe := filepath.Join(t.TempDir(), "open-pos-launcher.exe")
	if err := os.WriteFile(srcExe, []byte("launcher-binary-v1"), 0o755); err != nil {
		t.Fatalf("WriteFile srcExe: %v", err)
	}
	return l, srcExe
}

func TestExecuteCtl_InstallSuccessAndRollbackOnSecondServiceFailure(t *testing.T) {
	l, srcExe := seedFakeWorkspace(t)

	// 1. Rollback when Server service creation fails after PG succeeds.
	scmFail := newFakeSCM()
	scmFail.failCreateName = "OpenPOS-Server"
	res := ExecuteCtl(context.Background(), CtlRequest{
		Action:    ActionInstall,
		DataDir:   l.Root,
		SourceExe: srcExe,
	}, CtlDeps{
		OpenSCM:        func() (SCMClient, error) { return scmFail, nil },
		GrantACLs:      func(workspace.Layout) error { return nil },
		GrantShim:      func(string) error { return nil },
		GrantAgentACLs: noAgentACLs,
		AppName:        "Open POS",
		PollDelay:      0,
	})
	if res.OK {
		t.Fatalf("expected failure when server service fails")
	}
	if !slices.Equal(scmFail.deleted, []string{"OpenPOS-PostgreSQL", "OpenPOS-Agent"}) {
		t.Fatalf("expected rollback of everything created, got %v", scmFail.deleted)
	}

	// 2. Happy path install registers both with dependency.
	scmOK := newFakeSCM()
	res = ExecuteCtl(context.Background(), CtlRequest{
		Action:    ActionInstall,
		DataDir:   l.Root,
		SourceExe: srcExe,
	}, CtlDeps{
		OpenSCM:        func() (SCMClient, error) { return scmOK, nil },
		GrantACLs:      func(workspace.Layout) error { return nil },
		GrantShim:      func(string) error { return nil },
		GrantAgentACLs: noAgentACLs,
		AppName:        "Open POS",
		PollDelay:      0,
	})
	if !res.OK || res.PostgresService != "OpenPOS-PostgreSQL" || res.ServerService != "OpenPOS-Server" || res.AgentService != "OpenPOS-Agent" {
		t.Fatalf("unexpected install result: %+v", res)
	}
	if len(scmOK.created) != 3 || len(scmOK.created[2].Dependencies) != 1 || scmOK.created[2].Dependencies[0] != "OpenPOS-PostgreSQL" {
		t.Fatalf("expected server dependency on PG, got %+v", scmOK.created)
	}
	match, err := FilesSHA256Match(srcExe, l.ServiceExe)
	if err != nil || !match {
		t.Fatalf("expected copied shim to match source exe, match=%v err=%v", match, err)
	}
}

func TestExecuteCtl_UninstallIdempotentAndRemovesShim(t *testing.T) {
	l, srcExe := seedFakeWorkspace(t)
	if err := CopyShimAtomic(srcExe, l.ServiceExe); err != nil {
		t.Fatalf("CopyShimAtomic: %v", err)
	}
	scm := newFakeSCM()
	scm.services["OpenPOS-PostgreSQL"] = ServiceInfo{Name: "OpenPOS-PostgreSQL", Exists: true, State: StateRunning}
	scm.services["OpenPOS-Server"] = ServiceInfo{Name: "OpenPOS-Server", Exists: true, State: StateRunning}

	res := ExecuteCtl(context.Background(), CtlRequest{
		Action:          ActionUninstall,
		DataDir:         l.Root,
		PostgresService: "OpenPOS-PostgreSQL",
		ServerService:   "OpenPOS-Server",
	}, CtlDeps{
		OpenSCM:   func() (SCMClient, error) { return scm, nil },
		AppName:   "Open POS",
		PollDelay: 0,
	})
	if !res.OK {
		t.Fatalf("uninstall failed: %+v", res)
	}
	if _, err := os.Stat(l.ServiceExe); !os.IsNotExist(err) {
		t.Fatalf("expected shim exe removed, err=%v", err)
	}
	// Running uninstall a second time when services no longer exist must remain idempotent.
	res2 := ExecuteCtl(context.Background(), CtlRequest{
		Action:          ActionUninstall,
		DataDir:         l.Root,
		PostgresService: "OpenPOS-PostgreSQL",
		ServerService:   "OpenPOS-Server",
	}, CtlDeps{
		OpenSCM:   func() (SCMClient, error) { return scm, nil },
		AppName:   "Open POS",
		PollDelay: 0,
	})
	if !res2.OK {
		t.Fatalf("idempotent uninstall failed: %+v", res2)
	}
}

func TestExecuteCtl_SyncShimRestartsOnlyPreviouslyRunningServices(t *testing.T) {
	l, srcExe := seedFakeWorkspace(t)
	if err := CopyShimAtomic(srcExe, l.ServiceExe); err != nil {
		t.Fatalf("CopyShimAtomic: %v", err)
	}
	newSrc := filepath.Join(t.TempDir(), "open-pos-launcher-v2.exe")
	if err := os.WriteFile(newSrc, []byte("launcher-binary-v2"), 0o755); err != nil {
		t.Fatalf("WriteFile v2: %v", err)
	}
	scm := newFakeSCM()
	scm.services["OpenPOS-PostgreSQL"] = ServiceInfo{Name: "OpenPOS-PostgreSQL", Exists: true, State: StateRunning}
	scm.services["OpenPOS-Server"] = ServiceInfo{Name: "OpenPOS-Server", Exists: true, State: StateStopped}

	res := ExecuteCtl(context.Background(), CtlRequest{
		Action:          ActionSyncShim,
		DataDir:         l.Root,
		SourceExe:       newSrc,
		PostgresService: "OpenPOS-PostgreSQL",
		ServerService:   "OpenPOS-Server",
	}, CtlDeps{
		OpenSCM:        func() (SCMClient, error) { return scm, nil },
		GrantShim:      func(string) error { return nil },
		GrantAgentACLs: noAgentACLs,
		AppName:        "Open POS",
		PollDelay:      0,
	})
	if !res.OK {
		t.Fatalf("sync-shim failed: %+v", res)
	}
	if len(scm.started) != 1 || scm.started[0] != "OpenPOS-PostgreSQL" {
		t.Fatalf("expected only PG restarted, got %v", scm.started)
	}
	match, _ := FilesSHA256Match(newSrc, l.ServiceExe)
	if !match {
		t.Fatal("expected shim updated to v2")
	}
}

func TestRunCtlCLI_NonMatchingAndInvalidArgs(t *testing.T) {
	// 1. Non-matching args return handled=false, exitCode=0.
	handled, code := RunCtlCLI([]string{"--data-dir", t.TempDir()})
	if handled || code != 0 {
		t.Fatalf("expected (false, 0) for non-ctl args, got (%v, %d)", handled, code)
	}

	// 2. Invalid args return handled=true, exitCode=2 and write error CtlResult JSON to --result-file.
	resPath := filepath.Join(t.TempDir(), "ctl-result.json")
	handled, code = RunCtlCLI([]string{"--service-ctl=install", "--result-file", resPath, "--unknown-flag"})
	if !handled || code != 2 {
		t.Fatalf("expected (true, 2) for invalid args, got (%v, %d)", handled, code)
	}
	raw, err := os.ReadFile(resPath)
	if err != nil {
		t.Fatalf("expected result file written at %s: %v", resPath, err)
	}
	var res CtlResult
	if err := json.Unmarshal(raw, &res); err != nil {
		t.Fatalf("unmarshal result json: %v", err)
	}
	if res.OK || res.Code != "invalid_args" || res.Error == "" {
		t.Fatalf("unexpected invalid_args CtlResult: %+v", res)
	}
}

func TestCopyShimAtomic_RetriesTransientRenameAndCleansTempOnExhaustion(t *testing.T) {
	l, srcExe := seedFakeWorkspace(t)
	if err := CopyShimAtomic(srcExe, l.ServiceExe); err != nil {
		t.Fatalf("initial CopyShimAtomic: %v", err)
	}

	newSrc := filepath.Join(t.TempDir(), "open-pos-launcher-v2.exe")
	if err := os.WriteFile(newSrc, []byte("launcher-binary-v2"), 0o755); err != nil {
		t.Fatalf("WriteFile v2: %v", err)
	}

	// 1. Transient sharing error on first 2 attempts succeeds on attempt 3.
	attempts := 0
	err := copyShimAtomicWithRetry(newSrc, l.ServiceExe, func(oldpath, newpath string) error {
		attempts++
		if attempts < 3 {
			return os.ErrPermission
		}
		return os.Rename(oldpath, newpath)
	}, 5, 0)
	if err != nil {
		t.Fatalf("expected transient rename retry to succeed, got %v", err)
	}
	if attempts != 3 {
		t.Fatalf("expected 3 rename attempts, got %d", attempts)
	}
	match, err := FilesSHA256Match(newSrc, l.ServiceExe)
	if err != nil || !match {
		t.Fatalf("expected destination shim to match v2 after retry, match=%v err=%v", match, err)
	}

	// 2. Exhausted retries return error and remove temporary file.
	failCalls := 0
	err = copyShimAtomicWithRetry(srcExe, l.ServiceExe, func(_, _ string) error {
		failCalls++
		return os.ErrPermission
	}, 3, 0)
	if !errors.Is(err, os.ErrPermission) {
		t.Fatalf("expected wrapped permission error, got %v", err)
	}
	if failCalls != 3 {
		t.Fatalf("expected 3 rename calls before failure, got %d", failCalls)
	}
	if _, statErr := os.Stat(l.ServiceExe + ".tmp"); !os.IsNotExist(statErr) {
		t.Fatalf("expected temp shim file removed on exhausted retries, statErr=%v", statErr)
	}
}

func TestStopAndWait_StopPendingAndContextCancellationWithZeroPollDelay(t *testing.T) {
	// 1. Already StateStopPending skips Stop() and waits until StateStopped.
	scmPending := newFakeSCM()
	scmPending.services["OpenPOS-Server"] = ServiceInfo{
		Name:   "OpenPOS-Server",
		Exists: true,
		State:  StateStopPending,
	}
	scmPending.onQuery = func(name string, call int) {
		if name == "OpenPOS-Server" && call >= 3 {
			info := scmPending.services[name]
			info.State = StateStopped
			scmPending.services[name] = info
		}
	}
	if err := stopAndWait(context.Background(), scmPending, "OpenPOS-Server", time.Second, 0); err != nil {
		t.Fatalf("stopAndWait for StateStopPending failed: %v", err)
	}
	if len(scmPending.stopped) != 0 {
		t.Fatalf("expected Stop not to be called when already StateStopPending, got %v", scmPending.stopped)
	}

	// 2. pollDelay == 0 still checks ctx.Err() on every iteration and exits promptly.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	scmRunning := newFakeSCM()
	scmRunning.stopState = StateStopPending
	scmRunning.services["OpenPOS-Server"] = ServiceInfo{
		Name:   "OpenPOS-Server",
		Exists: true,
		State:  StateRunning,
	}
	scmRunning.onQuery = func(_ string, call int) {
		if call >= 3 {
			cancel()
		}
	}
	start := time.Now()
	err := stopAndWait(ctx, scmRunning, "OpenPOS-Server", 30*time.Second, 0)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("stopAndWait with pollDelay=0 took too long on cancel: %v", elapsed)
	}
}

func TestExecuteCtl_InstallStopsRunningServicesBeforeCopyingShim(t *testing.T) {
	l, srcExe := seedFakeWorkspace(t)
	if err := os.MkdirAll(filepath.Dir(l.ServiceExe), 0o755); err != nil {
		t.Fatalf("MkdirAll ServiceDir: %v", err)
	}
	const oldShimContent = "old-shim-v0"
	if err := os.WriteFile(l.ServiceExe, []byte(oldShimContent), 0o755); err != nil {
		t.Fatalf("WriteFile old shim: %v", err)
	}

	var events []string
	scm := newFakeSCM()
	scm.services["OpenPOS-PostgreSQL"] = ServiceInfo{Name: "OpenPOS-PostgreSQL", Exists: true, State: StateRunning}
	scm.services["OpenPOS-Server"] = ServiceInfo{Name: "OpenPOS-Server", Exists: true, State: StateRunning}
	scm.onStop = func(name string) {
		raw, err := os.ReadFile(l.ServiceExe)
		if err != nil {
			t.Errorf("ReadFile shim during stop(%s): %v", name, err)
		} else if string(raw) != oldShimContent {
			t.Errorf("shim was already overwritten before stop(%s): got %q, want %q", name, string(raw), oldShimContent)
		}
		events = append(events, "stop:"+name)
	}
	scm.onCreate = func(name string) {
		events = append(events, "create:"+name)
	}

	res := ExecuteCtl(context.Background(), CtlRequest{
		Action:    ActionInstall,
		DataDir:   l.Root,
		SourceExe: srcExe,
	}, CtlDeps{
		OpenSCM: func() (SCMClient, error) { return scm, nil },
		GrantACLs: func(layout workspace.Layout) error {
			match, err := FilesSHA256Match(srcExe, layout.ServiceExe)
			if err != nil || !match {
				t.Errorf("expected shim already copied before GrantACLs, match=%v err=%v", match, err)
			}
			events = append(events, "grant_acls")
			return nil
		},
		GrantShim:      func(string) error { return nil },
		GrantAgentACLs: noAgentACLs,
		AppName:        "Open POS",
		PollDelay:      0,
	})
	if !res.OK {
		t.Fatalf("expected ActionInstall to succeed, got %+v", res)
	}

	want := []string{
		"stop:OpenPOS-Server",
		"stop:OpenPOS-PostgreSQL",
		"grant_acls",
		"create:OpenPOS-Agent",
		"create:OpenPOS-PostgreSQL",
		"create:OpenPOS-Server",
	}
	if len(events) != len(want) {
		t.Fatalf("event order = %v, want %v", events, want)
	}
	for i := range want {
		if events[i] != want[i] {
			t.Fatalf("event[%d] = %q, want %q (full=%v)", i, events[i], want[i], events)
		}
	}
	match, err := FilesSHA256Match(srcExe, l.ServiceExe)
	if err != nil || !match {
		t.Fatalf("expected final shim to match source exe, match=%v err=%v", match, err)
	}
}

func noAgentACLs(workspace.Layout, string, string) error { return nil }

func agentDeps(scm *fakeSCM) CtlDeps {
	return CtlDeps{
		OpenSCM:        func() (SCMClient, error) { return scm, nil },
		GrantACLs:      func(workspace.Layout) error { return nil },
		GrantShim:      func(string) error { return nil },
		GrantAgentACLs: noAgentACLs,
		AppName:        "Open POS",
	}
}

func installedSCM(names ...string) *fakeSCM {
	scm := newFakeSCM()
	for _, name := range names {
		scm.services[name] = ServiceInfo{Name: name, Exists: true, State: StateRunning}
	}
	return scm
}

func TestInstallThreeServices(t *testing.T) {
	l, srcExe := seedFakeWorkspace(t)
	cfg := config.Default()
	cfg.Backup.SecondaryDir = t.TempDir()
	if err := config.Save(l.ConfigFile, cfg); err != nil {
		t.Fatal(err)
	}
	scm := newFakeSCM()
	deps := agentDeps(scm)
	var granted []string
	deps.GrantAgentACLs = func(_ workspace.Layout, account, secondary string) error {
		if len(scm.created) != 3 {
			t.Errorf("permissions set before every service existed: %d", len(scm.created))
		}
		granted = []string{account, secondary}
		return nil
	}

	res := ExecuteCtl(context.Background(), CtlRequest{Action: ActionInstall, DataDir: l.Root, SourceExe: srcExe}, deps)

	if !res.OK || res.AgentService != "OpenPOS-Agent" {
		t.Fatalf("result = %+v", res)
	}
	specs := map[string]ServiceConfigSpec{}
	for _, spec := range scm.created {
		specs[spec.Name] = spec
	}
	agent := specs["OpenPOS-Agent"]
	wantArgs := []string{"--service-host", "--role=agent", "--data-dir", l.Root}
	if agent.StartName != `NT SERVICE\OpenPOS-Agent` || len(agent.Dependencies) != 0 || !slices.Equal(agent.Args, wantArgs) || agent.ExePath != l.ServiceExe {
		t.Fatalf("agent = %+v", agent)
	}
	for _, name := range []string{"OpenPOS-PostgreSQL", "OpenPOS-Server"} {
		spec := specs[name]
		if spec.StartName != ServiceAccountNetworkService || !slices.Equal(spec.ControlAccounts, []string{`NT SERVICE\OpenPOS-Agent`}) {
			t.Fatalf("%s = %+v", name, spec)
		}
	}
	if !slices.Equal(granted, []string{`NT SERVICE\OpenPOS-Agent`, cfg.Backup.SecondaryDir}) {
		t.Fatalf("granted = %v", granted)
	}
}

func TestInstallRollsBackAll(t *testing.T) {
	cases := map[string]struct {
		failCreate string
		failGrant  bool
		deleted    []string
	}{
		"agent":       {failCreate: "OpenPOS-Agent"},
		"server":      {failCreate: "OpenPOS-Server", deleted: []string{"OpenPOS-PostgreSQL", "OpenPOS-Agent"}},
		"permissions": {failGrant: true, deleted: []string{"OpenPOS-Server", "OpenPOS-PostgreSQL", "OpenPOS-Agent"}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			l, srcExe := seedFakeWorkspace(t)
			scm := newFakeSCM()
			scm.failCreateName = tc.failCreate
			deps := agentDeps(scm)
			if tc.failGrant {
				deps.GrantAgentACLs = func(workspace.Layout, string, string) error { return errors.New("denied") }
			}

			res := ExecuteCtl(context.Background(), CtlRequest{Action: ActionInstall, DataDir: l.Root, SourceExe: srcExe}, deps)

			if res.OK {
				t.Fatal("expected failure")
			}
			if !slices.Equal(scm.deleted, tc.deleted) || len(scm.services) != 0 {
				t.Fatalf("deleted = %v, left = %v", scm.deleted, scm.services)
			}
			if _, err := os.Stat(l.ServiceExe); !os.IsNotExist(err) {
				t.Fatalf("program file left behind: %v", err)
			}
		})
	}
}

func TestUninstallOrder(t *testing.T) {
	l, _ := seedFakeWorkspace(t)
	all := []string{"OpenPOS-Server", "OpenPOS-PostgreSQL", "OpenPOS-Agent"}
	scm := installedSCM(all...)

	res := ExecuteCtl(context.Background(), CtlRequest{Action: ActionUninstall, DataDir: l.Root}, agentDeps(scm))

	want := []string{"OpenPOS-Agent", "OpenPOS-Server", "OpenPOS-PostgreSQL"}
	if !res.OK || !slices.Equal(scm.stopped, want) || !slices.Equal(scm.deleted, want) {
		t.Fatalf("res=%+v stopped=%v deleted=%v", res, scm.stopped, scm.deleted)
	}

	old := installedSCM("OpenPOS-Server", "OpenPOS-PostgreSQL")
	res = ExecuteCtl(context.Background(), CtlRequest{Action: ActionUninstall, DataDir: l.Root}, agentDeps(old))
	if !res.OK {
		t.Fatalf("a missing agent is not an error: %+v", res)
	}
}

func TestSyncShimInstallsMissingAgent(t *testing.T) {
	l, srcExe := seedFakeWorkspace(t)
	if err := CopyShimAtomic(srcExe, l.ServiceExe); err != nil {
		t.Fatal(err)
	}
	newSrc := filepath.Join(t.TempDir(), "v2.exe")
	if err := os.WriteFile(newSrc, []byte("launcher-binary-v2"), 0o755); err != nil {
		t.Fatal(err)
	}
	req := CtlRequest{Action: ActionSyncShim, DataDir: l.Root, SourceExe: newSrc}

	scm := installedSCM("OpenPOS-PostgreSQL", "OpenPOS-Server")
	res := ExecuteCtl(context.Background(), req, agentDeps(scm))
	if !res.OK || res.AgentService != "OpenPOS-Agent" || !scm.services["OpenPOS-Agent"].Exists {
		t.Fatalf("res=%+v services=%v", res, scm.services)
	}

	// An agent already installed is stopped before its program file is replaced.
	if err := CopyShimAtomic(srcExe, l.ServiceExe); err != nil {
		t.Fatal(err)
	}
	scm = installedSCM("OpenPOS-PostgreSQL", "OpenPOS-Server", "OpenPOS-Agent")
	scm.onStop = func(name string) {
		if same, _ := FilesSHA256Match(newSrc, l.ServiceExe); same {
			t.Errorf("program file replaced before %s stopped", name)
		}
	}
	res = ExecuteCtl(context.Background(), req, agentDeps(scm))
	if !res.OK || len(scm.stopped) == 0 || scm.stopped[0] != "OpenPOS-Agent" || !slices.Contains(scm.started, "OpenPOS-Agent") {
		t.Fatalf("res=%+v stopped=%v started=%v", res, scm.stopped, scm.started)
	}

	// A failed addition removes the agent and leaves the POS running as before.
	scm = installedSCM("OpenPOS-PostgreSQL", "OpenPOS-Server")
	deps := agentDeps(scm)
	deps.GrantAgentACLs = func(workspace.Layout, string, string) error { return errors.New("denied") }
	res = ExecuteCtl(context.Background(), req, deps)
	if res.OK || scm.services["OpenPOS-Agent"].Exists || !slices.Equal(scm.started, []string{"OpenPOS-PostgreSQL", "OpenPOS-Server"}) {
		t.Fatalf("res=%+v services=%v started=%v", res, scm.services, scm.started)
	}
}

func TestSyncShimRestartsServicesWhenItFailsEarly(t *testing.T) {
	all := []string{"OpenPOS-PostgreSQL", "OpenPOS-Server", "OpenPOS-Agent"}
	cases := map[string]func(scm *fakeSCM, deps *CtlDeps){
		"stop": func(scm *fakeSCM, _ *CtlDeps) { scm.failStopName = "OpenPOS-PostgreSQL" },
		"copy": func(scm *fakeSCM, _ *CtlDeps) {},
		"permission": func(_ *fakeSCM, deps *CtlDeps) {
			deps.GrantShim = func(string) error { return errors.New("denied") }
		},
	}
	for name, breakIt := range cases {
		t.Run(name, func(t *testing.T) {
			l, srcExe := seedFakeWorkspace(t)
			if err := CopyShimAtomic(srcExe, l.ServiceExe); err != nil {
				t.Fatal(err)
			}
			if name == "copy" {
				// A directory cannot be copied over the program file.
				srcExe = t.TempDir()
			}
			scm := installedSCM(all...)
			deps := agentDeps(scm)
			breakIt(scm, &deps)

			res := ExecuteCtl(context.Background(), CtlRequest{Action: ActionSyncShim, DataDir: l.Root, SourceExe: srcExe}, deps)

			if res.OK {
				t.Fatalf("res=%+v", res)
			}
			for _, service := range all {
				if scm.services[service].State != StateRunning {
					t.Errorf("%s left stopped (%s)", service, res.Code)
				}
			}
		})
	}
}
