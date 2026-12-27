//go:build integration

package sales_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/sales"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func addItem(t *testing.T, runner *sales.Runner, actor sales.Actor,
	cmd sales.AddDraftItemCommand,
) (sales.ServiceSessionResponse, error) {
	t.Helper()
	if cmd.RequestID == uuid.Nil {
		cmd.RequestID = uuid.New()
	}
	_, resp, err := sales.NewAddDraftItemHandler(runner).Handle(context.Background(), actor, cmd)
	return resp, err
}

// Adding the same composition twice yields one row with quantity 2. The
// command takes no quantity parameter; it always adds one unit.
func TestAddSameCompositionIncrementsQuantity(t *testing.T) {
	db, q := openSalesTestDB(t)
	truncateSalesTables(t, db)
	runner := sales.NewRunner(db, q)

	actor := seedActor(t, q, []string{"CASHIER"})
	seedOpenShift(t, q, actor.StaffID)
	_, session, err := startTakeaway(t, runner, actor, uuid.New())
	require.NoError(t, err)
	itemID := seedMenuItem(t, db, "Cà phê sữa", 25000)

	cmd := sales.AddDraftItemCommand{ServiceSessionID: session.ID, MenuItemID: itemID}
	_, err = addItem(t, runner, actor, cmd)
	require.NoError(t, err)

	resp, err := addItem(t, runner, actor, cmd)
	require.NoError(t, err)

	require.Len(t, resp.Draft.Items, 1, "the same composition must not create a second line")
	assert.Equal(t, int32(2), resp.Draft.Items[0].Quantity)
	assertAuditEvent(t, db, sales.EventDraftItemAdded, 2)
}

// Two compositions that differ in any component are two lines.
func TestAddDifferentCompositionsAreSeparateLines(t *testing.T) {
	db, q := openSalesTestDB(t)
	truncateSalesTables(t, db)
	runner := sales.NewRunner(db, q)

	actor := seedActor(t, q, []string{"CASHIER"})
	seedOpenShift(t, q, actor.StaffID)
	_, session, err := startTakeaway(t, runner, actor, uuid.New())
	require.NoError(t, err)
	itemID := seedMenuItem(t, db, "Cà phê sữa", 25000)

	_, err = addItem(t, runner, actor, sales.AddDraftItemCommand{
		ServiceSessionID: session.ID, MenuItemID: itemID})
	require.NoError(t, err)

	note := "ít đường"
	resp, err := addItem(t, runner, actor, sales.AddDraftItemCommand{
		ServiceSessionID: session.ID, MenuItemID: itemID, PreparationNote: &note})
	require.NoError(t, err)

	assert.Len(t, resp.Draft.Items, 2, "a different note is a different composition")
}

// Absent modifier_option_ids applies the menu's defaults; an explicitly empty
// list applies none. The two are different requests, not an idempotency
// conflict.
func TestAddAppliesDefaultsOnlyWhenOptionsAbsent(t *testing.T) {
	db, q := openSalesTestDB(t)
	truncateSalesTables(t, db)
	runner := sales.NewRunner(db, q)

	actor := seedActor(t, q, []string{"CASHIER"})
	seedOpenShift(t, q, actor.StaffID)
	_, session, err := startTakeaway(t, runner, actor, uuid.New())
	require.NoError(t, err)

	itemID, defaultOptionID := seedItemWithDefaultOption(t, db)

	withDefaults, err := addItem(t, runner, actor, sales.AddDraftItemCommand{
		ServiceSessionID: session.ID, MenuItemID: itemID})
	require.NoError(t, err)
	require.Len(t, withDefaults.Draft.Items, 1)
	require.Len(t, withDefaults.Draft.Items[0].SelectedModifierOptions, 1)
	assert.Equal(t, defaultOptionID, withDefaults.Draft.Items[0].SelectedModifierOptions[0].ID)

	empty := []uuid.UUID{}
	withNone, err := addItem(t, runner, actor, sales.AddDraftItemCommand{
		ServiceSessionID:  session.ID,
		MenuItemID:        itemID,
		ModifierOptionIDs: &empty,
	})
	require.NoError(t, err)
	assert.Len(t, withNone.Draft.Items, 2,
		"an explicit empty selection is a different composition from the defaults")
}

