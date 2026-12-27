//go:build integration

package sales_test

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/checkledger"
	"github.com/Mirai3103/open-pos/apps/server/internal/discount"
	"github.com/Mirai3103/open-pos/apps/server/internal/sales"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// promoSeed is one Promotion of its own always-running Campaign.
type promoSeed struct {
	Scope, Kind           string
	Value                 int64
	WholeMenu             bool
	ItemIDs, CategoryIDs  []uuid.UUID
	MinBill, MaxBill, Cap *int64
	Windows               []discount.Window
}

func (e *salesEnv) seedPromotion(t *testing.T, p promoSeed) uuid.UUID {
	t.Helper()
	var campaignID, id uuid.UUID
	require.NoError(t, e.DB.QueryRow(`INSERT INTO promotion_campaigns (name, starts_on)
		VALUES ('Khai trương', '2020-01-01') RETURNING id`).Scan(&campaignID))
	require.NoError(t, e.DB.QueryRow(`
		INSERT INTO promotions (campaign_id, name, scope, kind, value, whole_menu,
		                        min_bill_vnd, max_bill_vnd, max_discount_vnd)
		VALUES ($1, $2 || ' ' || $3, $2, $3, $4, $5, $6, $7, $8) RETURNING id`,
		campaignID, p.Scope, p.Kind, p.Value, p.WholeMenu, p.MinBill, p.MaxBill, p.Cap).Scan(&id))
	for _, itemID := range p.ItemIDs {
		e.exec(t, `INSERT INTO promotion_target_items (promotion_id, item_id) VALUES ($1, $2)`, id, itemID)
	}
	for _, categoryID := range p.CategoryIDs {
		e.exec(t, `INSERT INTO promotion_target_categories (promotion_id, category_id)
			VALUES ($1, $2)`, id, categoryID)
	}
	for _, w := range p.Windows {
		e.exec(t, `INSERT INTO promotion_windows (promotion_id, weekday, start_minute, end_minute)
			VALUES ($1, $2, $3, $4)`, id, w.Weekday, w.StartMinute, w.EndMinute)
	}
	return id
}

func (e *salesEnv) exec(t *testing.T, query string, args ...any) {
	t.Helper()
	_, err := e.DB.Exec(query, args...)
	require.NoError(t, err)
}

// discountMenu is the spec's example menu: a 50,000 coffee and a 100,000 cake,
// each in its own Category.
type discountMenu struct {
	coffeeCategory, coffee, cake uuid.UUID
}

func seedDiscountMenu(t *testing.T, env *salesEnv) discountMenu {
	t.Helper()
	m := discountMenu{coffeeCategory: seedMenuCategory(t, env.DB, "Cà phê khuyến mãi")}
	m.coffee = seedMenuItemInCategory(t, env.DB, m.coffeeCategory, "Latte", 50_000)
	m.cake = seedMenuItem(t, env.DB, "Bánh kem", 100_000)
	return m
}

// commitRound adds the items to the Session's draft, opening one when needed,
// and commits it.
func (e *salesEnv) commitRound(t *testing.T, sessionID uuid.UUID, items ...uuid.UUID) sales.ServiceSessionResponse {
	t.Helper()
	if e.GetSessionOK(t, sessionID).Draft == nil {
		e.SeedEditableDraftWithDefaultTarget(t, sessionID)
	}
	for _, item := range items {
		e.AddDraftItem(t, sessionID, item, nil)
	}
	return e.Commit(t, sessionID)
}

func discountOf(t *testing.T, check sales.CheckResponse, scope string) sales.CheckDiscountResponse {
	t.Helper()
	for _, d := range check.Discounts {
		if d.Scope == scope {
			return d
		}
	}
	require.FailNow(t, "no discount of scope "+scope)
	return sales.CheckDiscountResponse{}
}

func shareOf(d sales.CheckDiscountResponse, allocationID uuid.UUID) int64 {
	var total int64
	for _, share := range d.Allocations {
		if share.ChargeAllocationID == allocationID {
			total += share.AmountVND
		}
	}
	return total
}

func allocationOf(t *testing.T, check sales.CheckResponse, menuItemID uuid.UUID) uuid.UUID {
	t.Helper()
	for _, a := range check.Allocations {
		if a.MenuItemID == menuItemID {
			return a.ID
		}
	}
	require.FailNow(t, "no allocation of the item")
	return uuid.Nil
}

