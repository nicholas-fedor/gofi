// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums_test

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/local/index"
	"github.com/nicholas-fedor/gofi/internal/tui/components/detail"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// errRefused is a server refusing a call.
var errRefused = errors.New("refused")

// spanOf finds the span of rows a list's footer names, such as 14–26 of 26.
var spanOf = regexp.MustCompile(`(\d[\d,]*)–\d[\d,]* of \d[\d,]*`)

// sortOf finds the sort picker's label, such as sort Recently added ▾.
var sortOf = regexp.MustCompile(`sort [^▾│]+▾`)

// yearOf finds a release year, as each card of the grid shows one below its artist.
var yearOf = regexp.MustCompile(`\b(19|20)\d\d\b`)

// TestNoLoadBeforeResize covers Init asking no server for anything, so gofi contacts no server at
// startup and loads nothing until it knows its window size.
//
// It only counts the local files from their index, one row of their albums. That way the sidebar
// counts them in every view.
func TestNoLoadBeforeResize(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		files, server := rig.ListingBrowser(source.LocalKey, 10, 10), rig.ListingBrowser("server:1", 10, 10)
		r := browsingRig(t, files, server)

		r.Start()
		assert.Equal(t, []catalog.AlbumQuery{{Artist: "", Offset: 0, Limit: 1, Sort: catalog.SortAdded}}, files.Queries)
		assert.Empty(t, server.Queries)

		// The frame a window size draws before the pages it asks for land.
		r.Update(tea.WindowSizeMsg{Width: layout.FullMinWidth, Height: 36})

		frame := r.Frame()
		assert.Regexp(t, `● Local +10 `, frame, "the local files count their albums from the start")
		assert.Contains(t, frame, "loading albums from Local…", "no album has landed, and more are to come")
		assert.Contains(t, frame, "source Local ▾")
		assert.Equal(t, []catalog.AlbumQuery{{Artist: "", Offset: 0, Limit: 1, Sort: catalog.SortAdded}}, files.Queries)
		assert.Empty(t, server.Queries)
	})
}

// TestResizeLoadsFirstPage covers the first window size asking the local files for the first page
// under a live context.
//
// The page lands with its total, and the source counts as connected. A second resize asks for
// nothing more.
func TestResizeLoadsFirstPage(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		files, server := rig.ListingBrowser(source.LocalKey, 40, 40), rig.ListingBrowser("server:1", 10, 10)
		r := browsingRig(t, files, server)

		r.Size(80, 24)

		assert.Equal(t, []catalog.AlbumQuery{{Artist: "", Offset: 0, Limit: catalog.DefaultPageSize}}, files.Queries)
		assert.Equal(t, []error{nil}, files.AlbumCtxErrs)
		assert.Empty(t, server.Queries, "no server is asked until it is chosen")

		frame := r.Frame()
		assert.Contains(t, frame, " 1–13 of 40 ", "the listing holds the 40 albums")
		assert.NotContains(t, frame, "loading", "no more albums are to come")

		// The source menu shows the status of the local files once its cursor moves off their row.
		r.Press(keymap.SourceMenu, keymap.Down)

		col, row := r.Cell("● Local")
		pal := designtest.Palette(t)
		assert.Equal(t, designtest.SGR(pal.Style(theme.Success, theme.Surface, false)),
			designtest.CellStyle(t, r.Rows()[row], col), "the local files count as connected")

		r.Press(keymap.Esc)

		assert.Nil(t, r.Update(tea.WindowSizeMsg{Width: 100, Height: 30}), "the loaded page covers the larger window")
	})
}

// TestScrollPrefetches covers moving the cursor near the end of the loaded rows asking for the
// next page before the cursor reaches it, and only once.
func TestScrollPrefetches(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		files := rig.ListingBrowser(source.LocalKey, 450, 450)
		r := browsingRig(t, files)

		r.Size(80, 24)
		r.Press(keymap.PageDown, keymap.PageDown, keymap.PageDown)

		assert.Equal(t, 39, listCursor(t, r))
		assert.Equal(t, []int{0, 100}, files.Offsets(), "row 39 plus the prefetch reaches the second page")

		r.Press(keymap.ListDown)
		assert.Equal(t, []int{0, 100}, files.Offsets(), "a loaded page is not asked for again")
	})
}

