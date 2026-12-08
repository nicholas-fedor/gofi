// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package panel_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/local/index"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// sampleBrowser is a server's browser that lists its albums as the albums browser does.
//
// It lists the random order as [catalog.SortRandom] describes. The page at offset 0 holds the
// first sample albums with their count as its total. Every later page is empty with an unknown
// total. It counts the calls to Refresh, as the cache in front of a server would.
type sampleBrowser struct {
	*ctxBrowser

	// sample is how many albums a random listing holds.
	sample int
	// refreshes counts the calls to Refresh.
	refreshes int
}

// sortMenuOpen is how the sort menu's first order shows while the menu is open.
const sortMenuOpen = "│ Recently added │"

// Albums records the query and returns its page, as one sample for the random order.
//
// The context and the query are kept as the ctxBrowser keeps them, under its locks. A random page
// ignores the albums browser's answer.
//
// Parameters:
//   - ctx: the context, which is kept.
//   - q: the page, which is recorded.
//
// Returns:
//   - catalog.Page[catalog.Album]: the page.
//   - error: the albums browser's error, or nil for the random order.
func (b *sampleBrowser) Albums(ctx context.Context, q catalog.AlbumQuery) (catalog.Page[catalog.Album], error) {
	page, err := b.ctxBrowser.Albums(ctx, q)
	if q.Sort != catalog.SortRandom {
		return page, err
	}

	if q.Offset > 0 {
		return catalog.Page[catalog.Album]{Items: []catalog.Album{}, Total: catalog.TotalUnknown}, nil
	}

	return catalog.Page[catalog.Album]{Items: b.Listing[:b.sample], Total: b.sample}, nil
}

// Refresh counts the call.
func (b *sampleBrowser) Refresh() {
	b.refreshes++
}

// sortModel builds an 80x24 TUI over the local files and server 1.
//
// The local files list 40 albums in the catalog's four orders. Server 1 lists 150 albums in every
// server's six orders and samples 100 of them at random. The local files' first page has loaded.
// It is called inside a synctest bubble.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *rig.Rig: the rig.
//   - *ctxBrowser: the local files' browser.
//   - *sampleBrowser: the server's browser.
func sortModel(t *testing.T) (*rig.Rig, *ctxBrowser, *sampleBrowser) {
	t.Helper()

	files := newCtxBrowser(rig.ListingBrowser(source.LocalKey, 40, 40))
	server := &sampleBrowser{
		ctxBrowser: newCtxBrowser(rig.ListingBrowser("server:1", 150, 150)), sample: catalog.DefaultPageSize, refreshes: 0,
	}

	srcs := rig.Over(files, server)
	srcs[0].Sorts, srcs[0].Status = index.NewConnection(nil).Sorts, source.StatusConnected
	srcs[1].Sorts, srcs[1].Kind, srcs[1].Label = catalog.AlbumSorts(), "subsonic", "Subsonic"

	r := rig.New(t, &rig.Config{Sources: srcs})
	r.Size(80, 24)

	return r, files, server
}

