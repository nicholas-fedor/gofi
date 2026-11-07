// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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
	assert.Equal(t, TripHopRef, server[0].Ref)

	st := YouTubePlayback()
	item, ok := st.CurrentItem()
	require.True(t, ok)
	assert.Equal(t, liked[PlayingVideo].Ref, item.Ref)
	assert.Equal(t, LikedRef, item.From.Ref)

	for _, entry := range ServerPlaylistPlayback().Queue {
		assert.Equal(t, TripHopRef, entry.Item.From.Ref)
	}
}
