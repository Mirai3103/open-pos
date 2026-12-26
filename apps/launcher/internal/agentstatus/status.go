// Package agentstatus is what the background agent reports to the Launcher
// (ADR-084). The file never carries a PIN, password or tunnel token.
package agentstatus

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/backup"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/updater"
)

// keptNotices is how many of the newest notices the file holds.
const keptNotices = 20

type File struct {
	WrittenAt time.Time `json:"written_at"`
	Version   string    `json:"version"`
	// Fingerprint identifies the settings files the agent has put in force.
	Fingerprint string   `json:"fingerprint"`
	Tunnel      Tunnel   `json:"tunnel"`
	Backup      Backup   `json:"backup"`
	Update      Update   `json:"update"`
	Notices     []Notice `json:"notices,omitempty"`
}

type Tunnel struct {
	State      string `json:"state"`
	PublicURL  string `json:"public_url,omitempty"`
	Temporary  bool   `json:"temporary,omitempty"`
	Message    string `json:"message,omitempty"`
	Downloaded int64  `json:"downloaded,omitempty"`
	Total      int64  `json:"total,omitempty"`
	HasToken   bool   `json:"has_token,omitempty"`
}

type SecondaryState string

// Backup mirrors the Launcher's backup status field for field.
type Backup struct {
	Job                 backup.Kind
	Restoring           bool
	Progress            backup.Progress
	LastSuccess         backup.Entry
	HasLastSuccess      bool
	LastError           string
	LastErrorAt         time.Time
	ConsecutiveFailures int
	AutoEnabled         bool
	NextDue             time.Time
	SecondaryDir        string
	SecondaryState      SecondaryState
	SecondaryDetail     string
	ToolsError          string
}

// Update mirrors the Launcher's update status field for field.
type Update struct {
	InstalledServerVersion   string
	InstalledServerSchema    string
	InstalledLauncherVersion string
	LatestServerVersion      string
	LatestLauncherVersion    string
	ReleaseNotes             string
	ReleaseURL               string
	ServerUpdateAvailable    bool
	LauncherUpdateAvailable  bool
	StagedReady              bool
	StagedVersion            string
	Checking                 bool
	Staging                  bool
	Applying                 bool
	Progress                 updater.Progress
	LastCheckedAt            time.Time
	LastCheckError           string
	LastApplyError           string
	WaitingForShift          bool
}

// Notice is a message the agent could not show, since it has no screen.
type Notice struct {
	ID    string    `json:"id"`
	Title string    `json:"title"`
	Body  string    `json:"body"`
	At    time.Time `json:"at"`
}

// Write replaces the status file, keeping the newest notices.
func Write(path string, f File) error {
	if n := len(f.Notices); n > keptNotices {
		f.Notices = f.Notices[n-keptNotices:]
	}
	raw, err := json.Marshal(f)
	if err != nil {
		return fmt.Errorf("encode agent status: %w", err)
	}
	return config.WriteFileAtomic(path, raw, 0o644)
}

func Read(path string) (File, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return File{}, err
	}
	var f File
	if err := json.Unmarshal(raw, &f); err != nil {
		return File{}, fmt.Errorf("parse agent status: %w", err)
	}
	return f, nil
}

// Fingerprint hashes launcher.json and the tunnel token file, with their
// lengths. A missing token file counts as its own state.
func Fingerprint(configFile, tokenFile string) (string, error) {
	cfg, err := os.ReadFile(configFile)
	if err != nil {
		return "", err
	}
	token, err := os.ReadFile(tokenFile)
	tokenLen := int64(len(token))
	if errors.Is(err, os.ErrNotExist) {
		tokenLen = -1
	} else if err != nil {
		return "", err
	}
	h := sha256.New()
	for _, part := range []struct {
		length int64
		data   []byte
	}{{int64(len(cfg)), cfg}, {tokenLen, token}} {
		_ = binary.Write(h, binary.BigEndian, part.length)
		_, _ = h.Write(part.data)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
