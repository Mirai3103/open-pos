package launcherui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/app"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/brand"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/sysnet"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type firewallCheckState int

const (
	firewallChecking firewallCheckState = iota
	firewallOpen
	firewallClosed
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

func lanAdapterLabel(adapters []sysnet.LANAdapter, ip string) string {
	for _, a := range adapters {
		if a.IP == ip {
			if name := strings.TrimSpace(a.Name); name != "" {
				return name + " — " + a.IP
			}
			return a.IP
		}
	}
	return ip
}

func LANView(coord *app.Coordinator, cfgSig *ui.Signal[config.Config], tunnelSig *ui.Signal[app.TunnelStatus], dialogs DialogHooks) {
	c := ui.Current()
	fwState := ui.NewSignal(firewallChecking)
	qrBitmap := ui.NewSignal[*ui.Bitmap](nil)
	var alive atomic.Bool
	alive.Store(true)
	ui.OnCleanup(func() { alive.Store(false) })

	checkFW := func() {
		go func() {
			ok := coord.FirewallStatus(context.Background())
			c.Post(func() {
				if !alive.Load() {
					return
				}
				if ok {
					fwState.Set(firewallOpen)
				} else {
					fwState.Set(firewallClosed)
				}
			})
		}()
	}
	refreshFW := func() {
		fwState.Set(firewallChecking)
		checkFW()
	}
	// After the elevated netsh call returns, poll briefly until the rule shows
	// up or the recheck times out.
	recheckFW := func() {
		go func() {
			deadline := time.Now().Add(10 * time.Second)
			for {
				if !alive.Load() {
					return
				}
				if coord.FirewallStatus(context.Background()) {
					c.Post(func() {
						if alive.Load() {
							fwState.Set(firewallOpen)
						}
					})
					return
				}
				if time.Now().After(deadline) {
					c.Post(func() {
						if alive.Load() {
							fwState.Set(firewallClosed)
						}
					})
					return
				}
				time.Sleep(400 * time.Millisecond)
			}
		}()
	}
	checkFW()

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
	adaptersSig := ui.NewSignalFunc(initAdapters, slices.Equal)
	ipOpts := ui.NewMemoFunc(func() []string {
		return lanIPOptions(adaptersSig.Get(), cfgSig.Get().Server.LANIP)
	}, slices.Equal)
	initIPs := lanIPOptions(initAdapters, curCfg.Server.LANIP)
	initIP := strings.TrimSpace(curCfg.Server.LANIP)
	if initIP == "" && len(initIPs) > 0 {
		initIP = initIPs[0]
	}
	selectedIP := ui.NewSignal(initIP)
	lanErr := ui.NewSignal("")
	saving := ui.NewSignal(false)

	refreshAdapters := func() {
		go func() {
			adapters, _ := sysnet.DiscoverLANIPs()
			c.Post(func() {
				if !alive.Load() {
					return
				}
				adaptersSig.Set(adapters)
				if selectedIP.Peek() == "" {
					if ips := lanIPOptions(adapters, cfgSig.Peek().Server.LANIP); len(ips) > 0 {
						selectedIP.Set(ips[0])
					}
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
		root := coord.Layout().Root
		cur := coord.Config()
		next := cur
		next.Server.LANIP = ip
		changed := cur.Server.LANIP != ip
		go func() {
			if coord.Layout().Root != root {
				c.Post(func() {
					if alive.Load() {
						saving.Set(false)
					}
				})
				return
			}
			restart := false
			if changed && snapshotBusy(coord.Snapshot()) {
				if dialogs.Confirm == nil || dialogs.Confirm(
					"Thay đổi địa chỉ mạng LAN",
					fmt.Sprintf("%s Server đang chạy và cần khởi động lại để áp dụng địa chỉ LAN mới.", brand.Current().AppName),
					"Dịch vụ sẽ tạm dừng trong giây lát rồi tự khởi động lại.",
				) {
					restart = true
				} else {
					c.Post(func() {
						if alive.Load() {
							saving.Set(false)
						}
					})
					return
				}
			}
			err := coord.ApplySettings(context.Background(), next, restart)
			c.Post(func() {
				if !alive.Load() {
					return
				}
				saving.Set(false)
				if err != nil {
					c.AddToast(ui.Toast{Title: "Lưu địa chỉ LAN thất bại", Description: err.Error(), Type: "error"})
					return
				}
				if restart {
					c.Toast("Đã lưu và khởi động lại dịch vụ")
				} else {
					c.Toast("Đã lưu địa chỉ mạng LAN")
				}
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
							ui.Text(fmt.Sprintf("Địa chỉ %s nội bộ", brand.Current().AppName)).Style(sectionHeadStyle)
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

			tunnelCard(coord, cfgSig, tunnelSig, dialogs)

			Card(func() {
				ui.Text("Bộ chuyển mạng & địa chỉ LAN").Style(sectionHeadStyle)
				ui.Text("Chọn địa chỉ IP của card mạng Wi-Fi hoặc Ethernet dùng chung với thiết bị nhân viên.").Style(mutedTextStyle)
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.SelectNamed(selectedIP, ipOpts, func(ip string) string {
						return lanAdapterLabel(adaptersSig.Get(), ip)
					}).Label("Bộ chuyển mạng / IP LAN").Style(s.Grow(1))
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
								switch fwState.Get() {
								case firewallOpen:
									return fmt.Sprintf("Đã mở cổng TCP %d cho mạng Private nội bộ.", port)
								case firewallClosed:
									return fmt.Sprintf("Chưa thấy rule cho cổng TCP %d — thiết bị khác có thể không truy cập được.", port)
								default:
									return fmt.Sprintf("Đang kiểm tra rule Windows Firewall cho cổng TCP %d...", port)
								}
							}).Style(mutedTextStyle)
						})
					})
					ui.Row().Style(s.Gap(8)).Children(func() {
						ui.Button("Kiểm tra lại").OnClick(refreshFW)
						ui.Button("Mở cổng Firewall").OnClick(func() {
							go func() {
								err := coord.OpenFirewall()
								c.Post(func() {
									if !alive.Load() {
										return
									}
									if err != nil {
										c.AddToast(ui.Toast{Title: "Không mở được Firewall", Description: err.Error(), Type: "error"})
									} else {
										c.Toast("Đã gửi yêu cầu mở cổng Firewall")
										fwState.Set(firewallChecking)
										recheckFW()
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
