package guestorder

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/changes"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/features"
	"github.com/google/uuid"
)

type validatedGuestItem struct {
	menuItemID              uuid.UUID
	itemNameSnapshot        string
	sizeID                  uuid.NullUUID
	sizeNameSnapshot        sql.NullString
	modifierOptionIDs       []uuid.UUID
	modifierSummarySnapshot json.RawMessage
	quantity                int32
	unitPriceVND            int64
	lineTotalVND            int64
	preparationNote         string
}

// SubmitGuestOrder validates and persists a new PENDING GuestOrderRequest for
// the table identified by token inside a single transaction serialized by a
// table-scoped advisory lock. Replaying the same client_request_id on the same
// table returns HTTP 200 with the existing request without duplicating it.
func (s *GuestService) SubmitGuestOrder(
	ctx context.Context,
	token string,
	in SubmitGuestOrderInput,
) (int, GuestOrderRequestResponse, error) {
	clientRequestID, normalizedNotes, err := validateSubmitGuestOrderShape(in)
	if err != nil {
		return 0, GuestOrderRequestResponse{}, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, GuestOrderRequestResponse{}, fmt.Errorf("begin submit guest order tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	qtx := s.queries.WithTx(tx)

	tbl, err := qtx.GetTableByQRToken(ctx, token)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, GuestOrderRequestResponse{}, ErrTableNotFound
		}
		return 0, GuestOrderRequestResponse{}, fmt.Errorf("resolve table by qr token: %w", err)
	}

	if err := qtx.AdvisoryXactLock(ctx, TableAdvisoryLockKey(tbl.ID)); err != nil {
		return 0, GuestOrderRequestResponse{}, fmt.Errorf("lock guest table: %w", err)
	}

	featureOn, err := features.Enabled(ctx, qtx, FeatureKey)
	if err != nil {
		return 0, GuestOrderRequestResponse{}, fmt.Errorf("check guest feature flag: %w", err)
	}
	if !featureOn {
		return 0, GuestOrderRequestResponse{}, ErrFeatureDisabled
	}

	if !tbl.Available {
		return 0, GuestOrderRequestResponse{}, ErrTableUnavailable
	}

	shiftOpen, err := qtx.HasOpenSalesShift(ctx)
	if err != nil {
		return 0, GuestOrderRequestResponse{}, fmt.Errorf("check open sales shift: %w", err)
	}
	if !shiftOpen {
		return 0, GuestOrderRequestResponse{}, ErrShiftClosed
	}

	// Idempotent replay check on (table_id, client_request_id).
	existing, err := qtx.GetGuestOrderRequestByClientRequestID(ctx,
		sqlc.GetGuestOrderRequestByClientRequestIDParams{
			TableID:         tbl.ID,
			ClientRequestID: clientRequestID,
		})
	switch {
	case err == nil:
		items, err := qtx.ListGuestOrderRequestItems(ctx, existing.ID)
		if err != nil {
			return 0, GuestOrderRequestResponse{}, fmt.Errorf("load existing guest request items: %w", err)
		}
		return http.StatusOK, toGuestOrderRequestResponse(existing, items), nil
	case !errors.Is(err, sql.ErrNoRows):
		return 0, GuestOrderRequestResponse{}, fmt.Errorf("check existing client_request_id: %w", err)
	}

	pendingCount, err := qtx.CountPendingGuestOrderRequestsForTable(ctx, tbl.ID)
	if err != nil {
		return 0, GuestOrderRequestResponse{}, fmt.Errorf("count pending guest requests: %w", err)
	}
	if pendingCount >= MaxPendingRequestsPerTable {
		return 0, GuestOrderRequestResponse{}, ErrTooManyPendingRequests
	}

	validated, estimatedTotalVND, err := validateItemsAgainstCatalog(ctx, qtx, in.Items, normalizedNotes)
	if err != nil {
		return 0, GuestOrderRequestResponse{}, err
	}

	reqID, err := newUUIDv7()
	if err != nil {
		return 0, GuestOrderRequestResponse{}, err
	}

	reqRow, err := qtx.InsertGuestOrderRequest(ctx, sqlc.InsertGuestOrderRequestParams{
		ID:                reqID,
		TableID:           tbl.ID,
		ClientRequestID:   clientRequestID,
		EstimatedTotalVnd: estimatedTotalVND,
	})
	if err != nil {
		return 0, GuestOrderRequestResponse{}, fmt.Errorf("insert guest order request: %w", err)
	}

	insertedItems := make([]sqlc.GuestOrderRequestItem, 0, len(validated))
	for i, v := range validated {
		itemID, err := newUUIDv7()
		if err != nil {
			return 0, GuestOrderRequestResponse{}, err
		}

		itemRow, err := qtx.InsertGuestOrderRequestItem(ctx, sqlc.InsertGuestOrderRequestItemParams{
			ID:                      itemID,
			GuestOrderRequestID:     reqRow.ID,
			Position:                int32(i), //nolint:gosec // G115: len(validated) <= MaxUnitsPerRound (30)
			MenuItemID:              v.menuItemID,
			ItemNameSnapshot:        v.itemNameSnapshot,
			SizeID:                  v.sizeID,
			SizeNameSnapshot:        v.sizeNameSnapshot,
			ModifierOptionIds:       v.modifierOptionIDs,
			ModifierSummarySnapshot: v.modifierSummarySnapshot,
			Quantity:                v.quantity,
			UnitPriceVnd:            v.unitPriceVND,
			LineTotalVnd:            v.lineTotalVND,
			PreparationNote:         v.preparationNote,
		})
		if err != nil {
			return 0, GuestOrderRequestResponse{}, fmt.Errorf("insert guest order request item %d: %w", i, err)
		}
		insertedItems = append(insertedItems, itemRow)
	}

	if err := tx.Commit(); err != nil {
		return 0, GuestOrderRequestResponse{}, fmt.Errorf("commit submit guest order tx: %w", err)
	}
	s.changes.Publish(changes.TopicGuestOrders)

	return http.StatusCreated, toGuestOrderRequestResponse(reqRow, insertedItems), nil
}

