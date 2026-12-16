package supervisor

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

type fakeBackend struct {
	mu            sync.Mutex
	order         []string
	pgRunning     bool
	srvRunning    bool
	srvCrashCh    chan error
	healthURL     string
	stopPGErr     error
	stopServerErr error
	startPGNotify chan struct{}
	startPGGate   chan struct{}
}

func (f *fakeBackend) startPG(ctx context.Context) (int, error) {
	f.mu.Lock()
	notify := f.startPGNotify
	gate := f.startPGGate
	f.mu.Unlock()
	if gate != nil {
		if notify != nil {
			close(notify)
		}
		<-gate
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.order = append(f.order, "start-pg")
	f.pgRunning = true
	return 1001, nil
}
func (f *fakeBackend) stopPG(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.order = append(f.order, "stop-pg")
	if f.stopPGErr != nil {
		return f.stopPGErr
	}
	f.pgRunning = false
	return nil
}
func (f *fakeBackend) checkPG(context.Context) (bool, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.pgRunning, 1001
}
func (f *fakeBackend) startServer(context.Context, func(error)) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.order = append(f.order, "start-server")
	f.srvRunning = true
	return 2002, nil
}
func (f *fakeBackend) stopServer(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.order = append(f.order, "stop-server")
	if f.stopServerErr != nil {
		return f.stopServerErr
	}
	f.srvRunning = false
	return nil
}
func (f *fakeBackend) checkServer(ctx context.Context) (bool, string) {
	f.mu.Lock()
	running := f.srvRunning
	url := f.healthURL
	f.mu.Unlock()
	if !running {
		return false, ""
	}
	return probeServerHealth(ctx, http.DefaultClient, url)
}

