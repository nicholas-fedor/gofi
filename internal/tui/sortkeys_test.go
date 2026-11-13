// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/local/index"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/mocks"
	albumsview "github.com/nicholas-fedor/gofi/internal/tui/panel/albums"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// sampleBrowser is a server's browser that lists its albums as fakeBrowser does. It lists the
// random order as [catalog.SortRandom] describes. The page at offset 0 holds the first sample albums
// with their count as its total. Every later page is empty with an unknown total. It counts the
// calls to Refresh, as the cache in front of a server would.
type sampleBrowser struct {
	*fakeBrowser

	// sample is how many albums a random listing holds.
	sample int
	// refreshes counts the calls to Refresh.
	refreshes int
}

// Albums records the query and returns its page, as one sample for the random order.
//
// Parameters:
//   - ctx: the context, which fakeBrowser checks.
//   - q: the page, which is recorded.
//
// Returns:
//   - catalog.Page[catalog.Album]: the page.
//   - error: fakeBrowser's error.
func (b *sampleBrowser) Albums(ctx context.Context, q catalog.AlbumQuery) (catalog.Page[catalog.Album], error) {
	if q.Sort != catalog.SortRandom {
		return b.fakeBrowser.Albums(ctx, q)
	}

	b.queries = append(b.queries, q)
	if q.Offset > 0 {
		return catalog.Page[catalog.Album]{Items: []catalog.Album{}, Total: catalog.TotalUnknown}, nil
	}

	return catalog.Page[catalog.Album]{Items: b.listing[:b.sample], Total: b.sample}, nil
}

// Refresh counts the call.
func (b *sampleBrowser) Refresh() {
	b.refreshes++
}

// sortModel builds an 80x24 model over the local files and server 1. The local files list 40 albums
// in the catalog's four orders. Server 1 lists 150 albums in every server's six orders and samples
// 100 of them at random. The local files' first page has landed.
//
// Returns:
//   - *Model: the model.
//   - *fakeBrowser: the local files' browser.
//   - *sampleBrowser: the server's browser.
func sortModel(t *testing.T) (*Model, *fakeBrowser, *sampleBrowser) {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	files := listingBrowser(source.LocalKey, 40, 40)
	server := &sampleBrowser{fakeBrowser: listingBrowser("server:1", 150, 150), sample: catalog.DefaultPageSize, refreshes: 0}
	m := newModel(t.Context(), mocks.NewMockControls(t), &modelOptions{
		Listed: []source.Connection{
			withCapabilities(source.Connection{
				Browser: files, Sorts: index.AlbumSorts(), Key: source.LocalKey, Name: localName, Kind: source.LocalKey,
				Status: source.StatusConnected, InSearch: true,
			}),
			withCapabilities(source.Connection{
				Browser: server, Sorts: catalog.AlbumSorts(), Key: "server:1", Name: "server 1", Kind: "subsonic", Label: "Subsonic",
				Status: source.StatusUnchecked, InSearch: true,
			}),
		},
		Themes: themes, Theme: "gofi", Appearance: "dark", Log: zerolog.Nop(),
	})

	drain(t, m, send(m, tea.WindowSizeMsg{Width: 80, Height: 24}))

	return m, files, server
}

// lastQuery returns the last album query a browser was asked.
func lastQuery(t *testing.T, browser *fakeBrowser) catalog.AlbumQuery {
	t.Helper()
	require.NotEmpty(t, browser.queries)

	return browser.queries[len(browser.queries)-1]
}

// TestSortMenuKeys covers ctrl+o opening the sort menu on the order in use with the local files'
// four orders. The movement keys move its cursor within them, and enter lists the order under it.
// The open menu takes every other key but the quit keys. Esc and ctrl+o close it without listing
// anything again.
func TestSortMenuKeys(t *testing.T) {
	t.Parallel()

	m, files, _ := sortModel(t)
	_, gen := m.lineup.Generation()

	assert.Equal(t, keymap.SortMenu, ctrlKey('o').String())

	press(t, m, ctrlKey('o'))
	require.True(t, m.view.albums.Menu())
	assert.Equal(t, index.AlbumSorts(), m.view.albums.Orders())

	frame := plainFrame(m)
	assert.Contains(t, frame, "│ Recently added │")
	assert.Contains(t, frame, "│ Year           │")
	assert.NotContains(t, frame, "Most played")

	// The cursor goes down to Year, the last order, stays there, and comes back up to Name.
	for _, key := range []tea.KeyPressMsg{
		keyRune('j'), keyCode(tea.KeyDown), keyRune('j'), keyRune('j'), keyRune('k'), keyCode(tea.KeyUp),
	} {
		press(t, m, key)
	}

	for _, key := range []tea.KeyPressMsg{keyRune(']'), keyRune('v'), keyRune('?'), keyRune('3'), keyRune('a'), ctrlKey('r')} {
		assert.Nil(t, press(t, m, key), key.String())
	}

	assert.True(t, m.view.albums.Menu())
	assert.False(t, m.view.help.Open, "the open menu takes ?")
	assert.False(t, m.view.albums.GridOn())
	assert.Equal(t, panelview.TabAlbums, m.view.tab)
	assert.Len(t, files.queries, 1, "nothing was asked again")
	assert.Equal(t, tea.QuitMsg{}, press(t, m, keyRune('q')))

	press(t, m, keyCode(tea.KeyEscape))
	assert.False(t, m.view.albums.Menu(), "esc closes the menu")

	press(t, m, ctrlKey('o'))
	press(t, m, ctrlKey('o'))
	assert.False(t, m.view.albums.Menu(), "ctrl+o closes the menu")

	_, after := m.lineup.Generation()
	assert.Equal(t, gen, after, "closing lists nothing again")

	press(t, m, ctrlKey('o'))
	press(t, m, keyRune('j'))
	pressAndLoad(t, m, keyCode(tea.KeyEnter))
	assert.Equal(t, catalog.SortName, lastQuery(t, files).Sort, "enter lists the order under the cursor")
}

