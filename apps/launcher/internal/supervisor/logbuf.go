package supervisor

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
)

type LogLevel string

const (
	LevelInfo  LogLevel = "INFO"
	LevelWarn  LogLevel = "WARN"
	LevelError LogLevel = "ERROR"
)

type LogEntry struct {
	ID        uint64
	Timestamp string
	Level     LogLevel
	Message   string
	Raw       string
}

type LogReader interface {
	Entries() []LogEntry
	Subscribe(fn func()) (unsubscribe func())
	Clear()
}

type LogBuffer struct {
	mu      sync.Mutex
	cap     int
	nextID  uint64
	entries []LogEntry
	sink    io.Writer
	partial string
	subs    map[int]func()
	nextSub int
}

func NewLogBuffer(capacity int, sink io.Writer) *LogBuffer {
	if capacity <= 0 {
		capacity = 1000
	}
	return &LogBuffer{
		cap:     capacity,
		entries: make([]LogEntry, 0, capacity),
		sink:    sink,
		subs:    make(map[int]func()),
	}
}

func (b *LogBuffer) Write(p []byte) (int, error) {
	if b.sink != nil {
		b.mu.Lock()
		_, err := b.sink.Write(p)
		b.mu.Unlock()
		if err != nil {
			return 0, err
		}
	}
	b.mu.Lock()
	text := b.partial + string(p)
	lines := strings.Split(text, "\n")
	b.partial = lines[len(lines)-1]
	b.mu.Unlock()

	for _, line := range lines[:len(lines)-1] {
		line = strings.TrimRight(line, "\r")
		if line != "" {
			b.AppendLine(line)
		}
	}
	return len(p), nil
}

func (b *LogBuffer) AppendLine(raw string) {
	sanitized := config.RedactSecrets(raw)
	entry := FormatServerLogLine(sanitized)

	b.mu.Lock()
	b.nextID++
	entry.ID = b.nextID
	if len(b.entries) == b.cap {
		copy(b.entries, b.entries[1:])
		b.entries[len(b.entries)-1] = entry
	} else {
		b.entries = append(b.entries, entry)
	}
	subs := make([]func(), 0, len(b.subs))
	for _, fn := range b.subs {
		subs = append(subs, fn)
	}
	b.mu.Unlock()

	for _, fn := range subs {
		fn()
	}
}

func (b *LogBuffer) Entries() []LogEntry {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]LogEntry, len(b.entries))
	copy(out, b.entries)
	return out
}

func (b *LogBuffer) Clear() {
	b.mu.Lock()
	b.entries = b.entries[:0]
	subs := make([]func(), 0, len(b.subs))
	for _, fn := range b.subs {
		subs = append(subs, fn)
	}
	b.mu.Unlock()
	for _, fn := range subs {
		fn()
	}
}

func (b *LogBuffer) Subscribe(fn func()) func() {
	b.mu.Lock()
	id := b.nextSub
	b.nextSub++
	b.subs[id] = fn
	b.mu.Unlock()
	return func() {
		b.mu.Lock()
		delete(b.subs, id)
		b.mu.Unlock()
	}
}

func FormatServerLogLine(raw string) LogEntry {
	trimmed := strings.TrimSpace(raw)
	if strings.HasPrefix(trimmed, "{") {
		var m map[string]any
		if err := json.Unmarshal([]byte(trimmed), &m); err == nil {
			msg, _ := m["msg"].(string)
			lvlStr, _ := m["level"].(string)
			tsStr, _ := m["time"].(string)
			if t, err := time.Parse(time.RFC3339Nano, tsStr); err == nil {
				tsStr = t.Local().Format("15:04:05")
			}
			lvl := parseLevel(lvlStr)
			var extras []string
			for k, v := range m {
				if k == "time" || k == "level" || k == "msg" {
					continue
				}
				extras = append(extras, fmt.Sprintf("%s=%v", k, v))
			}
			sort.Strings(extras)
			full := msg
			if len(extras) > 0 {
				full = strings.TrimSpace(msg + " " + strings.Join(extras, " "))
			}
			return LogEntry{Timestamp: tsStr, Level: lvl, Message: full, Raw: raw}
		}
	}

	lvl := LevelInfo
	upper := strings.ToUpper(trimmed)
	switch {
	case strings.Contains(upper, "ERROR") || strings.Contains(upper, "FATAL") || strings.Contains(upper, "PANIC"):
		lvl = LevelError
	case strings.Contains(upper, "WARN"):
		lvl = LevelWarn
	}
	return LogEntry{
		Timestamp: time.Now().Format("15:04:05"),
		Level:     lvl,
		Message:   trimmed,
		Raw:       raw,
	}
}

