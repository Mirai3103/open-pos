package sales

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/checkledger"
	"github.com/Mirai3103/open-pos/apps/server/internal/discount"
	"github.com/Mirai3103/open-pos/apps/server/internal/orderability"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
)

// EffectiveGroup is one Modifier Group that applies to a Menu Item, with the
// selection rules Commit enforces. Draft validation deliberately ignores
// these counts: a draft is a proposal and tolerates incompleteness. Commit is
// where completeness matters, because it is where price is fixed.
type EffectiveGroup struct {
	GroupID       uuid.UUID
	GroupName     string
	MinSelections int32
	MaxSelections int32
	Retired       bool
}

// SelectedOption is one Modifier Option chosen on a draft item.
type SelectedOption struct {
	GroupID      uuid.UUID
	GroupName    string
	OptionID     uuid.UUID
	OptionName   string
	SurchargeVND int64
	Available    bool
	Retired      bool
	GroupRetired bool
}

// CommitSize is the Size a draft item selected, as it stands now.
type CommitSize struct {
	ID         uuid.UUID
	MenuItemID uuid.UUID
	Name       string
	PriceVND   int64
	Available  bool
	Retired    bool
}

// CommitCandidate is one draft item with everything Commit revalidates it
// against, loaded and locked by the handler.
//
// ItemPriceVND is nil exactly when the Menu Item is priced through its Sizes.
type CommitCandidate struct {
	DraftItemID       uuid.UUID
	MenuItemID        uuid.UUID
	ItemName          string
	CategoryID        uuid.UUID
	CategoryName      string
	StationName       *string
	SkipKitchenTicket bool
	PrintLabel        bool
	Quantity          int32
	ItemPriceVND      *int64
	PreparationNote   *string
	SizeID            *uuid.UUID
	Size              *CommitSize
	EffectiveGroups   []EffectiveGroup
	Selected          []SelectedOption
}

// ItemSnapshot is the immutable commercial record Commit persists.
type ItemSnapshot struct {
	SourceDraftItemID uuid.UUID
	MenuItemID        uuid.UUID
	CategoryID        uuid.UUID
	CategoryName      string
	StationName       *string
	SkipKitchenTicket bool
	PrintLabel        bool
	ItemName          string
	SizeName          *string
	Quantity          int32
	UnitPriceVND      int64
	TotalVND          int64
	PreparationNote   *string
	Modifiers         []CommittedModifierResponse
}

// BuildSnapshot revalidates one draft item and freezes it into a snapshot.
//
// The rule order is load-bearing and reproduces the canonical source: within
// each pair, retirement is reported before unavailability, because retirement
// is permanent and must not tell staff to try again later. Every error names
// the offending item, since a cashier told only that "an item is unavailable"
// cannot act on it.
//
// The order_draft_item_modifier_options primary key on (draft item, option)
// makes a duplicate option unrepresentable.
func BuildSnapshot(c CommitCandidate) (ItemSnapshot, error) {
	var zero ItemSnapshot

	item := orderability.Item{
		ID:        c.MenuItemID,
		Available: true, // loadCommitCandidates has already refused retired and unavailable items across the whole draft.
		PriceVND:  c.ItemPriceVND,
	}

	groups := make([]orderability.Group, 0, len(c.EffectiveGroups))
	for _, g := range c.EffectiveGroups {
		groups = append(groups, orderability.Group{
			ID:            g.GroupID,
			MinSelections: g.MinSelections,
			MaxSelections: g.MaxSelections,
			Retired:       g.Retired,
		})
	}

	var selSize *orderability.Size
	if c.Size != nil {
		selSize = &orderability.Size{
			ID:        c.Size.ID,
			ItemID:    c.Size.MenuItemID,
			PriceVND:  c.Size.PriceVND,
			Available: c.Size.Available,
			Retired:   c.Size.Retired,
		}
	}

	optionIDs := make([]uuid.UUID, 0, len(c.Selected))
	options := make([]orderability.Option, 0, len(c.Selected))
	for _, opt := range c.Selected {
		optionIDs = append(optionIDs, opt.OptionID)
		options = append(options, orderability.Option{
			ID:           opt.OptionID,
			GroupID:      opt.GroupID,
			SurchargeVND: opt.SurchargeVND,
			Available:    opt.Available,
			Retired:      opt.Retired || opt.GroupRetired,
		})
	}

	unitPriceVND, refusal := orderability.Select(item, groups, orderability.Selection{
		SizeID:    c.SizeID,
		Size:      selSize,
		OptionIDs: optionIDs,
		Options:   options,
	})
	if refusal != nil {
		return zero, commitSelectionError(*refusal, c.ItemName)
	}

	var sizeName *string
	if c.ItemPriceVND == nil && c.Size != nil {
		name := c.Size.Name
		sizeName = &name
	}

	modifiers := make([]CommittedModifierResponse, 0, len(c.Selected))
	for _, opt := range c.Selected {
		modifiers = append(modifiers, CommittedModifierResponse{
			GroupID:      opt.GroupID,
			GroupName:    opt.GroupName,
			OptionID:     opt.OptionID,
			OptionName:   opt.OptionName,
			SurchargeVND: opt.SurchargeVND,
		})
	}

	totalVND, err := LineTotal(c.Quantity, unitPriceVND)
	if err != nil {
		return zero, err
	}

	return ItemSnapshot{
		SourceDraftItemID: c.DraftItemID,
		MenuItemID:        c.MenuItemID,
		CategoryID:        c.CategoryID,
		CategoryName:      c.CategoryName,
		StationName:       c.StationName,
		SkipKitchenTicket: c.SkipKitchenTicket,
		PrintLabel:        c.PrintLabel,
		ItemName:          c.ItemName,
		SizeName:          sizeName,
		Quantity:          c.Quantity,
		UnitPriceVND:      unitPriceVND,
		TotalVND:          totalVND,
		PreparationNote:   c.PreparationNote,
		Modifiers:         modifiers,
	}, nil
}

