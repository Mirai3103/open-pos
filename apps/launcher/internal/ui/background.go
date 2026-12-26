package launcherui

import (
	"context"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/app"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// runsInAgent reports whether the background agent does the background work.
func runsInAgent(cfg config.Config) bool {
	return cfg.ServiceMode.Enabled && cfg.ServiceMode.AgentServiceName != ""
}

// stagedPromise says when a downloaded update will be installed.
func stagedPromise(cfg config.Config) string {
	switch {
	case !runsInAgent(cfg):
		return " — sẽ tự cài khi mở lại Launcher"
	case cfg.Update.AutoApply:
		return " — sẽ tự cài lúc 3–5 giờ sáng"
	default:
		return ""
	}
}

// backgroundBanner reports trouble with whoever does the background work, on
// every screen.
func backgroundBanner(bg *ui.Signal[app.BackgroundStatus], start func(context.Context) error) {
	c := ui.Current()
	alive := true
	ui.OnCleanup(func() { alive = false })
	busy := ui.NewSignal(false)

	ui.Show(func() bool { return bg.Get().Message != "" }, func() {
		ui.Row().Style(
			s.Width(s.Fill), s.Align(s.Center), s.Gap(12), s.Padding(10, 24),
			s.Background(s.Palette.Surface), s.BorderWidth(0, 0, 1, 0), s.BorderColor(warningTextColor),
		).Children(func() {
			ui.Text(func() string { return bg.Get().Message }).Style(
				s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(warningTextColor), s.Grow(1), s.MinWidth(0))
			ui.Show(func() bool { return bg.Get().Mode == app.BackgroundAgentStopped }, func() {
				ui.Button("Khởi động").Disabled(busy).OnClick(func() {
					busy.Set(true)
					go func() {
						err := start(context.Background())
						c.Post(func() {
							if !alive {
								return
							}
							busy.Set(false)
							if err != nil {
								c.AddToast(ui.Toast{Title: "Không khởi động được dịch vụ nền", Description: config.RedactSecrets(err.Error()), Type: "error"})
							}
						})
					}()
				})
			})
		})
	})
}
