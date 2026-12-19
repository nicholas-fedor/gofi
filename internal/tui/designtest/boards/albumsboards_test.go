// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"testing"
	"time"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/motion"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// albumsBoards returns how the rig builds the Albums boards:
//   - the boards of the local files, with Moon Safari, the third album, under the cursor, and with
//     or without the source or sort menu open, with the sidebar in focus, or as cards with
//     Jellyfin offline.
//   - the 120x36 board of the sort menu, which lists Navidrome's albums, with Genre… and Decade…
//     in it, with the menu of Navidrome's genres in its place, and with Trip hop's albums listed.
//   - the 80x24 boards of Navidrome loading its first or second page, or failing to load its
//     first or its sixth page.
//   - the 80x24 board of one artist's local albums.
//   - the 120x36 board with the pointer over Dummy, the second album.
//   - the 80x24 board with a long title playing, scrolling in the player.
//
// Every board but the 80x24 ones counts Navidrome's albums in the sidebar, as Navidrome was listed
// once before the local files.
//
// Parameters:
//   - board: the board's name.
//
// Returns:
//   - boardBuild: the build, or nil.
//   - bool: whether board is one of them.
func albumsBoards(board string) (boardBuild, bool) {
	switch board {
	case "albums-120x36-playing", "albums-200x50-playing", "compact-albums-80x24":
		return localAlbumsBoard(), true
	case "albums-80x24-source-menu", "albums-120x36-source-menu", "albums-200x50-source-menu":
		// The menu opens on Local.
		return localAlbumsBoard(keymap.SourceMenu), true
	case "albums-80x24-sort-menu":
		return localAlbumsBoard(keymap.SortMenu), true
	case "albums-120x36-context-menu":
		return albumsContextBoard, true
	case "albums-120x36-hover":
		return hoverBoard, true
	case "albums-80x24-marquee":
		return marqueeBoard, true
	case "albums-120x36-sidebar-focus":
		// shift+tab hands the sidebar the focus, with its cursor on the open view's row, Albums.
		// The cursor goes three rows down, to Queue.
		return localAlbumsBoard(keymap.PrevFocus, keymap.Down, keymap.Down, keymap.Down), true
	case "albums-grid-120x36":
		return gridBoard, true
	case "albums-120x36-sort-menu":
		return serverSortBoard, true
	case "albums-120x36-sort-menu-browse":
		return shelfBoard(keymap.Down, keymap.Down, keymap.SortMenu), true
	case "albums-120x36-genre-menu":
		return shelfBoard(keymap.Down, keymap.Down, keymap.SortMenu, genreEntry, keymap.Enter), true
	case "albums-120x36-genre":
		return shelfBoard(keymap.Down, keymap.Down, keymap.SortMenu, genreEntry, keymap.Enter, tripHopEntry,
			keymap.Enter), true
	case "albums-80x24-first-page-loading":
		return firstPageBoard, true
	case "albums-80x24-load-failed":
		return serverAlbumsBoard(&library.AlbumsBrowser{Err: errWindowLoad, Total: catalog.TotalUnknown}), true
	case "albums-80x24-page-failed":
		// G goes to the last row that loaded, which asks for the next page, five times over. The
		// sixth page fails, and the sixth G goes to the failure row. Disintegration, the third row
		// shown, is ten rows up from it.
		files := &library.AlbumsBrowser{
			Listing: library.PageFailedAlbums(), Total: catalog.TotalUnknown, FailFrom: library.PageFailedLoaded,
		}

		return serverAlbumsBoard(files, repeat(keymap.ListBottom, library.PageFailedLoaded/catalog.DefaultPageSize+1),
			repeat(keymap.Up, 10)), true
	case "albums-80x24-rows-loading":
		// The cursor goes to row 107, past the first page. It then goes back to Tomorrow’s Harvest,
		// the third row shown, with the second page still loading.
		return rowsLoadingBoard, true
	case "albums-80x24-artist":
		return artistAlbumsBoard, true
	default:
		return nil, false
	}
}

// localAlbumsBoard returns the build of a board of the local files' albums, after which the keys
// are pressed.
//
// Moon Safari, the third album, is under the cursor.
//
// Parameters:
//   - keys: the keys, such as ctrl+s to open the source menu.
//
// Returns:
//   - boardBuild: the build.
func localAlbumsBoard(keys ...string) boardBuild {
	return func(t *testing.T, board string, width, height int) *rig.Rig {
		t.Helper()

		r := shownBoard(t, board, width, height)
		countServer(r)
		r.Press(keymap.Down, keymap.Down)
		r.Press(keys...)

		return r
	}
}

