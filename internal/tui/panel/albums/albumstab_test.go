// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums_test

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/queue/queuetest"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/detail"
	"github.com/nicholas-fedor/gofi/internal/tui/components/grid"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	playliststest "github.com/nicholas-fedor/gofi/internal/tui/designtest/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// fullTop is the row the main panel's top border takes in the full layout.
const fullTop = 1

// TestAlbumsKey covers the keys of the Albums tab in the TUI.
//
// The sort menu key opens the view's sort menu. esc leaves an artist's albums through the TUI, or
// does nothing on every album.
func TestAlbumsKey(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := tabsRig(t, 80, 24, rig.ListingBrowser(source.LocalKey, 30, 30))
		closed := r.Lines()

		r.Press(keymap.SortMenu)
		assert.NotEqual(t, closed, r.Lines(), "the sort menu shows")

		r.Press(keymap.Esc)
		assert.Equal(t, closed, r.Lines(), "esc closes the sort menu")

		r.Send(panelview.OpenArtistMsg{Artist: catalog.Artist{Source: source.LocalKey, Ref: "ar-1", Name: "Air"}})
		require.Contains(t, r.Lines()[0], "Albums › Air")

		r.Press(keymap.Esc)
		assert.NotContains(t, r.Lines()[0], "Air", "esc leaves the artist's albums")
	})
}

// TestAlbumsPointer covers the clicks, double-clicks and wheel steps the pointer gives the Albums
// view, which takes its own zones and leaves the others.
//
// The Search view shows over the Albums tab, and the Albums view is offered each zone first. The
// Search view's scope and result rows act only while the Albums view leaves them.
func TestAlbumsPointer(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		files := rig.ListingBrowser(source.LocalKey, 30, 30)
		srcs := rig.Over(files)
		srcs[0].Searcher = &library.Searcher{Reply: library.AnswerWith(0, library.SearchResults(), nil)}

		r := rig.New(t, &rig.Config{Settings: nil, Options: nil, Sources: srcs})
		r.Size(80, 24)

		col, row := albumRow(t, r, 3)
		r.ClickAlone(col, row)
		assert.Equal(t, 3, listCursor(t, r))

		r.Wheel(col, row, tea.MouseWheelDown)
		assert.Equal(t, 3, listCursor(t, r), "the wheel leaves the cursor on its album")

		_, top := albumRow(t, r, 0)
		assert.True(t, selected(t, r.Rows()[top], col), "the list scrolled 3 rows, to the cursor's album")

		r.Wheel(col, top, tea.MouseWheelUp)

		col, row = albumRow(t, r, 1)
		r.DoubleClick(col, row)
		assert.Equal(t, []string{"1"}, files.Refs, "the double-click opens the album under the cursor")

		r.Press(keymap.Esc)
		assert.Equal(t, 1, listCursor(t, r))

		r.Press(keymap.Search, "a", "i", "r")
		require.Contains(t, r.Lines()[0], "all sources ▾")

		col, row = r.Cell("Geogaddi")
		before := selectedRows(t, r, col)
		require.Len(t, before, 1, "the Search view's cursor shows on one row")

		r.Wheel(col, row, tea.MouseWheelDown)
		assert.Equal(t, before, selectedRows(t, r, col), "the wheel leaves the Search view's cursor on its result")

		r.Ctrl.EXPECT().Play(mock.Anything, mock.Anything, mock.Anything).Return(nil).Once()

		col, row = r.Cell("Roygbiv")
		r.DoubleClick(col, row)

		r.ClickText("all sources ▾")
		assert.Contains(t, r.Lines()[0], "Local ▾", "a click on the scope searches the next one")
		assert.Equal(t, []string{"1"}, files.Refs)
	})
}

