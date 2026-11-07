// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlist

import (
	"bytes"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// TestList covers these listings:
//   - the playlists with none yet.
//   - the playlists with one, with its size, length and the day it changed.
//   - a list that cannot be written, which fails.
func TestList(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	data := t.TempDir()

	var out bytes.Buffer

	require.NoError(t, listPlaylists(ctx, &out, readOnly(t, data)))
	assert.Equal(t, "No playlists yet. Create one with gofi playlist create.\n", out.String())

	saveQueue(t, data, 0, song("Angel"), song("Teardrop"))
	require.NoError(t, createPlaylist(ctx, &out, data, "Mix"))
	require.NoError(t, addToPlaylist(ctx, &out, data, "Mix", queue.PickQueue))

	out.Reset()

	sess := readOnly(t, data)
	require.NoError(t, listPlaylists(ctx, &out, sess))
	assert.Equal(t, "Mix  2 tracks  6:10  updated "+time.Now().Format(time.DateOnly)+"\n", out.String())

	require.ErrorIs(t, listPlaylists(ctx, failingWriter{}, sess), errFull)
}
