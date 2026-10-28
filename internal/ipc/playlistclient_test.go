// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// TestPlaylistOf covers reading a playlist's wire form: its name, count and length, with
// nothing else the wire leaves out.
func TestPlaylistOf(t *testing.T) {
	t.Parallel()

	got := playlistOf(&playlistResult{Name: "Mix", Count: 3, DurationMs: 90_500})
	assert.Equal(t, playlists.Playlist{Name: "Mix", Count: 3, Duration: 90500 * time.Millisecond}, got)
}

// TestPlaylistCallsFail covers every playlist call on a closed client, which fails before it
// reports a result.
func TestPlaylistCallsFail(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	client, _, _, _ := newPlaylistClient(t) //nolint:dogsled // Only the client matters here.
	require.NoError(t, client.Close())

	_, err := client.CreatePlaylist(ctx, "Mix")
	require.Error(t, err)

	_, err = client.AddToPlaylist(ctx, "Mix", playback.PickQueue)
	require.Error(t, err)

	_, _, _, err = client.ShufflePlaylist(ctx, "Mix") //nolint:dogsled // Only the failure matters here.
	require.Error(t, err)
}