// TestSortChoose covers enter listing the active source again from the top in the order under the
// cursor. The listing runs in a new generation, with the picker naming the order. Enter on the
// order in use only closes the menu.
func TestSortChoose(t *testing.T) {
	t.Parallel()

	m, files, _ := sortModel(t)
	_, gen := m.lineup.Generation()

	drain(t, m, clickAlbums(t, m.view.albums, albumsview.RowZone{Index: 7}))

	press(t, m, ctrlKey('o'))
	press(t, m, keyRune('j'))
	pressAndLoad(t, m, keyCode(tea.KeyEnter))

	assert.False(t, m.view.albums.Menu())
	assert.Equal(t, 0, m.view.albums.Cursor())
	assert.Equal(t, catalog.AlbumQuery{Artist: "", Offset: 0, Limit: catalog.DefaultPageSize, Sort: catalog.SortName},
		lastQuery(t, files))
	assert.Contains(t, plainFrame(m), "Local ▾ · Name ▾")

	_, next := m.lineup.Generation()
	assert.Equal(t, gen+1, next)

	press(t, m, ctrlKey('o'))
	assert.Nil(t, send(m, keyCode(tea.KeyEnter)))
	assert.False(t, m.view.albums.Menu())

	_, same := m.lineup.Generation()
	assert.Equal(t, next, same, "the menu opens on the new order, and choosing it keeps the generation")
}

// TestSortFallback covers a source that lacks the chosen order listing in recently added, with the
// picker and the menu cursor on it. The choice comes back on a source that offers it.
func TestSortFallback(t *testing.T) {
	t.Parallel()

	m, files, server := sortModel(t)

	pressAndLoad(t, m, keyRune(']'))
	press(t, m, ctrlKey('o'))
	assert.Equal(t, catalog.AlbumSorts(), m.view.albums.Orders(), "the server offers six orders")

	for range 4 {
		press(t, m, keyRune('j'))
	}

	pressAndLoad(t, m, keyCode(tea.KeyEnter))
	assert.Equal(t, catalog.SortPlays, lastQuery(t, server.fakeBrowser).Sort)
	assert.Contains(t, plainFrame(m), "server 1 ▾ · Most played ▾")

	pressAndLoad(t, m, keyRune('['))
	assert.Equal(t, catalog.SortAdded, lastQuery(t, files).Sort)
	assert.Contains(t, plainFrame(m), "Local ▾ · Recently added ▾")

	press(t, m, ctrlKey('o'))
	press(t, m, keyCode(tea.KeyEscape))

	pressAndLoad(t, m, keyRune(']'))
	assert.Equal(t, catalog.SortPlays, lastQuery(t, server.fakeBrowser).Sort)
	assert.Contains(t, plainFrame(m), "server 1 ▾ · Most played ▾")
}

// TestSortArtist covers an artist's albums listing by year at first. The sort menu chooses another
// order for them with the artist kept. The full listing keeps its own order. The artist's order
// stays for the next artist opened.
func TestSortArtist(t *testing.T) {
	t.Parallel()

	m, files, _ := sortModel(t)
	files.byArtist = map[string][]catalog.Album{"ar-1": boardListing(source.LocalKey, 5, 0, nil)}
	artist := catalog.Artist{Source: source.LocalKey, Ref: "ar-1", Name: library.AlbumsArtist}

	drain(t, m, m.openArtist(&artist))
	assert.Equal(t, catalog.SortYear, lastQuery(t, files).Sort)

	// The menu opens on Year, two orders below Name.
	press(t, m, ctrlKey('o'))
	press(t, m, keyRune('k'))
	press(t, m, keyRune('k'))
	pressAndLoad(t, m, keyCode(tea.KeyEnter))

	assert.Equal(t, catalog.AlbumQuery{Artist: "ar-1", Offset: 0, Limit: catalog.DefaultPageSize, Sort: catalog.SortName},
		lastQuery(t, files))
	assert.Equal(t, "ar-1", m.view.albums.Artist().Ref, "the artist filter stays")
	assert.Contains(t, plainFrame(m), "Local ▾ · Name ▾")

	pressAndLoad(t, m, keyCode(tea.KeyEscape))
	assert.Equal(t, catalog.AlbumQuery{Artist: "", Offset: 0, Limit: catalog.DefaultPageSize, Sort: catalog.SortAdded},
		lastQuery(t, files))

	drain(t, m, m.openArtist(&artist))
	assert.Equal(t, catalog.SortName, lastQuery(t, files).Sort)
}