// A draft tolerates incompleteness: an item whose Menu Item requires a Size is
// accepted with no Size. Commit, in 5B, is where completeness is checked.
func TestAddAcceptsIncompleteConfiguration(t *testing.T) {
	db, q := openSalesTestDB(t)
	truncateSalesTables(t, db)
	runner := sales.NewRunner(db, q)

	actor := seedActor(t, q, []string{"CASHIER"})
	seedOpenShift(t, q, actor.StaffID)
	_, session, err := startTakeaway(t, runner, actor, uuid.New())
	require.NoError(t, err)

	// A sized item has a NULL price_vnd of its own.
	itemID := seedSizedMenuItem(t, db, "Trà sữa")
	seedSize(t, db, itemID, "Lớn", 40000)

	resp, err := addItem(t, runner, actor, sales.AddDraftItemCommand{
		ServiceSessionID: session.ID, MenuItemID: itemID})
	require.NoError(t, err, "a draft holds an item with no Size chosen yet")
	require.Len(t, resp.Draft.Items, 1)
	assert.Nil(t, resp.Draft.Items[0].PriceVND, "an unsized sized-item has no price yet")
}

func TestAddRejectsUnselectableCatalogEntities(t *testing.T) {
	db, q := openSalesTestDB(t)
	truncateSalesTables(t, db)
	runner := sales.NewRunner(db, q)

	actor := seedActor(t, q, []string{"CASHIER"})
	seedOpenShift(t, q, actor.StaffID)
	_, session, err := startTakeaway(t, runner, actor, uuid.New())
	require.NoError(t, err)

	t.Run("unknown menu item", func(t *testing.T) {
		_, err := addItem(t, runner, actor, sales.AddDraftItemCommand{
			ServiceSessionID: session.ID, MenuItemID: uuid.New()})
		require.ErrorIs(t, err, sales.ErrMenuItemNotFound)
	})

	t.Run("unavailable menu item", func(t *testing.T) {
		itemID := seedMenuItem(t, db, "Hết hàng", 20000)
		_, err := db.Exec(`UPDATE menu_items SET available = false WHERE id = $1`, itemID)
		require.NoError(t, err)

		_, err = addItem(t, runner, actor, sales.AddDraftItemCommand{
			ServiceSessionID: session.ID, MenuItemID: itemID})
		require.ErrorIs(t, err, sales.ErrMenuItemUnavailable)
	})

	t.Run("retired menu item", func(t *testing.T) {
		itemID := seedMenuItem(t, db, "Ngừng bán", 20000)
		_, err := db.Exec(`
			UPDATE menu_items SET retired_at = now(), retirement_reason = 'DISCONTINUED'
			WHERE id = $1`, itemID)
		require.NoError(t, err)

		_, err = addItem(t, runner, actor, sales.AddDraftItemCommand{
			ServiceSessionID: session.ID, MenuItemID: itemID})
		require.ErrorIs(t, err, sales.ErrMenuItemRetired)
	})

	t.Run("size belonging to another item", func(t *testing.T) {
		itemA := seedMenuItem(t, db, "Món A", 20000)
		itemB := seedSizedMenuItem(t, db, "Món B")
		foreignSize := seedSize(t, db, itemB, "Lớn", 30000)

		_, err := addItem(t, runner, actor, sales.AddDraftItemCommand{
			ServiceSessionID: session.ID, MenuItemID: itemA, SizeID: &foreignSize})
		require.ErrorIs(t, err, sales.ErrSizeNotFound)
	})
}

