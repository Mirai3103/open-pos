package winservice

import "context"

type ServiceState int

const (
	StateUnknown ServiceState = iota
	StateStopped
	StateStartPending
	StateStopPending
	StateRunning
)

type ServiceConfigSpec struct {
	Name         string
	DisplayName  string
	Description  string
	ExePath      string
	Args         []string
	StartName    string
	Dependencies []string
	// ControlAccounts may query, start and stop the service.
	ControlAccounts []string
}

type ServiceInfo struct {
	Name           string
	Exists         bool
	State          ServiceState
	BinaryPathName string
	StartType      uint32
	ProcessID      uint32
}

// SCMClient abstracts Windows Service Control Manager operations so both
// WindowsServiceManager and --service-ctl can be thoroughly unit-tested without Admin.
type SCMClient interface {
	Query(ctx context.Context, name string) (ServiceInfo, error)
	Start(ctx context.Context, name string) error
	Stop(ctx context.Context, name string) error
	CreateOrUpdate(ctx context.Context, spec ServiceConfigSpec) error
	Delete(ctx context.Context, name string) error
	Close() error
}
