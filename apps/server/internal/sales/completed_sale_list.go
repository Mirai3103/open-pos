package sales

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/response"
	"github.com/google/uuid"
)

// Completed Sales list (spec 09a §4): a read-only, keyset-paged history over
// Completed Sales. A caller holding audit.inspect (a Manager) reads every sale
// in the requested window; a caller without it is a Cashier, restricted in SQL
// to the active Sales Shift.
const (
	// MaxCompletedSaleWindow is the largest [completed_from, completed_to)
	// span one list request may cover (spec 09a §4.1: at most 31 days).
	MaxCompletedSaleWindow = 31 * 24 * time.Hour

	// DefaultCompletedSaleLimit is the page size when the request carries no
	// limit (spec 09a §4.1).
	DefaultCompletedSaleLimit = 50

	// MaxCompletedSaleLimit caps one page (spec 09a §4.1).
	MaxCompletedSaleLimit = 100

	// CompletedSaleScopeAll is the Manager scope: the window applies as given.
	CompletedSaleScopeAll = "ALL"

	// CompletedSaleScopeCurrentShift is the Cashier scope: results are
	// restricted to the active Sales Shift, and no active Shift yields an
	// empty page.
	CompletedSaleScopeCurrentShift = "CURRENT_SHIFT"
)

// ListCompletedSalesQuery is one Completed Sales list request as the HTTP
// boundary parsed it. The window pointers are optional for a Cashier and
// required for a Manager; a bare Query is normalized by the handler.
type ListCompletedSalesQuery struct {
	CompletedFrom *time.Time
	CompletedTo   *time.Time
	Query         string
	Method        string
	CompletedBy   *uuid.UUID
	Limit         int
	Cursor        string
}

// ListCompletedSalesHandler pages through Completed Sales.
type ListCompletedSalesHandler struct{ runner *Runner }

// NewListCompletedSalesHandler creates a new ListCompletedSalesHandler.
func NewListCompletedSalesHandler(runner *Runner) *ListCompletedSalesHandler {
	return &ListCompletedSalesHandler{runner: runner}
}

// Handle returns one page of Completed Sale summaries ordered by
// (completed_at DESC, id DESC) (spec 09a §4.1, §4.3).
//
// Scope is decided from the capabilities reloaded inside the read transaction
// (ADR-048): a caller holding audit.inspect reads the whole window; a caller
// without it is a Cashier, whose results the SQL restricts to the active Sales
// Shift — never by filtering rows after they are loaded. A Cashier's window is
// optional and narrows further when given; no active Shift returns an empty
// page, not an error. The page reports which scope it was read under.
//
// Pagination is keyset: a full page returns an opaque cursor carrying the last
// row's (completed_at, id) and the filter hash, and the SQL row-value
// comparison matches the descending ORDER BY exactly, so rows sharing one
// completed_at instant are never duplicated or skipped.
//
// The read requires sales.operate and runs in a read-only repeatable-read
// transaction with the current authority reloaded inside it; a refusal is
// audited as "sales.authorization_denied".
func (h *ListCompletedSalesHandler) Handle(ctx context.Context, actor Actor,
	query ListCompletedSalesQuery,
) (CompletedSaleListResponse, error) {
	return command.ExecuteRead(ctx, h.runner, actor,
		command.ReadSpec{
			Operation: OpListCompletedSales,
			Required:  []string{CapSalesOperate},
		},
		func(rc command.ReadContext) (CompletedSaleListResponse, error) {
			scope := CompletedSaleScopeCurrentShift
			if slices.Contains(rc.Capabilities, CapAuditInspect) {
				scope = CompletedSaleScopeAll
			}

			window, err := normalizeCompletedSaleWindow(query, scope)
			if err != nil {
				return CompletedSaleListResponse{}, err
			}
			if query.Method != "" && query.Method != PaymentMethodCash &&
				query.Method != PaymentMethodManualQR {
				return CompletedSaleListResponse{}, fmt.Errorf(
					"%w: method must be %s or %s", response.ErrInvalid,
					PaymentMethodCash, PaymentMethodManualQR)
			}

			limit := query.Limit
			if limit <= 0 {
				limit = DefaultCompletedSaleLimit
			}
			if limit > MaxCompletedSaleLimit {
				limit = MaxCompletedSaleLimit
			}

			normalizedQuery := normalizeCompletedSaleSearch(query.Query)
			filterHash := completedSaleFilterHash(query, scope, normalizedQuery)

			var cursor *completedSaleCursor
			if query.Cursor != "" {
				decoded, err := decodeCompletedSaleCursor(query.Cursor, filterHash)
				if err != nil {
					return CompletedSaleListResponse{}, err
				}
				cursor = &decoded
			}

			params := sqlc.ListCompletedSaleSummariesParams{
				CompletedFrom: window.from,
				CompletedTo:   window.to,
				Query:         sql.NullString{String: normalizedQuery, Valid: normalizedQuery != ""},
				Method:        sql.NullString{String: query.Method, Valid: query.Method != ""},
				RowLimit:      int32(limit), //nolint:gosec // G115: the limit is clamped to [1, 100]
			}
			if query.CompletedBy != nil {
				params.CompletedBy = uuid.NullUUID{UUID: *query.CompletedBy, Valid: true}
			}
			if cursor != nil {
				params.CursorCompletedAt = sql.NullTime{Time: cursor.CompletedAt, Valid: true}
				params.CursorID = uuid.NullUUID{UUID: cursor.ID, Valid: true}
			}

			if scope == CompletedSaleScopeCurrentShift {
				shiftID, err := rc.Queries.GetActiveSalesShiftForSalesRead(ctx)
				if errors.Is(err, sql.ErrNoRows) {
					return CompletedSaleListResponse{
						Scope: scope,
						Items: []CompletedSaleSummaryResponse{},
					}, nil
				}
				if err != nil {
					return CompletedSaleListResponse{},
						fmt.Errorf("load active sales shift: %w", err)
				}
				params.SalesShiftID = uuid.NullUUID{UUID: shiftID, Valid: true}
			}

			rows, err := rc.Queries.ListCompletedSaleSummaries(ctx, params)
			if err != nil {
				return CompletedSaleListResponse{}, fmt.Errorf("list completed sale summaries: %w", err)
			}

			items := make([]CompletedSaleSummaryResponse, 0, len(rows))
			for _, row := range rows {
				items = append(items, projectCompletedSaleSummary(row))
			}

			// A full page may have a successor; the exclusive cursor carries
			// its last row's position and the filter identity.
			nextCursor := ""
			if len(rows) == limit {
				last := rows[len(rows)-1]
				token, err := encodeCompletedSaleCursor(completedSaleCursor{
					Version:     completedSaleCursorVersion,
					CompletedAt: last.CompletedAt,
					ID:          last.ID,
					FilterHash:  filterHash,
				})
				if err != nil {
					return CompletedSaleListResponse{}, err
				}
				nextCursor = token
			}

			return CompletedSaleListResponse{
				Scope:      scope,
				Items:      items,
				NextCursor: nextCursor,
			}, nil
		})
}

