package backup

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

// JournalStage tracks the durable checkpoint of an in-progress restore operation.
type JournalStage string

const (
	JournalStarted      JournalStage = "started"
	JournalSafetyDone   JournalStage = "safety_done"
	JournalRestoredTemp JournalStage = "restored_temp"
	JournalMediaStaged  JournalStage = "media_staged"
	JournalSwapped      JournalStage = "swapped"
	JournalSwappedMedia JournalStage = "swapped_media"
	JournalCommitted    JournalStage = "committed"
)

// Journal records the identifiers and paths needed to roll back or finish an interrupted restore.
type Journal struct {
	Stage        JournalStage `json:"stage"`
	Database     string       `json:"database"`
	TempDB       string       `json:"temp_db"`
	PrevDB       string       `json:"prev_db"`
	MediaDir     string       `json:"media_dir"`
	MediaStaging string       `json:"media_staging"`
	MediaPrev    string       `json:"media_prev"`
	Source       string       `json:"source"`
	Safety       string       `json:"safety"`
	UpdatedAt    time.Time    `json:"updated_at"`
}

// JournalPath returns the path to the restore journal file inside BackupsDir.
func JournalPath(l workspace.Layout) string {
	return filepath.Join(l.BackupsDir, ".restore-journal.json")
}

// WriteJournal atomically persists j to path with an updated UTC timestamp.
func WriteJournal(path string, j Journal) error {
	j.UpdatedAt = time.Now().UTC()
	raw, err := json.MarshalIndent(j, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return config.WriteFileAtomic(path, raw, 0o644)
}

// ReadJournal reads the restore journal at path, returning (zero, false, nil) if absent.
func ReadJournal(path string) (Journal, bool, error) {
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return Journal{}, false, nil
	}
	if err != nil {
		return Journal{}, false, err
	}
	var j Journal
	if err := json.Unmarshal(raw, &j); err != nil {
		return Journal{}, false, fmt.Errorf("nhật ký khôi phục hỏng: %w", err)
	}
	return j, true, nil
}