// An option whose Group the Item excludes is not selectable here, and reports
// not-found rather than a distinct code.
func TestAddRejectsOptionFromExcludedGroup(t *testing.T) {
	db, q := openSalesTestDB(t)
	truncateSalesTables(t, db)
	runner := sales.NewRunner(db, q)

	actor := seedActor(t, q, []string{"CASHIER"})
	seedOpenShift(t, q, actor.StaffID)
	_, session, err := startTakeaway(t, runner, actor, uuid.New())
	require.NoError(t, err)

	excludingItem, inheritingItem, optionID := seedExclusionFixture(t, db)

	_, err = addItem(t, runner, actor, sales.AddDraftItemCommand{
		ServiceSessionID:  session.ID,
		MenuItemID:        excludingItem,
		ModifierOptionIDs: &[]uuid.UUID{optionID},
	})
	require.ErrorIs(t, err, sales.ErrModifierOptionNotFound)

	_, err = addItem(t, runner, actor, sales.AddDraftItemCommand{
		ServiceSessionID:  session.ID,
		MenuItemID:        inheritingItem,
		ModifierOptionIDs: &[]uuid.UUID{optionID},
	})
	require.NoError(t, err, "the same option is selectable for an item that inherits the group")
}

func TestAddRejectsOverlongPreparationNote(t *testing.T) {
	db, q := openSalesTestDB(t)
	truncateSalesTables(t, db)
	runner := sales.NewRunner(db, q)

	actor := seedActor(t, q, []string{"CASHIER"})
	seedOpenShift(t, q, actor.StaffID)
	_, session, err := startTakeaway(t, runner, actor, uuid.New())
	require.NoError(t, err)
	itemID := seedMenuItem(t, db, "Cà phê sữa", 25000)

	long := strings.Repeat("á", 201)
	_, err = addItem(t, runner, actor, sales.AddDraftItemCommand{
		ServiceSessionID: session.ID, MenuItemID: itemID, PreparationNote: &long})
	require.ErrorIs(t, err, sales.ErrInvalidPreparationNote)
}

// Draft edits stop working once the Session's Shift closes.
func TestAddRejectedAfterShiftCloses(t *testing.T) {
	db, q := openSalesTestDB(t)
	truncateSalesTables(t, db)
	runner := sales.NewRunner(db, q)

	actor := seedActor(t, q, []string{"CASHIER"})
	shiftID := seedOpenShift(t, q, actor.StaffID)
	_, session, err := startTakeaway(t, runner, actor, uuid.New())
	require.NoError(t, err)
	itemID := seedMenuItem(t, db, "Cà phê sữa", 25000)

	_, err = db.Exec(`UPDATE sales_shifts SET state = 'CLOSED' WHERE id = $1`, shiftID)
	require.NoError(t, err)

	_, err = addItem(t, runner, actor, sales.AddDraftItemCommand{
		ServiceSessionID: session.ID, MenuItemID: itemID})
	require.ErrorIs(t, err, sales.ErrEditableDraftNotFound)
}

// modifier_key is derived, never authoritative. It must always equal the
// sorted join of the row's actual option rows.
func TestModifierKeyMatchesStoredOptions(t *testing.T) {
	db, q := openSalesTestDB(t)
	truncateSalesTables(t, db)
	runner := sales.NewRunner(db, q)

	actor := seedActor(t, q, []string{"CASHIER"})
	seedOpenShift(t, q, actor.StaffID)
	_, session, err := startTakeaway(t, runner, actor, uuid.New())
	require.NoError(t, err)

	itemID, optionA, optionB := seedItemWithTwoOptions(t, db)

	_, err = addItem(t, runner, actor, sales.AddDraftItemCommand{
		ServiceSessionID:  session.ID,
		MenuItemID:        itemID,
		ModifierOptionIDs: &[]uuid.UUID{optionB, optionA},
	})
	require.NoError(t, err)

	assertModifierKeyIntegrity(t, db)
}

