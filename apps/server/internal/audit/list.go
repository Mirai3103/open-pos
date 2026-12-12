package audit

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/response"
	"github.com/google/uuid"
)

const (
	// MaxAuditWindow is the largest [occurred_from, occurred_to) span one
	// audit request may cover (spec 09a §6.1: at most 31 days).
	MaxAuditWindow = 31 * 24 * time.Hour

	// DefaultAuditLimit is the page size when the request carries no limit.
	DefaultAuditLimit = 50

	// MaxAuditLimit caps one audit page.
	MaxAuditLimit = 100
)

// ListAuditEventsQuery is one audit list request as the HTTP boundary parsed
// it. OccurredFrom/OccurredTo and ServiceSessionID are pointers because both
// the "no window, Session-scoped" and "window, no Session" shapes are legal.
type ListAuditEventsQuery struct {
	OccurredFrom     *time.Time
	OccurredTo       *time.Time
	ActorID          *uuid.UUID
	Areas            []Area
	EventType        string
	ServiceSessionID *uuid.UUID
	Limit            int
	Cursor           string
}

// ListAuditEventsHandler pages through Audit Events.
type ListAuditEventsHandler struct{ runner *Runner }

// NewListAuditEventsHandler creates a new ListAuditEventsHandler.
func NewListAuditEventsHandler(runner *Runner) *ListAuditEventsHandler {
	return &ListAuditEventsHandler{runner: runner}
}

// Handle returns one page of Audit Events ordered by (occurred_at DESC, id
// DESC) inside the request's half-open window (spec 09a §6.1).
//
// The window is required unless a Service Session is given; it may span at
// most 31 days, and its upper bound is exclusive. Areas resolve through the
// hand-kept map to exact event types; a Service Session resolves through the
// session_merges ledger to the session itself plus every session absorbed
// into it, so a merged family is read as one history with no window.
//
// Pagination is keyset: a full page returns an opaque cursor carrying the
// last row's (occurred_at, id) and the filter hash, and the SQL row-value
// comparison matches the descending ORDER BY exactly, so rows sharing one
// occurred_at instant are never duplicated or skipped across a page boundary.
//
// The read runs in a read-only repeatable-read transaction with the current
// authority reloaded inside it (ADR-048); the capability is audit.inspect,
// which only Managers hold, and a refusal is audited as
// "audit.authorization_denied".
func (h *ListAuditEventsHandler) Handle(ctx context.Context, actor Actor,
	query ListAuditEventsQuery,
) (AuditEventPageResponse, error) {
	return ExecuteRead(ctx, h.runner, actor, OpListAuditEvents, CapAuditInspect,
		func(q *sqlc.Queries) (AuditEventPageResponse, error) {
			window, err := normalizeAuditWindow(query)
			if err != nil {
				return AuditEventPageResponse{}, err
			}

			limit := query.Limit
			if limit <= 0 {
				limit = DefaultAuditLimit
			}
			if limit > MaxAuditLimit {
				limit = MaxAuditLimit
			}

			filterHash := auditFilterHash(query)
			var cursor *auditCursor
			if query.Cursor != "" {
				decoded, err := decodeAuditCursor(query.Cursor, filterHash)
				if err != nil {
					return AuditEventPageResponse{}, err
				}
				cursor = &decoded
			}

			eventTypes, matchesNothing := resolveAuditEventTypes(query)
			if matchesNothing {
				// area and event_type were both given and disagree: the
				// intersection is empty, so the page is empty without a query
				// (an empty SQL array means "no restriction", not "no rows").
				return AuditEventPageResponse{Items: []AuditEventResponse{}}, nil
			}

			params := sqlc.ListAuditEventsPageParams{
				OccurredFrom: window.from,
				OccurredTo:   window.to,
				EventTypes:   eventTypes,
				RowLimit:     int32(limit), //nolint:gosec // G115: the limit is clamped to [1, 100]
			}
			if query.ActorID != nil {
				params.ActorID = uuid.NullUUID{UUID: *query.ActorID, Valid: true}
			}
			if query.ServiceSessionID != nil {
				sessionIDs, err := q.ListMergedSessionIDs(ctx, *query.ServiceSessionID)
				if err != nil {
					return AuditEventPageResponse{}, fmt.Errorf("resolve merged service sessions: %w", err)
				}
				params.ServiceSessionIds = sessionIDs
			}
			if cursor != nil {
				params.CursorOccurredAt = sql.NullTime{Time: cursor.OccurredAt, Valid: true}
				params.CursorID = uuid.NullUUID{UUID: cursor.ID, Valid: true}
			}

			rows, err := q.ListAuditEventsPage(ctx, params)
			if err != nil {
				return AuditEventPageResponse{}, fmt.Errorf("list audit events: %w", err)
			}

			items := make([]AuditEventResponse, 0, len(rows))
			for _, row := range rows {
				items = append(items, projectAuditEvent(row))
			}

			// A full page may have a successor; the exclusive cursor carries
			// its last row's position and the filter identity.
			nextCursor := ""
			if len(rows) == limit {
				last := rows[len(rows)-1]
				token, err := encodeAuditCursor(auditCursor{
					Version:    auditCursorVersion,
					OccurredAt: last.OccurredAt,
					ID:         last.ID,
					FilterHash: filterHash,
				})
				if err != nil {
					return AuditEventPageResponse{}, err
				}
				nextCursor = token
			}

			return AuditEventPageResponse{Items: items, NextCursor: nextCursor}, nil
		})
}

