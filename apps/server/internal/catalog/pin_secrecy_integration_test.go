//go:build integration

package catalog_test

import (
	"regexp"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

// generatedValues matches UUIDs and RFC 3339 timestamps. Their digits are
// arbitrary, so a four-digit PIN turns up inside them by chance.
var generatedValues = regexp.MustCompile(
	`[0-9a-fA-F]{8}(?:-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}|\d{4}-\d{2}-\d{2}T[0-9:.]+(?:Z|[+-]\d{2}:\d{2})`)

func withoutGeneratedValues(payload []byte) string {
	return generatedValues.ReplaceAllString(string(payload), "")
}

// assertNoPIN proves a stored payload does not record the Manager's PIN.
func assertNoPIN(t *testing.T, payload []byte, pin, msg string) {
	t.Helper()
	assert.NotContains(t, withoutGeneratedValues(payload), pin, msg)
}

func TestPINSecrecyCheckIgnoresGeneratedValuesOnly(t *testing.T) {
	id := uuid.MustParse("01a2b7f6-1234-7dfe-bd46-3be74b121234")
	assert.NotContains(t, withoutGeneratedValues(
		[]byte(`{"id":"`+id.String()+`","at":"2026-12-27T14:45:12.123456Z"}`)), "1234")
	for _, leak := range []string{`{"manager_pin":"1234"}`, `{"note":"pin 1234 used"}`, `{"pin":1234}`} {
		assert.Contains(t, withoutGeneratedValues([]byte(leak)), "1234")
	}
}
