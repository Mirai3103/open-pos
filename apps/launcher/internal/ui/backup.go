package launcherui

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/app"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/backup"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/brand"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func listedEqual(a, b []backup.Listed) bool {
	return slices.EqualFunc(a, b, func(x, y backup.Listed) bool {
		return x.Name == y.Name && x.OnLocal == y.OnLocal && x.OnSecondary == y.OnSecondary && x.SizeBytes == y.SizeBytes && x.Broken == y.Broken
	})
}

func BackupView(coord *app.Coordinator, statusSig *ui.Signal[app.BackupStatus], snapSig *ui.Signal[supervisor.SystemSnapshot], cfgSig *ui.Signal[config.Config], dialogs DialogHooks, onViewLogs func()) {
	c := ui.Current()
	alive := true
	done := make(chan struct{})
	ui.OnCleanup(func() { alive = false; close(done) })

	nowSig := ui.NewSignal(time.Now())
	go func() {
		t := time.NewTicker(30 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case now := <-t.C:
				c.Post(func() {
					if alive {
						nowSig.Set(now)
					}
				})
			}
		}
	}()

	listSig := ui.NewSignalFunc([]backup.Listed(nil), listedEqual)
	filterIdx := ui.NewSignal(0) // 0 all, 1 manual, 2 auto (+prestop), 3 safety
	reload := func() {
		go func() {
			items, err := coord.ListBackups()
			c.Post(func() {
				if !alive {
					return
				}
				if err != nil {
					c.AddToast(ui.Toast{Title: "Không đọc được danh sách sao lưu", Description: err.Error(), Type: "error"})
					return
				}
				listSig.Set(items)
			})
		}()
	}
	ui.Watch(func() string {
		st := statusSig.Get()
		return st.LastSuccess.Path + "|" + string(st.Job) + "|" + strconv.FormatBool(st.Restoring) + "|" + st.SecondaryDir
	}, func(_, _ string) { reload() })

	filtered := ui.NewMemoFunc(func() []backup.Listed {
		items := listSig.Get()
		f := filterIdx.Get()
		out := make([]backup.Listed, 0, len(items))
		for _, it := range items {
			switch {
			case f == 1 && it.Kind != backup.KindManual,
				f == 2 && it.Kind != backup.KindAuto && it.Kind != backup.KindPreStop,
				f == 3 && it.Kind != backup.KindSafety:
				continue
			}
			out = append(out, it)
		}
		return out
	}, listedEqual)

	pgNotRunningErr := ui.NewSignal(false)
	startingAll := ui.NewSignal(false)
	startAll := func() {
		if startingAll.Peek() {
			return
		}
		svc := coord.Services()
		if svc == nil {
			c.AddToast(ui.Toast{Title: "Khởi động dịch vụ thất bại", Description: "Dịch vụ chưa sẵn sàng", Type: "error"})
			return
		}
		startingAll.Set(true)
		go func() {
			err := svc.StartAll(context.Background())
			c.Post(func() {
				if !alive {
					return
				}
				startingAll.Set(false)
				if err != nil {
					c.AddToast(ui.Toast{Title: "Khởi động dịch vụ thất bại", Description: err.Error(), Type: "error"})
					return
				}
				pgNotRunningErr.Set(false)
				c.Toast("Đã khởi động toàn bộ dịch vụ")
			})
		}()
	}

	backupNow := func() {
		pgNotRunningErr.Set(false)
		go func() {
			res, err := coord.BackupNow(context.Background())
			c.Post(func() {
				if !alive {
					return
				}
				switch {
				case errors.Is(err, context.Canceled):
					c.Toast("Đã huỷ sao lưu")
				case errors.Is(err, backup.ErrPostgresNotRunning):
					pgNotRunningErr.Set(true)
					c.AddToast(ui.Toast{Title: "Sao lưu thất bại", Description: err.Error(), Type: "error"})
				case err != nil:
					c.AddToast(ui.Toast{Title: "Sao lưu thất bại", Description: err.Error(), Type: "error"})
				case res.SecondaryErr != nil:
					c.AddToast(ui.Toast{Title: "Đã sao lưu, nhưng chưa chép được sang đích phụ", Description: res.SecondaryErr.Error(), Type: "error"})
				default:
					c.Toast("Đã sao lưu " + res.Entry.Name)
				}
			})
		}()
	}

	restoreErr := ui.NewSignal("")
	restoreFailedIdx := ui.NewSignal(-1)
	var lastRestoreStage backup.Stage
	ui.Watch(func() backup.Stage {
		if !statusSig.Get().Restoring {
			return ""
		}
		return statusSig.Get().Progress.Stage
	}, func(stage, _ backup.Stage) {
		if stage != "" {
			lastRestoreStage = stage
		}
	})

	var runRestore func(path string, allow bool)
	runRestore = func(path string, allow bool) {
		restoreErr.Set("")
		restoreFailedIdx.Set(-1)
		lastRestoreStage = ""
		go func() {
			_, err := coord.RestoreBackup(context.Background(), path, allow)
			c.Post(func() {
				if !alive {
					return
				}
				if errors.Is(err, backup.ErrSafetyBackupFailed) && !allow {
					if confirmAction(dialogs, "Không tạo được bản an toàn", "Tiếp tục mà không có bản an toàn",
						"Dữ liệu hiện tại có thể đã hỏng nên không sao lưu được. Nếu tiếp tục, dữ liệu hiện tại sẽ bị thay thế và không thể lấy lại.",
						"Tiếp tục mà không có bản an toàn") {
						runRestore(path, true)
					}
					return
				}
				if err != nil {
					msg := config.RedactSecrets(err.Error())
					restoreErr.Set(msg)
					restoreFailedIdx.Set(restoreStepIndex(lastRestoreStage))
					c.AddToast(ui.Toast{Title: "Khôi phục thất bại", Description: msg, Type: "error"})
					return
				}
				c.AddToast(ui.Toast{Title: "Khôi phục thành công", Description: "Các máy trạm có thể cần đăng nhập lại."})
			})
		}()
	}
	inspecting := ui.NewSignal(false)
	startRestore := func(path string) {
		if inspecting.Peek() {
			return
		}
		inspecting.Set(true)
		go func() {
			ins, err := coord.InspectBackup(context.Background(), path)
			c.Post(func() {
				if !alive {
					return
				}
				inspecting.Set(false)
				if err != nil {
					c.AddToast(ui.Toast{Title: "Không thể khôi phục", Description: err.Error(), Type: "error"})
					return
				}
				if !confirmAction(dialogs, "Khôi phục dữ liệu", "Khôi phục từ bản sao lưu này?", restoreConfirmDetail(ins), "Khôi phục") {
					return
				}
				runRestore(path, false)
			})
		}()
	}
	deleteItem := func(it backup.Listed) {
		if dialogs.Confirm != nil && !dialogs.Confirm("Xóa bản sao lưu", "Xóa "+it.Name+"?", "Tệp sẽ bị xóa khỏi máy (và khỏi đích phụ nếu có). Không thể hoàn tác.") {
			return
		}
		go func() {
			err := coord.DeleteBackup(it)
			c.Post(func() {
				if !alive {
					return
				}
				if err != nil {
					c.AddToast(ui.Toast{Title: "Không xóa được", Description: err.Error(), Type: "error"})
					return
				}
				c.Toast("Đã xóa bản sao lưu")
				reload()
			})
		}()
	}

	// Settings form state.
	cur := cfgSig.Peek().Backup
	autoSig := ui.NewSignal(cur.AutoEnabled)
	intervalStrs := make([]string, len(config.AllowedBackupIntervals))
	for i, h := range config.AllowedBackupIntervals {
		intervalStrs[i] = strconv.Itoa(h)
	}
	intervalSig := ui.NewSignal(strconv.Itoa(cur.IntervalHours))
	intervalOpts := ui.NewSignalFunc(intervalStrs, slices.Equal)
	beforeStopSig := ui.NewSignal(cur.BackupBeforeStop)
	secondarySig := ui.NewSignal(cur.SecondaryDir)
	keepAllStr := ui.NewSignal(strconv.Itoa(cur.KeepAllHours))
	keepDailyStr := ui.NewSignal(strconv.Itoa(cur.KeepDailyDays))
	retentionOpen := ui.NewSignal(false)
	settingsErr := ui.NewSignal("")
	saving := ui.NewSignal(false)
	sameVolume := ui.NewMemo(func() bool {
		d := strings.TrimSpace(secondarySig.Get())
		return d != "" && config.SameVolume(d, coord.Layout().Root)
	})
	saveSettings := func() {
		iv, e0 := strconv.Atoi(strings.TrimSpace(intervalSig.Peek()))
		ka, e1 := strconv.Atoi(strings.TrimSpace(keepAllStr.Peek()))
		kd, e2 := strconv.Atoi(strings.TrimSpace(keepDailyStr.Peek()))
		if e0 != nil {
			settingsErr.Set("Chu kỳ sao lưu không hợp lệ.")
			return
		}
		if e1 != nil || e2 != nil {
			settingsErr.Set("Số giờ và số ngày giữ bản sao lưu phải là số nguyên.")
			return
		}
		nb := config.BackupConfig{
			AutoEnabled: autoSig.Peek(), IntervalHours: iv, BackupBeforeStop: beforeStopSig.Peek(),
			KeepAllHours: ka, KeepDailyDays: kd, SecondaryDir: strings.TrimSpace(secondarySig.Peek()),
		}
		if err := nb.Validate(); err != nil {
			settingsErr.Set(err.Error())
			return
		}
		if err := nb.ValidateLocation(coord.Layout().Root); err != nil {
			settingsErr.Set(err.Error())
			return
		}
		settingsErr.Set("")
		saving.Set(true)
		go func() {
			warning, err := coord.SaveBackupSettings(context.Background(), nb)
			c.Post(func() {
				if !alive {
					return
				}
				saving.Set(false)
				if err != nil {
					c.AddToast(ui.Toast{Title: "Lưu cài đặt sao lưu thất bại", Description: err.Error(), Type: "error"})
					return
				}
				if warning != "" {
					c.AddToast(ui.Toast{Title: "Thư mục sao lưu thứ hai", Description: warning, Type: "error"})
				} else {
					c.Toast("Đã lưu cài đặt sao lưu")
				}
			})
		}()
	}

	restoreSteps := ui.NewMemoFunc(func() []restoreStepView {
		st := statusSig.Get()
		failedIdx := restoreFailedIdx.Get()
		if failedIdx >= 0 {
			return buildRestoreSteps(failedIdx, true)
		}
		return buildRestoreSteps(restoreStepIndex(st.Progress.Stage), false)
	}, slices.Equal)

	statusCard := func(title string, value func() string, detail func() string) {
		ui.Column().Style(cardStyle).Children(func() {
			ui.Text(title).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted))
			ui.Text(value).Style(monoTextStyle, s.FontWeight(s.Semibold), s.MaxLines(1))
			ui.Text(detail).Style(mutedTextStyle, s.MaxLines(2))
		})
	}

	ui.Show(func() bool { return statusSig.Get().Restoring || restoreFailedIdx.Get() >= 0 }, func() {
		restoreScreen(restoreSteps, func() string { return statusSig.Get().Progress.Message }, restoreErr, func() {
			restoreErrorBanner(restoreErr, onViewLogs, func() { restoreFailedIdx.Set(-1) })
		})
	}, func() {
		ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(24), s.Gap(16)).Children(func() {
				// Header band.
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12), s.Wrap(true)).Children(func() {
					ui.Column().Style(s.Gap(4)).Children(func() {
						ui.Text("SAO LƯU & KHÔI PHỤC").Style(pageTitleStyle)
						ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Padding(4, 10), s.Radius(999), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.SurfaceHover)).Children(func() {
							ui.Box().Style(s.Dynamic(func() s.Attr {
								_, tone := backupBadge(statusSig.Get(), nowSig.Get())
								return s.Of(s.Width(8), s.Height(8), s.Radius(4), s.Background(toneColor(tone)))
							}))
							ui.Text(func() string {
								text, _ := backupBadge(statusSig.Get(), nowSig.Get())
								return text
							}).Style(s.FontSize(12), s.FontWeight(s.Medium), s.NoWrap(true))
						})
					})
					ui.Row().Style(s.Gap(8)).Children(func() {
						ui.PrimaryButton("Sao lưu ngay").Style(wizardBtnShadow).Disabled(func() bool {
							st := statusSig.Get()
							return st.Job != "" || st.Restoring || st.ToolsError != ""
						}).OnClick(backupNow)
						ui.Button("Khôi phục từ file…").Disabled(func() bool {
							st := statusSig.Get()
							return st.Job != "" || st.Restoring || inspecting.Get()
						}).OnClick(func() {
							if dialogs.PickFile == nil {
								return
							}
							if p := dialogs.PickFile("Chọn bản sao lưu "+brand.Current().AppName, []string{"opbak"}); p != "" {
								startRestore(p)
							}
						})
						ui.Button("Mở thư mục").OnClick(func() {
							if coord.Hooks().OpenPath != nil {
								_ = coord.Hooks().OpenPath(coord.Layout().BackupsDir)
							}
						})
					})
				})

				// Missing tools.
				ui.Show(func() bool { return statusSig.Get().ToolsError != "" }, func() {
					Card(func() {
						ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
							ui.Icon(IconAlert).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.Danger))
							ui.Text("Chưa thể sao lưu").Style(sectionHeadStyle)
						})
						ui.Text(func() string { return statusSig.Get().ToolsError }).Style(mutedTextStyle)
					})
				})

				// Restore error banner if dismissed back from restore screen.
				ui.Show(func() bool { return restoreErr.Get() != "" }, func() {
					restoreErrorBanner(restoreErr, onViewLogs, nil)
				})

				// Three status cards.
				ui.Box().Style(s.Columns(s.Repeat(3, s.Fr(1))), s.Gap(12), s.Width(s.Fill)).Children(func() {
					statusCard("LẦN GẦN NHẤT", func() string {
						st := statusSig.Get()
						if !st.HasLastSuccess {
							return "—"
						}
						return st.LastSuccess.CreatedAt.In(time.Local).Format("15:04 02/01")
					}, func() string {
						st := statusSig.Get()
						if !st.HasLastSuccess {
							return "Chưa có bản sao lưu"
						}
						return backupKindLabel(st.LastSuccess.Kind) + " · " + backup.HumanBytes(uint64(max(0, st.LastSuccess.SizeBytes))) + " · Đã kiểm tra"
					})
					statusCard("LẦN TIẾP THEO", func() string {
						return nextDueLabel(statusSig.Get(), snapSig.Get(), nowSig.Get())
					}, func() string {
						return fmt.Sprintf("Mỗi %d giờ khi dịch vụ đang chạy", cfgSig.Get().Backup.IntervalHours)
					})
					statusCard("ĐÍCH PHỤ", func() string { return secondaryLabel(statusSig.Get()) }, func() string {
						st := statusSig.Get()
						if st.SecondaryState == app.SecondaryMissing {
							return st.SecondaryDetail
						}
						return valueOr(st.SecondaryDir, "Chọn USB hoặc ổ khác bên dưới")
					})
				})

				// Last error (with inline "Khởi động tất cả" on ErrPostgresNotRunning).
				ui.Show(func() bool {
					st := statusSig.Get()
					return st.LastError != "" || pgNotRunningErr.Get()
				}, func() {
					ui.Row().Style(
						s.Width(s.Fill),
						s.Align(s.Center),
						s.Gap(10),
						s.Padding(10, 12),
						s.Radius(8),
						s.Background(s.Palette.Surface),
						s.BorderWidth(1),
						s.BorderColor(s.Palette.Danger),
					).Children(func() {
						ui.Icon(IconAlert).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.Danger), s.Shrink(0))
						ui.Text(func() string {
							if msg := statusSig.Get().LastError; msg != "" {
								return "Lỗi gần nhất: " + msg
							}
							return backup.ErrPostgresNotRunning.Error()
						}).Style(s.FontSize(12), s.TextColor(s.Palette.Danger), s.Grow(1))
						ui.Show(func() bool {
							return (pgNotRunningErr.Get() || statusSig.Get().LastError == backup.ErrPostgresNotRunning.Error()) && !servicesHealthy(snapSig.Get())
						}, func() {
							ui.Button("Khởi động tất cả").Disabled(startingAll).OnClick(startAll)
						})
					})
				})

				// Progress panel.
				ui.Show(func() bool { return statusSig.Get().Job != "" }, func() {
					Card(func() {
						ui.Text(func() string { return valueOr(statusSig.Get().Progress.Message, "Đang sao lưu…") }).Style(labelStyle)
						ui.ProgressBar(func() float64 {
							p := statusSig.Get().Progress
							if p.Total <= 0 {
								return -1
							}
							return float64(p.Done) / float64(p.Total)
						}).Label("Tiến trình sao lưu")
						ui.Row().Style(s.Justify(s.End), s.Width(s.Fill)).Children(func() {
							ui.Button(func() string {
								if statusSig.Get().Job == backup.KindPreStop {
									return "Bỏ qua & Dừng ngay"
								}
								return "Hủy"
							}).OnClick(coord.CancelBackup)
						})
					})
				})

				// Backup list.
				Card(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
						ui.Text("Các bản sao lưu").Style(sectionHeadStyle)
						ui.Segmented(filterIdx, "Tất cả", "Thủ công", "Tự động", "An toàn").Label("Lọc bản sao lưu")
					})
					ui.Box().Style(s.Width(s.Fill), s.Height(280)).Children(func() {
						ui.List(filtered, func(it backup.Listed) string { return it.Name }, func(it backup.Listed, _ ui.ListRow) {
							ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center), s.Padding(4, 6)).Children(func() {
								ui.Text(it.CreatedAt.In(time.Local).Format("15:04 02/01/2006")).Style(monoTextStyle)
								ui.Badge(backupKindLabel(it.Kind))
								ui.Text(valueOr(it.AppVersion, "—")).Style(mutedTextStyle, s.Width(90), s.MaxLines(1))
								ui.Text(backup.HumanBytes(uint64(max(0, it.SizeBytes)))).Style(monoTextStyle, s.Width(80))
								ui.Row().Style(s.Gap(4), s.Grow(1)).Children(func() {
									if it.OnLocal {
										ui.Icon(IconDatabase).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted))
									}
									if it.OnSecondary {
										ui.Icon(IconFolder).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted))
									}
									if it.Broken {
										ui.Text("Hỏng").Style(s.FontSize(12), s.TextColor(s.Palette.Danger))
									}
								})
								path := it.Path
								item := it
								ui.Button("Khôi phục").Style(s.Padding(4, 8)).Disabled(func() bool {
									return item.Broken || statusSig.Get().Job != "" || statusSig.Get().Restoring || inspecting.Get()
								}).OnClick(func() { startRestore(path) })
								ui.Button("Hiện trong thư mục").Style(s.Padding(4, 8)).OnClick(func() {
									if coord.Hooks().OpenPath != nil {
										_ = coord.Hooks().OpenPath(filepath.Dir(path))
									}
								})
								ui.Button("Xóa").Style(s.Padding(4, 8)).Disabled(func() bool {
									st := statusSig.Get()
									return st.HasLastSuccess && st.LastSuccess.Name == item.Name
								}).OnClick(func() { deleteItem(item) })
							})
						}).RowHeight(40).Label("Danh sách bản sao lưu").Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
							ui.Text("Chưa có bản sao lưu nào.").Style(mutedTextStyle, s.Padding(16))
						})
					})
				})

				// Settings.
				Card(func() {
					ui.Text("Cài đặt sao lưu").Style(sectionHeadStyle)
					SettingSwitchRow("Tự động sao lưu theo lịch", fmt.Sprintf("Chạy khi PostgreSQL và %s đang hoạt động.", brand.Current().AppName), autoSig, false, "")
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
						ui.Text("Chu kỳ").Style(labelStyle)
						ui.SelectNamed(intervalSig, intervalOpts, func(h string) string { return "Mỗi " + h + " giờ" }).Label("Chu kỳ sao lưu").Style(s.Width(160))
					})
					SettingSwitchRow("Sao lưu trước khi Dừng tất cả", "Tạo một bản sao lưu cuối ngày trước khi dừng dịch vụ.", beforeStopSig, false, "")
					ui.Column().Style(s.Gap(4), s.Width(s.Fill)).Children(func() {
						ui.Text("Đích phụ (USB hoặc ổ khác)").Style(labelStyle)
						ui.Row().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
							ui.TextInput(secondarySig).Label("Đích phụ").Style(s.Grow(1))
							ui.Button("Chọn thư mục…").OnClick(func() {
								if dialogs.PickDir != nil {
									if p := dialogs.PickDir("Chọn thư mục sao lưu phụ"); p != "" {
										secondarySig.Set(p)
									}
								}
							})
							ui.Button("Bỏ").OnClick(func() { secondarySig.Set("") })
						})
						ui.Show(sameVolume.Get, func() {
							ui.Text("Nên chọn ổ khác hoặc USB để phòng hỏng ổ cứng.").Style(s.FontSize(12), s.TextColor(warningTextColor))
						})
					})
					ui.Collapsible("Giữ bản sao lưu", retentionOpen, func() {
						ui.Row().Style(s.Gap(12), s.Padding(8, 0)).Children(func() {
							ui.Column().Style(s.Width(200), s.Gap(4)).Children(func() {
								ui.Text("Giữ mọi bản trong (giờ)").Style(labelStyle)
								ui.TextInput(keepAllStr).Label("Giữ mọi bản trong (giờ)").Style(s.Width(s.Fill))
							})
							ui.Column().Style(s.Width(200), s.Gap(4)).Children(func() {
								ui.Text("Giữ 1 bản mỗi ngày trong (ngày)").Style(labelStyle)
								ui.TextInput(keepDailyStr).Label("Giữ 1 bản mỗi ngày trong (ngày)").Style(s.Width(s.Fill))
							})
						})
					})
					FieldError(settingsErr.Get)
					ui.Row().Style(s.Justify(s.End), s.Width(s.Fill)).Children(func() {
						ui.PrimaryButton("Lưu").Label("Lưu cài đặt sao lưu").Disabled(saving).OnClick(saveSettings)
					})
				})
			})
		})
	})
}

