package reports

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRound1(t *testing.T) {
	assert.Equal(t, 12.3, Round1(12.34))
	assert.Equal(t, 12.4, Round1(12.35))
	assert.Equal(t, -12.4, Round1(-12.35))
	assert.Equal(t, 0.0, Round1(0))
	assert.False(t, math.Signbit(Round1(-0.01)), "negative zero must normalize to +0")
}

func TestSafePct(t *testing.T) {
	assert.Nil(t, SafePct(10, 0))
	assert.Nil(t, SafePct(0, 0))
	assert.Nil(t, SafePct(10, -5))

	got := SafePct(1, 3)
	require.NotNil(t, got)
	assert.Equal(t, 33.3, *got)

	got = SafePct(2, 3)
	require.NotNil(t, got)
	assert.Equal(t, 66.7, *got)

	got = SafePct(0, 10)
	require.NotNil(t, got)
	assert.Equal(t, 0.0, *got)

	got = SafePct(5, 4)
	require.NotNil(t, got)
	assert.Equal(t, 125.0, *got)
}