// TestAlbumGridInModel covers the grid in the TUI:
//   - each window size fits it to the main panel.
//   - v shows it.
//   - the arrows move between its cards rather than seek.
//   - enter opens the album under the cursor as the list does.
//   - the album detail keeps v from the grid.
//   - a tab key closes the detail back to the grid.
//   - shift and an arrow still seek.
//   - v goes back to the list.
func TestAlbumGridInModel(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, files := compactRig(t)

		// sizes lists each window size with the cards that fit its main panel.
		sizes := []struct {
			width, height int
			cols, rows    int
		}{
			{width: layout.FullMinWidth, height: 36, cols: 5, rows: 2},
			{width: 200, height: 50, cols: 7, rows: 3},
			{width: 80, height: 24, cols: 4, rows: 1},
		}

		for _, tt := range sizes {
			r.Size(tt.width, tt.height)

			// The grid shows for a moment, so its cards can be counted.
			r.Press(keymap.ViewToggle)
			require.True(t, gridShows(r))

			cols := gridCols(t, r, &files.Listing[0])
			rows := shownRows(t, r) / max(cols, 1)
			assert.Equal(t, [2]int{tt.cols, tt.rows}, [2]int{cols, rows}, "%dx%d", tt.width, tt.height)

			r.Press(keymap.ViewToggle)
			require.False(t, gridShows(r))
		}

		r.Press(keymap.ViewToggle)
		require.True(t, gridShows(r))
		assert.Contains(t, r.Frame(), "▦ Grid")

		// The mock expects no seek, so an arrow that seeks fails the test.
		r.Press(keymap.Right)

		at, _, _ := focusedCard(t, r, files.Listing)
		assert.Equal(t, 1, at)

		r.Press(keymap.Enter)
		require.True(t, detailShows(r))
		assert.Equal(t, "Dummy", openedTitle(r))

		r.Press(keymap.ViewToggle)
		assert.True(t, detailShows(r), "the album detail keeps v from the grid")

		r.Press(panelview.TabAlbums.Key())
		assert.False(t, detailShows(r))
		assert.True(t, gridShows(r), "the Albums tab goes back to the grid")

		r.Ctrl.EXPECT().Seek(mock.Anything, mock.Anything).Return(nil).Once()

		r.Press(keymap.JumpForward)

		r.Press(keymap.ViewToggle)
		assert.False(t, gridShows(r))
		assert.Equal(t, 1, listCursor(t, r), "the list keeps the grid's album")
	})
}

// TestGridCardZones covers the cards of the Albums grid at both layouts.
//
// A click selects a card, and a double-click opens its album. The wheel scrolls the grid a card
// row and leaves the cursor on its card.
func TestGridCardZones(t *testing.T) {
	t.Parallel()

	for _, size := range [][2]int{{120, 36}, {80, 24}} {
		synctest.Test(t, func(t *testing.T) {
			r, files, _ := mouseRig(t, size[0], size[1])
			r.ClickText("▦ Grid")

			col, row := r.Cell("Moon Safari")
			// A card's title sits below the outline and the art.
			r.ClickAlone(col, row-grid.CardTile().Rows)

			at, _, _ := focusedCard(t, r, files.Listing)
			assert.Equal(t, 2, at, "a click on the art selects, %dx%d", size[0], size[1])

			cols := gridCols(t, r, &files.Listing[0])

			r.Wheel(col, row, tea.MouseWheelDown)

			_, below := r.Cell(files.Listing[2+cols].Title)
			assert.Equal(t, row, below, "the wheel scrolls the grid a card row")

			r.Wheel(col, row, tea.MouseWheelUp)

			at, _, _ = focusedCard(t, r, files.Listing)
			assert.Equal(t, 2, at, "the cursor stays on its card")

			col, row = r.Cell("Dummy")
			r.DoubleClick(col, row)
			require.True(t, detailShows(r))
			assert.Equal(t, "Dummy", openedTitle(r))
		})
	}
}

// TestGridWheelBelowCards covers the wheel over the blank rows under the grid's last card row,
// which are too few for another row of cards. The wheel scrolls the grid there as it does over a
// card.
func TestGridWheelBelowCards(t *testing.T) {
	t.Parallel()

	for _, size := range [][2]int{{120, 36}, {80, 24}} {
		synctest.Test(t, func(t *testing.T) {
			r, files, _ := mouseRig(t, size[0], size[1])
			r.ClickText("▦ Grid")

			main := layout.MainPanel(size[0], size[1])
			col, blank := main.Col+main.Width/2, main.Row+main.Height-2
			inside := []rune(r.Lines()[blank])[main.Col : main.Col+main.Width]
			require.Empty(t, strings.Trim(string(inside), " │▐"), "the row is blank, %dx%d", size[0], size[1])

			_, row := r.Cell(files.Listing[0].Title)
			cols := gridCols(t, r, &files.Listing[0])

			r.Wheel(col, blank, tea.MouseWheelDown)

			_, below := r.Cell(files.Listing[cols].Title)
			assert.Equal(t, row, below, "the wheel scrolls the grid a card row, %dx%d", size[0], size[1])
		})
	}
}

