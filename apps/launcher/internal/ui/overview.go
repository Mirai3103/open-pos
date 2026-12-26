package launcherui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/app"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/backup"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/brand"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/provision"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/updater"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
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

func overviewRunningCount(cur supervisor.SystemSnapshot) int {
	n := 0
	if cur.Postgres.State == supervisor.StateRunning {
		n++
	}
	if cur.Server.State == supervisor.StateRunning {
		n++
	}
	return n
}

func overviewSummaryBadgeText(cur supervisor.SystemSnapshot) string {
	n := overviewRunningCount(cur)
	switch overviewState(cur) {
	case supervisor.StateRunning:
		if cur.Server.Healthy {
			return fmt.Sprintf("● ĐANG CHẠY (%d/2)", n)
		}
		return fmt.Sprintf("◐ ĐANG KIỂM TRA (%d/2)", n)
	case supervisor.StateStarting:
		return fmt.Sprintf("◐ ĐANG KHỞI ĐỘNG (%d/2)", n)
	case supervisor.StateStopping:
		return fmt.Sprintf("◐ ĐANG DỪNG (%d/2)", n)
	case supervisor.StateError:
		return fmt.Sprintf("! GẶP LỖI (%d/2)", n)
	default:
		return fmt.Sprintf("○ ĐÃ DỪNG (%d/2)", n)
	}
}

var errServiceNotReady = errors.New("dịch vụ chưa sẵn sàng")

