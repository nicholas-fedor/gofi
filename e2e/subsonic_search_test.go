// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fixture"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic"
)

// TestSubsonicSearch covers the fake's search3 through gofi's own Subsonic client. A query
// matches names in any case. gofi's Tracks view asks for every song with the match-all query.
// That query pages through every song of the library, as Navidrome answers it.
func TestSubsonicSearch(t *testing.T) {
	t.Parallel()

	server := NewSubsonic(fixture.RemoteLibrary())
	t.Cleanup(server.Close)

	auth, err := subsonic.TokenAuth(server.User, secrets.New(server.Password))
	require.NoError(t, err)

	client, err := subsonic.New(server.URL(), auth, httpx.NewClient())
	require.NoError(t, err)

	found, err := client.Search(t.Context(), "CIRCUS", 5, 5, 5)
	require.NoError(t, err)
	require.Len(t, found.Songs, 1)
	assert.Equal(t, "Paradise Circus", found.Songs[0].Title)
	assert.Empty(t, found.Albums)

	songs, err := client.Songs(t.Context(), 0, 2)
	require.NoError(t, err)
	assert.Equal(t, []string{"Music Is Math", "Dawn Chorus"}, songTitles(songs), "the first page")

	songs, err = client.Songs(t.Context(), 2, 2)
	require.NoError(t, err)
	assert.Equal(t, []string{"Paradise Circus"}, songTitles(songs), "the short last page")

	songs, err = client.Songs(t.Context(), 3, 2)
	require.NoError(t, err)
	assert.Empty(t, songs, "past the end")
}

// songTitles returns the titles of songs, in order.
//
// Parameters:
//   - songs: the songs.
//
// Returns:
//   - []string: the titles.
func songTitles(songs []subsonic.Song) []string {
	names := make([]string, 0, len(songs))

	for i := range songs {
		names = append(names, songs[i].Title)
	}

	return names
}
