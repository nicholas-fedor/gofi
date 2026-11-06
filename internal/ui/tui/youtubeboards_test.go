// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"
	"time"

	youtubekind "github.com/nicholas-fedor/gofi/internal/source/kinds/youtube"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/search"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	tuiview "github.com/nicholas-fedor/gofi/internal/ui/tui/view"
	playlistsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/playlists"
	searchview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/search"
)

// The YouTube source of the YouTube boards.
const (
	// boardYouTubeKey is the key of the boards' YouTube source.
	boardYouTubeKey = designtest.YouTubeKey
	// boardPlaylistCount is how many playlists the boards' YouTube account keeps.
	boardPlaylistCount = designtest.YouTubePlaylists
)

// youtubeBoard sets up the TUI state of the YouTube boards. They list the source menu boards'
// sources with YouTube after them, connected and counting its 14 playlists. They show the Playlists
// view on YouTube listing the playlists, with the source menu open over them, or with Liked Music's
// detail over them. One board shows the view under the search for "teardrop" of every source, which
// YouTube answered with ten videos and ten playlists. The 80x24 board lists the playlists in the
// compact layout.
//
// Parameters:
//   - t: the test.
//   - vw: the state to set up.
//   - board: the board's name.
//
// Returns:
//   - bool: whether board is a YouTube board.
func youtubeBoard(t *testing.T, vw *view, board string) bool {
	t.Helper()

	width, height := boardSize(board)
	youtube := playlistsview.Source{Lists: youtubeBoardLister(), Key: boardYouTubeKey, Name: youtubekind.Name}

	switch board {
	case "playlists-120x36", "playlists-120x36-loading":
		// The boards list the playlists alone, the second while the current video opens.
		vw.lists = boardPlaylistsView(t, width, height, youtube, nil, 0)
	case "playlists-120x36-source-menu", "playlists-80x24":
		// The boards highlight Late Night Trip Hop, the third playlist.
		vw.lists = boardPlaylistsView(t, width, height, youtube, nil, 2)
	case "playlist-detail-120x36":
		vw.lists = boardPlaylistsView(t, width, height, youtube, nil, 0)
		openBoardPlaylist(t, vw.lists, 0)
	case "search-120x36-youtube":
		vw.lists = boardPlaylistsView(t, width, height, youtube, nil, 0)
		vw.search = youtubeSearchState(t, searchRows(36))
		// The board shows the results in focus.
		vw.search.Key(keymap.Down, "")
	default:
		return false
	}

	vw.lineup = playlistsLineup()
	vw.tab, vw.active = tabPlaylists, len(vw.lineup)-1

	if vw.search.Showing() {
		// The search counts albums, which YouTube lists none of.
		vw.lineup = withCounts(vw.lineup, map[string]int{source.LocalKey: menuLocalCount, designtest.ServerKey: menuServerCount})
	}
	if board == "playlists-120x36-source-menu" {
		// The menu opens on YouTube, the source listed, last of the board's sources.
		openMenu(t, vw.lists, keymap.SourceMenu)
	}

	return true
}

// playlistsLineup returns the sources the Playlists boards' sidebar lists. They are the source menu
// boards' sources with YouTube after them, connected. Each counts its playlists once the Playlists
// view listed them, as Navidrome's 11 and YouTube's 14 are. The local files keep no playlists.
func playlistsLineup() []tuiview.Choice {
	lineup := append(designMenu(), tuiview.Choice{
		Key: boardYouTubeKey, Name: youtubekind.Name, Count: 0, Status: source.StatusConnected, Counted: false,
	})

	return withCounts(lineup, map[string]int{designtest.ServerKey: boardServerPlaylists, boardYouTubeKey: boardPlaylistCount})
}

// boardPlaylistMenu returns the sources the Playlists view's source menu board lists. gofi's own
// playlists come first, connected and not counted yet. The servers follow, which count their
// playlists once listed, as Navidrome's 11 are. YouTube comes last with its 14.
func boardPlaylistMenu() []tuiview.Choice {
	lineup := playlistsLineup()
	menu := make([]tuiview.Choice, 0, len(lineup))
	menu = append(menu, tuiview.Choice{Key: source.PlaylistsKey, Name: source.PlaylistsKey, Count: 0, Status: source.StatusConnected, Counted: false})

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

// youtubeSearchState returns the search the YouTube search board shows for "teardrop". Local
// answered in 18 ms with Mezzanine's Teardrop. Jellyfin is still searching. Navidrome timed out.
// Plex is out of search. YouTube answered in 2.8 s with ten videos and ten playlists. The panel is
// rows lines tall inside.
func youtubeSearchState(t *testing.T, rows int) *searchview.State {
	t.Helper()

	members := append(designtest.IdleSearchMembers(t), search.Participant{
		Searcher: &designtest.Searcher{Reply: designtest.AnswerWith(0, media.Results{}, nil)}, Key: boardYouTubeKey,
		Name: youtubekind.Name, InSearch: true,
	})

	teardrop := media.Results{Tracks: []media.Track{{
		Source: source.LocalKey, Ref: "/music/teardrop.flac", Title: "Teardrop", Artist: "Massive Attack", Album: "Mezzanine",
		Duration: designtest.MinSec(5, 29),
	}}}

	return boardSearch(t, &searchBoard{
		members: members, query: "teardrop", rows: rows,
		asker: designtest.SearchAsker{
			Answers: map[string]search.Answer{
				source.LocalKey: {Results: teardrop, Took: 18 * time.Millisecond},
				navidromeKey:    {Err: search.ErrTimedOut, Took: 5 * time.Second},
				boardYouTubeKey: {Results: designtest.YouTubeSearchResults(), Took: 2800 * time.Millisecond},
			},
			Pending: []string{jellyfinKey},
		},
	})
}

// youtubeBoardLister returns the YouTube source's playlists the boards list: the account's 14
// playlists, each holding Liked Music's 412 videos.
//
// Returns:
//   - *designtest.PlaylistLister: the playlists.
func youtubeBoardLister() *designtest.PlaylistLister {
	return &designtest.PlaylistLister{Listing: designtest.YouTubePlaylistRows(), Tracks: designtest.LikedTracks()}
}