// TestSortMenuTakesNewOrders covers the registry listing the active source with other orders, as
// it does once gofi holds a copy of a server's listings: the server is listed again in place, with
// its cursor kept, and its sort menu offers the new orders. A listing that changes nothing of the
// active source's orders asks nothing.
func TestSortMenuTakesNewOrders(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		files := rig.ListingBrowser(source.LocalKey, 40, 40)
		server := rig.ListingBrowser("server:1", 150, 150)

		srcs := rig.Over(files, server)
		srcs[1].Sorts, srcs[1].Kind, srcs[1].Label = catalog.AlbumSorts(), "subsonic", "Subsonic"

		r := rig.New(t, &rig.Config{Sources: srcs})
		r.Size(80, 24)
		r.Press("]", "j", "j")

		r.Press("ctrl+o")
		require.Equal(t, catalog.AlbumSorts(), menuOrders(r))
		r.Press("esc")

		cursor, asked := cursorLine(t, r), len(server.Queries)
		builds := map[string]uint64{source.LocalKey: 1, "server:1": 1}

		r.Send(ask.ListedMsg{Listing: source.Listing{Builds: builds, Sources: slices.Clone(srcs)}})
		assert.Len(t, server.Queries, asked, "the same orders list nothing again")

		copied := []catalog.AlbumSort{
			catalog.SortAdded, catalog.SortName, catalog.SortArtist, catalog.SortYear, catalog.SortPlays,
			catalog.SortGenre, catalog.SortTracks, catalog.SortLength, catalog.SortRandom,
		}
		widened := slices.Clone(srcs)
		widened[1].Sorts, widened[1].Reversible = copied, copied

		r.Send(ask.ListedMsg{Listing: source.Listing{Builds: builds, Sources: widened}})
		assert.Greater(t, len(server.Queries), asked, "the server is listed again in place")
		assert.Equal(t, cursor, cursorLine(t, r), "the cursor stays on its album")

		r.Press("ctrl+o")
		assert.Equal(t, copied, menuOrders(r))
	})
}

// lastQuery returns the last album query a browser was asked.
//
// Parameters:
//   - t: the test.
//   - browser: the browser.
//
// Returns:
//   - catalog.AlbumQuery: the query.
func lastQuery(t *testing.T, browser *library.AlbumsBrowser) catalog.AlbumQuery {
	t.Helper()
	require.NotEmpty(t, browser.Queries)

	return browser.Queries[len(browser.Queries)-1]
}

// menuOrders returns the orders the open sort menu lists, from the top.
//
// Parameters:
//   - r: the rig.
//
// Returns:
//   - []catalog.AlbumSort: the orders.
func menuOrders(r *rig.Rig) []catalog.AlbumSort {
	rows := map[catalog.AlbumSort]int{}

	for at, line := range r.Lines() {
		for order := catalog.SortAdded; order <= catalog.SortLength; order++ {
			if strings.Contains(line, "│ "+caption.SortName(order)+" ") {
				rows[order] = at
			}
		}
	}

	listed := make([]catalog.AlbumSort, 0, len(rows))
	for order := range rows {
		listed = append(listed, order)
	}

	slices.SortFunc(listed, func(a, b catalog.AlbumSort) int { return rows[a] - rows[b] })

	return listed
}

// clickAlbum clicks a row of the Albums panel's list, counted from the first it shows.
//
// Parameters:
//   - r: the rig.
//   - index: the row.
func clickAlbum(r *rig.Rig, index int) {
	col, top := r.Cell("╭─ Albums")

	// The list starts below the panel's column header and its rule.
	r.Click(col+3, top+3+index)
}

// TestSortMenuKeys covers ctrl+o opening the sort menu on the order in use with the local files'
// four orders.
//
// The movement keys move its cursor within them, and enter lists the order under it. The open menu
// takes every other key but the quit keys. Esc and ctrl+o close it without listing anything again.
func TestSortMenuKeys(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, files, _ := sortModel(t)

		assert.Equal(t, keymap.SortMenu, r.Key("ctrl+o").String())

		r.Press("ctrl+o")
		require.Contains(t, r.Frame(), sortMenuOpen)
		assert.Equal(t, index.NewConnection(nil).Sorts, menuOrders(r))

		text := r.Frame()
		assert.Contains(t, text, "│ Recently added │")
		assert.Contains(t, text, "│ Length         │")
		assert.NotContains(t, text, "Most played")

		// The cursor goes down to Length, the last order. It stays there, then comes back up to Name.
		r.Press("j", "down", "j", "j", "j", "j", "j", "k", "up", "k", "up", "k")

		for _, key := range []string{"]", "v", "?", "3", "a", "ctrl+r"} {
			assert.Nil(t, r.Pressed(key), key)
		}

		text = r.Frame()
		assert.Contains(t, text, sortMenuOpen, "the menu stays open")
		assert.NotContains(t, text, "Keyboard shortcuts", "the open menu takes ?")
		assert.Contains(t, text, "1–13 of 40", "the list shows, not the grid")
		assert.Contains(t, r.Lines()[0], "gofi › Albums")
		assert.Len(t, files.Queries, 1, "nothing was asked again")
		assert.Equal(t, tea.QuitMsg{}, r.Pressed("q"))

		r.Press("esc")
		assert.NotContains(t, r.Frame(), sortMenuOpen, "esc closes the menu")

		r.Press("ctrl+o", "ctrl+o")
		assert.NotContains(t, r.Frame(), sortMenuOpen, "ctrl+o closes the menu")
		assert.False(t, files.generationEnded(t), "closing lists nothing again")

		r.Press("ctrl+o", "j", "enter")
		assert.Equal(t, catalog.SortName, lastQuery(t, files.AlbumsBrowser).Sort, "enter lists the order under the cursor")
	})
}

