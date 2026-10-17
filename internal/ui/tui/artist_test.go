// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
)

// boardArtist is the artist the artist albums board lists, whose name is also its local Ref.
const boardArtist = "Boards of Canada"

// artistAlbums returns the local albums of boardArtist as the artist albums board lists them.
func artistAlbums() []sources.Album {
	named := []boardAlbum{
		{"Music Has the Right to Children", boardArtist, designtest.MinSec(70, 44), 1998},
		{"In a Beautiful Place Out in the Country", boardArtist, designtest.MinSec(29, 43), 2000},
		{"Geogaddi", boardArtist, designtest.MinSec(66, 7), 2002},
		{"The Campfire Headphase", boardArtist, designtest.MinSec(62, 12), 2005},
		{"Trans Canada Highway", boardArtist, designtest.MinSec(28, 4), 2006},
		{"Tomorrow’s Harvest", boardArtist, designtest.MinSec(62, 0), 2013},
	}

	return boardListing(sources.LocalKey, len(named), 0, named)
}

// artistModel builds an 80x24 model over the local files and one server, with the local artist
// boardArtist holding count albums, and opens that artist's albums. The local files list 40
// albums, which load before the artist opens.
func artistModel(t *testing.T, count int) (*Model, *fakeBrowser, *fakeBrowser) {
	t.Helper()

	files, server := listingBrowser(sources.LocalKey, 40, 40), listingBrowser("server:1", 30, 30)
	files.byArtist = map[string][]sources.Album{boardArtist: boardListing(sources.LocalKey, count, 0, nil)}

	m, _ := browsingModel(t, files, server)

	drain(t, m, send(m, tea.WindowSizeMsg{Width: 80, Height: 24}))
	drain(t, m, m.openArtist(&sources.Artist{Source: sources.LocalKey, Ref: boardArtist, Name: boardArtist, Albums: count}))

	return m, files, server
}

// artistOffsets returns the offsets of the queries for boardArtist's albums, in order.
func artistOffsets(browser *fakeBrowser) []int {
	var offsets []int

	for _, q := range browser.queries {
		if q.Artist == boardArtist {
			offsets = append(offsets, q.Offset)
		}
	}

	return offsets
}

// TestArtistViewPaging covers an artist's albums paging through the window as the full list
// does: the first window loads, G with the total known loads only the page that holds the last
// album, and every request names the artist. The artist's total leaves the source's album count
// alone.
func TestArtistViewPaging(t *testing.T) {
	t.Parallel()

	m, files, _ := artistModel(t, 1090)

	assert.Equal(t, []int{0}, artistOffsets(files))
	assert.Contains(t, plainFrame(m), "1–13 of 1,090")

	pressAndLoad(t, m, keyRune('G'))
	assert.Equal(t, 1089, m.view.shelf.albumList.Cursor)
	assert.Equal(t, []int{0, 1000}, artistOffsets(files), "one request, at the last offset")

	pressAndLoad(t, m, keyRune('g'))
	assert.Equal(t, 0, m.view.shelf.albumList.Cursor)
	assert.Equal(t, []int{0, 1000}, artistOffsets(files), "the first page stays loaded")

	total, ok := m.lineup.total(sources.LocalKey)
	require.True(t, ok)
	assert.Equal(t, 40, total, "the artist's total does not count the source")
}

// TestArtistViewBack covers esc on an artist's albums when no search holds results to go back
// to: the filter goes, and every album of the source loads again in a new generation. A search
// opened from the artist's albums goes back to them on esc, and stops, so a second esc goes to
// the full list. Esc on the full list does nothing.
func TestArtistViewBack(t *testing.T) {
	t.Parallel()

	m, files, _ := artistModel(t, 6)

	send(m, keyRune('/'))
	require.True(t, m.view.search.Showing())

	drain(t, m, send(m, keyCode(tea.KeyEscape)))
	assert.False(t, m.view.search.Showing())
	assert.True(t, m.view.artist.set(), "esc in the search goes back to the artist's albums")
	assert.Contains(t, headerRow(m), "gofi › Albums › Boards of Canada")

	_, gen := m.lineup.generation()
	queries := len(files.queries)

	drain(t, m, send(m, keyCode(tea.KeyEscape)))

	assert.False(t, m.view.artist.set())
	assert.False(t, m.view.search.Showing())

	_, after := m.lineup.generation()
	assert.Equal(t, gen+1, after, "leaving the artist starts a new generation")
	assert.Equal(t, []sources.AlbumQuery{{Artist: "", Offset: 0, Limit: paging.DefaultPageSize}}, files.queries[queries:])

	frame := plainFrame(m)
	assert.Contains(t, frame, "gofi › Albums      / Search artists")
	assert.Contains(t, frame, "Local ▾ · Recently added ▾")

	assert.Nil(t, send(m, keyCode(tea.KeyEscape)), "esc on the full list does nothing")
}

