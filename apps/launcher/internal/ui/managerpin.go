package launcherui

import (
	"context"
	"regexp"
	"slices"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/app"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var pinPattern = regexp.MustCompile(`^[0-9]{4,8}$`)

type managerPINResetter interface {
	ListManagers(ctx context.Context) ([]app.Manager, error)
	ResetManagerPIN(ctx context.Context, id, pin string) error
}

// managerPINForm is the "Đặt lại PIN Quản lý" button and its dialog.
type managerPINForm struct {
	api      managerPINResetter
	open     *ui.Signal[bool]
	loading  *ui.Signal[bool]
	busy     *ui.Signal[bool]
	managers *ui.Signal[[]app.Manager]
	selected *ui.Signal[string]
	pin      *ui.Signal[string]
	again    *ui.Signal[string]
	errText  *ui.Signal[string]
}

func newManagerPINForm(api managerPINResetter) *managerPINForm {
	return &managerPINForm{
		api:      api,
		open:     ui.NewSignal(false),
		loading:  ui.NewSignal(false),
		busy:     ui.NewSignal(false),
		managers: ui.NewSignalFunc([]app.Manager(nil), slices.Equal),
		selected: ui.NewSignal(""),
		pin:      ui.NewSignal(""),
		again:    ui.NewSignal(""),
		errText:  ui.NewSignal(""),
	}
}

func (f *managerPINForm) valid() bool {
	pin := f.pin.Get()
	return pin == f.again.Get() && pinPattern.MatchString(pin) && f.selected.Get() != ""
}

func (f *managerPINForm) clear() {
	f.pin.Set("")
	f.again.Set("")
	f.errText.Set("")
}

func (f *managerPINForm) view() {
	c := ui.Current()
	alive := true
	ui.OnCleanup(func() { alive = false })

	load := func() {
		f.clear()
		f.managers.Set(nil)
		f.selected.Set("")
		f.loading.Set(true)
		f.open.Set(true)
		go func() {
			managers, err := f.api.ListManagers(context.Background())
			c.Post(func() {
				if !alive {
					return
				}
				f.loading.Set(false)
				if err != nil {
					f.errText.Set(config.RedactSecrets(err.Error()))
					return
				}
				f.managers.Set(managers)
				if len(managers) > 0 {
					f.selected.Set(managers[0].ID)
				}
			})
		}()
	}

	submit := func() {
		if f.busy.Peek() {
			return
		}
		pin, id := f.pin.Peek(), f.selected.Peek()
		if id == "" || pin != f.again.Peek() || !pinPattern.MatchString(pin) {
			return
		}
		f.busy.Set(true)
		f.errText.Set("")
		go func() {
			err := f.api.ResetManagerPIN(context.Background(), id, pin)
			c.Post(func() {
				if !alive {
					return
				}
				f.busy.Set(false)
				if err != nil {
					f.errText.Set(config.RedactSecrets(err.Error()))
					return
				}
				f.clear()
				f.open.Set(false)
				c.Toast("Đã đặt lại mã PIN")
			})
		}()
	}

	ui.Button("Đặt lại PIN Quản lý").Disabled(f.busy).OnClick(load)

	// Escape or a press outside must not abandon a reset that is running, and
	// closing must not keep a typed PIN.
	ui.Watch(f.open.Get, func(open, _ bool) {
		switch {
		case open:
		case f.busy.Peek():
			f.open.Set(true)
		default:
			f.clear()
		}
	})

	ui.Dialog(f.open, func(panel ui.Element) {
		panel.Style(s.Width(420))
		ui.Text("Đặt lại PIN Quản lý").Style(sectionHeadStyle)
		ui.Show(f.loading.Get, func() {
			ui.Text("Đang đọc danh sách Quản lý...").Style(mutedTextStyle)
		})
		ui.Show(func() bool {
			return !f.loading.Get() && len(f.managers.Get()) == 0 && f.errText.Get() == ""
		}, func() {
			ui.Text("Chưa có Quản lý nào đang hoạt động").Style(mutedTextStyle)
		})
		ui.Show(func() bool { return len(f.managers.Get()) > 0 }, func() {
			ids := func() []string {
				var out []string
				for _, m := range f.managers.Get() {
					out = append(out, m.ID)
				}
				return out
			}
			name := func(id string) string {
				for _, m := range f.managers.Get() {
					if m.ID == id {
						return m.DisplayName + " (" + m.LoginCode + ")"
					}
				}
				return ""
			}
			ui.Text("Quản lý").Style(labelStyle)
			ui.SelectNamed(f.selected, ids, name).Label("Quản lý").Disabled(f.busy).Style(s.Width(s.Fill))
			ui.Text("PIN mới (4–8 chữ số)").Style(labelStyle)
			ui.TextInput(f.pin).Password(true).Label("PIN mới").Disabled(f.busy).Style(s.Width(s.Fill))
			ui.Text("Nhập lại để xác nhận").Style(labelStyle)
			ui.TextInput(f.again).Password(true).OnSubmit(submit).Label("Nhập lại PIN mới").Disabled(f.busy).Style(s.Width(s.Fill))
			ui.Text("Người này sẽ bị đăng xuất trên mọi thiết bị.").Style(s.FontSize(12), s.TextColor(warningTextColor))
		})
		FieldError(f.errText.Get)
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Justify(s.End)).Children(func() {
			ui.Button("Hủy").Disabled(f.busy).OnClick(func() { f.open.Set(false) })
			ui.Show(func() bool { return len(f.managers.Get()) > 0 }, func() {
				ui.PrimaryButton("Đặt lại PIN").Disabled(func() bool { return f.busy.Get() || !f.valid() }).OnClick(submit)
			})
		})
	})
}
