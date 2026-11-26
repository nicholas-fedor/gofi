// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/local/index"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	radiotest "github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	playlistsview "github.com/nicholas-fedor/gofi/internal/tui/panel/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/playlists/addto"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/tablist"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/upnext"
)

// designView returns the TUI state of a design board that waits on a change to its design.
//
// It draws the board from the screen's regions rather than the whole TUI, as the board shows a
// state the TUI does not reach. Every other board runs the whole TUI through the rig. Each of
// these boards waits on its own change:
//   - the Appearance boards with the theme list wait on a redraw in Penpot. They list nine themes,
//     and the TUI lists every built-in theme.
//   - the Radio list boards wait on a redraw in Penpot. Their Decoder column plays AAC through
//     ffmpeg and shows HLS/AAC as needing ffmpeg, while the Radio view reads both from whether gofi
//     has ffmpeg and leaves the cell of a codec it does not know blank. They also keep an order of
//     their own, and the stations library lists the stations by name.
//   - the boards of gofi's own lists and the Add to playlist menu wait on a sort picker for gofi's
//     own playlists. They list Late Night first, and the playlists library lists them by name.
func designView(t *testing.T, file string) boardView {
	t.Helper()

	return registered(t, designBoard(t, file))
}

// designBoard returns the TUI state a design board shows, as [designView] describes it, before
// its tabs and the views in the open tab's place are handed their owners.
//
// Parameters:
//   - t: the test.
//   - file: the board's file, whose name chooses the board.
//
// Returns:
//   - boardState: the state.
func designBoard(t *testing.T, file string) boardState {
	t.Helper()

	board := strings.TrimSuffix(filepath.Base(file), ".txt")
	width, height := boardSize(board)

	vw := boardState{
		dialogs: boardDialogs(),
		views: tablist.Views{
			Lists: playlistsview.New(&panelview.Runtime{
				Ctx: t.Context(), Run: nil, Player: nil, Lineup: nil, Favorites: nil, Call: nil, Load: nil, State: nil,
				Gone: nil, Now: nil,
			}, playlistsview.Deps{Sources: boardPlaylistLineup(func() []playlistsview.Source { return nil })}),
			Queue: queue.New(&panelview.Runtime{Player: nil, Call: nil, State: nil, Gone: nil}),
			AddTo: addto.New(addto.Deps{
				Library: nil, Run: nil, Sources: nil, Toasts: nil, Log: nil, Changed: nil, Covered: nil,
			}),
			Artists: nil, Albums: nil, Tracks: nil, Radio: nil, Sources: nil, Search: nil, NowPlaying: nil,
		},
		lineup: designMenu(),
		active: 0,
		upNext: upnext.New(table.NewQueueCursor(nil, nil, nil), nil, nil),
		search: nil, nowPlaying: nil, settings: nil, tab: panelview.TabAlbums, width: width, height: height,
	}
	src := source.Connection{
		Browser: &library.AlbumsBrowser{}, Key: source.LocalKey, Name: localName, Sorts: index.AlbumSorts(),
	}

	if strings.HasPrefix(board, "albums-80x24-") {
		src.Key, src.Name = designtest.ServerKey, boardServerName
	}

	vw.views.Albums = newBoardAlbums(t, &src, width, height)

	if radioBoard(t, &vw, board) || favoritesBoard(t, &vw, board) || ownListsBoard(t, &vw, board) ||
		themeSavedBoard(t, &vw, board) {
		return vw
	}

	switch board {
	case "settings-appearance-120x36":
		vw.settings = boardSettings(t)
	case "radio-120x36":
		st := radiotest.ScreenPlayback()
		vw.tab = panelview.TabRadio
		vw.views.Radio = radioBoardView(t, &st)
	default:
		require.Failf(t, "the board is not built", "the rig builds %s, or the board is listed above", board)
	}

	return vw
}

// designMenu returns the sources the source menu boards list: the local files and Navidrome
// connected with the counts the boards show, Navidrome at its host, Jellyfin not checked yet,
// and Plex waiting to be signed in to.
func designMenu() []sourcelist.Choice {
	return []sourcelist.Choice{
		{Key: source.LocalKey, Name: localName, Count: menuLocalCount, Status: source.StatusConnected, Counted: true},
		{Key: "jellyfin:1", Name: "Jellyfin", Count: 0, Status: source.StatusUnchecked, Counted: false},
		{
			Key: designtest.ServerKey, Name: boardServerName, Host: boardServerHost, Count: menuServerCount,
			Status: source.StatusConnected, Counted: true,
		},
		{Key: "plex:2", Name: "Plex", Count: 0, Status: source.StatusSignIn, Counted: false},
	}
}
