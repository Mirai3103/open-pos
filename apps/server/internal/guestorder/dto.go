package guestorder

import (
	"time"

	"github.com/google/uuid"
)

// --- Public Guest Menu DTOs ---

// GuestMenuResponse is returned by GET /api/v1/guest/t/:token/menu.
type GuestMenuResponse struct {
	StoreName         string                      `json:"store_name"`
	TableName         string                      `json:"table_name"`
	FeatureEnabled    bool                        `json:"feature_enabled"`
	AcceptingOrders   bool                        `json:"accepting_orders"`
	UnavailableReason *string                     `json:"unavailable_reason" extensions:"x-nullable"`
	Categories        []GuestMenuCategoryResponse `json:"categories"`
}

// GuestMenuCategoryResponse is one active category in the guest menu.
type GuestMenuCategoryResponse struct {
	ID    uuid.UUID               `json:"id"`
	Name  string                  `json:"name"`
	Icon  *string                 `json:"icon" extensions:"x-nullable"`
	Items []GuestMenuItemResponse `json:"items"`
}

// GuestMenuItemResponse is one non-retired item in the guest menu. Unavailable
// items remain listed with available: false so guests see "Tạm hết" cleanly.
type GuestMenuItemResponse struct {
	ID             uuid.UUID                        `json:"id"`
	Name           string                           `json:"name"`
	Description    *string                          `json:"description" extensions:"x-nullable"`
	Badge          *string                          `json:"badge" extensions:"x-nullable"`
	ImageURL       *string                          `json:"image_url" extensions:"x-nullable"`
	Available      bool                             `json:"available"`
	DirectPriceVND *int64                           `json:"direct_price_vnd" extensions:"x-nullable"`
	Sizes          []GuestMenuSizeResponse          `json:"sizes"`
	ModifierGroups []GuestMenuModifierGroupResponse `json:"modifier_groups"`
}

// GuestMenuSizeResponse is one non-retired Size option for a menu item.
type GuestMenuSizeResponse struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	PriceVND  int64     `json:"price_vnd"`
	Available bool      `json:"available"`
}

// GuestMenuModifierGroupResponse is one active effective Modifier Group for a menu item.
type GuestMenuModifierGroupResponse struct {
	ID               uuid.UUID                         `json:"id"`
	Name             string                            `json:"name"`
	MinSelections    int32                             `json:"min_selections"`
	MaxSelections    int32                             `json:"max_selections"`
	DefaultOptionIDs []uuid.UUID                       `json:"default_option_ids"`
	Options          []GuestMenuModifierOptionResponse `json:"options"`
}

// GuestMenuModifierOptionResponse is one non-retired Modifier Option within a group.
type GuestMenuModifierOptionResponse struct {
	ID           uuid.UUID `json:"id"`
	Name         string    `json:"name"`
	SurchargeVND int64     `json:"surcharge_vnd"`
	Available    bool      `json:"available"`
}

// --- Public Guest Order Submission & Request DTOs ---

// SubmitGuestOrderInput is the payload for POST /api/v1/guest/t/:token/orders.
type SubmitGuestOrderInput struct {
	ClientRequestID string                      `json:"client_request_id"`
	Items           []SubmitGuestOrderItemInput `json:"items"`
}

// SubmitGuestOrderItemInput is one configured menu line in a guest round.
type SubmitGuestOrderItemInput struct {
	MenuItemID        uuid.UUID   `json:"menu_item_id"`
	SizeID            *uuid.UUID  `json:"size_id"`
	ModifierOptionIDs []uuid.UUID `json:"modifier_option_ids"`
	Quantity          int         `json:"quantity"`
	PreparationNote   string      `json:"preparation_note"`
}

// GuestModifierSnapshot is the JSON snapshot stored per modifier option on a
// guest order request item (and mirrored on confirmed order items).
type GuestModifierSnapshot struct {
	OptionID     uuid.UUID `json:"option_id"`
	Name         string    `json:"name"`
	SurchargeVND int64     `json:"surcharge_vnd"`
}

// GuestOrderRequestItemResponse represents one item line inside a GuestOrderRequest.
type GuestOrderRequestItemResponse struct { //nolint:revive // domain term GuestOrderRequest matches API/spec contract
	ID                uuid.UUID               `json:"id"`
	MenuItemID        uuid.UUID               `json:"menu_item_id"`
	ItemName          string                  `json:"item_name"`
	SizeID            *uuid.UUID              `json:"size_id" extensions:"x-nullable"`
	SizeName          *string                 `json:"size_name" extensions:"x-nullable"`
	ModifierOptionIDs []uuid.UUID             `json:"modifier_option_ids"`
	Modifiers         []GuestModifierSnapshot `json:"modifiers"`
	Quantity          int32                   `json:"quantity"`
	UnitPriceVND      int64                   `json:"unit_price_vnd"`
	LineTotalVND      int64                   `json:"line_total_vnd"`
	PreparationNote   string                  `json:"preparation_note"`
}