// A replay returns the projection as it stood when the mutation committed, not
// a fresh read. Idempotency exists so a retried request reproduces its original
// outcome; a client wanting current state issues the read.
func TestReplayReturnsTheCommittedSnapshotNotFreshState(t *testing.T) {
	db, q := openSalesTestDB(t)
	truncateSalesTables(t, db)
	runner := sales.NewRunner(db, q)

	actor := seedActor(t, q, []string{"CASHIER"})
	seedOpenShift(t, q, actor.StaffID)
	_, session, err := startTakeaway(t, runner, actor, uuid.New())
	require.NoError(t, err)
	menuItemID := seedMenuItem(t, db, "Cà phê sữa", 25000)

	cmd := sales.AddDraftItemCommand{
		RequestID:        uuid.New(),
		ServiceSessionID: session.ID,
		MenuItemID:       menuItemID,
	}
	first, err := addItem(t, runner, actor, cmd)
	require.NoError(t, err)
	require.True(t, first.Draft.Items[0].Available)

	_, err = db.Exec(`UPDATE menu_items SET available = false WHERE id = $1`, menuItemID)
	require.NoError(t, err)

	replay, err := addItem(t, runner, actor, cmd)
	require.NoError(t, err)
	assert.True(t, replay.Draft.Items[0].Available,
		"a replay reports the availability captured at commit time")

	fresh, err := sales.NewGetServiceSessionHandler(runner).
		Handle(context.Background(), actor, session.ID)
	require.NoError(t, err)
	assert.False(t, fresh.Draft.Items[0].Available,
		"a fresh read reports current availability")
}

