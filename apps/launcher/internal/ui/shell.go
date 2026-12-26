package launcherui

import (
	"strings"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/app"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/brand"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/updater"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func formatLauncherVersion(v string) string {
	trimmed := strings.TrimSpace(v)
	if updater.IsReleaseVersion(trimmed) {
		return "Launcher " + updater.NormalizeVersion(trimmed)
	}
	return "Launcher dev"
}

func hasUpdateBadge(st app.UpdateStatus) bool {
	return st.ServerUpdateAvailable || st.StagedReady || st.LauncherUpdateAvailable
}

type shellNavItem struct {
	id    string
	icon  *ui.SVG
	label string
}

var shellNavItems = []shellNavItem{
	{id: "overview", icon: IconHome, label: "Tổng quan"},
	{id: "logs", icon: IconTerminal, label: "Nhật ký"},
	{id: "lan", icon: IconWifi, label: "Mạng LAN & QR"},
	{id: "backup", icon: IconArchive, label: "Sao lưu"},
	{id: "settings", icon: IconSettings, label: "Cài đặt"},
}

var (
	sidebarClock        = time.Now
	sidebarTickInterval = 30 * time.Second
)

func AppView(coord *app.Coordinator, dialogs DialogHooks) {
	c := ui.Current()
	modeSig := ui.NewSignal(coord.Mode())
	cfgSig := ui.NewSignal(coord.Config())
	layoutSig := ui.NewSignal(coord.Layout())
	snapSig := ui.NewSignal(coord.Snapshot())
	statusSig := ui.NewSignal(coord.BackupStatus())
	updateSig := ui.NewSignal(coord.UpdateStatus())
	tunnelSig := ui.NewSignal(coord.TunnelStatus())
	uninstallingSig := ui.NewSignal(coord.Uninstalling())
	serviceModeSig := ui.NewSignal(coord.ServiceModeStatus())
	backgroundSig := ui.NewSignal(coord.BackgroundStatus())
	activeNav := ui.NewSignal("overview")
	ui.Watch(func() bool { return statusSig.Get().Restoring }, func(restoring, _ bool) {
		if restoring {
			activeNav.Set("backup")
		}
	})
	alive := true
	done := make(chan struct{})
	nowSig := ui.NewSignal(sidebarClock())
	tickInterval := sidebarTickInterval
	clock := sidebarClock
	go func() {
		t := time.NewTicker(tickInterval)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				now := clock()
				c.Post(func() {
					if alive {
						nowSig.Set(now)
					}
				})
			}
		}
	}()

	unsub := coord.Subscribe(func() {
		c.Post(func() {
			if !alive {
				return
			}
			modeSig.Set(coord.Mode())
			cfgSig.Set(coord.Config())
			layoutSig.Set(coord.Layout())
			snapSig.Set(coord.Snapshot())
			statusSig.Set(coord.BackupStatus())
			updateSig.Set(coord.UpdateStatus())
			tunnelSig.Set(coord.TunnelStatus())
			uninstallingSig.Set(coord.Uninstalling())
			serviceModeSig.Set(coord.ServiceModeStatus())
			backgroundSig.Set(coord.BackgroundStatus())
		})
	})
	ui.OnCleanup(func() {
		alive = false
		close(done)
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
			ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background)).Children(func() {
				// Fixed 224px left sidebar matching dashboard wireframe
				ui.Column().Style(
					s.Width(224),
					s.Height(s.Fill),
					s.Background(s.Palette.Surface),
					s.BorderWidth(0, 1, 0, 0),
					s.BorderColor(s.Palette.Border),
					s.Padding(18),
					s.Gap(14),
				).Children(func() {
					// Brand header
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
						ui.Box().Style(
							s.Width(40),
							s.Height(40),
							s.Radius(8),
							s.Background(s.Palette.Background),
							s.BorderWidth(1.5),
							s.BorderColor(s.Palette.BorderStrong),
							s.Align(s.Center),
							s.Justify(s.Center),
							s.Shrink(0),
						).Children(func() {
							ui.Icon(IconCoffee).Style(s.Width(20), s.Height(20), s.TextColor(s.Palette.Accent))
						})
						ui.Column().Style(s.Grow(1), s.Gap(1)).Children(func() {
							ui.Text(strings.ToUpper(brand.Current().AppName)).Style(s.FontSize(15), s.FontWeight(s.Bold))
							ui.Text(formatLauncherVersion(coord.LauncherVersion())).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
						})
					})

					dashedDivider()

					ui.Text("ĐIỀU KHIỂN").Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted))

					// Nav items
					ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
						for _, item := range shellNavItems {
							it := item
							ui.Row().Style(s.Dynamic(func() s.Attr {
								active := activeNav.Get() == it.id
								base := s.Of(
									s.Width(s.Fill),
									s.Padding(9, 12),
									s.Radius(8),
									s.Gap(10),
									s.Align(s.Center),
									s.Cursor(s.CursorPointer),
								)
								if active {
									return s.Of(
										base,
										s.Background(s.Palette.Background),
										s.BorderWidth(1.5),
										s.BorderColor(s.Palette.Accent),
										s.Shadow(wizardHardShadow),
									)
								}
								return s.Of(
									base,
									s.BorderWidth(1),
									s.BorderColor(s.Transparent),
									s.Shadow(s.BoxShadow{}),
									s.Hover(s.Background(s.Palette.SurfaceHover)),
								)
							})).Label(it.label).Disabled(func() bool {
								return statusSig.Get().Restoring || updateSig.Get().Applying || uninstallingSig.Get()
							}).OnClick(func() {
								if statusSig.Peek().Restoring || updateSig.Peek().Applying || uninstallingSig.Peek() {
									return
								}
								activeNav.Set(it.id)
							}).Children(func() {
								ui.Icon(it.icon).Style(s.Width(16), s.Height(16), s.Dynamic(func() s.Attr {
									if activeNav.Get() == it.id {
										return s.TextColor(s.Palette.Accent)
									}
									return s.TextColor(s.Palette.TextMuted)
								}))
								ui.Text(it.label).Style(s.FontSize(13), s.Grow(1), s.Dynamic(func() s.Attr {
									if activeNav.Get() == it.id {
										return s.Of(s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
									}
									return s.Of(s.FontWeight(s.Medium), s.TextColor(s.Palette.TextMuted))
								}))
								if it.id == "settings" {
									ui.Show(func() bool { return hasUpdateBadge(updateSig.Get()) }, func() {
										ui.Box().Label("Có bản cập nhật mới").Style(
											s.Width(8),
											s.Height(8),
											s.Radius(4),
											s.Background(s.Palette.Accent),
											s.Shrink(0),
										)
									})
								}
							})
						}
					})

					ui.Box().Style(s.Grow(1))

					dashedDivider()

					// Compact telemetry footer
					ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
							ui.Text("HỆ THỐNG").Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted))
							ui.Text(func() string {
								cur := snapSig.Get()
								switch overviewState(cur) {
								case supervisor.StateRunning:
									if cur.Server.Healthy {
										return "[● CHẠY]"
									}
									return "[… KIỂM TRA]"
								case supervisor.StateStarting:
									return "[… BẬT]"
								case supervisor.StateStopping:
									return "[… DỪNG]"
								case supervisor.StateError:
									return "[! LỖI]"
								default:
									return "[○ DỪNG]"
								}
							}).Style(monoTextStyle, s.FontSize(11), s.FontWeight(s.Bold), s.Dynamic(func() s.Attr {
								cur := snapSig.Get()
								switch overviewState(cur) {
								case supervisor.StateRunning:
									if cur.Server.Healthy {
										return s.TextColor(s.Palette.Success)
									}
									return s.TextColor(warningTextColor)
								case supervisor.StateStarting, supervisor.StateStopping:
									return s.TextColor(warningTextColor)
								case supervisor.StateError:
									return s.TextColor(s.Palette.Danger)
								default:
									return s.TextColor(s.Palette.TextMuted)
								}
							}))
						})

						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(6)).Children(func() {
							ui.Text("LAN IP").Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted))
							ui.Text(func() string {
								cfg := cfgSig.Get()
								if !cfg.Server.LANEnabled {
									return "Tắt"
								}
								if ip := strings.TrimSpace(cfg.Server.LANIP); ip != "" {
									return ip
								}
								return "—"
							}).Style(monoTextStyle, s.FontSize(11), s.FontWeight(s.Semibold))
						})

						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(6)).Children(func() {
							ui.Text("SAO LƯU").Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted))
							ui.Text(func() string {
								st := statusSig.Get()
								switch {
								case st.Restoring:
									return "Đang khôi phục"
								case st.Job != "":
									return "Đang chạy"
								case st.ConsecutiveFailures > 0 && st.LastError != "":
									return "Lỗi"
								case !st.HasLastSuccess:
									return "—"
								}
								return shortAgo(nowSig.Get(), st.LastSuccess.CreatedAt)
							}).Style(monoTextStyle, s.FontSize(11), s.FontWeight(s.Semibold), s.Dynamic(func() s.Attr {
								_, tone := backupBadge(statusSig.Get(), nowSig.Get())
								if tone == toneSuccess || tone == toneInfo {
									return s.TextColor(s.Palette.Text)
								}
								return s.TextColor(toneColor(tone))
							}))
						})

						ui.Text(func() string {
							root := strings.TrimSpace(layoutSig.Get().Root)
							if root == "" {
								return "DATA: —"
							}
							return "DATA: " + root
						}).Style(monoTextStyle, s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Width(s.Fill), s.MaxLines(1))
					})
				})

				// Main content pane
				ui.Column().Style(s.Grow(1), s.Height(s.Fill), s.MinWidth(0)).Children(func() {
					backgroundBanner(backgroundSig, coord.StartAgent)
					ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
						ui.Show(func() bool { return activeNav.Get() == "overview" }, func() {
							OverviewView(coord, snapSig, cfgSig, layoutSig, statusSig, updateSig, uninstallingSig, serviceModeSig, dialogs, func() { activeNav.Set("logs") }, func() { activeNav.Set("settings") })
						})
						ui.Show(func() bool { return activeNav.Get() == "logs" }, func() {
							LogsView(coord)
						})
						ui.Show(func() bool { return activeNav.Get() == "lan" }, func() {
							LANView(coord, cfgSig, tunnelSig, dialogs)
						})
						ui.Show(func() bool { return activeNav.Get() == "backup" }, func() {
							ui.DynamicOn(func() string { return layoutSig.Get().Root }, func(string) {
								BackupView(coord, statusSig, snapSig, cfgSig, dialogs, func() { activeNav.Set("logs") })
							})
						})
						ui.Show(func() bool { return activeNav.Get() == "settings" }, func() {
							ui.DynamicOn(func() string { return layoutSig.Get().Root }, func(string) {
								SettingsView(coord, cfgSig, layoutSig, statusSig, updateSig, uninstallingSig, serviceModeSig, dialogs, func() { activeNav.Set("backup") })
							})
						})
					})
				})
			})
		})
	})
}