func isLocked(t *testing.T, env *salesEnv, checkID uuid.UUID) bool {
	t.Helper()
	check, err := checkledger.Open(context.Background(), env.Queries, checkID)
	require.NoError(t, err)
	return check.DiscountsLocked()
}

// cafeDay is an all-day window on the cafe weekday of at.
func cafeDay(at time.Time) []discount.Window {
	weekday := int(at.In(time.FixedZone("UTC+7", 7*3600)).Weekday())
	if weekday == 0 {
		weekday = 7
	}
	return []discount.Window{{Weekday: weekday, StartMinute: 0, EndMinute: 1440}}
}

func ptr(v int64) *int64 { return &v }

func TestCommit_AppliesItemAndBillDiscounts(t *testing.T) {
	env := newSalesEnv(t)
	menu := seedDiscountMenu(t, env)
	env.seedPromotion(t, promoSeed{Scope: "ITEM", Kind: "PERCENT", Value: 20,
		CategoryIDs: []uuid.UUID{menu.coffeeCategory}})
	env.seedPromotion(t, promoSeed{Scope: "BILL", Kind: "PERCENT", Value: 10})
	session := env.StartTakeaway(t)
	env.AddDraftItem(t, session.ID, menu.coffee, nil)
	env.AddDraftItem(t, session.ID, menu.coffee, nil)
	env.AddDraftItem(t, session.ID, menu.cake, nil)

	check := env.Commit(t, session.ID).Checks[0]

	assert.Equal(t, int64(200_000), check.BaseChargeVND)
	assert.Equal(t, int64(38_000), check.DiscountVND)
	assert.Equal(t, int64(162_000), check.ChargeVND)
	assert.Equal(t, int64(162_000), check.BalanceVND)
	require.Len(t, check.Discounts, 2)
	item, bill := check.Discounts[0], check.Discounts[1]
	assert.Equal(t, "ITEM", item.Scope)
	assert.Equal(t, "Khai trương", item.CampaignName)
	assert.Equal(t, "ITEM PERCENT", item.PromotionName)
	assert.Equal(t, int64(20_000), item.AmountVND)
	assert.Equal(t, int64(18_000), bill.AmountVND)
	assert.Equal(t, int64(8_000), shareOf(bill, allocationOf(t, check, menu.coffee)))
	assert.Equal(t, int64(10_000), shareOf(bill, allocationOf(t, check, menu.cake)))
	assert.False(t, isLocked(t, env, check.ID))

	var details []byte
	require.NoError(t, env.DB.QueryRow(`SELECT details FROM audit_events
		WHERE event_type = $1`, sales.EventOrderDraftCommitted).Scan(&details))
	var audit struct {
		DiscountVND    int64 `json:"discount_vnd"`
		CheckChargeVND int64 `json:"check_charge_vnd"`
	}
	require.NoError(t, json.Unmarshal(details, &audit))
	assert.Equal(t, int64(38_000), audit.DiscountVND)
	assert.Equal(t, int64(162_000), audit.CheckChargeVND)
}

func TestCommit_NoPromotionLeavesAnEmptyList(t *testing.T) {
	env := newSalesEnv(t)
	check := env.commitOneItemSession(t).Checks[0]
	assert.NotNil(t, check.Discounts)
	assert.Empty(t, check.Discounts)
	assert.Zero(t, check.DiscountVND)
}

func TestCommit_SecondRoundRecalculatesAndReachesThreshold(t *testing.T) {
	env := newSalesEnv(t)
	menu := seedDiscountMenu(t, env)
	env.seedPromotion(t, promoSeed{Scope: "BILL", Kind: "FIXED", Value: 50_000, MinBill: ptr(150_000)})
	session := env.StartTakeaway(t)

	first := env.commitRound(t, session.ID, menu.cake).Checks[0]
	assert.Empty(t, first.Discounts)

	second := env.commitRound(t, session.ID, menu.coffee).Checks[0]
	assert.Equal(t, first.ID, second.ID)
	assert.Equal(t, int64(50_000), second.DiscountVND)
	assert.Equal(t, int64(100_000), second.ChargeVND)
}

