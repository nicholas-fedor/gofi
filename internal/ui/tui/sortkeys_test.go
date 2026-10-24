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

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/listing"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
	"github.com/nicholas-fedor/gofi/internal/sources/roster"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/mocks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	albumsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/albums"
)

// sampleBrowser is a server's browser that lists its albums as fakeBrowser does, and lists the
// random order as [sources.SortRandom] describes: the page at offset 0 holds the first sample
// albums with their count as its total, and every later page is empty with an unknown total. It
// counts the calls to Refresh, as the cache in front of a server would.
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
//   - sources.Page[sources.Album]: the page.
//   - error: fakeBrowser's error.
func (b *sampleBrowser) Albums(ctx context.Context, q sources.AlbumQuery) (sources.Page[sources.Album], error) {
	if q.Sort != sources.SortRandom {
		return b.fakeBrowser.Albums(ctx, q)
	}

	b.queries = append(b.queries, q)
	if q.Offset > 0 {
		return sources.Page[sources.Album]{Items: []sources.Album{}, Total: sources.TotalUnknown}, nil
	}

	return sources.Page[sources.Album]{Items: b.listing[:b.sample], Total: b.sample}, nil
}

// Refresh counts the call.
func (b *sampleBrowser) Refresh() {
	b.refreshes++
}

// sortModel builds an 80x24 model over the local files, which list 40 albums in the catalog's
// four orders, and server 1, which lists 150 albums in every server's six orders and samples 100
// of them at random. The local files' first page has landed.
//
// Returns:
//   - *Model: the model.
//   - *fakeBrowser: the local files' browser.
//   - *sampleBrowser: the server's browser.
func sortModel(t *testing.T) (*Model, *fakeBrowser, *sampleBrowser) {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	files := listingBrowser(sources.LocalKey, 40, 40)
	server := &sampleBrowser{fakeBrowser: listingBrowser("server:1", 150, 150), sample: paging.DefaultPageSize, refreshes: 0}
	m := newModel(t.Context(), mocks.NewMockControls(t), &modelOptions{
		Sources: []roster.Source{
			{
				Browser: files, Sorts: local.AlbumSorts(), Key: sources.LocalKey, Name: localName, Kind: sources.LocalKey,
				Status: accounts.StatusConnected, InSearch: true,
			},
			{
				Browser: server, Sorts: listing.AlbumSorts(), Key: "server:1", Name: "server 1", Kind: "subsonic",
				Status: accounts.StatusUnchecked, InSearch: true,
			},
		},
		Themes: themes, Theme: "gofi", Appearance: "dark", Log: zerolog.Nop(),
	})

	drain(t, m, send(m, tea.WindowSizeMsg{Width: 80, Height: 24}))

	return m, files, server
}

// lastQuery returns the last album query a browser was asked.
func lastQuery(t *testing.T, browser *fakeBrowser) sources.AlbumQuery {
	t.Helper()
	require.NotEmpty(t, browser.queries)

	return browser.queries[len(browser.queries)-1]
}

// TestSortMenuKeys covers ctrl+o opening the sort menu on the order in use with the local files'
// four orders, the movement keys moving its cursor within them, the open menu taking every other
// key but the quit keys, and esc and ctrl+o closing it without listing anything again.
func TestSortMenuKeys(t *testing.T) {
	t.Parallel()

	m, files, _ := sortModel(t)
	_, gen := m.lineup.generation()

	assert.Equal(t, keymap.SortMenu, ctrlKey('o').String())

	press(t, m, ctrlKey('o'))
	require.True(t, m.view.sort.open)
	assert.Equal(t, 0, m.view.sort.cursor, "the cursor starts on the order in use")
	assert.Equal(t, local.AlbumSorts(), m.view.albums.Orders())

	frame := plainFrame(m)
	assert.Contains(t, frame, "│ Recently added │")
	assert.Contains(t, frame, "│ Year           │")
	assert.NotContains(t, frame, "Most played")

	for i, step := range []struct {
		key    tea.KeyPressMsg
		cursor int
	}{
		{keyRune('j'), 1},
		{keyCode(tea.KeyDown), 2},
		{keyRune('j'), 3},
		{keyRune('j'), 3},
		{keyRune('k'), 2},
		{keyCode(tea.KeyUp), 1},
	} {
		press(t, m, step.key)
		assert.Equal(t, step.cursor, m.view.sort.cursor, "step %d", i)
	}

	for _, key := range []tea.KeyPressMsg{keyRune(']'), keyRune('v'), keyRune('?'), keyRune('3'), keyRune('a'), ctrlKey('r')} {
		assert.Nil(t, press(t, m, key), key.String())
	}

	assert.True(t, m.view.sort.open)
	assert.False(t, m.view.help.Open, "the open menu takes ?")
	assert.False(t, m.view.albums.GridOn())
	assert.Equal(t, tabAlbums, m.view.tab)
	assert.Len(t, files.queries, 1, "nothing was asked again")
	assert.Equal(t, tea.QuitMsg{}, press(t, m, keyRune('q')))

	press(t, m, keyCode(tea.KeyEscape))
	assert.False(t, m.view.sort.open, "esc closes the menu")

	press(t, m, ctrlKey('o'))
	press(t, m, ctrlKey('o'))
	assert.False(t, m.view.sort.open, "ctrl+o closes the menu")

	_, after := m.lineup.generation()
	assert.Equal(t, gen, after, "closing lists nothing again")
}

