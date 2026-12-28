package sales

import (
	"database/sql"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/labstack/echo/v4"
)

// Slices aggregates the Sales handlers.
type Slices struct {
	Runner *Runner

	GetServiceSession           *GetServiceSessionHandler
	ListActiveSessions          *ListActiveSessionsHandler
	StartTakeaway               *StartTakeawaySessionHandler
	StartDineIn                 *StartDineInSessionHandler
	SetSessionTables            *SetSessionTablesHandler
	SetServiceMode              *SetServiceModeHandler
	SetOrderNote                *SetOrderNoteHandler
	AddDraftItem                *AddDraftItemHandler
	SetItemQuantity             *SetDraftItemQuantityHandler
	SetItemSize                 *SetDraftItemSizeHandler
	SetItemNote                 *SetDraftItemNoteHandler
	SetItemModifiers            *SetDraftItemModifiersHandler
	RemoveDraftItem             *RemoveDraftItemHandler
	SetItemDiscount             *SetDraftItemDiscountHandler
	RemoveItemDiscount          *RemoveDraftItemDiscountHandler
	SetDraftBillDiscount        *SetDraftBillDiscountHandler
	RemoveDraftBillDiscount     *RemoveDraftBillDiscountHandler
	SetCheckDiscount            *SetCheckDiscountHandler
	RemoveCheckDiscount         *RemoveCheckDiscountHandler
	SetCommittedItemDiscount    *SetCommittedItemDiscountHandler
	RemoveCommittedItemDiscount *RemoveCommittedItemDiscountHandler
	CommitDraft                 *CommitOrderDraftHandler
	StartNewDraft               *StartNewOrderDraftHandler
	SetCheckTarget              *SetCheckTargetHandler
	SubmitOrder                 *SubmitOrderHandler
	CloseSession                *CloseServiceSessionHandler
	CancelAwaitingSubmission    *CancelAwaitingSubmissionHandler
	AbandonCheckout             *AbandonCheckoutHandler
	WithdrawRound               *WithdrawRoundHandler
	ClearDraft                  *ClearOrderDraftHandler
	MergeSessions               *MergeServiceSessionsHandler
	ListCompletedSales          *ListCompletedSalesHandler
	GetCompletedSale            *GetCompletedSaleHandler
	GetCompletedSaleBySession   *GetCompletedSaleBySessionHandler
	PayCash                     *PayCashHandler
	PayManualQR                 *PayManualQRHandler
	SplitCheck                  *SplitCheckHandler
	MergeChecks                 *MergeChecksHandler
	CompWaste                   *CompWasteHandler
	RecordRefund                *RecordRefundHandler
	ConfirmManualQRRefund       *ConfirmManualQRRefundHandler
	VoidPayment                 *VoidPaymentHandler
}

// NewSlices wires every Sales handler onto a shared Runner.
func NewSlices(db *sql.DB, queries *sqlc.Queries) *Slices {
	runner := NewRunner(db, queries)
	return &Slices{
		Runner:                      runner,
		GetServiceSession:           NewGetServiceSessionHandler(runner),
		ListActiveSessions:          NewListActiveSessionsHandler(runner),
		StartTakeaway:               NewStartTakeawaySessionHandler(runner),
		StartDineIn:                 NewStartDineInSessionHandler(runner),
		SetSessionTables:            NewSetSessionTablesHandler(runner),
		SetServiceMode:              NewSetServiceModeHandler(runner),
		SetOrderNote:                NewSetOrderNoteHandler(runner),
		AddDraftItem:                NewAddDraftItemHandler(runner),
		SetItemQuantity:             NewSetDraftItemQuantityHandler(runner),
		SetItemSize:                 NewSetDraftItemSizeHandler(runner),
		SetItemNote:                 NewSetDraftItemNoteHandler(runner),
		SetItemModifiers:            NewSetDraftItemModifiersHandler(runner),
		RemoveDraftItem:             NewRemoveDraftItemHandler(runner),
		SetItemDiscount:             NewSetDraftItemDiscountHandler(runner),
		RemoveItemDiscount:          NewRemoveDraftItemDiscountHandler(runner),
		SetDraftBillDiscount:        NewSetDraftBillDiscountHandler(runner),
		RemoveDraftBillDiscount:     NewRemoveDraftBillDiscountHandler(runner),
		SetCheckDiscount:            NewSetCheckDiscountHandler(runner),
		RemoveCheckDiscount:         NewRemoveCheckDiscountHandler(runner),
		SetCommittedItemDiscount:    NewSetCommittedItemDiscountHandler(runner),
		RemoveCommittedItemDiscount: NewRemoveCommittedItemDiscountHandler(runner),
		CommitDraft:                 NewCommitOrderDraftHandler(runner),
		StartNewDraft:               NewStartNewOrderDraftHandler(runner),
		SetCheckTarget:              NewSetCheckTargetHandler(runner),
		SubmitOrder:                 NewSubmitOrderHandler(runner),
		CloseSession:                NewCloseServiceSessionHandler(runner),
		CancelAwaitingSubmission:    NewCancelAwaitingSubmissionHandler(runner),
		AbandonCheckout:             NewAbandonCheckoutHandler(runner),
		WithdrawRound:               NewWithdrawRoundHandler(runner),
		ClearDraft:                  NewClearOrderDraftHandler(runner),
		MergeSessions:               NewMergeServiceSessionsHandler(runner),
		ListCompletedSales:          NewListCompletedSalesHandler(runner),
		GetCompletedSale:            NewGetCompletedSaleHandler(runner),
		GetCompletedSaleBySession:   NewGetCompletedSaleBySessionHandler(runner),
		PayCash:                     NewPayCashHandler(runner),
		PayManualQR:                 NewPayManualQRHandler(runner),
		SplitCheck:                  NewSplitCheckHandler(runner),
		MergeChecks:                 NewMergeChecksHandler(runner),
		CompWaste:                   NewCompWasteHandler(runner),
		RecordRefund:                NewRecordRefundHandler(runner),
		ConfirmManualQRRefund:       NewConfirmManualQRRefundHandler(runner),
		VoidPayment:                 NewVoidPaymentHandler(runner),
	}
}

