package app

// The background agent installs a staged update at night, only while no Shift
// is open (ADR-084).

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/updater"
)

const (
	installFromHour = 3 // local time, inclusive
	installToHour   = 5 // exclusive

	// CLOSING is still active for the server: staff are counting cash.
	openShiftQuery = `SELECT EXISTS (SELECT 1 FROM sales_shifts WHERE state IN ('OPEN', 'CLOSING'))`
)

var errShiftNotClosed = errors.New("đang có ca mở hoặc không đọc được trạng thái ca")

type autoInstallInput struct {
	Now                                    time.Time
	Enabled, StagedNewer, PreviouslyFailed bool
	ServerHealthy, ShiftKnown, ShiftOpen   bool
}

// shouldAutoInstall reports whether the staged update may be installed now.
// reason says what prevents it.
func shouldAutoInstall(in autoInstallInput) (ok bool, reason string) {
	switch {
	case !in.Enabled:
		return false, "tự động cài đặt đang tắt"
	case !in.StagedNewer:
		return false, "chưa có bản mới được tải sẵn"
	case in.PreviouslyFailed:
		return false, "bản này đã cài lỗi trước đó"
	case !in.ServerHealthy:
		return false, "máy chủ không chạy ổn định"
	case !inInstallWindow(in.Now):
		return false, "ngoài khung giờ cài đặt"
	case !in.ShiftKnown:
		return false, "không đọc được trạng thái ca"
	case in.ShiftOpen:
		return false, "đang có ca mở"
	}
	return true, ""
}

func inInstallWindow(t time.Time) bool {
	return t.Hour() >= installFromHour && t.Hour() < installToHour
}

// openShift asks the database whether a Shift is open. known is false when the
// answer cannot be read.
func (c *Coordinator) openShift(ctx context.Context) (open, known bool) {
	layout, cfg := c.Layout(), c.Config()
	pw, err := config.ReadDBPassword(layout.ServerEnvFile)
	if err != nil {
		return false, false
	}
	raw, err := c.backup.newTools(layout, cfg, pw).QueryScalar(ctx, cfg.Postgres.Database, openShiftQuery)
	if err != nil {
		slog.Warn("không đọc được trạng thái ca", "error", config.RedactSecrets(err.Error()))
		return false, false
	}
	switch strings.TrimSpace(raw) {
	case "t":
		return true, true
	case "f":
		return false, true
	}
	return false, false
}

// autoInstall runs on the agent's maintenance tick. ctx ends when the agent
// stops; an installation already past its safety backup runs to the end.
func (c *Coordinator) autoInstall(ctx context.Context) {
	if !c.isAgent || !c.ownsBackground() {
		return
	}
	u := c.updater
	e, layout, cfg, err := u.engine()
	if err != nil {
		return
	}
	in := autoInstallInput{Now: c.now(), Enabled: cfg.Update.AutoApply}

	staged, ok, err := updater.LoadBestStaged(layout.UpdatesDir)
	snap := c.Snapshot()
	if in.Enabled && err == nil && ok {
		installed, _ := e.ProbeInstalled(ctx, snap.Server.Version)
		if updater.IsReleaseVersion(installed) {
			cmp, cerr := updater.CompareSemver(staged.Version, installed)
			in.StagedNewer = cerr == nil && cmp > 0
		}
		in.PreviouslyFailed = isFailedVersion(layout.UpdatesDir, staged.Version)
	}
	in.ServerHealthy = snap.Server.State == supervisor.StateRunning && snap.Server.Healthy
	if in.StagedNewer && !in.PreviouslyFailed && in.ServerHealthy {
		in.ShiftOpen, in.ShiftKnown = c.openShift(ctx)
	}
	c.setWaitingForShift(in.ShiftKnown && in.ShiftOpen)
	if ok, _ := shouldAutoInstall(in); !ok {
		return
	}

	// One attempt a night for each version: a failure that leaves no marker,
	// such as a failing safety backup, must not repeat every minute.
	attempt := fmt.Sprintf("%s %s", staged.Version, in.Now.Format(time.DateOnly))
	if attempt == u.nightAttempt {
		return
	}
	late := false // the safety backup ran past the window
	_, err = u.applyStagedGuarded(context.WithoutCancel(ctx), staged, func(context.Context) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if late = !inInstallWindow(c.now()); late {
			return errors.New("đã hết khung giờ cài đặt")
		}
		if open, known := c.openShift(ctx); open || !known {
			return errShiftNotClosed
		}
		return nil
	})
	switch {
	case late: // nothing was tried: it waits for the next window
	case errors.Is(err, updater.ErrDeferred):
		c.setWaitingForShift(true)
	case errors.Is(err, updater.ErrUpdateBusy):
	default:
		u.nightAttempt = attempt
	}
}

func (c *Coordinator) setWaitingForShift(waiting bool) {
	if c.updater.snapshot().WaitingForShift != waiting {
		c.updater.update(func(st *UpdateStatus) { st.WaitingForShift = waiting })
	}
}
