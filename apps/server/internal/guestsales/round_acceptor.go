// Package guestsales bridges internal/guestorder's RoundAcceptor port to
// internal/sales. It is composition code, not part of either slice, so that
// internal/guestorder never imports internal/sales (ADR-074).
package guestsales

import (
	"context"
	"errors"

	"github.com/Mirai3103/open-pos/apps/server/internal/guestorder"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/sales"
)

// GuestRounds is the Sales entry point the adapter calls; *sales.Slices
// implements it.
type GuestRounds interface {
	AcceptGuestOrderRound(ctx context.Context, q *sqlc.Queries, actor sales.Actor,
		in sales.AcceptGuestRoundInput) (sales.AcceptGuestRoundResult, error)
}

// RoundAcceptor implements guestorder.RoundAcceptor over Sales.
type RoundAcceptor struct {
	Sales GuestRounds
}

var _ guestorder.RoundAcceptor = RoundAcceptor{}

// AcceptGuestOrderRound hands a confirmed round to Sales inside the caller's
// transaction, translating the Sales errors guest ordering has its own codes for.
func (a RoundAcceptor) AcceptGuestOrderRound(
	ctx context.Context,
	q *sqlc.Queries,
	actor guestorder.Actor,
	in guestorder.AcceptRoundInput,
) (guestorder.AcceptRoundResult, error) {
	items := make([]sales.GuestRoundItemInput, len(in.Items))
	for i, it := range in.Items {
		items[i] = sales.GuestRoundItemInput{
			MenuItemID:        it.MenuItemID,
			SizeID:            it.SizeID,
			ModifierOptionIDs: it.ModifierOptionIDs,
			Quantity:          it.Quantity,
			PreparationNote:   it.PreparationNote,
		}
	}
	res, err := a.Sales.AcceptGuestOrderRound(ctx, q, actor, sales.AcceptGuestRoundInput{
		TableID:                in.TableID,
		TargetServiceSessionID: in.TargetServiceSessionID,
		CreateNewSession:       in.CreateNewSession,
		Items:                  items,
		SubmittedAt:            in.SubmittedAt,
	})
	if err != nil {
		switch {
		case errors.Is(err, sales.ErrAmbiguousTableSession):
			return guestorder.AcceptRoundResult{}, guestorder.ErrAmbiguousTableSession
		case errors.Is(err, sales.ErrOpenShiftRequired):
			return guestorder.AcceptRoundResult{}, guestorder.ErrShiftClosed
		case errors.Is(err, sales.ErrTableUnavailable):
			return guestorder.AcceptRoundResult{}, guestorder.ErrTableUnavailable
		case errors.Is(err, sales.ErrTableNotFound):
			return guestorder.AcceptRoundResult{}, guestorder.ErrTableNotFound
		default:
			return guestorder.AcceptRoundResult{}, sales.MapHTTPError(err)
		}
	}
	return guestorder.AcceptRoundResult{
		ServiceSessionID: res.ServiceSessionID,
		OrderID:          res.OrderID,
		CheckID:          res.CheckID,
		CreatedSession:   res.CreatedSession,
	}, nil
}
