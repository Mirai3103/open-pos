package backup

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Location identifies which backup directory holds an archive entry.
type Location string

const (
	LocationLocal     Location = "local"
	LocationSecondary Location = "secondary"
)

// Entry describes one backup archive discovered in a backup location.
type Entry struct {
	Path          string
	Name          string
	Location      Location
	Kind          Kind
	CreatedAt     time.Time
	SizeBytes     int64
	AppVersion    string
	SchemaVersion string
	MediaCount    int
	Broken        bool
	BrokenReason  string
}

// NewestSuccess returns the newest non-broken entry whose kind counts as success.
func NewestSuccess(entries []Entry) (Entry, bool) {
	var best Entry
	found := false
	for _, e := range entries {
		if e.Broken || !e.Kind.CountsAsSuccess() {
			continue
		}
		if !found || e.CreatedAt.After(best.CreatedAt) {
			best, found = e, true
		}
	}
	return best, found
}

// ReadEntry builds an Entry from a file whose name parses as a backup name.
// Unreadable archives are returned with Broken=true.
func ReadEntry(path string, loc Location, tz *time.Location) (Entry, bool) {
	name := filepath.Base(path)
	kind, at, ok := ParseFileName(name, tz)
	if !ok {
		return Entry{}, false
	}
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return Entry{}, false
	}
	e := Entry{Path: path, Name: name, Location: loc, Kind: kind, CreatedAt: at, SizeBytes: info.Size()}
	r, err := OpenArchive(path)
	if err != nil {
		e.Broken, e.BrokenReason = true, err.Error()
		return e, true
	}
	m := r.Manifest()
	_ = r.Close()
	e.AppVersion, e.SchemaVersion, e.MediaCount = m.AppVersion, m.SchemaVersion, m.MediaCount
	return e, true
}

// Scan reads all recognized backup entries in dir, sorted newest first.
// A missing directory returns nil, nil.
func Scan(dir string, loc Location, tz *time.Location) ([]Entry, error) {
	des, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []Entry
	for _, de := range des {
		if de.IsDir() {
			continue
		}
		if e, ok := ReadEntry(filepath.Join(dir, de.Name()), loc, tz); ok {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

// Listed combines local and secondary availability for a single backup file name.
type Listed struct {
	Entry
	OnLocal       bool
	OnSecondary   bool
	SecondaryPath string
}

// Merge joins local and secondary entries by file name, newest first.
func Merge(local, secondary []Entry) []Listed {
	byName := map[string]*Listed{}
	var order []*Listed
	for _, e := range local {
		l := &Listed{Entry: e, OnLocal: true}
		byName[e.Name] = l
		order = append(order, l)
	}
	for _, e := range secondary {
		if l, ok := byName[e.Name]; ok {
			l.OnSecondary, l.SecondaryPath = true, e.Path
			continue
		}
		l := &Listed{Entry: e, OnSecondary: true, SecondaryPath: e.Path}
		byName[e.Name] = l
		order = append(order, l)
	}
	sort.SliceStable(order, func(i, j int) bool { return order[i].CreatedAt.After(order[j].CreatedAt) })
	out := make([]Listed, len(order))
	for i, l := range order {
		out[i] = *l
	}
	return out
}

// CleanupPartials removes *.part files older than olderThan from each dir (non-recursive).
func CleanupPartials(now time.Time, olderThan time.Duration, dirs ...string) {
	for _, dir := range dirs {
		des, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, de := range des {
			if de.IsDir() || !strings.HasSuffix(de.Name(), ".part") {
				continue
			}
			info, err := de.Info()
			if err == nil && now.Sub(info.ModTime()) > olderThan {
				_ = os.Remove(filepath.Join(dir, de.Name()))
			}
		}
	}
}
