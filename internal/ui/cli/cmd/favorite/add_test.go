// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorite

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
)

// TestAdd covers these cases:
//   - marking the saved queue's current artist without a running gofi.
//   - marking it again, which says it is already a favorite.
//   - a report whose output fails.
func TestAdd(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	data := t.TempDir()
	saveCurrent(t, data)

	var out bytes.Buffer

	artist := favorites.Target{Station: "", Kind: favorites.KindArtist}

	require.NoError(t, addFavorite(ctx, &out, data, artist))
	require.NoError(t, addFavorite(ctx, &out, data, artist))
	assert.Equal(t, "Added the artist Portishead to your favorites.\n"+
		"The artist Portishead is already a favorite.\n", out.String())

	err := addFavorite(ctx, failingWriter{}, data, favorites.Target{Station: "", Kind: favorites.KindTrack})
	require.ErrorIs(t, err, errFull)
}