// TestSortChoose covers enter listing the active source again from the top in the order under the
// cursor.
//
// The listing runs in a new generation, with the picker showing the order's name. Enter on the
// order in use only closes the menu.
func TestSortChoose(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, files, _ := sortModel(t)

		clickAlbum(r, 7)
		require.Equal(t, 7, listCursor(t, r, "Albums"))

		asked := len(files.ctxs)

		r.Press("ctrl+o", "j", "enter")

		assert.NotContains(t, r.Frame(), sortMenuOpen)
		assert.Equal(t, 0, listCursor(t, r, "Albums"))
		assert.Equal(t, catalog.AlbumQuery{Artist: "", Offset: 0, Limit: catalog.DefaultPageSize, Sort: catalog.SortName},
			lastQuery(t, files.AlbumsBrowser))
		assert.Contains(t, r.Frame(), "Local ▾ · Name ▾")
		require.Error(t, files.ctxs[asked-1].Err(), "the order ends the requests of the listing before it")
		assert.False(t, files.generationEnded(t))

		r.Press("ctrl+o")
		assert.Nil(t, r.Pressed("enter"), "the order in use lists nothing again")
		assert.NotContains(t, r.Frame(), sortMenuOpen)
		assert.False(t, files.generationEnded(t), "the menu opens on the new order, and choosing it keeps the generation")
	})
}

// TestSortFallback covers a source that lacks the chosen order listing in recently added, with the
// picker and the menu cursor on it.
//
// The choice comes back on a source that offers it.
func TestSortFallback(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, files, server := sortModel(t)

		r.Press("]", "ctrl+o")
		assert.Equal(t, catalog.AlbumSorts(), menuOrders(r), "the server offers six orders")

		r.Press("j", "j", "j", "j", "enter")
		assert.Equal(t, catalog.SortPlays, lastQuery(t, server.AlbumsBrowser).Sort)
		assert.Contains(t, r.Frame(), "server 1 ▾ · Most played ▾")

		r.Press("[")
		assert.Equal(t, catalog.SortAdded, lastQuery(t, files.AlbumsBrowser).Sort)
		assert.Contains(t, r.Frame(), "Local ▾ · Recently added ▾")

		r.Press("ctrl+o", "esc", "]")
		assert.Equal(t, catalog.SortPlays, lastQuery(t, server.AlbumsBrowser).Sort)
		assert.Contains(t, r.Frame(), "server 1 ▾ · Most played ▾")
	})
}

