package store

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadBanks(t *testing.T) {
	banks, err := LoadBanks()
	require.NoError(t, err)

	all := banks.All()
	assert.Len(t, all, 77)

	mb, ok := banks.Lookup("970422")
	require.True(t, ok)
	assert.Equal(t, "MBBank", mb.ShortName)
	assert.Equal(t, "MB", mb.Code)

	_, ok = banks.Lookup("000000")
	assert.False(t, ok)

	for i := 1; i < len(all); i++ {
		assert.LessOrEqual(t, all[i-1].ShortName, all[i].ShortName, "sorted by short_name")
	}
}

func TestAllReturnsACopy(t *testing.T) {
	banks := MustLoadBanks()
	all := banks.All()
	all[0].ShortName = "changed"
	assert.NotEqual(t, "changed", banks.All()[0].ShortName)
}