func OverviewView(
	coord *app.Coordinator,
	snap *ui.Signal[supervisor.SystemSnapshot],
	cfgSig *ui.Signal[config.Config],
	layoutSig *ui.Signal[workspace.Layout],
	statusSig *ui.Signal[app.BackupStatus],
	updateSig *ui.Signal[app.UpdateStatus],
	uninstallingSig *ui.Signal[bool],
	serviceModeSig *ui.Signal[app.ServiceModeStatus],
	dialogs DialogHooks,
	goLogs func(),
	goSettings func(),
) {
	c := ui.Current()
	if uninstallingSig == nil {
		uninstallingSig = ui.NewSignal(coord.Uninstalling())
	}
	if serviceModeSig == nil {
		serviceModeSig = ui.NewSignal(coord.ServiceModeStatus())
	}
	busy := ui.NewSignal(false)
	updateBusy := ui.NewSignal(false)
	svcReady := ui.NewSignal(coord.Services() != nil)
	logTick := ui.NewSignal(0)
	alive := true
	ui.OnCleanup(func() { alive = false })

	unsubCoord := coord.Subscribe(func() {
		ready := coord.Services() != nil
		c.Post(func() {
			if alive {
				svcReady.Set(ready)
			}
		})
	})
	ui.OnCleanup(unsubCoord)

	if svc := coord.Services(); svc != nil {
		u1 := svc.Logs(supervisor.ServiceServer).Subscribe(func() {
			c.Post(func() {
				if alive {
					logTick.Update(func(n int) int { return n + 1 })
				}
			})
		})
		u2 := svc.Logs(supervisor.ServicePostgres).Subscribe(func() {
			c.Post(func() {
				if alive {
					logTick.Update(func(n int) int { return n + 1 })
				}
			})
		})
		ui.OnCleanup(func() { u1(); u2() })
	}

	recentLogs := ui.NewMemoFunc(func() []supervisor.LogEntry {
		_ = logTick.Get()
		svc := coord.Services()
		if svc == nil {
			return nil
		}
		var all []supervisor.LogEntry
		all = append(all, svc.Logs(supervisor.ServiceServer).Entries()...)
		all = append(all, svc.Logs(supervisor.ServicePostgres).Entries()...)
		slices.SortFunc(all, func(a, b supervisor.LogEntry) int {
			switch {
			case a.ID < b.ID:
				return -1
			case a.ID > b.ID:
				return 1
			default:
				return 0
			}
		})
		if len(all) > 5 {
			all = all[len(all)-5:]
		}
		return all
	}, slices.Equal)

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

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background)).Children(func() {
		// Top dashboard header band
		ui.Row().Style(
			s.Width(s.Fill),
			s.Shrink(0),
			s.Padding(18, 24),
			s.Background(s.Palette.Surface),
			s.BorderWidth(0, 0, 1, 0),
			s.BorderColor(s.Palette.Border),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
			s.Gap(16),
		).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Wrap(true)).Children(func() {
					ui.Text("TỔNG QUAN DỊCH VỤ").Style(pageTitleStyle)
					ui.Box().Style(
						s.Padding(3, 8),
						s.Radius(6),
						s.BorderWidth(1),
						s.BorderColor(s.Palette.BorderStrong),
						s.Background(s.Palette.Background),
					).Children(func() {
						ui.Text(func() string {
							return overviewSummaryBadgeText(snap.Get())
						}).Style(monoTextStyle, s.FontSize(11), s.FontWeight(s.Bold), s.NoWrap(true), s.Dynamic(func() s.Attr {
							cur := snap.Get()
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
					ui.Show(func() bool { return serviceModeSig.Get().Active }, func() {
						ui.Box().Style(
							s.Padding(3, 8),
							s.Radius(6),
							s.BorderWidth(1),
							s.BorderColor(s.Palette.Accent),
							s.Background(s.Palette.Background),
						).Children(func() {
							ui.Text("Windows Service").Style(monoTextStyle, s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Accent), s.NoWrap(true))
						})
					})
				})
				ui.Text(fmt.Sprintf("Quản lý PostgreSQL 18 và máy chủ %s tại quán.", brand.Current().AppName)).Style(mutedTextStyle)
			})

			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Shrink(0), s.Wrap(true), s.MaxWidth(320), s.Justify(s.Start)).Children(func() {
				ui.Show(allRunning.Get, func() {
					openLabel := "Mở " + brand.Current().AppName
					ui.PrimaryButton("").Label(openLabel).Style(wizardBtnShadow).Disabled(func() bool {
						return statusSig.Get().Restoring || updateSig.Get().Applying || uninstallingSig.Get()
					}).OnClick(func() {
						if coord.Hooks().OpenExternal != nil {
							_ = coord.Hooks().OpenExternal(coord.LocalPOSURL())
						}
					}).Children(func() {
						ui.Icon(IconExternal).Style(s.Width(14), s.Height(14))
						ui.Text(openLabel)
					})
				}, func() {
					ui.PrimaryButton("").Label("Khởi động tất cả").Style(wizardBtnShadow).Disabled(func() bool {
						return busy.Get() || !svcReady.Get() || statusSig.Get().Restoring || updateSig.Get().Applying || uninstallingSig.Get()
					}).OnClick(func() {
						runAction(func(ctx context.Context) error {
							svc := coord.Services()
							if svc == nil {
								return errServiceNotReady
							}
							return svc.StartAll(ctx)
						}, "Đã khởi động toàn bộ dịch vụ")
					}).Children(func() {
						ui.Icon(IconPlay).Style(s.Width(13), s.Height(13))
						ui.Text("Khởi động tất cả")
					})
				})
				ui.Button("").Label("Khởi động lại").Style(wizardBtnShadow).Disabled(func() bool {
					return busy.Get() || !svcReady.Get() || statusSig.Get().Restoring || updateSig.Get().Applying || uninstallingSig.Get()
				}).OnClick(func() {
					runAction(func(ctx context.Context) error {
						svc := coord.Services()
						if svc == nil {
							return errServiceNotReady
						}
						if err := svc.StopAll(ctx); err != nil {
							return err
						}
						return svc.StartAll(ctx)
					}, "Đã khởi động lại toàn bộ dịch vụ")
				}).Children(func() {
					ui.Icon(IconRefresh).Style(s.Width(13), s.Height(13))
					ui.Text("Khởi động lại")
				})
				ui.Button("").Label("Dừng tất cả").Style(wizardBtnShadow).Disabled(func() bool {
					cur := snap.Get()
					return busy.Get() || !svcReady.Get() || statusSig.Get().Restoring || updateSig.Get().Applying || uninstallingSig.Get() || (cur.Postgres.State == supervisor.StateStopped && cur.Server.State == supervisor.StateStopped)
				}).OnClick(func() {
					runAction(func(ctx context.Context) error {
						warn, err := coord.StopAllServices(ctx)
						if warn != nil {
							c.Post(func() {
								if alive {
									c.AddToast(ui.Toast{Title: "Sao lưu trước khi dừng thất bại", Description: warn.Error(), Type: "error"})
								}
							})
						}
						return err
					}, "Đã dừng dịch vụ")
				}).Children(func() {
					ui.Icon(IconSquare).Style(s.Width(12), s.Height(12))
					ui.Text("Dừng tất cả")
				})
			})
		})

		ui.Show(func() bool { return statusSig.Get().Job == backup.KindPreStop }, func() {
			ui.Row().Style(s.Width(s.Fill), s.Padding(10, 24), s.Gap(12), s.Align(s.Center), s.Background(s.Palette.SurfaceHover)).Children(func() {
				ui.Text(func() string {
					return valueOr(statusSig.Get().Progress.Message, "Đang sao lưu trước khi dừng…")
				}).Style(labelStyle, s.Grow(1))
				ui.Button("Bỏ qua & Dừng ngay").OnClick(coord.CancelBackup)
			})
		})

		// Scrollable dashboard grid
		ui.ScrollView().Style(s.Grow(1), s.Shrink(1), s.Height(0), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(20, 24), s.Gap(16)).Children(func() {
				ui.Show(func() bool {
					st := updateSig.Get()
					return st.Applying || st.Staging || st.ServerUpdateAvailable || st.StagedReady || st.LauncherUpdateAvailable
				}, func() {
					overviewUpdateBanner(coord, cfgSig, snap, statusSig, updateSig, uninstallingSig, updateBusy, dialogs, goSettings, c, func() bool { return alive })
				})

				// 2-Column Service Grid
				ui.Box().Style(s.Columns(s.Repeat(2, s.Fr(1))), s.Gap(16), s.Width(s.Fill)).Children(func() {
					serviceCard(coord, supervisor.ServicePostgres, "PostgreSQL 18", "Cơ sở dữ liệu cục bộ", IconDatabase, func() supervisor.ServiceStatus {
						return snap.Get().Postgres
					}, busy, svcReady, statusSig, updateSig, uninstallingSig, runAction, goLogs)
					serviceCard(coord, supervisor.ServiceServer, brand.Current().AppName+" Server", "Máy chủ bán hàng & Web", IconServer, func() supervisor.ServiceStatus {
						return snap.Get().Server
					}, busy, svcReady, statusSig, updateSig, uninstallingSig, runAction, goLogs)
				})

				// Bottom Asymmetric Grid: Quick Access (3fr) + Recent Events (2fr)
				ui.Box().Style(s.Columns(s.Tracks(s.Fr(3), s.Fr(2))), s.Gap(16), s.Width(s.Fill)).Children(func() {
					quickAccessCard(coord, snap, cfgSig, layoutSig)
					recentEventsCard(recentLogs, goLogs)
				})
			})
		})
	})
}

