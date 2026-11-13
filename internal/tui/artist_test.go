// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	albumsview "github.com/nicholas-fedor/gofi/internal/tui/panel/albums"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// artistModel builds an 80x24 model over the local files and one server, and opens the albums of
// the local artist library.AlbumsArtist, who holds count albums. The local files list 40 albums,
// which load before the artist opens.
func artistModel(t *testing.T, count int) (*Model, *fakeBrowser, *fakeBrowser) {
	t.Helper()

	files, server := listingBrowser(source.LocalKey, 40, 40), listingBrowser("server:1", 30, 30)
	files.byArtist = map[string][]catalog.Album{library.AlbumsArtist: boardListing(source.LocalKey, count, 0, nil)}

	m, _ := browsingModel(t, files, server)

	drain(t, m, send(m, tea.WindowSizeMsg{Width: 80, Height: 24}))
	drain(t, m, m.openArtist(&catalog.Artist{Source: source.LocalKey, Ref: library.AlbumsArtist, Name: library.AlbumsArtist, Albums: count}))

	return m, files, server
}

// artistOffsets returns the offsets of the queries for library.AlbumsArtist's albums, in order.
func artistOffsets(browser *fakeBrowser) []int {
	var offsets []int

	for _, q := range browser.queries {
		if q.Artist == library.AlbumsArtist {
			offsets = append(offsets, q.Offset)
		}
	}

	return offsets
}

// TestArtistViewPaging covers an artist's albums paging through the window as the full list does.
// The first window loads. G with the total known loads only the page that holds the last album.
// Every request names the artist. The artist's total leaves the source's album count alone.
func TestArtistViewPaging(t *testing.T) {
	t.Parallel()

	m, files, _ := artistModel(t, 1090)

	assert.Equal(t, []int{0}, artistOffsets(files))
	assert.Contains(t, plainFrame(m), "1–13 of 1,090")

	pressAndLoad(t, m, keyRune('G'))
	assert.Equal(t, 1089, m.view.albums.Cursor())
	assert.Equal(t, []int{0, 1000}, artistOffsets(files), "one request, at the last offset")

	pressAndLoad(t, m, keyRune('g'))
	assert.Equal(t, 0, m.view.albums.Cursor())
	assert.Equal(t, []int{0, 1000}, artistOffsets(files), "the first page stays loaded")

	total, ok := m.follower.Total(source.LocalKey)
	require.True(t, ok)
	assert.Equal(t, 40, total, "the artist's total does not count the source")
}

// TestArtistViewBack covers esc on an artist's albums when no search holds results to go back to.
// The filter goes, and every album of the source loads again in a new generation. A search opened
// from the artist's albums goes back to them on esc and stops. A second esc then goes to the full
// list. Esc on the full list does nothing.
func TestArtistViewBack(t *testing.T) {
	t.Parallel()

	m, files, _ := artistModel(t, 6)

	send(m, keyRune('/'))
	require.True(t, m.view.search.Showing())

	drain(t, m, send(m, keyCode(tea.KeyEscape)))
	assert.False(t, m.view.search.Showing())
	assert.NotEmpty(t, m.view.albums.Artist().Ref, "esc in the search goes back to the artist's albums")
	assert.Contains(t, headerRow(m), "gofi › Albums › Boards of Canada")

	_, gen := m.lineup.Generation()
	queries := len(files.queries)

	drain(t, m, send(m, keyCode(tea.KeyEscape)))

	assert.Empty(t, m.view.albums.Artist().Ref)
	assert.False(t, m.view.search.Showing())

	_, after := m.lineup.Generation()
	assert.Equal(t, gen+1, after, "leaving the artist starts a new generation")
	assert.Equal(t, []catalog.AlbumQuery{{Artist: "", Offset: 0, Limit: catalog.DefaultPageSize}}, files.queries[queries:])

	frame := plainFrame(m)
	assert.Contains(t, frame, "gofi › Albums      / Search artists")
	assert.Contains(t, frame, "Local ▾ · Recently added ▾")

	assert.Nil(t, send(m, keyCode(tea.KeyEscape)), "esc on the full list does nothing")
}

// TestArtistViewSourceKeys covers the source keys on an artist's albums. ctrl+r lists the artist
// again. ] and a choice in the source menu change source and drop the artist, whose Ref means
// nothing to another source.
func TestArtistViewSourceKeys(t *testing.T) {
	t.Parallel()

	m, files, server := artistModel(t, 6)

	pressAndLoad(t, m, ctrlKey('r'))
	assert.NotEmpty(t, m.view.albums.Artist().Ref)
	assert.Equal(t, []int{0, 0}, artistOffsets(files), "ctrl+r lists the artist again")

	pressAndLoad(t, m, keyRune(']'))
	assert.Empty(t, m.view.albums.Artist().Ref)
	assert.Equal(t, []catalog.AlbumQuery{{Artist: "", Offset: 0, Limit: catalog.DefaultPageSize}}, server.queries)

	chosen, _, menuServer := artistModel(t, 6)

	send(chosen, ctrlKey('s'))
	send(chosen, keyCode(tea.KeyDown))
	pressAndLoad(t, chosen, keyCode(tea.KeyEnter))

	assert.Empty(t, chosen.view.albums.Artist().Ref)
	assert.Equal(t, []catalog.AlbumQuery{{Artist: "", Offset: 0, Limit: catalog.DefaultPageSize}}, menuServer.queries)
}

