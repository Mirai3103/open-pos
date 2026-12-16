package backup

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
)

// SchemaProbe returns the installed server schema version (e.g. "000028_...sql").
type SchemaProbe func(ctx context.Context) (string, error)

// BinarySchemaProbe runs serverExe --schema-version with a 5-second timeout and caches by file mod time.
func BinarySchemaProbe(run CmdRunner, serverExe string) SchemaProbe {
	var mu sync.Mutex
	var cachedMod time.Time
	var cached string
	return func(ctx context.Context) (string, error) {
		if run == nil {
			return "", errors.New("open-pos.exe --schema-version: thiếu command runner")
		}
		st, err := os.Stat(serverExe)
		if err != nil {
			return "", err
		}
		mu.Lock()
		defer mu.Unlock()
		if cached != "" && st.ModTime().Equal(cachedMod) {
			return cached, nil
		}
		cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		out, err := run(cctx, serverExe, []string{"--schema-version"}, nil)
		if err != nil {
			return "", fmt.Errorf("open-pos.exe --schema-version: %w", err)
		}
		// Require single-line exact schema output; reject multiline or noisy stdout.
		v := strings.TrimSpace(string(out))
		if !ValidSchemaVersion(v) {
			return "", fmt.Errorf("open-pos.exe --schema-version trả về giá trị không hợp lệ")
		}
		cached, cachedMod = v, st.ModTime()
		return cached, nil
	}
}

// Inspection holds the verified metadata and preflight checks for a restore candidate archive.
type Inspection struct {
	Path             string
	Manifest         Manifest
	InstalledSchema  string
	SchemaFromLiveDB bool
	RequiredBytes    uint64
	FreeBytes        uint64
}

// Inspect runs every read-only restore preflight check from spec §6.1.
func (e *Engine) Inspect(ctx context.Context, path string, probe SchemaProbe) (Inspection, error) {
	ins := Inspection{Path: path}
	if e.d.Tools == nil {
		return ins, ErrMissingTools
	}
	if err := e.d.Tools.Available(); err != nil {
		if !errors.Is(err, ErrMissingTools) {
			return ins, fmt.Errorf("%w: %v", ErrMissingTools, err)
		}
		return ins, err
	}

	r, err := OpenArchive(path)
	if err != nil {
		return ins, err
	}
	defer r.Close()
	if err := r.Verify(nil); err != nil {
		return ins, err
	}
	ins.Manifest = r.Manifest()
	if err := os.MkdirAll(e.d.Layout.TmpDir, 0o755); err != nil {
		return ins, err
	}
	tf, err := os.CreateTemp(e.d.Layout.TmpDir, "inspect-*.dump")
	if err != nil {
		return ins, err
	}
	tmp := tf.Name()
	_ = tf.Close()
	defer os.Remove(tmp)
	if err := r.ExtractFile(EntryDump, tmp); err != nil {
		return ins, err
	}
	if err := e.d.Tools.ListArchive(ctx, tmp); err != nil {
		return ins, fmt.Errorf("%w: %v", ErrUnsupportedFormat, err)
	}

	installed := ""
	if probe != nil {
		if v, perr := probe(ctx); perr == nil {
			v = strings.TrimSpace(v)
			if ValidSchemaVersion(v) {
				installed = v
			}
		}
	}
	if installed == "" {
		v, qerr := e.d.Tools.QueryScalar(ctx, e.d.Database, "SELECT COALESCE(max(version), '') FROM schema_migrations")
		if qerr != nil || !ValidSchemaVersion(v) {
			return ins, ErrUnknownInstalledSchema
		}
		installed, ins.SchemaFromLiveDB = strings.TrimSpace(v), true
	}
	ins.InstalledSchema = installed
	cmp, err := CompareSchema(ins.Manifest.SchemaVersion, installed)
	if err != nil {
		return ins, fmt.Errorf("%w: %v", ErrUnsupportedFormat, err)
	}
	if cmp > 0 {
		return ins, ErrNewerSchema
	}

	dump, _ := ins.Manifest.File(EntryDump)
	ins.RequiredBytes = uint64(3 * dump.Size)
	if ins.Manifest.MediaBytes > 0 {
		ins.RequiredBytes += uint64(ins.Manifest.MediaBytes)
	}
	if free, ferr := e.d.FreeBytes(e.d.Layout.DataDir); ferr == nil {
		ins.FreeBytes = free
		if free < ins.RequiredBytes {
			return ins, fmt.Errorf("%w: cần %s, còn trống %s", ErrInsufficientSpace, HumanBytes(ins.RequiredBytes), HumanBytes(free))
		}
	}
	return ins, nil
}