func serviceCard(
	coord *app.Coordinator,
	id supervisor.ServiceID,
	title string,
	subtitle string,
	icon *ui.SVG,
	get func() supervisor.ServiceStatus,
	busy *ui.Signal[bool],
	svcReady *ui.Signal[bool],
	statusSig *ui.Signal[app.BackupStatus],
	updateSig *ui.Signal[app.UpdateStatus],
	uninstallingSig *ui.Signal[bool],
	runAction func(func(context.Context) error, string),
	goLogs func(),
) {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1.5),
		s.BorderColor(s.Palette.BorderStrong),
		s.Radius(8),
		s.Shadow(wizardHardShadow),
		s.Padding(16),
		s.Gap(12),
	).Children(func() {
		// Header row
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Box().Style(
					s.Width(36),
					s.Height(36),
					s.Radius(6),
					s.Background(s.Palette.Background),
					s.BorderWidth(1),
					s.BorderColor(s.Palette.BorderStrong),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Shrink(0),
				).Children(func() {
					ui.Icon(icon).Style(s.Width(18), s.Height(18), s.TextColor(s.Palette.Accent))
				})
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
					ui.Text(title).Style(s.FontSize(14), s.FontWeight(s.Bold), s.MaxLines(1))
					ui.Text(subtitle).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.MaxLines(1))
				})
			})
			StatusBadge(func() supervisor.ServiceState { return get().State }, func() bool { return get().Healthy })
		})

		dashedDivider()

		// 2x2 Metric Grid with dashed cross-lines
		ui.Box().Style(s.Columns(s.Repeat(2, s.Fr(1))), s.Width(s.Fill)).Children(func() {
			metricCell("CỔNG", func() string { return fmt.Sprintf("%d", get().Port) },
				s.Padding(2, 10, 8, 0), s.BorderWidth(0, 1, 1, 0))
			metricCell("PID", func() string {
				if p := get().PID; p > 0 {
					return fmt.Sprintf("%d", p)
				}
				return "—"
			}, s.Padding(2, 0, 8, 12), s.BorderWidth(0, 0, 1, 0))
			metricCell("PHIÊN BẢN", func() string {
				if v := get().Version; v != "" {
					return v
				}
				return "—"
			}, s.Padding(8, 10, 2, 0), s.BorderWidth(0, 1, 0, 0))
			metricCell("THỜI GIAN CHẠY", func() string {
				st := get()
				if st.State != supervisor.StateRunning || st.StartedAt.IsZero() {
					return "—"
				}
				d := time.Since(st.StartedAt).Round(time.Second)
				if d < 0 {
					d = 0
				}
				return d.String()
			}, s.Padding(8, 0, 2, 12), s.BorderWidth(0))
		})

		// Error callout if present
		ui.Show(func() bool { return get().LastError != "" }, func() {
			ui.Row().Style(
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
				s.Width(s.Fill),
				s.Padding(8, 10),
				s.Radius(6),
				s.Background(s.Palette.SurfaceHover),
				s.BorderWidth(1),
				s.BorderColor(s.Palette.Danger),
				s.Gap(8),
			).Children(func() {
				ui.Text(func() string { return get().LastError }).Style(s.FontSize(12), s.TextColor(s.Palette.Danger), s.Grow(1), s.MaxLines(2))
				ui.Button("Xem nhật ký").OnClick(goLogs)
			})
		})

		// Card footer: last check + controls
		ui.Row().Style(
			s.Width(s.Fill),
			s.Padding(10, 0, 0, 0),
			s.BorderWidth(1, 0, 0, 0),
			s.BorderColor(s.Palette.Border),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
			s.Gap(8),
		).Children(func() {
			ui.Text(func() string {
				if t := get().LastCheckedAt; !t.IsZero() {
					return "Check: " + t.Format(time.TimeOnly)
				}
				return "Check: —"
			}).Style(monoTextStyle, s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))

			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Shrink(0)).Children(func() {
				ui.PrimaryButton("Bật").Style(s.Padding(4, 10)).Disabled(func() bool {
					return busy.Get() || !svcReady.Get() || statusSig.Get().Restoring || updateSig.Get().Applying || uninstallingSig.Get() || get().State == supervisor.StateRunning
				}).OnClick(func() {
					runAction(func(ctx context.Context) error {
						svc := coord.Services()
						if svc == nil {
							return errServiceNotReady
						}
						return svc.Start(ctx, id)
					}, title+" đã chạy")
				})
				ui.Button("").Label("Khởi động lại").Style(s.Padding(4, 8)).Disabled(func() bool {
					return busy.Get() || !svcReady.Get() || statusSig.Get().Restoring || updateSig.Get().Applying || uninstallingSig.Get()
				}).OnClick(func() {
					runAction(func(ctx context.Context) error {
						svc := coord.Services()
						if svc == nil {
							return errServiceNotReady
						}
						return svc.Restart(ctx, id)
					}, "Đã khởi động lại "+title)
				}).Children(func() {
					ui.Icon(IconRefresh).Style(s.Width(13), s.Height(13))
				})
				ui.Button("Dừng").Style(s.Padding(4, 10)).Disabled(func() bool {
					return busy.Get() || !svcReady.Get() || statusSig.Get().Restoring || updateSig.Get().Applying || uninstallingSig.Get() || get().State == supervisor.StateStopped
				}).OnClick(func() {
					runAction(func(ctx context.Context) error {
						svc := coord.Services()
						if svc == nil {
							return errServiceNotReady
						}
						return svc.Stop(ctx, id)
					}, "Đã dừng "+title)
				})
			})
		})
	})
}

