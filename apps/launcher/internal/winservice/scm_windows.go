//go:build windows

package winservice

import (
	"context"
	"errors"
	"fmt"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

const (
	nonElevatedServiceAccess = windows.SERVICE_QUERY_CONFIG |
		windows.SERVICE_QUERY_STATUS |
		windows.SERVICE_ENUMERATE_DEPENDENTS |
		windows.SERVICE_START |
		windows.SERVICE_STOP |
		windows.SERVICE_INTERROGATE |
		windows.READ_CONTROL
)

func IsSupported() bool { return true }

type windowsSCMClient struct {
	m     *mgr.Mgr
	admin bool
}

// OpenSCMReadControl connects to the local SCM without Administrator privileges,
// using only SC_MANAGER_CONNECT and opening individual services with scoped access.
func OpenSCMReadControl() (SCMClient, error) {
	h, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return nil, fmt.Errorf("mở Windows SCM: %w", err)
	}
	return &windowsSCMClient{
		m:     &mgr.Mgr{Handle: h},
		admin: false,
	}, nil
}

// OpenSCMAdmin connects to the local SCM with full administrative rights (for --service-ctl).
func OpenSCMAdmin() (SCMClient, error) {
	m, err := mgr.Connect()
	if err != nil {
		return nil, fmt.Errorf("kết nối quản trị Windows SCM: %w", err)
	}
	return &windowsSCMClient{
		m:     m,
		admin: true,
	}, nil
}

func (c *windowsSCMClient) Close() error {
	if c == nil || c.m == nil {
		return nil
	}
	err := c.m.Disconnect()
	c.m = nil
	return err
}

func (c *windowsSCMClient) openService(name string, access uint32) (*mgr.Service, error) {
	namePtr, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}
	h, err := windows.OpenService(c.m.Handle, namePtr, access)
	if err != nil {
		if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
			return nil, ErrServiceNotInstalled
		}
		return nil, err
	}
	return &mgr.Service{Name: name, Handle: h}, nil
}

func (c *windowsSCMClient) Query(ctx context.Context, name string) (ServiceInfo, error) {
	if err := ctx.Err(); err != nil {
		return ServiceInfo{}, err
	}
	s, err := c.openService(name, windows.SERVICE_QUERY_STATUS|windows.SERVICE_QUERY_CONFIG)
	if err != nil {
		if errors.Is(err, ErrServiceNotInstalled) {
			return ServiceInfo{Name: name, Exists: false, State: StateStopped}, nil
		}
		return ServiceInfo{}, fmt.Errorf("mở service %s: %w", name, err)
	}
	defer s.Close()

	st, err := s.Query()
	if err != nil {
		return ServiceInfo{}, fmt.Errorf("truy vấn trạng thái %s: %w", name, err)
	}
	cfg, err := s.Config()
	if err != nil {
		return ServiceInfo{}, fmt.Errorf("truy vấn cấu hình %s: %w", name, err)
	}
	return ServiceInfo{
		Name:           name,
		Exists:         true,
		State:          mapSVCState(st.State),
		BinaryPathName: cfg.BinaryPathName,
		StartType:      cfg.StartType,
		ProcessID:      st.ProcessId,
	}, nil
}

func (c *windowsSCMClient) Start(ctx context.Context, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s, err := c.openService(name, windows.SERVICE_START|windows.SERVICE_QUERY_STATUS)
	if err != nil {
		return fmt.Errorf("mở service %s để khởi động: %w", name, err)
	}
	defer s.Close()

	if err := s.Start(); err != nil {
		if errors.Is(err, windows.ERROR_SERVICE_ALREADY_RUNNING) {
			return nil
		}
		return fmt.Errorf("khởi động service %s: %w", name, err)
	}
	return nil
}

