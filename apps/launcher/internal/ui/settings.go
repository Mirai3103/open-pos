package launcherui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/app"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/brand"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/sysnet"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/uninstall"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/updater"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/winservice"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type settingsWatchKey struct {
	openAtLogin bool
	autoStart   bool
	minToTray   bool
	autoRestart bool
	autoCheck   bool
	autoApply   bool
	theme       int
}

func SettingsView(coord *app.Coordinator, cfgSig *ui.Signal[config.Config], layoutSig *ui.Signal[workspace.Layout], backupSig *ui.Signal[app.BackupStatus], updateSig *ui.Signal[app.UpdateStatus], uninstallingSig *ui.Signal[bool], serviceModeSig *ui.Signal[app.ServiceModeStatus], dialogs DialogHooks, openBackup func()) {
	c := ui.Current()
	if uninstallingSig == nil {
		uninstallingSig = ui.NewSignal(coord.Uninstalling())
	}
	if serviceModeSig == nil {
		serviceModeSig = ui.NewSignal(coord.ServiceModeStatus())
	}
	cur := cfgSig.Peek()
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

	openAtLogin := ui.NewSignal(cur.Behavior.OpenAtLogin)
	autoStart := ui.NewSignal(cur.Behavior.AutoStartServices)
	minToTray := ui.NewSignal(cur.Behavior.MinimizeToTrayOnClose)
	autoRestart := ui.NewSignal(cur.Behavior.AutoRestartOnCrash)

	lanEnabled := ui.NewSignal(cur.Server.LANEnabled)
	serverPortStr := ui.NewSignal(strconv.Itoa(cur.Server.Port))
	pgPortStr := ui.NewSignal(strconv.Itoa(cur.Postgres.Port))
	adapters, _ := sysnet.DiscoverLANIPs()
	lanIP := ui.NewSignal(strings.TrimSpace(cur.Server.LANIP))
	ipOpts := ui.NewSignalFunc(lanIPOptions(adapters, cur.Server.LANIP), slices.Equal)
	advancedNet := ui.NewSignal(false)
	netErr := ui.NewSignal("")
	switchingDir := ui.NewSignal(false)

	themeIdx := ui.NewSignal(themeToIndex(cur.UI.Theme))

	managerPIN := newManagerPINForm(coord)

	autoCheck := ui.NewSignal(cur.Update.AutoCheck)
	autoApply := ui.NewSignal(cur.Update.AutoApply)
	updateActionBusy := ui.NewSignal(false)

	var saveMu sync.Mutex
	runSave := func(root string, restart bool, mutate func(next *config.Config)) {
		go func() {
			saveMu.Lock()
			if coord.Layout().Root != root {
				saveMu.Unlock()
				return
			}
			next := coord.Config()
			mutate(&next)
			err := coord.ApplySettings(context.Background(), next, restart)
			saveMu.Unlock()
			c.Post(func() {
				if !alive {
					return
				}
				if err != nil {
					title := "Lưu cài đặt thất bại"
					if errors.Is(err, app.ErrRestartRequired) {
						title = "Cần khởi động lại dịch vụ"
					}
					c.AddToast(ui.Toast{Title: title, Description: err.Error(), Type: "error"})
				} else if restart {
					c.Toast("Đã lưu và khởi động lại dịch vụ")
				} else {
					c.Toast("Đã lưu cài đặt")
				}
			})
		}()
	}

	// Instant-save switches and theme only; never commit unsaved network/port edits.
	saveBehavior := func() {
		if uninstallingSig.Peek() {
			return
		}
		open, auto, tray, crashRestart := openAtLogin.Peek(), autoStart.Peek(), minToTray.Peek(), autoRestart.Peek()
		updCheck, updApply := autoCheck.Peek(), autoApply.Peek()
		theme := indexToTheme(themeIdx.Peek())
		runSave(coord.Layout().Root, false, func(next *config.Config) {
			next.Behavior.OpenAtLogin = open
			next.Behavior.AutoStartServices = auto
			next.Behavior.MinimizeToTrayOnClose = tray
			next.Behavior.AutoRestartOnCrash = crashRestart
			next.Update.AutoCheck = updCheck
			next.Update.AutoApply = updApply
			next.UI.Theme = theme
		})
	}

	saveNetwork := func(restart bool) {
		if uninstallingSig.Peek() {
			return
		}
		sp, serr := strconv.Atoi(strings.TrimSpace(serverPortStr.Peek()))
		pp, perr := strconv.Atoi(strings.TrimSpace(pgPortStr.Peek()))
		if serr != nil || perr != nil || sp < 1 || sp > 65535 || pp < 1 || pp > 65535 || sp == pp {
			netErr.Set(fmt.Sprintf("Cổng %s và PostgreSQL phải nằm trong khoảng 1–65535 và không trùng nhau.", brand.Current().AppName))
			return
		}
		curCfg := coord.Config()
		if sp != curCfg.Server.Port && !sysnet.IsTCPPortAvailable("127.0.0.1", sp) {
			netErr.Set(fmt.Sprintf("Cổng %s %d đang được ứng dụng khác sử dụng.", brand.Current().AppName, sp))
			return
		}
		if pp != curCfg.Postgres.Port && !sysnet.IsTCPPortAvailable("127.0.0.1", pp) {
			netErr.Set(fmt.Sprintf("Cổng PostgreSQL %d đang được ứng dụng khác sử dụng.", pp))
			return
		}
		netErr.Set("")
		enabled := lanEnabled.Peek()
		ip := strings.TrimSpace(lanIP.Peek())
		runSave(coord.Layout().Root, restart, func(next *config.Config) {
			next.Server.LANEnabled = enabled
			next.Server.Port = sp
			next.Server.LANIP = ip
			next.Postgres.Port = pp
		})
	}

	// Instant-apply switches & theme via Watch (apply may write; skip initial mount).
	firstBehavior := true
	ui.Watch(func() settingsWatchKey {
		return settingsWatchKey{
			openAtLogin: openAtLogin.Get(),
			autoStart:   autoStart.Get(),
			minToTray:   minToTray.Get(),
			autoRestart: autoRestart.Get(),
			autoCheck:   autoCheck.Get(),
			autoApply:   autoApply.Get(),
			theme:       themeIdx.Get(),
		}
	}, func(_, _ settingsWatchKey) {
		if firstBehavior {
			firstBehavior = false
			return
		}
		saveBehavior()
	})

	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(24), s.Gap(16)).Children(func() {
			ui.Column().Style(s.Gap(2)).Children(func() {
				ui.Text("Cài đặt Launcher").Style(pageTitleStyle)
				ui.Text("Điều chỉnh hành vi khởi động, mạng LAN, giao diện và thư mục dữ liệu.").Style(mutedTextStyle)
			})

			Card(func() {
				ui.Text("Khởi động & Khay hệ thống").Style(sectionHeadStyle)
				SettingSwitchRowDisabled("Khởi động Launcher cùng Windows", "Tự chạy ngầm dưới khay hệ thống khi mở máy tính quán.", openAtLogin, uninstallingSig, "")
				SettingSwitchRowDisabled(fmt.Sprintf("Tự bật PostgreSQL & %s khi mở Launcher", brand.Current().AppName), "Mở máy lên là sẵn sàng bán hàng ngay không cần bấm tay.", autoStart, uninstallingSig, "")
				SettingSwitchRowDisabled("Thu gọn xuống khay hệ thống khi bấm đóng (X)", "Tránh nhân viên lỡ tay tắt nhầm máy chủ POS giữa ca.", minToTray, uninstallingSig, "")
				SettingSwitchRowDisabled(fmt.Sprintf("Tự khởi động lại %s Server khi gặp sự cố", brand.Current().AppName), "Tự thử bật lại tối đa 3 lần trong 2 phút và gửi thông báo nếu lỗi tiếp diễn.", autoRestart, uninstallingSig, "")
			})

			Card(func() {
				ui.Text("Mạng & Cổng kết nối").Style(sectionHeadStyle)
				SettingSwitchRowDisabled("Cho phép truy cập qua mạng LAN", "Lắng nghe trên 0.0.0.0 và kích hoạt mã QR nội bộ cho thiết bị nhân viên.", lanEnabled, uninstallingSig, "")
				ui.Row().Style(s.Gap(12), s.Width(s.Fill)).Children(func() {
					ui.Column().Style(s.Width(160), s.Gap(4)).Children(func() {
						portLabel := "Cổng " + brand.Current().AppName
						ui.Text(portLabel).Style(labelStyle)
						ui.TextInput(serverPortStr).Label(portLabel).Disabled(uninstallingSig).Style(s.Width(s.Fill))
					})
					ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
						ui.Text("IP LAN (STAFF_LAN_URL)").Style(labelStyle)
						ui.SelectNamed(lanIP, ipOpts, func(ip string) string {
							return lanAdapterLabel(adapters, ip)
						}).Label("IP LAN").Disabled(uninstallingSig).Style(s.Width(s.Fill))
					})
				})
				ui.Collapsible("Nâng cao (Cổng PostgreSQL)", advancedNet, func() {
					ui.Column().Style(s.Width(180), s.Gap(4), s.Padding(8, 0)).Children(func() {
						ui.Text("Cổng PostgreSQL (localhost)").Style(labelStyle)
						ui.TextInput(pgPortStr).Label("Cổng PostgreSQL").Disabled(uninstallingSig).Style(s.Width(s.Fill))
					})
				})
				FieldError(netErr.Get)
				ui.Row().Style(s.Gap(8), s.Justify(s.End), s.Width(s.Fill)).Children(func() {
					ui.Button("Lưu cấu hình mạng").Disabled(uninstallingSig).OnClick(func() { saveNetwork(false) })
					ui.PrimaryButton("Lưu & Khởi động lại dịch vụ").Disabled(uninstallingSig).OnClick(func() { saveNetwork(true) })
				})
			})

			Card(func() {
				ui.Text("Giao diện & Thư mục dữ liệu").Style(sectionHeadStyle)
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
					ui.Text("Chế độ màu").Style(labelStyle)
					ui.Segmented(themeIdx, "Hệ thống", "Sáng", "Tối").Label("Chế độ màu").Disabled(uninstallingSig)
				})
				ui.Column().Style(s.Gap(4), s.Width(s.Fill)).Children(func() {
					ui.Text("Thư mục dữ liệu đang dùng").Style(labelStyle)
					ui.Text(func() string { return layoutSig.Get().Root }).Style(monoTextStyle)
					ui.Row().Style(s.Gap(8), s.Padding(4, 0)).Children(func() {
						ui.Button("Mở thư mục").Disabled(uninstallingSig).OnClick(func() {
							if uninstallingSig.Peek() {
								return
							}
							if coord.Hooks().OpenPath != nil {
								_ = coord.Hooks().OpenPath(coord.Layout().Root)
							}
						})
						ui.Button("Chuyển thư mục dữ liệu...").Disabled(func() bool {
							return switchingDir.Get() || uninstallingSig.Get()
						}).OnClick(func() {
							if switchingDir.Peek() || uninstallingSig.Peek() || dialogs.PickDir == nil {
								return
							}
							nextDir := dialogs.PickDir("Chọn thư mục dữ liệu mới")
							if nextDir == "" {
								return
							}
							val := workspace.ValidateTarget(nextDir)
							if !val.Valid {
								c.AddToast(ui.Toast{Title: "Thư mục không hợp lệ", Description: val.Error, Type: "error"})
								return
							}
							if snapshotBusy(coord.Snapshot()) {
								if dialogs.Confirm != nil && !dialogs.Confirm(
									"Chuyển thư mục dữ liệu",
									"Dịch vụ đang chạy sẽ bị dừng để chuyển sang thư mục dữ liệu mới.",
									fmt.Sprintf("%s Server và PostgreSQL sẽ tạm dừng. Bạn có muốn tiếp tục?", brand.Current().AppName),
								) {
									return
								}
							}
							root := coord.Layout().Root
							switchingDir.Set(true)
							go func() {
								var err error
								if coord.Layout().Root != root {
									err = fmt.Errorf("thư mục dữ liệu đã thay đổi trong lúc chuyển")
								} else {
									err = coord.SwitchDataDir(context.Background(), nextDir)
								}
								c.Post(func() {
									if !alive {
										return
									}
									switchingDir.Set(false)
									if err != nil {
										c.AddToast(ui.Toast{Title: "Không chuyển được thư mục", Description: err.Error(), Type: "error"})
									} else {
										c.Toast("Đã chuyển thư mục dữ liệu")
									}
								})
							}()
						})
					})
				})
			})

			settingsUpdateCard(coord, cfgSig, updateSig, uninstallingSig, nowSig, updateActionBusy, autoCheck, autoApply, dialogs, c, func() bool { return alive })

			Card(func() {
				ui.Text("Vận hành nâng cao").Style(sectionHeadStyle)
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12), s.Padding(6, 0)).Children(func() {
					ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
						ui.Text("Sao lưu tự động (DB + Media)").Style(s.FontSize(14), s.FontWeight(s.Medium))
						ui.Text("Lịch tự động, đích phụ và khôi phục nằm ở tab Sao lưu.").Style(mutedTextStyle)
					})
					ui.Button("Mở tab Sao lưu").Disabled(uninstallingSig).OnClick(func() {
						if uninstallingSig.Peek() {
							return
						}
						if openBackup != nil {
							openBackup()
						}
					})
				})
				dashedDivider()
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12), s.Padding(6, 0)).Children(func() {
					ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
						ui.Text("Quên mã PIN Quản lý").Style(s.FontSize(14), s.FontWeight(s.Medium))
						ui.Text("Đặt mã mới cho một Quản lý ngay trên máy chủ này.").Style(mutedTextStyle)
					})
					managerPIN.view()
				})
				dashedDivider()
				settingsServiceModeSection(coord, backupSig, updateSig, uninstallingSig, switchingDir, serviceModeSig, dialogs, c, func() bool { return alive })
			})

			settingsUninstallCard(coord, layoutSig, backupSig, updateSig, uninstallingSig, serviceModeSig, dialogs, c, func() bool { return alive })
		})
	})
}

