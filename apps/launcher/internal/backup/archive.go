package backup

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// Writer writes a .opbak archive sequentially using zip.Store and computes per-entry SHA-256 checksums.
type Writer struct {
	path  string
	f     *os.File
	zw    *zip.Writer
	files []ManifestFile
	done  bool
}

// NewWriter creates path exclusively; callers write to a ".part" path and rename after Finish.
func NewWriter(p string) (*Writer, error) {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, fmt.Errorf("tạo tệp sao lưu: %w", err)
	}
	return &Writer{path: p, f: f, zw: zip.NewWriter(f)}, nil
}

// AddFile streams src into the archive under name with zip.Store and records its size and SHA-256 digest.
func (w *Writer) AddFile(name string, src io.Reader) (ManifestFile, error) {
	if !validEntryName(name) || name == EntryManifest {
		return ManifestFile{}, fmt.Errorf("%w: %q", ErrUnsafePath, name)
	}
	dst, err := w.zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store, Modified: time.Now()})
	if err != nil {
		return ManifestFile{}, err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(dst, h), src)
	if err != nil {
		return ManifestFile{}, fmt.Errorf("ghi %s: %w", name, err)
	}
	mf := ManifestFile{Path: name, Size: n, SHA256: hex.EncodeToString(h.Sum(nil))}
	w.files = append(w.files, mf)
	return mf, nil
}

// Files returns a copy of the manifest entries recorded so far.
func (w *Writer) Files() []ManifestFile { return append([]ManifestFile(nil), w.files...) }

// Finish writes manifest.json last, flushes, fsyncs and closes the file.
func (w *Writer) Finish(m Manifest) error {
	m.Files = w.Files()
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	dst, err := w.zw.CreateHeader(&zip.FileHeader{Name: EntryManifest, Method: zip.Store, Modified: time.Now()})
	if err != nil {
		return err
	}
	if _, err := dst.Write(raw); err != nil {
		return err
	}
	if err := w.zw.Close(); err != nil {
		return err
	}
	if err := w.f.Sync(); err != nil {
		return err
	}
	w.done = true
	return w.f.Close()
}

// Abort closes and removes an unfinished archive. Safe to call after Finish (no-op).
func (w *Writer) Abort() {
	if w.done {
		return
	}
	_ = w.zw.Close()
	_ = w.f.Close()
	_ = os.Remove(w.path)
	w.done = true
}

// Reader reads and verifies .opbak archives while guarding against path traversal.
type Reader struct {
	zr       *zip.ReadCloser
	manifest Manifest
	entries  map[string]*zip.File
}

// OpenArchive opens a .opbak archive, validates all entry paths, and parses and validates manifest.json.
func OpenArchive(p string) (*Reader, error) {
	zr, err := zip.OpenReader(p)
	if err != nil {
		if errors.Is(err, zip.ErrInsecurePath) {
			if zr != nil {
				_ = zr.Close()
			}
			return nil, fmt.Errorf("%w: %v", ErrUnsafePath, err)
		}
		return nil, fmt.Errorf("%w: %v", ErrUnsupportedFormat, err)
	}
	r := &Reader{zr: zr, entries: make(map[string]*zip.File, len(zr.File))}
	for _, f := range zr.File {
		if !validEntryName(f.Name) {
			_ = zr.Close()
			return nil, fmt.Errorf("%w: %q", ErrUnsafePath, f.Name)
		}
		if _, dup := r.entries[f.Name]; dup {
			_ = zr.Close()
			return nil, fmt.Errorf("%w: trùng mục %q", ErrUnsupportedFormat, f.Name)
		}
		r.entries[f.Name] = f
	}
	mf, ok := r.entries[EntryManifest]
	if !ok {
		_ = zr.Close()
		return nil, fmt.Errorf("%w: thiếu %s", ErrUnsupportedFormat, EntryManifest)
	}
	rc, err := mf.Open()
	if err != nil {
		_ = zr.Close()
		return nil, err
	}
	defer rc.Close()
	if err := json.NewDecoder(io.LimitReader(rc, 64<<20)).Decode(&r.manifest); err != nil {
		_ = zr.Close()
		return nil, fmt.Errorf("%w: manifest: %v", ErrUnsupportedFormat, err)
	}
	if err := r.manifest.Validate(); err != nil {
		_ = zr.Close()
		return nil, err
	}
	for _, f := range r.manifest.Files {
		if !validEntryName(f.Path) {
			_ = zr.Close()
			return nil, fmt.Errorf("%w: %q", ErrUnsafePath, f.Path)
		}
	}
	return r, nil
}

