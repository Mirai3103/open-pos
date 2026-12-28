//go:build integration

package sales_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/Mirai3103/open-pos/apps/server/internal/preparation"
	"github.com/Mirai3103/open-pos/apps/server/internal/sales"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func setOrderNote(t *testing.T, runner *sales.Runner, actor sales.Actor,
	sessionID uuid.UUID, requestID uuid.UUID, note string,
) (int, sales.ServiceSessionResponse, error) {
	t.Helper()
	status, resp, err := sales.NewSetOrderNoteHandler(runner).Handle(
		context.Background(), actor, sales.SetOrderNoteCommand{
			RequestID:        requestID,
			ServiceSessionID: sessionID,
			Note:             note,
		})
	if err != nil {
		status, err = mapErrorStatus(err)
	}
	return status, resp, err
}

func latestOrderNoteAudit(t *testing.T, env *salesEnv, sessionID uuid.UUID) (
	gotSessionID uuid.UUID, note *string, previous *string,
) {
	t.Helper()
	var details []byte
	err := env.DB.QueryRow(`
		SELECT service_session_id, details
		FROM audit_events
		WHERE event_type = $1 AND service_session_id = $2
		ORDER BY occurred_at DESC, id DESC
		LIMIT 1`, sales.EventOrderNoteSet, sessionID).Scan(&gotSessionID, &details)
	require.NoError(t, err)

	var payload struct {
		ServiceSessionID uuid.UUID `json:"service_session_id"`
		Note             *string   `json:"note"`
		Previous         *string   `json:"previous"`
	}
	require.NoError(t, json.Unmarshal(details, &payload))
	require.Equal(t, sessionID, payload.ServiceSessionID)
	return gotSessionID, payload.Note, payload.Previous
}

func TestOrderNoteSetClearAndAudit(t *testing.T) {
	env := newSalesEnv(t)
	session := env.StartTakeaway(t)
	require.Nil(t, session.OrderNote)

	status, updated, err := setOrderNote(t, env.Runner, env.Actor, session.ID, uuid.New(), "  Ít đá  ")
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status)
	require.NotNil(t, updated.OrderNote)
	require.Equal(t, "Ít đá", *updated.OrderNote)

	auditSessionID, note, prev := latestOrderNoteAudit(t, env, session.ID)
	require.Equal(t, session.ID, auditSessionID)
	require.NotNil(t, note)
	require.Equal(t, "Ít đá", *note)
	require.Nil(t, prev)
	require.Equal(t, 1, env.countAuditEvents(t, sales.EventOrderNoteSet))

	// Active sessions list also carries order_note.
	list, err := sales.NewListActiveSessionsHandler(env.Runner).Handle(context.Background(), env.Actor)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.NotNil(t, list[0].OrderNote)
	require.Equal(t, "Ít đá", *list[0].OrderNote)

	// Blank clears to NULL and records previous value.
	status, cleared, err := setOrderNote(t, env.Runner, env.Actor, session.ID, uuid.New(), "   ")
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status)
	require.Nil(t, cleared.OrderNote)

	_, note, prev = latestOrderNoteAudit(t, env, session.ID)
	require.Nil(t, note)
	require.NotNil(t, prev)
	require.Equal(t, "Ít đá", *prev)
	require.Equal(t, 2, env.countAuditEvents(t, sales.EventOrderNoteSet))

	var dbNote *string
	require.NoError(t, env.DB.QueryRow(`SELECT order_note FROM service_sessions WHERE id = $1`, session.ID).Scan(&dbNote))
	require.Nil(t, dbNote)
}

func TestOrderNoteRuneLengthValidation(t *testing.T) {
	env := newSalesEnv(t)
	session := env.StartTakeaway(t)

	// 200 multi-byte Vietnamese runes succeed.
	exact200 := strings.Repeat("ă", 200)
	require.Equal(t, 200, utf8.RuneCountInString(exact200))
	require.Greater(t, len(exact200), 200)

	status, updated, err := setOrderNote(t, env.Runner, env.Actor, session.ID, uuid.New(), " "+exact200+" ")
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status)
	require.NotNil(t, updated.OrderNote)
	require.Equal(t, exact200, *updated.OrderNote)

	// 201 runes refused with INVALID_ORDER_NOTE (400).
	tooLong := strings.Repeat("ă", 201)
	status, _, err = setOrderNote(t, env.Runner, env.Actor, session.ID, uuid.New(), tooLong)
	require.ErrorIs(t, err, sales.ErrInvalidOrderNote)
	require.Equal(t, http.StatusBadRequest, status)

	// Existing note stays unchanged.
	got := env.GetSessionOK(t, session.ID)
	require.NotNil(t, got.OrderNote)
	require.Equal(t, exact200, *got.OrderNote)
}

