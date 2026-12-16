package supervisor

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLogBuffer_RingEvictionAndJSONFormatting(t *testing.T) {
	buf := NewLogBuffer(3, nil)
	buf.AppendLine(`{"time":"2026-12-15T13:45:02Z","level":"INFO","msg":"starting pos-cafe backend","bind_addr":"0.0.0.0:8080"}`)
	buf.AppendLine(`{"time":"2026-12-15T13:45:03Z","level":"ERROR","msg":"db ping failed"}`)
	buf.AppendLine("plain postgres line WARNING: checkpoint")
	buf.AppendLine("fourth line evicts first")

	entries := buf.Entries()
	if len(entries) != 3 {
		t.Fatalf("expected 3 buffered entries, got %d", len(entries))
	}
	if entries[0].Level != LevelError || !strings.Contains(entries[0].Message, "db ping failed") {
		t.Errorf("unexpected entry[0]: %+v", entries[0])
	}
	if entries[1].Level != LevelWarn {
		t.Errorf("expected WARNING detection on plain line: %+v", entries[1])
	}
}

func TestRotatingFileWriter_RotatesAtMaxBytes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "server.log")
	w, err := NewRotatingFileWriter(path, 50, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()

	for range 4 {
		if _, err := w.Write([]byte(strings.Repeat("x", 30) + "\n")); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(path + ".1"); err != nil {
		t.Errorf("expected rotated backup %s.1 to exist: %v", path, err)
	}
	if _, err := os.Stat(path + ".3"); !os.IsNotExist(err) {
		t.Errorf("expected backup count capped at 2")
	}
}

func TestLogBuffer_RedactsSecretsAndSubscribes(t *testing.T) {
	buf := NewLogBuffer(10, nil)
	calls := 0
	unsub := buf.Subscribe(func() { calls++ })

	buf.AppendLine("dsn postgres://cafe:secretpw@db:5432/pos-cafe ok")
	entries := buf.Entries()
	if len(entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(entries))
	}
	if strings.Contains(entries[0].Message, "secretpw") || !strings.Contains(entries[0].Message, "cafe:***@") {
		t.Errorf("expected secret redacted, got %q", entries[0].Message)
	}
	if calls != 1 {
		t.Fatalf("expected subscriber called once, got %d", calls)
	}

	unsub()
	buf.Clear()
	if len(buf.Entries()) != 0 {
		t.Errorf("expected buffer empty after Clear")
	}
	if calls != 1 {
		t.Errorf("expected subscriber not called after unsubscribe, got %d", calls)
	}
}

type failingWriter struct{ err error }

func (f failingWriter) Write(p []byte) (int, error) { return 0, f.err }

func TestLogBuffer_WritePropagatesSinkError(t *testing.T) {
	sinkErr := errors.New("disk full")
	buf := NewLogBuffer(10, failingWriter{err: sinkErr})
	if _, err := buf.Write([]byte("line\n")); !errors.Is(err, sinkErr) {
		t.Fatalf("expected sink error %v, got %v", sinkErr, err)
	}
}

func TestLogBuffer_WriteHandlesPartialLines(t *testing.T) {
	buf := NewLogBuffer(10, nil)
	if n, err := buf.Write([]byte("first line\nsec")); err != nil || n != 14 {
		t.Fatalf("write returned n=%d err=%v", n, err)
	}
	if got := len(buf.Entries()); got != 1 {
		t.Fatalf("expected 1 complete line, got %d", got)
	}
	if _, err := buf.Write([]byte("ond line\n")); err != nil {
		t.Fatal(err)
	}
	entries := buf.Entries()
	if len(entries) != 2 || entries[1].Message != "second line" {
		t.Fatalf("unexpected entries: %+v", entries)
	}
}

func TestTailFile_ReadsAppendedLines(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "server.log")
	if err := os.WriteFile(path, []byte("initial line\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	buf := NewLogBuffer(10, nil)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		TailFile(ctx, path, buf)
		close(done)
	}()
	defer func() {
		cancel()
		<-done
	}()

	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("appended line\n"); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	_ = f.Close()

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		entries := buf.Entries()
		if len(entries) >= 2 {
			if entries[1].Message != "appended line" {
				t.Fatalf("unexpected second entry: %+v", entries[1])
			}
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("tailer did not pick up appended line; entries=%+v", buf.Entries())
}