func themeToIndex(t string) int {
	switch t {
	case config.ThemeLight:
		return 1
	case config.ThemeDark:
		return 2
	default:
		return 0
	}
}

func indexToTheme(idx int) string {
	switch idx {
	case 1:
		return config.ThemeLight
	case 2:
		return config.ThemeDark
	default:
		return config.ThemeSystem
	}
}

func truncateReleaseNotes(raw string, maxRunes int) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || maxRunes <= 0 {
		return "", false
	}
	runes := []rune(trimmed)
	if len(runes) <= maxRunes {
		return trimmed, false
	}
	return strings.TrimSpace(string(runes[:maxRunes])) + "…", true
}

func settingsUpdateStatusText(st app.UpdateStatus, cfg config.Config) string {
	switch {
	case st.Applying:
		return valueOr(st.Progress.Message, "Đang cập nhật...")
	case st.Staging:
		if st.Progress.Total > 0 {
			pct := max(0, min(100, int((st.Progress.Done*100)/st.Progress.Total)))
			return fmt.Sprintf("Đang tải %d%%", pct)
		}
		return valueOr(st.Progress.Message, "Đang tải gói cập nhật...")
	case st.Checking:
		return valueOr(st.Progress.Message, "Đang kiểm tra bản cập nhật...")
	case st.StagedReady && st.WaitingForShift:
		return waitingForShiftText(st)
	case st.StagedReady:
		ver := valueOr(updater.NormalizeVersion(st.StagedVersion), "mới")
		if !shouldUseStaged(st) {
			return fmt.Sprintf("Có bản mới %s (đã tải sẵn %s)", updater.NormalizeVersion(st.LatestServerVersion), ver)
		}
		return "Đã tải sẵn " + ver + stagedPromise(cfg)
	case st.ServerUpdateAvailable:
		return fmt.Sprintf("Có bản mới %s", valueOr(updater.NormalizeVersion(st.LatestServerVersion), "mới"))
	case strings.TrimSpace(st.LatestServerVersion) != "" && !updater.IsReleaseVersion(st.InstalledServerVersion):
		return fmt.Sprintf("Bản phát hành mới nhất: %s (đang dùng bản dev)", updater.NormalizeVersion(st.LatestServerVersion))
	case st.LastApplyError != "":
		return "Cập nhật gần nhất thất bại"
	case st.LastCheckError != "":
		return "Không kiểm tra được bản cập nhật"
	case st.LastCheckedAt.IsZero():
		return "Chưa kiểm tra bản cập nhật"
	default:
		return "Đang dùng bản mới nhất"
	}
}