// commitSelectionError translates an orderability refusal into Commit's own
// sentinel errors. Clients only receive the sentinel text; the item name is
// for logs.
func commitSelectionError(refusal orderability.Refusal, itemName string) error {
	var sentinel error
	switch refusal.Reason {
	case orderability.ReasonSizeRequired:
		sentinel = ErrCommitSizeRequired
	case orderability.ReasonSizeNotAccepted, orderability.ReasonSizeInvalid:
		sentinel = ErrCommitSizeInvalid
	case orderability.ReasonSizeRetired:
		sentinel = ErrCommitSizeRetired
	case orderability.ReasonSizeUnavailable:
		sentinel = ErrCommitSizeUnavailable
	case orderability.ReasonOptionUnknown, orderability.ReasonOptionDuplicate, orderability.ReasonOptionNotOffered:
		sentinel = ErrCommitModifierOptionInvalid
	case orderability.ReasonOptionRetired:
		sentinel = ErrCommitModifierOptionRetired
	case orderability.ReasonOptionUnavailable:
		sentinel = ErrCommitModifierOptionUnavailable
	case orderability.ReasonGroupRetired:
		sentinel = ErrCommitModifierGroupRetired
	case orderability.ReasonGroupCount:
		sentinel = ErrCommitModifierGroupInvalid
	case orderability.ReasonPriceOutOfRange:
		sentinel = ErrCheckChargeOutOfRange
	default:
		return fmt.Errorf("unexpected selection refusal %s on %s", refusal.Reason, itemName)
	}
	return fmt.Errorf("%w: %s", sentinel, itemName)
}

type commitFingerprint struct {
	ServiceSessionID uuid.UUID `json:"service_session_id"`
	ConfirmZero      bool      `json:"confirm_zero,omitempty"`
}

type commitAudit struct {
	ServiceSessionID   uuid.UUID `json:"service_session_id"`
	OrderDraftID       uuid.UUID `json:"order_draft_id"`
	CheckID            uuid.UUID `json:"check_id"`
	CommittedAmountVND int64     `json:"committed_amount_vnd"`
	CommittedItemCount int       `json:"committed_item_count"`
	// DiscountVND and CheckChargeVND are the target Check's totals after Commit.
	DiscountVND    int64 `json:"discount_vnd"`
	CheckChargeVND int64 `json:"check_charge_vnd"`
}

// CommitOrderDraftHandler fixes an Order Draft's prices into a Check.
type CommitOrderDraftHandler struct{ runner *Runner }