func metricCell(label string, value func() string, padAttr, borderAttr s.Attr) {
	ui.Column().Style(
		s.Gap(2),
		padAttr,
		borderAttr,
		s.BorderStyle(s.Dashed),
		s.BorderColor(s.Palette.Border),
	).Children(func() {
		ui.Text(label).Style(s.FontSize(10), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted))
		ui.Text(value).Style(monoTextStyle, s.FontSize(13), s.FontWeight(s.Bold))
	})
}

func quickAccessCard(
	coord *app.Coordinator,
	snap *ui.Signal[supervisor.SystemSnapshot],
	cfgSig *ui.Signal[config.Config],
	layoutSig *ui.Signal[workspace.Layout],
) {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1.5),
		s.BorderColor(s.Palette.BorderStrong),
		s.Radius(8),
		s.Shadow(wizardHardShadow),
		s.Padding(16),
		s.Gap(12),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
			ui.Text("TRUY CẬP NHANH").Style(s.FontSize(13), s.FontWeight(s.Bold))
			ui.Text(func() string {
				if snap.Get().Server.State == supervisor.StateRunning {
					return "Máy chủ sẵn sàng"
				}
				return "Bật POS Server để mở trình duyệt"
			}).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		})

		dashedDivider()

		ui.Box().Style(s.Columns(s.Repeat(2, s.Fr(1))), s.Gap(12), s.Width(s.Fill)).Children(func() {
			// Web App column
			ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				ui.Text("ỨNG DỤNG WEB").Style(s.FontSize(10), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted))
				quickTile("Mở POS (Trình duyệt)", func() string {
					return fmt.Sprintf("127.0.0.1:%d", cfgSig.Get().Server.Port)
				}, IconExternal, false, func() {
					if coord.Hooks().OpenExternal != nil {
						_ = coord.Hooks().OpenExternal(coord.LocalPOSURL())
					}
				})
				quickTile("Mở Guest QR", func() string {
					cfg := cfgSig.Get()
					if cfg.Server.LANEnabled && strings.TrimSpace(cfg.Server.LANIP) != "" {
						return fmt.Sprintf("%s:%d/guest/", strings.TrimSpace(cfg.Server.LANIP), cfg.Server.Port)
					}
					return fmt.Sprintf("127.0.0.1:%d/guest/", cfg.Server.Port)
				}, IconExternal, false, func() {
					if coord.Hooks().OpenExternal != nil {
						_ = coord.Hooks().OpenExternal(coord.LocalGuestURL())
					}
				})
			})

			// Local Folders column
			ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				ui.Text("THƯ MỤC CỤC BỘ").Style(s.FontSize(10), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted))
				quickTile("Mở thư mục Data", func() string {
					return layoutSig.Get().DataDir
				}, IconFolder, true, func() {
					if coord.Hooks().OpenPath != nil {
						_ = coord.Hooks().OpenPath(coord.Layout().Root)
					}
				})
				quickTile("Mở thư mục Logs", func() string {
					return layoutSig.Get().LogsDir
				}, IconFolder, true, func() {
					if coord.Hooks().OpenPath != nil {
						_ = coord.Hooks().OpenPath(coord.Layout().LogsDir)
					}
				})
			})
		})
	})
}

