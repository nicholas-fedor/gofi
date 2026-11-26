// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"testing"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/source"
	playliststest "github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/playlistname"
	playlistsview "github.com/nicholas-fedor/gofi/internal/tui/panel/playlists"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// ownListsBoard sets up the TUI state of the Playlists boards that list gofi's own lists, which play
// Dissolved Girl from YouTube:
//   - the gofi board, which lists Favorites, Recently played and four playlists with the cursor on
//     Late Night.
//   - the same with the New playlist dialog open on Trip Hop.
//
// Parameters:
//   - t: the test.
//   - vw: the state to set up.
//   - board: the board's name.
//
// Returns:
//   - bool: whether board is one of them.
func ownListsBoard(t *testing.T, vw *boardState, board string) bool {
	t.Helper()

	width, height := boardSize(board)

	switch board {
	case "playlists-120x36-gofi":
		vw.views.Lists = ownBoardLists(t, width, height, playliststest.OwnCursor)
	case "playlists-120x36-new-playlist":
		vw.views.Lists = ownBoardLists(t, width, height, playliststest.OwnCursor)

		dialog := playlistname.NewCreate(playlistname.Deps{Save: nil, Done: nil, Run: nil})
		dialog.Paste("Trip Hop")
		showDialog(vw, dialog)
	default:
		return false
	}

	vw.lineup = playlistsLineup()
	vw.tab, vw.active = panelview.TabPlaylists, -1

	return true
}

// ownBoardLists returns the Playlists view of the boards of gofi's own lists, of a board of width
// by height cells.
//
// The view lists Favorites, Recently played and the user's four playlists, with the cursor on a
// row. Favorites, Recently played and Late Night hold the boards' rows.
//
// Parameters:
//   - t: the test.
//   - width: the board's width.
//   - height: the board's height.
//   - cursor: the row under the cursor.
//
// Returns:
//   - *playlistsview.State: the view.
func ownBoardLists(t *testing.T, width, height, cursor int) *playlistsview.State {
	t.Helper()

	own := playlistsview.Source{
		Lists: &playliststest.PlaylistLister{
			Listing: playliststest.OwnPlaylistRows(), Favs: playliststest.BoardFavorites(), Plays: playliststest.BoardPlays(),
		},
		Key: source.PlaylistsKey, Name: source.PlaylistsKey,
	}
	lib := &playliststest.PlaylistLibrary{
		Rows: map[int64][]playlists.Entry{playliststest.LateNightID: playliststest.LateNightEntries()},
	}

	return boardPlaylistsView(t, width, height, own, lib, cursor)
}