// TestSwitchDropsStalePages covers a source switch canceling the requests of the source before it,
// and its late page from the old generation being dropped.
//
// The new source's own page lands.
func TestSwitchDropsStalePages(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		files, server := rig.ListingBrowser(source.LocalKey, 40, 40), rig.ListingBrowser("server:1", 30, 30)
		r := browsingRig(t, files, server)

		old := r.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
		require.NotNil(t, old)

		ask := r.Update(r.Key(keymap.NextSource))
		require.NotNil(t, ask, "] asks the TUI for the next source")

		fresh := r.Update(ask())
		require.NotNil(t, fresh)
		assert.Contains(t, r.Lines()[2], "server 1 ▾")

		stale := old()
		require.ErrorIs(t, files.AlbumCtxErrs[0], context.Canceled, "the switch canceled the old request")
		assert.Nil(t, r.Update(stale))

		frame := r.Frame()
		assert.Contains(t, frame, "loading albums from server 1…", "the stale page did not land")
		assert.NotContains(t, frame, " of 40 ")

		r.Run(fresh)

		assert.Contains(t, r.Lines()[2], "server 1 ▾")
		assert.Contains(t, r.Frame(), " 1–13 of 30 ", "the server's own page landed")
		assert.Equal(t, []error{nil}, server.AlbumCtxErrs)

		r.Press(keymap.PrevSource)
		assert.Contains(t, r.Lines()[2], "Local ▾")
		assert.Equal(t, []error{context.Canceled, nil}, files.AlbumCtxErrs, "switching back asks again")
	})
}

// TestLoadFailure covers a source that fails its first page.
//
// The list shows the error row, and the source counts as offline. Moving the cursor asks for
// nothing more.
func TestLoadFailure(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		files, server := rig.ListingBrowser(source.LocalKey, 40, 40), rig.ListingBrowser("server:1", 30, 30)
		server.Err = errRefused

		r := browsingRig(t, files, server)

		r.Size(80, 24)
		r.Press(keymap.NextSource)

		r.Press(keymap.SourceMenu)
		assert.Contains(t, r.Frame(), "× server 1  offline")
		r.Press(keymap.Esc)

		assert.Contains(t, r.Frame(), "load failed")

		r.Press(keymap.ListDown)
		assert.Len(t, server.Queries, 1, "a failed source is not asked again")
	})
}

// TestNoSources covers a model without sources loading nothing and drawing an empty list.
func TestNoSources(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := rig.New(t, &rig.Config{Settings: nil, Options: nil, Sources: []source.Connection{}})

		assert.Nil(t, r.Update(tea.WindowSizeMsg{Width: 80, Height: 24}))
		assert.Nil(t, r.Update(r.Key(keymap.Enter)))

		ask := r.Update(r.Key(keymap.NextSource))
		require.NotNil(t, ask, "] asks the TUI for the next source")
		assert.Nil(t, r.Update(ask()), "there is no source to switch to")
	})
}

// TestEndKeyLoadsLastPage covers G with a known total moving the cursor to the last album and
// asking for the one page that holds it, skipping the pages between.
func TestEndKeyLoadsLastPage(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		files := rig.ListingBrowser(source.LocalKey, 1090, 1090)
		r := browsingRig(t, files)

		r.Size(80, 24)
		assert.Contains(t, r.Frame(), " of 1,090 ", "the last page is the eleventh")

		r.Press(keymap.ListBottom)
		assert.Equal(t, 1089, listCursor(t, r))
		assert.Equal(t, []int{0, 1000}, files.Offsets(), "one request, at the last offset")

		// The album under the cursor has loaded, and its detail asks for its tracks by its ref.
		r.Press(keymap.Enter)
		assert.True(t, detailShows(r))
		assert.Equal(t, []string{"1089"}, files.Refs)
	})
}

