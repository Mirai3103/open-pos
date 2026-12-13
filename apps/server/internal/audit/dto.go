package audit

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// ActorRef identifies one staff member: the actor of an Audit Event, or one
// entry of the actor facet the filter offers.
type ActorRef struct {
	ID          uuid.UUID `json:"id"`
	DisplayName string    `json:"display_name"`
}

// AuditEventResponse is one Audit Event row (spec 09a §6.2). The staff access
// session is exposed as staff_session_id, because "session_id" collides with
// the Service Session concept everywhere else in the API. Details are the
// stored JSON, verbatim.
type AuditEventResponse struct { //nolint:revive // the 09a plan fixes this OpenAPI schema name; audit.EventResponse would rename it
	ID               uuid.UUID       `json:"id"`
	EventType        string          `json:"event_type"`
	Area             Area            `json:"area"`
	OccurredAt       time.Time       `json:"occurred_at"`
	Actor            *ActorRef       `json:"actor"`
	StaffSessionID   *uuid.UUID      `json:"staff_session_id"`
	ServiceSessionID *uuid.UUID      `json:"service_session_id"`
	ServiceNumber    *string         `json:"service_number"`
	Details          json.RawMessage `json:"details" swaggertype:"object"`
}

// AuditEventPageResponse is one keyset page: the rows plus the opaque cursor
// for the next page, empty when the page is the last.
type AuditEventPageResponse struct { //nolint:revive // the 09a plan fixes this OpenAPI schema name; audit.EventPageResponse would rename it
	Items      []AuditEventResponse `json:"items"`
	NextCursor string               `json:"next_cursor"`
}
