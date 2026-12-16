package bootstrap

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

func TestInitPostgresCluster_IdempotentAndCleansPwFile(t *testing.T) {
	layout := workspace.NewLayout(t.TempDir())
	_ = layout.EnsureDirs()

	var capturedArgs []string
	var pwFileObserved string
	runner := func(_ context.Context, name string, args []string, _ []string) ([]byte, error) {
		capturedArgs = append([]string(nil), args...)
		for _, a := range args {
			if p, ok := strings.CutPrefix(a, "--pwfile="); ok {
				pwFileObserved = p
				raw, err := os.ReadFile(p)
				if err != nil || string(raw) != "secretpw" {
					t.Errorf("unexpected pwfile content: %q err=%v", string(raw), err)
				}
			}
		}
		_ = os.MkdirAll(layout.PGDataDir, 0o755)
		_ = os.WriteFile(filepath.Join(layout.PGDataDir, "PG_VERSION"), []byte("18\n"), 0o644)
		_ = os.WriteFile(filepath.Join(layout.PGDataDir, "postgresql.conf"), []byte("# base\n"), 0o644)
		return []byte("ok"), nil
	}

	if err := InitPostgresCluster(context.Background(), runner, layout, 5439, "cafe_pos", "secretpw"); err != nil {
		t.Fatalf("InitPostgresCluster error = %v", err)
	}
	if !slices.Contains(capturedArgs, "--locale-provider=builtin") || !slices.Contains(capturedArgs, "--auth=scram-sha-256") {
		t.Errorf("missing expected PG 18 initdb flags: %v", capturedArgs)
	}
	if pwFileObserved == "" {
		t.Fatalf("expected --pwfile argument")
	}
	if _, err := os.Stat(pwFileObserved); !os.IsNotExist(err) {
		t.Errorf("temp pwfile was not deleted: %s", pwFileObserved)
	}
	conf, _ := os.ReadFile(filepath.Join(layout.PGDataDir, "postgresql.conf"))
	if !strings.Contains(string(conf), "listen_addresses = '127.0.0.1'") || !strings.Contains(string(conf), "port = 5439") {
		t.Errorf("unexpected postgresql.conf:\n%s", string(conf))
	}

	// Second call skips initdb because PG_VERSION already exists, but still
	// keeps the launcher-managed block up to date without duplicating it.
	called := false
	err := InitPostgresCluster(context.Background(), func(context.Context, string, []string, []string) ([]byte, error) {
		called = true
		return nil, nil
	}, layout, 5440, "cafe_pos", "secretpw")
	if err != nil || called {
		t.Fatalf("expected idempotent skip, called=%v err=%v", called, err)
	}
	conf, _ = os.ReadFile(filepath.Join(layout.PGDataDir, "postgresql.conf"))
	if strings.Count(string(conf), "# Managed by Open POS Launcher") != 1 {
		t.Fatalf("managed block duplicated:\n%s", string(conf))
	}
	if !strings.Contains(string(conf), "port = 5440") || strings.Contains(string(conf), "port = 5439") {
		t.Fatalf("managed port not updated:\n%s", string(conf))
	}
}

func TestValidateManagerInputAndBootstrapHTTP(t *testing.T) {
	errs := ValidateManagerInput(ManagerInput{DisplayName: "A", LoginCode: "x!", Pin: "12a4", ConfirmPin: "9999"})
	if len(errs) != 4 {
		t.Fatalf("expected 4 field errors, got %+v", errs)
	}

	valid := ManagerInput{DisplayName: "Quản lý quán", LoginCode: "MGR01", Pin: "123456", ConfirmPin: "123456"}
	if errs := ValidateManagerInput(valid); len(errs) != 0 {
		t.Fatalf("unexpected validation errors: %+v", errs)
	}

	var status int = http.StatusCreated
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/auth/bootstrap" || r.Method != http.MethodPost {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["login_code"] != "MGR01" || body["pin"] != "123456" {
			t.Errorf("unexpected payload: %+v", body)
		}
		w.WriteHeader(status)
	}))
	defer srv.Close()

	if err := BootstrapManager(context.Background(), srv.Client(), srv.URL, valid); err != nil {
		t.Fatalf("201 bootstrap failed: %v", err)
	}
	status = http.StatusConflict
	if err := BootstrapManager(context.Background(), srv.Client(), srv.URL, valid); err != nil {
		t.Fatalf("409 idempotent bootstrap failed: %v", err)
	}
}

func TestEnsureDatabaseEnvAndAlreadyExists(t *testing.T) {
	layout := workspace.NewLayout(t.TempDir())
	var gotEnv []string
	var gotArgs []string
	runner := func(_ context.Context, _ string, args []string, env []string) ([]byte, error) {
		gotArgs = append([]string(nil), args...)
		gotEnv = append([]string(nil), env...)
		return []byte("createdb: database creation failed: ERROR: database \"cafe_pos\" already exists"), errors.New("exit status 1")
	}
	if err := EnsureDatabase(context.Background(), runner, layout, 5439, "cafe_pos", "secretpw", "cafe_pos"); err != nil {
		t.Fatalf("EnsureDatabase should ignore already exists: %v", err)
	}
	if !slices.Contains(gotEnv, "PGPASSWORD=secretpw") {
		t.Errorf("PGPASSWORD missing from env")
	}
	if slices.Contains(gotArgs, "secretpw") {
		t.Errorf("password leaked into args: %v", gotArgs)
	}
	if !slices.Contains(gotArgs, "cafe_pos") {
		t.Errorf("db name missing from args: %v", gotArgs)
	}
}

func TestBootstrapManagerRejectsFailureWithoutLeakingPin(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("boom"))
	}))
	defer srv.Close()
	valid := ManagerInput{DisplayName: "Quản lý quán", LoginCode: "MGR01", Pin: "123456", ConfirmPin: "123456"}
	err := BootstrapManager(context.Background(), srv.Client(), srv.URL, valid)
	if err == nil {
		t.Fatalf("expected error on HTTP 500")
	}
	if strings.Contains(err.Error(), "123456") {
		t.Errorf("PIN leaked in error: %v", err)
	}
}