// TestAlbumActions covers A and a adding the album under the cursor to the queue.
//
// Both run under the root context, so a source switch after the key press does not cancel them.
// Each reports its outcome for the source and the generation of the key press. A failure to list
// the tracks marks that source offline and shows a toast, unless a source switch has started a new
// generation.
func TestAlbumActions(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, files := moonSafariRig(t)
		items := queue.Of(files.Tracks)

		r.Ctrl.EXPECT().Add(mock.Anything, items).Return(nil).Twice()

		play := r.Update(r.Key(keymap.AddAlbum))
		add := r.Update(r.Key(keymap.Add))

		require.NotNil(t, play)
		require.NotNil(t, add)

		r.Press(keymap.NextSource)
		r.Run(play)
		r.Run(add)

		assert.Equal(t, []string{"2", "2"}, files.Refs, "Moon Safari is the third album")
		assert.Equal(t, []error{nil, nil}, files.TrackCtxErrs, "the switch canceled neither")
	})

	synctest.Test(t, func(t *testing.T) {
		r, files := moonSafariRig(t)
		files.Err = errRefused

		r.Press(keymap.Add)
		assert.Contains(t, r.Frame(), "× Could not load album")

		r.Size(layout.FullMinWidth, 36)
		assert.Regexp(t, `× Local +offline`, r.Frame(), "the failure marks the local files")
	})

	synctest.Test(t, func(t *testing.T) {
		r, files := moonSafariRig(t)
		files.Err = errRefused

		add := r.Update(r.Key(keymap.Add))
		require.NotNil(t, add)

		r.Press(keymap.NextSource)
		r.Run(add)
		r.Size(layout.FullMinWidth, 36)

		frame := r.Frame()
		assert.Regexp(t, `● Local +1,046`, frame, "the failure of an old generation marks nothing")
		assert.Regexp(t, `● server 1 `, frame, "the failure is the local files' own")
	})
}

// TestAlbumActionsNeedAnAlbum covers enter and a doing nothing while the row under the cursor
// has not loaded.
func TestAlbumActionsNeedAnAlbum(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		files := rig.ListingBrowser(source.LocalKey, 5, 5)
		r := browsingRig(t, files)

		// The window size shows the Albums view, and its load is left unrun, so no row loads.
		r.Update(tea.WindowSizeMsg{Width: 80, Height: 24})

		for _, key := range []string{keymap.Enter, keymap.Add} {
			assert.Nil(t, r.Update(r.Key(key)), key)
		}

		assert.Empty(t, files.Refs)
	})
}

// TestColumnZones covers the column titles that sort.
//
// Only the orders the active source offers take clicks. A server that offers recently added alone
// marks none of the narrower panels' titles. The widest panel's Added column lists in recently
// added, and its Genre and Length columns name no order.
func TestColumnZones(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, local, server := mouseRig(t, 120, 36)
		clickText(t, r, "server 1")

		asked, shown := len(server.Queries), r.Lines()
		_, header := r.Cell("Length")

		for col := layout.SidebarWidth; col < 120; col++ {
			click(r, col, header)
			assert.Len(t, server.Queries, asked, "column %d", col)
			assert.Equal(t, shown, r.Lines(), "column %d", col)
		}

		// The order chosen on a source carries to the next, so a click that chose one shows here.
		r.Press(keymap.PrevSource)
		require.Contains(t, r.Frame(), "source Local ▾")
		assert.Equal(t, "sort Recently added ▾", sortLabel(t, r), "no click chose an order")

		r.Press(keymap.SortMenu, keymap.Down, keymap.Enter)
		label := sortLabel(t, r)
		require.NotEqual(t, "sort Recently added ▾", label)

		asked = len(local.Queries)
		click(r, cellIn(t, r, "Length", header, layout.SidebarWidth), header)
		assert.Len(t, local.Queries, asked, "the length names no order")
		assert.Equal(t, label, sortLabel(t, r))
	})

	synctest.Test(t, func(t *testing.T) {
		wide, local, _ := mouseRig(t, 200, 50)
		_, header := wide.Cell("Added")

		asked := len(local.Queries)
		click(wide, cellIn(t, wide, "Added", header, layout.SidebarWidth), header)
		assert.Len(t, local.Queries, asked, "the order in use lists nothing again")

		wide.Press(keymap.SortMenu, keymap.Down, keymap.Enter)
		label := sortLabel(t, wide)
		require.NotEqual(t, "sort Recently added ▾", label)

		asked = len(local.Queries)

		for _, title := range []string{"Genre", "Length"} {
			click(wide, cellIn(t, wide, title, header, layout.SidebarWidth), header)
			assert.Len(t, local.Queries, asked, "the %s names no order", title)
			assert.Equal(t, label, sortLabel(t, wide), title)
		}

		// The Added column lists in recently added once another order is in use.
		click(wide, cellIn(t, wide, "Added", header, layout.SidebarWidth), header)
		require.Greater(t, len(local.Queries), asked)
		assert.Equal(t, catalog.SortAdded, local.Queries[len(local.Queries)-1].Sort)
		assert.Equal(t, "sort Recently added ▾", sortLabel(t, wide))
	})
}

