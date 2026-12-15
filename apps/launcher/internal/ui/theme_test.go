package launcherui

import (
	"testing"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	"github.com/egoist/mygo/ui"
)

func TestResolveTheme_LightAndDarkTokens(t *testing.T) {
	light := ResolveTheme(config.ThemeLight, true)
	if light.Dark {
		t.Fatalf("expected light theme")
	}
	dark := ResolveTheme(config.ThemeDark, false)
	if !dark.Dark {
		t.Fatalf("expected dark theme")
	}
	sysDark := ResolveTheme(config.ThemeSystem, true)
	if !sysDark.Dark {
		t.Fatalf("expected system dark theme")
	}
}

func TestSharedComponents_NoUntrackedReads(t *testing.T) {
	st := ui.NewSignal(supervisor.StateRunning)
	ok := ui.NewSignal(true)
	sw := ui.NewSignal(false)

	tt := ui.NewTester(func() {
		ui.Themed(ResolveTheme(config.ThemeLight, false)).Children(func() {
			Card(func() {
				StatusBadge(st.Get, ok.Get)
				SettingSwitchRow("Khởi động cùng Windows", "Tự mở khi bật máy", sw, false, "")
			})
		})
	}, 640, 400)

	if !tt.HasText("Đang chạy") {
		t.Errorf("expected Đang chạy badge, got %q", tt.Texts())
	}
	st.Set(supervisor.StateStopped)
	if !tt.HasText("Đã dừng") {
		t.Errorf("expected Đã dừng after signal update, got %q", tt.Texts())
	}
	assertCleanTester(t, tt)
}

func assertCleanTester(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
	if se := tt.StaticEffects(); len(se) > 0 {
		t.Errorf("static effects: %v", se)
	}
	if ow := tt.OwnedWrites(); len(ow) > 0 {
		t.Errorf("owned writes: %v", ow)
	}
}
