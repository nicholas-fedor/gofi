// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"slices"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	playliststest "github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	confirmdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/confirm"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/playlistname"
	playlistsview "github.com/nicholas-fedor/gofi/internal/tui/panel/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/playlists/detail"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// ownBoard sets up the TUI state of the Playlists boards of gofi's own lists, which play Dissolved
// Girl from YouTube:
//   - the gofi board, which lists Favorites, Recently played and four playlists with the cursor on
//     Late Night.
//   - the same with the New playlist dialog open on Trip Hop.
//   - the Favorites and Recently played details.
//   - Late Night's detail, with three of its entries favorites, and with the Rename playlist dialog
//     or the dialog that asks before it is deleted open over it.
//
// Parameters:
//   - t: the test.
//   - vw: the state to set up.
//   - board: the board's name.
//
// Returns:
//   - bool: whether board is one of them.
func ownBoard(t *testing.T, vw *boardState, board string) bool {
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
	case "playlist-detail-120x36-favorites":
		vw.views.Lists = boardFavoritesLists(t)
	case "playlist-detail-120x36-recently-played":
		vw.views.Lists = boardRecentLists(t)
	case "playlist-detail-120x36-gofi", "playlist-detail-120x36-rename", "playlist-detail-120x36-delete":
		vw.views.Lists = ownBoardLists(t, width, height, playliststest.OwnCursor)
		openBoardPlaylist(t, vw.views.Lists, 6)
		markTracks(vw, slices.Collect(vw.views.Lists.Tracks()), "Hyperballad", "Unfinished Sympathy", "Roygbiv")
		lateNightDialogs(vw, board)
	default:
		return false
	}

	vw.lineup = playlistsLineup()
	vw.tab, vw.active = panelview.TabPlaylists, -1

	if board != "playlists-120x36-gofi" && board != "playlists-120x36-new-playlist" {
		markPlaying(t, vw, stateFor(board+".txt"))
	}

	return true
}

// ownBoardLists returns the Playlists view of the boards of gofi's own lists, of a board of width
// by height cells: Favorites, Recently played and the user's four playlists, with the cursor on a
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

// boardFavoritesLists returns the Playlists view of the Favorites board: the Favorites detail with
// its 148 favorites, the cursor on Mezzanine.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *playlistsview.State: the view.
func boardFavoritesLists(t *testing.T) *playlistsview.State {
	t.Helper()

	lists := ownBoardLists(t, layout.FullMinWidth, 36, 0)
	openBoardPlaylist(t, lists, 6)

	return lists
}

// boardRecentLists returns the Playlists view of the Recently played board: the Recently played
// detail with its 1,204 plays, the cursor on Glory Box.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *playlistsview.State: the view.
func boardRecentLists(t *testing.T) *playlistsview.State {
	t.Helper()

	lists := ownBoardLists(t, layout.FullMinWidth, 36, 1)
	openBoardPlaylist(t, lists, 5)

	return lists
}

// lateNightDialogs opens the dialog of Late Night's boards that show one: Rename playlist with
// its name in the field, or the dialog that asks before it is deleted.
//
// Parameters:
//   - vw: the state, which shows Late Night's detail.
//   - board: the board's name.
func lateNightDialogs(vw *boardState, board string) {
	late, _ := vw.views.Lists.Opened()

	switch board {
	case "playlist-detail-120x36-rename":
		showDialog(vw, playlistname.NewRename(playlistname.Deps{Save: nil, Done: nil, Run: nil}, late.Title))
	case "playlist-detail-120x36-delete":
		line := format.Join(caption.PlaylistCount(source.PlaylistsKey, late.Tracks), detail.LengthText(late.Duration))
		showDialog(vw, confirmdialog.Panel{Dialog: confirmdialog.New("Delete "+late.Title, "Delete",
			[]confirmdialog.Line{{Text: line, Tone: theme.TextMuted}}, nil)})
	default:
		// The gofi playlist board shows no dialog.
	}
}