// TestOpenArtistNeedsSource covers an artist with no Ref, or from a source the TUI does not
// list, opening nothing and leaving the generation alone.
func TestOpenArtistNeedsSource(t *testing.T) {
	t.Parallel()

	m, _ := browsingModel(t, listingBrowser(source.LocalKey, 5, 5))
	_, gen := m.lineup.Generation()

	assert.Nil(t, m.openArtist(&catalog.Artist{Source: "gone:9", Ref: "ar-1", Name: library.AlbumsArtist, Albums: 0}))
	assert.Nil(t, m.openArtist(&catalog.Artist{Source: source.LocalKey, Ref: "", Name: library.AlbumsArtist, Albums: 0}))
	assert.Empty(t, m.view.albums.Artist().Ref)

	_, after := m.lineup.Generation()
	assert.Equal(t, gen, after)
}

// TestCrumbsOf covers the breadcrumb of the part the main panel shows: the Search view over the
// open tab, the open tab's part, and the first run. An artist filter left on the Albums tab does not
// show on another tab.
func TestCrumbsOf(t *testing.T) {
	t.Parallel()

	m, _ := fullTestModel(t)
	m.view.albums.Filter(albumsview.Artist{Ref: "ar-1", Name: library.AlbumsArtist})

	m.view.tab = panelview.TabAlbums
	assert.Equal(t, []string{"Albums", library.AlbumsArtist}, crumbsOf(&m.view))

	m.view.tab = panelview.TabTracks
	assert.Equal(t, []string{"Tracks"}, crumbsOf(&m.view))

	searching := view{tabs: tabSpecs(), search: shownSearch(t), tab: panelview.TabAlbums}
	assert.Equal(t, []string{"Search"}, crumbsOf(&searching))

	m.view.welcome = welcomeBoard(t)
	assert.Equal(t, []string{caption.FirstRunLabel}, crumbsOf(&m.view))
}

// TestSearchOpensArtist covers enter on an artist. The Albums tab opens on the artist's source with
// only that artist's albums, under the breadcrumb Albums › artist. They are asked for and named in
// the Year order, while the search keeps its results. The artist's total does not become the
// source's count. Esc goes back to the results with the cursor on the artist. Closing the Search
// view then lists every album of the artist's source.
func TestSearchOpensArtist(t *testing.T) {
	t.Parallel()

	m, _, fakes := searchModel(t)
	fakes.searchers[navidromeKey].Reply = library.AnswerWith(0, library.NavidromeSearchResults(), nil)

	navidrome := fakes.browsers[navidromeKey]
	navidrome.byArtist = map[string][]catalog.Album{"ar-1": boardListing(navidromeKey, 9, 0, nil)}

	searched(t, m, "boards")
	send(m, keyCode(tea.KeyDown))

	_, before := m.lineup.Generation()

	drain(t, m, send(m, keyCode(tea.KeyEnter)))

	assert.False(t, m.view.search.Showing())
	assert.Equal(t, panelview.TabAlbums, m.view.tab)
	assert.Equal(t, albumsview.Artist{Ref: "ar-1", Name: library.AlbumsArtist}, m.view.albums.Artist())
	assert.True(t, m.view.search.Holds(), "the search keeps its results")

	src, ok := m.lineup.Active()
	require.True(t, ok)
	assert.Equal(t, navidromeKey, src.Key)

	_, gen := m.lineup.Generation()
	assert.Greater(t, gen, before)
	assert.Equal(t, []catalog.AlbumQuery{
		{Artist: "ar-1", Offset: 0, Limit: catalog.DefaultPageSize, Sort: catalog.SortYear},
	}, navidrome.queries)

	_, counted := m.follower.Total(navidromeKey)
	assert.False(t, counted, "an artist's albums do not count the source")

	frame := plainFrame(m)
	assert.Contains(t, frame, "gofi › Albums › Boards of Canada")
	assert.Contains(t, frame, "Navidrome ▾ · Year ▾")
	assert.Contains(t, frame, "1–9 of 9")

	drain(t, m, send(m, keyCode(tea.KeyEscape)))

	assert.True(t, m.view.search.Showing())
	assert.False(t, m.view.search.Typing())
	assert.Empty(t, m.view.albums.Artist().Ref)

	artist, ok := m.view.search.FocusedArtist()
	require.True(t, ok)
	assert.Equal(t, "ar-1", artist.Ref)

	send(m, keyCode(tea.KeyEscape))
	drain(t, m, send(m, keyCode(tea.KeyEscape)))

	assert.False(t, m.view.search.Showing())
	assert.Equal(t, catalog.AlbumQuery{Artist: "", Offset: 0, Limit: catalog.DefaultPageSize}, navidrome.queries[1])
	assert.Contains(t, plainFrame(m), "Navidrome ▾ · Recently added ▾")
}
