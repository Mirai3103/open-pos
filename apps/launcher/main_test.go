package main

import (
	"testing"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/app"
	launcherui "github.com/Mirai3103/open-pos/apps/launcher/internal/ui"
	"github.com/egoist/mygo/ui"
)

func TestRootAppView_FirstRunWizardMountsCleanly(t *testing.T) {
	coord := app.NewCoordinator(app.HostHooks{
		ExeDir:  t.TempDir(),
		GetPref: func(string) (string, bool) { return "", false },
	})
	tt := ui.NewTester(func() {
		launcherui.AppView(coord, launcherui.DialogHooks{})
	}, 960, 640)

	if !tt.HasText("Thiết lập Open POS Launcher") {
		t.Fatalf("expected Wizard title, texts=%q", tt.Texts())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
	if se := tt.StaticEffects(); len(se) > 0 {
		t.Errorf("static effects: %v", se)
	}
	if ow := tt.OwnedWrites(); len(ow) > 0 {
		t.Errorf("owned writes: %v", ow)
	}
}