// albumsContextBoard builds the board of the local files' albums with a right click on Moon Safari,
// the row under the cursor, which opens the album's context menu below the pointer.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI.
func albumsContextBoard(t *testing.T, board string, width, height int) *rig.Rig {
	t.Helper()

	r := localAlbumsBoard()(t, board, width, height)
	r.RightClick(contextCol, albumsContextRow)

	return r
}

// gridBoard builds the grid board of the local files' albums as cards, with Jellyfin offline.
//
// Moon Safari, the third album, is highlighted.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI.
func gridBoard(t *testing.T, board string, width, height int) *rig.Rig {
	t.Helper()

	srcs := designSources()
	srcs[1].Status = source.StatusOffline

	r := openBoard(t, board, width, height, designConfig(t, srcs))
	countServer(r)
	r.Press(keymap.Down, keymap.Down, keymap.ViewToggle)

	return r
}

// serverSortBoard builds the 120x36 board of the sort menu, with Navidrome listing the Albums
// boards' albums.
//
// Moon Safari, the third album, is highlighted. The sort menu is open on recently added. The
// playing album plays from the local files, so it shows no marker there.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI.
func serverSortBoard(t *testing.T, board string, width, height int) *rig.Rig {
	t.Helper()

	albums := library.BoardAlbums()
	for i := range albums {
		albums[i].Source = designtest.ServerKey
	}

	r := openBoard(t, board, width, height, designConfig(t, withServer(&library.AlbumsBrowser{Listing: albums, Total: menuServerCount})))
	showServer(r)
	r.Press(keymap.Down, keymap.Down, keymap.SortMenu)

	return r
}

// serverAlbumsBoard returns the build of an 80x24 board of Navidrome's albums, listed from files,
// after which the keys of each group are pressed.
//
// Parameters:
//   - files: Navidrome's albums.
//   - keys: the groups of keys.
//
// Returns:
//   - boardBuild: the build.
func serverAlbumsBoard(files *library.AlbumsBrowser, keys ...[]string) boardBuild {
	return func(t *testing.T, board string, width, height int) *rig.Rig {
		t.Helper()

		r := openBoard(t, board, width, height, designConfig(t, withServer(files)))
		showServer(r)

		for _, group := range keys {
			r.Press(group...)
		}

		return r
	}
}

// firstPageBoard builds the board of Navidrome's first page loading.
//
// The source menu makes Navidrome active, and the first page of its albums is still loading.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI.
func firstPageBoard(t *testing.T, board string, width, height int) *rig.Rig {
	t.Helper()

	r := shownBoard(t, board, width, height)
	r.Press(keymap.SourceMenu, keymap.Down, keymap.Down)
	r.Update(r.Pressed(keymap.Enter))

	return r
}

// rowsLoadingBoard builds the board of Navidrome's second page loading.
//
// The server's pages after the first take a minute to arrive. Once the TUI has started, the rig
// leaves each command that waits on a timer waiting. The second page is still loading when the
// board shows. The cursor goes to row 107, past the first page. It then goes back to Tomorrow’s
// Harvest, the third row shown.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI.
func rowsLoadingBoard(t *testing.T, board string, width, height int) *rig.Rig {
	t.Helper()

	files := &library.AlbumsBrowser{Listing: library.RowsLoadingAlbums(), Total: library.RowsLoadingTotal, Slow: time.Minute}
	r := openBoard(t, board, width, height, designConfig(t, withServer(files)))
	r.HoldTimers()
	r.Send(motion.SettingMsg{On: true})
	showServer(r)
	inFlight(r, repeat(keymap.Down, 106)...)
	inFlight(r, repeat(keymap.Up, 10)...)

	return r
}

// artistAlbumsBoard builds the board of Boards of Canada's local albums, opened as a search asks.
//
// Geogaddi, the third album, is highlighted.
//
// Parameters:
//   - t: the test of the bubble.
//   - board: the board's name.
//   - width: the board's width.
//   - height: the board's height.
//
// Returns:
//   - *rig.Rig: the TUI.
func artistAlbumsBoard(t *testing.T, board string, width, height int) *rig.Rig {
	t.Helper()

	srcs := designSources()
	srcs[0] = designSource(&library.AlbumsBrowser{
		ByArtist: map[string][]catalog.Album{library.AlbumsArtist: library.ArtistAlbums()},
	}, source.LocalKey, localName, "", srcs[0].Sorts, source.StatusConnected)

	r := openBoard(t, board, width, height, designConfig(t, srcs))
	r.Send(panelview.OpenArtistMsg{Artist: catalog.Artist{
		Source: source.LocalKey, Ref: library.AlbumsArtist, Name: library.AlbumsArtist, Albums: 0,
	}})
	r.Press(keymap.Down, keymap.Down)

	return r
}
