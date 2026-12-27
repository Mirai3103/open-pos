package guestorder

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/response"
	"github.com/google/uuid"
)

// RoundItemInput is one confirmed menu line passed to the Sales round acceptor.
type RoundItemInput struct {
	MenuItemID        uuid.UUID
	SizeID            *uuid.UUID
	ModifierOptionIDs []uuid.UUID
	Quantity          int
	PreparationNote   string
}

// AcceptRoundInput specifies the target table, optional session disambiguation,
// and confirmed items to commit into Sales and KDS.
type AcceptRoundInput struct {
	TableID                uuid.UUID
	TargetServiceSessionID *uuid.UUID
	CreateNewSession       bool
	Items                  []RoundItemInput
	// SubmittedAt is when the guest sent the request.
	SubmittedAt time.Time
}

// AcceptRoundResult reports the Sales records produced by confirming a round.
type AcceptRoundResult struct {
	ServiceSessionID uuid.UUID
	OrderID          uuid.UUID
	CheckID          uuid.UUID
	CreatedSession   bool
}

// RoundAcceptor is the narrow cross-slice transactional port implemented by a
// thin adapter over internal/sales in internal/guestsales (ADR-074).
type RoundAcceptor interface {
	AcceptGuestOrderRound(ctx context.Context, q *sqlc.Queries, actor Actor, in AcceptRoundInput) (AcceptRoundResult, error)
}

type confirmGuestOrderFingerprint struct {
	GuestOrderRequestID    uuid.UUID                         `json:"guest_order_request_id"`
	HasItemEdits           bool                              `json:"has_item_edits"`
	Items                  []ConfirmGuestOrderItemAdjustment `json:"items,omitempty"`
	TargetServiceSessionID *uuid.UUID                        `json:"target_service_session_id,omitempty"`
	CreateNewSession       bool                              `json:"create_new_session"`
}

type guestOrderItemEditAudit struct {
	ItemID            uuid.UUID `json:"item_id"`
	MenuItemID        uuid.UUID `json:"menu_item_id"`
	ItemName          string    `json:"item_name"`
	OriginalQuantity  int32     `json:"original_quantity"`
	ConfirmedQuantity int32     `json:"confirmed_quantity"`
	Action            string    `json:"action"`
}

type guestOrderConfirmedAuditDetails struct {
	GuestOrderRequestID uuid.UUID                 `json:"guest_order_request_id"`
	TableID             uuid.UUID                 `json:"table_id"`
	ServiceSessionID    uuid.UUID                 `json:"service_session_id"`
	OrderID             uuid.UUID                 `json:"order_id"`
	CheckID             uuid.UUID                 `json:"check_id"`
	CreatedSession      bool                      `json:"created_session"`
	OriginalItemCount   int                       `json:"original_item_count"`
	ConfirmedItemCount  int                       `json:"confirmed_item_count"`
	StaffEdits          []guestOrderItemEditAudit `json:"staff_edits"`
}

type rejectGuestOrderFingerprint struct {
	GuestOrderRequestID uuid.UUID `json:"guest_order_request_id"`
	ReasonCode          string    `json:"reason_code"`
	Note                string    `json:"note"`
}

type guestOrderRejectedAuditDetails struct {
	GuestOrderRequestID uuid.UUID `json:"guest_order_request_id"`
	TableID             uuid.UUID `json:"table_id"`
	ReasonCode          string    `json:"reason_code"`
	Note                string    `json:"note,omitempty"`
}

type acknowledgeBillFingerprint struct {
	BillRequestID uuid.UUID `json:"bill_request_id"`
}

type guestBillAcknowledgedAuditDetails struct {
	BillRequestID uuid.UUID `json:"bill_request_id"`
	TableID       uuid.UUID `json:"table_id"`
}

// StaffActionsHandler handles authenticated staff mutations on guest order
// requests and guest bill requests.
type StaffActionsHandler struct {
	runner   *Runner
	acceptor RoundAcceptor
}

// NewStaffActionsHandler creates a StaffActionsHandler.
func NewStaffActionsHandler(runner *Runner, acceptor RoundAcceptor) *StaffActionsHandler {
	return &StaffActionsHandler{
		runner:   runner,
		acceptor: acceptor,
	}
}

