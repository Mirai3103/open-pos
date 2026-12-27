package reports

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
)

// Products returns category breakdowns, item and size sales (including active
// zero-movers), and modifier option selections for the requested period.
func (r *Reads) Products(ctx context.Context, actor Actor, q PeriodQuery) (ProductsReportResponse, error) {
	return ExecuteRead(ctx, r.runner, actor, OpProducts, CapReportsView, func(queries *sqlc.Queries) (ProductsReportResponse, error) {
		if err := ValidatePeriod(q); err != nil {
			return ProductsReportResponse{}, err
		}
		return loadProducts(ctx, queries, q)
	})
}

func loadProducts(ctx context.Context, q *sqlc.Queries, period PeriodQuery) (ProductsReportResponse, error) {
	unitRows, err := q.ReportsGetProductUnitsBySize(ctx, sqlc.ReportsGetProductUnitsBySizeParams{
		FromAt: period.From,
		ToAt:   period.To,
	})
	if err != nil {
		return ProductsReportResponse{}, fmt.Errorf("products units by size: %w", err)
	}

	activeItems, err := q.ReportsListActiveMenuItems(ctx)
	if err != nil {
		return ProductsReportResponse{}, fmt.Errorf("products active menu items: %w", err)
	}

	modifierRows, err := q.ReportsGetModifierSales(ctx, sqlc.ReportsGetModifierSalesParams{
		FromAt: period.From,
		ToAt:   period.To,
	})
	if err != nil {
		return ProductsReportResponse{}, fmt.Errorf("products modifier sales: %w", err)
	}

	return buildProductsResponse(period, unitRows, activeItems, modifierRows), nil
}

type productItemKey struct {
	MenuItemID   uuid.UUID
	ItemName     string
	CategoryName string
}

type productSizeKey struct {
	Valid bool
	Name  string
}

type productItemAccumulator struct {
	row   ProductSalesRow
	sizes map[productSizeKey]*ProductSizeRow
}

func positiveSharePct(value, totalPositive int64) *float64 {
	if totalPositive <= 0 || value < 0 {
		return nil
	}
	return SafePct(value, totalPositive)
}

func buildProductsResponse(
	period PeriodQuery,
	unitRows []sqlc.ReportsGetProductUnitsBySizeRow,
	activeItems []sqlc.ReportsListActiveMenuItemsRow,
	modifierRows []sqlc.ReportsGetModifierSalesRow,
) ProductsReportResponse {
	var totalUnitsSold int64
	var totalNetRevenueVND int64

	catMap := make(map[string]*CategorySalesRow)
	itemMap := make(map[productItemKey]*productItemAccumulator)
	soldItemIDs := make(map[uuid.UUID]bool)

	for _, row := range unitRows {
		totalUnitsSold += row.UnitsSold
		totalNetRevenueVND += row.NetRevenueVnd
		soldItemIDs[row.MenuItemID] = true

		cat, ok := catMap[row.CategoryName]
		if !ok {
			cat = &CategorySalesRow{CategoryName: row.CategoryName}
			catMap[row.CategoryName] = cat
		}
		cat.UnitsSold += row.UnitsSold
		cat.GrossRevenueVND += row.GrossRevenueVnd
		cat.DiscountVND += row.DiscountVnd
		cat.CompVND += row.CompVnd
		cat.NetRevenueVND += row.NetRevenueVnd

		iKey := productItemKey{
			MenuItemID:   row.MenuItemID,
			ItemName:     row.ItemName,
			CategoryName: row.CategoryName,
		}
		acc, ok := itemMap[iKey]
		if !ok {
			acc = &productItemAccumulator{
				row: ProductSalesRow{
					MenuItemID:   row.MenuItemID,
					ItemName:     row.ItemName,
					CategoryName: row.CategoryName,
					Sizes:        []ProductSizeRow{},
				},
				sizes: make(map[productSizeKey]*ProductSizeRow),
			}
			itemMap[iKey] = acc
		}
		acc.row.UnitsSold += row.UnitsSold
		acc.row.GrossRevenueVND += row.GrossRevenueVnd
		acc.row.DiscountVND += row.DiscountVnd
		acc.row.CompVND += row.CompVnd
		acc.row.NetRevenueVND += row.NetRevenueVnd

		sKey := productSizeKey{Valid: row.SizeName.Valid, Name: row.SizeName.String}
		sz, ok := acc.sizes[sKey]
		if !ok {
			var sizePtr *string
			if row.SizeName.Valid {
				name := row.SizeName.String
				sizePtr = &name
			}
			sz = &ProductSizeRow{SizeName: sizePtr}
			acc.sizes[sKey] = sz
		}
		sz.UnitsSold += row.UnitsSold
		sz.DiscountVND += row.DiscountVnd
		sz.NetRevenueVND += row.NetRevenueVnd
	}

	categories := buildProductCategories(catMap)
	items := buildProductItems(itemMap, activeItems, soldItemIDs)
	modifiers := buildProductModifiers(modifierRows)

	return ProductsReportResponse{
		From:               period.From,
		To:                 period.To,
		TZOffsetMinutes:    period.TZOffsetMinutes,
		TotalUnitsSold:     totalUnitsSold,
		TotalNetRevenueVND: totalNetRevenueVND,
		Categories:         categories,
		Items:              items,
		Modifiers:          modifiers,
	}
}