// NewCommitOrderDraftHandler creates a new CommitOrderDraftHandler.
func NewCommitOrderDraftHandler(runner *Runner) *CommitOrderDraftHandler {
	return &CommitOrderDraftHandler{runner: runner}
}

// Handle revalidates the draft, freezes its items, and charges a Check.
//
// Any failure aborts the whole Commit: there is no partial commit, and the
// draft stays EDITABLE and editable so staff can fix what was rejected.
func (h *CommitOrderDraftHandler) Handle(ctx context.Context, actor Actor,
	cmd CommitOrderDraftCommand,
) (int, ServiceSessionResponse, error) {
	spec := MutationSpec{
		RequestID: cmd.RequestID,
		Operation: OpCommitOrderDraft,
		Fingerprint: commitFingerprint{
			ServiceSessionID: cmd.ServiceSessionID,
			ConfirmZero:      cmd.ConfirmZero,
		},
		Required: []string{CapSalesOperate},
	}

	return ExecuteMutation(ctx, h.runner, actor, spec,
		func(mc MutationContext) (int, ServiceSessionResponse, AuditRecord, error) {
			result, audit, err := applyCommitOrderDraft(ctx, mc.Queries, actor, cmd.ServiceSessionID, cmd.ConfirmZero)
			if err != nil {
				return 0, ServiceSessionResponse{}, AuditRecord{}, err
			}
			return 200, result, audit, nil
		})
}

// applyCommitOrderDraft is the Commit mutation body. It locks the editable
// draft, freezes every item into a priced snapshot, and charges the total to
// the draft's target Check.
func applyCommitOrderDraft(ctx context.Context, q *sqlc.Queries, actor Actor,
	sessionID uuid.UUID, confirmZero bool,
) (
	ServiceSessionResponse, AuditRecord, error,
) {
	var zero ServiceSessionResponse
	details, err := commitOrderDraftCore(ctx, q, actor, sessionID, nil, confirmZero)
	if err != nil {
		return zero, AuditRecord{}, err
	}

	result, err := LoadServiceSession(ctx, q, sessionID)
	if err != nil {
		return zero, AuditRecord{}, err
	}
	return result, AuditRecord{
		EventType: EventOrderDraftCommitted,
		Details:   details,
	}, nil
}

