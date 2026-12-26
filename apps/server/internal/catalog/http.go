package catalog

import (
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/httpx"
	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
)

// IdempotencyKey is the request id the command pipeline keys on; it makes each
// JSON command DTO an httpx.CommandBody.
func (b CreateCategoryCommand) IdempotencyKey() uuid.UUID                { return b.RequestID }
func (b CreateItemCommand) IdempotencyKey() uuid.UUID                    { return b.RequestID }
func (b CreateModifierGroupCommand) IdempotencyKey() uuid.UUID           { return b.RequestID }
func (b MutationRequest) IdempotencyKey() uuid.UUID                      { return b.RequestID }
func (b RenameRequest) IdempotencyKey() uuid.UUID                        { return b.RequestID }
func (b RetireRequest) IdempotencyKey() uuid.UUID                        { return b.RequestID }
func (b RepriceRequest) IdempotencyKey() uuid.UUID                       { return b.RequestID }
func (b RepriceModifierOptionRequest) IdempotencyKey() uuid.UUID         { return b.RequestID }
func (b SetAvailabilityRequest) IdempotencyKey() uuid.UUID               { return b.RequestID }
func (b SetAvailabilityBatchRequest) IdempotencyKey() uuid.UUID          { return b.RequestID }
func (b SetModifierGroupDefaultsRequest) IdempotencyKey() uuid.UUID      { return b.RequestID }
func (b SetItemDetailsRequest) IdempotencyKey() uuid.UUID                { return b.RequestID }
func (b SetCategoryDetailsRequest) IdempotencyKey() uuid.UUID            { return b.RequestID }
func (b MoveItemCategoryRequest) IdempotencyKey() uuid.UUID              { return b.RequestID }
func (b AddSizeRequest) IdempotencyKey() uuid.UUID                       { return b.RequestID }
func (b AddModifierOptionRequest) IdempotencyKey() uuid.UUID             { return b.RequestID }
func (b SetSelectionRuleRequest) IdempotencyKey() uuid.UUID              { return b.RequestID }
func (b ReplaceItemModifierGroupsRequest) IdempotencyKey() uuid.UUID     { return b.RequestID }
func (b ReplaceCategoryModifierGroupsRequest) IdempotencyKey() uuid.UUID { return b.RequestID }
func (b ReplaceGroupAssignmentsRequest) IdempotencyKey() uuid.UUID       { return b.RequestID }
func (b CreateStationRequest) IdempotencyKey() uuid.UUID                 { return b.RequestID }
func (b UpdateStationRequest) IdempotencyKey() uuid.UUID                 { return b.RequestID }
func (b SetCategoryRoutingRequest) IdempotencyKey() uuid.UUID            { return b.RequestID }

// sendError writes err through the Catalog error mapping.
func sendError(c echo.Context, err error) error {
	return httpx.SendError(c, err, MapHTTPError)
}
