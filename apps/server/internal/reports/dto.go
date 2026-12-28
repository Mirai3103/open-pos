package reports

import (
	"time"

	"github.com/google/uuid"
)

// StaffRef identifies a staff member referenced by a report or handover slip.
type StaffRef struct {
	ID          uuid.UUID `json:"id"`
	DisplayName string    `json:"display_name"`
	LoginCode   string    `json:"login_code"`
}

// OverviewTotals summarizes finalized sales revenue and cashflow for one period.
type OverviewTotals struct {
	CompletedSalesCount  int64  `json:"completed_sales_count"`
	UnitsSold            int64  `json:"units_sold"`
	GrossSalesVND        int64  `json:"gross_sales_vnd"`
	DiscountVND          int64  `json:"discount_vnd"`
	CompVND              int64  `json:"comp_vnd"`
	CancelledVND         int64  `json:"cancelled_vnd"`
	RefundedVND          int64  `json:"refunded_vnd"`
	NetRevenueVND        int64  `json:"net_revenue_vnd"`
	DeductionsVND        int64  `json:"deductions_vnd"`
	TotalNetCollectedVND int64  `json:"total_net_collected_vnd"`
	AverageOrderValueVND *int64 `json:"average_order_value_vnd"`
}

// LiveActiveSummary reports open service sessions when the queried window includes now.
type LiveActiveSummary struct {
	ActiveSessionsCount int64 `json:"active_sessions_count"`
	OpenChecksChargeVND int64 `json:"open_checks_charge_vnd"`
	PaymentsReceivedVND int64 `json:"payments_received_vnd"`
}

// PaymentMethodBreakdown summarizes actual cashflow for one payment method.
type PaymentMethodBreakdown struct {
	Method          string   `json:"method"`
	ReceivedVND     int64    `json:"received_vnd"`
	ReceivedCount   int64    `json:"received_count"`
	RefundedVND     int64    `json:"refunded_vnd"`
	RefundedCount   int64    `json:"refunded_count"`
	NetCollectedVND int64    `json:"net_collected_vnd"`
	SharePct        *float64 `json:"share_pct"`
}

// ServiceModeBreakdown summarizes completed sales for one service mode.
type ServiceModeBreakdown struct {
	ServiceMode          string   `json:"service_mode"`
	SalesCount           int64    `json:"sales_count"`
	UnitsSold            int64    `json:"units_sold"`
	NetRevenueVND        int64    `json:"net_revenue_vnd"`
	AverageOrderValueVND *int64   `json:"average_order_value_vnd"`
	SharePct             *float64 `json:"share_pct"`
}

// DailyOverviewRow holds one zero-filled local calendar day in the overview series.
type DailyOverviewRow struct {
	Date           string `json:"date"`
	SalesCount     int64  `json:"sales_count"`
	UnitsSold      int64  `json:"units_sold"`
	CashNetVND     int64  `json:"cash_net_vnd"`
	ManualQRNetVND int64  `json:"manual_qr_net_vnd"`
	RefundedVND    int64  `json:"refunded_vnd"`
	DiscountVND    int64  `json:"discount_vnd"`
	CompVND        int64  `json:"comp_vnd"`
	NetRevenueVND  int64  `json:"net_revenue_vnd"`
}

// HourlyOverviewRow holds one zero-filled local hour bucket (0..23).
type HourlyOverviewRow struct {
	Hour          int   `json:"hour"`
	SalesCount    int64 `json:"sales_count"`
	UnitsSold     int64 `json:"units_sold"`
	NetRevenueVND int64 `json:"net_revenue_vnd"`
}

// OverviewReportResponse is the response payload for GET /api/v1/reports/overview.
type OverviewReportResponse struct {
	From                  time.Time                `json:"from"`
	To                    time.Time                `json:"to"`
	TZOffsetMinutes       int                      `json:"tz_offset_minutes"`
	Totals                OverviewTotals           `json:"totals"`
	PreviousTotals        OverviewTotals           `json:"previous_totals"`
	PreviousPeriodPartial bool                     `json:"previous_period_partial"`
	LiveActive            *LiveActiveSummary       `json:"live_active"`
	PaymentMethods        []PaymentMethodBreakdown `json:"payment_methods"`
	ServiceModes          []ServiceModeBreakdown   `json:"service_modes"`
	Days                  []DailyOverviewRow       `json:"days"`
	Hours                 []HourlyOverviewRow      `json:"hours"`
}