// TestViewToggleZones covers the List and Grid buttons.
//
// Each shows its view, and a click on the view that already shows changes nothing.
func TestViewToggleZones(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, _, _ := mouseRig(t, 120, 36)

		clickText(t, r, "≡ List")
		assert.False(t, gridShows(r))

		clickText(t, r, "▦ Grid")
		clickText(t, r, "▦ Grid")
		assert.True(t, gridShows(r))

		clickText(t, r, "≡ List")
		assert.False(t, gridShows(r))
	})
}

// TestListsShowEveryRowAfterGrowing covers the Albums list and grid after the window shrank and
// grew again, through the mini layout too.
//
// Each shows as many rows as fit, with no blank rows below its last row.
func TestListsShowEveryRowAfterGrowing(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r := browsingRig(t, rig.ListingBrowser("local", 26, 26))
		r.Size(80, 24)
		r.Press(keymap.End)

		span := regexp.MustCompile(`\d+–\d+ of \d+`)

		// sizes lists the window sizes in turn, with the rows of the list each shows, or "" for the
		// mini layout, which shows no list.
		sizes := []struct {
			// want is the footer's span of rows.
			want string
			// width and height are the window size.
			width, height int
		}{
			{width: 120, height: 36, want: "2–26 of 26"},
			{width: 60, height: 12, want: ""},
			{width: 120, height: 36, want: "2–26 of 26"},
			{width: 80, height: 24, want: "14–26 of 26"},
			{width: 200, height: 50, want: "1–26 of 26"},
			{width: 80, height: 24, want: "14–26 of 26"},
			{width: 200, height: 50, want: "1–26 of 26"},
		}

		for _, size := range sizes {
			r.Size(size.width, size.height)

			assert.Equal(t, size.want, span.FindString(r.Frame()), "%dx%d", size.width, size.height)
		}

		r.Press(keymap.ViewToggle)
		require.True(t, gridShows(r))

		r.Size(80, 24)
		r.Size(200, 50)

		// The grid at 200x50 shows three of its four card rows, seven cards to a row. So the cursor on
		// the last card scrolls by one row, not to the cursor's own row.
		assert.Equal(t, "8–26 of 26", span.FindString(r.Frame()),
			"the grid that grew fills its rows")
	})
}

// browsingRig builds the TUI over the browsers without a window size, so nothing is loaded.
//
// The first browser is the local files, and the others are servers named server 1 on, in order.
//
// Parameters:
//   - t: the test, inside a synctest bubble.
//   - browsers: the browsers of the sources, in display order.
//
// Returns:
//   - *rig.Rig: the rig.
func browsingRig(t *testing.T, browsers ...source.Browser) *rig.Rig {
	t.Helper()

	return rig.New(t, &rig.Config{Settings: nil, Options: nil, Sources: rig.Over(browsers...)})
}

// moonSafariRig builds the TUI at 80x24 over the design albums with the cursor on Moon Safari.
//
// Moon Safari is the third album. A server follows the local files, which list Moon Safari's first
// track for any album.
//
// Parameters:
//   - t: the test, inside a synctest bubble.
//
// Returns:
//   - *rig.Rig: the rig.
//   - *library.AlbumsBrowser: the local files' browser.
func moonSafariRig(t *testing.T) (*rig.Rig, *library.AlbumsBrowser) {
	t.Helper()

	r, files := compactRig(t)
	files.Tracks = []catalog.Track{{
		Source: source.LocalKey, Ref: "/m/1.flac", Title: "La femme d'argent", Artist: "Air", Album: "Moon Safari",
		Year: 1998, Duration: designtest.MinSec(7, 11),
	}}

	clickText(t, r, "Moon Safari")
	require.Equal(t, 2, listCursor(t, r))

	return r, files
}