func (c *windowsSCMClient) Stop(ctx context.Context, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s, err := c.openService(name, windows.SERVICE_STOP|windows.SERVICE_QUERY_STATUS)
	if err != nil {
		if errors.Is(err, ErrServiceNotInstalled) {
			return nil
		}
		return fmt.Errorf("mở service %s để dừng: %w", name, err)
	}
	defer s.Close()

	if _, err := s.Control(svc.Stop); err != nil {
		if errors.Is(err, windows.ERROR_SERVICE_NOT_ACTIVE) {
			return nil
		}
		return fmt.Errorf("gửi lệnh dừng service %s: %w", name, err)
	}
	return nil
}

func (c *windowsSCMClient) CreateOrUpdate(ctx context.Context, spec ServiceConfigSpec) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !c.admin {
		return fmt.Errorf("cần quyền Quản trị để đăng ký service %s", spec.Name)
	}
	startName := spec.StartName
	if startName == "" {
		startName = ServiceAccountNetworkService
	}
	cfg := mgr.Config{
		ServiceType:      windows.SERVICE_WIN32_OWN_PROCESS,
		StartType:        mgr.StartAutomatic,
		ErrorControl:     mgr.ErrorNormal,
		DisplayName:      spec.DisplayName,
		Description:      spec.Description,
		ServiceStartName: startName,
		Password:         "",
		Dependencies:     spec.Dependencies,
		DelayedAutoStart: false,
	}

	s, err := c.m.OpenService(spec.Name)
	if err != nil {
		if !errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
			return fmt.Errorf("mở Windows Service %s: %w", spec.Name, err)
		}
		s, err = c.m.CreateService(spec.Name, spec.ExePath, cfg, spec.Args...)
		if err != nil {
			return fmt.Errorf("tạo Windows Service %s: %w", spec.Name, err)
		}
	} else {
		// Update existing service config including BinaryPathName.
		cfg.BinaryPathName = buildQuotedBinaryPath(spec.ExePath, spec.Args)
		if err := s.UpdateConfig(cfg); err != nil {
			_ = s.Close()
			return fmt.Errorf("cập nhật cấu hình Windows Service %s: %w", spec.Name, err)
		}
	}
	defer s.Close()

	actions := []mgr.RecoveryAction{
		{Type: mgr.ServiceRestart, Delay: 5 * time.Second},
		{Type: mgr.ServiceRestart, Delay: 15 * time.Second},
		{Type: mgr.ServiceRestart, Delay: 30 * time.Second},
	}
	if err := s.SetRecoveryActions(actions, 86400); err != nil {
		return fmt.Errorf("thiết lập tự khôi phục cho %s: %w", spec.Name, err)
	}
	if err := s.SetRecoveryActionsOnNonCrashFailures(true); err != nil {
		return fmt.Errorf("bật tự khôi phục khi thoát lỗi cho %s: %w", spec.Name, err)
	}
	if err := applyScopedServiceDACL(s.Handle, spec.ControlAccounts); err != nil {
		return fmt.Errorf("cấp quyền điều khiển cho %s: %w", spec.Name, err)
	}
	return nil
}

func (c *windowsSCMClient) Delete(ctx context.Context, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !c.admin {
		return fmt.Errorf("cần quyền Quản trị để xóa service %s", name)
	}
	s, err := c.openService(name, windows.SERVICE_ALL_ACCESS)
	if err != nil {
		if errors.Is(err, ErrServiceNotInstalled) {
			return nil
		}
		return fmt.Errorf("mở service %s để xóa: %w", name, err)
	}
	defer s.Close()
	if err := s.Delete(); err != nil && !errors.Is(err, windows.ERROR_SERVICE_MARKED_FOR_DELETE) {
		return fmt.Errorf("xóa service %s: %w", name, err)
	}
	return nil
}

func mapSVCState(st svc.State) ServiceState {
	switch st {
	case svc.Stopped:
		return StateStopped
	case svc.StartPending:
		return StateStartPending
	case svc.StopPending:
		return StateStopPending
	case svc.Running:
		return StateRunning
	default:
		return StateUnknown
	}
}

func buildQuotedBinaryPath(exePath string, args []string) string {
	cmd := `"` + exePath + `"`
	for _, a := range args {
		cmd += " " + windows.EscapeArg(a)
	}
	return cmd
}