// TestSortArtist covers an artist's albums listing by year at first.
//
// The sort menu chooses another order for them with the artist kept. The order of the full listing
// is unchanged. The artist's order stays for the next artist opened.
func TestSortArtist(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, files, _ := sortModel(t)
		files.ByArtist = map[string][]catalog.Album{"ar-1": library.AlbumListing(source.LocalKey, 5)}
		artist := catalog.Artist{Source: source.LocalKey, Ref: "ar-1", Name: library.AlbumsArtist, Albums: 0}

		r.Send(panelview.OpenArtistMsg{Artist: artist})
		assert.Equal(t, catalog.SortYear, lastQuery(t, files.AlbumsBrowser).Sort)

		// The menu opens on Year, two orders below Name.
		r.Press("ctrl+o", "k", "k", "enter")

		assert.Equal(t, catalog.AlbumQuery{Artist: "ar-1", Offset: 0, Limit: catalog.DefaultPageSize, Sort: catalog.SortName},
			lastQuery(t, files.AlbumsBrowser))
		assert.Contains(t, r.Lines()[0], artistCrumb, "the artist filter stays")
		assert.Contains(t, r.Frame(), "Local ▾ · Name ▾")

		r.Press("esc")
		assert.Equal(t, catalog.AlbumQuery{Artist: "", Offset: 0, Limit: catalog.DefaultPageSize, Sort: catalog.SortAdded},
			lastQuery(t, files.AlbumsBrowser))

		r.Send(panelview.OpenArtistMsg{Artist: artist})
		assert.Equal(t, catalog.SortName, lastQuery(t, files.AlbumsBrowser).Sort)
	})
}

// TestSortAndSourceMenus covers the two menus never showing together.
//
// ctrl+s in the sort menu opens the source menu in its place, and ctrl+o hands back. On a tab
// without a sort picker, ctrl+o leaves the source menu open.
func TestSortAndSourceMenus(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, _, _ := sortModel(t)

		r.Press("ctrl+o", "ctrl+s")
		assert.Contains(t, r.Frame(), "│ ● server 1", "the source menu shows")
		assert.NotContains(t, r.Frame(), sortMenuOpen)

		r.Press("ctrl+o")
		assert.Contains(t, r.Frame(), sortMenuOpen, "the sort menu shows")
		assert.NotContains(t, r.Frame(), "│ ● server 1")

		r.Press("esc", panelview.TabArtists.Key())

		closed := r.Frame()

		r.Press("ctrl+o")
		assert.Equal(t, closed, r.Frame(), "the Artists tab has no sort picker")

		r.Press("ctrl+s", "ctrl+o")
		assert.Contains(t, r.Frame(), "│ ● server 1", "the source menu stays open")
		assert.NotContains(t, r.Frame(), sortMenuOpen)
	})
}

// TestSortMenuViews covers ctrl+o opening the menu over the Albums grid but not over the album
// detail.
//
// The album detail has no sort picker. A resize to the mini player closes the open menu.
func TestSortMenuViews(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, _, _ := sortModel(t)

		r.Press("v")
		require.NotContains(t, r.Frame(), "1–13 of 40", "the grid shows")

		r.Press("ctrl+o")
		assert.Contains(t, r.Frame(), sortMenuOpen, "the grid draws the menu")

		r.Press("esc", "v", "enter")
		require.Contains(t, r.Lines()[0], "gofi › Albums › Album", "the album detail shows")

		r.Press("ctrl+o")
		assert.NotContains(t, r.Frame(), sortMenuOpen, "the album detail has no sort picker")

		r.Press("esc", "ctrl+o")
		require.Contains(t, r.Frame(), sortMenuOpen)

		r.Size(37, 12)
		r.Size(80, 24)
		assert.NotContains(t, r.Frame(), sortMenuOpen, "the mini player draws no menu")
	})
}

