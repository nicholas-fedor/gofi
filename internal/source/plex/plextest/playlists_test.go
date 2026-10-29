// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plextest

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestPlaylist covers the rating key and composite path of a music library's playlist.
func TestPlaylist(t *testing.T) {
	t.Parallel()

	key, composite := Playlist("3")
	assert.Equal(t, "93", key)
	assert.Equal(t, "/playlists/93/composite/1700000000", composite)
}

// TestServePlaylists covers:
//   - The playlist listing, paged with its total.
//   - The entries of a playlist in reverse track order, with the entry without a file last.
//   - An empty playlist.
//   - The composite image.
func TestServePlaylists(t *testing.T) {
	t.Parallel()

	fake := New(t, 0, [2]int{2, 0})

	listed := decode[struct {
		MediaContainer playlistBody `json:"MediaContainer"` //nolint:tagliatelle // The Plex wire format.
	}](t, get(t, fake, "/playlists?playlistType=audio&X-Plex-Container-Start=0&X-Plex-Container-Size=1"))
	require.Len(t, listed.MediaContainer.Metadata, 1)
	assert.Equal(t, 2, listed.MediaContainer.TotalSize)

	first := listed.MediaContainer.Metadata[0]
	assert.Equal(t, []string{"93", "Playlist 3", "audio", "/playlists/93/composite/1700000000"},
		[]string{first.RatingKey, first.Title, first.PlaylistType, first.Composite})
	assert.Equal(t, 5, first.LeafCount)
	assert.Equal(t, 4*trackLength, first.Duration)

	entries := decode[listing](t, get(t, fake, "/playlists/93/items?X-Plex-Container-Start=0&X-Plex-Container-Size=10"))
	assert.Equal(t, []string{"333", "332", "331", "330", "390"}, keysOf(entries.MediaContainer.Metadata))
	assert.Equal(t, 5, entries.MediaContainer.TotalSize)
	assert.NotEmpty(t, entries.MediaContainer.Metadata[0].Media)
	assert.Empty(t, entries.MediaContainer.Metadata[4].Media)

	empty := decode[listing](t, get(t, fake, "/playlists/94/items?X-Plex-Container-Start=0&X-Plex-Container-Size=10"))
	assert.Empty(t, empty.MediaContainer.Metadata)

	assert.Equal(t, string(Thumb("93")), get(t, fake, "/playlists/93/composite/1700000000"))
}

// TestServePlaylistsRefusals covers the playlist requests the fake refuses:
//   - A listing without a page, or one that does not ask for audio playlists.
//   - Entries without a page.
//   - A playlist the server does not have.
//   - An image request that rules out images.
func TestServePlaylistsRefusals(t *testing.T) {
	t.Parallel()

	fake := New(t, 0, [2]int{2, 0})

	// tests lists each refused request and its status.
	tests := []struct {
		// target is the path and query.
		target string
		// want is the status.
		want int
	}{
		{target: "/playlists?X-Plex-Container-Start=0&X-Plex-Container-Size=1", want: http.StatusBadRequest},
		{target: "/playlists?playlistType=audio", want: http.StatusBadRequest},
		{target: "/playlists/93/items", want: http.StatusBadRequest},
		{target: "/playlists/95/items?X-Plex-Container-Start=0&X-Plex-Container-Size=1", want: http.StatusNotFound},
		{target: "/playlists/93/thumb", want: http.StatusNotFound},
	}

	for _, tt := range tests {
		status, body := send(t, fake, http.MethodGet, tt.target, fake.ServerToken())
		assert.Equal(t, tt.want, status, tt.target+": "+body)
	}
}
