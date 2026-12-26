package tunnel

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	lineRegistered = "2026-12-09T12:30:47Z INF Registered tunnel connection connIndex=0"
	lineLost       = "2026-12-09T12:30:47Z INF Unregistered tunnel connection connIndex=0"
	lineQuickURL   = "2026-12-09T12:30:46Z INF |  https://demo-words-here.trycloudflare.com  |"
	lineTransient  = `2026-12-09T12:31:00Z ERR Failed to dial a quic connection error="timeout" connIndex=1`
	lineBadToken   = `2026-12-09T12:30:41Z ERR Register tunnel error from server side error="Failed to get tunnel" connIndex=0`
	lineQuickBusy  = "2026-12-09T12:31:00Z ERR failed to request quick Tunnel: 429 Too Many Requests"
)

type fakeProc struct {
	args    []string
	say     func(string)
	done    chan error
	once    sync.Once
	stopped bool
}

func (p *fakeProc) exit(err error) { p.once.Do(func() { p.done <- err }) }

type runnerFixture struct {
	t        *testing.T
	spec     RunSpec
	runner   Runner
	procs    chan *fakeProc
	statuses chan RunStatus
	result   chan error
	cancel   context.CancelFunc
}

func newRunnerFixture(t *testing.T, token string) *runnerFixture {
	dir := t.TempDir()
	f := &runnerFixture{
		t: t,
		spec: RunSpec{
			Exe: "cloudflared.exe", ConfigFile: filepath.Join(dir, "cloudflared.yml"),
			CredentialsFile: filepath.Join(dir, "credentials.json"), Token: token, GatewayPort: 8790,
		},
		procs: make(chan *fakeProc, 16), statuses: make(chan RunStatus, 256), result: make(chan error, 1),
	}
	if token != "" {
		f.spec.Hostname = "order.example.com"
	}
	f.runner = Runner{
		RetryBase: time.Millisecond, RetryMax: 4 * time.Millisecond, StableAfter: time.Hour,
		Start: func(_ string, args []string, onLine func(string)) (func() error, <-chan error, error) {
			p := &fakeProc{args: args, say: onLine, done: make(chan error, 1)}
			f.procs <- p
			return func() error { p.stopped = true; p.exit(errors.New("killed")); return nil }, p.done, nil
		},
	}
	return f
}

func (f *runnerFixture) run() {
	ctx, cancel := context.WithCancel(context.Background())
	f.cancel = cancel
	f.t.Cleanup(cancel)
	go func() { f.result <- f.runner.Run(ctx, f.spec, func(st RunStatus) { f.statuses <- st }) }()
}

func (f *runnerFixture) proc() *fakeProc {
	f.t.Helper()
	select {
	case p := <-f.procs:
		return p
	case <-time.After(5 * time.Second):
		f.t.Fatal("no process started")
		return nil
	}
}

func (f *runnerFixture) wait(state State) RunStatus {
	f.t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case st := <-f.statuses:
			if st.State == state {
				return st
			}
		case <-deadline:
			f.t.Fatalf("state %s not reached", state)
		}
	}
}

func (f *runnerFixture) finish() error {
	f.t.Helper()
	select {
	case err := <-f.result:
		return err
	case <-time.After(5 * time.Second):
		f.t.Fatal("Run did not return")
		return nil
	}
}

func TestRunner_QuickNeedsURLAndConnection(t *testing.T) {
	f := newRunnerFixture(t, "")
	f.run()
	p := f.proc()
	p.say(lineRegistered)
	p.say(lineTransient) // flushes: the connection alone must not mean online
	p.say(lineQuickURL)
	st := f.wait(StateOnline)
	if st.PublicURL != "https://demo-words-here.trycloudflare.com" || !st.Temporary {
		t.Fatalf("%+v", st)
	}
	if strings.Join(p.args, " ") != strings.Join(QuickArgs(8790), " ") {
		t.Fatalf("args=%q", p.args)
	}
}

func TestRunner_NamedLifecycle(t *testing.T) {
	f := newRunnerFixture(t, testToken())
	f.run()
	p := f.proc()
	if joined := strings.Join(p.args, " "); strings.Contains(joined, testToken()) || strings.Contains(joined, "c2VjcmV0") {
		t.Fatal("secret in command line")
	}
	if _, err := os.Stat(f.spec.CredentialsFile); err != nil {
		t.Fatal(err)
	}
	p.say(lineRegistered)
	if st := f.wait(StateOnline); st.PublicURL != "https://order.example.com" || st.Temporary {
		t.Fatalf("%+v", st)
	}
	p.say(lineTransient)
	p.say(lineLost)
	if st := <-f.statuses; st.State != StateConnecting {
		t.Fatalf("a transient error must not change an online tunnel; got %+v", st)
	}
	f.cancel()
	if err := f.finish(); !errors.Is(err, context.Canceled) {
		t.Fatalf("err=%v", err)
	}
	if !p.stopped {
		t.Fatal("process not stopped")
	}
	for _, path := range []string{f.spec.CredentialsFile, f.spec.ConfigFile} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("%s left behind", path)
		}
	}
}

