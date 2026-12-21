// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
)

// TestSearchResults covers what the search boards' sources find:
//   - the Local group's artist, six albums, and 36 tracks.
//   - Navidrome's artist, album, and two tracks.
//   - YouTube's ten videos and ten playlists.
func TestSearchResults(t *testing.T) {
	t.Parallel()

	local := SearchResults()
	assert.Equal(t, SearchArtist, local.Artists[0].Name)
	assert.Len(t, local.Albums, 6)
	assert.Len(t, local.Tracks, 36)
	assert.Equal(t, "Roygbiv", local.Tracks[0].Title)

	navidrome := NavidromeSearchResults()
	assert.Len(t, navidrome.Artists, 1)
	assert.Len(t, navidrome.Albums, 1)
	assert.Len(t, navidrome.Tracks, 2)

	youtube := YouTubeSearchResults()
	assert.Len(t, youtube.Tracks, 10)
	assert.Len(t, youtube.Playlists, 10)
	assert.Equal(t, accounts.YouTubeKey, youtube.Playlists[0].Source)
}
