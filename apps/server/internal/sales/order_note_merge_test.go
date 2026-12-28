package sales_test

import (
	"database/sql"
	"strings"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/sales"
	"github.com/stretchr/testify/assert"
)

func TestMergeOrderNotesDropsACutSeparator(t *testing.T) {
	note := func(s string) sql.NullString { return sql.NullString{String: s, Valid: true} }
	for _, length := range []int{197, 198} {
		survivor := strings.Repeat("ă", length)
		assert.Equal(t, note(survivor), sales.MergeOrderNotes(note(survivor), note("sau")), "length %d", length)
	}
}
