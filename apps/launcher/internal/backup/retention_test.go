package backup

import (
	"slices"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
)

var ict = time.FixedZone("ICT", 7*3600)

func entryAt(kind Kind, at time.Time) Entry {
	return Entry{Name: FileName(kind, at), Path: FileName(kind, at), Kind: kind, CreatedAt: at, Location: LocationLocal}
}

func names(es []Entry) []string {
	out := make([]string, 0, len(es))
	for _, e := range es {
		out = append(out, e.Name)
	}
	slices.Sort(out)
	return out
}

func TestPrune_KeepsEverythingInsideKeepAllWindow(t *testing.T) {
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, ict)
	var es []Entry
	for h := 0; h < 48; h += 2 {
		es = append(es, entryAt(KindAuto, now.Add(-time.Duration(h)*time.Hour)))
	}
	if got := Prune(es, now, ict, Policy{KeepAll: 48 * time.Hour, KeepDailyDays: 14}); len(got) != 0 {
		t.Fatalf("pruned %v, want none", names(got))
	}
}

func TestPrune_KeepsNewestPerDayThenDeletesOlderThanWindow(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, ict)
	p := Policy{KeepAll: 48 * time.Hour, KeepDailyDays: 4}                 // daily slots: 20th, 19th, 18th, 17th
	d17a := entryAt(KindAuto, time.Date(2026, 12, 17, 22, 0, 0, 0, ict))   // older than 48h, newest of the 17th -> kept
	d17b := entryAt(KindAuto, time.Date(2026, 12, 17, 8, 0, 0, 0, ict))    // second of the 17th -> deleted
	d16 := entryAt(KindPreStop, time.Date(2026, 12, 16, 23, 0, 0, 0, ict)) // 4 calendar days ago -> outside window
	recent := entryAt(KindAuto, now.Add(-time.Hour))
	got := Prune([]Entry{recent, d17a, d17b, d16}, now, ict, p)
	want := names([]Entry{d17b, d16})
	if !slices.Equal(names(got), want) {
		t.Fatalf("pruned %v, want %v", names(got), want)
	}
}

func TestPrune_NeverTouchesManualOrSafety(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, ict)
	old := now.AddDate(0, -2, 0)
	got := Prune([]Entry{entryAt(KindManual, old), entryAt(KindSafety, old), entryAt(KindAuto, now)}, now, ict,
		Policy{KeepAll: 24 * time.Hour, KeepDailyDays: 1})
	if len(got) != 0 {
		t.Fatalf("pruned %v", names(got))
	}
}

func TestPrune_NeverDeletesNewestSuccessEvenIfAncient(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, ict)
	only := entryAt(KindAuto, now.AddDate(0, -3, 0))
	if got := Prune([]Entry{only}, now, ict, Policy{KeepAll: 24 * time.Hour, KeepDailyDays: 1}); len(got) != 0 {
		t.Fatalf("pruned newest success: %v", names(got))
	}
}

func TestPrune_IgnoresBrokenWhenPickingNewest(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, ict)
	broken := entryAt(KindAuto, now.Add(-time.Hour))
	broken.Broken = true
	good := entryAt(KindAuto, now.AddDate(0, -1, 0))
	got := Prune([]Entry{broken, good}, now, ict, Policy{KeepAll: 24 * time.Hour, KeepDailyDays: 1})
	if slices.Contains(names(got), good.Name) {
		t.Fatal("newest non-broken success must be kept")
	}
}

func TestNewestSuccess(t *testing.T) {
	now := time.Now()
	safety := entryAt(KindSafety, now)
	manual := entryAt(KindManual, now.Add(-time.Minute))
	e, ok := NewestSuccess([]Entry{safety, manual})
	if !ok || e.Name != manual.Name {
		t.Fatalf("NewestSuccess = %v %v", e.Name, ok)
	}
	if _, ok := NewestSuccess(nil); ok {
		t.Fatal("empty must be false")
	}
}

func TestPolicyFromConfig(t *testing.T) {
	p := PolicyFromConfig(config.BackupConfig{KeepAllHours: 72, KeepDailyDays: 21})
	if p.KeepAll != 72*time.Hour || p.KeepDailyDays != 21 {
		t.Fatalf("PolicyFromConfig = %+v", p)
	}
}

func TestPrune_BrokenDoesNotClaimDailySlot(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, ict)
	p := Policy{KeepAll: 48 * time.Hour, KeepDailyDays: 4}
	recent := entryAt(KindAuto, now.Add(-time.Hour))

	broken17 := entryAt(KindAuto, time.Date(2026, 12, 17, 22, 0, 0, 0, ict))
	broken17.Broken = true
	good17 := entryAt(KindAuto, time.Date(2026, 12, 17, 8, 0, 0, 0, ict))

	got := Prune([]Entry{recent, broken17, good17}, now, ict, p)
	want := names([]Entry{broken17})
	if !slices.Equal(names(got), want) {
		t.Fatalf("pruned %v, want %v", names(got), want)
	}
}

func TestPrune_BrokenInsideKeepAllDoesNotEvictHealthyDailyBackup(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, ict)
	p := Policy{KeepAll: 48 * time.Hour, KeepDailyDays: 4}
	recent := entryAt(KindAuto, now.Add(-time.Hour))

	// 2026-12-18 14:00 is inside KeepAll (46h ago); 08:00 is outside KeepAll (52h ago).
	broken18 := entryAt(KindAuto, time.Date(2026, 12, 18, 14, 0, 0, 0, ict))
	broken18.Broken = true
	good18 := entryAt(KindAuto, time.Date(2026, 12, 18, 8, 0, 0, 0, ict))

	got := Prune([]Entry{recent, broken18, good18}, now, ict, p)
	if len(got) != 0 {
		t.Fatalf("pruned %v, want none", names(got))
	}
}