// TestNoAlbumsRow covers a source whose listing has no albums.
//
// The list and the grid show one row in text-dim that says so, in place of a blank table.
func TestNoAlbumsRow(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := tabsRig(t, 120, 36, rig.ListingBrowser("local", 0, 0))
		rows := r.Lines()

		require.Contains(t, rows[4], "No albums yet")
		assert.Equal(t, designtest.StyleCode(t, designtest.Palette(t).Style(theme.TextDim, theme.Background, false)),
			designtest.StyleAt(t, r.Rows()[4], "No albums yet"), "the row is dim")

		r.Press(keymap.ViewToggle)
		assert.Contains(t, r.Frame(), "No albums yet", "the grid says so too")
	})
}

// detailModel builds the TUI at 120x36 over the board's local albums and a server.
//
// The local files list Mezzanine's tracks for any album, and the first page has loaded.
//
// Parameters:
//   - t: the test, inside a synctest bubble.
//
// Returns:
//   - *rig.Rig: the rig.
//   - *library.AlbumsBrowser: the local files' browser.
func detailModel(t *testing.T) (*rig.Rig, *library.AlbumsBrowser) {
	t.Helper()

	files := rig.ListingBrowser(source.LocalKey, 0, library.AlbumsCount)
	files.Listing, files.Tracks = library.BoardAlbums(), library.DetailTracks()

	r := browsingRig(t, files, rig.ListingBrowser("server:1", 30, 30))
	r.Size(120, 36)

	return r, files
}

// TestAlbumDetailInModel covers the album detail in the TUI:
//   - enter on an album opens it under the breadcrumb Albums › title and loads its tracks.
//   - enter plays from the track under the cursor.
//   - a adds that track and A the whole album.
//   - Play next in a track's context menu has that track play right after what plays.
//   - esc goes back to the album list where it was.
func TestAlbumDetailInModel(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, files := detailModel(t)
		items := queue.Of(library.DetailTracks())

		mock.InOrder(
			r.Ctrl.EXPECT().Play(mock.Anything, items, 1).Return(nil).Once(),
			r.Ctrl.EXPECT().Add(mock.Anything, items[1:2]).Return(nil).Once(),
			r.Ctrl.EXPECT().Add(mock.Anything, items).Return(nil).Once(),
		)

		r.Press(keymap.ListDown, keymap.Enter)

		require.True(t, detailShows(r))
		assert.Equal(t, []string{"1"}, files.Refs, "the detail loads Dummy, the album under the cursor")

		rows := r.Lines()
		assert.Contains(t, rows[0], "gofi › Albums › Dummy")
		assert.Contains(t, rows[fullTop], "╭─ Dummy ─")
		assert.Contains(t, strings.Join(rows, "\n"), "Dissolved Girl")

		for _, key := range []string{keymap.ListDown, keymap.Enter, keymap.Add, keymap.AddAlbum} {
			assert.Nil(t, press(r, key), key)
		}

		r.Ctrl.EXPECT().PlayNext(mock.Anything, items[5:6]).Return(nil).Once()
		r.RightClick(r.Cell("Dissolved Girl"))
		r.ClickText("Play next")

		r.Press(keymap.Esc)
		assert.False(t, detailShows(r))
		assert.Equal(t, 1, listCursor(t, r), "the list keeps its cursor")
		assert.Contains(t, r.Lines()[0], "gofi › Albums ")
	})
}

// TestCrumbClick covers a click on the breadcrumb's Albums while an album's detail shows, which goes
// back to the album list as esc does. A click on the current place does nothing.
func TestCrumbClick(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, _ := detailModel(t)

		r.Press(keymap.ListDown, keymap.Enter)
		require.True(t, detailShows(r))

		header := r.Lines()[0]
		require.Contains(t, header, "gofi › Albums › Dummy")

		r.Click(len([]rune(header[:strings.Index(header, "Dummy")])), 0)
		assert.True(t, detailShows(r), "the current place takes no click")

		r.Click(len([]rune(header[:strings.Index(header, "Albums")])), 0)
		assert.False(t, detailShows(r), "Albums goes back to the list")
		assert.Equal(t, 1, listCursor(t, r), "the list keeps its cursor")
	})
}

