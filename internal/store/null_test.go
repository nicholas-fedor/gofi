// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"database/sql"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestGainColumns covers the gain columns of a row: each with a value comes back as a pointer to
// it, in order, and a NULL one as nil.
func TestGainColumns(t *testing.T) {
	t.Parallel()

	trackGain, trackPeak, albumGain, albumPeak := GainColumns([4]sql.NullFloat64{
		{Float64: -6.5, Valid: true},
		{Float64: 0.9, Valid: true},
		{Float64: 0, Valid: false},
		{Float64: 0.95, Valid: true},
	})

	require.NotNil(t, trackGain)
	require.NotNil(t, trackPeak)
	require.NotNil(t, albumPeak)
	assert.InDelta(t, -6.5, *trackGain, 0)
	assert.InDelta(t, 0.9, *trackPeak, 0)
	assert.Nil(t, albumGain)
	assert.InDelta(t, 0.95, *albumPeak, 0)
}
