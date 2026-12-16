package backup

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Kind identifies why a backup archive was created and governs retention and schedule resets.
type Kind string

const (
	KindManual  Kind = "manual"
	KindAuto    Kind = "auto"
	KindPreStop Kind = "prestop"
	KindSafety  Kind = "safety"
)

// Valid reports whether k is a known backup kind.
func (k Kind) Valid() bool {
	switch k {
	case KindManual, KindAuto, KindPreStop, KindSafety:
		return true
	}
	return false
}

// Retained reports whether retention may delete backups of this kind.
func (k Kind) Retained() bool { return k == KindAuto || k == KindPreStop }

// CountsAsSuccess reports whether a backup of this kind resets the schedule.
func (k Kind) CountsAsSuccess() bool { return k.Valid() && k != KindSafety }

const (
	FileExt        = ".opbak"
	FormatVersion  = 1
	EntryManifest  = "manifest.json"
	EntryDump      = "db.dump"
	MediaPrefix    = "media/"
	nameTimeLayout = "20060102-150405"
)

var fileNameRe = regexp.MustCompile(`^openpos-(\d{8}-\d{6})-([a-z]+)\.opbak$`)

// FileName formats the archive filename for kind at timestamp at.
func FileName(kind Kind, at time.Time) string {
	return "openpos-" + at.Format(nameTimeLayout) + "-" + string(kind) + FileExt
}

// ParseFileName extracts the backup kind and timestamp from an archive filename using loc.
func ParseFileName(name string, loc *time.Location) (Kind, time.Time, bool) {
	m := fileNameRe.FindStringSubmatch(name)
	if m == nil {
		return "", time.Time{}, false
	}
	kind := Kind(m[2])
	if !kind.Valid() {
		return "", time.Time{}, false
	}
	if loc == nil {
		loc = time.Local
	}
	at, err := time.ParseInLocation(nameTimeLayout, m[1], loc)
	if err != nil {
		return "", time.Time{}, false
	}
	return kind, at, true
}

// ManifestFile describes a single payload entry inside an archive and its expected SHA-256 digest.
type ManifestFile struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// Manifest stores archive metadata and payload checksums written to manifest.json.
type Manifest struct {
	FormatVersion  int            `json:"format_version"`
	Kind           Kind           `json:"kind"`
	CreatedAt      time.Time      `json:"created_at"`
	CreatedAtLocal string         `json:"created_at_local"`
	AppVersion     string         `json:"app_version"`
	SchemaVersion  string         `json:"schema_version"`
	PGVersion      string         `json:"pg_version"`
	Database       string         `json:"database"`
	MediaCount     int            `json:"media_count"`
	MediaBytes     int64          `json:"media_bytes"`
	Files          []ManifestFile `json:"files"`
}

// File looks up an archive entry by its normalized relative path.
func (m Manifest) File(path string) (ManifestFile, bool) {
	for _, f := range m.Files {
		if f.Path == path {
			return f, true
		}
	}
	return ManifestFile{}, false
}

// Validate checks that the manifest version, kind, schema version, and required db.dump entry are valid.
func (m Manifest) Validate() error {
	if m.FormatVersion != FormatVersion {
		return fmt.Errorf("%w: format_version %d", ErrUnsupportedFormat, m.FormatVersion)
	}
	if !m.Kind.Valid() {
		return fmt.Errorf("%w: kind %q", ErrUnsupportedFormat, m.Kind)
	}
	if !ValidSchemaVersion(m.SchemaVersion) {
		return fmt.Errorf("%w: thiếu hoặc sai schema_version", ErrUnsupportedFormat)
	}
	if _, ok := m.File(EntryDump); !ok {
		return fmt.Errorf("%w: thiếu %s", ErrUnsupportedFormat, EntryDump)
	}
	return nil
}

var schemaRe = regexp.MustCompile(`^(\d{6})_.+\.sql$`)

// ValidSchemaVersion reports whether v matches the 6-digit migration filename format.
func ValidSchemaVersion(v string) bool { return schemaRe.MatchString(strings.TrimSpace(v)) }

// SchemaSeq parses the 6-digit numeric prefix of a migration schema version.
func SchemaSeq(v string) (int, error) {
	m := schemaRe.FindStringSubmatch(strings.TrimSpace(v))
	if m == nil {
		return 0, fmt.Errorf("schema version không hợp lệ: %q", v)
	}
	return strconv.Atoi(m[1])
}

// CompareSchema returns -1, 0, +1 comparing a to b by numeric prefix.
func CompareSchema(a, b string) (int, error) {
	sa, err := SchemaSeq(a)
	if err != nil {
		return 0, err
	}
	sb, err := SchemaSeq(b)
	if err != nil {
		return 0, err
	}
	switch {
	case sa < sb:
		return -1, nil
	case sa > sb:
		return 1, nil
	}
	return 0, nil
}