// RequestGuestBill opens an idempotent GuestBillRequest for the table
// identified by token. Calling it while an OPEN request already exists returns
// the existing request without creating a duplicate.
func (s *GuestService) RequestGuestBill(ctx context.Context, token string) (GuestBillRequestResponse, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return GuestBillRequestResponse{}, fmt.Errorf("begin request guest bill tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	qtx := s.queries.WithTx(tx)

	tbl, err := qtx.GetTableByQRToken(ctx, token)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return GuestBillRequestResponse{}, ErrTableNotFound
		}
		return GuestBillRequestResponse{}, fmt.Errorf("resolve table by qr token: %w", err)
	}

	featureOn, err := features.Enabled(ctx, qtx, FeatureKey)
	if err != nil {
		return GuestBillRequestResponse{}, fmt.Errorf("check guest feature flag: %w", err)
	}
	if !featureOn {
		return GuestBillRequestResponse{}, ErrFeatureDisabled
	}

	if !tbl.Available {
		return GuestBillRequestResponse{}, ErrTableUnavailable
	}

	const maxBillUpsertAttempts = 5

	var row sqlc.GuestBillRequest
	opened := false
	for range maxBillUpsertAttempts {
		billReqID, err := newUUIDv7()
		if err != nil {
			return GuestBillRequestResponse{}, err
		}

		row, err = qtx.InsertOpenGuestBillRequest(ctx, sqlc.InsertOpenGuestBillRequestParams{
			ID:      billReqID,
			TableID: tbl.ID,
		})
		if err == nil {
			opened = true
			break
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return GuestBillRequestResponse{}, fmt.Errorf("insert open guest bill request: %w", err)
		}
		row, err = qtx.GetOpenGuestBillRequestForTable(ctx, tbl.ID)
		if err == nil {
			break
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return GuestBillRequestResponse{}, fmt.Errorf("get open guest bill request: %w", err)
		}
	}
	if err != nil {
		return GuestBillRequestResponse{}, fmt.Errorf("upsert open guest bill request: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return GuestBillRequestResponse{}, fmt.Errorf("commit request guest bill tx: %w", err)
	}
	// A repeated call returns the open request unchanged and signals nothing.
	if opened {
		s.changes.Publish(changes.TopicGuestOrders)
	}

	return GuestBillRequestResponse{
		ID:        row.ID,
		State:     row.State,
		CreatedAt: row.CreatedAt,
	}, nil
}

