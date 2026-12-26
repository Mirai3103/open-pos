package main

import (
	"bytes"
	"context"
	"database/sql"
	"strings"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/staff"
	"github.com/stretchr/testify/assert"
)

func TestResetManagerPINRejectsBadInput(t *testing.T) {
	const pin = "482915"
	valid := `{"staff_id":"00000000-0000-0000-0000-000000000001","pin":"` + pin + `"}`
	inputs := map[string]string{
		"broken JSON":   `{"staff_id":"x","pin":"` + pin,
		"unknown field": `{"staff_id":"00000000-0000-0000-0000-000000000001","pin":"` + pin + `","role":"MANAGER"}`,
		"bad id":        `{"staff_id":"` + pin + `","pin":"` + pin + `"}`,
		"trailing data": valid + valid,
		"over 4 KiB":    valid + strings.Repeat(" ", 4096),
	}
	for name, input := range inputs {
		t.Run(name, func(t *testing.T) {
			open := func(context.Context) (*sql.DB, error) {
				t.Fatal("database opened for bad input")
				return nil, nil
			}
			var stderr bytes.Buffer

			code := resetManagerPINCommand(context.Background(), strings.NewReader(input), &stderr, open)

			assert.Equal(t, 1, code)
			assert.NotEmpty(t, stderr.String())
			assert.NotContains(t, stderr.String(), pin)
		})
	}
}

func TestListManagersPrintsEmptyArray(t *testing.T) {
	var stdout, stderr bytes.Buffer
	list := func(context.Context) ([]staff.ManagerRef, error) { return nil, nil }

	code := listManagersCommand(context.Background(), &stdout, &stderr, list)

	assert.Equal(t, 0, code)
	assert.Equal(t, "[]\n", stdout.String())
	assert.Empty(t, stderr.String())
}
