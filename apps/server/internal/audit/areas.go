package audit

import (
	"sort"
	"strings"
)

// Area is the business meaning of an Audit Event, as shown to a Manager and
// offered as a filter. It is deliberately not the writing slice: CHECK_SETTLED
// and CHECK_CHARGE_ADJUSTED are sales events whichever slice writes them.
type Area string

const (
	AreaSales       Area = "sales"
	AreaShift       Area = "shift"
	AreaPreparation Area = "preparation"
	AreaCatalog     Area = "catalog"
	AreaStaff       Area = "staff"
	AreaInventory   Area = "inventory"
	AreaTables      Area = "tables"
	AreaStore       Area = "store"
	AreaPromotions  Area = "promotions"
	// AreaOther is the catch-all for a stored type this build does not know.
	// It cannot be requested as a filter: a caller asking for "other" would be
	// asking for "everything the map misses", which is not a meaningful view.
	AreaOther Area = "other"
)

const (
	catalogEventPrefix  = "catalog."
	featuresEventPrefix = "features."
	denialEventSuffix   = ".authorization_denied"
)

// eventAreas maps a stored event type to its area by business meaning. Types
// are never renamed, so an entry is retired only when the type is no longer
// written; old rows keep their area. Catalog types are not listed here: the
// catalogEventTypes registry below covers them through the "catalog." prefix.
var eventAreas = map[string]Area{
	// Sales: Service Session, Order Draft, Order, Check, Payment, Payment
	// Void, Refund, Comp, checkout recovery, round withdrawal, and table
	// assignment.
	"SERVICE_SESSION_STARTED":           AreaSales,
	"DINE_IN_SERVICE_SESSION_STARTED":   AreaSales,
	"SERVICE_SESSION_CLOSED":            AreaSales,
	"SERVICE_SESSION_MERGED":            AreaSales,
	"TABLE_ASSIGNMENT_CREATED":          AreaSales,
	"TABLE_ASSIGNMENT_RELEASED":         AreaSales,
	"SERVICE_MODE_CHANGED":              AreaSales,
	"ORDER_DRAFT_STARTED":               AreaSales,
	"ORDER_NOTE_SET":                    AreaSales,
	"ORDER_DRAFT_COMMITTED":             AreaSales,
	"ORDER_DRAFT_CLEARED":               AreaSales,
	"ORDER_DRAFT_CHECK_TARGET_SET":      AreaSales,
	"ORDER_DRAFT_ITEM_ADDED":            AreaSales,
	"ORDER_DRAFT_ITEM_QUANTITY_SET":     AreaSales,
	"ORDER_DRAFT_ITEM_SIZE_SET":         AreaSales,
	"ORDER_DRAFT_ITEM_NOTE_SET":         AreaSales,
	"ORDER_DRAFT_ITEM_MODIFIERS_SET":    AreaSales,
	"ORDER_DRAFT_ITEM_REMOVED":          AreaSales,
	"ORDER_DRAFT_ITEMS_MERGED":          AreaSales,
	"ORDER_SUBMITTED":                   AreaSales,
	"AWAITING_SUBMISSION_CANCELLED":     AreaSales,
	"CHECKOUT_ABANDONED":                AreaSales,
	"ROUND_WITHDRAWN":                   AreaSales,
	"CHECK_SPLIT":                       AreaSales,
	"CHECK_MERGED":                      AreaSales,
	"CHECK_SETTLED":                     AreaSales,
	"CHECK_CHARGE_ADJUSTED":             AreaSales,
	"MANUAL_DISCOUNT_SET":               AreaSales,
	"MANUAL_DISCOUNT_REMOVED":           AreaSales,
	"CASH_PAYMENT_RECORDED":             AreaSales,
	"MANUAL_QR_PAYMENT_RECORDED":        AreaSales,
	"PAYMENT_VOIDED":                    AreaSales,
	"CHECK_REOPENED_AFTER_PAYMENT_VOID": AreaSales,
	"SALES_COMP_RECORDED":               AreaSales,
	"REFUND_RECORDED":                   AreaSales,
	"REFUND_COMPLETED":                  AreaSales,
	"MANUAL_QR_REFUND_COMPLETED":        AreaSales,
	"sales.authorization_denied":        AreaSales,
	"guest_order.confirmed":             AreaSales,
	"guest_order.rejected":              AreaSales,
	"guest_bill.acknowledged":           AreaSales,
	"guest_order.authorization_denied":  AreaSales,

	// Shift: shift lifecycle and cash drawer.
	"SALES_SHIFT_OPENED":            AreaShift,
	"CASH_MOVEMENT_RECORDED":        AreaShift,
	"SHIFT_RECONCILIATION_STARTED":  AreaShift,
	"SHIFT_CASH_COUNT_RECORDED":     AreaShift,
	"SHIFT_QR_OBSERVATION_RECORDED": AreaShift,
	"SHIFT_CLOSED_EXACT":            AreaShift,
	"SHIFT_CLOSED_WITH_DISCREPANCY": AreaShift,
	"shift.authorization_denied":    AreaShift,

	// Preparation.
	"PREPARATION_UNIT_ADVANCED":        AreaPreparation,
	"PREPARATION_UNIT_FULFILLED":       AreaPreparation,
	"PREPARATION_UNIT_CANCELLED":       AreaPreparation,
	"PREPARATION_UNIT_WASTED":          AreaPreparation,
	"PREPARATION_ALERT_CREATED":        AreaPreparation,
	"PREPARATION_ALERT_ACKNOWLEDGED":   AreaPreparation,
	"PREPARATION_REMAKE_CREATED":       AreaPreparation,
	"PREPARATION_STATE_CORRECTED":      AreaPreparation,
	"preparation.authorization_denied": AreaPreparation,

	// Staff.
	"STAFF_CREATED":              AreaStaff,
	"STAFF_UPDATED":              AreaStaff,
	"STAFF_ROLES_REPLACED":       AreaStaff,
	"STAFF_ENABLED":              AreaStaff,
	"STAFF_DISABLED":             AreaStaff,
	"STAFF_PIN_RESET":            AreaStaff,
	"staff.authorization_denied": AreaStaff,
	// A refused read of the audit log is a question of who may see what, the
	// same access question the Nhân viên area answers; under "other" it could
	// not be filtered for.
	"audit.authorization_denied":   AreaStaff,
	"reports.authorization_denied": AreaStaff,

	// Inventory.
	"INVENTORY_INGREDIENT_CREATED":      AreaInventory,
	"INVENTORY_INGREDIENT_RENAMED":      AreaInventory,
	"INVENTORY_INGREDIENT_RETIRED":      AreaInventory,
	"INVENTORY_INGREDIENT_UNITS_SET":    AreaInventory,
	"INVENTORY_COST_RECORDED":           AreaInventory,
	"INVENTORY_BATCH_RECIPE_SET":        AreaInventory,
	"INVENTORY_RECIPE_SET":              AreaInventory,
	"INVENTORY_RECEIPT_RECORDED":        AreaInventory,
	"INVENTORY_RECEIPT_VOIDED":          AreaInventory,
	"INVENTORY_BATCH_PRODUCED":          AreaInventory,
	"INVENTORY_BATCH_PRODUCTION_VOIDED": AreaInventory,
	"INVENTORY_STOCK_ADJUSTED":          AreaInventory,
	"inventory.authorization_denied":    AreaInventory,

	// Tables: the physical floor, not the sale's table assignment.
	"TABLE_CREATED":               AreaTables,
	"TABLE_RENAMED":               AreaTables,
	"TABLE_AVAILABILITY_CHANGED":  AreaTables,
	"table_qr.rotated":            AreaTables,
	"tables.authorization_denied": AreaTables,

	// Store: profile and feature switches.
	"STORE_PROFILE_UPDATED":         AreaStore,
	"STORE_FEATURE_ENABLED":         AreaStore,
	"STORE_FEATURE_DISABLED":        AreaStore,
	"store.authorization_denied":    AreaStore,
	"features.authorization_denied": AreaStore,

	// Promotions: Campaign and Promotion definitions.
	"PROMOTION_CAMPAIGN_CREATED":      AreaPromotions,
	"PROMOTION_CAMPAIGN_UPDATED":      AreaPromotions,
	"PROMOTION_CAMPAIGN_ARCHIVED":     AreaPromotions,
	"PROMOTION_CREATED":               AreaPromotions,
	"PROMOTION_UPDATED":               AreaPromotions,
	"PROMOTION_ARCHIVED":              AreaPromotions,
	"promotions.authorization_denied": AreaPromotions,
}