// TestSortChoose covers enter listing the active source again from the top in the order under
// the cursor, in a new generation, with the picker naming it, and enter on the order in use only
// closing the menu.
func TestSortChoose(t *testing.T) {
	t.Parallel()

	m, files, _ := sortModel(t)
	_, gen := m.lineup.generation()

	drain(t, m, clickAlbums(t, m.view.albums, albumsview.RowZone{Index: 7}))

	press(t, m, ctrlKey('o'))
	press(t, m, keyRune('j'))
	pressAndLoad(t, m, keyCode(tea.KeyEnter))

	assert.False(t, m.view.sort.open)
	assert.Equal(t, 0, m.view.albums.Cursor())
	assert.Equal(t, sources.AlbumQuery{Artist: "", Offset: 0, Limit: paging.DefaultPageSize, Sort: sources.SortName},
		lastQuery(t, files))
	assert.Contains(t, plainFrame(m), "Local ▾ · Name ▾")

	_, next := m.lineup.generation()
	assert.Equal(t, gen+1, next)

	press(t, m, ctrlKey('o'))
	assert.Equal(t, 1, m.view.sort.cursor, "the cursor opens on the new order")
	assert.Nil(t, send(m, keyCode(tea.KeyEnter)))
	assert.False(t, m.view.sort.open)

	_, same := m.lineup.generation()
	assert.Equal(t, next, same, "choosing the order in use keeps the generation")
}

// TestSortFallback covers a source that lacks the chosen order listing in recently added, with
// the picker and the menu cursor on it, and the choice coming back on a source that offers it.
func TestSortFallback(t *testing.T) {
	t.Parallel()

	m, files, server := sortModel(t)

	pressAndLoad(t, m, keyRune(']'))
	press(t, m, ctrlKey('o'))
	assert.Equal(t, listing.AlbumSorts(), m.view.albums.Orders(), "the server offers six orders")

	for range 4 {
		press(t, m, keyRune('j'))
	}

	pressAndLoad(t, m, keyCode(tea.KeyEnter))
	assert.Equal(t, sources.SortPlays, lastQuery(t, server.fakeBrowser).Sort)
	assert.Contains(t, plainFrame(m), "server 1 ▾ · Most played ▾")

	pressAndLoad(t, m, keyRune('['))
	assert.Equal(t, sources.SortAdded, lastQuery(t, files).Sort)
	assert.Contains(t, plainFrame(m), "Local ▾ · Recently added ▾")

	press(t, m, ctrlKey('o'))
	assert.Equal(t, 0, m.view.sort.cursor, "the menu opens on the order in use")
	press(t, m, keyCode(tea.KeyEscape))

	pressAndLoad(t, m, keyRune(']'))
	assert.Equal(t, sources.SortPlays, lastQuery(t, server.fakeBrowser).Sort)
	assert.Contains(t, plainFrame(m), "server 1 ▾ · Most played ▾")
}

// TestSortArtist covers an artist's albums listing by year at first, the sort menu choosing
// another order for them with the artist kept, the full listing keeping its own order, and the
// artist's order staying for the next artist opened.
func TestSortArtist(t *testing.T) {
	t.Parallel()

	m, files, _ := sortModel(t)
	files.byArtist = map[string][]sources.Album{"ar-1": boardListing(sources.LocalKey, 5, 0, nil)}
	artist := sources.Artist{Source: sources.LocalKey, Ref: "ar-1", Name: designtest.AlbumsArtist}

	drain(t, m, m.openArtist(&artist))
	assert.Equal(t, sources.SortYear, lastQuery(t, files).Sort)

	press(t, m, ctrlKey('o'))
	assert.Equal(t, 3, m.view.sort.cursor, "the menu opens on Year")

	press(t, m, keyRune('k'))
	press(t, m, keyRune('k'))
	pressAndLoad(t, m, keyCode(tea.KeyEnter))

	assert.Equal(t, sources.AlbumQuery{Artist: "ar-1", Offset: 0, Limit: paging.DefaultPageSize, Sort: sources.SortName},
		lastQuery(t, files))
	assert.Equal(t, "ar-1", m.view.albums.Artist().Ref, "the artist filter stays")
	assert.Contains(t, plainFrame(m), "Local ▾ · Name ▾")

	pressAndLoad(t, m, keyCode(tea.KeyEscape))
	assert.Equal(t, sources.AlbumQuery{Artist: "", Offset: 0, Limit: paging.DefaultPageSize, Sort: sources.SortAdded},
		lastQuery(t, files))

	drain(t, m, m.openArtist(&artist))
	assert.Equal(t, sources.SortName, lastQuery(t, files).Sort)
}

