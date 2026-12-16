package supervisor

import (
	"context"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
)

type ServiceID string

const (
	ServicePostgres ServiceID = "postgres"
	ServiceServer   ServiceID = "server"
)

type ServiceState string

const (
	StateStopped  ServiceState = "stopped"
	StateStarting ServiceState = "starting"
	StateRunning  ServiceState = "running"
	StateStopping ServiceState = "stopping"
	StateError    ServiceState = "error"
)

type ServiceStatus struct {
	ID            ServiceID
	State         ServiceState
	PID           int
	Port          int
	Version       string
	Healthy       bool
	StartedAt     time.Time
	LastCheckedAt time.Time
	LastError     string
}

type SystemSnapshot struct {
	Postgres ServiceStatus
	Server   ServiceStatus
}

// ServiceManager is the extension seam between L1 ProcessSupervisor and L3 WindowsServiceManager.
type ServiceManager interface {
	StartAll(ctx context.Context) error
	StopAll(ctx context.Context) error
	Start(ctx context.Context, id ServiceID) error
	Stop(ctx context.Context, id ServiceID) error
	Restart(ctx context.Context, id ServiceID) error
	Snapshot() SystemSnapshot
	Subscribe(fn func(SystemSnapshot)) (unsubscribe func())
	Logs(id ServiceID) LogReader
	UpdateConfig(cfg config.Config)
	Close() error
}

type runtimeBackend interface {
	startPG(ctx context.Context) (int, error)
	stopPG(ctx context.Context) error
	checkPG(ctx context.Context) (bool, int)
	startServer(ctx context.Context, onExit func(error)) (int, error)
	stopServer(ctx context.Context) error
	checkServer(ctx context.Context) (bool, string)
}