func TestCommit_ItemUsesOwnTimeBillUsesOpeningTime(t *testing.T) {
	env := newSalesEnv(t)
	menu := seedDiscountMenu(t, env)
	yesterday := time.Now().Add(-24 * time.Hour)
	env.seedPromotion(t, promoSeed{Scope: "ITEM", Kind: "FIXED", Value: 1_000, WholeMenu: true,
		Windows: cafeDay(time.Now())})
	env.seedPromotion(t, promoSeed{Scope: "BILL", Kind: "FIXED", Value: 5_000,
		Windows: cafeDay(yesterday)})
	session := env.StartTakeaway(t)
	first := env.commitRound(t, session.ID, menu.coffee).Checks[0]
	require.Equal(t, int64(1_000), first.DiscountVND, "the Check opened today: no bill discount")

	// The Check opened yesterday, and its first item was committed then too.
	env.exec(t, `UPDATE checks SET discount_evaluated_at = $2 WHERE id = $1`, first.ID, yesterday)
	env.exec(t, `UPDATE committed_items SET promotion_eligible_at = $1`, yesterday)

	check := env.commitRound(t, session.ID, menu.cake).Checks[0]

	item := discountOf(t, check, "ITEM")
	assert.Zero(t, shareOf(item, allocationOf(t, check, menu.coffee)), "judged at its own time")
	assert.Equal(t, int64(1_000), shareOf(item, allocationOf(t, check, menu.cake)))
	assert.Equal(t, int64(5_000), discountOf(t, check, "BILL").AmountVND, "judged at opening time")
}

func TestPayment_LocksDiscounts(t *testing.T) {
	env := newSalesEnv(t)
	menu := seedDiscountMenu(t, env)
	env.seedPromotion(t, promoSeed{Scope: "BILL", Kind: "PERCENT", Value: 10})
	session := env.StartTakeaway(t)
	check := env.commitRound(t, session.ID, menu.cake).Checks[0]

	paid, _, err := env.payCash(t, check.ID, 30_000, 30_000)
	require.NoError(t, err)

	assert.True(t, isLocked(t, env, check.ID))
	got := env.findCheck(t, paid, check.ID)
	assert.Equal(t, int64(90_000), got.ChargeVND)
	assert.Equal(t, int64(60_000), got.BalanceVND)
}

func TestCommit_AfterPartialPaymentKeepsBillDiscount(t *testing.T) {
	env := newSalesEnv(t)
	menu := seedDiscountMenu(t, env)
	env.seedPromotion(t, promoSeed{Scope: "BILL", Kind: "PERCENT", Value: 10})
	env.seedPromotion(t, promoSeed{Scope: "ITEM", Kind: "PERCENT", Value: 20,
		ItemIDs: []uuid.UUID{menu.coffee}, MinBill: ptr(150_000)})
	session := env.StartTakeaway(t)
	check := env.commitRound(t, session.ID, menu.cake).Checks[0]
	_, _, err := env.payCash(t, check.ID, 30_000, 30_000)
	require.NoError(t, err)

	got := env.commitRound(t, session.ID, menu.coffee).Checks[0]

	// The new line gets the item Promotion, whose minimum counts it; the bill
	// discount stays what it was.
	assert.Equal(t, int64(10_000), discountOf(t, got, "BILL").AmountVND)
	assert.Equal(t, int64(10_000), discountOf(t, got, "ITEM").AmountVND)
	assert.Equal(t, int64(130_000), got.ChargeVND)
	assert.Equal(t, int64(100_000), got.BalanceVND)
}

func TestPayment_IgnoresPromotionEditedAfterCommit(t *testing.T) {
	env := newSalesEnv(t)
	menu := seedDiscountMenu(t, env)
	promo := env.seedPromotion(t, promoSeed{Scope: "BILL", Kind: "FIXED", Value: 20_000})
	session := env.StartTakeaway(t)
	check := env.commitRound(t, session.ID, menu.cake).Checks[0]
	env.exec(t, `UPDATE promotions SET enabled = false WHERE id = $1`, promo)

	paid, _, err := env.payCash(t, check.ID, 80_000, 80_000)
	require.NoError(t, err)

	got := env.findCheck(t, paid, check.ID)
	assert.Equal(t, sales.CheckStateSettled, got.State)
	assert.Equal(t, int64(80_000), got.ChargeVND)
	assert.Equal(t, int64(20_000), got.DiscountVND)
}

