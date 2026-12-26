//go:build windows

package winservice

import (
	"fmt"
	"log/slog"
	"os"
	"runtime"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
	"golang.org/x/sys/windows"
)

const (
	aclRead   = uint32(windows.FILE_GENERIC_READ | windows.FILE_GENERIC_EXECUTE)
	aclChange = uint32(windows.FILE_GENERIC_READ|windows.FILE_GENERIC_WRITE|windows.FILE_GENERIC_EXECUTE) | windows.DELETE
	aclFull   = uint32(windows.GENERIC_ALL)
	aclBoth   = windows.OBJECT_INHERIT_ACE | windows.CONTAINER_INHERIT_ACE
)

// GrantAgentACLs gives the background agent's account its access and stops the
// runtime and backup folders inheriting permissions, so that the POS server
// cannot rewrite what the agent runs or read the tunnel token (ADR-084). The
// account resolves only once its service exists.
func GrantAgentACLs(layout workspace.Layout, agentAccount, secondaryBackupDir string) error {
	sid, _, _, err := windows.LookupSID("", agentAccount)
	if err != nil {
		return fmt.Errorf("không tìm thấy tài khoản %s: %w", agentAccount, err)
	}
	return grantAgentACLs(layout, sid, secondaryBackupDir)
}

// GrantFolderChange lets a service account change a folder the user chose,
// such as the second backup folder.
func GrantFolderChange(dir, account string) error {
	sid, _, _, err := windows.LookupSID("", account)
	if err != nil {
		return fmt.Errorf("không tìm thấy tài khoản %s: %w", account, err)
	}
	return grantPathACL(dir, sid, aclChange, aclBoth)
}

func grantAgentACLs(layout workspace.Layout, agent *windows.SID, secondaryBackupDir string) error {
	known := map[windows.WELL_KNOWN_SID_TYPE]*windows.SID{}
	for _, kind := range []windows.WELL_KNOWN_SID_TYPE{
		windows.WinLocalSystemSid, windows.WinBuiltinAdministratorsSid,
		windows.WinNetworkServiceSid, windows.WinInteractiveSid,
	} {
		sid, err := windows.CreateWellKnownSid(kind)
		if err != nil {
			return fmt.Errorf("create SID: %w", err)
		}
		known[kind] = sid
	}
	server := known[windows.WinNetworkServiceSid]
	user := known[windows.WinInteractiveSid]

	// Zero means no access. runtime comes first: its children override it.
	folders := []struct {
		path                string
		agent, server, user uint32
	}{
		{layout.RuntimeDir, aclChange, aclRead, aclChange},
		{layout.ServiceDir, aclRead, aclRead, aclRead},
		{layout.PostgresDir, aclRead, aclRead, aclChange},
		{layout.ServerDir, aclChange, aclRead, aclChange},
		{layout.TmpDir, aclChange, aclRead, aclChange},
		{layout.TunnelDir, aclChange, 0, aclChange},
		{layout.AgentDir, aclChange, 0, aclChange},
		{layout.BackupsDir, aclChange, 0, aclChange},
	}
	for _, f := range folders {
		if err := os.MkdirAll(f.path, 0o755); err != nil {
			return fmt.Errorf("tạo thư mục %s: %w", f.path, err)
		}
		entries := []windows.EXPLICIT_ACCESS{
			allow(known[windows.WinLocalSystemSid], aclFull),
			allow(known[windows.WinBuiltinAdministratorsSid], aclFull),
		}
		for _, grant := range []struct {
			sid  *windows.SID
			mask uint32
		}{{agent, f.agent}, {server, f.server}, {user, f.user}} {
			if grant.mask != 0 {
				entries = append(entries, allow(grant.sid, grant.mask))
			}
		}
		if err := protectDir(f.path, entries); err != nil {
			return fmt.Errorf("đặt quyền cho %s: %w", f.path, err)
		}
	}
	runtime.KeepAlive(known)
	runtime.KeepAlive(agent)

	// launcher.json: the folder's own files only, so nothing below it changes.
	if err := grantPathACL(layout.Root, agent, aclRead, windows.OBJECT_INHERIT_ACE|windows.NO_PROPAGATE_INHERIT_ACE); err != nil {
		return fmt.Errorf("cấp quyền đọc thư mục dữ liệu: %w", err)
	}
	if _, err := os.Stat(layout.ConfigFile); err == nil {
		if err := grantPathACL(layout.ConfigFile, agent, aclRead, windows.NO_INHERITANCE); err != nil {
			return fmt.Errorf("cấp quyền đọc launcher.json: %w", err)
		}
	}
	// A rollback swaps the media folder, so the agent changes data as well.
	for _, dir := range []string{layout.DataDir, layout.LogsDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("tạo thư mục %s: %w", dir, err)
		}
		if err := grantPathACL(dir, agent, aclChange, aclBoth); err != nil {
			return fmt.Errorf("cấp quyền ghi %s: %w", dir, err)
		}
	}
	// Best effort: the main backup still succeeds, and the Launcher reports a
	// copy that fails.
	if info, err := os.Stat(secondaryBackupDir); secondaryBackupDir != "" && err == nil && info.IsDir() {
		if err := grantPathACL(secondaryBackupDir, agent, aclChange, aclBoth); err != nil {
			slog.Warn("không cấp được quyền cho thư mục sao lưu thứ hai", "error", err)
		}
	}
	return nil
}

func allow(sid *windows.SID, mask uint32) windows.EXPLICIT_ACCESS {
	return windows.EXPLICIT_ACCESS{
		AccessPermissions: windows.ACCESS_MASK(mask),
		AccessMode:        windows.GRANT_ACCESS,
		Inheritance:       aclBoth,
		Trustee: windows.TRUSTEE{
			TrusteeForm:  windows.TRUSTEE_IS_SID,
			TrusteeValue: windows.TrusteeValueFromSID(sid),
		},
	}
}

// protectDir replaces path's permissions with entries and ends inheritance.
func protectDir(path string, entries []windows.EXPLICIT_ACCESS) error {
	dacl, err := windows.ACLFromEntries(entries, nil)
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
		nil, nil, dacl, nil)
}
