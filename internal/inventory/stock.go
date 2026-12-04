package inventory

import (
	"fmt"
	"math"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// ValidateOccurredAt resolves a receipt or production time: nil means now,
// anything else must lie within [now - MaxReceiptBackdate, now].
func ValidateOccurredAt(occurred *time.Time, now time.Time) (time.Time, error) {
	if occurred == nil {
		return now, nil
	}
	if occurred.After(now) || occurred.Before(now.Add(-MaxReceiptBackdate)) {
		return time.Time{}, fmt.Errorf("%w: must be within the last %d days and not in the future",
			ErrInvalidOccurredAt, int(MaxReceiptBackdate/(24*time.Hour)))
	}
	return *occurred, nil
}

// ValidateBatches rounds the batch count to 3 decimals and checks (0, MaxBatches].
func ValidateBatches(b float64) (float64, error) {
	r := Round3(b)
	if math.IsNaN(r) || r <= 0 || r > MaxBatches {
		return 0, fmt.Errorf("%w: at most %v", ErrInvalidBatches, MaxBatches)
	}
	return r, nil
}

// NormalizeNote trims and collapses whitespace; an empty note becomes nil.
// A required note must be present, and any note is capped at MaxNoteLength runes.
func NormalizeNote(s *string, required bool) (*string, error) {
	if s != nil {
		n := NormalizeName(*s)
		if n != "" {
			if utf8.RuneCountInString(n) > MaxNoteLength {
				return nil, fmt.Errorf("%w: at most %d characters", ErrInvalidNote, MaxNoteLength)
			}
			return &n, nil
		}
	}
	if required {
		return nil, fmt.Errorf("%w: a note is required", ErrInvalidNote)
	}
	return nil, nil
}

// NoteRequired reports whether an adjustment reason must carry a note.
func NoteRequired(reason string) bool {
	return reason == ReasonCorrection || reason == ReasonOther
}

// ValidateAdjustmentInput checks the mode, reason and quantity of a stock
// adjustment. It does not check the note; see NormalizeNote and NoteRequired.
func ValidateAdjustmentInput(mode, reason string, quantity float64) error {
	if mode != ModeDelta && mode != ModeSet {
		return fmt.Errorf("%w: unknown mode %q", ErrInvalidAdjustment, mode)
	}
	switch reason {
	case ReasonOpening, ReasonDamaged, ReasonExpired, ReasonCorrection, ReasonOther:
	default:
		return fmt.Errorf("%w: unknown reason %q", ErrInvalidAdjustment, reason)
	}
	r := Round3(quantity)
	if math.IsNaN(r) || math.Abs(r) > MaxStockQuantity {
		return fmt.Errorf("%w: at most %v", ErrInvalidQuantity, MaxStockQuantity)
	}
	if mode == ModeDelta && r == 0 {
		return fmt.Errorf("%w: a change must not be zero", ErrInvalidQuantity)
	}
	if mode == ModeSet && r < 0 {
		return fmt.Errorf("%w: a counted quantity must not be negative", ErrInvalidQuantity)
	}
	return nil
}

// StockEntry is one row of a stock card. For a SET, Quantity is the target.
type StockEntry struct {
	At       time.Time
	Kind     string
	RefID    uuid.UUID
	Quantity float64
	Voided   bool
	IsSet    bool
}

// RunningBalance walks entries (in time order) and returns the balance after
// each one plus the closing balance. A voided entry carries its predecessor's
// balance unchanged; a SET resets the balance to its target; any other entry
// adds Quantity, starting from 0 when no balance is known yet. A nil balance
// stays nil until an entry counts (spec §3.1).
func RunningBalance(opening *float64, entries []StockEntry) (balances []*float64, closing *float64) {
	var cur *float64
	if opening != nil {
		v := cleanZero(Round3(*opening))
		cur = &v
	}
	balances = make([]*float64, len(entries))
	for i, e := range entries {
		switch {
		case e.Voided:
		case e.IsSet:
			v := cleanZero(Round3(e.Quantity))
			cur = &v
		default:
			base := 0.0
			if cur != nil {
				base = *cur
			}
			v := cleanZero(Round3(base + e.Quantity))
			cur = &v
		}
		if cur != nil {
			v := *cur
			balances[i] = &v
		}
	}
	return balances, cur
}