// mouseRig builds the TUI with the mouse on over two connected sources, playing the design state.
//
// The pages the first frame at the window size asks for have landed. The local files list the
// design albums in the four local orders and hold the album detail's tracks. The server is a
// Subsonic server of thirty albums. The clock reads the time the design boards count from.
//
// Parameters:
//   - t: the test, inside a synctest bubble.
//   - width: the window width.
//   - height: the window height.
//
// Returns:
//   - *rig.Rig: the rig.
//   - *library.AlbumsBrowser: the local files' browser.
//   - *library.AlbumsBrowser: the server's browser.
func mouseRig(t *testing.T, width, height int) (*rig.Rig, *library.AlbumsBrowser, *library.AlbumsBrowser) {
	t.Helper()

	time.Sleep(time.Until(library.BoardNow()))

	files := rig.ListingBrowser(source.LocalKey, 0, library.AlbumsCount)
	files.Listing, files.Tracks = library.BoardAlbums(), library.DetailTracks()
	server := rig.ListingBrowser("server:1", 30, 30)

	srcs := rig.Over(files, server)
	srcs[0].Sorts, srcs[0].Status = index.AlbumSorts(), source.StatusConnected
	srcs[1].Kind, srcs[1].Label, srcs[1].Status = "subsonic", "Subsonic", source.StatusConnected

	r := rig.New(t, &rig.Config{Settings: nil, Options: nil, Sources: srcs})
	r.Size(width, height)
	r.Send(live.StateMsg(designtest.State()))

	return r, files, server
}

// click clicks a cell a second after the last click, so it never pairs with one as a
// double-click.
//
// Parameters:
//   - r: the rig.
//   - col: the cell's column.
//   - row: the cell's row.
func click(r *rig.Rig, col, row int) {
	time.Sleep(time.Second)
	r.Click(col, row)
}

// clickText clicks the first cell of the first place text shows on the frame.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - text: the text.
func clickText(t *testing.T, r *rig.Rig, text string) {
	t.Helper()

	col, row := r.Cell(text)
	click(r, col, row)
}

// doubleClick clicks a cell twice 100 ms apart.
//
// The first click comes a second after the last click.
//
// Parameters:
//   - r: the rig.
//   - col: the cell's column.
//   - row: the cell's row.
func doubleClick(r *rig.Rig, col, row int) {
	click(r, col, row)
	time.Sleep(100 * time.Millisecond)
	r.Click(col, row)
}

// wheel turns the wheel a step over a cell and runs every command it starts.
//
// Parameters:
//   - r: the rig.
//   - col: the cell's column.
//   - row: the cell's row.
//   - button: the wheel's direction.
func wheel(r *rig.Rig, col, row int, button tea.MouseButton) {
	r.Send(tea.MouseWheelMsg{X: col, Y: row, Button: button, Mod: 0})
}

// cellIn returns the column where text first shows on a row of the frame from a column on.
//
// It fails the test when the text does not show there.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - text: the text.
//   - row: the row.
//   - from: the first column to look at.
//
// Returns:
//   - int: the column.
func cellIn(t *testing.T, r *rig.Rig, text string, row, from int) int {
	t.Helper()

	runes := []rune(r.Lines()[row])
	col := 0

	for i := range runes {
		if col >= from && strings.HasPrefix(string(runes[i:]), text) {
			return col
		}

		col += canvas.Width(string(runes[i]))
	}

	require.Failf(t, "text not on the row", "%q from column %d in %q", text, from, string(runes))

	return 0
}

// textAt returns the text a row of the frame shows from a column on, up to the first gap of two
// spaces or the first border.
//
// Parameters:
//   - line: the row, as plain text.
//   - col: the column.
//
// Returns:
//   - string: the text.
func textAt(line string, col int) string {
	runes, at := []rune(line), 0

	for i := range runes {
		if at >= col {
			text, _, _ := strings.Cut(string(runes[i:]), "  ")
			text, _, _ = strings.Cut(text, "│")

			return strings.TrimSpace(text)
		}

		at += canvas.Width(string(runes[i]))
	}

	return ""
}

// selected reports whether a cell of the frame shows on the ground of the row under a cursor.
//
// Parameters:
//   - t: the test.
//   - row: the row, as the terminal gets it.
//   - col: the cell's column.
//
// Returns:
//   - bool: whether it does.
func selected(t *testing.T, row string, col int) bool {
	t.Helper()

	sgr := designtest.SGR(designtest.Palette(t).Style(theme.SelectionFg, theme.SelectionBg, false))
	ground := strings.TrimSuffix(sgr[strings.Index(sgr, ";48;"):], "m")

	return strings.Contains(designtest.CellStyle(t, row, col), ground)
}

