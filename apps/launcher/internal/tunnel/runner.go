package tunnel

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
)

type State string

const (
	StateOff         State = "off"
	StateDownloading State = "downloading"
	StateConnecting  State = "connecting"
	StateOnline      State = "online"
	StateError       State = "error"
)

type RunStatus struct {
	State      State
	PublicURL  string
	Temporary  bool
	Message    string
	Downloaded int64
	Total      int64
}

// RunSpec describes one tunnel. An empty Token means a temporary address.
type RunSpec struct {
	Exe             string
	ConfigFile      string
	CredentialsFile string
	Token           string
	Hostname        string
	GatewayPort     int
}

// StartFunc starts cloudflared. stop kills it; done yields once it has exited.
type StartFunc func(exe string, args []string, onLine func(string)) (stop func() error, done <-chan error, err error)

const (
	defaultRetryBase   = 5 * time.Second
	defaultRetryMax    = 60 * time.Second
	defaultStableAfter = 5 * time.Minute
)

// ErrTokenRefused means Cloudflare rejected the token; retrying cannot help.
var ErrTokenRefused = errors.New(msgTokenRefused)

// Runner keeps one cloudflared process alive.
type Runner struct {
	Start       StartFunc
	RetryBase   time.Duration
	RetryMax    time.Duration
	StableAfter time.Duration
}

func NewRunner(start StartFunc) *Runner {
	return &Runner{Start: start, RetryBase: defaultRetryBase, RetryMax: defaultRetryMax, StableAfter: defaultStableAfter}
}

// CleanRuntimeFiles removes the files that only a running tunnel needs.
func CleanRuntimeFiles(configFile, credentialsFile string) error {
	return errors.Join(removeIfExists(credentialsFile), removeIfExists(configFile))
}

// Run blocks until ctx ends or the token turns out to be unusable. No process
// and no credentials file remain once it returns.
func (r *Runner) Run(ctx context.Context, spec RunSpec, onStatus func(RunStatus)) error {
	defer func() {
		if err := CleanRuntimeFiles(spec.ConfigFile, spec.CredentialsFile); err != nil {
			slog.Error("không xóa được credentials của tunnel", "error", err)
		}
	}()

	base := RunStatus{Temporary: spec.Token == ""}
	report := func(state State, url, message string) {
		st := base
		st.State, st.PublicURL, st.Message = state, url, message
		onStatus(st)
	}

	args := QuickArgs(spec.GatewayPort)
	redact := func(s string) string { return s }
	fixedURL := ""
	if spec.Token != "" {
		creds, err := DecodeToken(spec.Token)
		if err != nil {
			report(StateError, "", err.Error())
			return err
		}
		if err := writeNamedConfig(spec, creds); err != nil {
			report(StateError, "", err.Error())
			return err
		}
		args = NamedArgs(spec.ConfigFile)
		redact = strings.NewReplacer(spec.Token, "<đã ẩn>", creds.TunnelSecret, "<đã ẩn>").Replace
		fixedURL = "https://" + spec.Hostname
	}

	var delay time.Duration
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		report(StateConnecting, "", "")
		started := time.Now()
		err := r.runOnce(ctx, spec.Exe, args, fixedURL, redact, report)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		message := redact(FriendlyError(err.Error()))
		report(StateError, "", message)
		if errors.Is(err, ErrTokenRefused) {
			slog.Error("tunnel dừng", "error", message)
			return ErrTokenRefused
		}
		delay = r.nextDelay(delay, time.Since(started))
		slog.Warn("tunnel ngắt, sẽ thử lại", "error", message, "retry_in", delay.String())
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
	}
}

func writeNamedConfig(spec RunSpec, creds Credentials) error {
	raw, err := CredentialsJSON(creds)
	if err != nil {
		return err
	}
	if err := config.WriteFileAtomic(spec.CredentialsFile, raw, 0o600); err != nil {
		return fmt.Errorf("ghi credentials của tunnel: %w", err)
	}
	yml := ConfigYAML(creds, spec.CredentialsFile, spec.GatewayPort)
	if err := config.WriteFileAtomic(spec.ConfigFile, []byte(yml), 0o600); err != nil {
		return fmt.Errorf("ghi cấu hình tunnel: %w", err)
	}
	return nil
}

// runOnce returns only after the process has exited, always with an error.
func (r *Runner) runOnce(ctx context.Context, exe string, args []string, url string, redact func(string) string, report func(State, string, string)) error {
	events := make(chan Event, 64)
	finished := make(chan struct{})
	defer close(finished)
	stop, done, err := r.Start(exe, args, func(line string) {
		slog.Debug("cloudflared", "line", redact(line))
		if ev, ok := ClassifyLine(line); ok {
			select {
			case events <- ev:
			case <-finished:
			}
		}
	})
	if err != nil {
		return fmt.Errorf("không chạy được cloudflared: %w", err)
	}
	kill := func() {
		if err := stop(); err != nil {
			slog.Error("không dừng được cloudflared", "error", err)
		}
		// Keep draining so the process's output never blocks its exit.
		for {
			select {
			case <-done:
				return
			case <-events:
			}
		}
	}

	conns := map[int]bool{}
	online := false
	lastProblem := ""
	for {
		select {
		case <-ctx.Done():
			kill()
			return ctx.Err()
		case err := <-done:
			// The reason is often printed right before the exit.
			for len(events) > 0 {
				if ev := <-events; ev.Kind == EventFatal {
					return fatalError(ev)
				} else if ev.Kind == EventTransient {
					lastProblem = ev.Text
				}
			}
			if lastProblem != "" {
				return errors.New(lastProblem)
			}
			return fmt.Errorf("cloudflared đã dừng: %v", err)
		case ev := <-events:
			switch ev.Kind {
			case EventFatal:
				kill()
				return fatalError(ev)
			case EventTransient:
				lastProblem = ev.Text
				if !online {
					report(StateConnecting, "", FriendlyError(ev.Text))
				}
				continue
			case EventQuickURL:
				url = ev.Text
			case EventRegistered:
				conns[ev.Conn] = true
				lastProblem = ""
			case EventLost:
				delete(conns, ev.Conn)
			}
			if now := url != "" && len(conns) > 0; now != online {
				online = now
				if online {
					slog.Info("tunnel đã kết nối", "url", url)
					report(StateOnline, url, "")
				} else {
					report(StateConnecting, "", "")
				}
			}
		}
	}
}

func fatalError(ev Event) error {
	if containsAny(strings.ToLower(ev.Text), tokenRefusedMarkers) {
		return fmt.Errorf("%w (%s)", ErrTokenRefused, ev.Text)
	}
	return errors.New(ev.Text)
}

func (r *Runner) nextDelay(previous, ranFor time.Duration) time.Duration {
	if previous == 0 || ranFor > r.StableAfter {
		return r.RetryBase
	}
	return min(previous*2, r.RetryMax)
}