// CategorySalesRow summarizes completed unit sales grouped by snapshotted category name.
type CategorySalesRow struct {
	CategoryName    string   `json:"category_name"`
	UnitsSold       int64    `json:"units_sold"`
	GrossRevenueVND int64    `json:"gross_revenue_vnd"`
	DiscountVND     int64    `json:"discount_vnd"`
	CompVND         int64    `json:"comp_vnd"`
	NetRevenueVND   int64    `json:"net_revenue_vnd"`
	SharePct        *float64 `json:"share_pct"`
}

// ProductSizeRow summarizes sales for one item size (SizeName nil for unsized items).
type ProductSizeRow struct {
	SizeName      *string `json:"size_name"`
	UnitsSold     int64   `json:"units_sold"`
	DiscountVND   int64   `json:"discount_vnd"`
	NetRevenueVND int64   `json:"net_revenue_vnd"`
}

// ProductSalesRow summarizes sales for one menu item, including active zero-movers.
type ProductSalesRow struct {
	MenuItemID      uuid.UUID        `json:"menu_item_id"`
	ItemName        string           `json:"item_name"`
	CategoryName    string           `json:"category_name"`
	UnitsSold       int64            `json:"units_sold"`
	GrossRevenueVND int64            `json:"gross_revenue_vnd"`
	DiscountVND     int64            `json:"discount_vnd"`
	CompVND         int64            `json:"comp_vnd"`
	NetRevenueVND   int64            `json:"net_revenue_vnd"`
	SharePct        *float64         `json:"share_pct"`
	Sizes           []ProductSizeRow `json:"sizes"`
}

// ModifierSalesRow summarizes modifier option selections across billable units.
type ModifierSalesRow struct {
	GroupName         string `json:"group_name"`
	OptionName        string `json:"option_name"`
	SelectionCount    int64  `json:"selection_count"`
	SurchargeTotalVND int64  `json:"surcharge_total_vnd"`
}

// ProductsReportResponse is the response payload for GET /api/v1/reports/products.
type ProductsReportResponse struct {
	From               time.Time          `json:"from"`
	To                 time.Time          `json:"to"`
	TZOffsetMinutes    int                `json:"tz_offset_minutes"`
	TotalUnitsSold     int64              `json:"total_units_sold"`
	TotalNetRevenueVND int64              `json:"total_net_revenue_vnd"`
	Categories         []CategorySalesRow `json:"categories"`
	Items              []ProductSalesRow  `json:"items"`
	Modifiers          []ModifierSalesRow `json:"modifiers"`
}

// ShiftsPeriodSummary aggregates immutable closure totals across a period.
type ShiftsPeriodSummary struct {
	ClosedShiftsCount            int64 `json:"closed_shifts_count"`
	DiscrepancyShiftsCount       int64 `json:"discrepancy_shifts_count"`
	TotalNetCashSalesVND         int64 `json:"total_net_cash_sales_vnd"`
	TotalNetQRSalesVND           int64 `json:"total_net_qr_sales_vnd"`
	TotalPayInVND                int64 `json:"total_pay_in_vnd"`
	TotalPayOutVND               int64 `json:"total_pay_out_vnd"`
	TotalCashDifferenceVND       int64 `json:"total_cash_difference_vnd"`
	TotalQRReceivedDifferenceVND int64 `json:"total_qr_received_difference_vnd"`
	TotalQRRefundedDifferenceVND int64 `json:"total_qr_refunded_difference_vnd"`
}

// ActiveShiftBanner summarizes the currently OPEN or CLOSING shift, if any.
type ActiveShiftBanner struct {
	ID              uuid.UUID `json:"id"`
	State           string    `json:"state"`
	OpenedAt        time.Time `json:"opened_at"`
	Opener          StaffRef  `json:"opener"`
	OpeningFloatVND int64     `json:"opening_float_vnd"`
}

