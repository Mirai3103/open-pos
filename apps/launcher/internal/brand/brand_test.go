package brand

import "testing"

func TestCurrent(t *testing.T) {
	c := Current()
	if c.AppName == "" || c.LauncherName == "" || c.WindowTitle == "" {
		t.Fatalf("expected non-empty launcher brand config, got %+v", c)
	}
}
