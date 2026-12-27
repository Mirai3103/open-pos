package store

import (
	"net/http"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/httpx"
	"github.com/Mirai3103/open-pos/apps/server/internal/response"
	"github.com/labstack/echo/v4"
)

func badRequest(target error, code string) response.ErrorRule {
	return response.ErrorRule{Target: target, Spec: response.ErrorSpec{Status: http.StatusBadRequest, Code: code}}
}

var httpErrors = response.ErrorMapper{
	badRequest(ErrStoreNameInvalid, "STORE_NAME_INVALID"),
	badRequest(ErrAddressInvalid, "STORE_ADDRESS_INVALID"),
	badRequest(ErrHotlineInvalid, "STORE_HOTLINE_INVALID"),
	badRequest(ErrTransferPrefixInvalid, "TRANSFER_PREFIX_INVALID"),
	badRequest(ErrBankUnknown, "VIETQR_BANK_UNKNOWN"),
	badRequest(ErrAccountNumberInvalid, "VIETQR_ACCOUNT_NUMBER_INVALID"),
	badRequest(ErrAccountNameInvalid, "VIETQR_ACCOUNT_NAME_INVALID"),
	badRequest(ErrWifiInfoInvalid, "STORE_WIFI_INFO_INVALID"),
	badRequest(ErrReceiptFooterInvalid, "STORE_RECEIPT_FOOTER_INVALID"),
	{Target: response.ErrInvalid, Spec: response.ErrorSpec{Status: http.StatusBadRequest, Code: "INVALID_INPUT"}},
}

func sendError(c echo.Context, err error) error { return httpx.SendError(c, err, httpErrors.Map) }

// handlePublicProfile returns the store name for the sign-in screen.
//
//	@Summary		Read the public Store Profile
//	@Description	The store name, for screens shown before sign-in. No authentication.
//	@Tags			store
//	@Produce		json
//	@Success		200	{object}	response.APIResponse{data=PublicProfileResponse}
//	@Router			/store/public-profile [get]
func (s *Slices) handlePublicProfile(c echo.Context) error {
	out, err := s.PublicProfile(c.Request().Context())
	if err != nil {
		return sendError(c, err)
	}
	return response.OK(c, out)
}

// handleGetProfile returns the full Store Profile.
//
//	@Summary		Read the Store Profile
//	@Description	Store name, address, hotline, Transfer Reference prefix and VietQR Beneficiary (null when unconfigured)
//	@Tags			store
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	response.APIResponse{data=ProfileResponse}
//	@Failure		401	{object}	response.APIResponse
//	@Router			/store/profile [get]
func (s *Slices) handleGetProfile(c echo.Context) error {
	return httpx.SendRead(c, httpErrors.Map, s.Get.Handle)
}

// handleUpdateProfile replaces the Store Profile.
//
//	@Summary		Update the Store Profile
//	@Description	Replaces the whole profile. vietqr null removes the beneficiary. An unchanged profile writes no audit event.
//	@Tags			store
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			request	body		UpdateProfileCommand	true	"New profile"
//	@Success		200		{object}	response.APIResponse{data=ProfileResponse}
//	@Failure		400		{object}	response.APIResponse
//	@Failure		403		{object}	response.APIResponse
//	@Failure		409		{object}	response.APIResponse
//	@Router			/store/profile [put]
func (s *Slices) handleUpdateProfile(c echo.Context) error {
	actor, _, cmd, err := httpx.BindCommand[UpdateProfileCommand](c)
	if err != nil {
		return sendError(c, err)
	}
	return httpx.SendCommand(c, httpErrors.Map, actor, s.Update.Handle, cmd)
}

// handleBanks returns the embedded VietQR bank list.
//
//	@Summary		List VietQR banks
//	@Description	Every bank a VietQR Beneficiary may use, sorted by short name
//	@Tags			store
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	response.APIResponse{data=[]Bank}
//	@Failure		401	{object}	response.APIResponse
//	@Router			/store/banks [get]
func (s *Slices) handleBanks(c echo.Context) error {
	return response.OK(c, s.Banks.All())
}