func TestCommit_EditedPromotionTakesEffectNextRound(t *testing.T) {
	env := newSalesEnv(t)
	menu := seedDiscountMenu(t, env)
	promo := env.seedPromotion(t, promoSeed{Scope: "BILL", Kind: "PERCENT", Value: 10})
	session := env.StartTakeaway(t)
	env.commitRound(t, session.ID, menu.cake)
	env.exec(t, `UPDATE promotions SET value = 50 WHERE id = $1`, promo)
	require.Equal(t, int64(90_000), env.GetSessionOK(t, session.ID).Checks[0].ChargeVND)

	got := env.commitRound(t, session.ID, menu.cake).Checks[0]

	assert.Equal(t, int64(100_000), got.ChargeVND)
}

func TestVoidedFirstPaymentStaysLocked(t *testing.T) {
	env := newVoidEnv(t)
	menu := seedDiscountMenu(t, env.salesEnv)
	promo := env.seedPromotion(t, promoSeed{Scope: "BILL", Kind: "PERCENT", Value: 10})
	session := env.StartTakeaway(t)
	check := env.commitRound(t, session.ID, menu.cake).Checks[0]
	_, _, err := env.payCash(t, check.ID, 30_000, 30_000)
	require.NoError(t, err)
	var paymentID uuid.UUID
	require.NoError(t, env.DB.QueryRow(`SELECT id FROM payments WHERE check_id = $1`,
		check.ID).Scan(&paymentID))
	env.voidOK(t, env.voidCommand(paymentID, sales.VoidReasonWrongAmount, nil))
	env.exec(t, `UPDATE promotions SET value = 50 WHERE id = $1`, promo)

	got := env.commitRound(t, session.ID, menu.cake).Checks[0]

	assert.True(t, isLocked(t, env.salesEnv, check.ID))
	assert.Equal(t, int64(10_000), got.DiscountVND)
	assert.Equal(t, int64(190_000), got.ChargeVND)
}

func TestCommit_FreeBillSettlesAndCanBeSubmitted(t *testing.T) {
	env := newSalesEnv(t)
	env.seedPromotion(t, promoSeed{Scope: "ITEM", Kind: "PERCENT", Value: 100, WholeMenu: true})
	session := env.StartTakeaway(t)
	env.AddDraftItem(t, session.ID, env.CoffeeID, nil)

	got := env.Commit(t, session.ID)

	check := got.Checks[0]
	assert.Equal(t, sales.CheckStateSettled, check.State)
	assert.Zero(t, check.ChargeVND)
	assert.Equal(t, int64(25_000), check.DiscountVND)
	assert.True(t, isLocked(t, env, check.ID))
	assert.Equal(t, 1, env.countAuditEventsForCheck(t, sales.EventCheckSettled, check.ID))
	var shiftID, staffID uuid.UUID
	require.NoError(t, env.DB.QueryRow(`SELECT settled_during_sales_shift_id,
		settled_by_staff_identity_id FROM checks WHERE id = $1`, check.ID).Scan(&shiftID, &staffID))
	assert.Equal(t, env.ShiftID, shiftID)
	assert.Equal(t, env.Actor.StaffID, staffID)
	env.Submit(t, session.ID)

	// A later round has nowhere to join the settled Check, so it opens another.
	again := env.commitRound(t, session.ID, env.TeaID)
	assert.Len(t, again.Checks, 2)
}

func TestCommit_CategoryChangeAfterCommitKeepsDiscount(t *testing.T) {
	env := newSalesEnv(t)
	menu := seedDiscountMenu(t, env)
	env.seedPromotion(t, promoSeed{Scope: "ITEM", Kind: "PERCENT", Value: 20,
		CategoryIDs: []uuid.UUID{menu.coffeeCategory}})
	session := env.StartTakeaway(t)
	first := env.commitRound(t, session.ID, menu.coffee).Checks[0]
	require.Equal(t, int64(10_000), first.DiscountVND)
	other := seedMenuCategory(t, env.DB, "Khác")
	env.exec(t, `UPDATE menu_items SET category_id = $2 WHERE id = $1`, menu.coffee, other)

	got := env.commitRound(t, session.ID, menu.cake).Checks[0]

	assert.Equal(t, int64(10_000), got.DiscountVND)
	assert.Equal(t, int64(10_000),
		shareOf(discountOf(t, got, "ITEM"), allocationOf(t, got, menu.coffee)))
}

