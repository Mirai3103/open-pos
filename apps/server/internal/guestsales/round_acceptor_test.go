package guestsales_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/guestorder"
	"github.com/Mirai3103/open-pos/apps/server/internal/guestsales"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/response"
	"github.com/Mirai3103/open-pos/apps/server/internal/sales"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// stubSales stands in for *sales.Slices: it records the call and returns a
// canned outcome, so the adapter's translation is testable without a database.
type stubSales struct {
	q     *sqlc.Queries
	actor sales.Actor
	in    sales.AcceptGuestRoundInput

	res sales.AcceptGuestRoundResult
	err error
}

func (s *stubSales) AcceptGuestOrderRound(_ context.Context, q *sqlc.Queries, actor sales.Actor,
	in sales.AcceptGuestRoundInput,
) (sales.AcceptGuestRoundResult, error) {
	s.q, s.actor, s.in = q, actor, in
	return s.res, s.err
}

func TestRoundAcceptorForwardsRoundAndResult(t *testing.T) {
	sizeID, targetID := uuid.New(), uuid.New()
	q := &sqlc.Queries{}
	actor := guestorder.Actor{StaffID: uuid.New()}
	in := guestorder.AcceptRoundInput{
		TableID:                uuid.New(),
		TargetServiceSessionID: &targetID,
		CreateNewSession:       true,
		SubmittedAt:            time.Date(2026, 12, 27, 9, 30, 0, 0, time.UTC),
		Items: []guestorder.RoundItemInput{
			{
				MenuItemID:        uuid.New(),
				SizeID:            &sizeID,
				ModifierOptionIDs: []uuid.UUID{uuid.New(), uuid.New()},
				Quantity:          2,
				PreparationNote:   "ít đá",
			},
			{MenuItemID: uuid.New(), Quantity: 1},
		},
	}
	stub := &stubSales{res: sales.AcceptGuestRoundResult{
		ServiceSessionID: uuid.New(),
		OrderID:          uuid.New(),
		CheckID:          uuid.New(),
		CreatedSession:   true,
	}}

	res, err := guestsales.RoundAcceptor{Sales: stub}.AcceptGuestOrderRound(
		context.Background(), q, actor, in)
	require.NoError(t, err)

	assert.Same(t, q, stub.q, "the caller's transaction must reach Sales")
	assert.Equal(t, actor, stub.actor)
	assert.Equal(t, sales.AcceptGuestRoundInput{
		TableID:                in.TableID,
		TargetServiceSessionID: &targetID,
		CreateNewSession:       true,
		SubmittedAt:            in.SubmittedAt,
		Items: []sales.GuestRoundItemInput{
			{
				MenuItemID:        in.Items[0].MenuItemID,
				SizeID:            &sizeID,
				ModifierOptionIDs: in.Items[0].ModifierOptionIDs,
				Quantity:          2,
				PreparationNote:   "ít đá",
			},
			{MenuItemID: in.Items[1].MenuItemID, Quantity: 1},
		},
	}, stub.in)
	assert.Equal(t, guestorder.AcceptRoundResult{
		ServiceSessionID: stub.res.ServiceSessionID,
		OrderID:          stub.res.OrderID,
		CheckID:          stub.res.CheckID,
		CreatedSession:   true,
	}, res)
}

// TestRoundAcceptorTranslatesSalesErrors follows each Sales failure through to
// the code the guest-order routes answer with.
func TestRoundAcceptorTranslatesSalesErrors(t *testing.T) {
	unmapped := errors.New("connection reset")

	tests := []struct {
		name     string
		salesErr error
		wantIs   error
		status   int
		code     string
	}{
		{
			name:     "ambiguous table session",
			salesErr: sales.ErrAmbiguousTableSession,
			wantIs:   guestorder.ErrAmbiguousTableSession,
			status:   http.StatusConflict,
			code:     "AMBIGUOUS_TABLE_SESSION",
		},
		{
			name:     "no open shift",
			salesErr: fmt.Errorf("%w: session belongs to another shift", sales.ErrOpenShiftRequired),
			wantIs:   guestorder.ErrShiftClosed,
			status:   http.StatusConflict,
			code:     "SHIFT_NOT_OPEN",
		},
		{
			name:     "table unavailable",
			salesErr: fmt.Errorf("%w: %s", sales.ErrTableUnavailable, "Bàn 1"),
			wantIs:   guestorder.ErrTableUnavailable,
			status:   http.StatusConflict,
			code:     "TABLE_UNAVAILABLE",
		},
		{
			name:     "table not found",
			salesErr: fmt.Errorf("%w: %s", sales.ErrTableNotFound, uuid.New()),
			wantIs:   guestorder.ErrTableNotFound,
			status:   http.StatusNotFound,
			code:     "GUEST_TABLE_NOT_FOUND",
		},
		{
			name:     "other sales errors keep their sales code",
			salesErr: fmt.Errorf("%w: editable draft already has items", sales.ErrNewOrderDraftNotAvailable),
			wantIs:   sales.ErrNewOrderDraftNotAvailable,
			status:   http.StatusConflict,
			code:     "NEW_ORDER_DRAFT_NOT_AVAILABLE",
		},
		{
			name:     "modifier group retired keeps sales code",
			salesErr: fmt.Errorf("%w: Cà phê", sales.ErrModifierGroupRetired),
			wantIs:   sales.ErrModifierGroupRetired,
			status:   http.StatusConflict,
			code:     "MODIFIER_GROUP_RETIRED",
		},
		{
			name:     "modifier group unavailable keeps sales code",
			salesErr: fmt.Errorf("%w: Cà phê", sales.ErrModifierGroupUnavailable),
			wantIs:   sales.ErrModifierGroupUnavailable,
			status:   http.StatusConflict,
			code:     "MODIFIER_GROUP_UNAVAILABLE",
		},
		{
			name:     "unmapped errors keep their cause",
			salesErr: unmapped,
			wantIs:   unmapped,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			acceptor := guestsales.RoundAcceptor{Sales: &stubSales{
				res: sales.AcceptGuestRoundResult{OrderID: uuid.New()},
				err: tt.salesErr,
			}}

			res, err := acceptor.AcceptGuestOrderRound(context.Background(), nil,
				guestorder.Actor{}, guestorder.AcceptRoundInput{})

			require.ErrorIs(t, err, tt.wantIs)
			assert.Zero(t, res, "a failed round reports no Sales records")

			var coded *response.CodedError
			if tt.code == "" {
				assert.False(t, errors.As(guestorder.MapHTTPError(err), &coded))
				return
			}
			require.ErrorAs(t, guestorder.MapHTTPError(err), &coded)
			assert.Equal(t, tt.status, coded.Status)
			assert.Equal(t, tt.code, coded.Code)
		})
	}
}
