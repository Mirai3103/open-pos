package auth

import (
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/httpvalidator"
	"github.com/stretchr/testify/assert"
)

func TestSignInRequestValidation(t *testing.T) {
	v := httpvalidator.New()

	valid := SignInRequest{
		LoginCode: "QL01",
		Pin:       "1234",
	}
	assert.NoError(t, v.Validate(&valid))

	invalid := SignInRequest{
		LoginCode: "",
		Pin:       "12", // too short
	}
	assert.Error(t, v.Validate(&invalid))

	invalidAlpha := SignInRequest{
		LoginCode: "QL01",
		Pin:       "abcd", // non-numeric
	}
	assert.Error(t, v.Validate(&invalidAlpha))
}

func TestBootstrapManagerRequestValidation(t *testing.T) {
	v := httpvalidator.New()

	valid := BootstrapManagerRequest{
		DisplayName: "Quản Lý 1",
		LoginCode:   "QL01",
		Pin:         "1234",
	}
	assert.NoError(t, v.Validate(&valid))

	tooShortName := BootstrapManagerRequest{
		DisplayName: "A",
		LoginCode:   "QL01",
		Pin:         "1234",
	}
	assert.Error(t, v.Validate(&tooShortName))

	invalidPin := BootstrapManagerRequest{
		DisplayName: "Quản Lý 1",
		LoginCode:   "QL01",
		Pin:         "123",
	}
	assert.Error(t, v.Validate(&invalidPin))
}

func TestUnlockRequestValidation(t *testing.T) {
	v := httpvalidator.New()

	valid := UnlockRequest{
		Pin: "1234",
	}
	assert.NoError(t, v.Validate(&valid))

	invalid := UnlockRequest{
		Pin: "12",
	}
	assert.Error(t, v.Validate(&invalid))
}

func TestDeclareWorkspaceRequestValidation(t *testing.T) {
	v := httpvalidator.New()

	validWorkspaces := []string{WorkspaceCashier, WorkspaceManager, WorkspacePreparation}
	for _, ws := range validWorkspaces {
		req := DeclareWorkspaceRequest{Workspace: ws}
		assert.NoError(t, v.Validate(&req))
	}

	invalid := DeclareWorkspaceRequest{Workspace: "kitchen"}
	assert.Error(t, v.Validate(&invalid))
}