func validateSubmitGuestOrderShape(in SubmitGuestOrderInput) (string, []string, error) {
	if len(in.Items) == 0 {
		return "", nil, ErrEmptyItems
	}

	clientReqID := strings.TrimSpace(in.ClientRequestID)
	if clientReqID == "" || utf8.RuneCountInString(clientReqID) > MaxClientRequestIDLength {
		return "", nil, fmt.Errorf("%w: client_request_id must be 1..%d characters",
			ErrInvalidSelection, MaxClientRequestIDLength)
	}

	notes := make([]string, len(in.Items))
	totalUnits := 0
	for i, item := range in.Items {
		if item.MenuItemID == uuid.Nil {
			return "", nil, fmt.Errorf("%w: item %d missing menu_item_id", ErrInvalidSelection, i)
		}
		if item.Quantity < 1 {
			return "", nil, fmt.Errorf("%w: item %d quantity must be >= 1", ErrInvalidSelection, i)
		}
		if item.Quantity > MaxItemQuantity {
			return "", nil, fmt.Errorf("%w: item %d quantity exceeds %d", ErrTooManyItems, i, MaxItemQuantity)
		}
		totalUnits += item.Quantity
		if totalUnits > MaxUnitsPerRound {
			return "", nil, fmt.Errorf("%w: total units exceed %d", ErrTooManyItems, MaxUnitsPerRound)
		}
		note := strings.TrimSpace(item.PreparationNote)
		if utf8.RuneCountInString(note) > MaxPreparationNoteLength {
			return "", nil, fmt.Errorf("%w: preparation_note exceeds %d characters",
				ErrInvalidSelection, MaxPreparationNoteLength)
		}
		if hasDuplicateUUIDs(item.ModifierOptionIDs) {
			return "", nil, fmt.Errorf("%w: duplicate modifier_option_ids on item %d", ErrInvalidSelection, i)
		}
		notes[i] = note
	}

	return clientReqID, notes, nil
}

