//go:build windows

package winservice

import (
	"os"
	"path/filepath"
	"testing"
	"unsafe"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
	"golang.org/x/sys/windows"
)

const (
	accessNone   = uint32(0)
	accessRead   = uint32(windows.FILE_GENERIC_READ | windows.FILE_GENERIC_EXECUTE)
	accessChange = uint32(windows.FILE_GENERIC_READ|windows.FILE_GENERIC_WRITE|windows.FILE_GENERIC_EXECUTE) | windows.DELETE
)

func wellKnown(t *testing.T, kind windows.WELL_KNOWN_SID_TYPE) *windows.SID {
	t.Helper()
	sid, err := windows.CreateWellKnownSid(kind)
	if err != nil {
		t.Fatal(err)
	}
	return sid
}

// effective is what an account holding any of sids is allowed on path.
func effective(t *testing.T, path string, sids ...*windows.SID) uint32 {
	t.Helper()
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	dacl, _, err := sd.DACL()
	if err != nil || dacl == nil {
		t.Fatalf("no DACL on %s: %v", path, err)
	}
	var mask uint32
	for i := range uint32(dacl.AceCount) {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, i, &ace); err != nil {
			t.Fatal(err)
		}
		if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE {
			t.Fatalf("unexpected ACE type %d on %s", ace.Header.AceType, path)
		}
		if ace.Header.AceFlags&windows.INHERIT_ONLY_ACE != 0 {
			continue
		}
		who := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
		for _, sid := range sids {
			if who.Equals(sid) {
				mask |= uint32(ace.Mask)
			}
		}
	}
	return mask
}

// releaseACLs lets the temporary folder be deleted again.
func releaseACLs(t *testing.T, root string) {
	t.Helper()
	me, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	_ = filepath.WalkDir(root, func(path string, _ os.DirEntry, _ error) error {
		_ = grantPathACL(path, me.User.Sid, windows.GENERIC_ALL, windows.OBJECT_INHERIT_ACE|windows.CONTAINER_INHERIT_ACE)
		return nil
	})
}

func TestGrantAgentACLs(t *testing.T) {
	root := t.TempDir()
	t.Cleanup(func() { releaseACLs(t, root) })
	authenticated := wellKnown(t, windows.WinAuthenticatedUserSid)
	// What a folder created directly under a drive root allows.
	if err := grantPathACL(root, authenticated, accessChange, windows.OBJECT_INHERIT_ACE|windows.CONTAINER_INHERIT_ACE); err != nil {
		t.Fatal(err)
	}
	layout := workspace.NewLayout(root)
	if err := layout.EnsureDirs(); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{layout.ServiceDir, layout.TunnelDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{layout.TunnelTokenFile, layout.ServiceExe, layout.ServerExe, layout.ConfigFile} {
		if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	secondary := t.TempDir()

	// LocalService stands in for the agent: its own account exists only once
	// the service is installed.
	agent := wellKnown(t, windows.WinLocalServiceSid)
	if err := grantAgentACLs(layout, agent, secondary); err != nil {
		t.Fatal(err)
	}

	server := wellKnown(t, windows.WinNetworkServiceSid)
	user := wellKnown(t, windows.WinInteractiveSid)
	users := wellKnown(t, windows.WinBuiltinUsersSid)
	everyone := wellKnown(t, windows.WinWorldSid)
	as := func(path string, sid *windows.SID) uint32 {
		return effective(t, path, sid, authenticated, users, everyone)
	}
	table := []struct {
		path                string
		agent, server, user uint32
	}{
		{layout.ServiceDir, accessRead, accessRead, accessRead},
		{layout.ServiceExe, accessRead, accessRead, accessRead},
		{layout.PostgresDir, accessRead, accessRead, accessChange},
		{layout.ServerDir, accessChange, accessRead, accessChange},
		{layout.ServerExe, accessChange, accessRead, accessChange},
		{layout.TmpDir, accessChange, accessRead, accessChange},
		{layout.TunnelDir, accessChange, accessNone, accessChange},
		{layout.TunnelTokenFile, accessChange, accessNone, accessChange},
		{layout.AgentDir, accessChange, accessNone, accessChange},
		{layout.BackupsDir, accessChange, accessNone, accessChange},
		{layout.RuntimeDir, accessChange, accessRead, accessChange},
	}
	for _, row := range table {
		name, err := filepath.Rel(root, row.path)
		if err != nil {
			t.Fatal(err)
		}
		if got := as(row.path, agent); got != row.agent {
			t.Errorf("%s: agent %#x, want %#x", name, got, row.agent)
		}
		if got := as(row.path, server); got != row.server {
			t.Errorf("%s: server %#x, want %#x", name, got, row.server)
		}
		if got := as(row.path, user); got != row.user {
			t.Errorf("%s: local user %#x, want %#x", name, got, row.user)
		}
	}
	// Outside those folders the agent only gains what it needs.
	for _, path := range []string{layout.DataDir, layout.LogsDir, secondary} {
		if got := effective(t, path, agent); got != accessChange {
			t.Errorf("%s: agent %#x", path, got)
		}
	}
	for _, path := range []string{layout.Root, layout.ConfigFile} {
		if got := effective(t, path, agent); got != accessRead {
			t.Errorf("%s: agent %#x", path, got)
		}
	}
}

func TestGrantAgentACLsIgnoresUnreachableSecondFolder(t *testing.T) {
	root := t.TempDir()
	t.Cleanup(func() { releaseACLs(t, root) })
	layout := workspace.NewLayout(root)
	if err := layout.EnsureDirs(); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(t.TempDir(), "not-there")

	if err := grantAgentACLs(layout, wellKnown(t, windows.WinLocalServiceSid), missing); err != nil {
		t.Fatal(err)
	}
}

func TestServiceDACL_LetsControlAccountsQueryStartStop(t *testing.T) {
	agent := wellKnown(t, windows.WinLocalServiceSid)
	sd, err := serviceSecurityDescriptor([]*windows.SID{agent})
	if err != nil {
		t.Fatal(err)
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		t.Fatal(err)
	}
	var mask uint32
	for i := range uint32(dacl.AceCount) {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, i, &ace); err != nil {
			t.Fatal(err)
		}
		if (*windows.SID)(unsafe.Pointer(&ace.SidStart)).Equals(agent) {
			mask |= uint32(ace.Mask)
		}
	}
	need := uint32(windows.SERVICE_QUERY_STATUS | windows.SERVICE_QUERY_CONFIG | windows.SERVICE_START | windows.SERVICE_STOP)
	forbidden := uint32(windows.SERVICE_CHANGE_CONFIG | windows.DELETE | windows.WRITE_DAC | windows.WRITE_OWNER)
	if mask&need != need || mask&forbidden != 0 {
		t.Fatalf("control account access %#x", mask)
	}
}
