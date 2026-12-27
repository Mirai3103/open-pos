package guestorder

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/orderability"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/changes"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/features"
	"github.com/google/uuid"
)

// BankShortNameLookup resolves a 6-digit NAPAS BIN to its bank short name
// (e.g. "970416" -> "ACB"). Wiring injects store.BankList.Lookup so
// internal/guestorder stays isolated from internal/store.
type BankShortNameLookup func(bin string) string

// GuestService implements the unauthenticated public guest read and write
// operations scoped strictly to a table's opaque QR token.
type GuestService struct {
	db            *sql.DB
	queries       *sqlc.Queries
	bankShortName BankShortNameLookup
	changes       *changes.Hub
}

// NewGuestService creates a GuestService backed by db and queries.
// bankShortName may be nil, in which case VietQR bank_short_name is left empty.
func NewGuestService(db *sql.DB, queries *sqlc.Queries, bankShortName BankShortNameLookup) *GuestService {
	return &GuestService{
		db:            db,
		queries:       queries,
		bankShortName: bankShortName,
	}
}

// GetGuestMenu loads the store name, table name, ordering availability flags,
// and live guest menu for the table identified by token.
func (s *GuestService) GetGuestMenu(ctx context.Context, token string) (GuestMenuResponse, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{
		Isolation: sql.LevelRepeatableRead,
		ReadOnly:  true,
	})
	if err != nil {
		return GuestMenuResponse{}, fmt.Errorf("begin guest menu tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	q := s.queries.WithTx(tx)

	tbl, err := q.GetTableByQRToken(ctx, token)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return GuestMenuResponse{}, ErrTableNotFound
		}
		return GuestMenuResponse{}, fmt.Errorf("resolve table by qr token: %w", err)
	}

	featureOn, err := features.Enabled(ctx, q, FeatureKey)
	if err != nil {
		return GuestMenuResponse{}, fmt.Errorf("check guest feature flag: %w", err)
	}

	storeName, err := q.GetStoreName(ctx)
	if err != nil {
		return GuestMenuResponse{}, fmt.Errorf("load store name: %w", err)
	}

	if !featureOn {
		return GuestMenuResponse{
			StoreName:         storeName,
			TableName:         tbl.Name,
			FeatureEnabled:    false,
			AcceptingOrders:   false,
			UnavailableReason: strPtr(UnavailableReasonFeatureDisabled),
			Categories:        []GuestMenuCategoryResponse{},
		}, nil
	}

	shiftOpen, err := q.HasOpenSalesShift(ctx)
	if err != nil {
		return GuestMenuResponse{}, fmt.Errorf("check open sales shift: %w", err)
	}

	var unavailableReason *string
	if !shiftOpen {
		unavailableReason = strPtr(UnavailableReasonShiftClosed)
	} else if !tbl.Available {
		unavailableReason = strPtr(UnavailableReasonTableUnavailable)
	}

	categories, err := loadGuestMenuCategories(ctx, q)
	if err != nil {
		return GuestMenuResponse{}, err
	}

	return GuestMenuResponse{
		StoreName:         storeName,
		TableName:         tbl.Name,
		FeatureEnabled:    true,
		AcceptingOrders:   shiftOpen && tbl.Available,
		UnavailableReason: unavailableReason,
		Categories:        categories,
	}, nil
}