func TestOrderNoteAllowedAfterFullPaymentRefusedWhenClosed(t *testing.T) {
	env := newSalesEnv(t)
	session := env.orderedDineIn(t, env.TableID, env.CoffeeID)
	checkID := env.soleCheckID(t, session.ID)
	charge := env.checkCharge(t, checkID)
	_, payStatus, err := env.payCash(t, checkID, charge, charge)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, payStatus)

	// Still ACTIVE after full payment -> allowed!
	status, updated, err := setOrderNote(t, env.Runner, env.Actor, session.ID, uuid.New(), "Mang ra sau 10p")
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status)
	require.NotNil(t, updated.OrderNote)
	require.Equal(t, "Mang ra sau 10p", *updated.OrderNote)

	// Queue unit sees the updated order note.
	prepRunner := preparation.NewRunner(env.DB, env.Queries)
	barista := seedActor(t, env.Queries, []string{"BARISTA"})
	queue, err := preparation.NewActiveQueueHandler(prepRunner).Handle(
		context.Background(),
		preparation.Actor{StaffID: barista.StaffID, SessionID: barista.SessionID},
		"",
	)
	require.NoError(t, err)
	require.NotEmpty(t, queue.Units)
	require.NotNil(t, queue.Units[0].OrderNote)
	require.Equal(t, "Mang ra sau 10p", *queue.Units[0].OrderNote)

	// Close the session -> Completed Sale carries order_note.
	env.FulfillAll(t, session.ID)
	closed := env.Close(t, session.ID)
	require.NotNil(t, closed.OrderNote)
	require.Equal(t, "Mang ra sau 10p", *closed.OrderNote)

	detail, _, err := env.GetCompletedSale(t, closed.ID)
	require.NoError(t, err)
	require.NotNil(t, detail.OrderNote)
	require.Equal(t, "Mang ra sau 10p", *detail.OrderNote)

	// Refused on closed Session.
	status, _, err = setOrderNote(t, env.Runner, env.Actor, session.ID, uuid.New(), "Không được sửa")
	require.ErrorIs(t, err, sales.ErrServiceSessionClosed)
	require.Equal(t, http.StatusConflict, status)
}

func TestOrderNoteIdempotentReplay(t *testing.T) {
	env := newSalesEnv(t)
	session := env.StartTakeaway(t)
	reqID := uuid.New()

	status1, resp1, err := setOrderNote(t, env.Runner, env.Actor, session.ID, reqID, "Ít đường")
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status1)

	status2, resp2, err := setOrderNote(t, env.Runner, env.Actor, session.ID, reqID, "  Ít đường  ")
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status2)
	require.Equal(t, resp1.OrderNote, resp2.OrderNote)
	require.Equal(t, 1, env.countAuditEvents(t, sales.EventOrderNoteSet))
}

