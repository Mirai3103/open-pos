package backup

import (
	"context"
	"sync"
	"sync/atomic"
	"time"
)

// Clock supplies the current wall-clock time.
type Clock interface {
	Now() time.Time
}

// SystemClock implements Clock using time.Now.
type SystemClock struct{}

// Now returns the current local time from time.Now.
func (SystemClock) Now() time.Time { return time.Now() }

// Scheduling policy constants for automatic and pre-stop backups.
const (
	SchedulerTick          = time.Minute
	StartupGrace           = 2 * time.Minute
	RetryAfterFailure      = 15 * time.Minute
	FailureNotifyThreshold = 3
	PreStopFreshness       = 10 * time.Minute
)

// ScheduleInput captures the snapshot evaluated on each scheduler tick.
type ScheduleInput struct {
	Now                 time.Time
	Enabled             bool
	HealthySince        time.Time // zero when services are not both running and healthy
	Busy                bool
	LastSuccess         time.Time
	LastFailure         time.Time
	ConsecutiveFailures int
	Interval            time.Duration
}

// NextDue returns when the next automatic backup is due, or zero if no backup has succeeded yet.
func NextDue(lastSuccess time.Time, interval time.Duration) time.Time {
	if lastSuccess.IsZero() {
		return time.Time{}
	}
	return lastSuccess.Add(interval)
}

// ShouldRunAuto reports whether an automatic backup should start given the current state snapshot.
func ShouldRunAuto(in ScheduleInput) bool {
	if !in.Enabled || in.Busy || in.HealthySince.IsZero() {
		return false
	}
	if in.Now.Sub(in.HealthySince) < StartupGrace {
		return false
	}
	if in.ConsecutiveFailures > 0 && in.Now.Sub(in.LastFailure) < RetryAfterFailure {
		return false
	}
	due := NextDue(in.LastSuccess, in.Interval)
	return due.IsZero() || !in.Now.Before(due)
}

// Scheduler periodically evaluates ShouldRunAuto and invokes run while not stopped.
type Scheduler struct {
	tick    time.Duration
	state   func() ScheduleInput
	run     func(context.Context)
	ctx     context.Context
	cancel  context.CancelFunc
	done    chan struct{}
	started atomic.Bool
	once    sync.Once
}

// NewScheduler creates a Scheduler that polls state every tick and runs backups with a cancellable context.
func NewScheduler(tick time.Duration, state func() ScheduleInput, run func(context.Context)) *Scheduler {
	if tick <= 0 {
		tick = SchedulerTick
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Scheduler{tick: tick, state: state, run: run, ctx: ctx, cancel: cancel, done: make(chan struct{})}
}

// Start launches the scheduler loop once. Subsequent calls are no-ops.
func (s *Scheduler) Start() {
	if s.started.CompareAndSwap(false, true) {
		go s.loop()
	}
}

func (s *Scheduler) loop() {
	defer close(s.done)
	if s.ctx.Err() != nil {
		return
	}
	t := time.NewTicker(s.tick)
	defer t.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-t.C:
			if ShouldRunAuto(s.state()) {
				s.run(s.ctx)
			}
		}
	}
}

// Stop cancels the loop (and any running job's context) and waits for it to exit.
func (s *Scheduler) Stop() {
	s.once.Do(s.cancel)
	if s.started.Load() {
		<-s.done
	}
}