// GetGuestTableStatus loads the table's pending and recently rejected guest
// rounds, strictly ACTIVE service sessions (never CLOSED or ABANDONED),
// confirmed orders with per-unit preparation states, totals, bill request
// state, and optional VietQR beneficiary details.
func (s *GuestService) GetGuestTableStatus(ctx context.Context, token string) (GuestTableStatusResponse, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{
		Isolation: sql.LevelRepeatableRead,
		ReadOnly:  true,
	})
	if err != nil {
		return GuestTableStatusResponse{}, fmt.Errorf("begin guest status tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	q := s.queries.WithTx(tx)

	tbl, err := q.GetTableByQRToken(ctx, token)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return GuestTableStatusResponse{}, ErrTableNotFound
		}
		return GuestTableStatusResponse{}, fmt.Errorf("resolve table by qr token: %w", err)
	}

	featureOn, err := features.Enabled(ctx, q, FeatureKey)
	if err != nil {
		return GuestTableStatusResponse{}, fmt.Errorf("check guest feature flag: %w", err)
	}

	// Strictly ACTIVE sessions currently assigned to this table (released_at IS NULL).
	openSessions, err := q.ListOpenServiceSessionIDsForTable(ctx, tbl.ID)
	if err != nil {
		return GuestTableStatusResponse{}, fmt.Errorf("list open sessions for table: %w", err)
	}

	pendingRows, err := q.ListPendingGuestOrderRequestsForTable(ctx, tbl.ID)
	if err != nil {
		return GuestTableStatusResponse{}, fmt.Errorf("list pending guest requests: %w", err)
	}

	rejectedSince := time.Now().Add(-recentRejectedWindow)
	if len(openSessions) > 0 && openSessions[0].CreatedAt.After(rejectedSince) {
		rejectedSince = openSessions[0].CreatedAt
	}
	rejectedRows, err := q.ListRecentRejectedGuestOrderRequestsForTable(ctx,
		sqlc.ListRecentRejectedGuestOrderRequestsForTableParams{
			TableID:    tbl.ID,
			ResolvedAt: sql.NullTime{Time: rejectedSince, Valid: true},
		})
	if err != nil {
		return GuestTableStatusResponse{}, fmt.Errorf("list recent rejected guest requests: %w", err)
	}

	itemsByReqID, err := loadRequestItemsByRequestIDs(ctx, q, pendingRows, rejectedRows)
	if err != nil {
		return GuestTableStatusResponse{}, err
	}

	pendingRequests := make([]GuestOrderRequestResponse, 0, len(pendingRows))
	var pendingTotalVND int64
	for _, r := range pendingRows {
		pendingTotalVND += r.EstimatedTotalVnd
		pendingRequests = append(pendingRequests, toGuestOrderRequestResponse(r, itemsByReqID[r.ID]))
	}

	recentRejected := make([]GuestOrderRequestResponse, 0, len(rejectedRows))
	for _, r := range rejectedRows {
		recentRejected = append(recentRejected, toGuestOrderRequestResponse(r, itemsByReqID[r.ID]))
	}

	billStatus, err := loadGuestBillRequestStatus(ctx, q, tbl.ID)
	if err != nil {
		return GuestTableStatusResponse{}, err
	}

	activeSessions, totals, vietqr, err := s.loadActiveSessionsAndFinancials(ctx, q, openSessions)
	if err != nil {
		return GuestTableStatusResponse{}, err
	}
	totals.PendingTotalVND = pendingTotalVND

	return GuestTableStatusResponse{
		TableName:              tbl.Name,
		FeatureEnabled:         featureOn,
		PendingRequests:        pendingRequests,
		RecentRejectedRequests: recentRejected,
		ActiveSessions:         activeSessions,
		Totals:                 totals,
		BillRequest:            billStatus,
		VietQR:                 vietqr,
	}, nil
}

