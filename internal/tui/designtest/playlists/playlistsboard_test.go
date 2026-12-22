// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
)

// TestPlaylistsBoards covers the playlists of the YouTube and Navidrome boards. It checks their
// counts and that the playlists the boards play from come first. It also checks Liked Music's
// videos with Dissolved Girl among them, and the playback states that play from them.
func TestPlaylistsBoards(t *testing.T) {
	t.Parallel()

	assert.Equal(t, 3*time.Hour+designtest.MinSec(4, 5), HMS(3, 4, 5))

	youtube := YouTubePlaylistRows()
	require.Len(t, youtube, accounts.YouTubePlaylists)
	assert.Equal(t, LikedRef, youtube[0].Ref)

	liked := LikedTracks()
	require.Len(t, liked, LikedVideos)
	assert.Equal(t, "Dissolved Girl", liked[PlayingVideo].Title)

	server := ServerPlaylistRows()
	require.Len(t, server, ServerPlaylists)
	assert.Equal(t, tripHopRef, server[0].Ref)

	st := YouTubePlayback()
	item, ok := st.CurrentItem()
	require.True(t, ok)
	assert.Equal(t, liked[PlayingVideo].Ref, item.Ref)
	assert.Equal(t, LikedRef, item.From.Ref)

	for _, entry := range TripHopPlayback(designtest.ServerKey).Queue {
		assert.Equal(t, tripHopRef, entry.Item.From.Ref)
	}

	assert.Equal(t, roadTripRef, server[4].Ref)
	assert.Equal(t, []string{"Sunday Morning", "Road Trip 2026", "Kitchen Disco", "Running", starredJazz},
		readOnlyTitles(server), "sarah's playlists and the smart one are read-only")

	plex := PlexPlaylistRows("plex:2")
	require.Len(t, plex, ServerPlaylists)
	assert.Empty(t, plex[0].Owner, "Plex names no owners")
	assert.True(t, plex[7].Smart)
	assert.True(t, plex[10].Smart)

	road := RoadTripTracks()
	require.Len(t, road, RoadTripCount)
	assert.Equal(t, designtest.ServerKey, road[0].Source)

	road2026 := RoadTripPlayback()
	item, ok = road2026.CurrentItem()
	require.True(t, ok)
	assert.Equal(t, road[PlayingVideo].Ref, item.Ref)
	assert.Equal(t, catalog.Origin{Source: designtest.ServerKey, Ref: roadTripRef}, item.From)
}

// readOnlyTitles returns the titles of the read-only playlists among rows, in order.
//
// Parameters:
//   - rows: the playlists.
//
// Returns:
//   - []string: the titles.
func readOnlyTitles(rows []catalog.Playlist) []string {
	var titles []string

	for i := range rows {
		if rows[i].ReadOnly {
			titles = append(titles, rows[i].Title)
		}
	}

	return titles
}
