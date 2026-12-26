package winservice

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultNames(t *testing.T) {
	cases := []struct {
		appName    string
		wantPG     string
		wantServer string
		wantPGDisp string
	}{
		{"Open POS", "OpenPOS-PostgreSQL", "OpenPOS-Server", "Open POS PostgreSQL"},
		{"The MAY Coffee", "TheMAYCoffee-PostgreSQL", "TheMAYCoffee-Server", "The MAY Coffee PostgreSQL"},
		{"Quán Cà Phê 123!", "QuanCaPhe123-PostgreSQL", "QuanCaPhe123-Server", "Quán Cà Phê 123! PostgreSQL"},
		{"   !!!   ", "OpenPOS-PostgreSQL", "OpenPOS-Server", "Open POS PostgreSQL"},
		{"", "OpenPOS-PostgreSQL", "OpenPOS-Server", "Open POS PostgreSQL"},
		{strings.Repeat("A", 50), strings.Repeat("A", 32) + "-PostgreSQL", strings.Repeat("A", 32) + "-Server", strings.Repeat("A", 50) + " PostgreSQL"},
	}
	for _, tc := range cases {
		got := DefaultNames(tc.appName)
		if got.PostgresName != tc.wantPG {
			t.Errorf("DefaultNames(%q).PostgresName = %q, want %q", tc.appName, got.PostgresName, tc.wantPG)
		}
		if got.ServerName != tc.wantServer {
			t.Errorf("DefaultNames(%q).ServerName = %q, want %q", tc.appName, got.ServerName, tc.wantServer)
		}
		if got.PostgresDisplay != tc.wantPGDisp {
			t.Errorf("DefaultNames(%q).PostgresDisplay = %q, want %q", tc.appName, got.PostgresDisplay, tc.wantPGDisp)
		}
	}
}

func TestAgentName(t *testing.T) {
	names := DefaultNames("Open POS")
	if names.AgentName != "OpenPOS-Agent" || AgentAccount(names.AgentName) != `NT SERVICE\OpenPOS-Agent` {
		t.Fatalf("names = %+v", names)
	}
}

func TestResolveNames_PreservesStoredNames(t *testing.T) {
	got := ResolveNames("New Brand", "OldPOS-PostgreSQL", "OldPOS-Server", "OldPOS-Agent")
	if got.PostgresName != "OldPOS-PostgreSQL" || got.ServerName != "OldPOS-Server" || got.AgentName != "OldPOS-Agent" {
		t.Fatalf("ResolveNames did not preserve stored names: %+v", got)
	}
	if got.ServerDisplay != "New Brand Server" {
		t.Fatalf("ServerDisplay = %q", got.ServerDisplay)
	}
}

func TestMatchesWorkspaceBinaryPath(t *testing.T) {
	spacedRoot := filepath.Join(`C:\Open POS Data`, "store 1")
	spacedShim := filepath.Join(spacedRoot, "runtime", "service", "open-pos-service.exe")
	spacedBinPath := BuildServiceBinaryPath(spacedShim, RoleServer, spacedRoot)

	if !MatchesWorkspaceBinaryPath(spacedBinPath, spacedShim, RoleServer, spacedRoot) {
		t.Fatalf("expected match for spaced quoted path %q", spacedBinPath)
	}
	if MatchesWorkspaceBinaryPath(spacedBinPath, spacedShim, RolePostgres, spacedRoot) {
		t.Fatalf("wrong role must not match")
	}
	if MatchesWorkspaceBinaryPath(spacedBinPath, spacedShim, RoleServer, `C:\OtherDir`) {
		t.Fatalf("other data dir must not match")
	}

	// Simulate mgr.CreateService / windows.EscapeArg output when paths have no spaces
	// (unquoted --data-dir and/or unquoted exe path).
	compactRoot := `C:\OpenPOS`
	compactShim := filepath.Join(compactRoot, "runtime", "service", "open-pos-service.exe")
	escapeArgForm := `"` + compactShim + `" --service-host --role=server --data-dir ` + compactRoot
	if !MatchesWorkspaceBinaryPath(escapeArgForm, compactShim, RoleServer, compactRoot) {
		t.Fatalf("expected match for EscapeArg unquoted data-dir form %q", escapeArgForm)
	}

	allUnquotedForm := compactShim + ` --service-host --role=postgres --data-dir ` + compactRoot
	if !MatchesWorkspaceBinaryPath(allUnquotedForm, compactShim, RolePostgres, compactRoot) {
		t.Fatalf("expected match for fully unquoted space-free form %q", allUnquotedForm)
	}

	// Case-insensitive path matching and alternate --role / --data-dir= forms.
	caseAlt := `"c:\openpos\runtime\service\OPEN-POS-SERVICE.EXE" --service-host --role server --data-dir=c:\openpos`
	if !MatchesWorkspaceBinaryPath(caseAlt, compactShim, RoleServer, compactRoot) {
		t.Fatalf("expected case-insensitive match for %q", caseAlt)
	}
	// Mixed forward/backslash separators also match regardless of host OS.
	slashAlt := `"c:/openpos/runtime/service/open-pos-service.exe" --service-host --role=server --data-dir "c:/openpos/"`
	if !MatchesWorkspaceBinaryPath(slashAlt, compactShim, RoleServer, compactRoot) {
		t.Fatalf("expected separator-normalized match for %q", slashAlt)
	}

	// Reject mismatches, extra tokens, missing flags, or malformed quotes.
	badCases := []struct {
		name    string
		binPath string
		shim    string
		role    string
		root    string
	}{
		{"extra flag", escapeArgForm + " --extra", compactShim, RoleServer, compactRoot},
		{"extra positional", escapeArgForm + " stray", compactShim, RoleServer, compactRoot},
		{"duplicate flag", escapeArgForm + " --service-host", compactShim, RoleServer, compactRoot},
		{"missing service-host", `"` + compactShim + `" --role=server --data-dir ` + compactRoot, compactShim, RoleServer, compactRoot},
		{"wrong exe", `"C:\Other\open-pos-service.exe" --service-host --role=server --data-dir ` + compactRoot, compactShim, RoleServer, compactRoot},
		{"unclosed quote", `"` + compactShim + `" --service-host --role=server --data-dir "` + compactRoot, compactShim, RoleServer, compactRoot},
		{"empty", "", compactShim, RoleServer, compactRoot},
	}
	for _, tc := range badCases {
		if MatchesWorkspaceBinaryPath(tc.binPath, tc.shim, tc.role, tc.root) {
			t.Errorf("%s: expected false for %q", tc.name, tc.binPath)
		}
	}
}
