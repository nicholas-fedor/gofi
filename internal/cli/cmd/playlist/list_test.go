// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlist

import (
	"bytes"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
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

	require.NoError(t, listPlaylists(ctx, &out, readOnly(t, data), "added"))
	assert.Equal(t, "No playlists yet. Create one with gofi playlist create.\n", out.String())

	saveQueue(t, data, 0, song("Angel"), song("Teardrop"))
	require.NoError(t, createPlaylist(ctx, &out, data, "Mix"))
	require.NoError(t, addToPlaylist(ctx, &out, data, "Mix", queue.PickQueue))

	out.Reset()

	sess := readOnly(t, data)
	require.NoError(t, listPlaylists(ctx, &out, sess, "added"))
	assert.Equal(t, "Mix  2 tracks  6:10  updated "+time.Now().Format(time.DateOnly)+"\n", out.String())

	require.ErrorIs(t, listPlaylists(ctx, failingWriter{}, sess, "added"), errFull)
}

// TestListSort covers the playlists in each order gofi lists its own in: the default, the most
// recently created first, and by name. A name that is not an order's is refused before anything
// is written.
func TestListSort(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	data := t.TempDir()

	var out bytes.Buffer

	require.NoError(t, createPlaylist(ctx, &out, data, "Alpha"))
	require.NoError(t, createPlaylist(ctx, &out, data, "Mix"))

	sess := readOnly(t, data)
	day := "0 tracks  -  updated " + time.Now().Format(time.DateOnly) + "\n"

	// tests lists each order's name with the listing it writes.
	tests := []struct {
		// order is the order's name, as the flag takes it.
		order string
		// want is the listing.
		want string
	}{
		{order: "added", want: "Mix    " + day + "Alpha  " + day},
		{order: "Name", want: "Alpha  " + day + "Mix    " + day},
	}

	for _, tt := range tests {
		t.Run(tt.order, func(t *testing.T) {
			t.Parallel()

			var listed bytes.Buffer

			require.NoError(t, listPlaylists(ctx, &listed, sess, tt.order))
			assert.Equal(t, tt.want, listed.String())
		})
	}

	var refused bytes.Buffer

	require.ErrorIs(t, listPlaylists(ctx, &refused, sess, "plays"), playlists.ErrBadSort)
	assert.Empty(t, refused.String())
}
