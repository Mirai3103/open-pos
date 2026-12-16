package updater

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/backup"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

// JournalStage identifies the durable checkpoint of an in-progress server update.
type JournalStage string

const (
	JournalStarted    JournalStage = "started"
	JournalSafetyDone JournalStage = "safety_done"
	JournalSwapping   JournalStage = "swapping"
	JournalSwapped    JournalStage = "swapped"
	JournalCommitted  JournalStage = "committed"
)

// Journal persists the metadata and paths needed to recover or roll back an interrupted update.
type Journal struct {
	Stage               JournalStage `json:"stage"`
	FromVersion         string       `json:"from_version"`
	ToVersion           string       `json:"to_version"`
	FromSchema          string       `json:"from_schema"`
	ToSchema            string       `json:"to_schema"`
	PreDBSchema         string       `json:"pre_db_schema"`
	PreDBMigrationCount int          `json:"pre_db_migration_count"`
	ServerExe           string       `json:"server_exe"`
	PrevExe             string       `json:"prev_exe"`
	StagedExe           string       `json:"staged_exe"`
	SafetyBackup        string       `json:"safety_backup"`
	UpdatedAt           time.Time    `json:"updated_at"`
}

func validJournalStage(stage JournalStage) bool {
	switch stage {
	case JournalStarted, JournalSafetyDone, JournalSwapping, JournalSwapped, JournalCommitted:
		return true
	default:
		return false
	}
}

// ReadJournal reads the update journal at path, returning (zero, false, nil) if absent.
func ReadJournal(path string) (Journal, bool, error) {
	if strings.TrimSpace(path) == "" {
		return Journal{}, false, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) || os.IsNotExist(err) {
			return Journal{}, false, nil
		}
		return Journal{}, false, fmt.Errorf("không đọc được nhật ký cập nhật: %s", config.RedactSecrets(err.Error()))
	}
	var j Journal
	if err := json.Unmarshal(raw, &j); err != nil {
		return Journal{}, false, fmt.Errorf("nhật ký cập nhật hỏng: %s", config.RedactSecrets(err.Error()))
	}
	return j, true, nil
}

// WriteJournal atomically persists j to path with UpdatedAt set to current UTC time.
func WriteJournal(path string, j Journal) error {
	j.UpdatedAt = time.Now().UTC()
	data, err := json.MarshalIndent(j, "", "  ")
	if err != nil {
		return fmt.Errorf("không thể mã hóa nhật ký cập nhật: %s", config.RedactSecrets(err.Error()))
	}
	data = append(data, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("không thể tạo thư mục nhật ký cập nhật: %s", config.RedactSecrets(err.Error()))
	}
	if err := config.WriteFileAtomic(path, data, 0o644); err != nil {
		return fmt.Errorf("không thể ghi nhật ký cập nhật: %s", config.RedactSecrets(err.Error()))
	}
	return nil
}

// HasRecoverableJournal reports whether UpdateJournalFile exists and parses cleanly
// AND ServerPrevExe exists as a regular file on disk.
func HasRecoverableJournal(layout workspace.Layout) bool {
	if strings.TrimSpace(layout.UpdateJournalFile) == "" || strings.TrimSpace(layout.ServerPrevExe) == "" {
		return false
	}
	j, ok, err := ReadJournal(layout.UpdateJournalFile)
	if err != nil || !ok || !validJournalStage(j.Stage) {
		return false
	}
	return isRegularFile(layout.ServerPrevExe)
}

// CheckUnresolvedJournals returns an error wrapping ErrUpdateBusy if an update
// or backup restore journal is still present on disk (including corrupt or unreadable files).
func CheckUnresolvedJournals(layout workspace.Layout) error {
	if _, ok, err := ReadJournal(layout.UpdateJournalFile); ok || err != nil {
		if err != nil {
			return fmt.Errorf("%w: nhật ký cập nhật dở dang không đọc được (%s)", ErrUpdateBusy, config.RedactSecrets(err.Error()))
		}
		return fmt.Errorf("%w: còn nhật ký cập nhật dở dang chưa được xử lý", ErrUpdateBusy)
	}
	if strings.TrimSpace(layout.BackupsDir) != "" {
		if _, ok, err := backup.ReadJournal(backup.JournalPath(layout)); ok || err != nil {
			if err != nil {
				return fmt.Errorf("%w: nhật ký khôi phục dữ liệu dở dang không đọc được (%s)", ErrUpdateBusy, config.RedactSecrets(err.Error()))
			}
			return fmt.Errorf("%w: còn nhật ký khôi phục dữ liệu dở dang chưa được xử lý", ErrUpdateBusy)
		}
	}
	return nil
}