func buildProductCategories(catMap map[string]*CategorySalesRow) []CategorySalesRow {
	categories := make([]CategorySalesRow, 0, len(catMap))
	var totalPositive int64
	for _, cat := range catMap {
		if cat.NetRevenueVND > 0 {
			totalPositive += cat.NetRevenueVND
		}
	}
	for _, cat := range catMap {
		row := *cat
		row.SharePct = positiveSharePct(row.NetRevenueVND, totalPositive)
		categories = append(categories, row)
	}
	slices.SortFunc(categories, func(a, b CategorySalesRow) int {
		return cmp.Or(
			cmp.Compare(b.NetRevenueVND, a.NetRevenueVND),
			cmp.Compare(b.UnitsSold, a.UnitsSold),
			cmp.Compare(a.CategoryName, b.CategoryName),
		)
	})
	return categories
}

func buildProductItems(
	itemMap map[productItemKey]*productItemAccumulator,
	activeItems []sqlc.ReportsListActiveMenuItemsRow,
	soldItemIDs map[uuid.UUID]bool,
) []ProductSalesRow {
	items := make([]ProductSalesRow, 0, len(itemMap)+len(activeItems))
	var totalPositive int64
	for _, acc := range itemMap {
		if acc.row.NetRevenueVND > 0 {
			totalPositive += acc.row.NetRevenueVND
		}
	}

	for _, acc := range itemMap {
		row := acc.row
		row.SharePct = positiveSharePct(row.NetRevenueVND, totalPositive)
		row.Sizes = make([]ProductSizeRow, 0, len(acc.sizes))
		for _, sz := range acc.sizes {
			row.Sizes = append(row.Sizes, *sz)
		}
		slices.SortFunc(row.Sizes, func(a, b ProductSizeRow) int {
			return cmp.Or(
				cmp.Compare(b.NetRevenueVND, a.NetRevenueVND),
				cmp.Compare(b.UnitsSold, a.UnitsSold),
				cmp.Compare(derefSizeName(a.SizeName), derefSizeName(b.SizeName)),
			)
		})
		items = append(items, row)
	}

	for _, active := range activeItems {
		if soldItemIDs[active.MenuItemID] {
			continue
		}
		items = append(items, ProductSalesRow{
			MenuItemID:   active.MenuItemID,
			ItemName:     active.ItemName,
			CategoryName: active.CategoryName,
			SharePct:     positiveSharePct(0, totalPositive),
			Sizes:        []ProductSizeRow{},
		})
	}

	slices.SortFunc(items, func(a, b ProductSalesRow) int {
		return cmp.Or(
			cmp.Compare(b.NetRevenueVND, a.NetRevenueVND),
			cmp.Compare(b.UnitsSold, a.UnitsSold),
			cmp.Compare(a.ItemName, b.ItemName),
			cmp.Compare(a.CategoryName, b.CategoryName),
			cmp.Compare(a.MenuItemID.String(), b.MenuItemID.String()),
		)
	})
	return items
}

func derefSizeName(name *string) string {
	if name == nil {
		return ""
	}
	return *name
}

func buildProductModifiers(rows []sqlc.ReportsGetModifierSalesRow) []ModifierSalesRow {
	modifiers := make([]ModifierSalesRow, 0, len(rows))
	for _, row := range rows {
		modifiers = append(modifiers, ModifierSalesRow{
			GroupName:         row.GroupName,
			OptionName:        row.OptionName,
			SelectionCount:    row.SelectionCount,
			SurchargeTotalVND: row.SurchargeTotalVnd,
		})
	}
	slices.SortFunc(modifiers, func(a, b ModifierSalesRow) int {
		return cmp.Or(
			cmp.Compare(b.SelectionCount, a.SelectionCount),
			cmp.Compare(b.SurchargeTotalVND, a.SurchargeTotalVND),
			cmp.Compare(a.GroupName, b.GroupName),
			cmp.Compare(a.OptionName, b.OptionName),
		)
	})
	return modifiers
}