// commitOrderDraftCore locks the editable draft, freezes every item into a
// priced snapshot, charges the target Check after Promotions and manual
// discounts, and marks the draft COMMITTED. eligibleAt is the moment ITEM
// Promotions judge the items at, and the opening time of a Check created here;
// nil means commit time. A Check left with nothing to pay settles here; if a
// manual discount brought it to zero, confirmZero must be true. Both
// CommitOrderDraftHandler and AcceptGuestOrderRound use it so catalog
// validation and pricing never drift apart.
func commitOrderDraftCore(ctx context.Context, q *sqlc.Queries, actor Actor,
	sessionID uuid.UUID, eligibleAt *time.Time, confirmZero bool,
) (
	commitAudit, error,
) {
	var zero commitAudit
	draft, err := lockEditableDraft(ctx, q, sessionID)
	if err != nil {
		return zero, err
	}

	candidates, err := loadCommitCandidates(ctx, q, draft.OrderDraftID)
	if err != nil {
		return zero, err
	}

	lineManuals, err := q.ListDraftItemManualDiscountsByDraftIDs(ctx, []uuid.UUID{draft.OrderDraftID})
	if err != nil {
		return zero, fmt.Errorf("load draft item manual discounts: %w", err)
	}
	var draftBill *sqlc.GetDraftBillManualDiscountRow
	if row, err := q.GetDraftBillManualDiscount(ctx, draft.OrderDraftID); err == nil {
		draftBill = &row
	} else if !errors.Is(err, sql.ErrNoRows) {
		return zero, fmt.Errorf("load draft bill manual discount: %w", err)
	}

	committedAt := time.Now()
	eligible := committedAt
	if eligibleAt != nil {
		eligible = *eligibleAt
	}
	snapshots, committedAmountVND, err := buildCommitSnapshots(candidates)
	if err != nil {
		return zero, err
	}

	target, err := q.GetOrderDraftCheckTarget(ctx, draft.OrderDraftID)
	if err != nil {
		return zero, fmt.Errorf("load draft check target: %w", err)
	}
	checkID, err := resolveTargetCheck(ctx, q, sessionID, target,
		committedAt, eligible)
	if err != nil {
		return zero, err
	}
	check, err := checkledger.Open(ctx, q, checkID)
	if err != nil {
		return zero, err
	}
	if draftBill != nil {
		if check.DiscountsLocked() {
			return zero, fmt.Errorf("%w: check %s is locked", ErrDraftDiscountConflict, checkID)
		}
		existingBills, err := discount.CheckManual(ctx, q, checkID)
		if err != nil {
			return zero, err
		}
		if len(existingBills) > 0 {
			return zero, fmt.Errorf("%w: check %s already has a manual bill discount", ErrDraftDiscountConflict, checkID)
		}
	}
	// Refuses a total that would overflow before anything is written.
	if _, err := AddCharge(check.Financials().ChargeVND, committedAmountVND); err != nil {
		return zero, err
	}

	allocationIDs, committedByDraftItem, err := persistSnapshots(ctx, q, draft.OrderDraftID, checkID,
		snapshots, committedAt, eligible)
	if err != nil {
		return zero, err
	}
	for _, m := range lineManuals {
		committedItemID, ok := committedByDraftItem[m.DraftItemID.UUID]
		if !ok {
			continue
		}
		if err := checkledger.AttachNewLineDiscount(ctx, q, committedItemID,
			checkledger.ManualInput{
				Kind:   m.Kind,
				Value:  m.Value,
				Reason: m.Reason,
			},
			checkledger.Evidence{
				StaffID:         m.StaffIdentityID,
				AccessSessionID: m.StaffAccessSessionID,
				At:              m.CreatedAt,
			}); err != nil {
			return zero, err
		}
	}
	if draftBill != nil {
		if err := checkledger.AttachNewBillDiscount(ctx, q, checkID,
			checkledger.ManualInput{
				Kind:   draftBill.Kind,
				Value:  draftBill.Value,
				Reason: draftBill.Reason,
			},
			checkledger.Evidence{
				StaffID:         draftBill.StaffIdentityID,
				AccessSessionID: draftBill.StaffAccessSessionID,
				At:              draftBill.CreatedAt,
			}); err != nil {
			return zero, err
		}
	}
	if err := check.AddLines(ctx, allocationIDs); err != nil {
		return zero, err
	}
	if check.Financials().ChargeVND == 0 && !confirmZero {
		discRows, err := q.ListCheckDiscountsByCheckIDs(ctx, []uuid.UUID{checkID})
		if err != nil {
			return zero, fmt.Errorf("load check discounts for zero confirmation: %w", err)
		}
		for _, row := range discRows {
			if row.Source == "MANUAL" && row.AmountVnd > 0 {
				return zero, fmt.Errorf("%w: check %s", ErrDiscountZeroUnconfirmed, checkID)
			}
		}
	}
	if err := settleCommittedCheck(ctx, q, actor, check, committedAt); err != nil {
		return zero, err
	}
	if err := q.DeleteDraftItemManualDiscountsByDraftID(ctx, draft.OrderDraftID); err != nil {
		return zero, fmt.Errorf("delete draft item manual discounts: %w", err)
	}
	if err := q.DeleteDraftBillManualDiscount(ctx, draft.OrderDraftID); err != nil {
		return zero, fmt.Errorf("delete draft bill manual discount: %w", err)
	}
	if err := q.MarkOrderDraftCommitted(ctx, draft.OrderDraftID); err != nil {
		return zero, fmt.Errorf("mark draft committed: %w", err)
	}

	financials := check.Financials()
	return commitAudit{
		ServiceSessionID:   sessionID,
		OrderDraftID:       draft.OrderDraftID,
		CheckID:            checkID,
		CommittedAmountVND: committedAmountVND,
		CommittedItemCount: len(snapshots),
		DiscountVND:        financials.DiscountVND,
		CheckChargeVND:     financials.ChargeVND,
	}, nil
}

