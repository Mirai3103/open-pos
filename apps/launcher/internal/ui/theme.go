package launcherui

import (
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	// warningTextColor meets WCAG AA contrast on light surfaces and dark
	// surfaces while Palette.Warning stays for dots and borders.
	warningTextColor = s.LightDark(s.Hex("#8A5A12"), s.Hex("#F2C14E"))

	// wizardShadowColor and wizardStripeColor tint the split-panel step cards
	// and dashed warning banner cleanly in both Cream & Roast and Espresso.
	wizardShadowColor = s.LightDark(s.Hex("#D8C9B6"), s.Hex("#0D0805"))
	wizardStripeColor = s.LightDark(s.RGBA(183, 121, 31, 0.08), s.RGBA(242, 193, 78, 0.07))

	mayCoffeeLight = func() *ui.Theme {
		t := ui.LightTheme()
		t.Dark = false
		t.Background = s.Hex("#F7F2EA")
		t.Surface = s.Hex("#FFFDF9")
		t.SurfaceHover = s.Hex("#EFE7DC")
		t.SurfacePressed = s.Hex("#EFE2D0")
		t.Border = s.Hex("#E2D6C6")
		t.BorderStrong = s.Hex("#D8C9B6")
		t.Text = s.Hex("#2B1810")
		t.TextMuted = s.Hex("#6F5A4B")
		t.Accent = s.Hex("#6B3A1E")
		t.AccentHover = s.Hex("#4A2310")
		t.AccentPressed = s.Hex("#3A1A0B")
		t.AccentText = s.Hex("#FFFAF2")
		t.Selection = s.Hex("#F3E6D8")
		t.Focus = s.Hex("#8C4F24")
		t.Success = s.Hex("#2F7D4F")
		t.Warning = s.Hex("#B7791F")
		t.Danger = s.Hex("#B42318")
		t.Radius = 8
		t.FontSize = 14
		return t
	}()

	mayCoffeeDark = func() *ui.Theme {
		t := ui.DarkTheme()
		t.Dark = true
		t.Background = s.Hex("#1A110C")
		t.Surface = s.Hex("#241811")
		t.SurfaceHover = s.Hex("#2E2017")
		t.SurfacePressed = s.Hex("#33241A")
		t.Border = s.Hex("#3A2A1F")
		t.BorderStrong = s.Hex("#443225")
		t.Text = s.Hex("#F3E9DC")
		t.TextMuted = s.Hex("#B9A593")
		t.Accent = s.Hex("#D9A66B")
		t.AccentHover = s.Hex("#E6BB88")
		t.AccentPressed = s.Hex("#C99252")
		t.AccentText = s.Hex("#1A110C")
		t.Selection = s.Hex("#3A2818")
		t.Focus = s.Hex("#D9A66B")
		t.Success = s.Hex("#6FBF8A")
		t.Warning = s.Hex("#F2C14E")
		t.Danger = s.Hex("#F07167")
		t.Radius = 8
		t.FontSize = 14
		return t
	}()
)

func ResolveTheme(pref string, systemDark bool) *ui.Theme {
	switch pref {
	case config.ThemeLight:
		return mayCoffeeLight
	case config.ThemeDark:
		return mayCoffeeDark
	default:
		if systemDark {
			return mayCoffeeDark
		}
		return mayCoffeeLight
	}
}
