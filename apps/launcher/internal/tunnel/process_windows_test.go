//go:build windows

package tunnel

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

// TestHelperProcess stands in for cloudflared.exe when re-executed.
func TestHelperProcess(*testing.T) {
	if os.Getenv("OPENPOS_TUNNEL_HELPER") != "1" {
		return
	}
	fmt.Println("profile=" + os.Getenv("USERPROFILE"))
	fmt.Fprintln(os.Stderr, "tunnel_token="+os.Getenv("TUNNEL_TOKEN"))
	time.Sleep(time.Minute)
	os.Exit(0)
}

func TestStartProcess_StreamsLinesAndStops(t *testing.T) {
	t.Setenv("OPENPOS_TUNNEL_HELPER", "1")
	t.Setenv("TUNNEL_TOKEN", "from-the-machine")
	dir := t.TempDir()
	lines := make(chan string, 16)
	stop, done, err := StartProcess(dir)(os.Args[0], []string{"-test.run=^TestHelperProcess$"}, func(l string) { lines <- l })
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for len(seen) < 2 {
		select {
		case l := <-lines:
			if strings.Contains(l, "=") {
				seen[l] = true
			}
		case <-time.After(20 * time.Second):
			t.Fatalf("lines=%v", seen)
		}
	}
	if !seen["profile="+dir] || !seen["tunnel_token="] {
		t.Fatalf("the user's own cloudflared settings must not leak in: %v", seen)
	}
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("process survived stop")
	}
}
