// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stations

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestFindURL covers finding a station by its stream URL: the first station added with it,
// and a URL no station has, whose error leaves the URL out.
func TestFindURL(t *testing.T) {
	t.Parallel()

	db := openStore(t)
	ctx := t.Context()

	first, err := Add(ctx, db, "Groove Salad", "https://ice.somafm.com/groovesalad-128-mp3")
	require.NoError(t, err)

	_, err = Add(ctx, db, "Groove Salad Again", "https://ice.somafm.com/groovesalad-128-mp3")
	require.NoError(t, err)

	found, err := FindURL(ctx, db, "https://ice.somafm.com/groovesalad-128-mp3")
	require.NoError(t, err)
	assert.Equal(t, first, found, "the station added first")

	_, err = FindURL(ctx, db, "https://radio.example/live?token=secret")
	require.ErrorIs(t, err, ErrNotAdded)
	assert.NotContains(t, err.Error(), "secret")
}
