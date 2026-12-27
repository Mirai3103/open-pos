package promotions

import (
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
)

func TestErrorCodes(t *testing.T) {
	for _, tc := range []struct {
		err    error
		status int
		code   string
	}{
		{ErrCampaignNotFound, 404, "CAMPAIGN_NOT_FOUND"},
		{ErrPromotionNotFound, 404, "PROMOTION_NOT_FOUND"},
		{ErrCampaignArchived, 409, "CAMPAIGN_ARCHIVED"},
		{ErrPromotionArchived, 409, "PROMOTION_ARCHIVED"},
		{ErrNameInvalid, 400, "PROMOTION_NAME_INVALID"},
		{ErrValueInvalid, 400, "PROMOTION_VALUE_INVALID"},
		{ErrTargetRequired, 400, "PROMOTION_TARGET_REQUIRED"},
		{ErrTargetUnknown, 400, "PROMOTION_TARGET_UNKNOWN"},
		{ErrBillRangeInvalid, 400, "PROMOTION_BILL_RANGE_INVALID"},
		{ErrDatesInvalid, 400, "PROMOTION_DATES_INVALID"},
		{ErrDatesOutsideCampaign, 400, "PROMOTION_DATES_OUTSIDE_CAMPAIGN"},
		{ErrWindowInvalid, 400, "PROMOTION_WINDOW_INVALID"},
	} {
		rec := httptest.NewRecorder()
		c := echo.New().NewContext(httptest.NewRequest("GET", "/", nil), rec)
		assert.NoError(t, sendError(c, tc.err))
		assert.Equal(t, tc.status, rec.Code, tc.code)
		assert.Contains(t, rec.Body.String(), `"`+tc.code+`"`)
	}
}