// Manifest returns the parsed manifest from the archive.
func (r *Reader) Manifest() Manifest { return r.manifest }

// Close closes the underlying zip reader.
func (r *Reader) Close() error { return r.zr.Close() }

func (r *Reader) totalBytes() int64 {
	var t int64
	for _, f := range r.manifest.Files {
		t += f.Size
	}
	return t
}

// Verify checks every declared file exists with matching size and SHA256 and
// that the archive holds no undeclared entries.
func (r *Reader) Verify(progress func(done, total int64)) error {
	declared := make(map[string]bool, len(r.manifest.Files)+1)
	declared[EntryManifest] = true
	total, done := r.totalBytes(), int64(0)
	for _, mf := range r.manifest.Files {
		declared[mf.Path] = true
		n, err := r.hashEntry(mf, io.Discard)
		if err != nil {
			return err
		}
		done += n
		if progress != nil {
			progress(done, total)
		}
	}
	for name := range r.entries {
		if !declared[name] {
			return fmt.Errorf("%w: mục không khai báo %q", ErrChecksumMismatch, name)
		}
	}
	return nil
}

func (r *Reader) hashEntry(mf ManifestFile, dst io.Writer) (int64, error) {
	zf, ok := r.entries[mf.Path]
	if !ok {
		return 0, fmt.Errorf("%w: thiếu %q", ErrChecksumMismatch, mf.Path)
	}
	rc, err := zf.Open()
	if err != nil {
		return 0, err
	}
	defer rc.Close()
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(dst, h), rc)
	if err != nil {
		if errors.Is(err, zip.ErrChecksum) {
			return n, fmt.Errorf("%w: %s", ErrChecksumMismatch, mf.Path)
		}
		return n, err
	}
	if n != mf.Size || hex.EncodeToString(h.Sum(nil)) != mf.SHA256 {
		return n, fmt.Errorf("%w: %s", ErrChecksumMismatch, mf.Path)
	}
	return n, nil
}

// ExtractFile streams one declared entry to dst, verifying its checksum.
func (r *Reader) ExtractFile(name, dst string) error {
	mf, ok := r.manifest.File(name)
	if !ok {
		return fmt.Errorf("%w: thiếu %q", ErrUnsupportedFormat, name)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := r.hashEntry(mf, f); err != nil {
		_ = f.Close()
		_ = os.Remove(dst)
		return err
	}
	return f.Close()
}

// ExtractMedia writes every media/ entry under destDir (Zip Slip guarded).
func (r *Reader) ExtractMedia(destDir string, progress func(done, total int64)) error {
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return err
	}
	var total, done int64
	for _, mf := range r.manifest.Files {
		if strings.HasPrefix(mf.Path, MediaPrefix) {
			total += mf.Size
		}
	}
	for _, mf := range r.manifest.Files {
		rel, ok := strings.CutPrefix(mf.Path, MediaPrefix)
		if !ok {
			continue
		}
		target, err := safeJoin(destDir, rel)
		if err != nil {
			return err
		}
		if err := r.ExtractFile(mf.Path, target); err != nil {
			return err
		}
		done += mf.Size
		if progress != nil {
			progress(done, total)
		}
	}
	return nil
}

func validEntryName(name string) bool {
	if name == "" || strings.ContainsAny(name, `\:`) || strings.HasPrefix(name, "/") {
		return false
	}
	if path.Clean(name) != name {
		return false
	}
	for _, seg := range strings.Split(name, "/") {
		if seg == ".." || seg == "." || seg == "" {
			return false
		}
	}
	return true
}

func safeJoin(root, rel string) (string, error) {
	if !validEntryName(rel) {
		return "", fmt.Errorf("%w: %q", ErrUnsafePath, rel)
	}
	target := filepath.Join(root, filepath.FromSlash(rel))
	r, err := filepath.Rel(root, target)
	if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) || filepath.IsAbs(r) {
		return "", fmt.Errorf("%w: %q", ErrUnsafePath, rel)
	}
	return target, nil
}

func sha256Hex(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
