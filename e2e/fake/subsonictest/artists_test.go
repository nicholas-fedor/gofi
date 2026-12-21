// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonictest

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source/subsonic/api"
)

// TestSubsonicArtists covers the fake's getArtists through gofi's own Subsonic client. Each album
// artist is listed once, by name ignoring case, with how many albums it has, and an ID that selects
// its albums through getArtist.
func TestSubsonicArtists(t *testing.T) {
	t.Parallel()

	server := New(sortFixture())
	t.Cleanup(server.Close)

	client := fakeClient(t, server)

	artists, err := client.Artists(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []api.Artist{
		{ID: "ar-3", Name: "björk", AlbumCount: 1},
		{ID: "ar-2", Name: "Boards of Canada", AlbumCount: 1},
		{ID: "ar-0", Name: "Massive Attack", AlbumCount: 2},
	}, artists)

	albums, err := client.Artist(t.Context(), artists[2].ID)
	require.NoError(t, err)
	assert.Equal(t, []string{"Mezzanine", "blue Lines"}, titles(albums))
}