func quickTile(title string, subtitle func() string, icon *ui.SVG, dashed bool, onClick func()) {
	borderStyle := s.Solid
	if dashed {
		borderStyle = s.Dashed
	}
	ui.Row().Style(
		s.Width(s.Fill),
		s.Padding(10, 12),
		s.Radius(6),
		s.Background(s.Palette.Background),
		s.BorderWidth(1),
		s.BorderStyle(borderStyle),
		s.BorderColor(s.Palette.BorderStrong),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(8),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	).Label(title).OnClick(onClick).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(title).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.MaxLines(1))
			ui.Text(subtitle).Style(monoTextStyle, s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.MaxLines(1))
		})
		ui.Icon(icon).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.Accent), s.Shrink(0))
	})
}

func recentEventsCard(recentLogs *ui.Memo[[]supervisor.LogEntry], goLogs func()) {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1.5),
		s.BorderColor(s.Palette.BorderStrong),
		s.Radius(8),
		s.Shadow(wizardHardShadow),
		s.Padding(16),
		s.Gap(10),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
			ui.Text("SỰ KIỆN GẦN NHẤT").Style(s.FontSize(13), s.FontWeight(s.Bold))
			ui.Box().Style(
				s.Padding(2, 6),
				s.Radius(4),
				s.Cursor(s.CursorPointer),
				s.Hover(s.Background(s.Palette.SurfaceHover)),
			).Label("Xem log >").OnClick(goLogs).Children(func() {
				ui.Text("Xem log >").Style(monoTextStyle, s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Accent))
			})
		})

		dashedDivider()

		ui.Show(func() bool { return len(recentLogs.Get()) == 0 }, func() {
			ui.Text("[--:--] Chưa có dịch vụ nào chạy.").Style(monoTextStyle, s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		}, func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				ui.For(recentLogs, func(e supervisor.LogEntry) uint64 { return e.ID }, func(e supervisor.LogEntry) {
					col := s.Palette.TextMuted
					switch e.Level {
					case supervisor.LevelWarn:
						col = warningTextColor
					case supervisor.LevelError:
						col = s.Palette.Danger
					}
					ts := e.Timestamp
					if ts == "" {
						ts = "--:--"
					}
					ui.Text(fmt.Sprintf("[%s] %s", ts, e.Message)).Style(
						monoTextStyle,
						s.FontSize(11),
						s.TextColor(col),
						s.MaxLines(2),
					)
				})
			})
		})
	})
}