func TestProcessSupervisor_StrictStartAndStopOrdering(t *testing.T) {
	healthSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"healthy","database":"up","version":"v1.2.3"}`))
	}))
	defer healthSrv.Close()

	fb := &fakeBackend{healthURL: healthSrv.URL}
	sup := newProcessSupervisorWithBackend(workspace.NewLayout(t.TempDir()), config.Default(), fb, nil)
	defer sup.Close()

	if err := sup.StartAll(context.Background()); err != nil {
		t.Fatalf("StartAll error = %v", err)
	}
	snap := sup.Snapshot()
	if snap.Postgres.State != StateRunning || snap.Server.State != StateRunning || snap.Server.Version != "v1.2.3" {
		t.Fatalf("unexpected running snapshot: %+v", snap)
	}

	if err := sup.StopAll(context.Background()); err != nil {
		t.Fatalf("StopAll error = %v", err)
	}
	snap = sup.Snapshot()
	if snap.Postgres.State != StateStopped || snap.Server.State != StateStopped {
		t.Fatalf("unexpected stopped snapshot: %+v", snap)
	}

	wantOrder := []string{"start-pg", "start-server", "stop-server", "stop-pg"}
	fb.mu.Lock()
	defer fb.mu.Unlock()
	if len(fb.order) != len(wantOrder) {
		t.Fatalf("order = %v, want %v", fb.order, wantOrder)
	}
	for i := range wantOrder {
		if fb.order[i] != wantOrder[i] {
			t.Fatalf("order[%d] = %s, want %s (full=%v)", i, fb.order[i], wantOrder[i], fb.order)
		}
	}
}

func TestProcessSupervisor_CloseDoesNotDeadlockWithBlockingSubscriber(t *testing.T) {
	healthSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"healthy","database":"up","version":"v1"}`))
	}))
	defer healthSrv.Close()

	fb := &fakeBackend{healthURL: healthSrv.URL}
	sup := newProcessSupervisorWithBackend(workspace.NewLayout(t.TempDir()), config.Default(), fb, nil)

	entered := make(chan struct{})
	release := make(chan struct{})
	var closeRelease sync.Once
	defer closeRelease.Do(func() { close(release) })
	sup.Subscribe(func(SystemSnapshot) {
		select {
		case <-entered:
		default:
			close(entered)
		}
		<-release
	})

	startErr := make(chan error, 1)
	go func() { startErr <- sup.StartAll(context.Background()) }()

	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("subscriber was never invoked")
	}
	select {
	case err := <-startErr:
		if err != nil {
			t.Fatalf("StartAll() error = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("StartAll deadlocked while subscriber blocked")
	}

	stopCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	stopErr := make(chan error, 1)
	go func() { stopErr <- sup.StopAll(stopCtx) }()
	select {
	case err := <-stopErr:
		if err != nil {
			t.Fatalf("StopAll() error = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("StopAll deadlocked while subscriber blocked")
	}

	closeErr := make(chan error, 1)
	go func() { closeErr <- sup.Close() }()
	select {
	case err := <-closeErr:
		if err != nil {
			t.Fatalf("Close() error = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Close deadlocked while subscriber blocked")
	}
	closeRelease.Do(func() { close(release) })
}

func TestProcessSupervisor_StartAfterCloseRejected(t *testing.T) {
	fb := &fakeBackend{}
	sup := newProcessSupervisorWithBackend(workspace.NewLayout(t.TempDir()), config.Default(), fb, nil)
	if err := sup.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if err := sup.Start(context.Background(), ServicePostgres); !errors.Is(err, ErrClosed) {
		t.Fatalf("Start after Close error = %v, want ErrClosed", err)
	}
	if err := sup.StartAll(context.Background()); !errors.Is(err, ErrClosed) {
		t.Fatalf("StartAll after Close error = %v, want ErrClosed", err)
	}
	if err := sup.Restart(context.Background(), ServicePostgres); !errors.Is(err, ErrClosed) {
		t.Fatalf("Restart after Close error = %v, want ErrClosed", err)
	}
	if err := sup.Close(); err != nil {
		t.Fatalf("second Close() error = %v", err)
	}
	fb.mu.Lock()
	defer fb.mu.Unlock()
	if len(fb.order) != 0 {
		t.Fatalf("backend calls after Close: %v", fb.order)
	}
}

func TestProcessSupervisor_CloseDuringStartStopsSpawnedPG(t *testing.T) {
	fb := &fakeBackend{
		startPGNotify: make(chan struct{}),
		startPGGate:   make(chan struct{}),
	}
	sup := newProcessSupervisorWithBackend(workspace.NewLayout(t.TempDir()), config.Default(), fb, nil)

	startErr := make(chan error, 1)
	go func() { startErr <- sup.Start(context.Background(), ServicePostgres) }()
	select {
	case <-fb.startPGNotify:
	case <-time.After(2 * time.Second):
		t.Fatal("startPG was not called")
	}

	closeErr := make(chan error, 1)
	go func() { closeErr <- sup.Close() }()
	// Give Close a moment to set the closed flag before releasing startPG.
	deadline := time.Now().Add(time.Second)
	for !sup.isClosed() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	close(fb.startPGGate)

	select {
	case err := <-startErr:
		if !errors.Is(err, ErrClosed) {
			t.Fatalf("Start error = %v, want ErrClosed", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Start did not return after Close")
	}
	select {
	case err := <-closeErr:
		if err != nil {
			t.Fatalf("Close() error = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Close did not return")
	}
	fb.mu.Lock()
	defer fb.mu.Unlock()
	found := false
	for _, step := range fb.order {
		if step == "stop-pg" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected spawned PG to be stopped after Close, order=%v", fb.order)
	}
}

func TestProcessSupervisor_StopErrorReportsStateError(t *testing.T) {
	fb := &fakeBackend{stopServerErr: errors.New("stop failed")}
	sup := newProcessSupervisorWithBackend(workspace.NewLayout(t.TempDir()), config.Default(), fb, nil)
	defer sup.Close()

	sup.setServer(func(st *ServiceStatus) { st.State = StateRunning; st.PID = 4321; st.Healthy = true })
	err := sup.Stop(context.Background(), ServiceServer)
	if err == nil {
		t.Fatal("expected stop error")
	}
	snap := sup.Snapshot()
	if snap.Server.State != StateError {
		t.Fatalf("state = %s, want error", snap.Server.State)
	}
	if snap.Server.PID != 4321 {
		t.Fatalf("PID = %d, want preserved 4321", snap.Server.PID)
	}
	if snap.Server.LastError == "" {
		t.Fatal("expected LastError to be set")
	}
}

func TestCrashTracker_CapsAtThreeRetriesInTwoMinutes(t *testing.T) {
	ct := newCrashTracker(3, 2*time.Minute)
	base := time.Unix(1_000_000, 0)

	for i, wantDelay := range []time.Duration{2 * time.Second, 5 * time.Second, 15 * time.Second} {
		delay, ok := ct.NextDelay(base.Add(time.Duration(i) * 10 * time.Second))
		if !ok || delay != wantDelay {
			t.Fatalf("attempt %d: got (%v, %v), want (%v, true)", i, delay, ok, wantDelay)
		}
	}
	if _, ok := ct.NextDelay(base.Add(40 * time.Second)); ok {
		t.Fatalf("expected 4th crash inside 2m window to stop retrying")
	}
	if _, ok := ct.NextDelay(base.Add(3 * time.Minute)); !ok {
		t.Fatalf("expected window expiry to allow restart again")
	}
}