// RegisterRoutes mounts the Sales routes under /sales on the provided group.
//
// Routes are mounted directly on v1 rather than a /sales sub-group carrying
// RequireAuth, because any echo.Group holding group-level middleware also
// auto-registers two echo_route_not_found catch-all routes, which would make
// the router expose more than the Sales routes. This matches the reasoning
// already recorded in internal/tables/routes.go and internal/shift/routes.go.
func (s *Slices) RegisterRoutes(v1 *echo.Group, authn *auth.Middleware) {
	v1.GET("/sales/service-sessions", s.handleListActiveSessions,
		authn.RequireAuth(), authn.RequireCapability(CapSalesOperate))
	v1.GET("/sales/service-sessions/:id", s.handleGetServiceSession,
		authn.RequireAuth(), authn.RequireCapability(CapSalesOperate))
	v1.POST("/sales/service-sessions/takeaway", s.handleStartTakeaway,
		authn.RequireAuth(), authn.RequireCapability(CapSalesOperate))
	v1.POST("/sales/service-sessions/dine-in", s.handleStartDineIn,
		authn.RequireAuth(), authn.RequireCapability(CapSalesOperate))
	v1.PUT("/sales/service-sessions/:id/tables", s.handleSetSessionTables,
		authn.RequireAuth(), authn.RequireCapability(CapSalesOperate))
	v1.PUT("/sales/service-sessions/:id/service-mode", s.handleSetServiceMode,
		authn.RequireAuth(), authn.RequireCapability(CapSalesOperate))
	v1.PUT("/sales/service-sessions/:id/note", s.handleSetOrderNote,
		authn.RequireAuth(), authn.RequireCapability(CapSalesOperate))
	v1.POST("/sales/service-sessions/:id/draft/items", s.handleAddDraftItem,
		authn.RequireAuth(), authn.RequireCapability(CapSalesOperate))
	v1.PATCH("/sales/service-sessions/:id/draft/items/:item_id/quantity", s.handleSetDraftItemQuantity,
		authn.RequireAuth(), authn.RequireCapability(CapSalesOperate))
	v1.PATCH("/sales/service-sessions/:id/draft/items/:item_id/size", s.handleSetDraftItemSize,
		authn.RequireAuth(), authn.RequireCapability(CapSalesOperate))
	v1.PATCH("/sales/service-sessions/:id/draft/items/:item_id/preparation-note", s.handleSetDraftItemNote,
		authn.RequireAuth(), authn.RequireCapability(CapSalesOperate))
	v1.PATCH("/sales/service-sessions/:id/draft/items/:item_id/modifiers", s.handleSetDraftItemModifiers,
		authn.RequireAuth(), authn.RequireCapability(CapSalesOperate))
	v1.DELETE("/sales/service-sessions/:id/draft/items/:item_id", s.handleRemoveDraftItem,
		authn.RequireAuth(), authn.RequireCapability(CapSalesOperate))
	v1.PUT("/sales/service-sessions/:id/draft/items/:item_id/discount", s.handleSetDraftItemDiscount,
		authn.RequireAuth(), authn.RequireCapability(CapSalesOperate))
	v1.DELETE("/sales/service-sessions/:id/draft/items/:item_id/discount", s.handleRemoveDraftItemDiscount,
		authn.RequireAuth(), authn.RequireCapability(CapSalesOperate))
	v1.PUT("/sales/service-sessions/:id/draft/discount", s.handleSetDraftBillDiscount,
		authn.RequireAuth(), authn.RequireCapability(CapSalesOperate))
	v1.DELETE("/sales/service-sessions/:id/draft/discount", s.handleRemoveDraftBillDiscount,
		authn.RequireAuth(), authn.RequireCapability(CapSalesOperate))
	v1.PUT("/sales/service-sessions/:id/committed-items/:committed_item_id/discount", s.handleSetCommittedItemDiscount,
		authn.RequireAuth(), authn.RequireCapability(CapSalesOperate))
	v1.DELETE("/sales/service-sessions/:id/committed-items/:committed_item_id/discount", s.handleRemoveCommittedItemDiscount,
		authn.RequireAuth(), authn.RequireCapability(CapSalesOperate))
	v1.POST("/sales/service-sessions/:id/draft/commit", s.handleCommitDraft,
		authn.RequireAuth(), authn.RequireCapability(CapSalesOperate))
	v1.POST("/sales/service-sessions/:id/draft", s.handleStartNewDraft,
		authn.RequireAuth(), authn.RequireCapability(CapSalesOperate))
	v1.POST("/sales/service-sessions/:id/draft/clear", s.handleClearDraft,
		authn.RequireAuth(), authn.RequireCapability(CapSalesOperate))
	v1.PUT("/sales/service-sessions/:id/draft/check-target", s.handleSetCheckTarget,
		authn.RequireAuth(), authn.RequireCapability(CapSalesOperate))
	v1.POST("/sales/service-sessions/:id/submit", s.handleSubmitOrder,
		authn.RequireAuth(), authn.RequireCapability(CapSalesOperate))
	v1.POST("/sales/service-sessions/:id/close", s.handleCloseSession,
		authn.RequireAuth(), authn.RequireCapability(CapSalesOperate))
	v1.POST("/sales/service-sessions/:id/cancel-awaiting-submission", s.handleCancelAwaitingSubmission,
		authn.RequireAuth(), authn.RequireCapability(CapSalesOperate))
	v1.POST("/sales/service-sessions/:id/withdraw-round", s.handleWithdrawRound,
		authn.RequireAuth(), authn.RequireCapability(CapSalesOperate))
	v1.POST("/sales/service-sessions/:id/abandon", s.handleAbandonCheckout,
		authn.RequireAuth(), authn.RequireCapability(CapSalesOperate))
	v1.POST("/sales/service-sessions/:id/merge", s.handleMergeServiceSessions,
		authn.RequireAuth(), authn.RequireCapability(CapSalesOperate))
	// The static list route is registered before the /:id route so a literal
	// segment is never shadowed by the parameter route.
	v1.GET("/sales/completed-sales", s.handleListCompletedSales,
		authn.RequireAuth(), authn.RequireCapability(CapSalesOperate))
	v1.GET("/sales/completed-sales/:id", s.handleGetCompletedSale,
		authn.RequireAuth(), authn.RequireCapability(CapSalesOperate))
	v1.GET("/sales/service-sessions/:id/completed-sale", s.handleGetCompletedSaleBySession,
		authn.RequireAuth(), authn.RequireCapability(CapSalesOperate))
	// The flat merge route is registered before the /sales/checks/:check_id
	// routes so a literal segment is never shadowed by the parameter route.
	v1.POST("/sales/checks/merge", s.handleMergeChecks,
		authn.RequireAuth(), authn.RequireCapability(CapSalesOperate))
	v1.POST("/sales/checks/:check_id/payments/cash", s.handlePayCash,
		authn.RequireAuth(), authn.RequireCapability(CapSalesOperate))
	v1.POST("/sales/checks/:check_id/payments/manual-qr", s.handlePayManualQR,
		authn.RequireAuth(), authn.RequireCapability(CapSalesOperate))
	v1.POST("/sales/checks/:check_id/split", s.handleSplitCheck,
		authn.RequireAuth(), authn.RequireCapability(CapSalesOperate))
	v1.PUT("/sales/checks/:check_id/discount", s.handleSetCheckDiscount,
		authn.RequireAuth(), authn.RequireCapability(CapSalesOperate))
	v1.DELETE("/sales/checks/:check_id/discount", s.handleRemoveCheckDiscount,
		authn.RequireAuth(), authn.RequireCapability(CapSalesOperate))
	v1.POST("/sales/wastes/:waste_id/comp", s.handleCompWaste,
		authn.RequireAuth(), authn.RequireCapability(CapSalesOperate))
	v1.POST("/sales/refunds", s.handleRecordRefund,
		authn.RequireAuth(), authn.RequireCapability(CapSalesOperate))
	v1.POST("/sales/refunds/:refund_id/confirm", s.handleConfirmManualQRRefund,
		authn.RequireAuth(), authn.RequireCapability(CapSalesOperate))
	v1.POST("/sales/payments/:payment_id/void", s.handleVoidPayment,
		authn.RequireAuth(), authn.RequireCapability(CapSalesOperate))
}