func openReleasePage(coord *app.Coordinator, releaseURL string) {
	u := strings.TrimSpace(releaseURL)
	if u == "" {
		m := provision.DefaultManifest()
		u = fmt.Sprintf("https://github.com/%s/%s/releases/latest", m.GitHubOwner, m.GitHubRepo)
	}
	if coord.Hooks().OpenExternal != nil {
		_ = coord.Hooks().OpenExternal(u)
	}
}

func versionsMatch(a, b string) bool {
	na, nb := updater.NormalizeVersion(a), updater.NormalizeVersion(b)
	return na != "" && na == nb
}

func shouldUseStaged(st app.UpdateStatus) bool {
	if !st.StagedReady {
		return false
	}
	return !st.ServerUpdateAvailable ||
		strings.TrimSpace(st.LatestServerVersion) == "" ||
		versionsMatch(st.StagedVersion, st.LatestServerVersion)
}

func confirmAndStartServerUpdate(
	coord *app.Coordinator,
	snapVal supervisor.SystemSnapshot,
	st app.UpdateStatus,
	dialogs DialogHooks,
	busySig *ui.Signal[bool],
	c *ui.Context,
	isAlive func() bool,
) {
	if busySig.Peek() || st.Applying || st.Staging {
		return
	}
	useStaged := shouldUseStaged(st)
	var targetVer string
	if useStaged {
		targetVer = valueOr(updater.NormalizeVersion(st.StagedVersion), updater.NormalizeVersion(st.LatestServerVersion))
	} else {
		targetVer = valueOr(updater.NormalizeVersion(st.LatestServerVersion), updater.NormalizeVersion(st.StagedVersion))
	}
	if targetVer == "" {
		targetVer = "bản mới"
	}
	if serviceStateBusy(snapVal.Server.State) || serviceStateBusy(coord.Snapshot().Server.State) {
		title := fmt.Sprintf("Cập nhật %s lên %s", brand.Current().AppName, targetVer)
		detail := "Máy chủ POS và KDS sẽ tạm ngưng khoảng 15–30 giây. Launcher sẽ tự động sao lưu an toàn trước khi nâng cấp và tự hoàn tác nếu gặp lỗi."
		if !confirmAction(dialogs, title, title+"?", detail, "Cập nhật ngay") {
			return
		}
	}
	busySig.Set(true)
	go func() {
		var err error
		if useStaged {
			if staged, ok, _ := updater.LoadBestStaged(coord.Layout().UpdatesDir); ok {
				_, err = coord.ApplyStagedUpdate(context.Background(), staged)
			} else {
				_, err = coord.ApplyOnlineUpdate(context.Background())
			}
		} else {
			_, err = coord.ApplyOnlineUpdate(context.Background())
		}
		c.Post(func() {
			if !isAlive() {
				return
			}
			busySig.Set(false)
			if err != nil {
				c.AddToast(ui.Toast{Title: "Cập nhật thất bại", Description: err.Error(), Type: "error"})
			} else {
				c.Toast(fmt.Sprintf("Đã cập nhật %s thành công", brand.Current().AppName))
			}
		})
	}()
}

func overviewBannerText(st app.UpdateStatus, cfg config.Config) string {
	appName := brand.Current().AppName
	if st.StagedReady && st.WaitingForShift {
		return waitingForShiftText(st)
	}
	if shouldUseStaged(st) {
		ver := valueOr(updater.NormalizeVersion(st.StagedVersion), "mới")
		return fmt.Sprintf("Đã tải sẵn %s %s", appName, ver) + stagedPromise(cfg)
	}
	latest := valueOr(updater.NormalizeVersion(st.LatestServerVersion), "mới")
	if cur := strings.TrimSpace(st.InstalledServerVersion); cur != "" {
		return fmt.Sprintf("Có bản cập nhật %s %s (hiện tại %s)", appName, latest, cur)
	}
	return fmt.Sprintf("Có bản cập nhật %s %s", appName, latest)
}

