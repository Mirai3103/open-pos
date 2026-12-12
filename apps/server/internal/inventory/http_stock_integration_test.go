//go:build integration

package inventory_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/inventory"
	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// stockHTTP is a server with the inventory feature on, plus one Manager and
// one Barista session and a prepared Base (250 g Powder -> 1000 ml) to act on.
type stockHTTP struct {
	E       *echo.Echo
	Manager string
	Barista string
	Powder  inventory.IngredientResponse
	Base    inventory.IngredientResponse
}

const apiInv = "/api/v1/inventory"

func newStockHTTP(t *testing.T) stockHTTP {
	t.Helper()
	e := newServer(t)
	s := stockHTTP{E: e, Manager: signIn(t, e, auth.RoleManager), Barista: signIn(t, e, auth.RoleBarista)}
	setFeature(t, e, s.Manager, true)
	t.Cleanup(func() { setFeature(t, e, s.Manager, false) })
	f := newProductionFixture(t)
	s.Powder, s.Base = f.Powder, f.Base
	return s
}

func (s stockHTTP) receiptBody() map[string]any {
	return map[string]any{
		"request_id": uuid.New(),
		"lines": []map[string]any{{
			"ingredient_id": s.Powder.ID, "quantity": 500, "unit": map[string]any{"unit_code": "g"}, "amount_vnd": 125000,
		}},
	}
}

func (s stockHTTP) productionBody() map[string]any {
	return map[string]any{"request_id": uuid.New(), "ingredient_id": s.Base.ID, "batches": 1}
}

func decodeData[T any](t *testing.T, body []byte) T {
	t.Helper()
	var env struct {
		Data T `json:"data"`
	}
	require.NoError(t, json.Unmarshal(body, &env))
	return env.Data
}

func periodQuery() string {
	now := time.Now()
	q := url.Values{}
	q.Set("from", now.Add(-24*time.Hour).Format(time.RFC3339))
	q.Set("to", now.Add(time.Hour).Format(time.RFC3339))
	return "?" + q.Encode()
}

func TestBaristaSurface(t *testing.T) {
	s := newStockHTTP(t)

	options := do(t, s.E, http.MethodGet, apiInv+"/batch-options", s.Barista, nil)
	require.Equal(t, http.StatusOK, options.Code, options.Body.String())
	assert.Contains(t, options.Body.String(), s.Base.ID.String())
	assert.NotContains(t, options.Body.String(), `"cost`)
	assert.NotContains(t, options.Body.String(), `"amount`)

	produced := do(t, s.E, http.MethodPost, apiInv+"/batch-productions", s.Barista, s.productionBody())
	require.Equal(t, http.StatusCreated, produced.Code, produced.Body.String())
	production := decodeData[inventory.ProductionResponse](t, produced.Body.Bytes())

	for name, rec := range map[string]func() int{
		"stock":          func() int { return do(t, s.E, http.MethodGet, apiInv+"/stock", s.Barista, nil).Code },
		"record receipt": func() int { return do(t, s.E, http.MethodPost, apiInv+"/receipts", s.Barista, s.receiptBody()).Code },
		"adjustment": func() int {
			return do(t, s.E, http.MethodPost, apiInv+"/ingredients/"+s.Powder.ID.String()+"/adjustments", s.Barista,
				map[string]any{"request_id": uuid.New(), "mode": "DELTA", "quantity": 1, "unit": map[string]any{"unit_code": "g"}, "reason": "DAMAGED"}).Code
		},
		"void production": func() int {
			return do(t, s.E, http.MethodPost, apiInv+"/batch-productions/"+production.ID.String()+"/void", s.Barista,
				map[string]any{"request_id": uuid.New(), "reason": "nhầm"}).Code
		},
		"void receipt": func() int {
			return do(t, s.E, http.MethodPost, apiInv+"/receipts/"+uuid.NewString()+"/void", s.Barista,
				map[string]any{"request_id": uuid.New(), "reason": "nhầm"}).Code
		},
		"list receipts": func() int { return do(t, s.E, http.MethodGet, apiInv+"/receipts"+periodQuery(), s.Barista, nil).Code },
		"list productions": func() int {
			return do(t, s.E, http.MethodGet, apiInv+"/batch-productions"+periodQuery(), s.Barista, nil).Code
		},
		"stock card": func() int {
			return do(t, s.E, http.MethodGet, apiInv+"/ingredients/"+s.Powder.ID.String()+"/stock-card"+periodQuery(), s.Barista, nil).Code
		},
	} {
		assert.Equal(t, http.StatusForbidden, rec(), name)
	}
}