// ClosedShiftReportRow holds one closed shift's immutable reconciliation totals.
type ClosedShiftReportRow struct {
	ShiftID                       uuid.UUID `json:"shift_id"`
	ClosureID                     uuid.UUID `json:"closure_id"`
	OpenedAt                      time.Time `json:"opened_at"`
	ClosedAt                      time.Time `json:"closed_at"`
	Opener                        StaffRef  `json:"opener"`
	Closer                        StaffRef  `json:"closer"`
	CompletedSalesCount           int64     `json:"completed_sales_count"`
	OpeningFloatVND               int64     `json:"opening_float_vnd"`
	PayInVND                      int64     `json:"pay_in_vnd"`
	PayOutVND                     int64     `json:"pay_out_vnd"`
	CashPaymentVND                int64     `json:"cash_payment_vnd"`
	CashPaymentVoidVND            int64     `json:"cash_payment_void_vnd"`
	CashRefundVND                 int64     `json:"cash_refund_vnd"`
	ExpectedCashVND               int64     `json:"expected_cash_vnd"`
	ObservedCashVND               int64     `json:"observed_cash_vnd"`
	CashDifferenceVND             int64     `json:"cash_difference_vnd"`
	ManualQRPaymentVND            int64     `json:"manual_qr_payment_vnd"`
	ManualQRPaymentVoidVND        int64     `json:"manual_qr_payment_void_vnd"`
	ExpectedManualQRReceivedVND   int64     `json:"expected_manual_qr_received_vnd"`
	ObservedManualQRReceivedVND   int64     `json:"observed_manual_qr_received_vnd"`
	ManualQRReceivedDifferenceVND int64     `json:"manual_qr_received_difference_vnd"`
	ManualQRRefundVND             int64     `json:"manual_qr_refund_vnd"`
	ObservedManualQRRefundedVND   int64     `json:"observed_manual_qr_refunded_vnd"`
	ManualQRRefundedDifferenceVND int64     `json:"manual_qr_refunded_difference_vnd"`
	HasDiscrepancy                bool      `json:"has_discrepancy"`
}

// ShiftsReportResponse is the response payload for GET /api/v1/reports/shifts.
type ShiftsReportResponse struct {
	From            time.Time              `json:"from"`
	To              time.Time              `json:"to"`
	TZOffsetMinutes int                    `json:"tz_offset_minutes"`
	Summary         ShiftsPeriodSummary    `json:"summary"`
	ActiveShift     *ActiveShiftBanner     `json:"active_shift"`
	Shifts          []ClosedShiftReportRow `json:"shifts"`
}

// HandoverStoreInfo identifies the store printed on a shift handover slip.
type HandoverStoreInfo struct {
	StoreName string `json:"store_name"`
	Address   string `json:"address"`
	Hotline   string `json:"hotline"`
}

// HandoverShiftInfo identifies the shift and staff parties on a handover slip.
type HandoverShiftInfo struct {
	ID       uuid.UUID  `json:"id"`
	State    string     `json:"state"`
	OpenedAt time.Time  `json:"opened_at"`
	ClosedAt *time.Time `json:"closed_at"`
	Opener   StaffRef   `json:"opener"`
	Closer   *StaffRef  `json:"closer"`
	Approver *StaffRef  `json:"approver"`
}

// HandoverSalesSummary summarizes sales and preparation exceptions for one shift.
type HandoverSalesSummary struct {
	CompletedSalesCount  int64  `json:"completed_sales_count"`
	UnitsSold            int64  `json:"units_sold"`
	GrossSalesVND        int64  `json:"gross_sales_vnd"`
	DiscountVND          int64  `json:"discount_vnd"`
	CompVND              int64  `json:"comp_vnd"`
	PriorShiftCompVND    int64  `json:"prior_shift_comp_vnd"`
	CancelledVND         int64  `json:"cancelled_vnd"`
	RefundedVND          int64  `json:"refunded_vnd"`
	NetRevenueVND        int64  `json:"net_revenue_vnd"`
	AverageOrderValueVND *int64 `json:"average_order_value_vnd"`
	CancelledUnits       int64  `json:"cancelled_units"`
	WastedUnits          int64  `json:"wasted_units"`
	RemakeUnits          int64  `json:"remake_units"`
}

// HandoverReconciliation holds expected, observed, and difference figures for a handover slip.
type HandoverReconciliation struct {
	OpeningFloatVND               int64  `json:"opening_float_vnd"`
	PayInVND                      int64  `json:"pay_in_vnd"`
	PayOutVND                     int64  `json:"pay_out_vnd"`
	CashPaymentVND                int64  `json:"cash_payment_vnd"`
	CashPaymentVoidVND            int64  `json:"cash_payment_void_vnd"`
	CashRefundVND                 int64  `json:"cash_refund_vnd"`
	ExpectedCashVND               int64  `json:"expected_cash_vnd"`
	ObservedCashVND               *int64 `json:"observed_cash_vnd"`
	CashDifferenceVND             *int64 `json:"cash_difference_vnd"`
	ManualQRPaymentVND            int64  `json:"manual_qr_payment_vnd"`
	ManualQRPaymentVoidVND        int64  `json:"manual_qr_payment_void_vnd"`
	ExpectedManualQRReceivedVND   int64  `json:"expected_manual_qr_received_vnd"`
	ObservedManualQRReceivedVND   *int64 `json:"observed_manual_qr_received_vnd"`
	ManualQRReceivedDifferenceVND *int64 `json:"manual_qr_received_difference_vnd"`
	ManualQRRefundVND             int64  `json:"manual_qr_refund_vnd"`
	ObservedManualQRRefundedVND   *int64 `json:"observed_manual_qr_refunded_vnd"`
	ManualQRRefundedDifferenceVND *int64 `json:"manual_qr_refunded_difference_vnd"`
}