// Confirm confirms a PENDING GuestOrderRequest, applying any staff item edits,
// committing the round into Sales + KDS inside the same transaction, marking
// the request CONFIRMED, and recording guest_order.confirmed in audit_events.
func (h *StaffActionsHandler) Confirm(
	ctx context.Context,
	actor Actor,
	requestRowID uuid.UUID,
	cmd ConfirmGuestOrderCommand,
) (int, ConfirmGuestOrderResponse, error) {
	fp := buildConfirmFingerprint(requestRowID, cmd)

	return ExecuteMutation(ctx, h.runner, actor, cmd.RequestID, CapSalesOperate, OpConfirmGuestOrder, fp,
		func(mc MutationContext) (int, ConfirmGuestOrderResponse, AuditRecord, error) {
			var zero ConfirmGuestOrderResponse

			if cmd.CreateNewSession && cmd.TargetServiceSessionID != nil {
				return 0, zero, AuditRecord{}, fmt.Errorf(
					"%w: target_service_session_id and create_new_session are mutually exclusive",
					response.ErrInvalid,
				)
			}

			adjByID, err := validateConfirmItemAdjustments(cmd.Items)
			if err != nil {
				return 0, zero, AuditRecord{}, err
			}

			req, err := mc.Queries.GetGuestOrderRequestForUpdate(ctx, requestRowID)
			if err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					return 0, zero, AuditRecord{}, ErrRequestNotFound
				}
				return 0, zero, AuditRecord{}, fmt.Errorf("lock guest order request: %w", err)
			}
			if req.State != StatePending {
				return 0, zero, AuditRecord{}, ErrRequestAlreadyResolved
			}

			// Serialize concurrent confirmations for the same table so two
			// PENDING rounds on an empty table cannot both observe 0 active
			// sessions and open duplicate dine-in Service Sessions.
			if err := mc.Queries.AdvisoryXactLock(ctx, TableAdvisoryLockKey(req.TableID)); err != nil {
				return 0, zero, AuditRecord{}, fmt.Errorf("lock guest table for confirm: %w", err)
			}

			origItems, err := mc.Queries.ListGuestOrderRequestItems(ctx, req.ID)
			if err != nil {
				return 0, zero, AuditRecord{}, fmt.Errorf("list guest order request items: %w", err)
			}
			if len(origItems) == 0 {
				return 0, zero, AuditRecord{}, ErrEmptyItems
			}

			roundItems, staffEdits, err := applyStaffItemEdits(origItems, cmd.Items != nil, adjByID)
			if err != nil {
				return 0, zero, AuditRecord{}, err
			}

			shiftOpen, err := mc.Queries.HasOpenSalesShift(ctx)
			if err != nil {
				return 0, zero, AuditRecord{}, fmt.Errorf("check open sales shift: %w", err)
			}
			if !shiftOpen {
				return 0, zero, AuditRecord{}, ErrShiftClosed
			}

			if h.acceptor == nil {
				return 0, zero, AuditRecord{}, errors.New("guestorder: round acceptor is not configured")
			}

			roundRes, err := h.acceptor.AcceptGuestOrderRound(ctx, mc.Queries, mc.Actor, AcceptRoundInput{
				TableID:                req.TableID,
				TargetServiceSessionID: cmd.TargetServiceSessionID,
				CreateNewSession:       cmd.CreateNewSession,
				Items:                  roundItems,
				SubmittedAt:            req.CreatedAt,
			})
			if err != nil {
				return 0, zero, AuditRecord{}, err
			}

			updated, err := mc.Queries.MarkGuestOrderRequestConfirmed(ctx,
				sqlc.MarkGuestOrderRequestConfirmedParams{
					ID:                req.ID,
					ResolvedByStaffID: uuid.NullUUID{UUID: mc.Actor.StaffID, Valid: true},
					ServiceSessionID:  uuid.NullUUID{UUID: roundRes.ServiceSessionID, Valid: true},
					OrderID:           uuid.NullUUID{UUID: roundRes.OrderID, Valid: true},
				})
			if err != nil {
				return 0, zero, AuditRecord{}, fmt.Errorf("mark guest order request confirmed: %w", err)
			}

			resp := ConfirmGuestOrderResponse{
				GuestOrderRequest: toGuestOrderRequestResponse(updated, origItems),
				ServiceSessionID:  roundRes.ServiceSessionID,
				OrderID:           roundRes.OrderID,
			}

			audit := AuditRecord{
				EventType: EventGuestOrderConfirmed,
				Details: guestOrderConfirmedAuditDetails{
					GuestOrderRequestID: req.ID,
					TableID:             req.TableID,
					ServiceSessionID:    roundRes.ServiceSessionID,
					OrderID:             roundRes.OrderID,
					CheckID:             roundRes.CheckID,
					CreatedSession:      roundRes.CreatedSession,
					OriginalItemCount:   len(origItems),
					ConfirmedItemCount:  len(roundItems),
					StaffEdits:          staffEdits,
				},
			}
			return http.StatusOK, resp, audit, nil
		})
}