func TestRunner_ConnectingShowsNetworkProblem(t *testing.T) {
	f := newRunnerFixture(t, "")
	f.run()
	f.wait(StateConnecting)
	f.proc().say(lineTransient)
	if st := f.wait(StateConnecting); st.Message != msgNoNetwork {
		t.Fatalf("%+v", st)
	}
}

func TestRunner_RefusedTokenStopsForGood(t *testing.T) {
	f := newRunnerFixture(t, testToken())
	f.run()
	p := f.proc()
	p.say(lineBadToken)
	p.say(lineBadToken)
	if err := f.finish(); !errors.Is(err, ErrTokenRefused) {
		t.Fatalf("err=%v", err)
	}
	if st := f.wait(StateError); st.Message != msgTokenRefused {
		t.Fatalf("%+v", st)
	}
	if !p.stopped || len(f.procs) != 0 {
		t.Fatalf("stopped=%v restarted=%d", p.stopped, len(f.procs))
	}
}

func TestRunner_InvalidTokenNeverStarts(t *testing.T) {
	f := newRunnerFixture(t, "garbage")
	f.run()
	if err := f.finish(); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("err=%v", err)
	}
	if len(f.procs) != 0 {
		t.Fatal("must not fall back to a quick tunnel")
	}
}

func TestRunner_QuickRefusedRetries(t *testing.T) {
	f := newRunnerFixture(t, "")
	f.run()
	first := f.proc()
	first.say(lineQuickBusy)
	if st := f.wait(StateError); st.Message != msgQuickRefused {
		t.Fatalf("%+v", st)
	}
	f.proc()
	if !first.stopped {
		t.Fatal("the first process must be stopped before the second starts")
	}
}

func TestRunner_RestartAfterCrashForgetsOldURL(t *testing.T) {
	f := newRunnerFixture(t, "")
	f.run()
	p := f.proc()
	p.say(lineQuickURL)
	p.say(lineRegistered)
	f.wait(StateOnline)
	p.exit(errors.New("crash"))
	if st := f.wait(StateError); st.PublicURL != "" {
		t.Fatalf("stale address: %+v", st)
	}
	f.proc()
}

func TestRunner_StartFailureRetries(t *testing.T) {
	f := newRunnerFixture(t, "")
	start, failed := f.runner.Start, false
	f.runner.Start = func(exe string, args []string, onLine func(string)) (func() error, <-chan error, error) {
		if !failed {
			failed = true
			return nil, nil, errors.New("blocked by antivirus")
		}
		return start(exe, args, onLine)
	}
	f.run()
	if st := f.wait(StateError); !strings.Contains(st.Message, "blocked by antivirus") {
		t.Fatalf("%+v", st)
	}
	f.proc()
}

func TestRunner_NextDelay(t *testing.T) {
	r := Runner{RetryBase: 5 * time.Second, RetryMax: 60 * time.Second, StableAfter: 5 * time.Minute}
	var got []time.Duration
	var d time.Duration
	for range 6 {
		d = r.nextDelay(d, time.Second)
		got = append(got, d/time.Second)
	}
	for i, want := range []time.Duration{5, 10, 20, 40, 60, 60} {
		if got[i] != want {
			t.Fatalf("delays=%v", got)
		}
	}
	if d := r.nextDelay(60*time.Second, 6*time.Minute); d != 5*time.Second {
		t.Fatalf("after a stable run: %v", d)
	}
}

// cloudflared prints the refusal and exits by itself when a quick tunnel is denied.
func TestRunner_ReasonSurvivesImmediateExit(t *testing.T) {
	for range 50 {
		f := newRunnerFixture(t, "")
		first := true
		f.runner.Start = func(_ string, _ []string, onLine func(string)) (func() error, <-chan error, error) {
			p := &fakeProc{done: make(chan error, 1)}
			if first {
				first = false
				onLine(lineQuickBusy)
				p.exit(errors.New("exit status 1"))
			}
			return func() error { p.exit(nil); return nil }, p.done, nil
		}
		f.run()
		if st := f.wait(StateError); st.Message != msgQuickRefused {
			t.Fatalf("%+v", st)
		}
		f.cancel()
		_ = f.finish()
	}
}
