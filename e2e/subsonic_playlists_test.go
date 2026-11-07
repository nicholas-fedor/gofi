// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fixture"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic"
)

// TestSubsonicPlaylists covers the fake's playlist calls through gofi's own Subsonic client:
//   - getPlaylists lists its one playlist, owned by its user, with its song count and length.
//   - getPlaylist returns its songs, the oldest album's first.
//   - getPlaylist returns not found for any other playlist.
func TestSubsonicPlaylists(t *testing.T) {
	t.Parallel()

	server := NewSubsonic(fixture.RemoteLibrary())
	t.Cleanup(server.Close)

	auth, err := subsonic.TokenAuth(server.User, secrets.New(server.Password))
	require.NoError(t, err)

	client, err := subsonic.New(server.URL(), auth, httpx.NewClient())
	require.NoError(t, err)

	lists, err := client.Playlists(t.Context())
	require.NoError(t, err)
	require.Len(t, lists, 1)
	assert.Equal(t, SubsonicPlaylistTitle, lists[0].Name)
	assert.Equal(t, server.User, lists[0].Owner)
	assert.Equal(t, 3, lists[0].SongCount)
	assert.Equal(t, 14*time.Minute+11*time.Second, lists[0].Length())

	_, songs, err := client.Playlist(t.Context(), lists[0].ID)
	require.NoError(t, err)

	names := make([]string, 0, len(songs))
	for i := range songs {
		names = append(names, songs[i].Title)
	}

	assert.Equal(t, []string{"Paradise Circus", "Music Is Math", "Dawn Chorus"}, names)

	_, _, err = client.Playlist(t.Context(), "pl-9")
	require.ErrorIs(t, err, subsonic.ErrNotFound)
}
