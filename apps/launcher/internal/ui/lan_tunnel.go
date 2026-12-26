package launcherui

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/app"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/sysnet"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/tunnel"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func tunnelStateText(st app.TunnelStatus) string {
	switch st.State {
	case tunnel.StateDownloading:
		if st.Total > 0 {
			return fmt.Sprintf("Đang tải cloudflared (%d%%)", st.Downloaded*100/st.Total)
		}
		return "Đang tải cloudflared"
	case tunnel.StateConnecting:
		return strings.TrimSpace("Đang kết nối... " + st.Message)
	case tunnel.StateOnline:
		if st.Temporary {
			return "Đã kết nối · địa chỉ tạm"
		}
		return "Đã kết nối · tên miền cố định"
	case tunnel.StateError:
		return st.Message
	default:
		return "Đang tắt"
	}
}

// tunnelSwitch shows a saved setting. onUser runs only for the user's own
// clicks, never when the switch follows the config.
func tunnelSwitch(title string, desc func() string, saved func() bool, busy *ui.Signal[bool], onUser func(on bool, revert func())) {
	sig := ui.NewSignal(ui.Untrack(saved))
	ui.Watch(saved, func(now, _ bool) { sig.Set(now) })
	ui.Watch(sig.Get, func(now, _ bool) {
		if now != ui.Untrack(saved) {
			onUser(now, func() { sig.Set(ui.Untrack(saved)) })
		}
	})
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12), s.Padding(6, 0)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
			ui.Text(title).Style(s.FontSize(14), s.FontWeight(s.Medium))
			ui.Text(desc).Style(mutedTextStyle)
		})
		ui.Switch(sig, "").Label(title).Disabled(busy)
	})
}

// tunnelCoordinator is what the Internet access card asks of the Coordinator.
type tunnelCoordinator interface {
	Hooks() app.HostHooks
	SetTunnelEnabled(ctx context.Context, on bool) error
	SetTunnelExposeStaff(ctx context.Context, on bool) error
	SaveTunnelCredentials(ctx context.Context, token, hostname string) error
	ClearTunnelCredentials(ctx context.Context) error
	StopAgent(ctx context.Context) error
}