// Reject marks a PENDING GuestOrderRequest as REJECTED with a validated reason
// code and optional note, recording guest_order.rejected in audit_events.
func (h *StaffActionsHandler) Reject(
	ctx context.Context,
	actor Actor,
	requestRowID uuid.UUID,
	cmd RejectGuestOrderCommand,
) (int, GuestOrderRequestResponse, error) {
	reasonCode := strings.TrimSpace(cmd.ReasonCode)
	note := strings.TrimSpace(cmd.Note)
	fp := rejectGuestOrderFingerprint{
		GuestOrderRequestID: requestRowID,
		ReasonCode:          reasonCode,
		Note:                note,
	}

	return ExecuteMutation(ctx, h.runner, actor, cmd.RequestID, CapSalesOperate, OpRejectGuestOrder, fp,
		func(mc MutationContext) (int, GuestOrderRequestResponse, AuditRecord, error) {
			var zero GuestOrderRequestResponse

			if err := ValidateRejectionReason(reasonCode, note); err != nil {
				return 0, zero, AuditRecord{}, err
			}

			req, err := mc.Queries.GetGuestOrderRequestForUpdate(ctx, requestRowID)
			if err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					return 0, zero, AuditRecord{}, ErrRequestNotFound
				}
				return 0, zero, AuditRecord{}, fmt.Errorf("lock guest order request: %w", err)
			}
			if req.State != StatePending {
				return 0, zero, AuditRecord{}, ErrRequestAlreadyResolved
			}

			items, err := mc.Queries.ListGuestOrderRequestItems(ctx, req.ID)
			if err != nil {
				return 0, zero, AuditRecord{}, fmt.Errorf("list guest order request items: %w", err)
			}

			var noteSQL sql.NullString
			if note != "" {
				noteSQL = sql.NullString{String: note, Valid: true}
			}

			updated, err := mc.Queries.MarkGuestOrderRequestRejected(ctx,
				sqlc.MarkGuestOrderRequestRejectedParams{
					ID:                  req.ID,
					ResolvedByStaffID:   uuid.NullUUID{UUID: mc.Actor.StaffID, Valid: true},
					RejectionReasonCode: sql.NullString{String: reasonCode, Valid: true},
					RejectionNote:       noteSQL,
				})
			if err != nil {
				return 0, zero, AuditRecord{}, fmt.Errorf("mark guest order request rejected: %w", err)
			}

			audit := AuditRecord{
				EventType: EventGuestOrderRejected,
				Details: guestOrderRejectedAuditDetails{
					GuestOrderRequestID: req.ID,
					TableID:             req.TableID,
					ReasonCode:          reasonCode,
					Note:                note,
				},
			}
			return http.StatusOK, toGuestOrderRequestResponse(updated, items), audit, nil
		})
}

// AcknowledgeBill marks an OPEN GuestBillRequest as ACKNOWLEDGED and records
// guest_bill.acknowledged in audit_events. Acknowledging an already
// ACKNOWLEDGED bill request is an idempotent no-op without a duplicate audit.
func (h *StaffActionsHandler) AcknowledgeBill(
	ctx context.Context,
	actor Actor,
	billRequestID uuid.UUID,
	cmd AcknowledgeBillRequestCommand,
) (int, GuestBillRequestResponse, error) {
	fp := acknowledgeBillFingerprint{BillRequestID: billRequestID}

	return ExecuteMutation(ctx, h.runner, actor, cmd.RequestID, CapSalesOperate, OpAcknowledgeBill, fp,
		func(mc MutationContext) (int, GuestBillRequestResponse, AuditRecord, error) {
			var zero GuestBillRequestResponse

			bill, err := mc.Queries.GetGuestBillRequestForUpdate(ctx, billRequestID)
			if err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					return 0, zero, AuditRecord{}, ErrBillRequestNotFound
				}
				return 0, zero, AuditRecord{}, fmt.Errorf("lock guest bill request: %w", err)
			}

			if bill.State == BillStateAcknowledged {
				return http.StatusOK, GuestBillRequestResponse{
					ID:        bill.ID,
					State:     bill.State,
					CreatedAt: bill.CreatedAt,
				}, AuditRecord{}, nil
			}

			updated, err := mc.Queries.AcknowledgeGuestBillRequest(ctx,
				sqlc.AcknowledgeGuestBillRequestParams{
					ID:                    bill.ID,
					AcknowledgedByStaffID: uuid.NullUUID{UUID: mc.Actor.StaffID, Valid: true},
				})
			if err != nil {
				return 0, zero, AuditRecord{}, fmt.Errorf("acknowledge guest bill request: %w", err)
			}

			resp := GuestBillRequestResponse{
				ID:        updated.ID,
				State:     updated.State,
				CreatedAt: updated.CreatedAt,
			}
			audit := AuditRecord{
				EventType: EventGuestBillAcknowledged,
				Details: guestBillAcknowledgedAuditDetails{
					BillRequestID: updated.ID,
					TableID:       updated.TableID,
				},
			}
			return http.StatusOK, resp, audit, nil
		})
}