func restoreErrorBanner(restoreErr *ui.Signal[string], onViewLogs, onBack func()) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Padding(12, 16),
		s.Radius(8),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Danger),
		s.Align(s.Center),
		s.Gap(10),
	).Children(func() {
		ui.Icon(IconAlert).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.Danger), s.Shrink(0))
		ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
			ui.Text("Khôi phục thất bại").Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Danger))
			ui.Text(restoreErr.Get).Style(mutedTextStyle)
		})
		if onViewLogs != nil {
			ui.Button("Xem nhật ký").OnClick(func() {
				if onBack != nil {
					onBack()
				}
				onViewLogs()
			})
		}
		if onBack != nil {
			ui.Button("Quay lại").OnClick(onBack)
		}
	})
}

func restoreScreen(restoreSteps *ui.Memo[[]restoreStepView], progressMsg func() string, restoreErr *ui.Signal[string], errorBanner func()) {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(24), s.Gap(16)).Children(func() {
		ui.Text("Đang khôi phục dữ liệu").Style(pageTitleStyle)
		ui.Text(fmt.Sprintf("Vui lòng không tắt máy. %s sẽ tạm ngưng phục vụ trong lúc khôi phục.", brand.Current().AppName)).Style(mutedTextStyle)
		Card(func() {
			ui.For(restoreSteps, func(v restoreStepView) int { return v.Index }, func(v restoreStepView) {
				ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Padding(6, 0)).Children(func() {
					switch v.State {
					case "done":
						ui.Icon(IconCheck).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.Success))
					case "running":
						ui.Icon(IconRefresh).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.Accent))
					case "failed":
						ui.Icon(IconAlert).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.Danger))
					default:
						ui.Icon(IconSquare).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.TextMuted))
					}
					if v.State == "failed" {
						ui.Text(v.Title).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Danger))
					} else {
						ui.Text(v.Title).Style(s.FontSize(14))
					}
				})
			})
			ui.Text(progressMsg).Style(mutedTextStyle)
		})
		ui.Show(func() bool { return restoreErr.Get() != "" }, errorBanner)
	})
}
