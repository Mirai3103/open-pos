package app

import (
	"github.com/Mirai3103/open-pos/apps/launcher/internal/bootstrap"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/uninstall"
)

type Mode string

const (
	ModeWizard       Mode = "wizard"
	ModeControlPanel Mode = "control_panel"
)

type HostHooks struct {
	ExeDir              string
	LauncherVersion     string
	GetPref             func(key string) (string, bool)
	SetPref             func(key, val string) error
	DeletePref          func(key string) error
	PrefKeys            func() []string
	SetOpenAtLogin      func(enabled bool) error
	OpenExternal        func(url string) error
	OpenPath            func(path string) error
	CopyText            func(text string)
	Notify              func(title, body string)
	OnUninstallComplete func(res uninstall.Result)
}

type WizardInput struct {
	DataDir             string
	PGLocalOverride     string
	ServerLocalOverride string
	PGPort              int
	ServerPort          int
	DBPassword          string
	LANEnabled          bool
	LANIP               string
	OpenFirewall        bool
	Manager             bootstrap.ManagerInput
}

type SetupStepState struct {
	Index    int
	Title    string
	Status   string // "pending", "running", "done", "warning", "error"
	Detail   string
	Progress float64
}
