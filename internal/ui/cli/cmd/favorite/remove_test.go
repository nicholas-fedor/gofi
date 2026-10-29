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

// TestRemove covers these cases:
//   - unmarking the saved queue's current track without a running gofi.
//   - unmarking it again, which says it is not a favorite.
//   - a station no station has the name of.
func TestRemove(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	data := t.TempDir()
	saveCurrent(t, data)

	var out bytes.Buffer

	track := favorites.Target{Station: "", Kind: favorites.KindTrack}

	require.NoError(t, addFavorite(ctx, &out, data, track))

	out.Reset()
	require.NoError(t, removeFavorite(ctx, &out, data, track))
	require.NoError(t, removeFavorite(ctx, &out, data, track))
	assert.Equal(t, "Removed the track Roads by Portishead from your favorites.\n"+
		"The track Roads by Portishead is not a favorite.\n", out.String())

	err := removeFavorite(ctx, &out, data, favorites.Target{Station: "Groove Salad", Kind: favorites.KindStation})
	require.Error(t, err, "no station has the name")
}