// TestArtistViewSourceKeys covers the source keys on an artist's albums: ctrl+r lists the
// artist again, while ] and a choice in the source menu change source and drop the artist,
// whose Ref means nothing to another source.
func TestArtistViewSourceKeys(t *testing.T) {
	t.Parallel()

	m, files, server := artistModel(t, 6)

	pressAndLoad(t, m, ctrlKey('r'))
	assert.True(t, m.view.artist.set())
	assert.Equal(t, []int{0, 0}, artistOffsets(files), "ctrl+r lists the artist again")

	pressAndLoad(t, m, keyRune(']'))
	assert.False(t, m.view.artist.set())
	assert.Equal(t, []sources.AlbumQuery{{Artist: "", Offset: 0, Limit: paging.DefaultPageSize}}, server.queries)

	chosen, _, menuServer := artistModel(t, 6)

	send(chosen, ctrlKey('s'))
	send(chosen, keyCode(tea.KeyDown))
	pressAndLoad(t, chosen, keyCode(tea.KeyEnter))

	assert.False(t, chosen.view.artist.set())
	assert.Equal(t, []sources.AlbumQuery{{Artist: "", Offset: 0, Limit: paging.DefaultPageSize}}, menuServer.queries)
}

// TestOpenArtistNeedsSource covers an artist with no Ref, or from a source the TUI does not
// list, opening nothing and leaving the generation alone.
func TestOpenArtistNeedsSource(t *testing.T) {
	t.Parallel()

	m, _ := browsingModel(t, listingBrowser(sources.LocalKey, 5, 5))
	_, gen := m.lineup.generation()

	assert.Nil(t, m.openArtist(&sources.Artist{Source: "gone:9", Ref: "ar-1", Name: boardArtist, Albums: 0}))
	assert.Nil(t, m.openArtist(&sources.Artist{Source: sources.LocalKey, Ref: "", Name: boardArtist, Albums: 0}))
	assert.False(t, m.view.artist.set())

	_, after := m.lineup.generation()
	assert.Equal(t, gen, after)
}

// TestCrumbsOf covers the breadcrumb of each view: the Search view, an artist's albums, and
// the open tab, where an artist filter left on the Albums tab does not show on another tab.
func TestCrumbsOf(t *testing.T) {
	t.Parallel()

	artist := artistFilter{ref: "ar-1", name: boardArtist}

	// tests lists each view with its breadcrumb.
	tests := []struct {
		// name names the case.
		name string
		// vw is the TUI state.
		vw view
		// want is the breadcrumb after the app name.
		want []string
	}{
		{name: "search", vw: view{search: shownSearch(t), tab: tabAlbums, artist: artist}, want: []string{"Search"}},
		{name: "artist", vw: view{tab: tabAlbums, artist: artist}, want: []string{"Albums", boardArtist}},
		{name: "other tab", vw: view{tab: tabTracks, artist: artist}, want: []string{"Tracks"}},
		{name: "albums", vw: view{tab: tabAlbums}, want: []string{"Albums"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, crumbsOf(&tt.vw))
		})
	}
}

// TestSearchOpensArtist covers enter on an artist: the Albums tab opens on the artist's source
// with only that artist's albums, under the breadcrumb Albums › artist, asked for and named in the
// Year order, while the search keeps its results. The artist's total does not become the source's count. Esc goes
// back to the results with the cursor on the artist, and closing the Search view then lists
// every album of the artist's source.
func TestSearchOpensArtist(t *testing.T) {
	t.Parallel()

	m, _, fakes := searchModel(t)
	fakes.searchers[navidromeKey].Reply = designtest.AnswerWith(0, designtest.NavidromeSearchResults(), nil)

	navidrome := fakes.browsers[navidromeKey]
	navidrome.byArtist = map[string][]sources.Album{"ar-1": boardListing(navidromeKey, 9, 0, nil)}

	searched(t, m, "boards")
	send(m, keyCode(tea.KeyDown))

	_, before := m.lineup.generation()

	drain(t, m, send(m, keyCode(tea.KeyEnter)))

	assert.False(t, m.view.search.Showing())
	assert.Equal(t, tabAlbums, m.view.tab)
	assert.Equal(t, artistFilter{ref: "ar-1", name: boardArtist}, m.view.artist)
	assert.True(t, m.view.search.Holds(), "the search keeps its results")

	src, ok := m.lineup.active()
	require.True(t, ok)
	assert.Equal(t, navidromeKey, src.Key)

	_, gen := m.lineup.generation()
	assert.Greater(t, gen, before)
	assert.Equal(t, []sources.AlbumQuery{
		{Artist: "ar-1", Offset: 0, Limit: paging.DefaultPageSize, Sort: sources.SortYear},
	}, navidrome.queries)

	_, counted := m.lineup.total(navidromeKey)
	assert.False(t, counted, "an artist's albums do not count the source")

	frame := plainFrame(m)
	assert.Contains(t, frame, "gofi › Albums › Boards of Canada")
	assert.Contains(t, frame, "Navidrome ▾ · Year ▾")
	assert.Contains(t, frame, "1–9 of 9")

	send(m, keyCode(tea.KeyEscape))

	assert.True(t, m.view.search.Showing())
	assert.False(t, m.view.search.Typing())
	assert.False(t, m.view.artist.set())

	artist, ok := m.view.search.FocusedArtist()
	require.True(t, ok)
	assert.Equal(t, "ar-1", artist.Ref)

	send(m, keyCode(tea.KeyEscape))
	drain(t, m, send(m, keyCode(tea.KeyEscape)))

	assert.False(t, m.view.search.Showing())
	assert.Equal(t, sources.AlbumQuery{Artist: "", Offset: 0, Limit: paging.DefaultPageSize}, navidrome.queries[1])
	assert.Contains(t, plainFrame(m), "Navidrome ▾ · Recently added ▾")
}