// TestAlbumDetailCloses covers the album detail closing on a tab key, the Albums key included.
//
// It also closes on a source switch, which drops its late tracks too. The keys of the album list,
// such as the source menu key, wait for it to close.
func TestAlbumDetailCloses(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, _ := detailModel(t)

		open := func() {
			t.Helper()

			r.Run(openDetail(t, r))
			require.True(t, detailShows(r))
		}

		open()
		r.Press(panelview.TabQueue.Key())
		assert.False(t, detailShows(r), "another view closes the detail")

		r.Press(panelview.TabAlbums.Key())
		open()
		r.Press(panelview.TabAlbums.Key())
		assert.False(t, detailShows(r), "the Albums key goes back to the list")

		open()

		shown := r.Lines()
		r.Press(keymap.SourceMenu)
		assert.Equal(t, shown, r.Lines(), "the source menu waits for the detail to close")

		late := r.Update(r.Key(keymap.Enter))
		require.NotNil(t, late)
		r.Press(keymap.Esc)

		late = openDetail(t, r)
		r.Press(keymap.NextSource)
		assert.False(t, detailShows(r), "a source switch closes the detail")
		assert.Contains(t, r.Lines()[fullTop], "source server 1 ▾")

		r.Run(late)
		assert.False(t, detailShows(r), "the late tracks open nothing")
	})
}

// TestAlbumDetailRefresh covers ctrl+r while the detail shows.
//
// The source's listing and the album's tracks load again in a new generation, and an answer from
// the old one is dropped.
func TestAlbumDetailRefresh(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, files := detailModel(t)

		stale := openDetail(t, r)
		require.NotNil(t, stale)

		r.Press(keymap.Refresh)
		assert.Equal(t, []string{"0"}, files.Refs, "the refresh loads the album again")
		assert.Equal(t, "Angel", trackCursor(t, r))

		files.Err = errRefused
		r.Run(stale)

		assert.Equal(t, "Angel", trackCursor(t, r), "the old generation's answer is dropped")
		assert.NotContains(t, r.Frame(), table.FailedCopy)
	})
}

// TestAlbumDetailReports covers the tracks the detail loads setting the status of their source,
// with a failure marking it offline and showing the failure row.
func TestAlbumDetailReports(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, files := detailModel(t)
		files.Err = errRefused

		r.Press(keymap.Enter)

		frame := r.Frame()
		assert.Regexp(t, `× Local +offline`, frame)
		assert.Contains(t, frame, style.GlyphFailed+table.FailedCopy)
	})
}

// openDetail opens the album detail of the album under the cursor without loading its tracks.
//
// It presses enter on the Albums tab and does not run the command that loads the tracks.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//
// Returns:
//   - tea.Cmd: the command that loads the tracks.
func openDetail(t *testing.T, r *rig.Rig) tea.Cmd {
	t.Helper()

	open := r.Update(r.Key(keymap.Enter))
	require.NotNil(t, open, "enter opens the album detail")
	require.True(t, detailShows(r))

	return open
}

// detailShows reports whether the Albums view shows its album detail, whose back hint the frame
// then shows.
//
// Parameters:
//   - r: the rig.
//
// Returns:
//   - bool: whether it does.
func detailShows(r *rig.Rig) bool {
	return strings.Contains(r.Frame(), detail.BackHint)
}

// openedTitle returns the title of the album the Albums view's detail shows, the last part of the
// breadcrumb on the frame's top row.
//
// Parameters:
//   - r: the rig.
//
// Returns:
//   - string: the title.
func openedTitle(r *rig.Rig) string {
	trail, _, _ := strings.Cut(strings.TrimSpace(r.Lines()[0]), "  ")
	crumbs := strings.Split(trail, " › ")

	return crumbs[len(crumbs)-1]
}

