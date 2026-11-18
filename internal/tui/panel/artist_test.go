// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package panel_test

import (
	"testing"
	"testing/synctest"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// searchFakes are the browsers and the searchers of the search model's sources, by key.
type searchFakes struct {
	// browsers are the servers' browsers.
	browsers map[string]*library.AlbumsBrowser
	// searchers are every source's searcher.
	searchers map[string]*library.Searcher
	// local is the local files' browser.
	local *ctxBrowser
}

// artistCrumb is the header of an artist's albums on the Albums tab.
const artistCrumb = "gofi › Albums › " + library.AlbumsArtist

// searchModel builds an 80x24 TUI over the sources of the search boards.
//
// The sources show in this display order:
//   - Local, in search.
//   - Jellyfin, in search.
//   - Navidrome, in search.
//   - Plex, out of search.
//
// Each source lists 30 albums in every order a server offers. It finds nothing until a test sets
// its searcher's reply. It is called inside a synctest bubble.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *rig.Rig: the rig.
//   - searchFakes: the sources' fakes.
func searchModel(t *testing.T) (*rig.Rig, searchFakes) {
	t.Helper()

	// entries lists each source with its name and whether it is in search.
	entries := []struct {
		// key is the source's key.
		key string
		// name is the source's display name.
		name string
		// inSearch is whether a search of every source asks it.
		inSearch bool
	}{
		{source.LocalKey, "Local", true},
		{accountstest.JellyfinKey, "Jellyfin", true},
		{library.SearchNavidromeKey, "Navidrome", true},
		{library.SearchPlexKey, "Plex", false},
	}

	fakes := searchFakes{
		browsers: map[string]*library.AlbumsBrowser{}, searchers: map[string]*library.Searcher{},
		local: newCtxBrowser(rig.ListingBrowser(source.LocalKey, 30, 30)),
	}
	srcs := make([]source.Connection, 0, len(entries))

	for _, entry := range entries {
		var browser source.Browser = fakes.local

		if entry.key != source.LocalKey {
			fakes.browsers[entry.key] = rig.ListingBrowser(entry.key, 30, 30)
			browser = fakes.browsers[entry.key]
		}

		searcher := &library.Searcher{Reply: library.AnswerWith(0, catalog.Results{}, nil)}
		fakes.searchers[entry.key] = searcher

		conn := rig.Over(browser)[0]
		conn.Searcher, conn.Sorts, conn.Key, conn.Name = searcher, catalog.AlbumSorts(), entry.key, entry.name
		conn.Kind, conn.Label, conn.InSearch = "subsonic", "Subsonic", entry.inSearch
		srcs = append(srcs, conn)
	}

	r := rig.New(t, &rig.Config{Sources: srcs})
	r.Size(80, 24)

	return r, fakes
}

// searched opens the Search view and types query, one key at a time.
//
// It runs the debounce of the full query that the last key starts. Every source's answer then
// lands.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - query: the query.
func searched(t *testing.T, r *rig.Rig, query string) {
	t.Helper()

	r.Update(r.Key("/"))

	var last tea.Cmd

	for _, key := range query {
		last = r.Update(r.Key(string(key)))
	}

	r.Run(last)
}

// artistModel builds an 80x24 TUI over the local files and one server, open on a local artist.
//
// The artist is library.AlbumsArtist, who holds count albums. Its albums open as enter on the
// artist asks. The local files list 40 albums, which load before the artist opens. It is called
// inside a synctest bubble.
//
// Parameters:
//   - t: the test.
//   - count: how many albums the artist holds.
//
// Returns:
//   - *rig.Rig: the rig.
//   - *ctxBrowser: the local files' browser.
//   - *library.AlbumsBrowser: the server's browser.
func artistModel(t *testing.T, count int) (*rig.Rig, *ctxBrowser, *library.AlbumsBrowser) {
	t.Helper()

	files := newCtxBrowser(rig.ListingBrowser(source.LocalKey, 40, 40))
	server := rig.ListingBrowser("server:1", 30, 30)
	files.ByArtist = map[string][]catalog.Album{library.AlbumsArtist: library.AlbumListing(source.LocalKey, count)}

	r := rig.New(t, &rig.Config{Sources: rig.Over(files, server)})
	r.Size(80, 24)
	r.Send(panelview.OpenArtistMsg{Artist: catalog.Artist{
		Source: source.LocalKey, Ref: library.AlbumsArtist, Name: library.AlbumsArtist, Albums: count,
	}})

	return r, files, server
}

// artistOffsets returns the offsets of the queries for library.AlbumsArtist's albums, in order.
//
// Parameters:
//   - browser: the browser asked.
//
// Returns:
//   - []int: the offsets.
func artistOffsets(browser *library.AlbumsBrowser) []int {
	var offsets []int

	for _, q := range browser.Queries {
		if q.Artist == library.AlbumsArtist {
			offsets = append(offsets, q.Offset)
		}
	}

	return offsets
}

// TestArtistViewPaging covers an artist's albums paging through the window as the full list does.
//
// The first window loads. G with the total known loads only the page that holds the last album.
// Every request names the artist. The artist's total leaves the source's album count alone.
func TestArtistViewPaging(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, files, _ := artistModel(t, 1090)

		assert.Equal(t, []int{0}, artistOffsets(files.AlbumsBrowser))
		assert.Contains(t, r.Frame(), "1–13 of 1,090")

		r.Press("G")
		assert.Equal(t, 1089, listCursor(t, r, "Albums"))
		assert.Equal(t, []int{0, 1000}, artistOffsets(files.AlbumsBrowser), "one request, at the last offset")

		r.Press("g")
		assert.Equal(t, 0, listCursor(t, r, "Albums"))
		assert.Equal(t, []int{0, 1000}, artistOffsets(files.AlbumsBrowser), "the first page stays loaded")

		r.Press("ctrl+s")
		assert.Regexp(t, `^● Local +40$`, sourceLine(t, r, "Local"), "the artist's total does not count the source")
	})
}