func validateItemsAgainstCatalog(
	ctx context.Context,
	q *sqlc.Queries,
	items []SubmitGuestOrderItemInput,
	notes []string,
) ([]validatedGuestItem, int64, error) {
	menuItemIDs := make([]uuid.UUID, 0, len(items))
	seenMenuItems := make(map[uuid.UUID]struct{}, len(items))
	for _, it := range items {
		if _, ok := seenMenuItems[it.MenuItemID]; !ok {
			seenMenuItems[it.MenuItemID] = struct{}{}
			menuItemIDs = append(menuItemIDs, it.MenuItemID)
		}
	}

	effGroupRows, err := q.ListEffectiveModifierGroupsForCommit(ctx, menuItemIDs)
	if err != nil {
		return nil, 0, fmt.Errorf("list effective modifier groups: %w", err)
	}
	effGroupsByItem := make(map[uuid.UUID][]sqlc.ListEffectiveModifierGroupsForCommitRow, len(menuItemIDs))
	for _, g := range effGroupRows {
		effGroupsByItem[g.MenuItemID] = append(effGroupsByItem[g.MenuItemID], g)
	}

	out := make([]validatedGuestItem, 0, len(items))
	var estimatedTotalVND int64

	for i, it := range items {
		mi, err := q.GetMenuItemByID(ctx, it.MenuItemID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil, 0, fmt.Errorf("%w: menu item not found", ErrInvalidSelection)
			}
			return nil, 0, fmt.Errorf("load menu item %s: %w", it.MenuItemID, err)
		}

		cat, err := q.GetMenuCategoryByID(ctx, mi.CategoryID)
		if err != nil {
			return nil, 0, fmt.Errorf("load menu category %s: %w", mi.CategoryID, err)
		}
		if cat.RetiredAt.Valid || mi.RetiredAt.Valid || !mi.Available {
			return nil, 0, fmt.Errorf("%w: %s", ErrItemUnavailable, mi.Name)
		}

		unitPriceVND, sizeID, sizeName, err := resolveGuestItemBasePrice(ctx, q, mi, it.SizeID)
		if err != nil {
			return nil, 0, err
		}

		effGroups := effGroupsByItem[mi.ID]
		optIDs, snapshots, surchargeVND, err := resolveGuestItemModifiers(ctx, q, mi.Name, effGroups, it.ModifierOptionIDs)
		if err != nil {
			return nil, 0, err
		}

		unitPriceVND, err = addWholeVND(unitPriceVND, surchargeVND)
		if err != nil {
			return nil, 0, err
		}

		lineTotalVND, err := multiplyWholeVND(unitPriceVND, it.Quantity)
		if err != nil {
			return nil, 0, err
		}

		estimatedTotalVND, err = addWholeVND(estimatedTotalVND, lineTotalVND)
		if err != nil {
			return nil, 0, err
		}

		snapshotJSON, err := json.Marshal(snapshots)
		if err != nil {
			return nil, 0, fmt.Errorf("marshal modifier snapshot: %w", err)
		}

		out = append(out, validatedGuestItem{
			menuItemID:              mi.ID,
			itemNameSnapshot:        mi.Name,
			sizeID:                  sizeID,
			sizeNameSnapshot:        sizeName,
			modifierOptionIDs:       optIDs,
			modifierSummarySnapshot: snapshotJSON,
			quantity:                int32(it.Quantity), //nolint:gosec // G115: validated 1..MaxItemQuantity (20)
			unitPriceVND:            unitPriceVND,
			lineTotalVND:            lineTotalVND,
			preparationNote:         notes[i],
		})
	}

	return out, estimatedTotalVND, nil
}

func resolveGuestItemBasePrice(
	ctx context.Context,
	q *sqlc.Queries,
	mi sqlc.MenuItem,
	reqSizeID *uuid.UUID,
) (int64, uuid.NullUUID, sql.NullString, error) {
	hasDirectPrice := mi.PriceVnd.Valid && mi.PriceVnd.Int64 > 0
	if hasDirectPrice {
		if reqSizeID != nil {
			return 0, uuid.NullUUID{}, sql.NullString{}, fmt.Errorf("%w: %s does not accept a size",
				ErrInvalidSelection, mi.Name)
		}
		return mi.PriceVnd.Int64, uuid.NullUUID{}, sql.NullString{}, nil
	}

	if reqSizeID == nil {
		return 0, uuid.NullUUID{}, sql.NullString{}, fmt.Errorf("%w: %s requires a size",
			ErrInvalidSelection, mi.Name)
	}

	sz, err := q.GetMenuItemSizeByID(ctx, *reqSizeID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, uuid.NullUUID{}, sql.NullString{}, fmt.Errorf("%w: size not found for %s",
				ErrInvalidSelection, mi.Name)
		}
		return 0, uuid.NullUUID{}, sql.NullString{}, fmt.Errorf("load size %s: %w", *reqSizeID, err)
	}
	if sz.MenuItemID != mi.ID {
		return 0, uuid.NullUUID{}, sql.NullString{}, fmt.Errorf("%w: size does not belong to %s",
			ErrInvalidSelection, mi.Name)
	}
	if sz.RetiredAt.Valid || !sz.Available {
		return 0, uuid.NullUUID{}, sql.NullString{}, fmt.Errorf("%w: size %s for %s",
			ErrItemUnavailable, sz.Name, mi.Name)
	}
	return sz.PriceVnd,
		uuid.NullUUID{UUID: sz.ID, Valid: true},
		sql.NullString{String: sz.Name, Valid: true},
		nil
}

