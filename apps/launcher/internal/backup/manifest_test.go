package backup

import (
	"errors"
	"testing"
	"time"
)

func TestFileNameRoundTrip(t *testing.T) {
	loc := time.FixedZone("ICT", 7*3600)
	at := time.Date(2026, 12, 16, 23, 59, 0, 0, loc)
	name := FileName(KindAuto, at)
	if name != "openpos-20261216-235900-auto.opbak" {
		t.Fatalf("name = %q", name)
	}
	kind, got, ok := ParseFileName(name, loc)
	if !ok || kind != KindAuto || !got.Equal(at) {
		t.Fatalf("parse = %v %v %v", kind, got, ok)
	}
}

func TestParseFileNameRejectsForeignNames(t *testing.T) {
	loc := time.UTC
	for _, n := range []string{"notes.txt", "openpos-2026-auto.opbak", "openpos-20261216-235900-weird.opbak", "openpos-20261216-235900-auto.opbak.part"} {
		if _, _, ok := ParseFileName(n, loc); ok {
			t.Errorf("ParseFileName(%q) ok, want false", n)
		}
	}
}

func TestKindPredicates(t *testing.T) {
	if !KindAuto.Retained() || !KindPreStop.Retained() || KindManual.Retained() || KindSafety.Retained() {
		t.Fatal("Retained mismatch")
	}
	if KindSafety.CountsAsSuccess() || !KindManual.CountsAsSuccess() {
		t.Fatal("CountsAsSuccess mismatch")
	}
	if Kind("x").Valid() {
		t.Fatal("unknown kind valid")
	}
}

func TestCompareSchema(t *testing.T) {
	c, err := CompareSchema("000028_a.sql", "000027_b.sql")
	if err != nil || c != 1 {
		t.Fatalf("got %d %v", c, err)
	}
	c, err = CompareSchema("000026_a.sql", "000027_b.sql")
	if err != nil || c != -1 {
		t.Fatalf("got %d %v", c, err)
	}
	c, err = CompareSchema("000027_b.sql", "000027_c.sql")
	if err != nil || c != 0 {
		t.Fatalf("same prefix compare = %d, err = %v", c, err)
	}
	if _, err := CompareSchema("bad", "000001_x.sql"); err == nil {
		t.Fatal("expected error")
	}
	if _, err := CompareSchema("000001_x.sql", "bad"); err == nil {
		t.Fatal("expected error for second arg")
	}
}

func validManifest() Manifest {
	return Manifest{
		FormatVersion: FormatVersion, Kind: KindManual, CreatedAt: time.Now().UTC(),
		SchemaVersion: "000028_use_uuidv7_defaults.sql", Database: "cafe_pos",
		Files: []ManifestFile{{Path: EntryDump, Size: 1, SHA256: "00"}},
	}
}

func TestManifestValidate(t *testing.T) {
	if err := validManifest().Validate(); err != nil {
		t.Fatalf("valid manifest: %v", err)
	}
	m := validManifest()
	m.FormatVersion = 2
	if err := m.Validate(); !errors.Is(err, ErrUnsupportedFormat) {
		t.Fatalf("want ErrUnsupportedFormat, got %v", err)
	}
	m = validManifest()
	m.Kind = Kind("invalid")
	if err := m.Validate(); !errors.Is(err, ErrUnsupportedFormat) {
		t.Fatalf("invalid kind: %v", err)
	}
	m = validManifest()
	m.SchemaVersion = ""
	if err := m.Validate(); !errors.Is(err, ErrUnsupportedFormat) {
		t.Fatalf("missing schema: %v", err)
	}
	m = validManifest()
	m.Files = nil
	if err := m.Validate(); !errors.Is(err, ErrUnsupportedFormat) {
		t.Fatalf("missing dump: %v", err)
	}
}

func TestSentinelErrorsDistinct(t *testing.T) {
	errs := []error{
		ErrUnsupportedFormat,
		ErrChecksumMismatch,
		ErrUnsafePath,
		ErrNewerSchema,
		ErrUnknownInstalledSchema,
		ErrMissingTools,
		ErrPostgresNotRunning,
		ErrInsufficientSpace,
		ErrVerifyFailed,
		ErrBusy,
		ErrSafetyBackupFailed,
		ErrRestoreRolledBack,
		ErrProtectedBackup,
	}
	for i := range errs {
		if errs[i] == nil {
			t.Fatalf("err[%d] is nil", i)
		}
		for j := i + 1; j < len(errs); j++ {
			if errors.Is(errs[i], errs[j]) {
				t.Fatalf("err[%d] == err[%d]", i, j)
			}
		}
	}
}
