// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/local/index"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/chrome"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/lineup"
	"github.com/nicholas-fedor/gofi/internal/tui/mocks"
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
	albumsview "github.com/nicholas-fedor/gofi/internal/tui/panel/albums"
)

// newBoardAlbums returns the Albums view of a design board, listing src in a window width wide and
// height high. Favorites only is offered, as on every board. The added times count from the boards'
// clock. The view has not loaded.
//
// Parameters:
//   - t: the test.
//   - src: the source the view lists.
//   - width: the window width.
//   - height: the window height.
//
// Returns:
//   - *albumsview.State: the view, showing the source.
func newBoardAlbums(t *testing.T, src *source.Connection, width, height int) *albumsview.State {
	t.Helper()

	log := zerolog.Nop()
	set := lineup.New(t.Context(), sourcelist.NewFollower([]source.Connection{withCapabilities(source.Connection{
		Browser: src.Browser, Searcher: nil, Err: nil, Key: src.Key, Name: src.Name, Kind: src.Key,
		Status: source.StatusUnchecked, InSearch: true, Sorts: src.Sorts,
	})}))

	s := albumsview.New(&panel.Runtime{
		Player: mocks.NewMockControls(t),
		Lineup: albumsBoardLineup{
			Tab: set.Tab(sourcelist.CountAlbums, &log, albumsview.Title),
		},
		Favorites: boardFavorites(src),
		Call:      testCall(t),
		Load:      nil,
		State:     nil,
		Gone:      nil,
		Now:       library.BoardNow,
	})

	// The panel is measured before the source shows, which drops what the measure asked for.
	s.Resize(layout.Rect{Col: 0, Row: 0, Width: chrome.MainPanel(width, height).Width, Height: chrome.PanelHeight(height)})
	s.Show()

	return s
}

// albumsBoardLineup is the lineup of a board's Albums view: the board's one source, whose source menu
// offers the sources the source menu boards list.
type albumsBoardLineup struct {
	lineup.Tab
}

// Choices returns the sources the source menu boards list.
func (albumsBoardLineup) Choices() []sourcelist.Choice {
	return designMenu()
}

// boardFavorites returns the favorites a board's Favorites only lists: every album src lists when
// it lists them from memory, and none otherwise.
//
// Parameters:
//   - src: the source the board lists.
//
// Returns:
//   - panel.FavoriteLister: the favorites.
func boardFavorites(src *source.Connection) panel.FavoriteLister {
	files, ok := src.Browser.(*library.AlbumsBrowser)
	if !ok {
		return &library.AlbumsBrowser{}
	}

	return files
}

// boardAlbumsView returns the Albums view of a design board with the pages around the cursor
// loaded from files, listed as the source with key and name, which offers sorts.
//
// Parameters:
//   - t: the test.
//   - key: the key of the source.
//   - name: the display name of the source.
//   - sorts: the orders the source offers.
//   - files: the source's albums.
//   - width: the window width.
//   - height: the window height.
//
// Returns:
//   - *albumsview.State: the view.
func boardAlbumsView(
	t *testing.T, key, name string, sorts []catalog.AlbumSort, files *library.AlbumsBrowser, width, height int,
) *albumsview.State {
	t.Helper()

	s := newBoardAlbums(t, &source.Connection{Browser: files, Key: key, Name: name, Sorts: sorts}, width, height)
	settleAlbums(t, s, s.Load())

	return s
}

// localBoardAlbums returns the Albums view of the full layout boards: the local files' albums,
// loaded around the cursor, with Moon Safari, the third album, under it.
//
// Parameters:
//   - t: the test.
//   - width: the window width.
//   - height: the window height.
//
// Returns:
//   - *albumsview.State: the view.
func localBoardAlbums(t *testing.T, width, height int) *albumsview.State {
	t.Helper()

	files := &library.AlbumsBrowser{Listing: library.BoardAlbums(), Total: library.AlbumsCount}
	s := boardAlbumsView(t, source.LocalKey, localName, index.AlbumSorts(), files, width, height)

	settleAlbums(t, s, clickAlbums(t, s, albumsview.RowZone{Index: library.AlbumsCursor}))

	return s
}

// clickAlbums hands a click to the Albums view, failing the test when the view does not take it.
//
// Parameters:
//   - t: the test.
//   - s: the view.
//   - tag: the tag of the zone.
//
// Returns:
//   - tea.Cmd: the command the click starts.
func clickAlbums(t *testing.T, s *albumsview.State, tag any) tea.Cmd {
	t.Helper()

	cmd, ok := s.Click(tag)
	if !ok {
		t.Fatalf("the Albums view takes %#v", tag)
	}

	return cmd
}

// settleAlbums runs cmd and every command it leads to, handing each message to the Albums view,
// so the pages it asks for land.
//
// Parameters:
//   - t: the test.
//   - s: the view.
//   - cmd: the command, or nil.
func settleAlbums(t *testing.T, s *albumsview.State, cmd tea.Cmd) {
	t.Helper()

	pending := []tea.Cmd{cmd}

	for len(pending) > 0 {
		next := pending[0]
		pending = pending[1:]

		if next == nil {
			continue
		}

		switch msg := next().(type) {
		case nil:
			// The command delivered nothing.
		case tea.BatchMsg:
			pending = append(pending, msg...)
		default:
			follow, _ := s.Update(msg)
			pending = append(pending, follow)
		}
	}
}

// pageFailedAlbums returns the Albums view of the board whose sixth page failed:
//   - the server's first five pages loaded, as the cursor going to their last row asks for each
//     next one.
//   - the cursor on Disintegration, the third row shown.
//   - the failure on the last row shown.
//
// Parameters:
//   - t: the test.
//   - src: the board's source, whose browser the view's pages come from in place of its own.
//   - width: the window width.
//   - height: the window height.
//
// Returns:
//   - *albumsview.State: the view.
func pageFailedAlbums(t *testing.T, src *source.Connection, width, height int) *albumsview.State {
	t.Helper()

	files := &library.AlbumsBrowser{
		Listing: library.PageFailedAlbums(), Total: catalog.TotalUnknown, FailFrom: library.PageFailedLoaded,
	}
	s := boardAlbumsView(t, src.Key, src.Name, src.Sorts, files, width, height)

	for range library.PageFailedLoaded / paging.DefaultPageSize {
		cmd, _ := s.Key("G", "")
		settleAlbums(t, s, cmd)
	}

	settleAlbums(t, s, clickAlbums(t, s, albumsview.RowZone{Index: library.PageFailedLoaded}))
	settleAlbums(t, s, clickAlbums(t, s, albumsview.RowZone{Index: 490}))

	return s
}

// boardSize returns the window size a design board shows, from the size its name ends with, such
// as 80x24, or 120x36 for a board whose name names none.
//
// Parameters:
//   - board: the board's name.
//
// Returns:
//   - int: the width.
//   - int: the height.
func boardSize(board string) (int, int) {
	for part := range strings.SplitSeq(board, "-") {
		width, height, ok := strings.Cut(part, "x")
		if !ok {
			continue
		}

		w, errW := strconv.Atoi(width)
		h, errH := strconv.Atoi(height)

		if errW == nil && errH == nil {
			return w, h
		}
	}

	return layout.FullMinWidth, 36
}