// buildCommitSnapshots freezes every candidate into its priced snapshot and
// returns the snapshots with their total.
func buildCommitSnapshots(candidates []CommitCandidate) ([]ItemSnapshot, int64, error) {
	snapshots := make([]ItemSnapshot, 0, len(candidates))
	var committedAmountVND int64
	for _, candidate := range candidates {
		snapshot, err := BuildSnapshot(candidate)
		if err != nil {
			return nil, 0, err
		}
		committedAmountVND, err = AddCharge(committedAmountVND, snapshot.TotalVND)
		if err != nil {
			return nil, 0, err
		}
		snapshots = append(snapshots, snapshot)
	}
	return snapshots, committedAmountVND, nil
}

// loadCommitCandidates reads and locks everything Commit revalidates against.
//
// Lock order is Sales rows before Catalog rows, as every draft command takes
// them. The draft items are locked FOR UPDATE by the query; the Catalog rows
// are locked FOR SHARE, which blocks internal/catalog's FOR UPDATE mutations
// without serializing two concurrent Commits that share a menu item. See
// ADR-015.
func loadCommitCandidates(ctx context.Context, q *sqlc.Queries, draftID uuid.UUID) (
	[]CommitCandidate, error,
) {
	itemRows, err := q.LockDraftItemsForCommit(ctx, draftID)
	if err != nil {
		return nil, fmt.Errorf("lock draft items for commit: %w", err)
	}
	if len(itemRows) == 0 {
		return nil, fmt.Errorf("%w: draft %s", ErrEmptyDraft, draftID)
	}

	if err := assertCommitMenuItemsSellable(itemRows); err != nil {
		return nil, err
	}

	draftItemIDs := make([]uuid.UUID, 0, len(itemRows))
	menuItemIDs := make([]uuid.UUID, 0, len(itemRows))
	sizeIDs := make([]uuid.UUID, 0, len(itemRows))
	for _, row := range itemRows {
		draftItemIDs = append(draftItemIDs, row.ID)
		menuItemIDs = append(menuItemIDs, row.MenuItemID)
		if row.SizeID.Valid {
			sizeIDs = append(sizeIDs, row.SizeID.UUID)
		}
	}

	sizes, err := loadCommitSizes(ctx, q, sizeIDs)
	if err != nil {
		return nil, err
	}
	groups, err := loadEffectiveGroups(ctx, q, menuItemIDs)
	if err != nil {
		return nil, err
	}
	selected, err := loadSelectedOptions(ctx, q, draftItemIDs)
	if err != nil {
		return nil, err
	}

	out := make([]CommitCandidate, 0, len(itemRows))
	for _, row := range itemRows {
		candidate := CommitCandidate{
			DraftItemID:       row.ID,
			MenuItemID:        row.MenuItemID,
			ItemName:          row.ItemName,
			CategoryID:        row.CategoryID,
			CategoryName:      row.CategoryName,
			StationName:       nullStringPtr(row.StationName),
			SkipKitchenTicket: row.SkipKitchenTicket,
			PrintLabel:        row.PrintLabel,
			Quantity:          row.Quantity,
			PreparationNote:   nullStringPtr(row.PreparationNote),
			EffectiveGroups:   groups[row.MenuItemID],
			Selected:          selected[row.ID],
		}
		if row.ItemPriceVnd.Valid {
			price := row.ItemPriceVnd.Int64
			candidate.ItemPriceVND = &price
		}
		if row.SizeID.Valid {
			sizeID := row.SizeID.UUID
			candidate.SizeID = &sizeID
			if size, ok := sizes[sizeID]; ok {
				candidate.Size = &size
			}
		}
		out = append(out, candidate)
	}
	return out, nil
}

// assertCommitMenuItemsSellable runs the whole-draft Menu Item checks.
//
// Whole-draft checks run before any per-item rule, and retirement is reported
// before unavailability across the entire draft. The precedence is observable
// — a draft holding one of each reports the retired item regardless of draft
// order — so it is reproduced rather than tidied into per-item ordering.
func assertCommitMenuItemsSellable(itemRows []sqlc.LockDraftItemsForCommitRow) error {
	// sqlc types the query's `(retired_at IS NOT NULL)` expression as
	// interface{}; see sqlBool. The flags are converted up front so the two
	// whole-draft passes below stay boolean-straight.
	itemRetired := make([]bool, len(itemRows))
	for i, row := range itemRows {
		retired, err := sqlBool(row.ItemRetired, "menu item retirement")
		if err != nil {
			return err
		}
		itemRetired[i] = retired
	}

	for i, row := range itemRows {
		if itemRetired[i] {
			return fmt.Errorf("%w: %s", ErrCommitMenuItemRetired, row.ItemName)
		}
	}
	for _, row := range itemRows {
		if !row.ItemAvailable {
			return fmt.Errorf("%w: %s", ErrCommitMenuItemUnavailable, row.ItemName)
		}
	}
	return nil
}

