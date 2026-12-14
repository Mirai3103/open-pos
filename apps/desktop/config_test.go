package main

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestNormalizeServerURL(t *testing.T) {
	valid := map[string]string{
		"http://192.168.1.50:8080":    "http://192.168.1.50:8080",
		"http://192.168.1.50:8080/":   "http://192.168.1.50:8080",
		" https://pos.local:8443/// ": "https://pos.local:8443",
	}
	for in, want := range valid {
		_, got, err := NormalizeServerURL(in)
		if err != nil {
			t.Fatalf("NormalizeServerURL(%q) unexpected error: %v", in, err)
		}
		if got != want {
			t.Errorf("NormalizeServerURL(%q) = %q, want %q", in, got, want)
		}
	}

	invalid := []string{
		"",
		"192.168.1.50:8080",
		"ftp://192.168.1.50:8080",
		"http://user:pass@192.168.1.50:8080",
		"http://192.168.1.50:8080?x=1",
		"http://192.168.1.50:8080#frag",
		"http://",
		"http://:8080",
	}
	for _, in := range invalid {
		if _, _, err := NormalizeServerURL(in); err == nil {
			t.Errorf("NormalizeServerURL(%q) expected error, got nil", in)
		}
	}
}

func TestConfigStoreLoadSaveAndEnvPrecedence(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "Open POS", "config.json")

	// Unconfigured initially
	store := NewConfigStore(cfgPath, "")
	st, err := store.Load()
	if err != nil {
		t.Fatalf("Load unconfigured: %v", err)
	}
	if st.ServerURL != "" || st.LockedByEnv {
		t.Fatalf("expected empty unlocked state, got %+v", st)
	}

	// Save persists atomically and reloads
	saved, err := store.SaveServerURL("http://192.168.1.50:8080/")
	if err != nil {
		t.Fatalf("SaveServerURL: %v", err)
	}
	if saved.ServerURL != "http://192.168.1.50:8080" {
		t.Fatalf("saved.ServerURL = %q", saved.ServerURL)
	}

	reloaded, err := NewConfigStore(cfgPath, "").Load()
	if err != nil {
		t.Fatalf("Reload: %v", err)
	}
	if reloaded.ServerURL != "http://192.168.1.50:8080" {
		t.Fatalf("reloaded.ServerURL = %q", reloaded.ServerURL)
	}

	// Second save overwrites existing config.json cleanly on Windows
	overwritten, err := store.SaveServerURL("http://192.168.1.99:8080/")
	if err != nil {
		t.Fatalf("SaveServerURL overwrite: %v", err)
	}
	if overwritten.ServerURL != "http://192.168.1.99:8080" {
		t.Fatalf("overwritten.ServerURL = %q", overwritten.ServerURL)
	}
	reloaded2, err := NewConfigStore(cfgPath, "").Load()
	if err != nil {
		t.Fatalf("Reload after overwrite: %v", err)
	}
	if reloaded2.ServerURL != "http://192.168.1.99:8080" {
		t.Fatalf("reloaded2.ServerURL = %q", reloaded2.ServerURL)
	}

	// Env override wins and locks saves
	envStore := NewConfigStore(cfgPath, "http://10.0.0.5:8080/")
	envState, err := envStore.Load()
	if err != nil {
		t.Fatalf("Load with env: %v", err)
	}
	if envState.ServerURL != "http://10.0.0.5:8080" || !envState.LockedByEnv {
		t.Fatalf("unexpected envState: %+v", envState)
	}
	if _, err := envStore.SaveServerURL("http://192.168.1.60:8080"); !errors.Is(err, ErrLockedByEnv) {
		t.Fatalf("expected ErrLockedByEnv, got %v", err)
	}
}
