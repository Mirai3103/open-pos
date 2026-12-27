package catalog

import (
	"context"

	"github.com/Mirai3103/open-pos/apps/server/internal/orderability"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
)

// SellableMenuHandler handles reading the sellable menu projection.
type SellableMenuHandler struct {
	runner *Runner
}

// NewSellableMenuHandler creates a new SellableMenuHandler.
func NewSellableMenuHandler(runner *Runner) *SellableMenuHandler {
	return &SellableMenuHandler{runner: runner}
}

// Handle executes the sellable menu projection query.
func (h *SellableMenuHandler) Handle(ctx context.Context, actor Actor) (SellableMenuResponse, error) {
	return ExecuteRead(ctx, h.runner, actor, CapViewPrices, func(q *sqlc.Queries) (SellableMenuResponse, error) {
		snap, err := loadCatalogSnapshot(ctx, q)
		if err != nil {
			return SellableMenuResponse{}, err
		}
		return newSellableProjection(snap).menu(snap), nil
	})
}

// sellableProjection builds the Sellable Menu: only the items, sizes, and
// options that can be ordered right now, and only items that pass
// orderability.Check.
type sellableProjection struct {
	assignments         assignmentIndex
	optionsByGroup      map[uuid.UUID][]sqlc.ModifierOption
	orderabilityOptions map[uuid.UUID][]orderability.Option
	defaultsByGroup     map[uuid.UUID][]uuid.UUID
	sizesByItem         map[uuid.UUID][]sqlc.MenuItemSize
	retiredCategories   map[uuid.UUID]bool
}

func newSellableProjection(snap *catalogSnapshot) sellableProjection {
	retiredCategories := make(map[uuid.UUID]bool, len(snap.categories))
	for _, cat := range snap.categories {
		if cat.RetiredAt.Valid {
			retiredCategories[cat.ID] = true
		}
	}
	return sellableProjection{
		assignments:    newAssignmentIndex(snap),
		optionsByGroup: groupBy(snap.options, modifierOptionGroupID, func(o sqlc.ModifierOption) sqlc.ModifierOption { return o }),
		orderabilityOptions: groupBy(snap.options, modifierOptionGroupID, func(o sqlc.ModifierOption) orderability.Option {
			return orderability.Option{
				ID:           o.ID,
				GroupID:      o.ModifierGroupID,
				SurchargeVND: o.SurchargeVnd,
				Available:    o.Available,
				Retired:      o.RetiredAt.Valid,
			}
		}),
		defaultsByGroup: defaultOptionsByGroup(snap.defaults),
		sizesByItem: groupBy(snap.sizes,
			func(s sqlc.MenuItemSize) uuid.UUID { return s.MenuItemID },
			func(s sqlc.MenuItemSize) sqlc.MenuItemSize { return s }),
		retiredCategories: retiredCategories,
	}
}

// menu lists the active categories that have at least one sellable item.
func (p sellableProjection) menu(snap *catalogSnapshot) SellableMenuResponse {
	itemsByCategory := make(map[uuid.UUID][]SellableItemResponse)
	for _, item := range snap.items {
		if resp, ok := p.item(item); ok {
			itemsByCategory[item.CategoryID] = append(itemsByCategory[item.CategoryID], resp)
		}
	}

	var categories []SellableCategoryResponse
	for _, cat := range snap.categories {
		catItems := itemsByCategory[cat.ID]
		if len(catItems) == 0 {
			continue
		}
		categories = append(categories, SellableCategoryResponse{
			ID:    cat.ID,
			Name:  cat.Name,
			Icon:  nullStringPtr(cat.Icon),
			Items: catItems,
		})
	}
	return SellableMenuResponse{Categories: nonNil(categories)}
}