// catalogEventTypes is the known catalog event registry. Catalog types are
// dotted and all map to AreaCatalog through the prefix rule, so they are kept
// in one list used by EventTypesIn and the web JSON instead of duplicating
// them in eventAreas.
var catalogEventTypes = []string{
	"catalog.category.created",
	"catalog.category.renamed",
	"catalog.item.created",
	"catalog.item.renamed",
	"catalog.size.renamed",
	"catalog.modifier_group.created",
	"catalog.modifier_group.renamed",
	"catalog.modifier_option.renamed",
	"catalog.item.modifier_group_attached",
	"catalog.category.modifier_group_attached",
	"catalog.item.inherited_modifier_group_excluded",
	"catalog.modifier_group.defaults_changed",
	"catalog.item.repriced",
	"catalog.size.repriced",
	"catalog.modifier_option.repriced",
	"catalog.item.availability_changed",
	"catalog.size.availability_changed",
	"catalog.modifier_option.availability_changed",
	"catalog.availability.batch_changed",
	"catalog.category.retired",
	"catalog.item.retired",
	"catalog.size.retired",
	"catalog.modifier_group.retired",
	"catalog.modifier_option.retired",
	"catalog.item.details_changed",
	"catalog.category.details_changed",
	"catalog.item.image_set",
	"catalog.item.image_cleared",
	"catalog.item.category_changed",
	"catalog.size.created",
	"catalog.modifier_option.created",
	"catalog.modifier_group.selection_rule_changed",
	"catalog.item.modifier_groups_replaced",
	"catalog.category.modifier_groups_replaced",
	"catalog.modifier_group.assignments_replaced",
	"catalog.station.created",
	"catalog.station.updated",
	"catalog.station.retired",
	"catalog.category.routing_changed",
	"catalog.authorization_denied",
}