// completedSaleWindow is the normalized [from, to) the SQL receives. An absent
// bound is NULL, which the query reads as "unbounded".
type completedSaleWindow struct {
	from sql.NullTime
	to   sql.NullTime
}

// normalizeCompletedSaleWindow validates the half-open list window (spec 09a
// §4.1, §4.2): a Manager must supply it, a Cashier may omit it, a supplied
// window must carry both bounds together, the upper bound may not precede the
// lower one, and the span may not exceed 31 days.
func normalizeCompletedSaleWindow(query ListCompletedSalesQuery, scope string) (
	completedSaleWindow, error,
) {
	var window completedSaleWindow

	if query.CompletedFrom == nil && query.CompletedTo == nil {
		if scope == CompletedSaleScopeAll {
			return window, fmt.Errorf(
				"%w: completed_from and completed_to are required", response.ErrInvalid)
		}
		return window, nil
	}
	if query.CompletedFrom == nil || query.CompletedTo == nil {
		return window, fmt.Errorf(
			"%w: completed_from and completed_to must be given together", response.ErrInvalid)
	}
	if query.CompletedTo.Before(*query.CompletedFrom) {
		return window, fmt.Errorf("%w: completed_to is before completed_from", response.ErrInvalid)
	}
	if query.CompletedTo.Sub(*query.CompletedFrom) > MaxCompletedSaleWindow {
		return window, fmt.Errorf("%w: the completed range spans more than %d days",
			response.ErrInvalid, int(MaxCompletedSaleWindow.Hours()/24))
	}

	window.from = sql.NullTime{Time: *query.CompletedFrom, Valid: true}
	window.to = sql.NullTime{Time: *query.CompletedTo, Valid: true}
	return window, nil
}

// normalizeCompletedSaleSearch normalizes the free-text filter the same way
// the Tables catalog normalizes a Table name — whitespace collapsed, lower-case
// — so a Table match compares like with like. Vietnamese diacritics are folded
// by the SQL itself, on both this value and tables.normalized_name, with one
// shared translate() mapping, so "ban 2" finds "Bàn 2" without the slice
// importing the Tables package or the database carrying an extension. Service
// Numbers are stored upper-case and the SQL compares them case-insensitively
// against this value.
func normalizeCompletedSaleSearch(raw string) string {
	return strings.ToLower(strings.Join(strings.Fields(raw), " "))
}

// projectCompletedSaleSummary builds one row from its joined query row. The
// two collections are never null, so the JSON always carries arrays.
func projectCompletedSaleSummary(row sqlc.ListCompletedSaleSummariesRow) CompletedSaleSummaryResponse {
	tableNames := row.TableNames
	if tableNames == nil {
		tableNames = []string{}
	}
	methods := row.Methods
	if methods == nil {
		methods = []string{}
	}
	return CompletedSaleSummaryResponse{
		ID:               row.ID,
		ServiceSessionID: row.ServiceSessionID,
		SalesShiftID:     row.SalesShiftID,
		ServiceNumber:    row.ServiceNumber,
		ServiceMode:      row.ServiceMode,
		TableNames:       tableNames,
		CompletedAt:      row.CompletedAt,
		CompletedBy: StaffRef{
			ID:          row.CompletedByStaffIdentityID,
			DisplayName: row.CompletedByDisplayName,
		},
		ItemCount:      row.ItemCount,
		ChargeVND:      row.ChargeVnd,
		PaidVND:        row.PaidVnd,
		RefundedVND:    row.RefundedVnd,
		Methods:        methods,
		HasCorrections: row.HasCorrections.Bool,
	}
}