// TestArtistViewBack covers esc on an artist's albums when no search holds results to go back to.
//
// The filter goes, and every album of the source loads again in a new generation. A search opened
// from the artist's albums goes back to them on esc and stops. A second esc then goes to the full
// list. Esc on the full list does nothing.
func TestArtistViewBack(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, files, _ := artistModel(t, 6)

		r.Press("/")
		require.Contains(t, r.Lines()[0], "gofi › Search", "the Search view shows")

		r.Press("esc")
		assert.NotContains(t, r.Lines()[0], "gofi › Search")
		assert.Contains(t, r.Lines()[0], artistCrumb, "esc in the search goes back to the artist's albums")

		require.False(t, files.generationEnded(t))

		queries := len(files.Queries)

		r.Press("esc")

		assert.NotContains(t, r.Lines()[0], library.AlbumsArtist)
		assert.NotContains(t, r.Lines()[0], "gofi › Search")
		assert.Equal(t, []catalog.AlbumQuery{{Artist: "", Offset: 0, Limit: catalog.DefaultPageSize}}, files.Queries[queries:])
		assert.False(t, files.generationEnded(t), "the full list asks in a generation of its own")
		require.Error(t, files.ctxs[queries-1].Err(), "leaving the artist starts a new generation")

		text := r.Frame()
		assert.Contains(t, text, "gofi › Albums      / Search artists")
		assert.Contains(t, text, "Local ▾ · Recently added ▾")

		assert.Nil(t, r.Update(r.Key("esc")), "esc on the full list does nothing")
	})
}

// TestArtistViewSourceKeys covers the source keys on an artist's albums.
//
// ctrl+r lists the artist again. ] and a choice in the source menu change source and drop the
// artist, whose Ref means nothing to another source.
func TestArtistViewSourceKeys(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, files, server := artistModel(t, 6)

		r.Press("ctrl+r")
		assert.Contains(t, r.Lines()[0], artistCrumb)
		assert.Equal(t, []int{0, 0}, artistOffsets(files.AlbumsBrowser), "ctrl+r lists the artist again")

		r.Press("]")
		assert.NotContains(t, r.Lines()[0], library.AlbumsArtist)
		assert.Equal(t, []catalog.AlbumQuery{{Artist: "", Offset: 0, Limit: catalog.DefaultPageSize}}, server.Queries)

		chosen, _, menuServer := artistModel(t, 6)

		chosen.Press("ctrl+s", "down", "enter")

		assert.NotContains(t, chosen.Lines()[0], library.AlbumsArtist)
		assert.Equal(t, []catalog.AlbumQuery{{Artist: "", Offset: 0, Limit: catalog.DefaultPageSize}}, menuServer.Queries)
	})
}