// GuestOrderRequestResponse represents a GuestOrderRequest (pending, confirmed, or rejected).
type GuestOrderRequestResponse struct { //nolint:revive // domain term GuestOrderRequest matches task-3 interface contract
	ID                  uuid.UUID                       `json:"id"`
	TableID             uuid.UUID                       `json:"table_id"`
	ClientRequestID     string                          `json:"client_request_id"`
	State               string                          `json:"state"`
	EstimatedTotalVND   int64                           `json:"estimated_total_vnd"`
	CreatedAt           time.Time                       `json:"created_at"`
	ResolvedAt          *time.Time                      `json:"resolved_at" extensions:"x-nullable"`
	RejectionReasonCode *string                         `json:"rejection_reason_code" extensions:"x-nullable"`
	RejectionNote       *string                         `json:"rejection_note" extensions:"x-nullable"`
	ServiceSessionID    *uuid.UUID                      `json:"service_session_id" extensions:"x-nullable"`
	OrderID             *uuid.UUID                      `json:"order_id" extensions:"x-nullable"`
	Items               []GuestOrderRequestItemResponse `json:"items"`
}

// --- Public Guest Status & Bill Request DTOs ---

// GuestTableStatusResponse is returned by GET /api/v1/guest/t/:token/status.
type GuestTableStatusResponse struct {
	TableName              string                       `json:"table_name"`
	FeatureEnabled         bool                         `json:"feature_enabled"`
	PendingRequests        []GuestOrderRequestResponse  `json:"pending_requests"`
	RecentRejectedRequests []GuestOrderRequestResponse  `json:"recent_rejected_requests"`
	ActiveSessions         []GuestActiveSessionResponse `json:"active_sessions"`
	Totals                 GuestTableTotalsResponse     `json:"totals"`
	BillRequest            GuestBillRequestStatus       `json:"bill_request"`
	VietQR                 *GuestVietQRResponse         `json:"vietqr" extensions:"x-nullable"`
}

// GuestActiveSessionResponse projects one currently ACTIVE Service Session on
// the table without exposing any staff identities, PINs, or audit metadata.
type GuestActiveSessionResponse struct {
	ID            uuid.UUID                     `json:"id"`
	ServiceNumber string                        `json:"service_number"`
	CreatedAt     time.Time                     `json:"created_at"`
	Orders        []GuestConfirmedOrderResponse `json:"orders"`
	Discounts     []GuestDiscountResponse       `json:"discounts"`
}

// GuestDiscountResponse is what one Promotion takes off a Service Session's bill.
type GuestDiscountResponse struct {
	PromotionName string `json:"promotion_name"`
	AmountVND     int64  `json:"amount_vnd"`
}

// GuestConfirmedOrderResponse is one submitted Order inside an active session.
type GuestConfirmedOrderResponse struct {
	ID          uuid.UUID                         `json:"id"`
	SubmittedAt time.Time                         `json:"submitted_at"`
	Items       []GuestConfirmedOrderItemResponse `json:"items"`
}

// GuestConfirmedOrderItemResponse is one confirmed item line and its active
// preparation unit statuses.
type GuestConfirmedOrderItemResponse struct {
	ID              uuid.UUID                      `json:"id"`
	ItemName        string                         `json:"item_name"`
	SizeName        *string                        `json:"size_name" extensions:"x-nullable"`
	Modifiers       []GuestModifierSnapshot        `json:"modifiers"`
	Quantity        int32                          `json:"quantity"`
	UnitPriceVND    int64                          `json:"unit_price_vnd"`
	TotalVND        int64                          `json:"total_vnd"`
	PreparationNote string                         `json:"preparation_note"`
	Units           []GuestPreparationUnitResponse `json:"units"`
}

// GuestPreparationUnitResponse is one active or fulfilled unit's guest status.
type GuestPreparationUnitResponse struct {
	ID         uuid.UUID `json:"id"`
	UnitNumber int32     `json:"unit_number"`
	Status     string    `json:"status"`
}

// GuestTableTotalsResponse summarizes whole-VND totals for the table's current visit.
type GuestTableTotalsResponse struct {
	ConfirmedTotalVND int64 `json:"confirmed_total_vnd"`
	PendingTotalVND   int64 `json:"pending_total_vnd"`
	DiscountVND       int64 `json:"discount_vnd"`
	PaidVND           int64 `json:"paid_vnd"`
	UnpaidBalanceVND  int64 `json:"unpaid_balance_vnd"`
}

// GuestBillRequestStatus reports whether the table currently has an OPEN bill call.
type GuestBillRequestStatus struct {
	Open      bool       `json:"open"`
	CreatedAt *time.Time `json:"created_at" extensions:"x-nullable"`
}

// GuestVietQRResponse carries offline VietQR beneficiary + transfer details
// when configured and exactly one unsettled open Check exists.
type GuestVietQRResponse struct {
	BankBIN           string `json:"bank_bin"`
	BankShortName     string `json:"bank_short_name"`
	AccountNumber     string `json:"account_number"`
	AccountName       string `json:"account_name"`
	TransferReference string `json:"transfer_reference"`
	AmountVND         int64  `json:"amount_vnd"`
}