// auditWindow is the normalized [from, to) the SQL receives. An absent bound
// is NULL, which the query reads as "unbounded".
type auditWindow struct {
	from sql.NullTime
	to   sql.NullTime
}

// normalizeAuditWindow validates the half-open audit window (spec 09a §6.1):
// it is required unless a Service Session is given, both bounds must be
// supplied together, the upper bound may not precede the lower one, and the
// span may not exceed 31 days. An empty (from == to) window is well-formed
// and yields an empty page.
func normalizeAuditWindow(query ListAuditEventsQuery) (auditWindow, error) {
	var window auditWindow

	if query.OccurredFrom == nil && query.OccurredTo == nil {
		if query.ServiceSessionID == nil {
			return window, fmt.Errorf(
				"%w: occurred_from and occurred_to are required unless service_session_id is given",
				response.ErrInvalid)
		}
		return window, nil
	}
	if query.OccurredFrom == nil || query.OccurredTo == nil {
		return window, fmt.Errorf(
			"%w: occurred_from and occurred_to must be given together", response.ErrInvalid)
	}
	if query.OccurredTo.Before(*query.OccurredFrom) {
		return window, fmt.Errorf("%w: occurred_to is before occurred_from", response.ErrInvalid)
	}
	if query.OccurredTo.Sub(*query.OccurredFrom) > MaxAuditWindow {
		return window, fmt.Errorf("%w: the audit range spans more than %d days",
			response.ErrInvalid, int(MaxAuditWindow.Hours()/24))
	}

	window.from = sql.NullTime{Time: *query.OccurredFrom, Valid: true}
	window.to = sql.NullTime{Time: *query.OccurredTo, Valid: true}
	return window, nil
}

// resolveAuditEventTypes turns the area filter and the exact type into the
// event_type list the SQL matches. The two filters intersect: an exact type
// outside the requested areas matches nothing, which the caller reports as an
// empty page because an empty SQL array means "no restriction".
func resolveAuditEventTypes(query ListAuditEventsQuery) ([]string, bool) {
	eventTypes := EventTypesIn(query.Areas)
	if query.EventType == "" {
		return eventTypes, false
	}
	if len(eventTypes) == 0 {
		return []string{query.EventType}, false
	}
	for _, eventType := range eventTypes {
		if eventType == query.EventType {
			return []string{query.EventType}, false
		}
	}
	return nil, true
}

// projectAuditEvent builds one response row from its joined query row
// (spec 09a §6.2): the area is derived from the stored type, the actor and
// the Service Session links are nullable, and details are returned verbatim
// because only a Manager can call this and ADR-048 keeps every credential out
// of details.
func projectAuditEvent(row sqlc.ListAuditEventsPageRow) AuditEventResponse {
	item := AuditEventResponse{
		ID:         row.ID,
		EventType:  row.EventType,
		Area:       AreaOf(row.EventType),
		OccurredAt: row.OccurredAt,
		Details:    row.Details,
	}

	if row.ActorID.Valid {
		item.Actor = &ActorRef{
			ID:          row.ActorID.UUID,
			DisplayName: row.ActorDisplayName.String,
		}
	}
	if row.SessionID.Valid {
		sessionID := row.SessionID.UUID
		item.StaffSessionID = &sessionID
	}
	if row.ServiceSessionID.Valid {
		serviceSessionID := row.ServiceSessionID.UUID
		item.ServiceSessionID = &serviceSessionID
	}
	if row.ServiceNumber.Valid {
		serviceNumber := row.ServiceNumber.String
		item.ServiceNumber = &serviceNumber
	}
	return item
}

// ListAuditActorsHandler serves the actor facet.
type ListAuditActorsHandler struct{ runner *Runner }

// NewListAuditActorsHandler creates a new ListAuditActorsHandler.
func NewListAuditActorsHandler(runner *Runner) *ListAuditActorsHandler {
	return &ListAuditActorsHandler{runner: runner}
}

// Handle returns every Staff Identity that appears as an Audit Event actor,
// all time, ordered by display name (spec 09a §6.2). It is the small facet the
// staff filter needs and requires the same audit.inspect capability.
func (h *ListAuditActorsHandler) Handle(ctx context.Context, actor Actor) ([]ActorRef, error) {
	return ExecuteRead(ctx, h.runner, actor, OpListAuditActors, CapAuditInspect,
		func(q *sqlc.Queries) ([]ActorRef, error) {
			rows, err := q.ListAuditActors(ctx)
			if err != nil {
				return nil, fmt.Errorf("list audit actors: %w", err)
			}
			actors := make([]ActorRef, 0, len(rows))
			for _, row := range rows {
				actors = append(actors, ActorRef{ID: row.ID, DisplayName: row.DisplayName})
			}
			return actors, nil
		})
}
