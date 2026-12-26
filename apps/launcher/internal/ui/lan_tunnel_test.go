package launcherui

import (
	"context"
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/app"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/tunnel"
	"github.com/egoist/mygo/ui"
)

const (
	temporaryWarning = "Địa chỉ này đổi mỗi lần chạy lại, đừng dùng để in QR dán bàn."
	printHint        = "Dán địa chỉ này vào ô địa chỉ khi in QR bàn trong POS."
	exposeSwitch     = "Mở cả trang nhân viên (POS)"
)

func tunnelRun(st tunnel.RunStatus) app.TunnelStatus { return app.TunnelStatus{RunStatus: st} }

func newTunnelCardTester(t *testing.T, coord *app.Coordinator, st app.TunnelStatus, dialogs DialogHooks) *ui.Tester {
	t.Helper()
	return ui.NewTester(func() {
		c := ui.Current()
		cfgSig := ui.NewSignal(coord.Config())
		tunnelSig := ui.NewSignal(st)
		unsub := coord.Subscribe(func() {
			c.Post(func() {
				cfgSig.Set(coord.Config())
				cur := tunnelSig.Peek()
				cur.HasToken = coord.TunnelStatus().HasToken
				tunnelSig.Set(cur)
			})
		})
		ui.OnCleanup(unsub)
		tunnelCard(coord, cfgSig, tunnelSig, dialogs)
	}, 900, 1200)
}

func eventually(t *testing.T, tt *ui.Tester, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if ok() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("%s; texts=%q", what, tt.Texts())
}

// switchOn finds the switch itself: Tester.Checked stops at the title text.
func switchOn(t *testing.T, tt *ui.Tester, name string) bool {
	t.Helper()
	sw, ok := tt.AccessByRole(ui.RoleSwitch, name)
	if !ok {
		t.Fatalf("no switch %q", name)
	}
	return sw.Checked
}

func TestTunnelStateText(t *testing.T) {
	for want, st := range map[string]tunnel.RunStatus{
		"Đang tắt":                      {State: tunnel.StateOff},
		"Đang tải cloudflared (40%)":    {State: tunnel.StateDownloading, Downloaded: 40, Total: 100},
		"Đang tải cloudflared":          {State: tunnel.StateDownloading, Downloaded: 40, Total: -1},
		"Đang kết nối...":               {State: tunnel.StateConnecting},
		"Đang kết nối... Không có mạng": {State: tunnel.StateConnecting, Message: "Không có mạng"},
		"Đã kết nối · tên miền cố định": {State: tunnel.StateOnline},
		"Đã kết nối · địa chỉ tạm":      {State: tunnel.StateOnline, Temporary: true},
		"Cloudflare từ chối token.":     {State: tunnel.StateError, Message: "Cloudflare từ chối token."},
	} {
		if got := tunnelStateText(tunnelRun(st)); got != want {
			t.Errorf("got %q want %q", got, want)
		}
	}
}

func TestTunnelCard_AddressOnlyWhenOnline(t *testing.T) {
	coord := newConfiguredCoordinator(t)
	online := tunnel.RunStatus{State: tunnel.StateOnline, PublicURL: "https://demo.trycloudflare.com", Temporary: true}

	tt := newTunnelCardTester(t, coord, tunnelRun(online), DialogHooks{})
	for _, want := range []string{online.PublicURL, temporaryWarning, "Sao chép", "Mã QR"} {
		if !tt.HasText(want) {
			t.Errorf("missing %q; texts=%q", want, tt.Texts())
		}
	}
	assertCleanTester(t, tt)

	fixed := online
	fixed.Temporary = false
	if tt := newTunnelCardTester(t, coord, tunnelRun(fixed), DialogHooks{}); tt.HasText(temporaryWarning) || !tt.HasText(printHint) {
		t.Errorf("a fixed address is the one to print; texts=%q", tt.Texts())
	}
	if tt.HasText(printHint) {
		t.Error("must not suggest printing a temporary address")
	}

	off := newTunnelCardTester(t, coord, tunnelRun(tunnel.RunStatus{State: tunnel.StateConnecting}), DialogHooks{})
	if off.HasText("Sao chép") || off.HasText("Mã QR") {
		t.Errorf("no address to copy yet; texts=%q", off.Texts())
	}
	if !off.HasText("Dịch vụ trên Cloudflare trỏ về http://127.0.0.1:8790") {
		t.Errorf("missing gateway hint; texts=%q", off.Texts())
	}
}

func TestTunnelCard_ExposeStaffAsksFirst(t *testing.T) {
	coord := newConfiguredCoordinator(t)
	answers := make(chan bool, 4)
	asked := make(chan string, 4)
	tt := newTunnelCardTester(t, coord, app.TunnelStatus{}, DialogHooks{Confirm: func(title, message, detail string) bool {
		asked <- title + "|" + message + "|" + detail
		return <-answers
	}})

	answers <- false
	if err := tt.Click(exposeSwitch); err != nil {
		t.Fatal(err)
	}
	if text := <-asked; !strings.Contains(text, "Ai có địa chỉ này đều thấy trang đăng nhập. Quản lý nên dùng PIN 8 số.") {
		t.Fatalf("asked %q", text)
	}
	eventually(t, tt, "declining must flip the switch back", func() bool { return !switchOn(t, tt, exposeSwitch) })
	if coord.Config().Tunnel.ExposeStaff {
		t.Fatal("exposed without consent")
	}

	answers <- true
	if err := tt.Click(exposeSwitch); err != nil {
		t.Fatal(err)
	}
	<-asked
	eventually(t, tt, "not exposed", func() bool { return coord.Config().Tunnel.ExposeStaff && switchOn(t, tt, exposeSwitch) })
	eventually(t, tt, "warning text", func() bool {
		return tt.HasText("Đang mở: ai có địa chỉ đều thấy trang đăng nhập POS.")
	})

	if err := tt.Click(exposeSwitch); err != nil {
		t.Fatal(err)
	}
	eventually(t, tt, "not closed", func() bool { return !coord.Config().Tunnel.ExposeStaff })
	if len(asked) != 0 {
		t.Fatal("closing must not ask")
	}
	assertCleanTester(t, tt)
}