// TestAlbumDetailMarks covers the album detail drawn with the marks.
//
// The album's title and each favorite track take the favorite's mark.
func TestAlbumDetailMarks(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		album := library.DetailAlbum()
		track := library.DetailTracks()[0]
		item := queue.ItemOf(track)
		favs := favoritesOf(t)

		favAlbum := favorites.FromAlbum(&album)
		favTrack, err := favorites.Resolve(t.Context(), nil, nil, &favorites.Subject{Play: &item})
		require.NoError(t, err)

		for _, fav := range []favorites.Favorite{favAlbum, favTrack} {
			_, err = favs.Toggle(t.Context(), []favorites.Favorite{fav})
			require.NoError(t, err)
		}

		files := rig.ListingBrowser(album.Source, 0, 0)
		files.Tracks = library.DetailTracks()

		r := rig.New(t, &rig.Config{
			Settings: nil, Options: func(opts *assembly.Options) { opts.Favorites = favs }, Sources: rig.Over(files),
		})
		r.Size(layout.FullMinWidth, 36)
		r.Send(panelview.OpenAlbumMsg{Album: album})
		r.ClickText(library.DetailTracks()[library.DetailCursor].Title)

		area := library.DetailPanel()
		rows := r.Lines()
		assert.Contains(t, rows[area.Row+2], "Mezzanine "+style.GlyphFavorite)
		assert.Contains(t, rows[area.Row+13], style.EdgeVertical+style.GlyphFavorite+"  1  Angel")
	})
}

// TestDetailButtons covers the album detail's buttons:
//   - Play plays the album from its first track.
//   - Shuffle turns shuffle on and then does the same.
//   - Add to queue adds the album.
//   - the back hint goes back to the album list.
func TestDetailButtons(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, _, _ := mouseRig(t, 120, 36)
		col, row := r.Cell("Mezzanine")

		r.DoubleClick(col, row)
		require.True(t, detailShows(r))
		r.ClickText("Teardrop")

		album := mock.MatchedBy(func(items []queue.Item) bool { return len(items) == len(library.DetailTracks()) })

		mock.InOrder(
			r.Ctrl.EXPECT().Play(mock.Anything, album, 0).Return(nil).Once(),
			r.Ctrl.EXPECT().SetShuffle(mock.Anything, true).Return(nil).Once(),
			r.Ctrl.EXPECT().Play(mock.Anything, album, 0).Return(nil).Once(),
			r.Ctrl.EXPECT().Add(mock.Anything, album).Return(nil).Once(),
		)

		r.ClickText(style.GlyphPlay + " Play")
		r.ClickText(style.GlyphShuffle + " Shuffle")
		r.ClickText("+ Add to queue")

		r.ClickText(detail.BackHint)
		assert.False(t, detailShows(r))
	})
}

// TestDetailButtonsBeforeTracks covers the buttons while the tracks have not loaded, which do
// nothing.
func TestDetailButtonsBeforeTracks(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, files, _ := mouseRig(t, 120, 36)
		files.Tracks = nil

		col, row := r.Cell("Mezzanine")
		r.DoubleClick(col, row)
		require.True(t, detailShows(r))

		for _, button := range []string{style.GlyphPlay + " Play", style.GlyphShuffle + " Shuffle", "+ Add to queue"} {
			col, row = r.Cell(button)
			assert.Nil(t, r.Update(tea.MouseClickMsg{X: col, Y: row, Button: tea.MouseLeft, Mod: 0}), button)
		}
	})
}

// TestDetailRowZones covers the tracks of the album detail.
//
// A click selects a track, and the wheel leaves the cursor on it, as every track fits. A
// double-click plays the album from the track.
func TestDetailRowZones(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, _, _ := mouseRig(t, 120, 36)
		col, row := r.Cell("Mezzanine")

		r.DoubleClick(col, row)
		require.True(t, detailShows(r))

		r.ClickText("Teardrop")
		assert.Equal(t, "Teardrop", trackCursor(t, r))

		col, row = r.Cell("Teardrop")
		r.Wheel(col, row, tea.MouseWheelDown)
		assert.Equal(t, "Teardrop", trackCursor(t, r))

		r.Ctrl.EXPECT().Play(mock.Anything, mock.AnythingOfType("[]queue.Item"), 1).Return(nil).Once()

		col, row = r.Cell("Risingson")
		r.DoubleClick(col, row)
		assert.Equal(t, "Risingson", trackCursor(t, r))
	})
}

