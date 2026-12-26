package launcherui

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/app"
	"github.com/egoist/mygo/ui"
)

type pinCall struct{ id, pin string }

type fakeManagerPINs struct {
	mu       sync.Mutex
	managers []app.Manager
	resets   []pinCall
}

func (f *fakeManagerPINs) ListManagers(context.Context) ([]app.Manager, error) {
	return f.managers, nil
}

func (f *fakeManagerPINs) ResetManagerPIN(_ context.Context, id, pin string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.resets = append(f.resets, pinCall{id, pin})
	return nil
}

func (f *fakeManagerPINs) calls() []pinCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]pinCall(nil), f.resets...)
}

// waitUI renders frames until cond holds, for work posted back from goroutines.
func waitUI(t *testing.T, tt *ui.Tester, desc string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		tt.Frame()
		if cond() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s; texts=%q", desc, tt.Texts())
		}
		time.Sleep(time.Millisecond)
	}
}

func openManagerPINDialog(t *testing.T, api *fakeManagerPINs) (*ui.Tester, *managerPINForm) {
	t.Helper()
	var form *managerPINForm
	tt := ui.NewTester(func() {
		form = newManagerPINForm(api)
		form.view()
	}, 960, 900)
	if err := tt.Click("Đặt lại PIN Quản lý"); err != nil {
		t.Fatal(err)
	}
	return tt, form
}

func typeInto(t *testing.T, tt *ui.Tester, label, text string) {
	t.Helper()
	if err := tt.Focus(label); err != nil {
		t.Fatal(err)
	}
	tt.Type(text)
}

func TestManagerPINDialogRefusesBadPINs(t *testing.T) {
	cases := []struct{ name, pin, again string }{
		{"mismatch", "482915", "482916"},
		{"too short", "123", "123"},
		{"not digits", "12a4", "12a4"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			api := &fakeManagerPINs{managers: []app.Manager{{ID: "a", DisplayName: "Lan", LoginCode: "LAN"}}}
			tt, _ := openManagerPINDialog(t, api)
			waitUI(t, tt, "the form", func() bool { return tt.HasText("Người này sẽ bị đăng xuất trên mọi thiết bị.") })
			typeInto(t, tt, "PIN mới", tc.pin)
			typeInto(t, tt, "Nhập lại PIN mới", tc.again)

			info, ok := tt.AccessNamed("Đặt lại PIN")
			if !ok || !info.Disabled {
				t.Fatalf("confirm button: found=%v disabled=%v", ok, info.Disabled)
			}
			_ = tt.Click("Đặt lại PIN")
			time.Sleep(20 * time.Millisecond)
			if calls := api.calls(); len(calls) != 0 {
				t.Fatalf("reset called: %v", calls)
			}
			assertCleanTester(t, tt)
		})
	}
}

func TestManagerPINDialogWithoutManagers(t *testing.T) {
	tt, _ := openManagerPINDialog(t, &fakeManagerPINs{})
	waitUI(t, tt, "the empty message", func() bool { return tt.HasText("Chưa có Quản lý nào đang hoạt động") })
	assertCleanTester(t, tt)
}

func TestManagerPINDialogSuccessClearsAndCloses(t *testing.T) {
	api := &fakeManagerPINs{managers: []app.Manager{{ID: "a", DisplayName: "Lan", LoginCode: "LAN"}}}
	tt, form := openManagerPINDialog(t, api)
	waitUI(t, tt, "the form", func() bool { return tt.HasText("Người này sẽ bị đăng xuất trên mọi thiết bị.") })
	typeInto(t, tt, "PIN mới", "482915")
	typeInto(t, tt, "Nhập lại PIN mới", "482915")
	if err := tt.Click("Đặt lại PIN"); err != nil {
		t.Fatal(err)
	}

	waitUI(t, tt, "the dialog to close", func() bool { return !form.open.Peek() })

	if calls := api.calls(); len(calls) != 1 || calls[0] != (pinCall{"a", "482915"}) {
		t.Fatalf("calls = %v", calls)
	}
	if form.pin.Peek() != "" || form.again.Peek() != "" {
		t.Fatal("PIN fields were kept")
	}
	assertCleanTester(t, tt)
}
