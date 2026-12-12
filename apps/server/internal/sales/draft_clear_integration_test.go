//go:build integration

package sales_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/sales"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// clearOrderDraft runs Clear Order Draft under a caller-chosen request id.
func (e *salesEnv) clearOrderDraft(t *testing.T, sessionID, requestID uuid.UUID) (
	sales.ServiceSessionResponse, int, error,
) {
	t.Helper()
	status, resp, err := sales.NewClearOrderDraftHandler(e.Runner).
		Handle(context.Background(), e.Actor, sales.ClearOrderDraftCommand{
			RequestID: requestID, ServiceSessionID: sessionID,
		})
	return resp, status, err
}

func TestClearOrderDraftEmptiesTheRound(t *testing.T) {
	env := newSalesEnv(t)
	session := env.commitDineInDraft(t, 1)
	env.Submit(t, session.ID)
	_, err := env.TryStartNewDraft(t, session.ID)
	require.NoError(t, err)
	env.AddDraftItem(t, session.ID, env.CoffeeID, nil)
	env.AddDraftItem(t, session.ID, env.TeaID, nil)
	before := env.GetSessionOK(t, session.ID)
	require.Len(t, before.Draft.Items, 2)

	got, status, err := env.clearOrderDraft(t, session.ID, uuid.New())
	require.NoError(t, err)
	require.Equal(t, 200, status)
	require.NotNil(t, got.Draft)
	require.Equal(t, sales.DraftStateEditable, got.Draft.State)
	require.Empty(t, got.Draft.Items)
	require.Len(t, got.Orders, 1, "clearing a draft never touches the Order")

	require.Equal(t, 1, env.countAuditEvents(t, sales.EventOrderDraftCleared))
	var details []byte
	require.NoError(t, env.DB.QueryRow(
		`SELECT details FROM audit_events WHERE event_type = $1`,
		sales.EventOrderDraftCleared).Scan(&details))
	var decoded struct {
		RemovedDraftItemIDs []uuid.UUID `json:"removed_draft_item_ids"`
		RemovedItemCount    int         `json:"removed_item_count"`
	}
	require.NoError(t, json.Unmarshal(details, &decoded))
	require.Len(t, decoded.RemovedDraftItemIDs, 2)
	require.Equal(t, 2, decoded.RemovedItemCount)
}

func TestClearOrderDraftEmptyIsNoOp(t *testing.T) {
	env := newSalesEnv(t)
	session := env.StartTakeaway(t)
	env.AddDraftItem(t, session.ID, env.CoffeeID, nil)

	_, _, err := env.clearOrderDraft(t, session.ID, uuid.New())
	require.NoError(t, err)
	require.Equal(t, 1, env.countAuditEvents(t, sales.EventOrderDraftCleared))

	got, status, err := env.clearOrderDraft(t, session.ID, uuid.New())
	require.NoError(t, err)
	require.Equal(t, 200, status)
	require.Empty(t, got.Draft.Items)
	require.Equal(t, 1, env.countAuditEvents(t, sales.EventOrderDraftCleared),
		"an already empty draft writes no audit")
}

func TestClearOrderDraftWithoutEditableDraft(t *testing.T) {
	env := newSalesEnv(t)
	session := env.commitTakeawayDraft(t, 1)

	_, _, err := env.clearOrderDraft(t, session.ID, uuid.New())
	require.ErrorIs(t, err, sales.ErrEditableDraftNotFound)
	require.Zero(t, env.countAuditEvents(t, sales.EventOrderDraftCleared))
}
