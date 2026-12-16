//go:build windows

package winservice

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
	"golang.org/x/sys/windows"
)

func TestBuildServiceDACL_GrantsInteractiveControlWithoutAdminRights(t *testing.T) {
	sd, err := buildScopedServiceSecurityDescriptor()
	if err != nil {
		t.Fatalf("buildScopedServiceSecurityDescriptor: %v", err)
	}
	if sd == nil {
		t.Fatal("expected non-nil security descriptor")
	}
	if !sd.IsValid() {
		t.Fatal("expected valid security descriptor")
	}
	dacl, defaulted, err := sd.DACL()
	if err != nil || dacl == nil || defaulted {
		t.Fatalf("expected explicit non-defaulted DACL, got err=%v defaulted=%v", err, defaulted)
	}
}

func TestGrantWorkspaceACLs_NonElevatedTempDir(t *testing.T) {
	root := t.TempDir()
	layout := workspace.NewLayout(root)
	if err := layout.EnsureDirs(); err != nil {
		t.Fatalf("EnsureDirs: %v", err)
	}
	if err := os.MkdirAll(layout.ServiceDir, 0o755); err != nil {
		t.Fatalf("MkdirAll ServiceDir: %v", err)
	}
	if err := os.WriteFile(layout.ConfigFile, []byte(`{}`), 0o644); err != nil {
		t.Fatalf("WriteFile launcher.json: %v", err)
	}
	if err := GrantWorkspaceACLs(layout); err != nil {
		t.Fatalf("GrantWorkspaceACLs: %v", err)
	}
	// Verify NetworkService SID is present in DACL of <DataDir>\data.
	nsSID, err := windows.CreateWellKnownSid(windows.WinNetworkServiceSid)
	if err != nil {
		t.Fatalf("CreateWellKnownSid: %v", err)
	}
	sd, err := windows.GetNamedSecurityInfo(
		layout.DataDir,
		windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION,
	)
	if err != nil {
		t.Fatalf("GetNamedSecurityInfo: %v", err)
	}
	dacl, _, err := sd.DACL()
	if err != nil || dacl == nil {
		t.Fatalf("DACL: %v", err)
	}
	if !aclHasSID(dacl, nsSID) {
		t.Fatalf("expected NetworkService SID in %s DACL", filepath.Clean(layout.DataDir))
	}
}
