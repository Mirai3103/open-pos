package backup

import (
	"math"
	"sort"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
)

// Policy defines tiered backup retention windows.
type Policy struct {
	KeepAll       time.Duration
	KeepDailyDays int
}

// PolicyFromConfig builds a Policy from BackupConfig retention settings.
func PolicyFromConfig(b config.BackupConfig) Policy {
	return Policy{KeepAll: time.Duration(b.KeepAllHours) * time.Hour, KeepDailyDays: b.KeepDailyDays}
}

func dayStart(t time.Time, loc *time.Location) time.Time {
	y, m, d := t.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, loc)
}

// Prune returns the entries of one location that retention should delete.
// Only auto/prestop entries are candidates; the newest successful entry is never returned.
func Prune(entries []Entry, now time.Time, loc *time.Location, p Policy) []Entry {
	if loc == nil {
		loc = time.Local
	}
	newest, hasNewest := NewestSuccess(entries)
	keptDays := map[time.Time]bool{}
	if hasNewest {
		keptDays[dayStart(newest.CreatedAt, loc)] = true
	}
	var cands []Entry
	for _, e := range entries {
		if !e.Kind.Retained() || (hasNewest && e.Path == newest.Path) {
			continue
		}
		cands = append(cands, e)
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].CreatedAt.After(cands[j].CreatedAt) })

	today := dayStart(now, loc)
	var del []Entry
	for _, e := range cands {
		day := dayStart(e.CreatedAt, loc)
		if now.Sub(e.CreatedAt) < p.KeepAll {
			if !e.Broken {
				keptDays[day] = true
			}
			continue
		}
		daysAgo := int(math.Round(today.Sub(day).Hours() / 24))
		if !e.Broken && daysAgo < p.KeepDailyDays && !keptDays[day] {
			keptDays[day] = true
			continue
		}
		del = append(del, e)
	}
	return del
}