func TestOrderNoteSessionMerge(t *testing.T) {
	t.Run("survivor first joined with middle dot", func(t *testing.T) {
		env := newSalesEnv(t)
		tableA := seedTable(t, env.DB, "Bàn 2")
		b := env.orderedDineIn(t, env.TableID, env.CoffeeID)
		a := env.orderedDineIn(t, tableA, env.TeaID)

		_, _, err := setOrderNote(t, env.Runner, env.Actor, b.ID, uuid.New(), "B")
		require.NoError(t, err)
		_, _, err = setOrderNote(t, env.Runner, env.Actor, a.ID, uuid.New(), "A")
		require.NoError(t, err)

		merged, status, err := env.mergeSessions(t, a.ID, b.ID)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, status)
		require.NotNil(t, merged.OrderNote)
		require.Equal(t, "B · A", *merged.OrderNote)

		_, note, previous := latestOrderNoteAudit(t, env, b.ID)
		require.Equal(t, "B · A", *note)
		require.Equal(t, "B", *previous)
	})

	t.Run("only survivor has note", func(t *testing.T) {
		env := newSalesEnv(t)
		tableA := seedTable(t, env.DB, "Bàn 2")
		b := env.orderedDineIn(t, env.TableID, env.CoffeeID)
		a := env.orderedDineIn(t, tableA, env.TeaID)

		_, _, err := setOrderNote(t, env.Runner, env.Actor, b.ID, uuid.New(), "Chỉ B")
		require.NoError(t, err)

		merged, status, err := env.mergeSessions(t, a.ID, b.ID)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, status)
		require.NotNil(t, merged.OrderNote)
		require.Equal(t, "Chỉ B", *merged.OrderNote)
	})

	t.Run("only absorbed has note", func(t *testing.T) {
		env := newSalesEnv(t)
		tableA := seedTable(t, env.DB, "Bàn 2")
		b := env.orderedDineIn(t, env.TableID, env.CoffeeID)
		a := env.orderedDineIn(t, tableA, env.TeaID)

		_, _, err := setOrderNote(t, env.Runner, env.Actor, a.ID, uuid.New(), "Chỉ A")
		require.NoError(t, err)

		merged, status, err := env.mergeSessions(t, a.ID, b.ID)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, status)
		require.NotNil(t, merged.OrderNote)
		require.Equal(t, "Chỉ A", *merged.OrderNote)
	})

	t.Run("neither has note", func(t *testing.T) {
		env := newSalesEnv(t)
		tableA := seedTable(t, env.DB, "Bàn 2")
		b := env.orderedDineIn(t, env.TableID, env.CoffeeID)
		a := env.orderedDineIn(t, tableA, env.TeaID)

		merged, status, err := env.mergeSessions(t, a.ID, b.ID)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, status)
		require.Nil(t, merged.OrderNote)
	})

	t.Run("truncates combined note to 200 runes and trims boundary space", func(t *testing.T) {
		env := newSalesEnv(t)
		tableA := seedTable(t, env.DB, "Bàn 2")
		b := env.orderedDineIn(t, env.TableID, env.CoffeeID)
		a := env.orderedDineIn(t, tableA, env.TeaID)

		// 199 runes + " · " -> rune 200 is a space! Trimming must satisfy DB btrim CHECK.
		survivorNote := strings.Repeat("ă", 199)
		absorbedNote := "sau"
		_, _, err := setOrderNote(t, env.Runner, env.Actor, b.ID, uuid.New(), survivorNote)
		require.NoError(t, err)
		_, _, err = setOrderNote(t, env.Runner, env.Actor, a.ID, uuid.New(), absorbedNote)
		require.NoError(t, err)

		merged, status, err := env.mergeSessions(t, a.ID, b.ID)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, status)
		require.NotNil(t, merged.OrderNote)
		require.LessOrEqual(t, utf8.RuneCountInString(*merged.OrderNote), 200)
		require.Equal(t, strings.TrimSpace(*merged.OrderNote), *merged.OrderNote)
		require.Equal(t, survivorNote, *merged.OrderNote)
	})

	t.Run("truncates combined note strictly to 200 runes mid-text", func(t *testing.T) {
		env := newSalesEnv(t)
		tableA := seedTable(t, env.DB, "Bàn 2")
		b := env.orderedDineIn(t, env.TableID, env.CoffeeID)
		a := env.orderedDineIn(t, tableA, env.TeaID)

		survivorNote := strings.Repeat("b", 120)
		absorbedNote := strings.Repeat("a", 120)
		_, _, err := setOrderNote(t, env.Runner, env.Actor, b.ID, uuid.New(), survivorNote)
		require.NoError(t, err)
		_, _, err = setOrderNote(t, env.Runner, env.Actor, a.ID, uuid.New(), absorbedNote)
		require.NoError(t, err)

		merged, status, err := env.mergeSessions(t, a.ID, b.ID)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, status)
		require.NotNil(t, merged.OrderNote)
		require.Equal(t, 200, utf8.RuneCountInString(*merged.OrderNote))
		require.Equal(t, survivorNote+" · "+strings.Repeat("a", 77), *merged.OrderNote)
	})
}

func TestOrderNoteHTTPPUT(t *testing.T) {
	e, token := newSalesHTTPHarness(t)
	db, q := openSalesTestDB(t)
	actor := seedActor(t, q, []string{"MANAGER"})
	seedOpenShift(t, q, actor.StaffID)
	runner := sales.NewRunner(db, q)

	_, session, err := sales.NewStartTakeawaySessionHandler(runner).Handle(
		context.Background(), actor, sales.StartTakeawaySessionCommand{RequestID: uuid.New()})
	require.NoError(t, err)

	rec := performAuthorizedRequest(t, e, token, http.MethodPut,
		"/api/v1/sales/service-sessions/"+session.ID.String()+"/note",
		`{"request_id":"`+uuid.NewString()+`","note":"  Ghi chú đơn  "}`)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	var okResp struct {
		Success bool `json:"success"`
		Data    struct {
			OrderNote *string `json:"order_note"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &okResp))
	require.True(t, okResp.Success)
	require.NotNil(t, okResp.Data.OrderNote)
	require.Equal(t, "Ghi chú đơn", *okResp.Data.OrderNote)

	badRec := performAuthorizedRequest(t, e, token, http.MethodPut,
		"/api/v1/sales/service-sessions/"+session.ID.String()+"/note",
		`{"request_id":"`+uuid.NewString()+`","note":"`+strings.Repeat("x", 201)+`"}`)
	require.Equal(t, http.StatusBadRequest, badRec.Code, badRec.Body.String())
	require.Contains(t, badRec.Body.String(), `"INVALID_ORDER_NOTE"`)
}

func TestOrderNoteSameValueAndUnknownSession(t *testing.T) {
	env := newSalesEnv(t)
	session := env.StartTakeaway(t)
	for range 2 {
		status, _, err := setOrderNote(t, env.Runner, env.Actor, session.ID, uuid.New(), "Ít đá")
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, status)
	}
	require.Equal(t, 1, env.countAuditEvents(t, sales.EventOrderNoteSet))

	status, _, err := setOrderNote(t, env.Runner, env.Actor, uuid.New(), uuid.New(), "x")
	require.ErrorIs(t, err, sales.ErrServiceSessionNotFound)
	require.Equal(t, http.StatusNotFound, status)
}
