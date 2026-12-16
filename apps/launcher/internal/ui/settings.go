package launcherui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/app"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/brand"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/sysnet"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type settingsWatchKey struct {
	openAtLogin bool
	autoStart   bool
	minToTray   bool
	autoRestart bool
	theme       int
}

func SettingsView(coord *app.Coordinator, cfgSig *ui.Signal[config.Config], layoutSig *ui.Signal[workspace.Layout], dialogs DialogHooks, openBackup func()) {
	c := ui.Current()
	cur := cfgSig.Peek()
	alive := true
	ui.OnCleanup(func() { alive = false })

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

	// L3 preview switches (disabled in L1, schema already persisted in launcher.json).
	l3AutoUpdate := ui.NewSignal(cur.Update.AutoCheck)
	l3WinService := ui.NewSignal(cur.ServiceMode.Enabled)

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
		open, auto, tray, crashRestart := openAtLogin.Peek(), autoStart.Peek(), minToTray.Peek(), autoRestart.Peek()
		theme := indexToTheme(themeIdx.Peek())
		runSave(coord.Layout().Root, false, func(next *config.Config) {
			next.Behavior.OpenAtLogin = open
			next.Behavior.AutoStartServices = auto
			next.Behavior.MinimizeToTrayOnClose = tray
			next.Behavior.AutoRestartOnCrash = crashRestart
			next.UI.Theme = theme
		})
	}

	saveNetwork := func(restart bool) {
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
				SettingSwitchRow("Khởi động Launcher cùng Windows", "Tự chạy ngầm dưới khay hệ thống khi mở máy tính quán.", openAtLogin, false, "")
				SettingSwitchRow(fmt.Sprintf("Tự bật PostgreSQL & %s khi mở Launcher", brand.Current().AppName), "Mở máy lên là sẵn sàng bán hàng ngay không cần bấm tay.", autoStart, false, "")
				SettingSwitchRow("Thu gọn xuống khay hệ thống khi bấm đóng (X)", "Tránh nhân viên lỡ tay tắt nhầm máy chủ POS giữa ca.", minToTray, false, "")
				SettingSwitchRow(fmt.Sprintf("Tự khởi động lại %s Server khi gặp sự cố", brand.Current().AppName), "Tự thử bật lại tối đa 3 lần trong 2 phút và gửi thông báo nếu lỗi tiếp diễn.", autoRestart, false, "")
			})

			Card(func() {
				ui.Text("Mạng & Cổng kết nối").Style(sectionHeadStyle)
				SettingSwitchRow("Cho phép truy cập qua mạng LAN", "Lắng nghe trên 0.0.0.0 và kích hoạt mã QR nội bộ cho thiết bị nhân viên.", lanEnabled, false, "")
				ui.Row().Style(s.Gap(12), s.Width(s.Fill)).Children(func() {
					ui.Column().Style(s.Width(160), s.Gap(4)).Children(func() {
						portLabel := "Cổng " + brand.Current().AppName
						ui.Text(portLabel).Style(labelStyle)
						ui.TextInput(serverPortStr).Label(portLabel).Style(s.Width(s.Fill))
					})
					ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
						ui.Text("IP LAN (STAFF_LAN_URL)").Style(labelStyle)
						ui.SelectNamed(lanIP, ipOpts, func(ip string) string {
							return lanAdapterLabel(adapters, ip)
						}).Label("IP LAN").Style(s.Width(s.Fill))
					})
				})
				ui.Collapsible("Nâng cao (Cổng PostgreSQL)", advancedNet, func() {
					ui.Column().Style(s.Width(180), s.Gap(4), s.Padding(8, 0)).Children(func() {
						ui.Text("Cổng PostgreSQL (localhost)").Style(labelStyle)
						ui.TextInput(pgPortStr).Label("Cổng PostgreSQL").Style(s.Width(s.Fill))
					})
				})
				FieldError(netErr.Get)
				ui.Row().Style(s.Gap(8), s.Justify(s.End), s.Width(s.Fill)).Children(func() {
					ui.Button("Lưu cấu hình mạng").OnClick(func() { saveNetwork(false) })
					ui.PrimaryButton("Lưu & Khởi động lại dịch vụ").OnClick(func() { saveNetwork(true) })
				})
			})

			Card(func() {
				ui.Text("Giao diện & Thư mục dữ liệu").Style(sectionHeadStyle)
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
					ui.Text("Chế độ màu").Style(labelStyle)
					ui.Segmented(themeIdx, "Hệ thống", "Sáng", "Tối").Label("Chế độ màu")
				})
				ui.Column().Style(s.Gap(4), s.Width(s.Fill)).Children(func() {
					ui.Text("Thư mục dữ liệu đang dùng").Style(labelStyle)
					ui.Text(func() string { return layoutSig.Get().Root }).Style(monoTextStyle)
					ui.Row().Style(s.Gap(8), s.Padding(4, 0)).Children(func() {
						ui.Button("Mở thư mục").OnClick(func() {
							if coord.Hooks().OpenPath != nil {
								_ = coord.Hooks().OpenPath(coord.Layout().Root)
							}
						})
						ui.Button("Chuyển thư mục dữ liệu...").Disabled(switchingDir).OnClick(func() {
							if switchingDir.Peek() || dialogs.PickDir == nil {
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

			Card(func() {
				ui.Text("Vận hành nâng cao").Style(sectionHeadStyle)
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12), s.Padding(6, 0)).Children(func() {
					ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
						ui.Text("Sao lưu tự động (DB + Media)").Style(s.FontSize(14), s.FontWeight(s.Medium))
						ui.Text("Lịch tự động, đích phụ và khôi phục nằm ở tab Sao lưu.").Style(mutedTextStyle)
					})
					ui.Button("Mở tab Sao lưu").OnClick(func() {
						if openBackup != nil {
							openBackup()
						}
					})
				})
				ui.Text("Các tùy chọn dưới đây sẽ được kích hoạt ở Chặng L3.").Style(mutedTextStyle)
				SettingSwitchRow("Tự động kiểm tra & cập nhật "+brand.Current().AppName, "Tải bản mới từ GitHub Releases kèm sao lưu và tự hoàn tác khi lỗi.", l3AutoUpdate, true, "Chặng L3")
				SettingSwitchRow("Chạy ở chế độ Windows Service", fmt.Sprintf("Tự chạy PostgreSQL và %s trước cả khi đăng nhập Windows.", brand.Current().AppName), l3WinService, true, "Chặng L3")
			})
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
