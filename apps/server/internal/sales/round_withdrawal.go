package sales

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
)

// WithdrawRoundHandler withdraws a committed round the kitchen never received
// from a Session that already has an Order (ADR-072). A Session with no Order
// keeps Phase 08's Cancel Awaiting Submission and Abandon.
type WithdrawRoundHandler struct{ runner *Runner }

// NewWithdrawRoundHandler creates a WithdrawRoundHandler.
func NewWithdrawRoundHandler(runner *Runner) *WithdrawRoundHandler {
	return &WithdrawRoundHandler{runner: runner}
}

// Handle executes Withdraw Round.
func (h *WithdrawRoundHandler) Handle(ctx context.Context, actor Actor,
	cmd CheckoutRecoveryCommand,
) (int, ServiceSessionResponse, error) {
	note := normalizeCorrectionNote(cmd.Note)
	if err := ValidateCheckoutRecoveryCommand(cmd, note); err != nil {
		return 0, ServiceSessionResponse{}, err
	}
	spec := MutationSpec{
		RequestID:   cmd.RequestID,
		Operation:   OpWithdrawRound,
		Fingerprint: checkoutRecoveryFingerprint{cmd.ServiceSessionID, cmd.Reason, note},
		Required:    []string{CapSalesOperate},
	}

	return ExecuteMutation(ctx, h.runner, actor, spec,
		func(mc MutationContext) (int, ServiceSessionResponse, AuditRecord, error) {
			out, audit, err := applyWithdrawRound(ctx, mc.Queries, actor, cmd, note)
			if err != nil {
				return 0, ServiceSessionResponse{}, AuditRecord{}, err
			}
			return http.StatusOK, out, audit, nil
		})
}

// applyWithdrawRound is the Withdraw Round mutation body: it locks the open
// Shift, the Session, the unsent draft and the Session's Checks, then runs the
// withdrawal Cancel Awaiting Submission shares.
func applyWithdrawRound(ctx context.Context, q *sqlc.Queries, actor Actor,
	cmd CheckoutRecoveryCommand, note *string,
) (ServiceSessionResponse, AuditRecord, error) {
	var zero ServiceSessionResponse
	target, err := lockUnsentRound(ctx, q, cmd.ServiceSessionID)
	if err != nil {
		return zero, AuditRecord{}, err
	}

	occurredAt, err := q.GetSalesOccurredAt(ctx)
	if err != nil {
		return zero, AuditRecord{}, fmt.Errorf("read occurrence time: %w", err)
	}
	withdrawal, err := withdrawDraftCharges(ctx, q, actor, target, occurredAt)
	if err != nil {
		return zero, AuditRecord{}, err
	}

	out, err := LoadServiceSession(ctx, q, cmd.ServiceSessionID)
	if err != nil {
		return zero, AuditRecord{}, err
	}
	return out, recoveryAudit(EventRoundWithdrawn, cmd, note, target.draftID, withdrawal), nil
}

// lockUnsentRound takes the Shift, Session, draft and Check locks in the
// order Cancel Awaiting Submission uses, and confirms the Session has an
// Order and a committed draft without one.
func lockUnsentRound(ctx context.Context, q *sqlc.Queries, sessionID uuid.UUID) (
	awaitingSubmissionTarget, error,
) {
	shiftID, err := lockOpenShiftForRecovery(ctx, q)
	if err != nil {
		return awaitingSubmissionTarget{}, err
	}
	session, err := q.LockServiceSessionForSubmission(ctx, sessionID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return awaitingSubmissionTarget{}, fmt.Errorf("%w: %s", ErrServiceSessionNotFound, sessionID)
		}
		return awaitingSubmissionTarget{}, fmt.Errorf("lock service session: %w", err)
	}
	if session.State != StateActive {
		return awaitingSubmissionTarget{}, fmt.Errorf("%w: %s", ErrServiceSessionClosed, sessionID)
	}
	hasOrder, err := q.SessionHasOrder(ctx, sessionID)
	if err != nil {
		return awaitingSubmissionTarget{}, fmt.Errorf("check session order: %w", err)
	}
	if !hasOrder {
		return awaitingSubmissionTarget{}, fmt.Errorf("%w: %s", ErrNothingToWithdraw, sessionID)
	}
	draftID, err := q.LockSubmittableDraft(ctx, sessionID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return awaitingSubmissionTarget{}, fmt.Errorf("%w: %s", ErrNothingToWithdraw, sessionID)
		}
		return awaitingSubmissionTarget{}, fmt.Errorf("lock submittable draft: %w", err)
	}
	checks, err := q.LockSessionChecksForRecovery(ctx, sessionID)
	if err != nil {
		return awaitingSubmissionTarget{}, fmt.Errorf("lock session checks: %w", err)
	}
	return awaitingSubmissionTarget{shiftID: shiftID, draftID: draftID, checks: checks}, nil
}