func overviewUpdateBanner(
	coord *app.Coordinator,
	cfgSig *ui.Signal[config.Config],
	snap *ui.Signal[supervisor.SystemSnapshot],
	statusSig *ui.Signal[app.BackupStatus],
	updateSig *ui.Signal[app.UpdateStatus],
	uninstallingSig *ui.Signal[bool],
	updateBusy *ui.Signal[bool],
	dialogs DialogHooks,
	goSettings func(),
	c *ui.Context,
	isAlive func() bool,
) {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1.5),
		s.Dynamic(func() s.Attr {
			st := updateSig.Get()
			if st.Applying || st.Staging || st.ServerUpdateAvailable || st.StagedReady {
				return s.BorderColor(s.Palette.Accent)
			}
			return s.BorderColor(s.Palette.BorderStrong)
		}),
		s.Radius(8),
		s.Shadow(wizardHardShadow),
		s.Padding(12, 16),
		s.Gap(10),
	).Children(func() {
		ui.Show(func() bool {
			st := updateSig.Get()
			return st.Applying || st.Staging || st.ServerUpdateAvailable || st.StagedReady
		}, func() {
			ui.Show(func() bool {
				st := updateSig.Get()
				return st.Applying || st.Staging
			}, func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.Icon(IconRefresh).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.Accent), s.Shrink(0))
						ui.Text(func() string {
							st := updateSig.Get()
							if msg := strings.TrimSpace(st.Progress.Message); msg != "" {
								return msg
							}
							if st.Applying {
								return fmt.Sprintf("Đang cập nhật %s...", brand.Current().AppName)
							}
							return fmt.Sprintf("Đang tải bản cập nhật %s...", brand.Current().AppName)
						}).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.Grow(1))
						ui.Show(func() bool {
							st := updateSig.Get()
							return st.Staging && !st.Applying
						}, func() {
							ui.Button("Hủy tải").Style(s.Padding(3, 8)).OnClick(coord.CancelUpdate)
						})
					})
					ui.ProgressBar(func() float64 {
						p := updateSig.Get().Progress
						if p.Total <= 0 {
							return -1
						}
						return float64(p.Done) / float64(p.Total)
					}).Label("Tiến trình cập nhật").Style(s.Width(s.Fill))
				})
			}, func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
					ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.Icon(IconArrowUpCircle).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.Accent), s.Shrink(0))
						ui.Text(func() string {
							return overviewBannerText(updateSig.Get(), cfgSig.Get())
						}).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.Grow(1), s.MinWidth(0))
					})
					ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Shrink(0)).Children(func() {
						ui.Button("Xem chi tiết").OnClick(func() {
							if goSettings != nil {
								goSettings()
							}
						})
						ui.PrimaryButton("Cập nhật ngay").Style(wizardBtnShadow).Disabled(func() bool {
							st := updateSig.Get()
							return updateBusy.Get() || statusSig.Get().Restoring || uninstallingSig.Get() || st.Applying || st.Staging
						}).OnClick(func() {
							if statusSig.Peek().Restoring || uninstallingSig.Peek() {
								return
							}
							confirmAndStartServerUpdate(coord, snap.Peek(), updateSig.Peek(), dialogs, updateBusy, c, isAlive)
						})
					})
				})
			})
		})

		ui.Show(func() bool {
			st := updateSig.Get()
			return (st.ServerUpdateAvailable || st.StagedReady || st.Staging) && st.LauncherUpdateAvailable && !st.Applying
		}, dashedDivider)

		ui.Show(func() bool {
			st := updateSig.Get()
			return st.LauncherUpdateAvailable && !st.Applying
		}, func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10)).Children(func() {
				ui.Text(func() string {
					st := updateSig.Get()
					latest := valueOr(updater.NormalizeVersion(st.LatestLauncherVersion), "mới")
					return fmt.Sprintf("Có phiên bản %s %s mới.", brand.Current().LauncherName, latest)
				}).Style(mutedTextStyle, s.Grow(1))
				ui.Button("Mở trang tải").OnClick(func() {
					openReleasePage(coord, updateSig.Peek().ReleaseURL)
				})
			})
		})
	})
}