// deadlocked reports a transaction PostgreSQL aborted to break a deadlock.
func deadlocked(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "40P01"
}

// Commit locks the Session before the Check and a Payment locks them the other
// way round, so PostgreSQL may abort either one. Whatever it keeps must leave
// every Check's equation and state right.
func TestConcurrentCommitAndPaymentKeepEquation(t *testing.T) {
	env := newSalesEnv(t)
	menu := seedDiscountMenu(t, env)
	env.seedPromotion(t, promoSeed{Scope: "BILL", Kind: "PERCENT", Value: 10})

	for range 10 {
		session := env.StartTakeaway(t)
		check := env.commitRound(t, session.ID, menu.cake).Checks[0]
		env.SeedEditableDraftWithDefaultTarget(t, session.ID)
		env.AddDraftItem(t, session.ID, menu.cake, nil)

		var wg sync.WaitGroup
		var commitErr, payErr error
		wg.Add(2)
		go func() {
			defer wg.Done()
			_, commitErr = env.TryCommit(t, session.ID)
		}()
		go func() {
			defer wg.Done()
			_, _, payErr = env.payCash(t, check.ID, 30_000, 30_000)
		}()
		wg.Wait()

		// Commit first recalculates both cakes; Payment first locks the 10,000
		// already granted, so the second cake is added at menu price.
		allowed := []int64{180_000, 190_000}
		switch {
		case commitErr != nil:
			require.True(t, deadlocked(commitErr), "commit: %v", commitErr)
			require.NoError(t, payErr)
			allowed = []int64{90_000}
		case payErr != nil:
			require.True(t, deadlocked(payErr), "payment: %v", payErr)
			allowed = []int64{180_000}
		}

		// The projection itself refuses a wrong equation or state.
		checks := env.GetSessionOK(t, session.ID).Checks
		require.Len(t, checks, 1)
		require.Equal(t, checks[0].BaseChargeVND-checks[0].DiscountVND, checks[0].ChargeVND)
		require.Contains(t, allowed, checks[0].ChargeVND)
		require.Equal(t, payErr == nil, len(checks[0].Payments) == 1)
	}
}

// completedDiscountedSale closes a Takeaway of 100,000 sold at 90,000.
func completedDiscountedSale(t *testing.T, env *salesEnv) sales.CompletedSaleResponse {
	t.Helper()
	menu := seedDiscountMenu(t, env)
	env.seedPromotion(t, promoSeed{Scope: "BILL", Kind: "PERCENT", Value: 10})
	session := env.StartTakeaway(t)
	check := env.commitRound(t, session.ID, menu.cake).Checks[0]
	_, _, err := env.payCash(t, check.ID, 90_000, 90_000)
	require.NoError(t, err)
	env.Submit(t, session.ID)
	env.FulfillAll(t, session.ID)
	return env.Close(t, session.ID)
}

func TestCompletedSaleCarriesDiscounts(t *testing.T) {
	env := newSalesEnv(t)

	sale := completedDiscountedSale(t, env)

	require.Len(t, sale.Checks, 1)
	check := sale.Checks[0]
	assert.Equal(t, int64(100_000), check.BaseChargeVND)
	assert.Equal(t, int64(10_000), check.DiscountVND)
	assert.Equal(t, int64(90_000), check.ChargeVND)
	require.Len(t, check.Discounts, 1)
	assert.Equal(t, "BILL PERCENT", check.Discounts[0].PromotionName)
}

func TestCompletedSaleListShowsDiscountedCharge(t *testing.T) {
	env := newSalesEnv(t)
	sale := completedDiscountedSale(t, env)
	from, to := sale.CompletedAt.Add(-time.Hour), sale.CompletedAt.Add(time.Hour)

	page, err := sales.NewListCompletedSalesHandler(env.Runner).
		Handle(context.Background(), env.Actor, sales.ListCompletedSalesQuery{
			CompletedFrom: &from, CompletedTo: &to,
		})
	require.NoError(t, err)

	require.Len(t, page.Items, 1)
	assert.Equal(t, sale.ID, page.Items[0].ID)
	assert.Equal(t, int64(90_000), page.Items[0].ChargeVND)
}