// HandoverCashMovement holds one pay-in or pay-out movement recorded during the shift.
type HandoverCashMovement struct {
	ID          uuid.UUID `json:"id"`
	OccurredAt  time.Time `json:"occurred_at"`
	Method      string    `json:"method"`
	AmountVND   int64     `json:"amount_vnd"`
	Reason      string    `json:"reason"`
	Note        *string   `json:"note"`
	InitiatedBy StaffRef  `json:"initiated_by"`
	ApprovedBy  StaffRef  `json:"approved_by"`
}

// HandoverDiscrepancy holds one nonzero closure discrepancy reason.
type HandoverDiscrepancy struct {
	Dimension     string  `json:"dimension"`
	ExpectedVND   int64   `json:"expected_vnd"`
	ObservedVND   int64   `json:"observed_vnd"`
	DifferenceVND int64   `json:"difference_vnd"`
	Reason        string  `json:"reason"`
	Note          *string `json:"note"`
}

// ShiftHandoverResponse is the response payload for GET /api/v1/reports/shifts/:shiftId/handover.
type ShiftHandoverResponse struct {
	Store          HandoverStoreInfo        `json:"store"`
	Shift          HandoverShiftInfo        `json:"shift"`
	SalesSummary   HandoverSalesSummary     `json:"sales_summary"`
	Reconciliation HandoverReconciliation   `json:"reconciliation"`
	CashMovements  []HandoverCashMovement   `json:"cash_movements"`
	Discrepancies  []HandoverDiscrepancy    `json:"discrepancies"`
	PaymentMethods []PaymentMethodBreakdown `json:"payment_methods"`
	ServiceModes   []ServiceModeBreakdown   `json:"service_modes"`
	Categories     []ShiftCategoryBreakdown `json:"categories"`
	Promotions     ShiftPromotionsSummary   `json:"promotions"`
}

// ShiftCategoryItemRow summarizes completed billable unit sales for one item
// snapshot within a shift category breakdown.
type ShiftCategoryItemRow struct {
	ItemName        string `json:"item_name"`
	UnitsSold       int64  `json:"units_sold"`
	GrossRevenueVND int64  `json:"gross_revenue_vnd"`
	DiscountVND     int64  `json:"discount_vnd"`
	CompVND         int64  `json:"comp_vnd"`
	NetRevenueVND   int64  `json:"net_revenue_vnd"`
}

// ShiftCategoryBreakdown aggregates completed billable unit sales for one
// category within a shift, nesting its item rows.
type ShiftCategoryBreakdown struct {
	CategoryName    string                 `json:"category_name"`
	UnitsSold       int64                  `json:"units_sold"`
	GrossRevenueVND int64                  `json:"gross_revenue_vnd"`
	DiscountVND     int64                  `json:"discount_vnd"`
	CompVND         int64                  `json:"comp_vnd"`
	NetRevenueVND   int64                  `json:"net_revenue_vnd"`
	SharePct        *float64               `json:"share_pct"`
	Items           []ShiftCategoryItemRow `json:"items"`
}

// ShiftPromotionRow summarizes one promotion's effective discount on completed
// sales belonging to a single shift.
type ShiftPromotionRow struct {
	PromotionID   uuid.UUID `json:"promotion_id"`
	PromotionName string    `json:"promotion_name"`
	BillCount     int64     `json:"bill_count"`
	DiscountVND   int64     `json:"discount_vnd"`
}

// ShiftPromotionsSummary groups promotion rows alongside unpromoted completed
// sales totals for one shift.
type ShiftPromotionsSummary struct {
	Promotions               []ShiftPromotionRow `json:"promotions"`
	NoPromotionSalesCount    int64               `json:"no_promotion_sales_count"`
	NoPromotionNetRevenueVND int64               `json:"no_promotion_net_revenue_vnd"`
}