func tunnelCard(coord tunnelCoordinator, cfgSig *ui.Signal[config.Config], tunnelSig *ui.Signal[app.TunnelStatus], dialogs DialogHooks) {
	c := ui.Current()
	alive := true
	ui.OnCleanup(func() { alive = false })

	busy := ui.NewSignal(false)
	editing := ui.NewSignal(false)
	showQR := ui.NewSignal(false)
	token := ui.NewSignal("")
	hostname := ui.NewSignal(cfgSig.Peek().Tunnel.Hostname)
	formErr := ui.NewSignal("")
	// unconfirmed: access was turned off but the agent has not said it closed.
	unconfirmed := ui.NewSignal(false)

	// run executes op off the UI thread, then done on it.
	run := func(op func() error, done func(error)) {
		busy.Set(true)
		go func() {
			err := op()
			c.Post(func() {
				if !alive {
					return
				}
				busy.Set(false)
				unconfirmed.Set(errors.Is(err, app.ErrAgentUnconfirmed))
				done(err)
			})
		}()
	}
	// savedOff: "off" is on disk and only the agent's answer is missing.
	savedOff := func(err error) bool {
		return errors.Is(err, app.ErrAgentUnconfirmed) && !errors.Is(err, app.ErrOffNotSaved)
	}
	failed := func(title string, err error) {
		c.AddToast(ui.Toast{Title: title, Description: config.RedactSecrets(err.Error()), Type: "error"})
	}
	online := func() bool {
		st := tunnelSig.Get()
		return st.State == tunnel.StateOnline && st.PublicURL != ""
	}
	exposed := func() bool { return cfgSig.Get().Tunnel.ExposeStaff }

	Card(func() {
		tunnelSwitch("Truy cập từ Internet",
			func() string {
				const what = "Khách quét QR gọi món bằng 4G, không cần Wi-Fi quán. "
				if runsInAgent(cfgSig.Get()) {
					return what + "Dịch vụ nền giữ kết nối, kể cả khi chưa đăng nhập Windows."
				}
				return what + "Launcher phải đang mở, thu xuống khay cũng được."
			},
			func() bool { return cfgSig.Get().Tunnel.Enabled }, busy,
			func(on bool, revert func()) {
				run(func() error { return coord.SetTunnelEnabled(context.Background(), on) }, func(err error) {
					// Unconfirmed: "off" is saved, so the switch stays off.
					if err != nil && !savedOff(err) {
						revert()
						failed("Chưa đổi được truy cập từ Internet", err)
					}
				})
			})
		ui.Text(func() string { return tunnelStateText(tunnelSig.Get()) }).Style(
			s.FontSize(13), s.FontWeight(s.Semibold), s.Width(s.Fill),
			s.When(func() bool { return tunnelSig.Get().State == tunnel.StateError }, s.TextColor(s.Palette.Danger)),
		)

		ui.Show(unconfirmed.Get, func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(app.ErrAgentUnconfirmed.Error()).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Danger), s.Grow(1), s.MinWidth(0))
				ui.Button("Dừng dịch vụ nền").Disabled(busy).OnClick(func() {
					run(func() error { return coord.StopAgent(context.Background()) }, func(err error) {
						if err != nil {
							unconfirmed.Set(true)
							failed("Không dừng được dịch vụ nền", err)
						}
					})
				})
			})
		})

		ui.Show(online, func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(func() string { return tunnelSig.Get().PublicURL }).Style(monoTextStyle, s.FontSize(14), s.FontWeight(s.Semibold), s.Grow(1), s.MinWidth(0))
				ui.Button("Sao chép").OnClick(func() {
					if copyText := coord.Hooks().CopyText; copyText != nil {
						copyText(tunnelSig.Peek().PublicURL)
						c.Toast("Đã sao chép địa chỉ Internet")
					}
				})
				ui.Button("Mã QR").OnClick(func() { showQR.Set(!showQR.Peek()) })
			})
			ui.Show(func() bool { return tunnelSig.Get().Temporary }, func() {
				ui.Text("Địa chỉ này đổi mỗi lần chạy lại, đừng dùng để in QR dán bàn.").Style(s.FontSize(12), s.TextColor(warningTextColor))
			}, func() {
				ui.Text("Tên miền cố định, dùng được để in QR dán bàn.").Style(mutedTextStyle)
			})
			ui.Show(func() bool { return !exposed() && !tunnelSig.Get().Temporary }, func() {
				ui.Text("Dán địa chỉ này vào ô địa chỉ khi in QR bàn trong POS.").Style(mutedTextStyle)
			})
			ui.Show(showQR.Get, func() {
				ui.DynamicOn(func() string { return tunnelSig.Get().PublicURL }, func(url string) {
					png, err := sysnet.GenerateLocalAccessQR(url, 220)
					if err != nil {
						return
					}
					if bmp, err := ui.DecodeBitmap(png); err == nil {
						ui.Box().Style(s.AlignSelf(s.Start), s.Padding(10), s.Radius(10), s.Background(s.Hex("#FFFFFF"))).Children(func() {
							ui.Image(bmp.Pixelated()).Fit(ui.Contain).Style(s.Width(180), s.Height(180))
						})
					}
				})
			})
		})

		dashedDivider()
		tunnelSwitch("Mở cả trang nhân viên (POS)",
			func() string {
				if exposed() {
					return "Đang mở: ai có địa chỉ đều thấy trang đăng nhập POS."
				}
				return "Đang tắt: người ngoài chỉ vào được trang gọi món."
			},
			exposed, busy,
			func(on bool, revert func()) {
				declined := false
				run(func() error {
					if on && dialogs.Confirm != nil && !dialogs.Confirm(
						"Mở trang nhân viên ra Internet?",
						"Ai có địa chỉ này đều thấy trang đăng nhập. Quản lý nên dùng PIN 8 số.",
						"Khi đăng nhập từ xa, nhân viên phải tự gõ mã. Tắt lại lúc nào cũng được.",
					) {
						declined = true
						return nil
					}
					return coord.SetTunnelExposeStaff(context.Background(), on)
				}, func(err error) {
					switch {
					case declined:
						revert()
					case savedOff(err):
					case errors.Is(err, app.ErrOffNotSaved):
						revert()
						failed("Chưa tắt được trang nhân viên", err)
					case err != nil && !on:
						revert()
						failed("Chưa lưu được cài đặt tắt trang nhân viên", err)
					case err != nil:
						revert()
						failed("Chưa mở được trang nhân viên", err)
					}
				})
			})

		dashedDivider()
		ui.Text("Tên miền cố định").Style(labelStyle)
		ui.Show(func() bool { return (tunnelSig.Get().HasToken || cfgSig.Get().Tunnel.Hostname != "") && !editing.Get() }, func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
					ui.Text(func() string { return valueOr(cfgSig.Get().Tunnel.Hostname, "Chưa có tên miền") }).Style(monoTextStyle)
					ui.Text(func() string {
						if tunnelSig.Get().HasToken {
							return "Token ••••••••"
						}
						return "Chưa có token trên máy này"
					}).Style(mutedTextStyle)
				})
				ui.Button("Thay đổi").Disabled(busy).OnClick(func() {
					token.Set("")
					formErr.Set("")
					hostname.Set(cfgSig.Peek().Tunnel.Hostname)
					editing.Set(true)
				})
				ui.Button("Xóa").Disabled(busy).OnClick(func() {
					deleted := true
					run(func() error {
						if dialogs.Confirm != nil && !dialogs.Confirm("Xóa tên miền cố định?",
							"QR bàn đã in bằng tên miền này sẽ không vào được nữa.",
							"Truy cập từ Internet sẽ tắt. Muốn dùng lại phải dán token.") {
							deleted = false
							return nil
						}
						return coord.ClearTunnelCredentials(context.Background())
					}, func(err error) {
						if err != nil && !savedOff(err) {
							failed("Chưa xóa được token", err)
						} else if deleted {
							hostname.Set("")
							c.Toast("Đã xóa token và tắt truy cập từ Internet")
						}
					})
				})
			})
		}, func() {
			ui.Text("Để trống thì dùng địa chỉ tạm. Muốn địa chỉ không đổi, hãy tạo tunnel trên Cloudflare rồi dán token vào đây.").Style(mutedTextStyle)
			ui.TextInput(token).Placeholder("Token Cloudflare").Password(true).Label("Token Cloudflare").Style(s.Width(s.Fill))
			ui.TextInput(hostname).Placeholder("order.tenquan.vn").Label("Tên miền").Style(s.Width(s.Fill))
			FieldError(formErr.Get)
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.PrimaryButton("Lưu tên miền").Disabled(busy).OnClick(func() {
					formErr.Set("")
					tok, host := token.Peek(), hostname.Peek()
					run(func() error { return coord.SaveTunnelCredentials(context.Background(), tok, host) }, func(err error) {
						if err != nil {
							formErr.Set(config.RedactSecrets(err.Error()))
							return
						}
						token.Set("")
						editing.Set(false)
						c.Toast("Đã lưu tên miền cố định")
					})
				})
				ui.Show(editing.Get, func() {
					ui.Button("Hủy").Disabled(busy).OnClick(func() {
						token.Set("")
						editing.Set(false)
					})
				})
			})
		})
		ui.Text(func() string {
			return fmt.Sprintf("Dịch vụ trên Cloudflare trỏ về http://127.0.0.1:%d", cfgSig.Get().Tunnel.GatewayPort)
		}).Style(monoTextStyle, s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	})
}