func TestAddDraftItemModifierGroupOrderability(t *testing.T) {
	env := newSalesEnv(t)
	ctx := context.Background()

	t.Run("retired required group refuses nil empty and selected option and does not increment existing line", func(t *testing.T) {
		session := env.StartTakeaway(t)
		itemID := seedMenuItem(t, env.DB, "AddReqRet "+uuid.NewString()[:8], 25_000)
		groupID := seedRequiredModifierGroup(t, env.DB, "AddReqRetG "+uuid.NewString()[:8], 1, 1)
		optID := seedModifierOption(t, env.DB, groupID, "Opt "+uuid.NewString()[:8])
		attachGroupToItem(t, env.DB, itemID, groupID)

		// Add once while active so we can prove a stale terminal cannot increment it after retirement.
		_, _, err := sales.NewAddDraftItemHandler(env.Runner).Handle(ctx, env.Actor,
			sales.AddDraftItemCommand{
				RequestID:         uuid.New(),
				ServiceSessionID:  session.ID,
				MenuItemID:        itemID,
				ModifierOptionIDs: &[]uuid.UUID{optID},
			})
		require.NoError(t, err)

		_, err = env.DB.Exec(`UPDATE modifier_groups SET retired_at = now(), retirement_reason = 'test' WHERE id = $1`, groupID)
		require.NoError(t, err)

		empty := []uuid.UUID{}
		for name, opts := range map[string]*[]uuid.UUID{
			"nil defaults":    nil,
			"empty selection": &empty,
			"selected option": {optID},
		} {
			t.Run(name, func(t *testing.T) {
				_, _, err := sales.NewAddDraftItemHandler(env.Runner).Handle(ctx, env.Actor,
					sales.AddDraftItemCommand{
						RequestID:         uuid.New(),
						ServiceSessionID:  session.ID,
						MenuItemID:        itemID,
						ModifierOptionIDs: opts,
					})
				require.ErrorIs(t, err, sales.ErrModifierGroupRetired)
			})
		}

		after := env.GetSessionOK(t, session.ID)
		require.Len(t, after.Draft.Items, 1)
		assert.Equal(t, int32(1), after.Draft.Items[0].Quantity)

		// Shallow edits and removals stay unblocked so staff can inspect or clean up the broken line.
		draftItemID := after.Draft.Items[0].ID
		qty := int32(2)
		_, _, err = sales.NewSetDraftItemQuantityHandler(env.Runner).Handle(ctx, env.Actor,
			sales.SetDraftItemQuantityCommand{
				RequestID:        uuid.New(),
				ServiceSessionID: session.ID,
				DraftItemID:      draftItemID,
				Quantity:         &qty,
			})
		require.NoError(t, err)

		note := "ghi chú"
		_, _, err = sales.NewSetDraftItemNoteHandler(env.Runner).Handle(ctx, env.Actor,
			sales.SetDraftItemNoteCommand{
				RequestID:        uuid.New(),
				ServiceSessionID: session.ID,
				DraftItemID:      draftItemID,
				PreparationNote:  &note,
			})
		require.NoError(t, err)

		_, _, err = sales.NewSetDraftItemModifiersHandler(env.Runner).Handle(ctx, env.Actor,
			sales.SetDraftItemModifiersCommand{
				RequestID:         uuid.New(),
				ServiceSessionID:  session.ID,
				DraftItemID:       draftItemID,
				ModifierOptionIDs: []uuid.UUID{},
			})
		require.NoError(t, err)

		_, _, err = sales.NewRemoveDraftItemHandler(env.Runner).Handle(ctx, env.Actor,
			sales.RemoveDraftItemCommand{
				RequestID:        uuid.New(),
				ServiceSessionID: session.ID,
				DraftItemID:      draftItemID,
			})
		require.NoError(t, err)

		// ClearOrderDraft also always succeeds on a broken line.
		_, err = env.DB.Exec(`
			INSERT INTO order_draft_items (order_draft_id, menu_item_id, modifier_key)
			VALUES ($1, $2, '')`, after.Draft.ID, itemID)
		require.NoError(t, err)
		_, _, err = sales.NewClearOrderDraftHandler(env.Runner).Handle(ctx, env.Actor,
			sales.ClearOrderDraftCommand{
				RequestID:        uuid.New(),
				ServiceSessionID: session.ID,
			})
		require.NoError(t, err)
	})

	t.Run("unsatisfiable active required group returns ErrModifierGroupUnavailable", func(t *testing.T) {
		session := env.StartTakeaway(t)
		itemID := seedMenuItem(t, env.DB, "AddReqShort "+uuid.NewString()[:8], 25_000)
		groupID := seedRequiredModifierGroup(t, env.DB, "AddReqShortG "+uuid.NewString()[:8], 2, 2)
		opt1 := seedModifierOption(t, env.DB, groupID, "Opt1 "+uuid.NewString()[:8])
		opt2 := seedModifierOption(t, env.DB, groupID, "Opt2 "+uuid.NewString()[:8])
		attachGroupToItem(t, env.DB, itemID, groupID)

		_, err := env.DB.Exec(`UPDATE modifier_options SET available = false WHERE id = $1`, opt2)
		require.NoError(t, err)

		_, _, err = sales.NewAddDraftItemHandler(env.Runner).Handle(ctx, env.Actor,
			sales.AddDraftItemCommand{
				RequestID:         uuid.New(),
				ServiceSessionID:  session.ID,
				MenuItemID:        itemID,
				ModifierOptionIDs: &[]uuid.UUID{opt1},
			})
		require.ErrorIs(t, err, sales.ErrModifierGroupUnavailable)

		// All options unavailable as well.
		_, err = env.DB.Exec(`UPDATE modifier_options SET available = false WHERE id = $1`, opt1)
		require.NoError(t, err)
		_, _, err = sales.NewAddDraftItemHandler(env.Runner).Handle(ctx, env.Actor,
			sales.AddDraftItemCommand{
				RequestID:        uuid.New(),
				ServiceSessionID: session.ID,
				MenuItemID:       itemID,
			})
		require.ErrorIs(t, err, sales.ErrModifierGroupUnavailable)
	})

	t.Run("retired required group outranks one short of options", func(t *testing.T) {
		session := env.StartTakeaway(t)
		itemID := seedMenuItem(t, env.DB, "AddReqBoth "+uuid.NewString()[:8], 25_000)
		short := seedRequiredModifierGroup(t, env.DB, "AddReqBothA "+uuid.NewString()[:8], 1, 1)
		retired := seedRequiredModifierGroup(t, env.DB, "AddReqBothB "+uuid.NewString()[:8], 1, 1)
		// Groups are read in ID order, so give the short one the earlier ID.
		if bytes.Compare(short[:], retired[:]) > 0 {
			short, retired = retired, short
		}
		attachGroupToItem(t, env.DB, itemID, short)
		attachGroupToItem(t, env.DB, itemID, retired)
		_, err := env.DB.Exec(`UPDATE modifier_groups SET retired_at = now(), retirement_reason = 'test' WHERE id = $1`, retired)
		require.NoError(t, err)

		_, _, err = sales.NewAddDraftItemHandler(env.Runner).Handle(ctx, env.Actor,
			sales.AddDraftItemCommand{
				RequestID:        uuid.New(),
				ServiceSessionID: session.ID,
				MenuItemID:       itemID,
			})
		require.ErrorIs(t, err, sales.ErrModifierGroupRetired)
	})

	t.Run("unfinished selection on active satisfiable required group still succeeds", func(t *testing.T) {
		session := env.StartTakeaway(t)
		itemID := seedMenuItem(t, env.DB, "AddReqIncomplete "+uuid.NewString()[:8], 25_000)
		groupID := seedRequiredModifierGroup(t, env.DB, "AddReqIncG "+uuid.NewString()[:8], 1, 1)
		seedModifierOption(t, env.DB, groupID, "Opt "+uuid.NewString()[:8])
		attachGroupToItem(t, env.DB, itemID, groupID)

		empty := []uuid.UUID{}
		_, got, err := sales.NewAddDraftItemHandler(env.Runner).Handle(ctx, env.Actor,
			sales.AddDraftItemCommand{
				RequestID:         uuid.New(),
				ServiceSessionID:  session.ID,
				MenuItemID:        itemID,
				ModifierOptionIDs: &empty,
			})
		require.NoError(t, err)
		require.Len(t, got.Draft.Items, 1)
		assert.True(t, got.Draft.Items[0].Available)
		assert.Nil(t, got.Draft.Items[0].UnavailableReason)

		// Nil with no defaults also succeeds.
		_, _, err = sales.NewAddDraftItemHandler(env.Runner).Handle(ctx, env.Actor,
			sales.AddDraftItemCommand{
				RequestID:        uuid.New(),
				ServiceSessionID: session.ID,
				MenuItemID:       itemID,
			})
		require.NoError(t, err)
	})

	t.Run("retired optional group with empty selection succeeds", func(t *testing.T) {
		session := env.StartTakeaway(t)
		itemID := seedMenuItem(t, env.DB, "AddOptRet "+uuid.NewString()[:8], 25_000)
		groupID := seedModifierGroup(t, env.DB, "AddOptRetG "+uuid.NewString()[:8])
		seedModifierOption(t, env.DB, groupID, "Opt "+uuid.NewString()[:8])
		attachGroupToItem(t, env.DB, itemID, groupID)

		_, err := env.DB.Exec(`UPDATE modifier_groups SET retired_at = now(), retirement_reason = 'test' WHERE id = $1`, groupID)
		require.NoError(t, err)

		empty := []uuid.UUID{}
		_, got, err := sales.NewAddDraftItemHandler(env.Runner).Handle(ctx, env.Actor,
			sales.AddDraftItemCommand{
				RequestID:         uuid.New(),
				ServiceSessionID:  session.ID,
				MenuItemID:        itemID,
				ModifierOptionIDs: &empty,
			})
		require.NoError(t, err)
		require.Len(t, got.Draft.Items, 1)
		assert.True(t, got.Draft.Items[0].Available)
	})

	t.Run("item in retired category still succeeds (ADR-096)", func(t *testing.T) {
		session := env.StartTakeaway(t)
		catID := seedMenuCategory(t, env.DB, "AddRetCat "+uuid.NewString()[:8])
		itemID := seedMenuItemInCategory(t, env.DB, catID, "AddRetCatItem "+uuid.NewString()[:8], 25_000)

		_, err := env.DB.Exec(`UPDATE menu_categories SET retired_at = now(), retirement_reason = 'test' WHERE id = $1`, catID)
		require.NoError(t, err)

		_, got, err := sales.NewAddDraftItemHandler(env.Runner).Handle(ctx, env.Actor,
			sales.AddDraftItemCommand{
				RequestID:        uuid.New(),
				ServiceSessionID: session.ID,
				MenuItemID:       itemID,
			})
		require.NoError(t, err)
		require.Len(t, got.Draft.Items, 1)
		assert.True(t, got.Draft.Items[0].Available)
		assert.Nil(t, got.Draft.Items[0].UnavailableReason)
	})
}