func parseLevel(s string) LogLevel {
	switch strings.ToUpper(s) {
	case "ERROR", "FATAL":
		return LevelError
	case "WARN", "WARNING":
		return LevelWarn
	default:
		return LevelInfo
	}
}

type RotatingFileWriter struct {
	mu         sync.Mutex
	path       string
	maxBytes   int64
	maxBackups int
	file       *os.File
	size       int64
}

func NewRotatingFileWriter(path string, maxBytes int64, maxBackups int) (*RotatingFileWriter, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, err
	}
	st, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	return &RotatingFileWriter{
		path:       path,
		maxBytes:   maxBytes,
		maxBackups: maxBackups,
		file:       f,
		size:       st.Size(),
	}, nil
}

func (w *RotatingFileWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file == nil {
		return 0, os.ErrClosed
	}
	if w.maxBytes > 0 && w.size+int64(len(p)) > w.maxBytes {
		if err := w.rotateLocked(); err != nil {
			return 0, err
		}
	}
	n, err := w.file.Write(p)
	w.size += int64(n)
	return n, err
}

func (w *RotatingFileWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file == nil {
		return nil
	}
	err := w.file.Close()
	w.file = nil
	return err
}

func (w *RotatingFileWriter) rotateLocked() error {
	if w.file != nil {
		_ = w.file.Close()
		w.file = nil
	}
	if err := rotateFiles(w.path, w.maxBackups); err != nil {
		if f, openErr := os.OpenFile(w.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); openErr == nil {
			w.file = f
			if st, statErr := f.Stat(); statErr == nil {
				w.size = st.Size()
			}
		}
		return err
	}
	f, err := os.OpenFile(w.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	w.file = f
	w.size = 0
	return nil
}

func RotateIfLarger(path string, maxBytes int64, maxBackups int) error {
	st, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if st.Size() < maxBytes {
		return nil
	}
	return rotateFiles(path, maxBackups)
}

func rotateFiles(path string, maxBackups int) error {
	if maxBackups <= 0 {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	if err := os.Remove(fmt.Sprintf("%s.%d", path, maxBackups)); err != nil && !os.IsNotExist(err) {
		return err
	}
	for i := maxBackups - 1; i >= 1; i-- {
		old := fmt.Sprintf("%s.%d", path, i)
		dst := fmt.Sprintf("%s.%d", path, i+1)
		if err := os.Rename(old, dst); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	if err := os.Rename(path, path+".1"); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// TailFile polls path for appended lines until ctx is cancelled.
func TailFile(ctx context.Context, path string, buf *LogBuffer) {
	var offset int64
	if st, err := os.Stat(path); err == nil && st.Size() > 32*1024 {
		offset = st.Size() - 32*1024
	}
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	readNew := func() {
		f, err := os.Open(path)
		if err != nil {
			return
		}
		defer f.Close()
		st, err := f.Stat()
		if err != nil {
			return
		}
		if st.Size() < offset {
			offset = 0
		}
		if st.Size() == offset {
			return
		}
		if _, err := f.Seek(offset, io.SeekStart); err != nil {
			return
		}
		start := offset
		consumed := int64(0)
		r := bufio.NewReader(f)
		for {
			line, err := r.ReadString('\n')
			if err == nil {
				consumed += int64(len(line))
				if trimmed := strings.TrimSpace(line); trimmed != "" {
					buf.AppendLine(trimmed)
				}
				continue
			}
			if err == io.EOF {
				break
			}
			return
		}
		offset = start + consumed
	}

	readNew()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			readNew()
		}
	}
}
