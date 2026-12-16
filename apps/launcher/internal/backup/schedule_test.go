package backup

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

func TestShouldRunAuto(t *testing.T) {
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	base := ScheduleInput{
		Now:          now,
		Enabled:      true,
		HealthySince: now.Add(-10 * time.Minute),
		LastSuccess:  now.Add(-3 * time.Hour),
		Interval:     2 * time.Hour,
	}
	cases := []struct {
		name   string
		mutate func(*ScheduleInput)
		want   bool
	}{
		{"due", func(*ScheduleInput) {}, true},
		{"disabled", func(in *ScheduleInput) { in.Enabled = false }, false},
		{"busy", func(in *ScheduleInput) { in.Busy = true }, false},
		{"not healthy", func(in *ScheduleInput) { in.HealthySince = time.Time{} }, false},
		{"inside startup grace", func(in *ScheduleInput) { in.HealthySince = now.Add(-90 * time.Second) }, false},
		{"exactly at grace", func(in *ScheduleInput) { in.HealthySince = now.Add(-StartupGrace) }, true},
		{"not yet due", func(in *ScheduleInput) { in.LastSuccess = now.Add(-time.Hour) }, false},
		{"exactly due", func(in *ScheduleInput) { in.LastSuccess = now.Add(-2 * time.Hour) }, true},
		{"never backed up", func(in *ScheduleInput) { in.LastSuccess = time.Time{} }, true},
		{"catch-up after long sleep", func(in *ScheduleInput) { in.LastSuccess = now.Add(-72 * time.Hour) }, true},
		{"recent failure waits 15m", func(in *ScheduleInput) {
			in.ConsecutiveFailures, in.LastFailure = 1, now.Add(-5*time.Minute)
		}, false},
		{"failure retry after 15m", func(in *ScheduleInput) {
			in.ConsecutiveFailures, in.LastFailure = 2, now.Add(-15*time.Minute)
		}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := base
			tc.mutate(&in)
			if got := ShouldRunAuto(in); got != tc.want {
				t.Fatalf("ShouldRunAuto = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestNextDue(t *testing.T) {
	if !NextDue(time.Time{}, time.Hour).IsZero() {
		t.Fatal("no success must give zero NextDue")
	}
	last := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	if got := NextDue(last, 2*time.Hour); !got.Equal(last.Add(2 * time.Hour)) {
		t.Fatalf("NextDue = %v", got)
	}
}

func TestSystemClockNow(t *testing.T) {
	var clk Clock = SystemClock{}
	before := time.Now()
	got := clk.Now()
	after := time.Now()
	if got.Before(before) || got.After(after) {
		t.Fatalf("SystemClock.Now() = %v, want between %v and %v", got, before, after)
	}
}

func TestSchedulerRunsWhenDueAndStopsCleanly(t *testing.T) {
	var runs atomic.Int32
	ctxSeen := make(chan context.Context, 1)
	s := NewScheduler(5*time.Millisecond, func() ScheduleInput {
		return ScheduleInput{Now: time.Now(), Enabled: true, HealthySince: time.Now().Add(-time.Hour), Interval: time.Hour}
	}, func(ctx context.Context) {
		if runs.Add(1) == 1 {
			ctxSeen <- ctx
		}
	})
	s.Start()
	s.Start() // idempotent
	deadline := time.After(2 * time.Second)
	for runs.Load() == 0 {
		select {
		case <-deadline:
			t.Fatal("scheduler never ran")
		case <-time.After(5 * time.Millisecond):
		}
	}
	ctx := <-ctxSeen
	s.Stop()
	if ctx.Err() == nil {
		t.Fatal("run context must be cancelled after Stop")
	}
	s.Stop() // idempotent
}

func TestSchedulerStopWithoutStartDoesNotBlock(t *testing.T) {
	s := NewScheduler(time.Hour, func() ScheduleInput { return ScheduleInput{} }, func(context.Context) {})
	done := make(chan struct{})
	go func() { s.Stop(); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Stop blocked")
	}
}
