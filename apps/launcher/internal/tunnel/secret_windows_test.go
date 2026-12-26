//go:build windows

package tunnel

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestToken_RoundTripEncrypted(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tunnel", "token.dat")
	if tok, ok, err := LoadToken(path); tok != "" || ok || err != nil {
		t.Fatalf("missing file: ok=%v err=%v", ok, err)
	}
	if err := SaveToken(path, "secret-token", ScopeUser); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil || bytes.Contains(raw, []byte("secret-token")) {
		t.Fatalf("token stored in clear (err=%v)", err)
	}
	if tok, ok, err := LoadToken(path); tok != "secret-token" || !ok || err != nil {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if err := DeleteToken(path); err != nil {
		t.Fatal(err)
	}
	if err := DeleteToken(path); err != nil {
		t.Fatalf("second delete: %v", err)
	}
}

func TestToken_Unreadable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "token.dat")
	for _, content := range []string{"", "copied from another machine"} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, ok, err := LoadToken(path); !ok || !errors.Is(err, ErrTokenUnreadable) {
			t.Fatalf("%q: ok=%v err=%v", content, ok, err)
		}
	}
}

func TestTokenScopes(t *testing.T) {
	for _, scope := range []Scope{ScopeUser, ScopeMachine} {
		path := filepath.Join(t.TempDir(), "token.dat")
		if err := SaveToken(path, "secret-token", scope); err != nil {
			t.Fatal(err)
		}
		if tok, ok, err := LoadToken(path); tok != "secret-token" || !ok || err != nil {
			t.Fatalf("scope %v: ok=%v err=%v", scope, ok, err)
		}
		// The blob records which one it was: DPAPI flags follow two GUIDs.
		raw, err := os.ReadFile(path)
		if err != nil || (raw[40]&0x4 != 0) != (scope == ScopeMachine) {
			t.Fatalf("scope %v: blob flags %#x, %v", scope, raw[40], err)
		}
	}
}