// item projects one menu item, reporting false when it cannot be sold.
func (p sellableProjection) item(item sqlc.MenuItem) (SellableItemResponse, bool) {
	var price *int64
	if item.PriceVnd.Valid && item.PriceVnd.Int64 > 0 {
		price = nullInt64Ptr(item.PriceVnd)
	}

	rawSizes := p.sizesByItem[item.ID]
	sizes := make([]orderability.Size, 0, len(rawSizes))
	for _, s := range rawSizes {
		sizes = append(sizes, orderability.Size{
			ID:        s.ID,
			ItemID:    s.MenuItemID,
			PriceVND:  s.PriceVnd,
			Available: s.Available,
			Retired:   s.RetiredAt.Valid,
		})
	}

	effIDs := p.assignments.effectiveGroups(item)
	effGroups := make([]orderability.Group, 0, len(effIDs))
	for _, gID := range effIDs {
		grp, ok := p.assignments.groupByID[gID]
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
			CategoryRetired: p.retiredCategories[item.CategoryID],
			Retired:         item.RetiredAt.Valid,
			Available:       item.Available,
			PriceVND:        price,
		},
		Sizes:   sizes,
		Groups:  effGroups,
		Options: p.orderabilityOptions,
	})
	if reason != orderability.OK {
		return SellableItemResponse{}, false
	}

	groups := p.modifierGroups(item)
	sortByNormalizedNameThenID(groups,
		func(g SellableModifierGroupResponse) string { return g.Name },
		func(g SellableModifierGroupResponse) uuid.UUID { return g.ID })

	return SellableItemResponse{
		ID:             item.ID,
		CategoryID:     item.CategoryID,
		Name:           item.Name,
		Code:           nullStringPtr(item.Code),
		Badge:          nullStringPtr(item.Badge),
		ImageURL:       ImageURL(item.ImageKey),
		PriceVND:       price,
		Sizes:          p.availableSizes(item.ID),
		ModifierGroups: groups,
	}, true
}

// availableSizes returns the item's available, active sizes; nil when there
// are none.
func (p sellableProjection) availableSizes(itemID uuid.UUID) []SellableSizeResponse {
	var sizes []SellableSizeResponse
	for _, s := range p.sizesByItem[itemID] {
		if (orderability.Size{Available: s.Available, Retired: s.RetiredAt.Valid}).Orderable() {
			sizes = append(sizes, SellableSizeResponse{
				ID:       s.ID,
				Name:     s.Name,
				PriceVND: s.PriceVnd,
			})
		}
	}
	return sizes
}

// modifierGroups projects the item's active effective groups.
func (p sellableProjection) modifierGroups(item sqlc.MenuItem) []SellableModifierGroupResponse {
	var groups []SellableModifierGroupResponse
	for _, gID := range p.assignments.effectiveGroups(item) {
		grp, ok := p.assignments.groupByID[gID]
		if !ok || grp.RetiredAt.Valid {
			continue
		}
		groups = append(groups, p.modifierGroup(grp))
	}
	return groups
}

// modifierGroup projects a group with its orderable options. Defaults that
// are not orderable are dropped.
func (p sellableProjection) modifierGroup(grp sqlc.ModifierGroup) SellableModifierGroupResponse {
	var options []SellableModifierOptionResponse
	for _, opt := range p.optionsByGroup[grp.ID] {
		if (orderability.Option{Available: opt.Available, Retired: opt.RetiredAt.Valid}).Orderable() {
			options = append(options, SellableModifierOptionResponse{
				ID:           opt.ID,
				Name:         opt.Name,
				SurchargeVND: opt.SurchargeVnd,
			})
		}
	}

	return SellableModifierGroupResponse{
		ID:               grp.ID,
		Name:             grp.Name,
		MinSelections:    grp.MinSelections,
		MaxSelections:    grp.MaxSelections,
		Options:          nonNil(options),
		DefaultOptionIDs: orderability.OrderableDefaults(p.defaultsByGroup[grp.ID], p.orderabilityOptions[grp.ID]),
	}
}