func (s *GuestService) loadActiveSessionsAndFinancials(
	ctx context.Context,
	q *sqlc.Queries,
	openSessions []sqlc.ListOpenServiceSessionIDsForTableRow,
) ([]GuestActiveSessionResponse, GuestTableTotalsResponse, *GuestVietQRResponse, error) {
	if len(openSessions) == 0 {
		return []GuestActiveSessionResponse{}, GuestTableTotalsResponse{}, nil, nil
	}

	sessionIDs := make([]uuid.UUID, len(openSessions))
	for i, sess := range openSessions {
		sessionIDs[i] = sess.ID
	}

	orderItemRows, err := q.ListGuestSessionOrderItems(ctx, sessionIDs)
	if err != nil {
		return nil, GuestTableTotalsResponse{}, nil, fmt.Errorf("list guest session order items: %w", err)
	}

	committedItemIDs := make([]uuid.UUID, 0, len(orderItemRows))
	seenCommitted := make(map[uuid.UUID]struct{}, len(orderItemRows))
	for _, row := range orderItemRows {
		if _, ok := seenCommitted[row.CommittedItemID]; !ok {
			seenCommitted[row.CommittedItemID] = struct{}{}
			committedItemIDs = append(committedItemIDs, row.CommittedItemID)
		}
	}

	modsByCommitted := make(map[uuid.UUID][]GuestModifierSnapshot, len(committedItemIDs))
	if len(committedItemIDs) > 0 {
		modRows, err := q.ListCommittedItemModifiers(ctx, committedItemIDs)
		if err != nil {
			return nil, GuestTableTotalsResponse{}, nil, fmt.Errorf("list committed item modifiers: %w", err)
		}
		for _, m := range modRows {
			modsByCommitted[m.CommittedItemID] = append(modsByCommitted[m.CommittedItemID], GuestModifierSnapshot{
				OptionID:     m.ModifierOptionID,
				Name:         m.ModifierOptionName,
				SurchargeVND: m.SurchargeVnd,
			})
		}
	}

	unitRows, err := q.ListGuestSessionPreparationUnits(ctx, sessionIDs)
	if err != nil {
		return nil, GuestTableTotalsResponse{}, nil, fmt.Errorf("list guest preparation units: %w", err)
	}
	unitsByOrderItem := make(map[uuid.UUID][]GuestPreparationUnitResponse, len(orderItemRows))
	for _, u := range unitRows {
		label, ok := MapUnitStateToGuestLabel(u.State)
		if !ok {
			continue
		}
		unitsByOrderItem[u.OrderItemID] = append(unitsByOrderItem[u.OrderItemID], GuestPreparationUnitResponse{
			ID:         u.ID,
			UnitNumber: u.UnitNumber,
			Status:     label,
		})
	}

	type orderAccum struct {
		resp GuestConfirmedOrderResponse
	}
	ordersBySession := make(map[uuid.UUID][]*orderAccum, len(openSessions))
	orderByID := make(map[uuid.UUID]*orderAccum)
	for _, row := range orderItemRows {
		ord, ok := orderByID[row.OrderID]
		if !ok {
			ord = &orderAccum{
				resp: GuestConfirmedOrderResponse{
					ID:          row.OrderID,
					SubmittedAt: row.SubmittedAt,
					Items:       []GuestConfirmedOrderItemResponse{},
				},
			}
			orderByID[row.OrderID] = ord
			ordersBySession[row.ServiceSessionID] = append(ordersBySession[row.ServiceSessionID], ord)
		}

		mods := modsByCommitted[row.CommittedItemID]
		if mods == nil {
			mods = []GuestModifierSnapshot{}
		}
		units := unitsByOrderItem[row.OrderItemID]
		if units == nil {
			units = []GuestPreparationUnitResponse{}
		}
		prepNote := ""
		if row.PreparationNote.Valid {
			prepNote = row.PreparationNote.String
		}

		ord.resp.Items = append(ord.resp.Items, GuestConfirmedOrderItemResponse{
			ID:              row.OrderItemID,
			ItemName:        row.ItemName,
			SizeName:        nullStringPtr(row.SizeName),
			Modifiers:       mods,
			Quantity:        row.Quantity,
			UnitPriceVND:    row.UnitPriceVnd,
			TotalVND:        row.TotalVnd,
			PreparationNote: prepNote,
			Units:           units,
		})
	}

	discountRows, err := q.ListGuestSessionDiscounts(ctx, sessionIDs)
	if err != nil {
		return nil, GuestTableTotalsResponse{}, nil, fmt.Errorf("list guest session discounts: %w", err)
	}
	var totals GuestTableTotalsResponse
	discountsBySession := make(map[uuid.UUID][]GuestDiscountResponse, len(openSessions))
	for _, row := range discountRows {
		totals.DiscountVND += row.AmountVnd
		discountsBySession[row.ServiceSessionID] = append(discountsBySession[row.ServiceSessionID],
			GuestDiscountResponse{PromotionName: row.PromotionName, AmountVND: row.AmountVnd})
	}

	activeSessions := make([]GuestActiveSessionResponse, 0, len(openSessions))
	for _, sess := range openSessions {
		accums := ordersBySession[sess.ID]
		orders := make([]GuestConfirmedOrderResponse, 0, len(accums))
		for _, a := range accums {
			orders = append(orders, a.resp)
		}
		discounts := discountsBySession[sess.ID]
		if discounts == nil {
			discounts = []GuestDiscountResponse{}
		}
		activeSessions = append(activeSessions, GuestActiveSessionResponse{
			ID:            sess.ID,
			ServiceNumber: sess.ServiceNumber,
			CreatedAt:     sess.CreatedAt,
			Orders:        orders,
			Discounts:     discounts,
		})
	}

	checkRows, err := q.ListGuestSessionChecksSummary(ctx, sessionIDs)
	if err != nil {
		return nil, GuestTableTotalsResponse{}, nil, fmt.Errorf("list guest session checks summary: %w", err)
	}

	type unsettledCheck struct {
		transferReference string
		unpaidBalanceVND  int64
	}
	var unsettled []unsettledCheck

	for _, c := range checkRows {
		totals.ConfirmedTotalVND += c.ChargeVnd
		totals.PaidVND += c.EffectiveReceivedVnd
		unpaid := c.ChargeVnd - c.EffectiveReceivedVnd
		if unpaid < 0 {
			unpaid = 0
		}
		totals.UnpaidBalanceVND += unpaid
		if c.State == "OPEN" && unpaid > 0 {
			unsettled = append(unsettled, unsettledCheck{
				transferReference: c.TransferReference,
				unpaidBalanceVND:  unpaid,
			})
		}
	}

	var vietqr *GuestVietQRResponse
	if len(unsettled) == 1 {
		profile, err := q.GetStoreProfile(ctx)
		if err != nil {
			return nil, GuestTableTotalsResponse{}, nil, fmt.Errorf("load store profile for vietqr: %w", err)
		}
		if profile.VietqrBankBin.Valid && profile.VietqrAccountNumber.Valid && profile.VietqrAccountName.Valid {
			bin := strings.TrimSpace(profile.VietqrBankBin.String)
			acctNum := strings.TrimSpace(profile.VietqrAccountNumber.String)
			acctName := strings.TrimSpace(profile.VietqrAccountName.String)
			shortName := ""
			if s.bankShortName != nil {
				shortName = strings.TrimSpace(s.bankShortName(bin))
			}
			if bin != "" && acctNum != "" && acctName != "" {
				vietqr = &GuestVietQRResponse{
					BankBIN:           bin,
					BankShortName:     shortName,
					AccountNumber:     acctNum,
					AccountName:       acctName,
					TransferReference: unsettled[0].transferReference,
					AmountVND:         unsettled[0].unpaidBalanceVND,
				}
			}
		}
	}

	return activeSessions, totals, vietqr, nil
}