func TestStockRoutesFeatureDisabled(t *testing.T) {
	e := newServer(t)
	manager := signIn(t, e, auth.RoleManager)
	setFeature(t, e, manager, false)
	id := uuid.NewString()
	void := map[string]any{"request_id": uuid.New(), "reason": "nhầm"}
	routes := []struct {
		method, path string
		body         any
	}{
		{http.MethodPost, "/receipts", map[string]any{"request_id": uuid.New()}},
		{http.MethodPost, "/receipts/" + id + "/void", void},
		{http.MethodGet, "/receipts" + periodQuery(), nil},
		{http.MethodPost, "/batch-productions", map[string]any{"request_id": uuid.New()}},
		{http.MethodPost, "/batch-productions/" + id + "/void", void},
		{http.MethodGet, "/batch-productions" + periodQuery(), nil},
		{http.MethodGet, "/batch-options", nil},
		{http.MethodPost, "/ingredients/" + id + "/adjustments", map[string]any{"request_id": uuid.New()}},
		{http.MethodGet, "/stock", nil},
		{http.MethodGet, "/ingredients/" + id + "/stock-card" + periodQuery(), nil},
	}
	for _, r := range routes {
		for _, token := range []string{manager, signIn(t, e, auth.RoleBarista)} {
			rec := do(t, e, r.method, apiInv+r.path, token, r.body)
			assert.Equal(t, http.StatusForbidden, rec.Code, fmt.Sprintf("%s %s", r.method, r.path))
			assert.Contains(t, rec.Body.String(), "FEATURE_DISABLED", fmt.Sprintf("%s %s", r.method, r.path))
		}
	}
}

func TestStockErrorCodes(t *testing.T) {
	s := newStockHTTP(t)

	receipt := do(t, s.E, http.MethodPost, apiInv+"/receipts", s.Manager, s.receiptBody())
	require.Equal(t, http.StatusCreated, receipt.Code, receipt.Body.String())
	id := decodeData[inventory.ReceiptResponse](t, receipt.Body.Bytes()).ID

	voidPath := apiInv + "/receipts/" + id.String() + "/void"
	first := do(t, s.E, http.MethodPost, voidPath, s.Manager, map[string]any{"request_id": uuid.New(), "reason": "nhầm"})
	assert.Equal(t, http.StatusOK, first.Code, first.Body.String())
	second := do(t, s.E, http.MethodPost, voidPath, s.Manager, map[string]any{"request_id": uuid.New(), "reason": "lại"})
	assert.Equal(t, http.StatusConflict, second.Code, second.Body.String())
	assert.Contains(t, second.Body.String(), "ALREADY_VOIDED")

	raw := do(t, s.E, http.MethodPost, apiInv+"/batch-productions", s.Manager,
		map[string]any{"request_id": uuid.New(), "ingredient_id": s.Powder.ID, "batches": 1})
	assert.Equal(t, http.StatusBadRequest, raw.Code, raw.Body.String())
	assert.Contains(t, raw.Body.String(), "BATCH_RECIPE_ON_RAW")

	future := s.receiptBody()
	future["occurred_at"] = time.Now().Add(48 * time.Hour).Format(time.RFC3339)
	late := do(t, s.E, http.MethodPost, apiInv+"/receipts", s.Manager, future)
	assert.Equal(t, http.StatusBadRequest, late.Code, late.Body.String())
	assert.Contains(t, late.Body.String(), "INVALID_OCCURRED_AT")

	missing := do(t, s.E, http.MethodPost, apiInv+"/receipts/"+uuid.NewString()+"/void", s.Manager,
		map[string]any{"request_id": uuid.New(), "reason": "nhầm"})
	assert.Equal(t, http.StatusNotFound, missing.Code, missing.Body.String())
	assert.Contains(t, missing.Body.String(), "RECEIPT_NOT_FOUND")

	noNote := do(t, s.E, http.MethodPost, apiInv+"/receipts/"+uuid.NewString()+"/void", s.Manager,
		map[string]any{"request_id": uuid.New(), "reason": "  "})
	assert.Equal(t, http.StatusBadRequest, noNote.Code, noNote.Body.String())
	assert.Contains(t, noNote.Body.String(), "INVALID_NOTE")
}

