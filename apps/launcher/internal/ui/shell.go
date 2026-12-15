package launcherui

import (
	"github.com/Mirai3103/open-pos/apps/launcher/internal/app"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func AppView(coord *app.Coordinator, dialogs DialogHooks) {
	c := ui.Current()
	modeSig := ui.NewSignal(coord.Mode())
	cfgSig := ui.NewSignal(coord.Config())
	layoutSig := ui.NewSignal(coord.Layout())
	snapSig := ui.NewSignal(coord.Snapshot())
	activeNav := ui.NewSignal("overview")
	alive := true

	unsub := coord.Subscribe(func() {
		c.Post(func() {
			if !alive {
				return
			}
			modeSig.Set(coord.Mode())
			cfgSig.Set(coord.Config())
			layoutSig.Set(coord.Layout())
			snapSig.Set(coord.Snapshot())
		})
	})
	ui.OnCleanup(func() {
		alive = false
		unsub()
	})

	themeMemo := ui.NewMemo(func() *ui.Theme {
		sysDark := false
		if t := c.Theme(); t != nil {
			sysDark = t.Dark
		}
		return ResolveTheme(cfgSig.Get().UI.Theme, sysDark)
	})

	ui.Themed(themeMemo).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Show(func() bool { return modeSig.Get() == app.ModeWizard }, func() {
			WizardView(coord, dialogs)
		}, func() {
			ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				// Fixed 210px left sidebar
				ui.Column().Style(
					s.Width(210),
					s.Height(s.Fill),
					s.Background(s.Palette.Surface),
					s.BorderWidth(0, 1, 0, 0),
					s.BorderColor(s.Palette.Border),
					s.Padding(12),
					s.Gap(8),
				).Children(func() {
					ui.Column().Style(s.Padding(6, 8), s.Gap(2)).Children(func() {
						ui.Text("Open POS").Style(s.FontSize(17), s.FontWeight(s.Bold))
						ui.Text("Launcher").Style(mutedTextStyle)
					})
					ui.Sidebar(activeNav, func() {
						ui.SidebarSection("Điều khiển", nil, func() {
							ui.SidebarItem("overview", IconHome, "Tổng quan")
							ui.SidebarItem("logs", IconTerminal, "Nhật ký")
							ui.SidebarItem("lan", IconWifi, "Mạng LAN & QR")
							ui.SidebarItem("settings", IconSettings, "Cài đặt")
						})
					}).Label("Điều hướng chính").Style(s.Grow(1), s.Width(s.Fill))

					// Compact status footer
					ui.Column().Style(s.Padding(8), s.Radius(8), s.Background(s.Palette.SurfaceHover), s.Gap(4)).Children(func() {
						StatusBadge(
							func() supervisor.ServiceState { return snapSig.Get().Server.State },
							func() bool { return snapSig.Get().Server.Healthy },
						)
						ui.Text(func() string {
							if v := snapSig.Get().Server.Version; v != "" {
								return "Server " + v
							}
							return "Chưa khởi động"
						}).Style(mutedTextStyle)
					})
				})

				// Main content pane
				ui.Box().Style(s.Grow(1), s.Height(s.Fill)).Children(func() {
					ui.Show(func() bool { return activeNav.Get() == "overview" }, func() {
						OverviewView(coord, snapSig, func() { activeNav.Set("logs") })
					})
					ui.Show(func() bool { return activeNav.Get() == "logs" }, func() {
						LogsView(coord)
					})
					ui.Show(func() bool { return activeNav.Get() == "lan" }, func() {
						LANView(coord, cfgSig, dialogs)
					})
					ui.Show(func() bool { return activeNav.Get() == "settings" }, func() {
						ui.DynamicOn(func() string { return layoutSig.Get().Root }, func(string) {
							SettingsView(coord, cfgSig, layoutSig, dialogs)
						})
					})
				})
			})
		})
	})
}
