package launcherui

import (
	"context"
	"fmt"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/app"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func overviewState(cur supervisor.SystemSnapshot) supervisor.ServiceState {
	switch {
	case cur.Postgres.State == supervisor.StateError || cur.Server.State == supervisor.StateError:
		return supervisor.StateError
	case cur.Postgres.State == supervisor.StateStarting || cur.Server.State == supervisor.StateStarting:
		return supervisor.StateStarting
	case cur.Postgres.State == supervisor.StateStopping || cur.Server.State == supervisor.StateStopping:
		return supervisor.StateStopping
	case cur.Postgres.State == supervisor.StateStopped || cur.Server.State == supervisor.StateStopped:
		return supervisor.StateStopped
	default:
		return supervisor.StateRunning
	}
}

func OverviewView(coord *app.Coordinator, snap *ui.Signal[supervisor.SystemSnapshot], goLogs func()) {
	c := ui.Current()
	busy := ui.NewSignal(false)
	alive := true
	ui.OnCleanup(func() { alive = false })

	runAction := func(fn func(context.Context) error, okMsg string) {
		if busy.Peek() {
			return
		}
		busy.Set(true)
		go func() {
			err := fn(context.Background())
			c.Post(func() {
				if !alive {
					return
				}
				busy.Set(false)
				if err != nil {
					c.AddToast(ui.Toast{Title: "Thao tác thất bại", Description: err.Error(), Type: "error"})
				} else if okMsg != "" {
					c.Toast(okMsg)
				}
			})
		}()
	}

	allRunning := ui.NewMemo(func() bool {
		cur := snap.Get()
		return cur.Postgres.State == supervisor.StateRunning &&
			cur.Server.State == supervisor.StateRunning &&
			cur.Server.Healthy
	})

	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(24), s.Gap(16)).Children(func() {
			// Header + single Primary CTA
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
				ui.Column().Style(s.Gap(2), s.Grow(1), s.Shrink(1), s.MinWidth(0)).Children(func() {
					ui.Text("Tổng quan dịch vụ").Style(pageTitleStyle)
					ui.Text("Quản lý PostgreSQL 18 và máy chủ Open POS tại quán.").Style(mutedTextStyle)
				})
				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Shrink(0), s.Wrap(true)).Children(func() {
					StatusBadge(
						func() supervisor.ServiceState { return overviewState(snap.Get()) },
						func() bool { return allRunning.Get() },
					)
					ui.Show(allRunning.Get, func() {
						ui.PrimaryButton("Mở Open POS").OnClick(func() {
							if coord.Hooks().OpenExternal != nil {
								_ = coord.Hooks().OpenExternal(coord.LocalPOSURL())
							}
						})
					}, func() {
						ui.PrimaryButton("Khởi động tất cả").Disabled(busy).OnClick(func() {
							runAction(func(ctx context.Context) error {
								return coord.Services().StartAll(ctx)
							}, "Đã khởi động toàn bộ dịch vụ")
						})
					})
					ui.Button("Khởi động lại").Disabled(busy).OnClick(func() {
						runAction(func(ctx context.Context) error {
							svc := coord.Services()
							if err := svc.StopAll(ctx); err != nil {
								return err
							}
							return svc.StartAll(ctx)
						}, "Đã khởi động lại toàn bộ dịch vụ")
					})
					ui.Button("Dừng tất cả").Disabled(busy).OnClick(func() {
						runAction(func(ctx context.Context) error {
							return coord.Services().StopAll(ctx)
						}, "Đã dừng dịch vụ")
					})
				})
			})

			serviceCard(coord, supervisor.ServicePostgres, "PostgreSQL 18", IconDatabase, func() supervisor.ServiceStatus {
				return snap.Get().Postgres
			}, busy, runAction, goLogs)
			serviceCard(coord, supervisor.ServiceServer, "Open POS Server", IconServer, func() supervisor.ServiceStatus {
				return snap.Get().Server
			}, busy, runAction, goLogs)

			// Quick Actions
			Card(func() {
				ui.Text("Truy cập nhanh").Style(sectionHeadStyle)
				ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
					ui.Button("Mở POS (Trình duyệt)").OnClick(func() {
						if coord.Hooks().OpenExternal != nil {
							_ = coord.Hooks().OpenExternal(coord.LocalPOSURL())
						}
					})
					ui.Button("Mở Guest QR").OnClick(func() {
						if coord.Hooks().OpenExternal != nil {
							_ = coord.Hooks().OpenExternal(coord.LocalGuestURL())
						}
					})
					ui.Button("Mở thư mục Data").OnClick(func() {
						if coord.Hooks().OpenPath != nil {
							_ = coord.Hooks().OpenPath(coord.Layout().Root)
						}
					})
					ui.Button("Mở thư mục Logs").OnClick(func() {
						if coord.Hooks().OpenPath != nil {
							_ = coord.Hooks().OpenPath(coord.Layout().LogsDir)
						}
					})
				})
			})
		})
	})
}