// TestRandomSampleTotal covers the window holding a random listing.
//
// A later offset returns an empty page with an unknown total. That page never moves the total the
// sample at offset 0 reports, whichever is stored first.
func TestRandomSampleTotal(t *testing.T) {
	t.Parallel()

	sample := make([]int, catalog.DefaultPageSize)
	for i := range sample {
		sample[i] = i
	}

	for _, order := range [][]int{{0, 1}, {1, 0}} {
		t.Run(fmt.Sprint(order), func(t *testing.T) {
			t.Parallel()

			win := catalog.NewWindow[int](catalog.DefaultPageSize)
			pages := map[int]catalog.Page[int]{
				0: {Items: sample, Total: catalog.DefaultPageSize},
				1: {Items: []int{}, Total: catalog.TotalUnknown},
			}

			// Missing lists both pages, which are then stored in the order given.
			require.Equal(t, []int{0, 1}, win.Missing(0, catalog.DefaultPageSize))

			for _, index := range order {
				win.Store(index, pages[index])
			}

			length, more := win.Length()
			assert.Equal(t, catalog.DefaultPageSize, length)
			assert.False(t, more)
		})
	}
}

// TestFavoritesOnlyAlbums covers Favorites only in the Albums tab's sort menu.
//
// Below a rule, it lists the active source's favorite albums alone. The sort picker names it, and
// the count counts those albums. An order chosen again lists every album.
func TestFavoritesOnlyAlbums(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		favs := favoritesOf(t)
		files := rig.ListingBrowser(source.LocalKey, 0, library.AlbumsCount)
		files.Listing = library.BoardAlbums()

		srcs := rig.Over(files)
		srcs[0].Searcher = &library.Searcher{Reply: library.AnswerWith(0, catalog.Results{}, nil)}
		srcs[0].Status = source.StatusConnected

		r := rig.New(t, &rig.Config{Settings: nil, Options: func(opts *assembly.Options) { opts.Favorites = favs }, Sources: srcs})
		r.Size(120, 36)

		fav := favorites.FromAlbum(&files.Listing[3])
		_, err := favs.Toggle(t.Context(), []favorites.Favorite{fav})
		require.NoError(t, err)
		r.Send(ask.ChangedMsg{Kind: changes.KindFavorites})

		r.Press(keymap.SortMenu)
		require.Contains(t, r.Frame(), "│ "+caption.FavoritesOnly+" │")

		for range sortOrders(t, r) {
			r.Press(keymap.Down)
		}

		r.Press(keymap.Enter)

		rows := r.Lines()
		assert.Contains(t, rows[fullTop], "╭─ Albums 1 ")
		assert.Contains(t, rows[fullTop], "sort "+caption.FavoritesOnly+" ▾")
		assert.Contains(t, rows[fullTop+3], "* "+files.Listing[3].Title)

		// A new generation lists the favorites again, which asks the local files for their tracks.
		asked, looked := len(files.Queries), len(files.Refs)

		r.Press(keymap.SortMenu, keymap.Enter)
		assert.Len(t, files.Queries, asked, "the menu opens on Favorites only, which lists the favorites already")
		assert.Len(t, files.Refs, looked, "the menu opens on Favorites only, which lists the favorites already")

		r.Press(keymap.SortMenu, keymap.Up, keymap.Enter)
		assert.NotContains(t, r.Lines()[fullTop], caption.FavoritesOnly)
		assert.Contains(t, r.Lines()[fullTop], "╭─ Albums 1,046 ")
	})
}

// tabsRig builds the TUI over the browsers at a window size, with every page the first frame
// requests loaded.
//
// The first browser is the local files, and the others are servers named server 1 on, in order.
//
// Parameters:
//   - t: the test, inside a synctest bubble.
//   - width: the window width.
//   - height: the window height.
//   - browsers: the browsers of the sources, in display order.
//
// Returns:
//   - *rig.Rig: the rig.
func tabsRig(t *testing.T, width, height int, browsers ...source.Browser) *rig.Rig {
	t.Helper()

	r := browsingRig(t, browsers...)
	r.Size(width, height)

	return r
}

