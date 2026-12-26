package app

import (
	"context"
	"errors"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/backup"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/updater"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

// ErrRecoveryPending refuses a server start while an interrupted restore or
// update may still be rolled back.
var ErrRecoveryPending = errors.New("Còn một lần khôi phục hoặc cập nhật dở dang chưa xử lý xong nên chưa khởi động máy chủ, để tránh mất đơn hàng. Chờ vài phút rồi thử lại, hoặc mở lại Launcher.")

// recoveryPending reports a journal that recovery may still roll back. A
// committed job is never rolled back: only its leftovers are still to delete.
func recoveryPending(layout workspace.Layout) bool {
	if layout.Root == "" {
		return false
	}
	if j, ok, err := updater.ReadJournal(layout.UpdateJournalFile); err != nil || ok && j.Stage != updater.JournalCommitted {
		return true
	}
	j, ok, err := backup.ReadJournal(backup.JournalPath(layout))
	return err != nil || ok && j.Stage != backup.JournalCommitted
}

// startAllowed refuses a start while the agent's installation has a journal.
// Without an agent, this process recovers before anything can be started.
func (c *Coordinator) startAllowed() error {
	if c.agentOwns() && recoveryPending(c.Layout()) {
		return ErrRecoveryPending
	}
	return nil
}

// guardedServices is the service manager everyone outside the restore and update
// flows uses. Those flows start the server while their own journal exists.
type guardedServices struct {
	supervisor.ServiceManager
	c *Coordinator
}

func (g guardedServices) StartAll(ctx context.Context) error {
	if err := g.c.startAllowed(); err != nil {
		return err
	}
	return g.ServiceManager.StartAll(ctx)
}

func (g guardedServices) Start(ctx context.Context, id supervisor.ServiceID) error {
	if id == supervisor.ServiceServer {
		if err := g.c.startAllowed(); err != nil {
			return err
		}
	}
	return g.ServiceManager.Start(ctx, id)
}

func (g guardedServices) Restart(ctx context.Context, id supervisor.ServiceID) error {
	if id == supervisor.ServiceServer {
		if err := g.c.startAllowed(); err != nil {
			return err
		}
	}
	return g.ServiceManager.Restart(ctx, id)
}