func serviceCard(
	coord *app.Coordinator,
	id supervisor.ServiceID,
	title string,
	icon *ui.SVG,
	get func() supervisor.ServiceStatus,
	busy *ui.Signal[bool],
	runAction func(func(context.Context) error, string),
	goLogs func(),
) {
	Card(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Icon(icon)
				ui.Text(title).Style(sectionHeadStyle)
				StatusBadge(func() supervisor.ServiceState { return get().State }, func() bool { return get().Healthy })
			})
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.Button("Bật").Disabled(func() bool {
					return busy.Get() || get().State == supervisor.StateRunning
				}).OnClick(func() {
					runAction(func(ctx context.Context) error {
						return coord.Services().Start(ctx, id)
					}, title+" đã chạy")
				})
				ui.Button("Khởi động lại").Disabled(busy).OnClick(func() {
					runAction(func(ctx context.Context) error {
						return coord.Services().Restart(ctx, id)
					}, "Đã khởi động lại "+title)
				})
				ui.Button("Dừng").Disabled(func() bool {
					return busy.Get() || get().State == supervisor.StateStopped
				}).OnClick(func() {
					runAction(func(ctx context.Context) error {
						return coord.Services().Stop(ctx, id)
					}, "Đã dừng "+title)
				})
			})
		})

		ui.Row().Style(s.Gap(24)).Children(func() {
			metricItem("Cổng", func() string { return fmt.Sprintf("%d", get().Port) })
			metricItem("PID", func() string {
				if p := get().PID; p > 0 {
					return fmt.Sprintf("%d", p)
				}
				return "—"
			})
			metricItem("Phiên bản", func() string {
				if v := get().Version; v != "" {
					return v
				}
				return "—"
			})
			metricItem("Thời gian chạy", func() string {
				st := get()
				if st.State != supervisor.StateRunning || st.StartedAt.IsZero() {
					return "—"
				}
				d := time.Since(st.StartedAt).Round(time.Second)
				if d < 0 {
					d = 0
				}
				return d.String()
			})
			metricItem("Kiểm tra gần nhất", func() string {
				if t := get().LastCheckedAt; !t.IsZero() {
					return t.Format(time.TimeOnly)
				}
				return "—"
			})
		})

		ui.Show(func() bool { return get().LastError != "" }, func() {
			ui.Row().Style(s.Align(s.Center), s.Justify(s.SpaceBetween), s.Width(s.Fill), s.Padding(8, 10), s.Radius(6), s.Background(s.Palette.SurfaceHover)).Children(func() {
				ui.Text(func() string { return get().LastError }).Style(s.FontSize(12), s.TextColor(s.Palette.Danger), s.Grow(1))
				ui.Button("Xem nhật ký").OnClick(goLogs)
			})
		})
	})
}

func metricItem(label string, value func() string) {
	ui.Column().Style(s.Gap(2)).Children(func() {
		ui.Text(label).Style(mutedTextStyle)
		ui.Text(value).Style(monoTextStyle)
	})
}