// TestRandomSample covers the random order listing one sample, whose size does not become the
// source's count.
//
// ctrl+r draws a new sample by emptying the server's cache and asking for the first page again in a
// new generation.
func TestRandomSample(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, _, server := sortModel(t)

		r.Press("]", "ctrl+s")
		require.Regexp(t, `^● server 1 +150$`, sourceLine(t, r, "server 1"))

		r.Press("esc", "ctrl+o", "j", "j", "j", "j", "j", "enter")
		assert.Equal(t, catalog.AlbumQuery{Artist: "", Offset: 0, Limit: catalog.DefaultPageSize, Sort: catalog.SortRandom},
			lastQuery(t, server.AlbumsBrowser))
		assert.Contains(t, r.Frame(), "1–13 of 100", "the sample lists its 100 albums and no more")

		r.Press("ctrl+s")
		assert.Regexp(t, `^● server 1 +150$`, sourceLine(t, r, "server 1"), "a sample does not count the source")
		r.Press("esc")

		asked := len(server.Queries)
		require.False(t, server.generationEnded(t))

		r.Press("ctrl+r")
		assert.Equal(t, 1, server.refreshes)
		assert.Len(t, server.Queries, asked+1)
		assert.Equal(t, catalog.SortRandom, lastQuery(t, server.AlbumsBrowser).Sort)
		assert.Zero(t, lastQuery(t, server.AlbumsBrowser).Offset)
		require.Error(t, server.ctxs[asked-1].Err(), "ctrl+r draws the sample in a new generation")
		assert.False(t, server.generationEnded(t))
	})
}

// TestSortKeepsOtherTabs covers a new order of the albums leaving the other views' listings as
// they are: the Tracks view keeps its cursor on its track across the Albums view listing again.
func TestSortKeepsOtherTabs(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		tracks := &library.TracksBrowser{
			Browser: rig.ListingBrowser(source.LocalKey, 30, 30), Err: nil, Listing: library.BoardTracks(),
			Queries: nil, Total: library.TracksTotal,
		}

		srcs := rig.Over(tracks)
		srcs[0].Sorts = index.NewConnection(nil).Sorts

		r := rig.New(t, &rig.Config{Sources: srcs})
		r.Size(120, 36)

		r.Press(panelview.TabTracks.Key(), keymap.Down, keymap.Down, keymap.Down)
		require.Equal(t, 3, listCursor(t, r, "Tracks"))

		asked := len(tracks.Queries)

		r.Press(panelview.TabAlbums.Key(), "ctrl+o", "j", "enter")
		require.Contains(t, r.Frame(), "sort Name ▾")

		r.Press(panelview.TabTracks.Key())
		assert.Equal(t, 3, listCursor(t, r, "Tracks"), "the tracks stay where they were")
		assert.Len(t, tracks.Queries, asked, "and are not asked for again")
	})
}

// TestSortMenuHover covers the pointer over a view's open sort menu: the order under it takes the
// menu's cursor, so enter chooses it, in the Albums view and in the Tracks view.
func TestSortMenuHover(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		tracks := &library.TracksBrowser{
			Browser: rig.ListingBrowser(source.LocalKey, 30, 30), Err: nil, Listing: library.BoardTracks(),
			Queries: nil, Total: library.TracksTotal,
		}

		srcs := rig.Over(tracks)
		local := index.NewConnection(nil)
		srcs[0].Sorts, srcs[0].TrackSorts = local.Sorts, local.TrackSorts

		r := rig.New(t, &rig.Config{Sources: srcs})
		r.Size(120, 36)

		r.Press("ctrl+o")

		col, row := r.Cell("│ Year")
		r.Send(tea.MouseMotionMsg{X: col + 2, Y: row, Button: tea.MouseNone, Mod: 0})
		r.Press(keymap.Enter)
		assert.Contains(t, r.Frame(), "sort Year ▾", "enter chose the order under the pointer")

		r.Press(panelview.TabTracks.Key(), "ctrl+o")

		col, row = r.Cell("│ Title")
		r.Send(tea.MouseMotionMsg{X: col + 2, Y: row, Button: tea.MouseNone, Mod: 0})
		r.Press(keymap.Enter)
		assert.Contains(t, r.Frame(), "sort Title ▾")
	})
}