func TestReceiptRoundTrip(t *testing.T) {
	s := newStockHTTP(t)

	rec := do(t, s.E, http.MethodPost, apiInv+"/receipts", s.Manager, s.receiptBody())
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	receipt := decodeData[inventory.ReceiptResponse](t, rec.Body.Bytes())

	stock := do(t, s.E, http.MethodGet, apiInv+"/stock", s.Manager, nil)
	require.Equal(t, http.StatusOK, stock.Code, stock.Body.String())
	var found bool
	for _, row := range decodeData[inventory.StockResponse](t, stock.Body.Bytes()).Rows {
		if row.IngredientID == s.Powder.ID {
			found = true
			require.NotNil(t, row.Quantity)
			assert.InDelta(t, 500, *row.Quantity, 0.0005)
		}
	}
	assert.True(t, found, "the received ingredient is in stock")

	list := do(t, s.E, http.MethodGet, apiInv+"/receipts"+periodQuery(), s.Manager, nil)
	require.Equal(t, http.StatusOK, list.Code, list.Body.String())
	var listed bool
	for _, r := range decodeData[[]inventory.ReceiptResponse](t, list.Body.Bytes()) {
		listed = listed || r.ID == receipt.ID
	}
	assert.True(t, listed)

	card := do(t, s.E, http.MethodGet, apiInv+"/ingredients/"+s.Powder.ID.String()+"/stock-card"+periodQuery()+"&tz_offset_minutes=420", s.Manager, nil)
	require.Equal(t, http.StatusOK, card.Code, card.Body.String())
	entries := decodeData[inventory.StockCardResponse](t, card.Body.Bytes()).Entries
	require.Len(t, entries, 1)
	assert.Equal(t, receipt.ID, entries[0].RefID)

	adjust := do(t, s.E, http.MethodPost, apiInv+"/ingredients/"+s.Powder.ID.String()+"/adjustments", s.Manager,
		map[string]any{"request_id": uuid.New(), "mode": "DELTA", "quantity": -10, "unit": map[string]any{"unit_code": "g"}, "reason": "DAMAGED"})
	assert.Equal(t, http.StatusCreated, adjust.Code, adjust.Body.String())

	produced := do(t, s.E, http.MethodPost, apiInv+"/batch-productions", s.Manager, s.productionBody())
	require.Equal(t, http.StatusCreated, produced.Code, produced.Body.String())
	prodID := decodeData[inventory.ProductionResponse](t, produced.Body.Bytes()).ID
	prods := do(t, s.E, http.MethodGet, apiInv+"/batch-productions"+periodQuery(), s.Manager, nil)
	assert.Equal(t, http.StatusOK, prods.Code, prods.Body.String())
	assert.Contains(t, prods.Body.String(), prodID.String())
	voided := do(t, s.E, http.MethodPost, apiInv+"/batch-productions/"+prodID.String()+"/void", s.Manager,
		map[string]any{"request_id": uuid.New(), "reason": "nhầm"})
	assert.Equal(t, http.StatusOK, voided.Code, voided.Body.String())

	badPeriod := do(t, s.E, http.MethodGet, apiInv+"/receipts?from=x&to=y", s.Manager, nil)
	assert.Equal(t, http.StatusBadRequest, badPeriod.Code)
	assert.Contains(t, badPeriod.Body.String(), "INVALID_PERIOD")
}
