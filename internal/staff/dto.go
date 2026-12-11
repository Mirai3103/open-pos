package staff

import (
	"slices"
	"time"

	"github.com/google/uuid"
)

// CreateStaffRequest is the body of POST /staff.
type CreateStaffRequest struct {
	RequestID   uuid.UUID `json:"request_id" validate:"required"`
	DisplayName string    `json:"display_name" validate:"required,min=1,max=120"`
	LoginCode   string    `json:"login_code" validate:"required,min=1,max=24"`
	Enabled     bool      `json:"enabled"`
	Roles       []string  `json:"roles" validate:"required,min=1,dive,oneof=MANAGER CASHIER BARISTA"`
	Pin         string    `json:"pin" validate:"required,min=4,max=8,numeric"`
	ManagerPin  string    `json:"manager_pin" validate:"required,min=4,max=8,numeric"`
}

// SetStaffEnabledRequest is the body of PATCH /staff/{id}/enabled.
type SetStaffEnabledRequest struct {
	RequestID       uuid.UUID `json:"request_id" validate:"required"`
	ExpectedEnabled bool      `json:"expected_enabled"`
	Enabled         bool      `json:"enabled"`
	ManagerPin      string    `json:"manager_pin" validate:"required,min=4,max=8,numeric"`
}

// ReplaceStaffRolesRequest is the body of PUT /staff/{id}/roles.
type ReplaceStaffRolesRequest struct {
	RequestID  uuid.UUID `json:"request_id" validate:"required"`
	Roles      []string  `json:"roles" validate:"required,min=1,dive,oneof=MANAGER CASHIER BARISTA"`
	ManagerPin string    `json:"manager_pin" validate:"required,min=4,max=8,numeric"`
}

// UpdateStaffRequest is the body of PATCH /staff/{id}.
type UpdateStaffRequest struct {
	RequestID   uuid.UUID `json:"request_id" validate:"required"`
	DisplayName string    `json:"display_name" validate:"required,min=1,max=120"`
	LoginCode   string    `json:"login_code" validate:"required,min=1,max=24"`
	Roles       []string  `json:"roles" validate:"required,min=1,dive,oneof=MANAGER CASHIER BARISTA"`
	ManagerPin  string    `json:"manager_pin" validate:"required,min=4,max=8,numeric"`
}

// ResetStaffPinRequest is the body of POST /staff/{id}/reset-pin.
type ResetStaffPinRequest struct {
	RequestID  uuid.UUID `json:"request_id" validate:"required"`
	Pin        string    `json:"pin" validate:"required,min=4,max=8,numeric"`
	ManagerPin string    `json:"manager_pin" validate:"required,min=4,max=8,numeric"`
}

// StaffDetailResponse is one staff member as the administration screens see it.
//
//nolint:revive // stutter accepted: spec §6 names this type staff.StaffDetailResponse
type StaffDetailResponse struct {
	ID          uuid.UUID `json:"id"`
	DisplayName string    `json:"display_name"`
	LoginCode   string    `json:"login_code"`
	Enabled     bool      `json:"enabled"`
	Roles       []string  `json:"roles"`
	CreatedAt   time.Time `json:"created_at"`
}

// sortedRoles returns a sorted, de-duplicated copy of roles. The input is not
// modified, and the result is never nil.
func sortedRoles(roles []string) []string {
	out := slices.Clone(roles)
	slices.Sort(out)
	out = slices.Compact(out)
	if out == nil {
		return []string{}
	}
	return out
}

func detail(id uuid.UUID, displayName, loginCode string, enabled bool, roles []string, createdAt time.Time) StaffDetailResponse {
	return StaffDetailResponse{
		ID: id, DisplayName: displayName, LoginCode: loginCode,
		Enabled: enabled, Roles: roles, CreatedAt: createdAt,
	}
}
