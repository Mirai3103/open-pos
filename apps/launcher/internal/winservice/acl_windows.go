//go:build windows

package winservice

import (
	"fmt"
	"os"
	"runtime"
	"unsafe"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
	"golang.org/x/sys/windows"
)

var (
	modAdvapi32                  = windows.NewLazySystemDLL("advapi32.dll")
	procSetServiceObjectSecurity = modAdvapi32.NewProc("SetServiceObjectSecurity")
)

// GrantWorkspaceACLs grants additive least-privilege NTFS ACLs for NT AUTHORITY\NetworkService
// without removing any existing user/owner permissions.
func GrantWorkspaceACLs(layout workspace.Layout) error {
	nsSID, err := windows.CreateWellKnownSid(windows.WinNetworkServiceSid)
	if err != nil {
		return fmt.Errorf("create NetworkService SID: %w", err)
	}

	// 1. <DataDir>: read + traverse on root and direct child files (launcher.json & atomic .tmp),
	//    NO_PROPAGATE_INHERIT_ACE avoids recursing into unrelated sibling subfolders.
	if err := grantPathACL(
		layout.Root,
		nsSID,
		windows.GENERIC_READ|windows.FILE_TRAVERSE|windows.FILE_LIST_DIRECTORY,
		windows.OBJECT_INHERIT_ACE|windows.NO_PROPAGATE_INHERIT_ACE,
	); err != nil {
		return fmt.Errorf("cấp quyền đọc thư mục dữ liệu %s: %w", layout.Root, err)
	}
	if _, statErr := os.Stat(layout.ConfigFile); statErr == nil {
		if err := grantPathACL(layout.ConfigFile, nsSID, windows.GENERIC_READ, windows.NO_INHERITANCE); err != nil {
			return fmt.Errorf("cấp quyền đọc launcher.json: %w", err)
		}
	}

	// 2. <DataDir>\data and <DataDir>\logs: inherited Modify for pgdata, media, restore-staging, and logs.
	modifyMask := uint32(windows.FILE_GENERIC_READ | windows.FILE_GENERIC_WRITE | windows.FILE_GENERIC_EXECUTE | windows.DELETE)
	for _, dir := range []string{layout.DataDir, layout.LogsDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("tạo thư mục %s: %w", dir, err)
		}
		if err := grantPathACL(dir, nsSID, modifyMask, windows.OBJECT_INHERIT_ACE|windows.CONTAINER_INHERIT_ACE); err != nil {
			return fmt.Errorf("cấp quyền ghi %s: %w", dir, err)
		}
	}

	// 3. <DataDir>\runtime: inherited Read & Execute (postgres binaries, server exe/.env, service shim, updates).
	rxMask := uint32(windows.FILE_GENERIC_READ | windows.FILE_GENERIC_EXECUTE)
	if err := os.MkdirAll(layout.RuntimeDir, 0o755); err != nil {
		return fmt.Errorf("tạo thư mục %s: %w", layout.RuntimeDir, err)
	}
	if err := grantPathACL(layout.RuntimeDir, nsSID, rxMask, windows.OBJECT_INHERIT_ACE|windows.CONTAINER_INHERIT_ACE); err != nil {
		return fmt.Errorf("cấp quyền thực thi %s: %w", layout.RuntimeDir, err)
	}
	return nil
}

// GrantShimReadExecuteACL ensures NT AUTHORITY\NetworkService can execute a freshly replaced shim binary.
func GrantShimReadExecuteACL(shimPath string) error {
	nsSID, err := windows.CreateWellKnownSid(windows.WinNetworkServiceSid)
	if err != nil {
		return fmt.Errorf("create NetworkService SID: %w", err)
	}
	rxMask := uint32(windows.FILE_GENERIC_READ | windows.FILE_GENERIC_EXECUTE)
	return grantPathACL(shimPath, nsSID, rxMask, windows.NO_INHERITANCE)
}

func grantPathACL(path string, sid *windows.SID, accessMask uint32, inheritance uint32) error {
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	oldDACL, _, err := sd.DACL()
	if err != nil {
		return err
	}
	ea := []windows.EXPLICIT_ACCESS{{
		AccessPermissions: windows.ACCESS_MASK(accessMask),
		AccessMode:        windows.GRANT_ACCESS,
		Inheritance:       inheritance,
		Trustee: windows.TRUSTEE{
			TrusteeForm:  windows.TRUSTEE_IS_SID,
			TrusteeType:  windows.TRUSTEE_IS_WELL_KNOWN_GROUP,
			TrusteeValue: windows.TrusteeValueFromSID(sid),
		},
	}}
	newDACL, err := windows.ACLFromEntries(ea, oldDACL)
	runtime.KeepAlive(sid)
	runtime.KeepAlive(sd)
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(
		path,
		windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION,
		nil,
		nil,
		newDACL,
		nil,
	)
}