func loadGuestBillRequestStatus(ctx context.Context, q *sqlc.Queries, tableID uuid.UUID) (GuestBillRequestStatus, error) {
	row, err := q.GetOpenGuestBillRequestForTable(ctx, tableID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return GuestBillRequestStatus{Open: false}, nil
		}
		return GuestBillRequestStatus{}, fmt.Errorf("load open guest bill request: %w", err)
	}
	createdAt := row.CreatedAt
	return GuestBillRequestStatus{
		Open:      true,
		CreatedAt: &createdAt,
	}, nil
}

func loadGuestMenuCategories(ctx context.Context, q *sqlc.Queries) ([]GuestMenuCategoryResponse, error) {
	categories, err := q.ListMenuCategories(ctx)
	if err != nil {
		return nil, fmt.Errorf("list menu categories: %w", err)
	}
	items, err := q.ListAllMenuItems(ctx)
	if err != nil {
		return nil, fmt.Errorf("list menu items: %w", err)
	}
	sizes, err := q.ListAllMenuItemSizes(ctx)
	if err != nil {
		return nil, fmt.Errorf("list menu item sizes: %w", err)
	}
	groups, err := q.ListModifierGroups(ctx)
	if err != nil {
		return nil, fmt.Errorf("list modifier groups: %w", err)
	}
	options, err := q.ListAllModifierOptions(ctx)
	if err != nil {
		return nil, fmt.Errorf("list modifier options: %w", err)
	}
	catGroups, err := q.ListAllCategoryModifierGroups(ctx)
	if err != nil {
		return nil, fmt.Errorf("list category modifier groups: %w", err)
	}
	itemGroups, err := q.ListAllItemModifierGroups(ctx)
	if err != nil {
		return nil, fmt.Errorf("list item modifier groups: %w", err)
	}
	exclusions, err := q.ListAllItemModifierGroupExclusions(ctx)
	if err != nil {
		return nil, fmt.Errorf("list item modifier group exclusions: %w", err)
	}
	defaults, err := q.ListAllModifierGroupDefaultOptions(ctx)
	if err != nil {
		return nil, fmt.Errorf("list modifier group default options: %w", err)
	}

	retiredCategories := make(map[uuid.UUID]bool, len(categories))
	for _, cat := range categories {
		if cat.RetiredAt.Valid {
			retiredCategories[cat.ID] = true
		}
	}

	sizesByItem := make(map[uuid.UUID][]sqlc.MenuItemSize)
	orderabilitySizesByItem := make(map[uuid.UUID][]orderability.Size)
	for _, sz := range sizes {
		orderabilitySizesByItem[sz.MenuItemID] = append(orderabilitySizesByItem[sz.MenuItemID], orderability.Size{
			ID:        sz.ID,
			ItemID:    sz.MenuItemID,
			PriceVND:  sz.PriceVnd,
			Available: sz.Available,
			Retired:   sz.RetiredAt.Valid,
		})
		if !sz.RetiredAt.Valid {
			sizesByItem[sz.MenuItemID] = append(sizesByItem[sz.MenuItemID], sz)
		}
	}

	groupByID := make(map[uuid.UUID]sqlc.ModifierGroup, len(groups))
	for _, g := range groups {
		groupByID[g.ID] = g
	}

	optionsByGroup := make(map[uuid.UUID][]sqlc.ModifierOption)
	orderabilityOptionsByGroup := make(map[uuid.UUID][]orderability.Option)
	for _, opt := range options {
		orderabilityOptionsByGroup[opt.ModifierGroupID] = append(orderabilityOptionsByGroup[opt.ModifierGroupID], orderability.Option{
			ID:           opt.ID,
			GroupID:      opt.ModifierGroupID,
			SurchargeVND: opt.SurchargeVnd,
			Available:    opt.Available,
			Retired:      opt.RetiredAt.Valid,
		})
		if !opt.RetiredAt.Valid {
			optionsByGroup[opt.ModifierGroupID] = append(optionsByGroup[opt.ModifierGroupID], opt)
		}
	}

	defaultsByGroup := make(map[uuid.UUID][]uuid.UUID)
	for _, d := range defaults {
		defaultsByGroup[d.ModifierGroupID] = append(defaultsByGroup[d.ModifierGroupID], d.ModifierOptionID)
	}

	catGroupsByCat := make(map[uuid.UUID][]uuid.UUID)
	for _, cg := range catGroups {
		catGroupsByCat[cg.MenuCategoryID] = append(catGroupsByCat[cg.MenuCategoryID], cg.ModifierGroupID)
	}

	itemGroupsByItem := make(map[uuid.UUID][]uuid.UUID)
	for _, ig := range itemGroups {
		itemGroupsByItem[ig.MenuItemID] = append(itemGroupsByItem[ig.MenuItemID], ig.ModifierGroupID)
	}

	exclusionsByItem := make(map[uuid.UUID][]uuid.UUID)
	for _, ex := range exclusions {
		exclusionsByItem[ex.MenuItemID] = append(exclusionsByItem[ex.MenuItemID], ex.ModifierGroupID)
	}

	itemsByCategory := make(map[uuid.UUID][]GuestMenuItemResponse)
	for _, item := range items {
		var directPrice *int64
		if item.PriceVnd.Valid && item.PriceVnd.Int64 > 0 {
			v := item.PriceVnd.Int64
			directPrice = &v
		}

		effGroupIDs := orderability.EffectiveGroupIDs(
			catGroupsByCat[item.CategoryID],
			exclusionsByItem[item.ID],
			itemGroupsByItem[item.ID],
		)

		effGroups := make([]orderability.Group, 0, len(effGroupIDs))
		for _, gID := range effGroupIDs {
			grp, ok := groupByID[gID]
			if !ok {
				continue
			}
			effGroups = append(effGroups, orderability.Group{
				ID:            grp.ID,
				MinSelections: grp.MinSelections,
				MaxSelections: grp.MaxSelections,
				Retired:       grp.RetiredAt.Valid,
			})
		}

		reason := orderability.Check(orderability.Menu{
			Item: orderability.Item{
				ID:              item.ID,
				CategoryRetired: retiredCategories[item.CategoryID],
				Retired:         item.RetiredAt.Valid,
				Available:       item.Available,
				PriceVND:        directPrice,
			},
			Sizes:   orderabilitySizesByItem[item.ID],
			Groups:  effGroups,
			Options: orderabilityOptionsByGroup,
		})
		switch reason {
		case orderability.ReasonCategoryRetired, orderability.ReasonItemRetired, orderability.ReasonPricingInvalid:
			continue
		}

		activeSizes := sizesByItem[item.ID]
		projSizes := make([]GuestMenuSizeResponse, 0, len(activeSizes))
		for _, sz := range activeSizes {
			projSizes = append(projSizes, GuestMenuSizeResponse{
				ID:        sz.ID,
				Name:      sz.Name,
				PriceVND:  sz.PriceVnd,
				Available: sz.Available,
			})
		}

		projGroups := make([]GuestMenuModifierGroupResponse, 0, len(effGroupIDs))
		for _, gID := range effGroupIDs {
			grp, ok := groupByID[gID]
			if !ok || grp.RetiredAt.Valid {
				continue
			}

			opts := optionsByGroup[grp.ID]
			projOpts := make([]GuestMenuModifierOptionResponse, 0, len(opts))
			for _, opt := range opts {
				projOpts = append(projOpts, GuestMenuModifierOptionResponse{
					ID:           opt.ID,
					Name:         opt.Name,
					SurchargeVND: opt.SurchargeVnd,
					Available:    opt.Available,
				})
			}

			projGroups = append(projGroups, GuestMenuModifierGroupResponse{
				ID:               grp.ID,
				Name:             grp.Name,
				MinSelections:    grp.MinSelections,
				MaxSelections:    grp.MaxSelections,
				DefaultOptionIDs: orderability.OrderableDefaults(defaultsByGroup[grp.ID], orderabilityOptionsByGroup[grp.ID]),
				Options:          projOpts,
			})
		}

		sort.Slice(projGroups, func(i, j int) bool {
			ni := strings.ToLower(strings.TrimSpace(projGroups[i].Name))
			nj := strings.ToLower(strings.TrimSpace(projGroups[j].Name))
			if ni != nj {
				return ni < nj
			}
			return projGroups[i].ID.String() < projGroups[j].ID.String()
		})

		itemsByCategory[item.CategoryID] = append(itemsByCategory[item.CategoryID], GuestMenuItemResponse{
			ID:             item.ID,
			Name:           item.Name,
			Description:    nullStringPtr(item.Description),
			Badge:          nullStringPtr(item.Badge),
			ImageURL:       imageURLPtr(item.ImageKey),
			Available:      reason == orderability.OK,
			DirectPriceVND: directPrice,
			Sizes:          projSizes,
			ModifierGroups: projGroups,
		})
	}

	out := make([]GuestMenuCategoryResponse, 0, len(categories))
	for _, cat := range categories {
		catItems := itemsByCategory[cat.ID]
		if len(catItems) == 0 {
			continue
		}
		out = append(out, GuestMenuCategoryResponse{
			ID:    cat.ID,
			Name:  cat.Name,
			Icon:  nullStringPtr(cat.Icon),
			Items: catItems,
		})
	}
	return out, nil
}

