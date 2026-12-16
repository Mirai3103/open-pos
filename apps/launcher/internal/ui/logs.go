package launcherui

import (
	"slices"
	"strings"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/app"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/brand"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func LogsView(coord *app.Coordinator) {
	c := ui.Current()
	sourceTab := ui.NewSignal(0) // 0 = Server, 1 = PostgreSQL
	levelTab := ui.NewSignal(0)  // 0 = All, 1 = Warn/Error
	query := ui.NewSignal("")
	tick := ui.NewSignal(0)
	autoScroll := ui.NewSignal(true)
	alive := true
	ui.OnCleanup(func() { alive = false })

	if svc := coord.Services(); svc != nil {
		u1 := svc.Logs(supervisor.ServiceServer).Subscribe(func() {
			c.Post(func() {
				if alive {
					tick.Update(func(n int) int { return n + 1 })
				}
			})
		})
		u2 := svc.Logs(supervisor.ServicePostgres).Subscribe(func() {
			c.Post(func() {
				if alive {
					tick.Update(func(n int) int { return n + 1 })
				}
			})
		})
		ui.OnCleanup(func() { u1(); u2() })
	}

	filtered := ui.NewMemoFunc(func() []supervisor.LogEntry {
		_ = tick.Get()
		svc := coord.Services()
		if svc == nil {
			return nil
		}
		id := supervisor.ServiceServer
		if sourceTab.Get() == 1 {
			id = supervisor.ServicePostgres
		}
		entries := svc.Logs(id).Entries()
		onlyErr := levelTab.Get() == 1
		q := strings.ToLower(strings.TrimSpace(query.Get()))

		out := make([]supervisor.LogEntry, 0, len(entries))
		for _, e := range entries {
			if onlyErr && e.Level == supervisor.LevelInfo {
				continue
			}
			if q != "" && !strings.Contains(strings.ToLower(e.Message), q) {
				continue
			}
			out = append(out, e)
		}
		return out
	}, slices.Equal)

	logList := func(follow bool) {
		list := ui.List(filtered, func(e supervisor.LogEntry) uint64 { return e.ID }, func(e supervisor.LogEntry, _ ui.ListRow) {
			lvlColor := s.Palette.TextMuted
			switch e.Level {
			case supervisor.LevelWarn:
				lvlColor = warningTextColor
			case supervisor.LevelError:
				lvlColor = s.Palette.Danger
			}
			ui.Row().Style(s.Gap(8), s.Padding(3, 6), s.Width(s.Fill)).Children(func() {
				ui.Text(e.Timestamp).Style(monoTextStyle, s.TextColor(s.Palette.TextMuted))
				ui.Text("["+string(e.Level)+"]").Style(monoTextStyle, s.TextColor(lvlColor), s.FontWeight(s.Semibold))
				ui.Text(e.Message).Style(monoTextStyle, s.Grow(1))
			})
		})
		if follow {
			list.FollowEnd()
		}
		list.RowHeight(24).Label("Danh sách nhật ký").Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Text("Chưa có dòng nhật ký nào.").Style(mutedTextStyle, s.Padding(16))
		})
	}

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(24), s.Gap(12)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text("Nhật ký hệ thống").Style(pageTitleStyle)
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.Button("Sao chép").OnClick(func() {
					var sb strings.Builder
					for _, e := range filtered.Peek() {
						sb.WriteString(e.Raw)
						sb.WriteByte('\n')
					}
					if coord.Hooks().CopyText != nil {
						coord.Hooks().CopyText(sb.String())
						c.Toast("Đã sao chép nhật ký")
					}
				})
				ui.Button("Mở file log").OnClick(func() {
					if coord.Hooks().OpenPath != nil {
						path := coord.Layout().ServerLog
						if sourceTab.Peek() == 1 {
							path = coord.Layout().PostgresLog
						}
						_ = coord.Hooks().OpenPath(path)
					}
				})
			})
		})

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Segmented(sourceTab, brand.Current().AppName+" Server", "PostgreSQL 18").Label("Nguồn nhật ký")
			ui.Segmented(levelTab, "Tất cả", "Cảnh báo & Lỗi").Label("Mức độ")
			ui.TextInput(query).Search().Placeholder("Tìm nhanh...").Label("Tìm nhật ký").Style(s.Grow(1))
			ui.Checkbox(autoScroll, "Tự cuộn")
		})

		ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(10), s.Padding(8)).Children(func() {
			ui.Show(autoScroll, func() {
				logList(true)
			}, func() {
				logList(false)
			})
		})
	})
}