// controlAccess is what the agent may do with the POS services.
const controlAccess = windows.SERVICE_QUERY_CONFIG | windows.SERVICE_QUERY_STATUS |
	windows.SERVICE_START | windows.SERVICE_STOP | windows.SERVICE_INTERROGATE | windows.READ_CONTROL

func buildScopedServiceSecurityDescriptor() (*windows.SECURITY_DESCRIPTOR, error) {
	return serviceSecurityDescriptor(nil)
}

// serviceSecurityDescriptor lets signed-in users, and the control accounts,
// start and stop a service without Administrator rights.
func serviceSecurityDescriptor(control []*windows.SID) (*windows.SECURITY_DESCRIPTOR, error) {
	sysSID, err := windows.CreateWellKnownSid(windows.WinLocalSystemSid)
	if err != nil {
		return nil, err
	}
	adminSID, err := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	if err != nil {
		return nil, err
	}
	interactiveSID, err := windows.CreateWellKnownSid(windows.WinInteractiveSid)
	if err != nil {
		return nil, err
	}

	entries := []windows.EXPLICIT_ACCESS{
		{
			AccessPermissions: windows.SERVICE_ALL_ACCESS,
			AccessMode:        windows.SET_ACCESS,
			Inheritance:       windows.NO_INHERITANCE,
			Trustee: windows.TRUSTEE{
				TrusteeForm:  windows.TRUSTEE_IS_SID,
				TrusteeType:  windows.TRUSTEE_IS_WELL_KNOWN_GROUP,
				TrusteeValue: windows.TrusteeValueFromSID(sysSID),
			},
		},
		{
			AccessPermissions: windows.SERVICE_ALL_ACCESS,
			AccessMode:        windows.SET_ACCESS,
			Inheritance:       windows.NO_INHERITANCE,
			Trustee: windows.TRUSTEE{
				TrusteeForm:  windows.TRUSTEE_IS_SID,
				TrusteeType:  windows.TRUSTEE_IS_ALIAS,
				TrusteeValue: windows.TrusteeValueFromSID(adminSID),
			},
		},
		{
			AccessPermissions: windows.ACCESS_MASK(nonElevatedServiceAccess),
			AccessMode:        windows.SET_ACCESS,
			Inheritance:       windows.NO_INHERITANCE,
			Trustee: windows.TRUSTEE{
				TrusteeForm:  windows.TRUSTEE_IS_SID,
				TrusteeType:  windows.TRUSTEE_IS_WELL_KNOWN_GROUP,
				TrusteeValue: windows.TrusteeValueFromSID(interactiveSID),
			},
		},
	}

	for _, sid := range control {
		entries = append(entries, windows.EXPLICIT_ACCESS{
			AccessPermissions: controlAccess,
			AccessMode:        windows.SET_ACCESS,
			Inheritance:       windows.NO_INHERITANCE,
			Trustee: windows.TRUSTEE{
				TrusteeForm:  windows.TRUSTEE_IS_SID,
				TrusteeValue: windows.TrusteeValueFromSID(sid),
			},
		})
	}

	dacl, err := windows.ACLFromEntries(entries, nil)
	runtime.KeepAlive(control)
	runtime.KeepAlive(sysSID)
	runtime.KeepAlive(adminSID)
	runtime.KeepAlive(interactiveSID)
	if err != nil {
		return nil, err
	}
	sd, err := windows.NewSecurityDescriptor()
	if err != nil {
		return nil, err
	}
	if err := sd.SetDACL(dacl, true, false); err != nil {
		return nil, err
	}
	return sd.ToSelfRelative()
}

func applyScopedServiceDACL(svcHandle windows.Handle, controlAccounts []string) error {
	var control []*windows.SID
	for _, account := range controlAccounts {
		sid, _, _, err := windows.LookupSID("", account)
		if err != nil {
			return fmt.Errorf("không tìm thấy tài khoản %s: %w", account, err)
		}
		control = append(control, sid)
	}
	sd, err := serviceSecurityDescriptor(control)
	if err != nil {
		return err
	}
	r1, _, callErr := procSetServiceObjectSecurity.Call(
		uintptr(svcHandle),
		uintptr(windows.DACL_SECURITY_INFORMATION),
		uintptr(unsafe.Pointer(sd)),
	)
	runtime.KeepAlive(sd)
	if r1 == 0 {
		return callErr
	}
	return nil
}

// aclHasSID inspects a Win32 ACL to verify whether an ACCESS_ALLOWED_ACE exists for target.
func aclHasSID(acl *windows.ACL, target *windows.SID) bool {
	if acl == nil || target == nil {
		return false
	}
	var ace *windows.ACCESS_ALLOWED_ACE
	for i := uint32(0); i < uint32(acl.AceCount); i++ {
		if err := windows.GetAce(acl, i, &ace); err != nil || ace == nil {
			continue
		}
		if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE {
			continue
		}
		sidPtr := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
		if sidPtr.Equals(target) {
			return true
		}
	}
	return false
}