func buildConfirmFingerprint(requestRowID uuid.UUID, cmd ConfirmGuestOrderCommand) confirmGuestOrderFingerprint {
	fp := confirmGuestOrderFingerprint{
		GuestOrderRequestID:    requestRowID,
		HasItemEdits:           cmd.Items != nil,
		TargetServiceSessionID: cmd.TargetServiceSessionID,
		CreateNewSession:       cmd.CreateNewSession,
	}
	if len(cmd.Items) > 0 {
		copied := make([]ConfirmGuestOrderItemAdjustment, len(cmd.Items))
		copy(copied, cmd.Items)
		sort.Slice(copied, func(i, j int) bool {
			if copied[i].ItemID != copied[j].ItemID {
				return copied[i].ItemID.String() < copied[j].ItemID.String()
			}
			return copied[i].Quantity < copied[j].Quantity
		})
		fp.Items = copied
	}
	return fp
}

func validateConfirmItemAdjustments(items []ConfirmGuestOrderItemAdjustment) (map[uuid.UUID]int, error) {
	if items == nil {
		return nil, nil
	}
	if len(items) == 0 {
		return nil, ErrEmptyItems
	}
	adjByID := make(map[uuid.UUID]int, len(items))
	for i, it := range items {
		if it.ItemID == uuid.Nil {
			return nil, fmt.Errorf("%w: item %d missing item_id", response.ErrInvalid, i)
		}
		if _, dup := adjByID[it.ItemID]; dup {
			return nil, fmt.Errorf("%w: duplicate item_id %s", response.ErrInvalid, it.ItemID)
		}
		if it.Quantity < 1 || it.Quantity > MaxItemQuantity {
			return nil, fmt.Errorf("%w: item %s quantity must be between 1 and %d",
				response.ErrInvalid, it.ItemID, MaxItemQuantity)
		}
		adjByID[it.ItemID] = it.Quantity
	}
	return adjByID, nil
}

func applyStaffItemEdits(
	origItems []sqlc.GuestOrderRequestItem,
	hasEdits bool,
	adjByID map[uuid.UUID]int,
) ([]RoundItemInput, []guestOrderItemEditAudit, error) {
	if !hasEdits {
		roundItems := make([]RoundItemInput, 0, len(origItems))
		for _, it := range origItems {
			roundItems = append(roundItems, toRoundItemInput(it, int(it.Quantity)))
		}
		return roundItems, []guestOrderItemEditAudit{}, nil
	}

	origByID := make(map[uuid.UUID]sqlc.GuestOrderRequestItem, len(origItems))
	for _, it := range origItems {
		origByID[it.ID] = it
	}
	for adjID := range adjByID {
		if _, ok := origByID[adjID]; !ok {
			return nil, nil, fmt.Errorf("%w: unknown item_id %s", response.ErrInvalid, adjID)
		}
	}

	roundItems := make([]RoundItemInput, 0, len(adjByID))
	edits := make([]guestOrderItemEditAudit, 0)
	for _, it := range origItems {
		newQty, kept := adjByID[it.ID]
		if !kept {
			edits = append(edits, guestOrderItemEditAudit{
				ItemID:            it.ID,
				MenuItemID:        it.MenuItemID,
				ItemName:          it.ItemNameSnapshot,
				OriginalQuantity:  it.Quantity,
				ConfirmedQuantity: 0,
				Action:            "removed",
			})
			continue
		}
		if int32(newQty) != it.Quantity { //nolint:gosec // G115: validated 1..MaxItemQuantity (20)
			edits = append(edits, guestOrderItemEditAudit{
				ItemID:            it.ID,
				MenuItemID:        it.MenuItemID,
				ItemName:          it.ItemNameSnapshot,
				OriginalQuantity:  it.Quantity,
				ConfirmedQuantity: int32(newQty), //nolint:gosec // G115: validated 1..MaxItemQuantity (20)
				Action:            "adjusted",
			})
		}
		roundItems = append(roundItems, toRoundItemInput(it, newQty))
	}

	if len(roundItems) == 0 {
		return nil, nil, ErrEmptyItems
	}
	return roundItems, edits, nil
}

func toRoundItemInput(it sqlc.GuestOrderRequestItem, quantity int) RoundItemInput {
	optIDs := it.ModifierOptionIds
	if optIDs == nil {
		optIDs = []uuid.UUID{}
	}
	return RoundItemInput{
		MenuItemID:        it.MenuItemID,
		SizeID:            nullUUIDPtr(it.SizeID),
		ModifierOptionIDs: optIDs,
		Quantity:          quantity,
		PreparationNote:   it.PreparationNote,
	}
}
