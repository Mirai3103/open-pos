//go:build integration

package sales_test

import (
	"context"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/hooks"
	"github.com/Mirai3103/open-pos/apps/server/internal/sales"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func acceptGuestRoundInTx(t *testing.T, env *salesEnv, slices *sales.Slices,
	in sales.AcceptGuestRoundInput,
) (sales.AcceptGuestRoundResult, error) {
	t.Helper()
	ctx := context.Background()
	tx, err := env.DB.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer tx.Rollback() //nolint:errcheck

	q := env.Queries.WithTx(tx)
	res, err := slices.AcceptGuestOrderRound(ctx, q, env.Actor, in)
	if err != nil {
		return sales.AcceptGuestRoundResult{}, err
	}
	require.NoError(t, tx.Commit())
	return res, nil
}

func TestAcceptGuestOrderRound(t *testing.T) {
	t.Run("empty table creates dine-in session, commits check, submits order and publishes units hook", func(t *testing.T) {
		env := newSalesEnv(t)
		slices := sales.NewSlices(env.DB, env.Queries)

		bus := hooks.New()
		var createdEvents []hooks.PreparationUnitsCreated
		bus.OnPreparationUnitsCreated(func(_ context.Context, _ *sqlc.Queries, ev hooks.PreparationUnitsCreated) error {
			createdEvents = append(createdEvents, ev)
			return nil
		})
		slices.Runner.SetHooks(bus)

		res, err := acceptGuestRoundInTx(t, env, slices, sales.AcceptGuestRoundInput{
			TableID: env.TableID,
			Items: []sales.GuestRoundItemInput{
				{
					MenuItemID:        env.CoffeeID,
					ModifierOptionIDs: []uuid.UUID{env.ToppingOptionID},
					Quantity:          2,
					PreparationNote:   "Ít đá",
				},
				{
					MenuItemID: env.SizedItemID,
					SizeID:     &env.LargeSizeID,
					Quantity:   1,
				},
			},
		})
		require.NoError(t, err)
		require.True(t, res.CreatedSession)
		require.NotEqual(t, uuid.Nil, res.ServiceSessionID)
		require.NotEqual(t, uuid.Nil, res.OrderID)
		require.NotEqual(t, uuid.Nil, res.CheckID)

		session := env.GetSessionOK(t, res.ServiceSessionID)
		require.Equal(t, sales.ModeDineIn, session.ServiceMode)
		require.Equal(t, sales.StateActive, session.State)
		require.Len(t, session.Tables, 1)
		require.Equal(t, env.TableID, session.Tables[0].ID)
		require.Len(t, session.Checks, 1)
		require.Equal(t, res.CheckID, session.Checks[0].ID)
		// 2 * (25,000 + 5,000) + 1 * 30,000 = 90,000 VND
		require.EqualValues(t, 90_000, session.Checks[0].ChargeVND)
		require.Len(t, session.Orders, 1)
		require.Equal(t, res.OrderID, session.Orders[0].ID)
		require.Len(t, session.PreparationUnits, 3)

		// Inventory/extension hook must fire synchronously inside the submit path.
		require.Len(t, createdEvents, 1)
		require.Equal(t, hooks.OriginSubmit, createdEvents[0].Origin)
		require.Len(t, createdEvents[0].Units, 3)

		coffeeUnits := 0
		sizedUnits := 0
		for _, u := range createdEvents[0].Units {
			switch u.MenuItemID {
			case env.CoffeeID:
				coffeeUnits++
				require.Nil(t, u.SizeID)
				require.Equal(t, []uuid.UUID{env.ToppingOptionID}, u.ModifierOptionIDs)
			case env.SizedItemID:
				sizedUnits++
				require.NotNil(t, u.SizeID)
				require.Equal(t, env.LargeSizeID, *u.SizeID)
				require.Empty(t, u.ModifierOptionIDs)
			default:
				t.Fatalf("unexpected menu item id in created unit: %s", u.MenuItemID)
			}
		}
		require.Equal(t, 2, coffeeUnits)
		require.Equal(t, 1, sizedUnits)
	})

	t.Run("table with 1 active session appends a second order round into the same session and check", func(t *testing.T) {
		env := newSalesEnv(t)
		slices := sales.NewSlices(env.DB, env.Queries)

		first, err := acceptGuestRoundInTx(t, env, slices, sales.AcceptGuestRoundInput{
			TableID: env.TableID,
			Items: []sales.GuestRoundItemInput{
				{MenuItemID: env.CoffeeID, Quantity: 1},
			},
		})
		require.NoError(t, err)
		require.True(t, first.CreatedSession)

		second, err := acceptGuestRoundInTx(t, env, slices, sales.AcceptGuestRoundInput{
			TableID: env.TableID,
			Items: []sales.GuestRoundItemInput{
				{MenuItemID: env.TeaID, Quantity: 2},
			},
		})
		require.NoError(t, err)
		require.False(t, second.CreatedSession)
		require.Equal(t, first.ServiceSessionID, second.ServiceSessionID)
		require.Equal(t, first.CheckID, second.CheckID)
		require.NotEqual(t, first.OrderID, second.OrderID)

		session := env.GetSessionOK(t, first.ServiceSessionID)
		require.Len(t, session.Orders, 2)
		require.Len(t, session.Checks, 1)
		// 25,000 + 2 * 20,000 = 65,000 VND
		require.EqualValues(t, 65_000, session.Checks[0].ChargeVND)
		require.Len(t, session.PreparationUnits, 3)
	})

	t.Run("table with 2 active sessions requires target_service_session_id or create_new_session", func(t *testing.T) {
		env := newSalesEnv(t)
		slices := sales.NewSlices(env.DB, env.Queries)

		session1 := env.StartDineIn(t, env.TableID)
		session2 := env.StartDineIn(t, env.TableID)

		_, err := acceptGuestRoundInTx(t, env, slices, sales.AcceptGuestRoundInput{
			TableID: env.TableID,
			Items:   []sales.GuestRoundItemInput{{MenuItemID: env.CoffeeID, Quantity: 1}},
		})
		require.ErrorIs(t, err, sales.ErrAmbiguousTableSession)

		unknownID := uuid.New()
		_, err = acceptGuestRoundInTx(t, env, slices, sales.AcceptGuestRoundInput{
			TableID:                env.TableID,
			TargetServiceSessionID: &unknownID,
			Items:                  []sales.GuestRoundItemInput{{MenuItemID: env.CoffeeID, Quantity: 1}},
		})
		require.ErrorIs(t, err, sales.ErrServiceSessionNotFound)

		res, err := acceptGuestRoundInTx(t, env, slices, sales.AcceptGuestRoundInput{
			TableID:                env.TableID,
			TargetServiceSessionID: &session2.ID,
			Items:                  []sales.GuestRoundItemInput{{MenuItemID: env.TeaID, Quantity: 1}},
		})
		require.NoError(t, err)
		require.False(t, res.CreatedSession)
		require.Equal(t, session2.ID, res.ServiceSessionID)

		got1 := env.GetSessionOK(t, session1.ID)
		require.Empty(t, got1.Orders)
		got2 := env.GetSessionOK(t, session2.ID)
		require.Len(t, got2.Orders, 1)
		require.Equal(t, res.OrderID, got2.Orders[0].ID)

		// CreateNewSession explicitly opens a third session on the same table.
		resNew, err := acceptGuestRoundInTx(t, env, slices, sales.AcceptGuestRoundInput{
			TableID:          env.TableID,
			CreateNewSession: true,
			Items:            []sales.GuestRoundItemInput{{MenuItemID: env.CoffeeID, Quantity: 1}},
		})
		require.NoError(t, err)
		require.True(t, resNew.CreatedSession)
		require.NotEqual(t, session1.ID, resNew.ServiceSessionID)
		require.NotEqual(t, session2.ID, resNew.ServiceSessionID)
	})

	t.Run("closing the last active session on a table publishes ServiceSessionClosed with TableIDs", func(t *testing.T) {
		env := newSalesEnv(t)
		slices := sales.NewSlices(env.DB, env.Queries)

		bus := hooks.New()
		var closedEvents []hooks.ServiceSessionClosed
		var remainingDuringHook []int
		bus.OnServiceSessionClosed(func(ctx context.Context, q *sqlc.Queries, ev hooks.ServiceSessionClosed) error {
			closedEvents = append(closedEvents, ev)
			for _, tid := range ev.TableIDs {
				open, err := q.ListOpenServiceSessionIDsForTable(ctx, tid)
				if err != nil {
					return err
				}
				remainingDuringHook = append(remainingDuringHook, len(open))
			}
			return nil
		})
		env.Runner.SetHooks(bus)

		res, err := acceptGuestRoundInTx(t, env, slices, sales.AcceptGuestRoundInput{
			TableID: env.TableID,
			Items:   []sales.GuestRoundItemInput{{MenuItemID: env.CoffeeID, Quantity: 1}},
		})
		require.NoError(t, err)

		charge := env.checkCharge(t, res.CheckID)
		_, _, err = env.payCash(t, res.CheckID, charge, charge)
		require.NoError(t, err)
		env.FulfillAll(t, res.ServiceSessionID)

		env.Close(t, res.ServiceSessionID)

		require.Len(t, closedEvents, 1)
		require.Equal(t, res.ServiceSessionID, closedEvents[0].ServiceSessionID)
		require.Equal(t, []uuid.UUID{env.TableID}, closedEvents[0].TableIDs)
		require.Equal(t, []int{0}, remainingDuringHook,
			"hook must observe the session as closed and its table assignments released inside the same tx")

		// Duplicate close must not re-publish the event.
		env.Close(t, res.ServiceSessionID)
		require.Len(t, closedEvents, 1)
	})

	t.Run("validates open shift, empty items, catalog pricing, and table availability", func(t *testing.T) {
		env := newSalesEnv(t)
		slices := sales.NewSlices(env.DB, env.Queries)

		_, err := acceptGuestRoundInTx(t, env, slices, sales.AcceptGuestRoundInput{
			TableID: env.TableID,
			Items:   nil,
		})
		require.ErrorIs(t, err, sales.ErrEmptyDraft)

		// Sized item without SizeID is rejected by Commit's BuildSnapshot.
		_, err = acceptGuestRoundInTx(t, env, slices, sales.AcceptGuestRoundInput{
			TableID: env.TableID,
			Items:   []sales.GuestRoundItemInput{{MenuItemID: env.SizedItemID, Quantity: 1}},
		})
		require.ErrorIs(t, err, sales.ErrCommitSizeRequired)

		// Unavailable table cannot open a new session.
		unavailableTableID := seedTable(t, env.DB, "Bàn đóng")
		_, err = env.DB.Exec(`UPDATE tables SET available = FALSE WHERE id = $1`, unavailableTableID)
		require.NoError(t, err)
		_, err = acceptGuestRoundInTx(t, env, slices, sales.AcceptGuestRoundInput{
			TableID: unavailableTableID,
			Items:   []sales.GuestRoundItemInput{{MenuItemID: env.CoffeeID, Quantity: 1}},
		})
		require.ErrorIs(t, err, sales.ErrTableUnavailable)

		// Closed shift blocks new rounds.
		env.CloseShift(t)
		_, err = acceptGuestRoundInTx(t, env, slices, sales.AcceptGuestRoundInput{
			TableID: env.TableID,
			Items:   []sales.GuestRoundItemInput{{MenuItemID: env.CoffeeID, Quantity: 1}},
		})
		require.ErrorIs(t, err, sales.ErrOpenShiftRequired)
	})

	t.Run("protects non-empty POS draft, merges duplicate compositions, and rolls back failed close hooks", func(t *testing.T) {
		env := newSalesEnv(t)
		slices := sales.NewSlices(env.DB, env.Queries)
		ctx := context.Background()

		// Non-empty editable draft on the target session is refused rather than silently committed.
		posSession := env.StartDineIn(t, env.TableID)
		env.AddDraftItem(t, posSession.ID, env.CoffeeID, nil)
		_, err := acceptGuestRoundInTx(t, env, slices, sales.AcceptGuestRoundInput{
			TableID:                env.TableID,
			TargetServiceSessionID: &posSession.ID,
			Items:                  []sales.GuestRoundItemInput{{MenuItemID: env.TeaID, Quantity: 1}},
		})
		require.ErrorIs(t, err, sales.ErrNewOrderDraftNotAvailable)

		// Duplicate compositions in the same guest round merge cleanly without unique-index failure.
		table2 := seedTable(t, env.DB, "Bàn 2")
		res, err := acceptGuestRoundInTx(t, env, slices, sales.AcceptGuestRoundInput{
			TableID: table2,
			Items: []sales.GuestRoundItemInput{
				{MenuItemID: env.TeaID, Quantity: 2, PreparationNote: "Không đường"},
				{MenuItemID: env.TeaID, Quantity: 1, PreparationNote: "  Không đường  "},
			},
		})
		require.NoError(t, err)
		got := env.GetSessionOK(t, res.ServiceSessionID)
		require.EqualValues(t, 60_000, got.Checks[0].ChargeVND)
		require.Len(t, got.PreparationUnits, 3)

		// Every audit event created for this session must resolve service_session_id.
		var linkedAudits int
		require.NoError(t, env.DB.QueryRowContext(ctx,
			`SELECT count(*) FROM audit_events WHERE service_session_id = $1`,
			res.ServiceSessionID).Scan(&linkedAudits))
		require.GreaterOrEqual(t, linkedAudits, 4,
			"session start, table assignment, commit, and submit audits must link to the session")

		// Multi-table session closure reports every released table and rolls back if a subscriber errors.
		table3 := seedTable(t, env.DB, "Bàn 3")
		_, _, err = sales.NewSetSessionTablesHandler(env.Runner).Handle(ctx, env.Actor,
			sales.SetSessionTablesCommand{
				RequestID:        uuid.New(),
				ServiceSessionID: res.ServiceSessionID,
				TableIDs:         []uuid.UUID{table2, table3},
			})
		require.NoError(t, err)

		charge := env.checkCharge(t, res.CheckID)
		_, _, err = env.payCash(t, res.CheckID, charge, charge)
		require.NoError(t, err)
		env.FulfillAll(t, res.ServiceSessionID)

		failingBus := hooks.New()
		failingBus.OnServiceSessionClosed(func(context.Context, *sqlc.Queries, hooks.ServiceSessionClosed) error {
			return sales.ErrRequestConflict // arbitrary sentinel error
		})
		env.Runner.SetHooks(failingBus)
		_, _, err = env.TryClose(t, res.ServiceSessionID)
		require.ErrorIs(t, err, sales.ErrRequestConflict)
		require.Equal(t, sales.StateActive, env.GetSessionOK(t, res.ServiceSessionID).State,
			"hook failure must roll back session closure")

		okBus := hooks.New()
		var gotClosed hooks.ServiceSessionClosed
		okBus.OnServiceSessionClosed(func(_ context.Context, _ *sqlc.Queries, ev hooks.ServiceSessionClosed) error {
			gotClosed = ev
			return nil
		})
		env.Runner.SetHooks(okBus)
		env.Close(t, res.ServiceSessionID)
		require.Equal(t, res.ServiceSessionID, gotClosed.ServiceSessionID)
		require.ElementsMatch(t, []uuid.UUID{table2, table3}, gotClosed.TableIDs)
	})

	t.Run("refuses retired and unavailable required groups and accepts retired category", func(t *testing.T) {
		env := newSalesEnv(t)
		slices := sales.NewSlices(env.DB, env.Queries)

		t.Run("retired required group with chosen option returns ErrModifierGroupRetired", func(t *testing.T) {
			itemID := seedMenuItem(t, env.DB, "GuestReqRet "+uuid.NewString()[:8], 25_000)
			groupID := seedRequiredModifierGroup(t, env.DB, "GuestReqRetG "+uuid.NewString()[:8], 1, 1)
			optID := seedModifierOption(t, env.DB, groupID, "Opt "+uuid.NewString()[:8])
			attachGroupToItem(t, env.DB, itemID, groupID)

			_, err := env.DB.Exec(`UPDATE modifier_groups SET retired_at = now(), retirement_reason = 'test' WHERE id = $1`, groupID)
			require.NoError(t, err)

			tableID := seedTable(t, env.DB, "Bàn GR1 "+uuid.NewString()[:6])
			_, err = acceptGuestRoundInTx(t, env, slices, sales.AcceptGuestRoundInput{
				TableID: tableID,
				Items: []sales.GuestRoundItemInput{
					{MenuItemID: itemID, ModifierOptionIDs: []uuid.UUID{optID}, Quantity: 1},
				},
			})
			require.ErrorIs(t, err, sales.ErrModifierGroupRetired)
		})

		t.Run("all options of active required group unavailable returns ErrModifierGroupUnavailable", func(t *testing.T) {
			itemID := seedMenuItem(t, env.DB, "GuestReqUnavail "+uuid.NewString()[:8], 25_000)
			groupID := seedRequiredModifierGroup(t, env.DB, "GuestReqUnavailG "+uuid.NewString()[:8], 1, 1)
			optID := seedModifierOption(t, env.DB, groupID, "Opt "+uuid.NewString()[:8])
			attachGroupToItem(t, env.DB, itemID, groupID)

			_, err := env.DB.Exec(`UPDATE modifier_options SET available = false WHERE id = $1`, optID)
			require.NoError(t, err)

			tableID := seedTable(t, env.DB, "Bàn GR2 "+uuid.NewString()[:6])
			_, err = acceptGuestRoundInTx(t, env, slices, sales.AcceptGuestRoundInput{
				TableID: tableID,
				Items: []sales.GuestRoundItemInput{
					{MenuItemID: itemID, ModifierOptionIDs: []uuid.UUID{optID}, Quantity: 1},
				},
			})
			require.ErrorIs(t, err, sales.ErrModifierGroupUnavailable)
		})

		t.Run("item in retired category still accepted (ADR-096)", func(t *testing.T) {
			catID := seedMenuCategory(t, env.DB, "GuestRetCat "+uuid.NewString()[:8])
			itemID := seedMenuItemInCategory(t, env.DB, catID, "GuestRetCatItem "+uuid.NewString()[:8], 25_000)

			_, err := env.DB.Exec(`UPDATE menu_categories SET retired_at = now(), retirement_reason = 'test' WHERE id = $1`, catID)
			require.NoError(t, err)

			tableID := seedTable(t, env.DB, "Bàn GR3 "+uuid.NewString()[:6])
			res, err := acceptGuestRoundInTx(t, env, slices, sales.AcceptGuestRoundInput{
				TableID: tableID,
				Items: []sales.GuestRoundItemInput{
					{MenuItemID: itemID, Quantity: 1},
				},
			})
			require.NoError(t, err)
			require.NotEqual(t, uuid.Nil, res.OrderID)
		})
	})
}
