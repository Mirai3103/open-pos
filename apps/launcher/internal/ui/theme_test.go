package launcherui

import (
	"math"
	"testing"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	s "github.com/egoist/mygo/style"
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

func relativeLuminance(c s.Color) float64 {
	lin := func(v uint8) float64 {
		x := float64(v) / 255
		if x <= 0.04045 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(c.R) + 0.7152*lin(c.G) + 0.0722*lin(c.B)
}

func contrastRatio(a, b s.Color) float64 {
	la, lb := relativeLuminance(a), relativeLuminance(b)
	hi, lo := math.Max(la, lb), math.Min(la, lb)
	return (hi + 0.05) / (lo + 0.05)
}

func TestWarningTextContrast(t *testing.T) {
	lightColor, darkColor, ok := warningTextColor.Pair()
	if !ok {
		t.Fatal("warningTextColor must be a LightDark pair")
	}
	light := ResolveTheme(config.ThemeLight, false)
	dark := ResolveTheme(config.ThemeDark, true)
	for name, bg := range map[string]s.Color{
		"Surface":      light.Surface,
		"SurfaceHover": light.SurfaceHover,
		"Background":   light.Background,
	} {
		if ratio := contrastRatio(lightColor, bg); ratio < 4.5 {
			t.Errorf("light warning text on %s contrast = %.2f, want >= 4.5", name, ratio)
		}
	}
	for name, bg := range map[string]s.Color{
		"Surface":      dark.Surface,
		"SurfaceHover": dark.SurfaceHover,
		"Background":   dark.Background,
	} {
		if ratio := contrastRatio(darkColor, bg); ratio < 4.5 {
			t.Errorf("dark warning text on %s contrast = %.2f, want >= 4.5", name, ratio)
		}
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
