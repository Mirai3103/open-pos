package winservice

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

type fakeSCM struct {
	services       map[string]ServiceInfo
	failCreateName string
	created        []ServiceConfigSpec
	deleted        []string
	stopped        []string
	started        []string
}

func newFakeSCM() *fakeSCM {
	return &fakeSCM{services: make(map[string]ServiceInfo)}
}

func (f *fakeSCM) Query(_ context.Context, name string) (ServiceInfo, error) {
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
	f.stopped = append(f.stopped, name)
	info := f.services[name]
	info.State = StateStopped
	f.services[name] = info
	return nil
}

func (f *fakeSCM) CreateOrUpdate(_ context.Context, spec ServiceConfigSpec) error {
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
		OpenSCM:   func() (SCMClient, error) { return scmFail, nil },
		GrantACLs: func(workspace.Layout) error { return nil },
		GrantShim: func(string) error { return nil },
		AppName:   "Open POS",
		PollDelay: 0,
	})
	if res.OK {
		t.Fatalf("expected failure when server service fails")
	}
	if len(scmFail.deleted) != 1 || scmFail.deleted[0] != "OpenPOS-PostgreSQL" {
		t.Fatalf("expected rollback delete of OpenPOS-PostgreSQL, got %v", scmFail.deleted)
	}

	// 2. Happy path install registers both with dependency.
	scmOK := newFakeSCM()
	res = ExecuteCtl(context.Background(), CtlRequest{
		Action:    ActionInstall,
		DataDir:   l.Root,
		SourceExe: srcExe,
	}, CtlDeps{
		OpenSCM:   func() (SCMClient, error) { return scmOK, nil },
		GrantACLs: func(workspace.Layout) error { return nil },
		GrantShim: func(string) error { return nil },
		AppName:   "Open POS",
		PollDelay: 0,
	})
	if !res.OK || res.PostgresService != "OpenPOS-PostgreSQL" || res.ServerService != "OpenPOS-Server" {
		t.Fatalf("unexpected install result: %+v", res)
	}
	if len(scmOK.created) != 2 || len(scmOK.created[1].Dependencies) != 1 || scmOK.created[1].Dependencies[0] != "OpenPOS-PostgreSQL" {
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
		OpenSCM:   func() (SCMClient, error) { return scm, nil },
		GrantShim: func(string) error { return nil },
		AppName:   "Open POS",
		PollDelay: 0,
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