// ShiftDetailSalesSummary holds the shift detail sales summary, sharing the
// handover sales summary fields including AverageOrderValueVND.
type ShiftDetailSalesSummary struct {
	HandoverSalesSummary
}

// ShiftOrderRow summarizes one completed sale belonging to a shift.
type ShiftOrderRow struct {
	CompletedSaleID  uuid.UUID `json:"completed_sale_id"`
	ServiceSessionID uuid.UUID `json:"service_session_id"`
	ServiceNumber    string    `json:"service_number"`
	ServiceMode      string    `json:"service_mode"`
	TableNames       []string  `json:"table_names"`
	NetTotalVND      int64     `json:"net_total_vnd"`
	PostSaleCompVND  int64     `json:"post_sale_comp_vnd"`
	PaymentMethods   []string  `json:"payment_methods"`
	CompletedAt      time.Time `json:"completed_at"`
}

// ShiftUnpaidItemRow summarizes a committed billable item on an active
// session's open checks.
type ShiftUnpaidItemRow struct {
	ItemName     string  `json:"item_name"`
	SizeName     *string `json:"size_name"`
	Quantity     int64   `json:"quantity"`
	LineTotalVND int64   `json:"line_total_vnd"`
}

// ShiftUnpaidSessionRow summarizes one active service session with an open
// balance or committed open-check items.
type ShiftUnpaidSessionRow struct {
	ServiceSessionID uuid.UUID            `json:"service_session_id"`
	ServiceNumber    string               `json:"service_number"`
	ServiceMode      string               `json:"service_mode"`
	TableNames       []string             `json:"table_names"`
	OpenedAt         time.Time            `json:"opened_at"`
	UnpaidTotalVND   int64                `json:"unpaid_total_vnd"`
	ItemsCount       int64                `json:"items_count"`
	Items            []ShiftUnpaidItemRow `json:"items"`
}

// ShiftUnpaidSummary aggregates active unpaid sessions and their billable items.
type ShiftUnpaidSummary struct {
	SessionsCount  int64                   `json:"sessions_count"`
	ItemsCount     int64                   `json:"items_count"`
	UnpaidTotalVND int64                   `json:"unpaid_total_vnd"`
	Sessions       []ShiftUnpaidSessionRow `json:"sessions"`
}

// ManualDiscountStaffRow summarizes effective manual discounts entered by one
// staff member (check_discounts.staff_identity_id, not the cashier who settled).
type ManualDiscountStaffRow struct {
	StaffIdentityID uuid.UUID `json:"staff_identity_id"`
	DisplayName     string    `json:"display_name"`
	BillCount       int64     `json:"bill_count"`
	DiscountVND     int64     `json:"discount_vnd"`
}

// ShiftDetailResponse is the response payload for GET /api/v1/reports/shifts/:shiftId/detail.
type ShiftDetailResponse struct {
	Shift           HandoverShiftInfo        `json:"shift"`
	SalesSummary    ShiftDetailSalesSummary  `json:"sales_summary"`
	Drawer          HandoverReconciliation   `json:"drawer"`
	PaymentMethods  []PaymentMethodBreakdown `json:"payment_methods"`
	ServiceModes    []ServiceModeBreakdown   `json:"service_modes"`
	Categories      []ShiftCategoryBreakdown `json:"categories"`
	Promotions      ShiftPromotionsSummary   `json:"promotions"`
	ManualDiscounts []ManualDiscountStaffRow `json:"manual_discounts"`
	CashMovements   []HandoverCashMovement   `json:"cash_movements"`
	Orders          []ShiftOrderRow          `json:"orders"`
	Unpaid          ShiftUnpaidSummary       `json:"unpaid"`
}

// LossCategoryFigure holds the incident count and total VND for one loss or adjustment kind.
type LossCategoryFigure struct {
	Count     int64 `json:"count"`
	AmountVND int64 `json:"amount_vnd"`
}

// LossesSummary groups the six operational loss and financial adjustment categories.
type LossesSummary struct {
	Cancellations LossCategoryFigure `json:"cancellations"`
	Wastes        LossCategoryFigure `json:"wastes"`
	Remakes       LossCategoryFigure `json:"remakes"`
	Comps         LossCategoryFigure `json:"comps"`
	Refunds       LossCategoryFigure `json:"refunds"`
	PaymentVoids  LossCategoryFigure `json:"payment_voids"`
}

