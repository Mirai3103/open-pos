package app

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
)

var (
	logGlobalMu      sync.Mutex
	currentLog       *workspaceLog
	originalLogger   *slog.Logger
	launcherLogPath  string
	launcherLogBytes = int64(10 * 1024 * 1024)
	launcherLogFiles = 5
)

type workspaceLog struct {
	mu     sync.RWMutex
	path   string
	writer *supervisor.RotatingFileWriter
}

func (l *workspaceLog) Write(p []byte) (int, error) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	if l.writer == nil {
		return len(p), nil
	}
	return l.writer.Write(p)
}

func openWorkspaceLog(path string) error {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	newWriter, err := supervisor.NewRotatingFileWriter(path, launcherLogBytes, launcherLogFiles)
	if err != nil {
		return err
	}
	logGlobalMu.Lock()
	defer logGlobalMu.Unlock()
	if currentLog != nil {
		currentLog.mu.Lock()
		old := currentLog.writer
		currentLog.writer = newWriter
		currentLog.path = path
		currentLog.mu.Unlock()
		launcherLogPath = path
		if old != nil {
			_ = old.Close()
		}
		return nil
	}
	l := &workspaceLog{path: path, writer: newWriter}
	currentLog = l
	launcherLogPath = path
	originalLogger = slog.Default()
	handler := slog.NewTextHandler(l, &slog.HandlerOptions{Level: slog.LevelInfo})
	slog.SetDefault(slog.New(&redactHandler{next: handler}))
	return nil
}

func closeWorkspaceLog(path string) {
	logGlobalMu.Lock()
	defer logGlobalMu.Unlock()
	if currentLog == nil {
		return
	}
	if path != "" && launcherLogPath != path && currentLog.path != path {
		return
	}
	currentLog.mu.Lock()
	writer := currentLog.writer
	currentLog.writer = nil
	currentLog.path = ""
	currentLog.mu.Unlock()
	if writer != nil {
		_ = writer.Close()
	}
	currentLog = nil
	launcherLogPath = ""
	if originalLogger != nil {
		slog.SetDefault(originalLogger)
		originalLogger = nil
	}
}

type redactHandler struct {
	next slog.Handler
}

func (h *redactHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.next.Enabled(ctx, level)
}

func (h *redactHandler) Handle(ctx context.Context, r slog.Record) error {
	nr := slog.NewRecord(r.Time, r.Level, config.RedactSecrets(r.Message), r.PC)
	r.Attrs(func(a slog.Attr) bool {
		nr.AddAttrs(redactAttr(a))
		return true
	})
	return h.next.Handle(ctx, nr)
}

func (h *redactHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	redacted := make([]slog.Attr, len(attrs))
	for i, a := range attrs {
		redacted[i] = redactAttr(a)
	}
	return &redactHandler{next: h.next.WithAttrs(redacted)}
}

func (h *redactHandler) WithGroup(name string) slog.Handler {
	return &redactHandler{next: h.next.WithGroup(name)}
}

func sensitiveLogKey(key string) bool {
	lower := strings.ToLower(strings.TrimSpace(key))
	switch lower {
	case "pin", "password", "passwd", "secret", "token", "database_url", "dsn":
		return true
	}
	return strings.Contains(lower, "password") ||
		strings.Contains(lower, "secret") ||
		strings.Contains(lower, "database_url") ||
		strings.Contains(lower, "token") ||
		strings.HasSuffix(lower, "_pin") ||
		strings.HasPrefix(lower, "pin_")
}

func redactAttr(a slog.Attr) slog.Attr {
	if a.Equal(slog.Attr{}) {
		return a
	}
	a.Value = a.Value.Resolve()
	if a.Value.Kind() == slog.KindGroup {
		group := a.Value.Group()
		redacted := make([]slog.Attr, len(group))
		for i, child := range group {
			redacted[i] = redactAttr(child)
		}
		return slog.Group(a.Key, attrsToAny(redacted)...)
	}
	if sensitiveLogKey(a.Key) {
		return slog.String(a.Key, "***")
	}
	switch a.Value.Kind() {
	case slog.KindString:
		return slog.String(a.Key, config.RedactSecrets(a.Value.String()))
	case slog.KindAny:
		v := a.Value.Any()
		if err, ok := v.(error); ok {
			return slog.String(a.Key, config.RedactSecrets(err.Error()))
		}
		s := fmt.Sprint(v)
		if redacted := config.RedactSecrets(s); redacted != s {
			return slog.String(a.Key, redacted)
		}
	}
	return a
}

func attrsToAny(attrs []slog.Attr) []any {
	out := make([]any, len(attrs))
	for i, a := range attrs {
		out[i] = a
	}
	return out
}
