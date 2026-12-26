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
	if err := SaveToken(path, "secret-token"); err != nil {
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