// LossReasonRow aggregates incidents by (kind, reason).
type LossReasonRow struct {
	Kind      string `json:"kind"`
	Reason    string `json:"reason"`
	Count     int64  `json:"count"`
	AmountVND int64  `json:"amount_vnd"`
}

// RecentIncidentRow describes one recent loss or adjustment event.
type RecentIncidentRow struct {
	OccurredAt       time.Time  `json:"occurred_at"`
	Kind             string     `json:"kind"`
	ItemOrLabel      string     `json:"item_or_label"`
	AmountVND        int64      `json:"amount_vnd"`
	Reason           string     `json:"reason"`
	Note             *string    `json:"note"`
	ActorName        string     `json:"actor_name"`
	ApproverName     *string    `json:"approver_name"`
	ServiceSessionID *uuid.UUID `json:"service_session_id"`
}

// KDSSpeedSummary summarizes preparation unit throughput, waste rate, and durations in seconds.
type KDSSpeedSummary struct {
	TotalUnits        int64    `json:"total_units"`
	FulfilledUnits    int64    `json:"fulfilled_units"`
	CancelledUnits    int64    `json:"cancelled_units"`
	WastedUnits       int64    `json:"wasted_units"`
	RemakeUnits       int64    `json:"remake_units"`
	WasteRatePct      *float64 `json:"waste_rate_pct"`
	AvgWaitSeconds    *float64 `json:"avg_wait_seconds"`
	AvgPrepSeconds    *float64 `json:"avg_prep_seconds"`
	AvgTotalSeconds   *float64 `json:"avg_total_seconds"`
	P90TotalSeconds   *float64 `json:"p90_total_seconds"`
	AvgHandoffSeconds *float64 `json:"avg_handoff_seconds"`
}

// StaffActivityRow summarizes operational activity for one active staff identity in a period.
type StaffActivityRow struct {
	StaffID              uuid.UUID `json:"staff_id"`
	DisplayName          string    `json:"display_name"`
	LoginCode            string    `json:"login_code"`
	Roles                []string  `json:"roles"`
	CompletedSalesCount  int64     `json:"completed_sales_count"`
	PaymentsCollectedVND int64     `json:"payments_collected_vnd"`
	PaymentsCount        int64     `json:"payments_count"`
	UnitsPreparedCount   int64     `json:"units_prepared_count"`
	CancellationsCount   int64     `json:"cancellations_count"`
	WastesCount          int64     `json:"wastes_count"`
	RefundsCount         int64     `json:"refunds_count"`
	PaymentVoidsCount    int64     `json:"payment_voids_count"`
}

// OperationsReportResponse is the response payload for GET /api/v1/reports/operations.
type OperationsReportResponse struct {
	From            time.Time           `json:"from"`
	To              time.Time           `json:"to"`
	TZOffsetMinutes int                 `json:"tz_offset_minutes"`
	Losses          LossesSummary       `json:"losses"`
	ByReason        []LossReasonRow     `json:"by_reason"`
	RecentIncidents []RecentIncidentRow `json:"recent_incidents"`
	KDS             KDSSpeedSummary     `json:"kds"`
	Staff           []StaffActivityRow  `json:"staff"`
}

// PromotionTotalRow is what one Promotion discounted in a period.
type PromotionTotalRow struct {
	PromotionID   uuid.UUID `json:"promotion_id"`
	PromotionName string    `json:"promotion_name"`
	BillCount     int64     `json:"bill_count"`
	DiscountVND   int64     `json:"discount_vnd"`
}

// CampaignTotalRow is what one Campaign discounted in a period. A bill using
// two of its Promotions counts once.
type CampaignTotalRow struct {
	CampaignID   uuid.UUID           `json:"campaign_id"`
	CampaignName string              `json:"campaign_name"`
	BillCount    int64               `json:"bill_count"`
	DiscountVND  int64               `json:"discount_vnd"`
	Promotions   []PromotionTotalRow `json:"promotions"`
}

// PromotionsReportResponse is the response payload for GET /api/v1/reports/promotions.
type PromotionsReportResponse struct {
	From             time.Time                `json:"from"`
	To               time.Time                `json:"to"`
	TotalDiscountVND int64                    `json:"total_discount_vnd"`
	BillCount        int64                    `json:"bill_count"`
	Campaigns        []CampaignTotalRow       `json:"campaigns"`
	ManualDiscounts  []ManualDiscountStaffRow `json:"manual_discounts"`
}