// TestSortAndSourceMenus covers the two menus never showing together. ctrl+s in the sort menu opens
// the source menu in its place, and ctrl+o hands back. On a tab without a sort picker, ctrl+o
// leaves the source menu open.
func TestSortAndSourceMenus(t *testing.T) {
	t.Parallel()

	m, _, _ := sortModel(t)

	press(t, m, ctrlKey('o'))
	press(t, m, ctrlKey('s'))
	assert.True(t, m.view.albums.Menu())
	assert.Contains(t, plainFrame(m), "server 1", "the source menu shows")
	assert.NotContains(t, plainFrame(m), "│ Recently added │")

	press(t, m, ctrlKey('o'))
	assert.True(t, m.view.albums.Menu())
	assert.Contains(t, plainFrame(m), "│ Recently added │", "the sort menu shows")

	press(t, m, keyCode(tea.KeyEscape))

	m.view.tab = panelview.TabArtists

	press(t, m, ctrlKey('o'))
	assert.False(t, m.view.menuOpen(), "the Artists tab has no sort picker")

	press(t, m, ctrlKey('s'))
	press(t, m, ctrlKey('o'))
	assert.True(t, m.view.artists.Menu(), "the source menu stays open")
	assert.NotContains(t, plainFrame(m), "│ Recently added │")
}

// TestSortMenuViews covers ctrl+o opening the menu over the Albums grid, but not over the album
// detail, which has no sort picker. A resize to the mini player closes the open menu.
func TestSortMenuViews(t *testing.T) {
	t.Parallel()

	m, _, _ := sortModel(t)

	pressAndLoad(t, m, keyRune('v'))
	require.True(t, m.view.albums.GridOn())

	press(t, m, ctrlKey('o'))
	assert.True(t, m.view.albums.Menu())
	assert.Contains(t, plainFrame(m), "│ Recently added │", "the grid draws the menu")

	press(t, m, keyCode(tea.KeyEscape))
	pressAndLoad(t, m, keyRune('v'))
	pressAndLoad(t, m, keyCode(tea.KeyEnter))
	require.True(t, detailShows(&m.view))

	press(t, m, ctrlKey('o'))
	assert.False(t, m.view.albums.Menu(), "the album detail has no sort picker")

	pressAndLoad(t, m, keyCode(tea.KeyEscape))
	press(t, m, ctrlKey('o'))
	require.True(t, m.view.albums.Menu())

	m.Update(tea.WindowSizeMsg{Width: 37, Height: 12})
	assert.False(t, m.view.albums.Menu(), "the mini player draws no menu")
}

// TestRandomSample covers the random order listing one sample, whose size does not become the
// source's count. ctrl+r draws a new sample by emptying the server's cache and asking for the first
// page again in a new generation.
func TestRandomSample(t *testing.T) {
	t.Parallel()

	m, _, server := sortModel(t)

	pressAndLoad(t, m, keyRune(']'))

	count, ok := m.follower.Total("server:1")
	require.True(t, ok)
	require.Equal(t, 150, count)

	press(t, m, ctrlKey('o'))

	for range 5 {
		press(t, m, keyRune('j'))
	}

	pressAndLoad(t, m, keyCode(tea.KeyEnter))
	assert.Equal(t, catalog.AlbumQuery{Artist: "", Offset: 0, Limit: catalog.DefaultPageSize, Sort: catalog.SortRandom},
		lastQuery(t, server.fakeBrowser))

	length, more := m.view.albums.Length()
	assert.Equal(t, catalog.DefaultPageSize, length)
	assert.False(t, more)

	count, _ = m.follower.Total("server:1")
	assert.Equal(t, 150, count, "a sample does not count the source")

	_, gen := m.lineup.Generation()
	asked := len(server.queries)

	pressAndLoad(t, m, ctrlKey('r'))
	assert.Equal(t, 1, server.refreshes)
	assert.Len(t, server.queries, asked+1)
	assert.Equal(t, catalog.SortRandom, lastQuery(t, server.fakeBrowser).Sort)
	assert.Zero(t, lastQuery(t, server.fakeBrowser).Offset)

	_, next := m.lineup.Generation()
	assert.Equal(t, gen+1, next)
}