func loadRequestItemsByRequestIDs(
	ctx context.Context,
	q *sqlc.Queries,
	groups ...[]sqlc.GuestOrderRequest,
) (map[uuid.UUID][]sqlc.GuestOrderRequestItem, error) {
	total := 0
	for _, g := range groups {
		total += len(g)
	}
	out := make(map[uuid.UUID][]sqlc.GuestOrderRequestItem, total)
	if total == 0 {
		return out, nil
	}

	ids := make([]uuid.UUID, 0, total)
	for _, g := range groups {
		for _, r := range g {
			ids = append(ids, r.ID)
		}
	}

	rows, err := q.ListGuestOrderRequestItemsByRequestIDs(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("list guest order request items: %w", err)
	}
	for _, row := range rows {
		out[row.GuestOrderRequestID] = append(out[row.GuestOrderRequestID], row)
	}
	return out, nil
}

func toGuestOrderRequestResponse(r sqlc.GuestOrderRequest, items []sqlc.GuestOrderRequestItem) GuestOrderRequestResponse {
	projItems := make([]GuestOrderRequestItemResponse, 0, len(items))
	for _, it := range items {
		mods := decodeModifierSnapshots(it.ModifierSummarySnapshot)
		optIDs := it.ModifierOptionIds
		if optIDs == nil {
			optIDs = []uuid.UUID{}
		}
		projItems = append(projItems, GuestOrderRequestItemResponse{
			ID:                it.ID,
			MenuItemID:        it.MenuItemID,
			ItemName:          it.ItemNameSnapshot,
			SizeID:            nullUUIDPtr(it.SizeID),
			SizeName:          nullStringPtr(it.SizeNameSnapshot),
			ModifierOptionIDs: optIDs,
			Modifiers:         mods,
			Quantity:          it.Quantity,
			UnitPriceVND:      it.UnitPriceVnd,
			LineTotalVND:      it.LineTotalVnd,
			PreparationNote:   it.PreparationNote,
		})
	}
	return GuestOrderRequestResponse{
		ID:                  r.ID,
		TableID:             r.TableID,
		ClientRequestID:     r.ClientRequestID,
		State:               r.State,
		EstimatedTotalVND:   r.EstimatedTotalVnd,
		CreatedAt:           r.CreatedAt,
		ResolvedAt:          nullTimePtr(r.ResolvedAt),
		RejectionReasonCode: nullStringPtr(r.RejectionReasonCode),
		RejectionNote:       nullStringPtr(r.RejectionNote),
		ServiceSessionID:    nullUUIDPtr(r.ServiceSessionID),
		OrderID:             nullUUIDPtr(r.OrderID),
		Items:               projItems,
	}
}

func decodeModifierSnapshots(raw json.RawMessage) []GuestModifierSnapshot {
	if len(raw) == 0 {
		return []GuestModifierSnapshot{}
	}
	var out []GuestModifierSnapshot
	if err := json.Unmarshal(raw, &out); err != nil || out == nil {
		return []GuestModifierSnapshot{}
	}
	return out
}

func strPtr(s string) *string { return &s }

func nullStringPtr(ns sql.NullString) *string {
	if !ns.Valid {
		return nil
	}
	v := ns.String
	return &v
}

func nullUUIDPtr(nu uuid.NullUUID) *uuid.UUID {
	if !nu.Valid {
		return nil
	}
	v := nu.UUID
	return &v
}

func nullTimePtr(nt sql.NullTime) *time.Time {
	if !nt.Valid {
		return nil
	}
	v := nt.Time
	return &v
}

func imageURLPtr(key sql.NullString) *string {
	if !key.Valid || key.String == "" {
		return nil
	}
	u := MediaURLPrefix + key.String
	return &u
}