// listCursor returns the place in the listing of the album under the Albums list's cursor.
//
// It counts on from the first row the footer names to the highlighted row. It fails the test when
// no row shows the cursor.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//
// Returns:
//   - int: the place, from 0.
func listCursor(t *testing.T, r *rig.Rig) int {
	t.Helper()

	lines, rows := r.Lines(), r.Rows()
	header := slices.IndexFunc(lines, func(line string) bool {
		return strings.Contains(line, " Album ") && strings.Contains(line, " Year ")
	})
	require.GreaterOrEqual(t, header, 0, "the list shows its column titles")

	match := spanOf.FindStringSubmatch(strings.Join(lines, "\n"))
	require.NotNil(t, match, "the list's footer names its rows")

	first, err := strconv.Atoi(strings.ReplaceAll(match[1], ",", ""))
	require.NoError(t, err)

	col := cellIn(t, r, "Album", header, 0)

	for row := header + 2; row < len(rows); row++ {
		if selected(t, rows[row], col) {
			return first - 1 + row - header - 2
		}
	}

	require.Fail(t, "no album row shows the cursor", strings.Join(lines, "\n"))

	return 0
}

// focusedCard finds the card the Albums grid shows under its cursor.
//
// That card's title is in the accent below the view toggle. It starts the title of an album of
// the listing, cut short or whole. It fails the test when there is none.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - listing: the albums the grid lists.
//
// Returns:
//   - at: the album's place in the listing, from 0.
//   - col: the column where its title starts.
//   - row: the row of its title.
func focusedCard(t *testing.T, r *rig.Rig, listing []catalog.Album) (at, col, row int) {
	t.Helper()

	lines, rows := r.Lines(), r.Rows()
	focused := designtest.SGR(designtest.Palette(t).Style(theme.Accent, theme.Background, true))
	toggle := slices.IndexFunc(lines, func(line string) bool { return strings.Contains(line, "▦ Grid") })

	for row = toggle + 1; row < len(lines); row++ {
		width := canvas.Width(lines[row])

		for col = range width {
			if designtest.CellStyle(t, rows[row], col) != focused ||
				(col > 0 && designtest.CellStyle(t, rows[row], col-1) == focused) {
				continue
			}

			shown := strings.TrimSuffix(textAt(lines[row], col), "…")

			at = slices.IndexFunc(listing, func(album catalog.Album) bool {
				return shown != "" && strings.HasPrefix(album.Title, shown)
			})
			if at >= 0 {
				return at, col, row
			}
		}
	}

	require.Fail(t, "no card shows the cursor", strings.Join(lines, "\n"))

	return 0, 0, 0
}

// gridCols returns how many cards a row of the Albums grid holds.
//
// It counts the years on the first card row that shows the first album's artist.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - first: the first album the grid shows.
//
// Returns:
//   - int: the cards in a row.
func gridCols(t *testing.T, r *rig.Rig, first *catalog.Album) int {
	t.Helper()

	lines := r.Lines()
	row := slices.IndexFunc(lines, func(line string) bool { return strings.Contains(line, first.Artist) })
	require.GreaterOrEqual(t, row, 0, "the grid shows %s", first.Title)
	require.Less(t, row+1, len(lines))

	years := lines[row+1][strings.Index(lines[row], first.Artist):]

	return len(yearOf.FindAllString(years, -1))
}

// gridShows reports whether the Albums view shows its grid.
//
// The grid shows cards under the view toggle and no column titles.
//
// Parameters:
//   - r: the rig.
//
// Returns:
//   - bool: whether it does.
func gridShows(r *rig.Rig) bool {
	frame := r.Frame()

	return strings.Contains(frame, "▦ Grid") && !regexp.MustCompile(` Album +Artist `).MatchString(frame) &&
		!strings.Contains(frame, detail.BackHint)
}

// sortLabel returns the label of the Albums view's sort picker, such as sort Recently added ▾.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//
// Returns:
//   - string: the label.
func sortLabel(t *testing.T, r *rig.Rig) string {
	t.Helper()

	label := sortOf.FindString(r.Frame())
	require.NotEmpty(t, label, "the frame shows the sort picker")

	return label
}