// TestOpenArtistNeedsSource covers an artist that opens nothing and leaves the generation alone.
//
// Such an artist has no Ref or comes from a source the TUI does not list.
func TestOpenArtistNeedsSource(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		files := newCtxBrowser(rig.ListingBrowser(source.LocalKey, 5, 5))

		r := rig.New(t, &rig.Config{Sources: rig.Over(files)})
		r.Size(80, 24)

		before := r.Frame()

		assert.Nil(t, r.Update(panelview.OpenArtistMsg{Artist: catalog.Artist{
			Source: "gone:9", Ref: "ar-1", Name: library.AlbumsArtist, Albums: 0,
		}}))
		assert.Nil(t, r.Update(panelview.OpenArtistMsg{Artist: catalog.Artist{
			Source: source.LocalKey, Ref: "", Name: library.AlbumsArtist, Albums: 0,
		}}))
		assert.Equal(t, before, r.Frame(), "no artist opens")
		assert.False(t, files.generationEnded(t))
	})
}

// TestCrumbsOf covers the breadcrumb of the part the main panel shows: the Search view over the
// open tab, the open tab's part, and the first run.
//
// An artist filter left on the Albums tab does not show on another tab.
func TestCrumbsOf(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		files := rig.ListingBrowser(source.LocalKey, 5, 5)
		files.ByArtist = map[string][]catalog.Album{"ar-1": library.AlbumListing(source.LocalKey, 1)}

		r := rig.New(t, &rig.Config{Sources: rig.Over(files)})
		r.Size(120, 36)
		r.Send(live.StateMsg(designtest.QueueState()))
		r.Send(panelview.OpenArtistMsg{Artist: catalog.Artist{
			Source: source.LocalKey, Ref: "ar-1", Name: library.AlbumsArtist, Albums: 1,
		}})

		assert.Contains(t, r.Lines()[0], artistCrumb)

		r.Press(panelview.TabTracks.Key())
		assert.Contains(t, r.Lines()[0], "gofi › Tracks ")
		assert.NotContains(t, r.Lines()[0], library.AlbumsArtist)

		r.Press(panelview.TabAlbums.Key(), "/")
		assert.Contains(t, r.Lines()[0], "gofi › Search ")

		welcome := rig.New(t, &rig.Config{Settings: map[string]string{settings.FirstRunKey: "true"}})
		welcome.Size(120, 36)
		assert.Contains(t, welcome.Lines()[0], "gofi › "+caption.FirstRunLabel)
	})
}

// TestSearchOpensArtist covers enter on an artist.
//
// The Albums tab opens on the artist's source with only that artist's albums, under the breadcrumb
// Albums › artist. They are asked for and named in the Year order, while the search keeps its
// results. The artist's total does not become the source's count. Esc goes back to the results with
// the cursor on the artist. Closing the Search view then lists every album of the artist's source.
func TestSearchOpensArtist(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		r, fakes := searchModel(t)
		fakes.searchers[library.SearchNavidromeKey].Reply = library.AnswerWith(0, library.NavidromeSearchResults(), nil)

		navidrome := fakes.browsers[library.SearchNavidromeKey]
		navidrome.ByArtist = map[string][]catalog.Album{"ar-1": library.AlbumListing(library.SearchNavidromeKey, 9)}

		searched(t, r, "boards")
		r.Update(r.Key("down"))

		local := fakes.local
		require.False(t, local.generationEnded(t))

		r.Press("enter")

		assert.NotContains(t, r.Lines()[0], "gofi › Search")
		assert.Contains(t, r.Lines()[0], artistCrumb, "the Albums tab opens on the artist")
		assert.True(t, local.generationEnded(t), "the artist lists in a new generation")
		assert.Equal(t, []catalog.AlbumQuery{
			{Artist: "ar-1", Offset: 0, Limit: catalog.DefaultPageSize, Sort: catalog.SortYear},
		}, navidrome.Queries)

		text := r.Frame()
		assert.Contains(t, text, "Navidrome ▾ · Year ▾", "the artist's source is active")
		assert.Contains(t, text, "1–9 of 9")

		r.Press("ctrl+s")
		assert.Equal(t, "● Navidrome", sourceLine(t, r, "Navidrome"), "an artist's albums do not count the source")
		r.Press("esc")

		r.Press("esc")

		assert.Contains(t, r.Lines()[0], "gofi › Search", "the search keeps its results")
		assert.False(t, typing(t, r), "the search's field does not take the keys")
		assert.Contains(t, cursorLine(t, r), library.AlbumsArtist, "the cursor stays on the artist")

		r.Update(r.Key("esc"))
		r.Press("esc")

		assert.NotContains(t, r.Lines()[0], "gofi › Search")
		assert.NotContains(t, r.Lines()[0], library.AlbumsArtist)
		require.Len(t, navidrome.Queries, 2)
		assert.Equal(t, catalog.AlbumQuery{Artist: "", Offset: 0, Limit: catalog.DefaultPageSize}, navidrome.Queries[1])
		assert.Contains(t, r.Frame(), "Navidrome ▾ · Recently added ▾")
	})
}