func loadCommitSizes(ctx context.Context, q *sqlc.Queries, sizeIDs []uuid.UUID) (
	map[uuid.UUID]CommitSize, error,
) {
	out := make(map[uuid.UUID]CommitSize, len(sizeIDs))
	if len(sizeIDs) == 0 {
		return out, nil
	}
	rows, err := q.LockMenuItemSizesForCommit(ctx, sizeIDs)
	if err != nil {
		return nil, fmt.Errorf("lock menu item sizes for commit: %w", err)
	}
	for _, row := range rows {
		retired, err := sqlBool(row.SizeRetired, "size retirement")
		if err != nil {
			return nil, err
		}
		out[row.ID] = CommitSize{
			ID:         row.ID,
			MenuItemID: row.MenuItemID,
			Name:       row.Name,
			PriceVND:   row.PriceVnd,
			Available:  row.Available,
			Retired:    retired,
		}
	}
	return out, nil
}

func loadEffectiveGroups(ctx context.Context, q *sqlc.Queries, menuItemIDs []uuid.UUID) (
	map[uuid.UUID][]EffectiveGroup, error,
) {
	rows, err := q.ListEffectiveModifierGroupsForCommit(ctx, menuItemIDs)
	if err != nil {
		return nil, fmt.Errorf("resolve effective modifier groups: %w", err)
	}
	out := make(map[uuid.UUID][]EffectiveGroup, len(menuItemIDs))
	for _, row := range rows {
		retired, err := sqlBool(row.GroupRetired, "modifier group retirement")
		if err != nil {
			return nil, err
		}
		out[row.MenuItemID] = append(out[row.MenuItemID], EffectiveGroup{
			GroupID:       row.ModifierGroupID,
			GroupName:     row.GroupName,
			MinSelections: row.MinSelections,
			MaxSelections: row.MaxSelections,
			Retired:       retired,
		})
	}
	return out, nil
}

func loadSelectedOptions(ctx context.Context, q *sqlc.Queries, draftItemIDs []uuid.UUID) (
	map[uuid.UUID][]SelectedOption, error,
) {
	rows, err := q.ListDraftItemOptionsForCommit(ctx, draftItemIDs)
	if err != nil {
		return nil, fmt.Errorf("load selected modifier options: %w", err)
	}
	out := make(map[uuid.UUID][]SelectedOption, len(draftItemIDs))
	for _, row := range rows {
		optionRetired, err := sqlBool(row.OptionRetired, "modifier option retirement")
		if err != nil {
			return nil, err
		}
		groupRetired, err := sqlBool(row.GroupRetired, "modifier group retirement")
		if err != nil {
			return nil, err
		}
		out[row.OrderDraftItemID] = append(out[row.OrderDraftItemID], SelectedOption{
			GroupID:      row.GroupID,
			GroupName:    row.GroupName,
			OptionID:     row.OptionID,
			OptionName:   row.OptionName,
			SurchargeVND: row.SurchargeVnd,
			Available:    row.Available,
			Retired:      optionRetired,
			GroupRetired: groupRetired,
		})
	}
	return out, nil
}