func settingsUpdateCard(
	coord *app.Coordinator,
	cfgSig *ui.Signal[config.Config],
	updateSig *ui.Signal[app.UpdateStatus],
	uninstallingSig *ui.Signal[bool],
	nowSig *ui.Signal[time.Time],
	updateActionBusy *ui.Signal[bool],
	autoCheck *ui.Signal[bool],
	autoApply *ui.Signal[bool],
	dialogs DialogHooks,
	c *ui.Context,
	isAlive func() bool,
) {
	Card(func() {
		ui.Text("Cập nhật " + brand.Current().AppName).Style(sectionHeadStyle)

		ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
			ui.Text(func() string {
				st := updateSig.Get()
				srvVer := valueOr(st.InstalledServerVersion, "—")
				srvPart := "Phiên bản Server: " + srvVer
				if schema := strings.TrimSpace(st.InstalledServerSchema); schema != "" {
					srvPart += " (schema " + schema + ")"
				}
				launcherVer := "dev"
				if v := strings.TrimSpace(st.InstalledLauncherVersion); updater.IsReleaseVersion(v) {
					launcherVer = updater.NormalizeVersion(v)
				} else if v := coord.LauncherVersion(); updater.IsReleaseVersion(v) {
					launcherVer = updater.NormalizeVersion(v)
				}
				return srvPart + " · Launcher: " + launcherVer
			}).Style(monoTextStyle, s.FontSize(12))

			ui.Text(func() string {
				st := updateSig.Get()
				if st.Checking {
					return "Kiểm tra lần cuối: Đang kiểm tra..."
				}
				if st.LastCheckedAt.IsZero() {
					return "Kiểm tra lần cuối: Chưa kiểm tra"
				}
				return "Kiểm tra lần cuối: " + relativeAgo(nowSig.Get(), st.LastCheckedAt)
			}).Style(mutedTextStyle, s.FontSize(12))
		})

		ui.Column().Style(
			s.Width(s.Fill),
			s.Padding(12),
			s.Radius(8),
			s.Background(s.Palette.Background),
			s.BorderWidth(1),
			s.Dynamic(func() s.Attr {
				st := updateSig.Get()
				if (st.LastApplyError != "" || st.LastCheckError != "") && !st.Applying && !st.Staging && !st.Checking {
					return s.BorderColor(s.Palette.Danger)
				}
				if st.ServerUpdateAvailable || st.StagedReady || st.Applying || st.Staging {
					return s.BorderColor(s.Palette.Accent)
				}
				return s.BorderColor(s.Palette.Border)
			}),
			s.Gap(6),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
				ui.Text(func() string {
					return settingsUpdateStatusText(updateSig.Get(), cfgSig.Get())
				}).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.Grow(1))
				ui.Show(func() bool {
					st := updateSig.Get()
					return st.Staging && !st.Applying
				}, func() {
					ui.Button("Hủy tải").Style(s.Padding(3, 8)).OnClick(coord.CancelUpdate)
				})
			})

			ui.Show(func() bool {
				st := updateSig.Get()
				return st.Applying || st.Staging
			}, func() {
				ui.ProgressBar(func() float64 {
					p := updateSig.Get().Progress
					if p.Total <= 0 {
						return -1
					}
					return float64(p.Done) / float64(p.Total)
				}).Label("Tiến trình cập nhật").Style(s.Width(s.Fill))
			})

			ui.Show(func() bool {
				st := updateSig.Get()
				return !st.Applying && !st.Staging && !st.Checking && (st.LastApplyError != "" || st.LastCheckError != "")
			}, func() {
				ui.Text(func() string {
					st := updateSig.Get()
					if st.LastApplyError != "" {
						return "Lỗi cập nhật gần nhất: " + st.LastApplyError
					}
					return "Lỗi kiểm tra gần nhất: " + st.LastCheckError
				}).Style(s.FontSize(12), s.TextColor(s.Palette.Danger))
			})

			ui.Show(func() bool {
				st := updateSig.Get()
				return !st.Applying && strings.TrimSpace(st.ReleaseNotes) != "" &&
					(st.ServerUpdateAvailable || st.StagedReady || st.LatestServerVersion != "")
			}, func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
					ui.Text(func() string {
						text, _ := truncateReleaseNotes(updateSig.Get().ReleaseNotes, 360)
						return text
					}).Style(mutedTextStyle, s.FontSize(12))
					ui.Show(func() bool {
						st := updateSig.Get()
						_, truncated := truncateReleaseNotes(st.ReleaseNotes, 360)
						return truncated || strings.TrimSpace(st.ReleaseURL) != ""
					}, func() {
						ui.Row().Style(s.Justify(s.Start)).Children(func() {
							ui.Button("Xem đầy đủ trên GitHub").Style(s.Padding(3, 8)).OnClick(func() {
								openReleasePage(coord, updateSig.Peek().ReleaseURL)
							})
						})
					})
				})
			})

			ui.Show(func() bool {
				st := updateSig.Get()
				return st.LauncherUpdateAvailable && !st.Applying
			}, func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
					ui.Text(func() string {
						st := updateSig.Get()
						latest := valueOr(updater.NormalizeVersion(st.LatestLauncherVersion), "mới")
						return fmt.Sprintf("Có phiên bản %s %s mới.", brand.Current().LauncherName, latest)
					}).Style(mutedTextStyle, s.FontSize(12), s.Grow(1))
					ui.Button("Mở trang tải").Style(s.Padding(3, 8)).OnClick(func() {
						openReleasePage(coord, updateSig.Peek().ReleaseURL)
					})
				})
			})
		})

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8), s.Wrap(true)).Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
				ui.Button("Kiểm tra ngay").Disabled(func() bool {
					st := updateSig.Get()
					return updateActionBusy.Get() || uninstallingSig.Get() || st.Checking || st.Staging || st.Applying
				}).OnClick(func() {
					if updateActionBusy.Peek() || uninstallingSig.Peek() {
						return
					}
					updateActionBusy.Set(true)
					go func() {
						res, err := coord.CheckForUpdates(context.Background())
						c.Post(func() {
							if !isAlive() {
								return
							}
							updateActionBusy.Set(false)
							switch {
							case err != nil:
								c.AddToast(ui.Toast{Title: "Kiểm tra cập nhật thất bại", Description: err.Error(), Type: "error"})
							case res.ServerUpdateAvailable:
								c.Toast("Có bản cập nhật mới " + res.LatestServerVersion)
							case res.LauncherUpdateAvailable:
								c.Toast(fmt.Sprintf("Có phiên bản %s %s mới", brand.Current().LauncherName, res.LatestLauncherVersion))
							default:
								c.Toast("Đang dùng bản mới nhất")
							}
						})
					}()
				})

				ui.Button("Cài từ tệp (.zip / .exe)...").Disabled(func() bool {
					st := updateSig.Get()
					return updateActionBusy.Get() || uninstallingSig.Get() || st.Staging || st.Applying
				}).OnClick(func() {
					if updateActionBusy.Peek() || uninstallingSig.Peek() || dialogs.PickFile == nil {
						return
					}
					p := dialogs.PickFile("Chọn gói cập nhật "+brand.Current().AppName, []string{"zip", "exe"})
					if strings.TrimSpace(p) == "" {
						return
					}
					updateActionBusy.Set(true)
					go func() {
						staged, err := coord.StageLocalUpdate(context.Background(), p)
						c.Post(func() {
							if !isAlive() {
								return
							}
							if err != nil {
								updateActionBusy.Set(false)
								c.AddToast(ui.Toast{Title: "Gói cập nhật không hợp lệ", Description: err.Error(), Type: "error"})
								return
							}
							ver := valueOr(updater.NormalizeVersion(staged.Version), staged.Version)
							title := fmt.Sprintf("Cài đặt %s %s", brand.Current().AppName, ver)
							msg := fmt.Sprintf("Cài đặt %s %s từ tệp đã chọn?", brand.Current().AppName, ver)
							detail := fmt.Sprintf(
								"Phiên bản: %s\nLược đồ CSDL: %s\n\nLauncher sẽ tự động sao lưu an toàn trước khi nâng cấp và tự hoàn tác nếu gặp lỗi.",
								ver,
								valueOr(staged.SchemaVersion, "—"),
							)
							if !confirmAction(dialogs, title, msg, detail, "Cập nhật ngay") {
								updateActionBusy.Set(false)
								return
							}
							go func() {
								_, applyErr := coord.ApplyStagedUpdate(context.Background(), staged)
								c.Post(func() {
									if !isAlive() {
										return
									}
									updateActionBusy.Set(false)
									if applyErr != nil {
										c.AddToast(ui.Toast{Title: "Cập nhật thất bại", Description: applyErr.Error(), Type: "error"})
									} else {
										c.Toast(fmt.Sprintf("Đã cập nhật %s thành công", brand.Current().AppName))
									}
								})
							}()
						})
					}()
				})
			})

			ui.PrimaryButton("Cập nhật ngay").Style(wizardBtnShadow).Disabled(func() bool {
				st := updateSig.Get()
				if updateActionBusy.Get() || uninstallingSig.Get() || st.Applying || st.Staging {
					return true
				}
				canApply := st.ServerUpdateAvailable || st.StagedReady ||
					(strings.TrimSpace(st.LatestServerVersion) != "" && !updater.IsReleaseVersion(st.InstalledServerVersion))
				return !canApply
			}).OnClick(func() {
				if uninstallingSig.Peek() || coord.BackupStatus().Restoring {
					return
				}
				confirmAndStartServerUpdate(coord, coord.Snapshot(), updateSig.Peek(), dialogs, updateActionBusy, c, isAlive)
			})
		})

		dashedDivider()
		SettingSwitchRowDisabled("Tự động kiểm tra bản cập nhật mới", "Kiểm tra khi mở Launcher và mỗi 6 giờ khi có Internet.", autoCheck, uninstallingSig, "")
		const neverMidShift = "Không bao giờ tự ngắt máy chủ khi đang chạy giữa ca bán hàng."
		ui.Show(func() bool { return runsInAgent(cfgSig.Get()) }, func() {
			SettingSwitchRowDisabled("Tự cài lúc 3–5 giờ sáng khi không có ca đang mở", neverMidShift, autoApply, uninstallingSig, "")
		}, func() {
			SettingSwitchRowDisabled("Tự tải sẵn & cài đặt khi khởi động Launcher", neverMidShift, autoApply, uninstallingSig, "")
		})
	})
}

