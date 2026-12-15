package launcherui

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/app"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/sysnet"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func lanIPOptions(adapters []sysnet.LANAdapter, current string) []string {
	out := make([]string, 0, len(adapters)+1)
	for _, a := range adapters {
		if a.IP == "" || slices.Contains(out, a.IP) {
			continue
		}
		out = append(out, a.IP)
	}
	current = strings.TrimSpace(current)
	if current != "" && !slices.Contains(out, current) {
		out = append([]string{current}, out...)
	}
	return out
}

func LANView(coord *app.Coordinator, cfgSig *ui.Signal[config.Config]) {
	c := ui.Current()
	fwOpen := ui.NewSignal(false)
	qrBitmap := ui.NewSignal[*ui.Bitmap](nil)
	alive := true
	ui.OnCleanup(func() { alive = false })

	refreshFW := func() {
		go func() {
			ok := coord.FirewallStatus(context.Background())
			c.Post(func() {
				if alive {
					fwOpen.Set(ok)
				}
			})
		}()
	}
	refreshFW()

	lanURL := ui.NewMemo(func() string {
		return config.StaffLANURL(cfgSig.Get())
	})

	ui.WatchFunc(func() string {
		return lanURL.Get()
	}, func(u, _ string) {
		if u == "" {
			qrBitmap.Set(nil)
			return
		}
		pngBytes, err := sysnet.GenerateLocalAccessQR(u, 220)
		if err != nil {
			qrBitmap.Set(nil)
			return
		}
		bmp, err := ui.DecodeBitmap(pngBytes)
		if err != nil {
			qrBitmap.Set(nil)
			return
		}
		qrBitmap.Set(bmp.Pixelated())
	}, func(a, b string) bool { return a == b })

	curCfg := cfgSig.Peek()
	initAdapters, _ := sysnet.DiscoverLANIPs()
	initIPs := lanIPOptions(initAdapters, curCfg.Server.LANIP)
	initIP := strings.TrimSpace(curCfg.Server.LANIP)
	if initIP == "" && len(initIPs) > 0 {
		initIP = initIPs[0]
	}
	ipOpts := ui.NewSignalFunc(initIPs, slices.Equal)
	selectedIP := ui.NewSignal(initIP)
	lanErr := ui.NewSignal("")
	saving := ui.NewSignal(false)

	refreshAdapters := func() {
		go func() {
			adapters, _ := sysnet.DiscoverLANIPs()
			c.Post(func() {
				if !alive {
					return
				}
				ips := lanIPOptions(adapters, cfgSig.Peek().Server.LANIP)
				ipOpts.Set(ips)
				if selectedIP.Peek() == "" && len(ips) > 0 {
					selectedIP.Set(ips[0])
				}
			})
		}()
	}

	applyLANIP := func() {
		if saving.Peek() {
			return
		}
		ip := strings.TrimSpace(selectedIP.Peek())
		if ip == "" {
			lanErr.Set("Hãy chọn một địa chỉ IP mạng LAN trước khi lưu.")
			return
		}
		lanErr.Set("")
		saving.Set(true)
		next := cfgSig.Peek()
		next.Server.LANIP = ip
		go func() {
			err := coord.ApplySettings(context.Background(), next, false)
			c.Post(func() {
				if !alive {
					return
				}
				saving.Set(false)
				if err != nil {
					c.AddToast(ui.Toast{Title: "Lưu địa chỉ LAN thất bại", Description: err.Error(), Type: "error"})
					return
				}
				c.Toast("Đã lưu địa chỉ mạng LAN")
			})
		}()
	}

	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(24), s.Gap(16)).Children(func() {
			ui.Column().Style(s.Gap(2)).Children(func() {
				ui.Text("Mạng LAN & Mã QR truy cập").Style(pageTitleStyle)
				ui.Text("Quét mã trên điện thoại hoặc máy tính bảng nhân viên trong cùng Wi-Fi nội bộ quán.").Style(mutedTextStyle)
			})

			Card(func() {
				ui.Show(func() bool { return lanURL.Get() != "" }, func() {
					ui.Row().Style(s.Gap(24), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
						ui.Show(func() bool { return qrBitmap.Get() != nil }, func() {
							ui.Box().Style(s.Padding(10), s.Radius(10), s.Background(s.Hex("#FFFFFF")), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
								ui.Dynamic(func() {
									if bmp := qrBitmap.Get(); bmp != nil {
										ui.Image(bmp).Fit(ui.Contain).Style(s.Width(180), s.Height(180))
									}
								})
							})
						})
						ui.Column().Style(s.Grow(1), s.Gap(10)).Children(func() {
							ui.Text("Địa chỉ Open POS nội bộ").Style(sectionHeadStyle)
							ui.Text(lanURL).Style(monoTextStyle, s.FontSize(16), s.FontWeight(s.Semibold))
							ui.Text("Mã QR chỉ chứa địa chỉ LAN và không kèm mật khẩu. Nhân viên vẫn phải đăng nhập bằng mã PIN cá nhân.").Style(mutedTextStyle)
							ui.Row().Style(s.Gap(8)).Children(func() {
								ui.PrimaryButton("Sao chép URL").OnClick(func() {
									if coord.Hooks().CopyText != nil {
										coord.Hooks().CopyText(lanURL.Peek())
										c.Toast("Đã sao chép URL mạng LAN")
									}
								})
								ui.Button("Mở trên trình duyệt").OnClick(func() {
									if coord.Hooks().OpenExternal != nil {
										_ = coord.Hooks().OpenExternal(lanURL.Peek())
									}
								})
							})
						})
					})
				}, func() {
					ui.Text("Truy cập mạng LAN đang tắt hoặc chưa chọn địa chỉ IP. Hãy bật trong mục Cài đặt.").Style(mutedTextStyle)
				})
			})

			Card(func() {
				ui.Text("Bộ chuyển mạng & địa chỉ LAN").Style(sectionHeadStyle)
				ui.Text("Chọn địa chỉ IP của card mạng Wi-Fi hoặc Ethernet dùng chung với thiết bị nhân viên.").Style(mutedTextStyle)
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Select(selectedIP, ipOpts).Label("Bộ chuyển mạng / IP LAN").Style(s.Grow(1))
					ui.Button("Làm mới").OnClick(refreshAdapters)
					ui.Button("Lưu địa chỉ LAN").Disabled(saving).OnClick(applyLANIP)
				})
				FieldError(lanErr.Get)
			})

			Card(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
						ui.Icon(IconShield)
						ui.Column().Style(s.Gap(2)).Children(func() {
							ui.Text("Windows Firewall").Style(sectionHeadStyle)
							ui.Text(func() string {
								port := cfgSig.Get().Server.Port
								if fwOpen.Get() {
									return fmt.Sprintf("Đã mở cổng TCP %d cho mạng Private nội bộ.", port)
								}
								return fmt.Sprintf("Chưa thấy rule cho cổng TCP %d — thiết bị khác có thể không truy cập được.", port)
							}).Style(mutedTextStyle)
						})
					})
					ui.Row().Style(s.Gap(8)).Children(func() {
						ui.Button("Kiểm tra lại").OnClick(refreshFW)
						ui.Button("Mở cổng Firewall").OnClick(func() {
							go func() {
								err := coord.OpenFirewall()
								c.Post(func() {
									if !alive {
										return
									}
									if err != nil {
										c.AddToast(ui.Toast{Title: "Không mở được Firewall", Description: err.Error(), Type: "error"})
									} else {
										c.Toast("Đã gửi yêu cầu mở cổng Firewall")
										refreshFW()
									}
								})
							}()
						})
					})
				})
			})
		})
	})
}
