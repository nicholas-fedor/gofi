// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlist

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// TestAddRefusals covers the adds refused without a running gofi:
//   - with nothing saved as playing.
//   - with a station alone in the saved queue, which a playlist does not keep.
func TestAddRefusals(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	data := t.TempDir()

	var out bytes.Buffer

	saveQueue(t, data, -1, fip())

	require.NoError(t, createPlaylist(ctx, &out, data, "Mix"))
	require.ErrorIs(t, addToPlaylist(ctx, &out, data, "Mix", playback.PickCurrent), playback.ErrNothingPlaying)
	require.ErrorIs(t, addToPlaylist(ctx, &out, data, "Mix", playback.PickQueue), playlists.ErrNotKept)
}
