package launcherui

import (
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	cardStyle = s.Of(
		s.Background(s.Palette.Surface),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.Radius(10),
		s.Padding(16),
		s.Gap(12),
		s.Width(s.Fill),
	)
	pageTitleStyle   = s.Of(s.FontSize(20), s.FontWeight(s.Bold))
	sectionHeadStyle = s.Of(s.FontSize(15), s.FontWeight(s.Semibold))
	mutedTextStyle   = s.Of(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
	monoTextStyle    = s.Of(s.Font("Consolas"), s.FontSize(13))
	labelStyle       = s.Of(s.FontSize(13), s.FontWeight(s.Medium))
)

func Card(children func()) {
	ui.Column().Style(cardStyle).Children(children)
}

func StatusBadge(state func() supervisor.ServiceState, healthy func() bool) {
	ui.Row().Style(
		s.Align(s.Center),
		s.Shrink(0),
		s.Gap(6),
		s.Padding(4, 10),
		s.Radius(999),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.Background(s.Palette.SurfaceHover),
	).Children(func() {
		ui.Box().Style(s.Dynamic(func() s.Attr {
			c := s.Palette.TextMuted
			switch state() {
			case supervisor.StateRunning:
				if healthy() {
					c = s.Palette.Success
				} else {
					c = s.Palette.Warning
				}
			case supervisor.StateStarting, supervisor.StateStopping:
				c = s.Palette.Warning
			case supervisor.StateError:
				c = s.Palette.Danger
			}
			return s.Of(s.Width(8), s.Height(8), s.Radius(4), s.Background(c))
		}))
		ui.Text(func() string {
			switch state() {
			case supervisor.StateRunning:
				if healthy() {
					return "Đang chạy"
				}
				return "Đang kiểm tra"
			case supervisor.StateStarting:
				return "Đang khởi động..."
			case supervisor.StateStopping:
				return "Đang dừng..."
			case supervisor.StateError:
				return "Lỗi"
			default:
				return "Đã dừng"
			}
		}).Style(s.FontSize(12), s.FontWeight(s.Medium), s.NoWrap(true))
	})
}

func serviceStateBusy(st supervisor.ServiceState) bool {
	return st == supervisor.StateRunning || st == supervisor.StateStarting || st == supervisor.StateStopping
}

func snapshotBusy(snap supervisor.SystemSnapshot) bool {
	return serviceStateBusy(snap.Server.State) || serviceStateBusy(snap.Postgres.State)
}

func FieldError(msg func() string) {
	ui.Show(func() bool { return msg() != "" }, func() {
		ui.Text(msg).Style(s.FontSize(12), s.TextColor(s.Palette.Danger))
	})
}

func SettingSwitchRow(title, desc string, sig *ui.Signal[bool], disabled bool, badgeText string) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12), s.Padding(6, 0)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(title).Style(s.FontSize(14), s.FontWeight(s.Medium))
				if badgeText != "" {
					ui.Badge(badgeText)
				}
			})
			ui.Text(desc).Style(mutedTextStyle)
		})
		sw := ui.Switch(sig, "").Label(title)
		if disabled {
			sw.Disabled(true)
		}
	})
}

func SettingSwitchRowDisabled(title, desc string, sig *ui.Signal[bool], disabled *ui.Signal[bool], badgeText string) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12), s.Padding(6, 0)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(title).Style(s.FontSize(14), s.FontWeight(s.Medium))
				if badgeText != "" {
					ui.Badge(badgeText)
				}
			})
			ui.Text(desc).Style(mutedTextStyle)
		})
		sw := ui.Switch(sig, "").Label(title)
		if disabled != nil {
			sw.Disabled(disabled)
		}
	})
}