// persistSnapshots writes the Committed Items, their frozen modifiers, and one
// full-quantity Charge Allocation each. It returns the new allocations' ids
// and the map from source draft item id to inserted committed item id.
func persistSnapshots(ctx context.Context, q *sqlc.Queries, draftID, checkID uuid.UUID,
	snapshots []ItemSnapshot, committedAt, eligibleAt time.Time,
) ([]uuid.UUID, map[uuid.UUID]uuid.UUID, error) {
	allocationIDs := make([]uuid.UUID, 0, len(snapshots))
	committedByDraftItem := make(map[uuid.UUID]uuid.UUID, len(snapshots))
	for _, snapshot := range snapshots {
		itemID, err := q.InsertCommittedItem(ctx, sqlc.InsertCommittedItemParams{
			OrderDraftID:      draftID,
			SourceDraftItemID: snapshot.SourceDraftItemID,
			MenuItemID:        snapshot.MenuItemID,
			CategoryName:      snapshot.CategoryName,
			ItemName:          snapshot.ItemName,
			SizeName:          nullString(snapshot.SizeName),
			Quantity:          snapshot.Quantity,
			UnitPriceVnd:      snapshot.UnitPriceVND,
			TotalVnd:          snapshot.TotalVND,
			PreparationNote:   nullString(snapshot.PreparationNote),
			CommittedAt:       committedAt,
			StationName:       nullString(snapshot.StationName),
			SkipKitchenTicket: snapshot.SkipKitchenTicket,
			PrintLabel:        snapshot.PrintLabel,
			MenuCategoryID: uuid.NullUUID{
				UUID: snapshot.CategoryID, Valid: true,
			},
			PromotionEligibleAt: eligibleAt,
		})
		if err != nil {
			return nil, nil, fmt.Errorf("insert committed item: %w", err)
		}
		committedByDraftItem[snapshot.SourceDraftItemID] = itemID

		for _, modifier := range snapshot.Modifiers {
			if err := q.InsertCommittedItemModifierOption(ctx,
				sqlc.InsertCommittedItemModifierOptionParams{
					CommittedItemID:    itemID,
					ModifierGroupID:    modifier.GroupID,
					ModifierGroupName:  modifier.GroupName,
					ModifierOptionID:   modifier.OptionID,
					ModifierOptionName: modifier.OptionName,
					SurchargeVnd:       modifier.SurchargeVND,
				}); err != nil {
				return nil, nil, fmt.Errorf("insert committed item modifier option: %w", err)
			}
		}

		// Commit always allocates the full committed quantity to one Check.
		// Split is what makes a partial allocation possible.
		allocationID, err := q.InsertChargeAllocation(ctx, sqlc.InsertChargeAllocationParams{
			CommittedItemID: itemID,
			CheckID:         checkID,
			Quantity:        snapshot.Quantity,
			CreatedAt:       committedAt,
		})
		if err != nil {
			return nil, nil, fmt.Errorf("insert charge allocation: %w", err)
		}
		allocationIDs = append(allocationIDs, allocationID)
	}
	return allocationIDs, committedByDraftItem, nil
}

// sqlBool converts one of sqlc's `(retired_at IS NOT NULL)` expression fields
// to a bool. sqlc cannot infer the boolean type of those expressions for the
// database/sql engine, so the generated fields are interface{}; pgx scans
// PostgreSQL booleans into bool. The conversion fails closed, as
// catalog_resolution.go's identical handling does, rather than silently
// treating a retired row as active.
func sqlBool(v any, what string) (bool, error) {
	b, ok := v.(bool)
	if !ok {
		return false, fmt.Errorf("scan %s flag: unexpected type %T", what, v)
	}
	return b, nil
}

// nullString converts an optional string to the nullable text type the
// generated queries write.
func nullString(v *string) sql.NullString {
	if v == nil {
		return sql.NullString{}
	}
	return sql.NullString{String: *v, Valid: true}
}

// resolveTargetCheck returns the Check the Commit's charges join, creating one
// when needed.
//
// CURRENT_UNPAID reuses the Session's most recent OPEN Check; NEW_CHECK always
// opens one. The name is canonical; the state = 'OPEN' filter is what gives
// "unpaid" its meaning, skipping settled Checks and reusing only one still
// awaiting money.
func resolveTargetCheck(ctx context.Context, q *sqlc.Queries, sessionID uuid.UUID,
	target string, at, evaluatedAt time.Time,
) (uuid.UUID, error) {
	switch target {
	case CheckTargetCurrentUnpaid:
		existing, err := q.LockCurrentOpenCheck(ctx, sessionID)
		if err == nil {
			return existing.ID, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return uuid.Nil, fmt.Errorf("lock current open check: %w", err)
		}
	case CheckTargetNewCheck:
		// Falls through to the insert below.
	default:
		return uuid.Nil, fmt.Errorf("%w: %s", ErrInvalidCheckTarget, target)
	}

	created, err := insertCheckWithReference(ctx, q, sessionID, at, evaluatedAt)
	if err != nil {
		return uuid.Nil, fmt.Errorf("insert check: %w", err)
	}
	return created.ID, nil
}