func resolveGuestItemModifiers(
	ctx context.Context,
	q *sqlc.Queries,
	itemName string,
	effGroups []sqlc.ListEffectiveModifierGroupsForCommitRow,
	requestedOptionIDs []uuid.UUID,
) ([]uuid.UUID, []GuestModifierSnapshot, int64, error) {
	effByID := make(map[uuid.UUID]sqlc.ListEffectiveModifierGroupsForCommitRow, len(effGroups))
	for _, g := range effGroups {
		effByID[g.ModifierGroupID] = g
	}

	countsByGroup := make(map[uuid.UUID]int32, len(effGroups))
	optionIDs := make([]uuid.UUID, 0, len(requestedOptionIDs))
	snapshots := make([]GuestModifierSnapshot, 0, len(requestedOptionIDs))
	var surchargeTotal int64

	if len(requestedOptionIDs) > 0 {
		optRows, err := q.ListGuestModifierOptionsByIDs(ctx, requestedOptionIDs)
		if err != nil {
			return nil, nil, 0, fmt.Errorf("load modifier options: %w", err)
		}
		if len(optRows) != len(requestedOptionIDs) {
			return nil, nil, 0, fmt.Errorf("%w: unknown modifier option on %s", ErrInvalidSelection, itemName)
		}

		for _, opt := range optRows {
			if _, ok := effByID[opt.ModifierGroupID]; !ok {
				return nil, nil, 0, fmt.Errorf("%w: modifier option %s not offered for %s",
					ErrInvalidSelection, opt.Name, itemName)
			}
			if opt.OptionRetired || opt.GroupRetired || !opt.Available {
				return nil, nil, 0, fmt.Errorf("%w: modifier option %s on %s",
					ErrItemUnavailable, opt.Name, itemName)
			}
			countsByGroup[opt.ModifierGroupID]++
			surchargeTotal, err = addWholeVND(surchargeTotal, opt.SurchargeVnd)
			if err != nil {
				return nil, nil, 0, err
			}
			optionIDs = append(optionIDs, opt.ID)
			snapshots = append(snapshots, GuestModifierSnapshot{
				OptionID:     opt.ID,
				Name:         opt.Name,
				SurchargeVND: opt.SurchargeVnd,
			})
		}
	}

	for _, g := range effGroups {
		retired, err := sqlBool(g.GroupRetired, "group_retired")
		if err != nil {
			return nil, nil, 0, err
		}
		if retired {
			if g.MinSelections > 0 {
				return nil, nil, 0, fmt.Errorf("%w: required modifier group %s retired on %s",
					ErrItemUnavailable, g.GroupName, itemName)
			}
			continue
		}
		count := countsByGroup[g.ModifierGroupID]
		if count < g.MinSelections || count > g.MaxSelections {
			return nil, nil, 0, fmt.Errorf("%w: modifier group %s requires %d..%d selections on %s (got %d)",
				ErrInvalidSelection, g.GroupName, g.MinSelections, g.MaxSelections, itemName, count)
		}
	}

	return optionIDs, snapshots, surchargeTotal, nil
}

func hasDuplicateUUIDs(ids []uuid.UUID) bool {
	if len(ids) < 2 {
		return false
	}
	seen := make(map[uuid.UUID]struct{}, len(ids))
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			return true
		}
		seen[id] = struct{}{}
	}
	return false
}

func sqlBool(v any, field string) (bool, error) {
	b, ok := v.(bool)
	if !ok {
		return false, fmt.Errorf("unexpected %s type %T", field, v)
	}
	return b, nil
}

func newUUIDv7() (uuid.UUID, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, fmt.Errorf("generate uuid v7: %w", err)
	}
	return id, nil
}