// TestSortAndSourceMenus covers the two menus never showing together: ctrl+s in the sort menu
// opens the source menu in its place and ctrl+o hands back, while on a tab without a sort
// picker ctrl+o leaves the source menu open.
func TestSortAndSourceMenus(t *testing.T) {
	t.Parallel()

	m, _, _ := sortModel(t)

	press(t, m, ctrlKey('o'))
	press(t, m, ctrlKey('s'))
	assert.True(t, m.view.menu.open)
	assert.False(t, m.view.sort.open)
	assert.NotContains(t, plainFrame(m), "│ Recently added │")

	press(t, m, ctrlKey('o'))
	assert.False(t, m.view.menu.open)
	assert.True(t, m.view.sort.open)

	press(t, m, keyCode(tea.KeyEscape))

	m.view.tab = tabArtists

	press(t, m, ctrlKey('o'))
	assert.False(t, m.view.sort.open, "the Artists tab has no sort picker")

	press(t, m, ctrlKey('s'))
	press(t, m, ctrlKey('o'))
	assert.True(t, m.view.menu.open)
	assert.False(t, m.view.sort.open)
}

// TestSortMenuViews covers ctrl+o opening the menu over the Albums grid, but not over the album
// detail, which has no sort picker, and a resize to the mini player closing the open menu.
func TestSortMenuViews(t *testing.T) {
	t.Parallel()

	m, _, _ := sortModel(t)

	pressAndLoad(t, m, keyRune('v'))
	require.True(t, m.view.albums.GridOn())

	press(t, m, ctrlKey('o'))
	assert.True(t, m.view.sort.open)
	assert.Contains(t, plainFrame(m), "│ Recently added │", "the grid draws the menu")

	press(t, m, keyCode(tea.KeyEscape))
	pressAndLoad(t, m, keyRune('v'))
	pressAndLoad(t, m, keyCode(tea.KeyEnter))
	require.NotNil(t, m.view.detail)

	press(t, m, ctrlKey('o'))
	assert.False(t, m.view.sort.open, "the album detail has no sort picker")

	pressAndLoad(t, m, keyCode(tea.KeyEscape))
	press(t, m, ctrlKey('o'))
	require.True(t, m.view.sort.open)

	m.Update(tea.WindowSizeMsg{Width: 37, Height: 12})
	assert.False(t, m.view.sort.open, "the mini player draws no menu")
}

// TestRandomSample covers the random order listing one sample, whose size does not become the
// source's count, and ctrl+r drawing a new sample by emptying the server's cache and asking for
// the first page again in a new generation.
func TestRandomSample(t *testing.T) {
	t.Parallel()

	m, _, server := sortModel(t)

	pressAndLoad(t, m, keyRune(']'))

	count, ok := m.lineup.total("server:1")
	require.True(t, ok)
	require.Equal(t, 150, count)

	press(t, m, ctrlKey('o'))

	for range 5 {
		press(t, m, keyRune('j'))
	}

	pressAndLoad(t, m, keyCode(tea.KeyEnter))
	assert.Equal(t, sources.AlbumQuery{Artist: "", Offset: 0, Limit: paging.DefaultPageSize, Sort: sources.SortRandom},
		lastQuery(t, server.fakeBrowser))

	length, more := m.view.albums.Length()
	assert.Equal(t, paging.DefaultPageSize, length)
	assert.False(t, more)

	count, _ = m.lineup.total("server:1")
	assert.Equal(t, 150, count, "a sample does not count the source")

	_, gen := m.lineup.generation()
	asked := len(server.queries)

	pressAndLoad(t, m, ctrlKey('r'))
	assert.Equal(t, 1, server.refreshes)
	assert.Len(t, server.queries, asked+1)
	assert.Equal(t, sources.SortRandom, lastQuery(t, server.fakeBrowser).Sort)
	assert.Zero(t, lastQuery(t, server.fakeBrowser).Offset)

	_, next := m.lineup.generation()
	assert.Equal(t, gen+1, next)
}
