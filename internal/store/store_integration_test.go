//go:build integration

package store_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/internal/auth"
	"github.com/Mirai3103/open-pos/internal/platform/command"
	"github.com/Mirai3103/open-pos/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/internal/store"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func seedActor(t *testing.T, q *sqlc.Queries, roles ...string) command.Actor {
	t.Helper()
	ctx := context.Background()
	code := "S" + strings.ReplaceAll(uuid.NewString(), "-", "")[:20]
	row, err := q.CreateStaffIdentity(ctx, sqlc.CreateStaffIdentityParams{
		DisplayName: "Store " + code, Btrim: code, PinHash: "", Enabled: true,
	})
	require.NoError(t, err)
	for _, role := range roles {
		require.NoError(t, q.AddStaffRole(ctx, sqlc.AddStaffRoleParams{StaffIdentityID: row.ID, Role: role}))
	}
	session, err := q.CreateStaffSession(ctx, sqlc.CreateStaffSessionParams{
		TokenHash: "tok_" + uuid.NewString()[:16], StaffIdentityID: row.ID,
		State: auth.SessionStateActive, LastAuthenticatedAt: time.Now(),
		LastHumanActivityAt: time.Now(), ExpiresAt: time.Now().Add(8 * time.Hour),
	})
	require.NoError(t, err)
	return command.Actor{StaffID: row.ID, SessionID: session.ID}
}

func countProfileAudits(t *testing.T, actor command.Actor) int {
	t.Helper()
	var n int
	require.NoError(t, storeTestDB.QueryRow(`SELECT count(*) FROM audit_events
		WHERE event_type = $1 AND actor_id = $2`, store.EventProfileUpdated, actor.StaffID).Scan(&n))
	return n
}

func fullCommand() store.UpdateProfileCommand {
	return store.UpdateProfileCommand{
		RequestID:      uuid.New(),
		StoreName:      "  Quán Mây  ",
		Address:        "12 Lý Tự Trọng",
		Hotline:        "0987 654 321",
		TransferPrefix: "qm",
		VietQR: &store.VietQRInput{
			BankBIN: "970422", AccountNumber: "0987 654 321", AccountName: "Nguyễn Thu Ngân",
		},
	}
}

func resetProfile(t *testing.T, s *store.Slices, manager command.Actor) {
	t.Helper()
	_, _, err := s.Update.Handle(context.Background(), manager, store.UpdateProfileCommand{
		RequestID: uuid.New(), StoreName: "The MAY Coffee", TransferPrefix: "MAY",
	})
	require.NoError(t, err)
}

func TestSeededProfileIsReadable(t *testing.T) {
	q := sqlc.New(storeTestDB)
	s := store.NewSlices(storeTestDB, q)
	resetProfile(t, s, seedActor(t, q, auth.RoleManager))

	got, err := s.Get.Handle(context.Background(), seedActor(t, q, auth.RoleCashier))
	require.NoError(t, err)
	assert.Equal(t, "The MAY Coffee", got.StoreName)
	assert.Equal(t, "MAY", got.TransferPrefix)
	assert.Nil(t, got.VietQR)

	public, err := s.PublicProfile(context.Background())
	require.NoError(t, err)
	assert.Equal(t, store.PublicProfileResponse{StoreName: "The MAY Coffee"}, public)
}

func TestUpdateProfileNormalizesAndAudits(t *testing.T) {
	q := sqlc.New(storeTestDB)
	s := store.NewSlices(storeTestDB, q)
	manager := seedActor(t, q, auth.RoleManager)
	t.Cleanup(func() { resetProfile(t, s, manager) })

	cmd := fullCommand()
	status, got, err := s.Update.Handle(context.Background(), manager, cmd)
	require.NoError(t, err)
	assert.Equal(t, 200, status)
	assert.Equal(t, "Quán Mây", got.StoreName)
	assert.Equal(t, "QM", got.TransferPrefix)
	require.NotNil(t, got.VietQR)
	assert.Equal(t, store.VietQRBeneficiary{
		BankBIN: "970422", BankShortName: "MBBank",
		AccountNumber: "0987654321", AccountName: "NGUYEN THU NGAN",
	}, *got.VietQR)
	assert.Equal(t, 1, countProfileAudits(t, manager))

	// An exact replay returns the stored result and writes nothing.
	_, replay, err := s.Update.Handle(context.Background(), manager, cmd)
	require.NoError(t, err)
	assert.Equal(t, got.StoreName, replay.StoreName)
	assert.Equal(t, 1, countProfileAudits(t, manager))

	// The same values under a new request id change nothing.
	same := fullCommand()
	_, _, err = s.Update.Handle(context.Background(), manager, same)
	require.NoError(t, err)
	assert.Equal(t, 1, countProfileAudits(t, manager))

	// Removing the beneficiary is a change.
	removed := fullCommand()
	removed.VietQR = nil
	_, cleared, err := s.Update.Handle(context.Background(), manager, removed)
	require.NoError(t, err)
	assert.Nil(t, cleared.VietQR)
	assert.Equal(t, 2, countProfileAudits(t, manager))

	var details string
	require.NoError(t, storeTestDB.QueryRow(`SELECT details::text FROM audit_events
		WHERE event_type = $1 AND actor_id = $2 ORDER BY occurred_at DESC LIMIT 1`,
		store.EventProfileUpdated, manager.StaffID).Scan(&details))
	assert.Contains(t, details, `"before"`)
	assert.Contains(t, details, `"after"`)
	assert.Contains(t, details, "NGUYEN THU NGAN")
}

func TestUpdateProfileRefusals(t *testing.T) {
	q := sqlc.New(storeTestDB)
	s := store.NewSlices(storeTestDB, q)

	// A valid command from a Cashier reaches the pipeline and is refused by the
	// capability check, so nothing is written.
	cashier := seedActor(t, q, auth.RoleCashier)
	_, _, err := s.Update.Handle(context.Background(), cashier, fullCommand())
	require.ErrorIs(t, err, command.ErrForbidden)
	assert.Equal(t, 0, countProfileAudits(t, cashier))
	stored, err := s.Get.Handle(context.Background(), cashier)
	require.NoError(t, err)
	assert.Equal(t, "The MAY Coffee", stored.StoreName)
	assert.Nil(t, stored.VietQR)

	manager := seedActor(t, q, auth.RoleManager)
	unknown := fullCommand()
	unknown.VietQR.BankBIN = "000000"
	_, _, err = s.Update.Handle(context.Background(), manager, unknown)
	require.ErrorIs(t, err, store.ErrBankUnknown)

	badName := fullCommand()
	badName.VietQR.AccountName = "Ngân 2"
	_, _, err = s.Update.Handle(context.Background(), manager, badName)
	require.ErrorIs(t, err, store.ErrAccountNameInvalid)

	assert.Equal(t, 0, countProfileAudits(t, manager))
}