// GuestBillRequestResponse is returned by POST /api/v1/guest/t/:token/bill-request.
type GuestBillRequestResponse struct {
	ID        uuid.UUID `json:"id"`
	State     string    `json:"state"`
	CreatedAt time.Time `json:"created_at"`
}

// --- Staff POS Inbox, Command & Table QR DTOs ---

// StaffInboxResponse is returned by GET /api/v1/guest-orders/inbox.
type StaffInboxResponse struct {
	PendingOrders []StaffInboxOrderResponse       `json:"pending_orders"`
	BillRequests  []StaffInboxBillRequestResponse `json:"bill_requests"`
}

// StaffInboxActiveSessionRef summarizes an active session on a table for staff disambiguation.
type StaffInboxActiveSessionRef struct {
	ID            uuid.UUID `json:"id"`
	ServiceNumber string    `json:"service_number"`
	CreatedAt     time.Time `json:"created_at"`
}

// StaffInboxOrderResponse is one PENDING guest round in the staff inbox.
type StaffInboxOrderResponse struct {
	ID                uuid.UUID                       `json:"id"`
	TableID           uuid.UUID                       `json:"table_id"`
	TableName         string                          `json:"table_name"`
	State             string                          `json:"state"`
	EstimatedTotalVND int64                           `json:"estimated_total_vnd"`
	CreatedAt         time.Time                       `json:"created_at"`
	ActiveSessions    []StaffInboxActiveSessionRef    `json:"active_sessions"`
	Items             []GuestOrderRequestItemResponse `json:"items"`
}

// StaffInboxBillRequestResponse is one OPEN guest bill call in the staff inbox.
type StaffInboxBillRequestResponse struct {
	ID               uuid.UUID  `json:"id"`
	TableID          uuid.UUID  `json:"table_id"`
	TableName        string     `json:"table_name"`
	State            string     `json:"state"`
	CreatedAt        time.Time  `json:"created_at"`
	UnpaidBalanceVND int64      `json:"unpaid_balance_vnd"`
	ActiveSessionID  *uuid.UUID `json:"active_session_id" extensions:"x-nullable"`
}

// ConfirmGuestOrderItemAdjustment specifies an adjusted quantity for one item
// when staff confirms a guest order request.
type ConfirmGuestOrderItemAdjustment struct {
	ItemID   uuid.UUID `json:"item_id"`
	Quantity int       `json:"quantity"`
}

// ConfirmGuestOrderCommand is the body of POST /api/v1/guest-orders/:id/confirm.
type ConfirmGuestOrderCommand struct {
	RequestID              uuid.UUID                         `json:"request_id"`
	Items                  []ConfirmGuestOrderItemAdjustment `json:"items"`
	TargetServiceSessionID *uuid.UUID                        `json:"target_service_session_id"`
	CreateNewSession       bool                              `json:"create_new_session"`
}

// IdempotencyKey implements httpx.CommandBody.
func (c ConfirmGuestOrderCommand) IdempotencyKey() uuid.UUID { return c.RequestID }

// ConfirmGuestOrderResponse is returned by POST /api/v1/guest-orders/:id/confirm.
type ConfirmGuestOrderResponse struct {
	GuestOrderRequest GuestOrderRequestResponse `json:"guest_order_request"`
	ServiceSessionID  uuid.UUID                 `json:"service_session_id"`
	OrderID           uuid.UUID                 `json:"order_id"`
}

// RejectGuestOrderCommand is the body of POST /api/v1/guest-orders/:id/reject.
type RejectGuestOrderCommand struct {
	RequestID  uuid.UUID `json:"request_id"`
	ReasonCode string    `json:"reason_code"`
	Note       string    `json:"note"`
}

// IdempotencyKey implements httpx.CommandBody.
func (c RejectGuestOrderCommand) IdempotencyKey() uuid.UUID { return c.RequestID }

// AcknowledgeBillRequestCommand is the body of POST /api/v1/guest-orders/bill-requests/:id/acknowledge.
type AcknowledgeBillRequestCommand struct {
	RequestID uuid.UUID `json:"request_id"`
}

// IdempotencyKey implements httpx.CommandBody.
func (c AcknowledgeBillRequestCommand) IdempotencyKey() uuid.UUID { return c.RequestID }

// TableQRResponse is returned by GET /api/v1/tables/:id/qr, GET /api/v1/tables/qr-codes,
// and POST /api/v1/tables/:id/qr/rotate.
type TableQRResponse struct {
	TableID      uuid.UUID `json:"table_id"`
	TableName    string    `json:"table_name"`
	Token        string    `json:"token"`
	RelativePath string    `json:"relative_path"`
	RotatedAt    time.Time `json:"rotated_at"`
}

// RotateTableQRCommand is the body of POST /api/v1/tables/:id/qr/rotate.
type RotateTableQRCommand struct {
	RequestID uuid.UUID `json:"request_id"`
}

// IdempotencyKey implements httpx.CommandBody.
func (c RotateTableQRCommand) IdempotencyKey() uuid.UUID { return c.RequestID }