func serviceModeCancelToast(err error) (string, bool) {
	if errors.Is(err, winservice.ErrElevationCancelled) {
		return "Đã hủy yêu cầu quyền Quản trị", true
	}
	return "", false
}

func settingsServiceModeSection(
	coord *app.Coordinator,
	backupSig *ui.Signal[app.BackupStatus],
	updateSig *ui.Signal[app.UpdateStatus],
	uninstallingSig *ui.Signal[bool],
	switchingDir *ui.Signal[bool],
	serviceModeSig *ui.Signal[app.ServiceModeStatus],
	dialogs DialogHooks,
	c *ui.Context,
	isAlive func() bool,
) {
	actionBusy := ui.NewSignal(false)
	appName := brand.Current().AppName

	busy := func() bool {
		st := serviceModeSig.Get()
		bs := backupSig.Get()
		us := updateSig.Get()
		return actionBusy.Get() ||
			st.Switching ||
			uninstallingSig.Get() ||
			switchingDir.Get() ||
			bs.Restoring ||
			bs.Job != "" ||
			us.Applying ||
			us.Staging
	}
	isBusyPeek := func() bool {
		st := serviceModeSig.Peek()
		bs := backupSig.Peek()
		us := updateSig.Peek()
		return actionBusy.Peek() ||
			st.Switching ||
			uninstallingSig.Peek() ||
			switchingDir.Peek() ||
			bs.Restoring ||
			bs.Job != "" ||
			us.Applying ||
			us.Staging
	}
	controlsDisabled := func() bool {
		return busy() || !serviceModeSig.Get().Supported
	}
	disableDisabled := func() bool {
		st := serviceModeSig.Get()
		return busy() || (!st.Supported && !st.Drifted)
	}

	runOp := func(op func(context.Context) error, allowUnsupported bool, okMsg, failTitle string) {
		if isBusyPeek() || (!allowUnsupported && !serviceModeSig.Peek().Supported) {
			return
		}
		actionBusy.Set(true)
		go func() {
			err := op(context.Background())
			c.Post(func() {
				if !isAlive() {
					return
				}
				actionBusy.Set(false)
				if err == nil {
					if okMsg != "" {
						c.Toast(okMsg)
					}
					return
				}
				if msg, isCancel := serviceModeCancelToast(err); isCancel {
					c.Toast(msg)
					return
				}
				c.AddToast(ui.Toast{Title: failTitle, Description: config.RedactSecrets(err.Error()), Type: "error"})
			})
		}()
	}

	onEnable := func(reregister bool) {
		if isBusyPeek() || !serviceModeSig.Peek().Supported {
			return
		}
		title := "Bật chế độ Windows Service"
		msg := fmt.Sprintf("Chuyển %s sang chế độ Windows Service?", appName)
		action := "Bật Windows Service"
		if reregister {
			title = "Đăng ký lại Windows Service"
			msg = fmt.Sprintf("Đăng ký lại Windows Service cho thư mục dữ liệu %s hiện tại?", appName)
			action = "Đăng ký lại"
		}
		detail := fmt.Sprintf("PostgreSQL và %s Server sẽ tạm dừng vài giây để đăng ký với Windows Service Control Manager (SCM). Windows sẽ yêu cầu quyền Quản trị (UAC).", appName)
		if !confirmAction(dialogs, title, msg, detail, action) {
			return
		}
		runOp(coord.EnableServiceMode, false, "Đã bật chế độ Windows Service", "Không thể bật chế độ Windows Service")
	}

	onDisable := func(actionLabel string) {
		st := serviceModeSig.Peek()
		if isBusyPeek() || (!st.Supported && !st.Drifted) {
			return
		}
		title := "Tắt chế độ Windows Service"
		msg := fmt.Sprintf("Gỡ Windows Service và quay về chế độ chạy thường cho %s?", appName)
		detail := fmt.Sprintf("Dịch vụ Windows sẽ dừng và được gỡ khỏi Windows SCM (có thể yêu cầu quyền Quản trị UAC). Toàn bộ dữ liệu %s vẫn được giữ nguyên.", appName)
		if !st.Supported {
			msg = fmt.Sprintf("Tắt cấu hình chế độ Windows Service và quay về chế độ chạy thường cho %s?", appName)
			detail = fmt.Sprintf("Cấu hình chế độ Windows Service sẽ được xóa khỏi tệp cấu hình để chạy bình thường trên máy này. Toàn bộ dữ liệu %s vẫn được giữ nguyên.", appName)
		}
		if !confirmAction(dialogs, title, msg, detail, actionLabel) {
			return
		}
		runOp(coord.DisableServiceMode, st.Drifted, "Đã tắt chế độ Windows Service", "Không thể tắt chế độ Windows Service")
	}

	onSyncShim := func() {
		if isBusyPeek() || !serviceModeSig.Peek().Supported {
			return
		}
		title := "Cập nhật Service Host"
		msg := "Đồng bộ tệp Service Host với phiên bản Launcher mới?"
		detail := fmt.Sprintf("PostgreSQL và %s Server sẽ tạm dừng vài giây để cập nhật tệp Service Host, sau đó tự khởi động lại. Windows sẽ yêu cầu quyền Quản trị (UAC).", appName)
		if !confirmAction(dialogs, title, msg, detail, "Cập nhật Service Host") {
			return
		}
		runOp(coord.SyncServiceShim, false, "Đã cập nhật Service Host", "Không thể cập nhật Service Host")
	}

	ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.Padding(4, 0, 0, 0)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12), s.Wrap(true)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
					ui.Text("Chạy ở chế độ Windows Service").Style(s.FontSize(14), s.FontWeight(s.Medium))
					ui.Show(func() bool { return serviceModeSig.Get().Active }, func() {
						ui.Box().Style(
							s.Padding(2, 8),
							s.Radius(6),
							s.BorderWidth(1),
							s.BorderColor(s.Palette.Accent),
							s.Background(s.Palette.Background),
						).Children(func() {
							ui.Text("Windows Service").Style(monoTextStyle, s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Accent), s.NoWrap(true))
						})
					})
				})
				ui.Text(fmt.Sprintf("Tự chạy PostgreSQL và %s trước cả khi đăng nhập Windows.", appName)).Style(mutedTextStyle)
			})

			ui.Show(func() bool { return !serviceModeSig.Get().Drifted }, func() {
				ui.Show(func() bool { return serviceModeSig.Get().Active }, func() {
					ui.Button("Tắt Windows Service").Disabled(controlsDisabled).OnClick(func() {
						onDisable("Tắt Windows Service")
					})
				}, func() {
					ui.PrimaryButton("Bật Windows Service").Disabled(controlsDisabled).OnClick(func() {
						onEnable(false)
					})
				})
			})
		})

		ui.Show(func() bool { return !serviceModeSig.Get().Supported }, func() {
			ui.Text("Chế độ Windows Service chỉ hỗ trợ trên hệ điều hành Windows.").Style(mutedTextStyle, s.FontSize(12))
		})

		ui.Show(func() bool { return serviceModeSig.Get().Active }, func() {
			ui.Column().Style(
				s.Width(s.Fill),
				s.Padding(12),
				s.Radius(8),
				s.Background(s.Palette.Background),
				s.BorderWidth(1),
				s.BorderColor(s.Palette.Border),
				s.Gap(6),
			).Children(func() {
				ui.Text("Dịch vụ đã đăng ký trên Windows SCM:").Style(labelStyle, s.FontSize(12))
				ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Wrap(true)).Children(func() {
					ui.Text(func() string {
						return "PostgreSQL: " + valueOr(serviceModeSig.Get().PostgresServiceName, "—")
					}).Style(monoTextStyle, s.FontSize(12))
					ui.Text(func() string {
						return "Server: " + valueOr(serviceModeSig.Get().ServerServiceName, "—")
					}).Style(monoTextStyle, s.FontSize(12))
					ui.Text(func() string {
						return "Dịch vụ nền: " + valueOr(serviceModeSig.Get().AgentServiceName, "—")
					}).Style(monoTextStyle, s.FontSize(12))
				})
				ui.Text("Windows SCM tự khởi động cùng máy và tự khôi phục khi gặp sự cố.").Style(mutedTextStyle, s.FontSize(12))
			})
		})

		ui.Show(func() bool {
			st := serviceModeSig.Get()
			return st.Active && st.ShimOutdated && !st.AgentMissing
		}, func() {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Padding(10, 12),
				s.Radius(8),
				s.Background(s.Palette.Background),
				s.BorderWidth(1),
				s.BorderColor(s.Palette.Accent),
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
				s.Gap(12),
				s.Wrap(true),
			).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Text("Có bản Service Host mới hơn").Style(s.FontSize(13), s.FontWeight(s.Semibold))
					ui.Text("Đồng bộ tệp Service Host với phiên bản Launcher hiện tại.").Style(mutedTextStyle, s.FontSize(12))
				})
				ui.Button("Cập nhật Service Host").Disabled(controlsDisabled).OnClick(onSyncShim)
			})
		})

		ui.Show(func() bool {
			st := serviceModeSig.Get()
			return st.Active && st.AgentMissing
		}, func() {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Padding(10, 12),
				s.Radius(8),
				s.Background(s.Palette.Background),
				s.BorderWidth(1),
				s.BorderColor(s.Palette.Accent),
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
				s.Gap(12),
				s.Wrap(true),
			).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Text("Chưa có dịch vụ nền").Style(s.FontSize(13), s.FontWeight(s.Semibold))
					ui.Text("Cập nhật để Internet, sao lưu và cập nhật chạy cả khi chưa đăng nhập Windows.").Style(mutedTextStyle, s.FontSize(12))
				})
				ui.Button("Cập nhật dịch vụ").Disabled(controlsDisabled).OnClick(onSyncShim)
			})
		})

		ui.Show(func() bool { return serviceModeSig.Get().Drifted }, func() {
			ui.Column().Style(
				s.Width(s.Fill),
				s.Padding(12),
				s.Radius(8),
				s.Background(s.Palette.Background),
				s.BorderWidth(1),
				s.BorderColor(warningTextColor),
				s.Gap(8),
			).Children(func() {
				ui.Text("Cảnh báo đồng bộ Windows Service").Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(warningTextColor))
				ui.Text(func() string {
					return valueOr(serviceModeSig.Get().DriftReason, "Chế độ Windows Service chưa được đăng ký trên máy này (đang chạy tạm chế độ thường).")
				}).Style(s.FontSize(12), s.TextColor(warningTextColor))
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true)).Children(func() {
					ui.PrimaryButton("Đăng ký lại").Disabled(controlsDisabled).OnClick(func() {
						onEnable(true)
					})
					ui.Button("Tắt chế độ Service").Disabled(disableDisabled).OnClick(func() {
						onDisable("Tắt chế độ Service")
					})
				})
			})
		})

		ui.Show(func() bool { return serviceModeSig.Get().Switching || actionBusy.Get() }, func() {
			ui.Text("Đang chuyển đổi chế độ Windows Service...").Style(mutedTextStyle, s.FontSize(12))
		})

		FieldError(func() string {
			st := serviceModeSig.Get()
			if st.Switching || actionBusy.Get() {
				return ""
			}
			return st.LastError
		})
	})
}

