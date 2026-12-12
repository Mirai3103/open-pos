package staff

import (
	"strings"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/httpvalidator"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

func TestCreateStaffRequestValidation(t *testing.T) {
	v := httpvalidator.New()

	valid := CreateStaffRequest{
		RequestID:   uuid.New(),
		DisplayName: "Nguyễn Văn A",
		LoginCode:   "NV01",
		Enabled:     true,
		Roles:       []string{auth.RoleCashier},
		Pin:         "1234",
		ManagerPin:  "9999",
	}
	assert.NoError(t, v.Validate(&valid))

	invalid := CreateStaffRequest{
		RequestID:   uuid.Nil,
		DisplayName: "",
		Roles:       []string{},
		Pin:         "123",
	}
	assert.Error(t, v.Validate(&invalid))

	invalidRole := CreateStaffRequest{
		RequestID:   uuid.New(),
		DisplayName: "Nguyễn Văn B",
		LoginCode:   "NV02",
		Enabled:     true,
		Roles:       []string{"SUPERADMIN"},
		Pin:         "1234",
		ManagerPin:  "9999",
	}
	assert.Error(t, v.Validate(&invalidRole))
}

func TestSetStaffEnabledRequestValidation(t *testing.T) {
	v := httpvalidator.New()

	valid := SetStaffEnabledRequest{
		RequestID:       uuid.New(),
		ExpectedEnabled: true,
		Enabled:         false,
		ManagerPin:      "1234",
	}
	assert.NoError(t, v.Validate(&valid))

	invalidNilUUID := SetStaffEnabledRequest{
		RequestID:       uuid.Nil,
		ExpectedEnabled: true,
		Enabled:         false,
		ManagerPin:      "1234",
	}
	assert.Error(t, v.Validate(&invalidNilUUID))

	invalidPin := SetStaffEnabledRequest{
		RequestID:       uuid.New(),
		ExpectedEnabled: true,
		Enabled:         false,
		ManagerPin:      "12",
	}
	assert.Error(t, v.Validate(&invalidPin))
}

func TestReplaceStaffRolesRequestValidation(t *testing.T) {
	v := httpvalidator.New()

	valid := ReplaceStaffRolesRequest{
		RequestID:  uuid.New(),
		Roles:      []string{auth.RoleManager, auth.RoleCashier},
		ManagerPin: "1234",
	}
	assert.NoError(t, v.Validate(&valid))

	emptyRoles := ReplaceStaffRolesRequest{
		RequestID:  uuid.New(),
		Roles:      []string{},
		ManagerPin: "1234",
	}
	assert.Error(t, v.Validate(&emptyRoles))

	invalidRoles := ReplaceStaffRolesRequest{
		RequestID:  uuid.New(),
		Roles:      []string{"INVALID"},
		ManagerPin: "1234",
	}
	assert.Error(t, v.Validate(&invalidRoles))
}

func TestResetStaffPinRequestValidation(t *testing.T) {
	v := httpvalidator.New()

	valid := ResetStaffPinRequest{
		RequestID:  uuid.New(),
		Pin:        "5678",
		ManagerPin: "1234",
	}
	assert.NoError(t, v.Validate(&valid))

	shortPin := ResetStaffPinRequest{
		RequestID:  uuid.New(),
		Pin:        "56",
		ManagerPin: "1234",
	}
	assert.Error(t, v.Validate(&shortPin))
}

func TestUpdateStaffRequestValidation(t *testing.T) {
	v := httpvalidator.New()

	valid := UpdateStaffRequest{
		RequestID:   uuid.New(),
		DisplayName: "Nguyễn Văn Minh",
		LoginCode:   "MINH",
		Roles:       []string{auth.RoleCashier, auth.RoleBarista},
		ManagerPin:  "1234",
	}
	assert.NoError(t, v.Validate(&valid))

	noRoles := valid
	noRoles.Roles = []string{}
	assert.Error(t, v.Validate(&noRoles))

	badRole := valid
	badRole.Roles = []string{"OWNER"}
	assert.Error(t, v.Validate(&badRole))

	longCode := valid
	longCode.LoginCode = strings.Repeat("A", 25)
	assert.Error(t, v.Validate(&longCode))

	noName := valid
	noName.DisplayName = ""
	assert.Error(t, v.Validate(&noName))

	shortPin := valid
	shortPin.ManagerPin = "12"
	assert.Error(t, v.Validate(&shortPin))
}

func TestSortedRoles(t *testing.T) {
	in := []string{"CASHIER", "BARISTA", "CASHIER"}
	assert.Equal(t, []string{"BARISTA", "CASHIER"}, sortedRoles(in))
	assert.Equal(t, []string{"CASHIER", "BARISTA", "CASHIER"}, in, "input must not be modified")
}
