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

// TestRemove covers removing entries by their positions, given out of order and one twice. The
// one named twice counts once. A position past the end is refused.
func TestRemove(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	data := t.TempDir()

	var out bytes.Buffer

	saveQueue(t, data, 0, song("A"), song("B"), song("C"))
	require.NoError(t, createPlaylist(ctx, &out, data, "Mix"))
	require.NoError(t, addToPlaylist(ctx, &out, data, "Mix", queue.PickQueue))

	out.Reset()
	require.NoError(t, removeFromPlaylist(ctx, &out, data, "Mix", []int{3, 1, 3}))
	assert.Equal(t, "Removed 2 entries from Mix. It holds 1 track.\n", out.String())

	require.ErrorIs(t, removeFromPlaylist(ctx, &out, data, "Mix", []int{2}), playlists.ErrNoEntry)
}
