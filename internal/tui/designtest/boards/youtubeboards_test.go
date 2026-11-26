// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
)

// The YouTube source of the YouTube boards.
const (
	// boardYouTubeKey is the key of the boards' YouTube source.
	boardYouTubeKey = accounts.YouTubeKey
	// boardPlaylistCount is how many playlists the boards' YouTube account keeps.
	boardPlaylistCount = accounts.YouTubePlaylists
)

// playlistsLineup returns the sources the Playlists boards' sidebar lists. They are the source menu
// boards' sources with YouTube after them, connected. Each counts its playlists once the Playlists
// view listed them, as Navidrome's 11 and YouTube's 14 are. The local files keep no playlists.
func playlistsLineup() []sourcelist.Choice {
	lineup := append(designMenu(), sourcelist.Choice{
		Key: boardYouTubeKey, Name: "YouTube", Count: 0, Status: source.StatusConnected, Counted: false,
	})

	return withCounts(lineup, map[string]int{designtest.ServerKey: boardServerPlaylists, boardYouTubeKey: boardPlaylistCount})
}

// boardPlaylistMenu returns the sources the Playlists view's source menu board lists. gofi's own
// playlists come first, connected and not counted yet. The servers follow, which count their
// playlists once listed, as Navidrome's 11 are. YouTube comes last with its 14.
func boardPlaylistMenu() []sourcelist.Choice {
	lineup := playlistsLineup()
	menu := make([]sourcelist.Choice, 0, len(lineup))
	menu = append(menu, sourcelist.Choice{Key: source.PlaylistsKey, Name: source.PlaylistsKey, Count: 0, Status: source.StatusConnected, Counted: false})

	for _, entry := range lineup[1:] {
		entry.Count, entry.Counted = 0, false

		switch entry.Key {
		case designtest.ServerKey:
			entry.Count, entry.Counted = boardServerPlaylists, true
		case boardYouTubeKey:
			entry.Count, entry.Counted = boardPlaylistCount, true
		default:
			// The other servers have not been listed.
		}

		menu = append(menu, entry)
	}

	return menu
}

// youtubeBoardLister returns the YouTube source's playlists the boards list: the account's 14
// playlists, each holding Liked Music's 412 videos.
//
// Returns:
//   - *playlists.PlaylistLister: the playlists.
func youtubeBoardLister() *playlists.PlaylistLister {
	return &playlists.PlaylistLister{Listing: playlists.YouTubePlaylistRows(), Tracks: playlists.LikedTracks()}
}
