// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlist

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// TestMove covers moving an entry, reported by the positions as given. It also covers a name
// nothing has.
func TestMove(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	data := t.TempDir()

	var out bytes.Buffer

	saveQueue(t, data, 0, song("A"), song("B"))
	require.NoError(t, createPlaylist(ctx, &out, data, "Mix"))
	require.NoError(t, addToPlaylist(ctx, &out, data, "Mix", queue.PickQueue))

	out.Reset()
	require.NoError(t, moveInPlaylist(ctx, &out, data, "mix", 2, 1))
	assert.Equal(t, "Moved entry 2 of Mix to 1.\n", out.String())

	require.ErrorIs(t, moveInPlaylist(ctx, &out, data, "Other", 1, 2), playlists.ErrNoPlaylist)
}