// compactRig builds the TUI at 80x24 browsing the design albums of the local files.
//
// The first page has loaded. A server of thirty albums follows the local files.
//
// Parameters:
//   - t: the test, inside a synctest bubble.
//
// Returns:
//   - *rig.Rig: the rig.
//   - *library.AlbumsBrowser: the local files' browser.
func compactRig(t *testing.T) (*rig.Rig, *library.AlbumsBrowser) {
	t.Helper()

	files := rig.ListingBrowser(source.LocalKey, 0, library.AlbumsCount)
	files.Listing = library.BoardAlbums()

	return tabsRig(t, 80, 24, files, rig.ListingBrowser("server:1", 30, 30)), files
}

// favoritesOf returns a favorites library over a database of the test's own.
//
// The library finds every favorite it keeps available. The database closes when the test ends.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *favorites.Library: the library.
func favoritesOf(t *testing.T) *favorites.Library {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, db.Close()) })

	favs := favorites.NewLibrary(db, queuetest.Empty, playliststest.FavoriteChecker{Gone: nil, Missing: nil})

	return favs
}

// press presses a key and runs the command it starts once, without handing its message to the
// TUI.
//
// Parameters:
//   - r: the rig.
//   - key: the key, by its name.
//
// Returns:
//   - tea.Msg: the message the command delivers, or nil for no command.
func press(r *rig.Rig, key string) tea.Msg {
	cmd := r.Update(r.Key(key))
	if cmd == nil {
		return nil
	}

	return cmd()
}

// albumRow returns a cell on the row of the Albums list that shows the album at a place, while
// the list shows from its first album.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - at: the album's place, from 0.
//
// Returns:
//   - col: the cell's column, where the row's title starts.
//   - row: the cell's row.
func albumRow(t *testing.T, r *rig.Rig, at int) (col, row int) {
	t.Helper()

	header := slices.IndexFunc(r.Lines(), func(line string) bool {
		return strings.Contains(line, " Album ") && strings.Contains(line, " Year ")
	})
	require.GreaterOrEqual(t, header, 0, "the list shows its column titles")

	return cellIn(t, r, "Album", header, 0), header + 2 + at
}

// trackCursor returns the title of the track under the album detail's cursor.
//
// It reads the highlighted row and fails the test when no row shows the cursor.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//
// Returns:
//   - string: the title.
func trackCursor(t *testing.T, r *rig.Rig) string {
	t.Helper()

	lines, rows := r.Lines(), r.Rows()
	header := slices.IndexFunc(lines, func(line string) bool { return strings.Contains(line, "#  Title") })
	require.GreaterOrEqual(t, header, 0, "the detail shows its column titles")

	col := cellIn(t, r, "Title", header, 0)

	for row := header + 2; row < len(rows); row++ {
		if selected(t, rows[row], col) {
			return textAt(lines[row], col)
		}
	}

	require.Fail(t, "no track row shows the cursor", strings.Join(lines, "\n"))

	return ""
}

// shownRows returns the last row the footer of a list or a grid names, which counts the rows or
// cards in view while the view shows from its first.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//
// Returns:
//   - int: the row, from 1.
func shownRows(t *testing.T, r *rig.Rig) int {
	t.Helper()

	match := regexp.MustCompile(`\d[\d,]*–(\d[\d,]*) of`).FindStringSubmatch(r.Frame())
	require.NotNil(t, match, "the footer names its rows")

	last, err := strconv.Atoi(strings.ReplaceAll(match[1], ",", ""))
	require.NoError(t, err)

	return last
}

// sortOrders returns the orders the open sort menu offers, the rows above its rule.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//
// Returns:
//   - []string: the orders' names.
func sortOrders(t *testing.T, r *rig.Rig) []string {
	t.Helper()

	lines := r.Lines()
	_, last := r.Cell("│ " + caption.FavoritesOnly + " │")
	col := cellIn(t, r, "│ "+caption.FavoritesOnly, last, 0)

	var orders []string

	for row := last - 2; row > 0 && strings.HasPrefix(string([]rune(lines[row])[col:]), "│ "); row-- {
		orders = append([]string{textAt(lines[row], col+2)}, orders...)
	}

	return orders
}