func matchesUninstallConfirm(raw string) bool {
	s := strings.ToUpper(strings.TrimSpace(raw))
	return s == "XOA" || s == "XÓA"
}

func settingsUninstallCard(
	coord *app.Coordinator,
	layoutSig *ui.Signal[workspace.Layout],
	backupSig *ui.Signal[app.BackupStatus],
	updateSig *ui.Signal[app.UpdateStatus],
	uninstallingSig *ui.Signal[bool],
	serviceModeSig *ui.Signal[app.ServiceModeStatus],
	dialogs DialogHooks,
	c *ui.Context,
	isAlive func() bool,
) {
	deleteAllData := ui.NewSignal(false)
	confirmText := ui.NewSignal("")
	uninstalling := ui.NewSignal(false)
	uninstallErr := ui.NewSignal("")
	isUninstalling := func() bool { return uninstalling.Get() || uninstallingSig.Get() }

	ui.Watch(func() bool { return deleteAllData.Get() }, func(checked, _ bool) {
		uninstallErr.Set("")
		if !checked {
			confirmText.Set("")
		}
	})

	Card(func() {
		appName := brand.Current().AppName
		ui.Text("Gỡ cài đặt " + appName).Style(sectionHeadStyle)
		ui.Text("Dừng toàn bộ dịch vụ, tắt tự khởi động cùng Windows, gỡ quy tắc tường lửa (nếu có), dọn bộ cài chạy và tự xóa tệp Launcher sau khi thoát.").Style(mutedTextStyle)

		ui.Checkbox(deleteAllData, "Xóa toàn bộ dữ liệu (CSDL, ảnh, bản sao lưu và cấu hình)").Disabled(isUninstalling)

		ui.Column().Style(
			s.Width(s.Fill),
			s.Padding(12),
			s.Radius(8),
			s.Background(s.Palette.Background),
			s.BorderWidth(1),
			s.Dynamic(func() s.Attr {
				if deleteAllData.Get() {
					return s.BorderColor(s.Palette.Danger)
				}
				return s.BorderColor(s.Palette.Border)
			}),
			s.Gap(6),
		).Children(func() {
			ui.Text(func() string {
				if deleteAllData.Get() {
					return "Cảnh báo: Xóa vĩnh viễn toàn bộ dữ liệu"
				}
				return "Giữ lại dữ liệu quán"
			}).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.Dynamic(func() s.Attr {
				if deleteAllData.Get() {
					return s.TextColor(s.Palette.Danger)
				}
				return s.TextColor(s.Palette.Text)
			}))

			ui.Text(func() string {
				root := valueOr(layoutSig.Get().Root, "—")
				if deleteAllData.Get() {
					return fmt.Sprintf("Toàn bộ CSDL, ảnh sản phẩm, bản sao lưu (.opbak) và cấu hình trong %s sẽ bị xóa vĩnh viễn và không thể khôi phục.", root)
				}
				return fmt.Sprintf("CSDL (pgdata), ảnh (media), bản sao lưu (backups), launcher.json và .env tại %s sẽ được giữ nguyên. Chỉ xóa bộ cài chạy (PostgreSQL 18, %s Server) và nhật ký.", root, appName)
			}).Style(mutedTextStyle, s.FontSize(12))

			ui.Show(deleteAllData.Get, func() {
				ui.Column().Style(s.Width(260), s.Gap(4), s.Padding(4, 0, 0, 0)).Children(func() {
					ui.Text("Nhập XOA để xác nhận xóa toàn bộ dữ liệu").Style(labelStyle)
					ui.TextInput(confirmText).Placeholder("XOA").Label("Xác nhận xóa dữ liệu").Disabled(isUninstalling).Style(s.Width(s.Fill))
				})
			})
		})

		FieldError(uninstallErr.Get)

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
			ui.Show(isUninstalling, func() {
				ui.Text("Đang gỡ cài đặt...").Style(mutedTextStyle, s.FontSize(12))
			})
			ui.Box().Style(s.Grow(1))
			ui.Button(func() string {
				if deleteAllData.Get() {
					return "Xóa toàn bộ và gỡ cài đặt"
				}
				return "Gỡ cài đặt"
			}).Style(s.TextColor(s.Palette.Danger)).Disabled(func() bool {
				if isUninstalling() {
					return true
				}
				bs := backupSig.Get()
				if bs.Job != "" || bs.Restoring {
					return true
				}
				us := updateSig.Get()
				if us.Applying || us.Staging {
					return true
				}
				if serviceModeSig.Get().Switching {
					return true
				}
				if deleteAllData.Get() && !matchesUninstallConfirm(confirmText.Get()) {
					return true
				}
				return false
			}).OnClick(func() {
				if uninstalling.Peek() || uninstallingSig.Peek() {
					return
				}
				bs := backupSig.Peek()
				if bs.Job != "" || bs.Restoring {
					return
				}
				us := updateSig.Peek()
				if us.Applying || us.Staging {
					return
				}
				if serviceModeSig.Peek().Switching {
					return
				}
				delAll := deleteAllData.Peek()
				if delAll && !matchesUninstallConfirm(confirmText.Peek()) {
					return
				}
				root := valueOr(coord.Layout().Root, "—")
				title := "Gỡ cài đặt " + appName
				msg := fmt.Sprintf("Gỡ cài đặt %s khỏi máy tính này?", appName)
				detail := fmt.Sprintf("Dịch vụ sẽ dừng, bộ cài chạy sẽ được xóa và tệp Launcher sẽ tự xóa sau khi thoát.\n\nDữ liệu quán tại %s vẫn được giữ lại.", root)
				action := "Gỡ cài đặt"
				if delAll {
					title = "Xóa toàn bộ dữ liệu và gỡ cài đặt"
					msg = fmt.Sprintf("Xóa vĩnh viễn toàn bộ dữ liệu và gỡ cài đặt %s?", appName)
					detail = fmt.Sprintf("Hành động này không thể hoàn tác. Toàn bộ CSDL, ảnh, bản sao lưu (.opbak) và cấu hình trong %s sẽ bị xóa sạch, sau đó tệp Launcher sẽ tự xóa.", root)
					action = "Xóa toàn bộ và gỡ cài đặt"
				}
				if !confirmAction(dialogs, title, msg, detail, action) {
					return
				}

				uninstallErr.Set("")
				uninstalling.Set(true)
				go func() {
					_, err := coord.Uninstall(context.Background(), uninstall.Options{DeleteAllData: delAll})
					c.Post(func() {
						if !isAlive() {
							return
						}
						if err != nil {
							uninstalling.Set(false)
							uninstallErr.Set(err.Error())
							c.AddToast(ui.Toast{Title: "Gỡ cài đặt thất bại", Description: err.Error(), Type: "error"})
						}
					})
				}()
			})
		})
	})
}

// waitingForShiftText is shown while an open Shift holds the night install back.
func waitingForShiftText(st app.UpdateStatus) string {
	ver := strings.TrimPrefix(updater.NormalizeVersion(st.StagedVersion), "v")
	return fmt.Sprintf("Bản %s đã sẵn sàng, đang chờ đóng ca.", valueOr(ver, "mới"))
}