func TestTunnelCard_FollowsOutsideChanges(t *testing.T) {
	coord := newConfiguredCoordinator(t)
	tt := newTunnelCardTester(t, coord, app.TunnelStatus{}, DialogHooks{Confirm: func(string, string, string) bool {
		t.Error("a change made elsewhere must not ask again")
		return false
	}})
	if err := coord.SetTunnelExposeStaff(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	eventually(t, tt, "switch did not follow", func() bool { return switchOn(t, tt, exposeSwitch) })
}

func TestTunnelCard_SaveTokenNeverShowsItAgain(t *testing.T) {
	coord := newConfiguredCoordinator(t)
	tt := newTunnelCardTester(t, coord, app.TunnelStatus{}, DialogHooks{})
	token := base64.StdEncoding.EncodeToString([]byte(`{"a":"acc","t":"tid","s":"c2VjcmV0"}`))
	fill := func(label, text string) {
		t.Helper()
		if err := tt.Focus(label); err != nil {
			t.Fatal(err)
		}
		tt.Type(text)
	}
	fill("Token Cloudflare", token)
	if err := tt.Click("Lưu tên miền"); err != nil {
		t.Fatal(err)
	}
	eventually(t, tt, "hostname error", func() bool { return tt.HasText("tên miền không hợp lệ") })

	fill("Tên miền", "order.quan.vn")
	if err := tt.Click("Lưu tên miền"); err != nil {
		t.Fatal(err)
	}
	eventually(t, tt, "not saved", func() bool { return tt.HasText("••••••••") && tt.HasText("order.quan.vn") })
	if got := coord.Config().Tunnel; got.Hostname != "order.quan.vn" {
		t.Fatalf("%+v", got)
	}
	if err := tt.Click("Thay đổi"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if strings.Contains(strings.Join(tt.Texts(), "\n"), token) {
		t.Fatal("token visible after saving")
	}
	for _, a := range tt.AccessAll() {
		if strings.Contains(a.Value, token) {
			t.Fatal("token still in the input")
		}
	}
	assertCleanTester(t, tt)
}

func TestLANView_HasTunnelCard(t *testing.T) {
	coord := newConfiguredCoordinatorWith(t, func(c *config.Config) { c.Tunnel.Hostname = "" })
	tt := ui.NewTester(func() { AppView(coord, DialogHooks{}) }, 960, 1400)
	if err := tt.Click("Mạng LAN & QR"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Truy cập từ Internet") || !tt.HasText("Đang tắt") {
		t.Fatalf("texts=%q", tt.Texts())
	}
	assertCleanTester(t, tt)
}

func TestTunnelCard_HostnameWithoutTokenCanBeCleared(t *testing.T) {
	coord := newConfiguredCoordinatorWith(t, func(c *config.Config) { c.Tunnel.Hostname = "order.quan.vn" })
	tt := newTunnelCardTester(t, coord, app.TunnelStatus{}, DialogHooks{})
	if !tt.HasText("Chưa có token trên máy này") {
		t.Fatalf("texts=%q", tt.Texts())
	}
	if err := tt.Click("Xóa"); err != nil {
		t.Fatal(err)
	}
	eventually(t, tt, "hostname not cleared", func() bool { return coord.Config().Tunnel.Hostname == "" })
}

// busyCoordinator cannot save "off" because a long job holds the launcher.
type busyCoordinator struct{ *app.Coordinator }

func (busyCoordinator) SetTunnelEnabled(context.Context, bool) error { return app.ErrOffNotSaved }
func (busyCoordinator) ClearTunnelCredentials(context.Context) error { return app.ErrOffNotSaved }

func TestTunnelCard_OffThatWasNotSaved(t *testing.T) {
	coord := newConfiguredCoordinatorWith(t, func(c *config.Config) {
		c.Tunnel.Enabled, c.Tunnel.Hostname = true, "order.quan.vn"
	})
	tt := ui.NewTester(func() {
		tunnelCard(busyCoordinator{coord}, ui.NewSignal(coord.Config()), ui.NewSignal(app.TunnelStatus{}), DialogHooks{})
	}, 900, 1200)

	if err := tt.Click("Truy cập từ Internet"); err != nil {
		t.Fatal(err)
	}
	eventually(t, tt, "the warning", func() bool { return tt.HasText(app.ErrAgentUnconfirmed.Error()) })
	eventually(t, tt, "the switch must stay on: nothing was saved", func() bool { return switchOn(t, tt, "Truy cập từ Internet") })

	if err := tt.Click("Xóa"); err != nil {
		t.Fatal(err)
	}
	eventually(t, tt, "clearing not reported as failed", func() bool { return tt.HasText("Chưa xóa được token") })
	if tt.HasText("Đã xóa token và tắt truy cập từ Internet") {
		t.Fatalf("claimed success; texts=%q", tt.Texts())
	}
}
