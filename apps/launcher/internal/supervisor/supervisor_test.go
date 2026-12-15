package supervisor

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

type fakeBackend struct {
	mu         sync.Mutex
	order      []string
	pgRunning  bool
	srvRunning bool
	srvCrashCh chan error
	healthURL  string
}

func (f *fakeBackend) startPG(context.Context) (int, error) {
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