// sliceAreas resolves the "<slice>.authorization_denied" family.
var sliceAreas = map[string]Area{
	"sales":       AreaSales,
	"guest_order": AreaSales,
	"shift":       AreaShift,
	"preparation": AreaPreparation,
	"catalog":     AreaCatalog,
	"staff":       AreaStaff,
	"reports":     AreaStaff,
	"inventory":   AreaInventory,
	"tables":      AreaTables,
	"store":       AreaStore,
	"features":    AreaStore,
	"promotions":  AreaPromotions,
}

// ParseArea parses a filter value from the HTTP boundary. It rejects AreaOther:
// the catch-all is a display fallback, not a filter a caller may request.
func ParseArea(s string) (Area, bool) {
	switch Area(s) {
	case AreaSales, AreaShift, AreaPreparation, AreaCatalog, AreaStaff, AreaInventory, AreaTables, AreaStore, AreaPromotions:
		return Area(s), true
	}
	return "", false
}

// AreaOf returns the business area of a stored event type, or AreaOther when
// this build does not know the type.
func AreaOf(eventType string) Area {
	if area, ok := eventAreas[eventType]; ok {
		return area
	}
	if strings.HasPrefix(eventType, catalogEventPrefix) {
		return AreaCatalog
	}
	if strings.HasPrefix(eventType, featuresEventPrefix) {
		return AreaStore
	}
	if slice, ok := strings.CutSuffix(eventType, denialEventSuffix); ok {
		if area, ok := sliceAreas[slice]; ok {
			return area
		}
	}
	return AreaOther
}

// EventTypesIn returns the known event types of the requested areas, sorted.
// Catalog contributes its full registry. AreaOther yields nothing: see
// ParseArea, which rejects it at the boundary.
func EventTypesIn(areas []Area) []string {
	wanted := make(map[Area]struct{}, len(areas))
	for _, area := range areas {
		if area == AreaOther {
			continue
		}
		wanted[area] = struct{}{}
	}
	if len(wanted) == 0 {
		return nil
	}

	types := make([]string, 0, len(eventAreas))
	for eventType, area := range eventAreas {
		if _, ok := wanted[area]; ok {
			types = append(types, eventType)
		}
	}
	if _, ok := wanted[AreaCatalog]; ok {
		types = append(types, catalogEventTypes...)
	}

	sort.Strings(types)
	deduped := types[:0]
	for i, eventType := range types {
		if i == 0 || eventType != types[i-1] {
			deduped = append(deduped, eventType)
		}
	}
	return deduped
}

// knownEventTypes returns the complete registry: every type the map holds plus
// the catalog list. It drives the checked-in web JSON.
func knownEventTypes() []string {
	types := make([]string, 0, len(eventAreas)+len(catalogEventTypes))
	for eventType := range eventAreas {
		types = append(types, eventType)
	}
	types = append(types, catalogEventTypes...)
	sort.Strings(types)
	return types
}
