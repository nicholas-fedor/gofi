// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strconv"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	searchmocks "github.com/nicholas-fedor/gofi/internal/search/mocks"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
	sourcemocks "github.com/nicholas-fedor/gofi/internal/sources/mocks"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/mocks"
)

// mmss builds a duration from minutes and seconds.
func mmss(m, s int) time.Duration {
	return time.Duration(m)*time.Minute + time.Duration(s)*time.Second
}

// designState is the sample playback state the design boards show.
func designState() playback.State {
	// tracks lists the Mezzanine album tracks the design boards show, in queue order.
	tracks := []struct {
		title  string
		length time.Duration
	}{
		{"Dissolved Girl", mmss(6, 5)},
		{"Man Next Door", mmss(5, 55)},
		{"Black Milk", mmss(6, 20)},
		{"Mezzanine", mmss(5, 54)},
		{"Group Four", mmss(8, 13)},
		{"(Exchange)", mmss(4, 12)},
		{"Glory Box", mmss(5, 6)},
		{"Roads", mmss(5, 5)},
		{"Sour Times", mmss(4, 11)},
		{"La femme d’argent", mmss(7, 11)},
		{"Sexy Boy", mmss(4, 58)},
		{"Kelly Watch the Stars", mmss(3, 44)},
		{"All I Need", mmss(4, 28)},
	}

	queue := make([]playback.Entry, 0, len(tracks))
	for i, t := range tracks {
		queue = append(queue, playback.Entry{ID: uint64(i + 1), Item: playback.Item{
			Source:   local.Name,
			Ref:      "",
			Title:    t.title,
			Artist:   "Massive Attack",
			Album:    "Mezzanine",
			Year:     1998,
			Duration: t.length,
		}})
	}

	return playback.State{
		Queue:    queue,
		Current:  1,
		Position: mmss(2, 7),
		Duration: mmss(6, 5),
		Volume:   0.72,
		Status:   playback.StatusPlaying,
		Repeat:   playback.RepeatAll,
	}
}

// gofiPalette returns the palette of the first built-in theme, gofi dark, which the design
// renders use.
func gofiPalette(t *testing.T) *palette {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	p := newPalette(themes[0])

	return &p
}

// terminalPalette returns the palette of the built-in Terminal theme, which draws with the
// terminal's own colors.
func terminalPalette(t *testing.T) *palette {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	th, err := theme.Resolve(themes, theme.TerminalID, theme.Dark)
	require.NoError(t, err)

	p := newPalette(th)

	return &p
}

// Listings the design boards show.
const (
	// designAlbumCount is the number of albums the design boards report for the local files.
	designAlbumCount = 1046
	// boardServerKey is the key of the Navidrome server the loading and failure boards list.
	boardServerKey = "navidrome:3"
	// boardServerName is the display name of the Navidrome server the boards list.
	boardServerName = "Navidrome"
	// rowsLoadingTotal is the album count of the board whose second page is still loading.
	rowsLoadingTotal = 2104
	// pageFailedLoaded is how many albums have loaded on the board whose sixth page failed.
	pageFailedLoaded = 500
	// menuLocalCount is the count the source menu boards show for the local files.
	menuLocalCount = 1046
	// menuServerCount is the count the source menu boards show for the Navidrome server.
	menuServerCount = 2104
)

// boardAlbum is an album as a design board lists it.
type boardAlbum struct {
	// title is the album name.
	title string
	// artist is the album artist.
	artist string
	// length is the album length.
	length time.Duration
	// year is the release year.
	year int
}

// boardListing returns a source's listing of albums, with the named albums from row at on and
// filler albums in every other row. Each album's ref is its row.
//
// Parameters:
//   - key: the key of the source, which every album carries.
//   - length: how many albums the listing holds.
//   - at: the row of the first named album.
//   - named: the albums the board names, in order.
//
// Returns:
//   - []sources.Album: the listing.
func boardListing(key string, length, at int, named []boardAlbum) []sources.Album {
	albums := make([]sources.Album, 0, length)

	for i := range length {
		album := boardAlbum{title: "Album", artist: "Artist", length: time.Hour, year: 2000}
		if i >= at && i-at < len(named) {
			album = named[i-at]
		}

		albums = append(albums, sources.Album{
			Source: key, Ref: strconv.Itoa(i), Title: album.title, Artist: album.artist, Year: album.year,
			Tracks: 0, Duration: album.length,
		})
	}

	return albums
}

// listingPage returns one page of a listing as a source with pages of defaultPageSize albums
// returns it.
//
// Parameters:
//   - albums: the listing.
//   - index: the index of the page.
//   - total: the total the source reports, or [sources.TotalUnknown].
//
// Returns:
//   - sources.Page[sources.Album]: the page.
func listingPage(albums []sources.Album, index, total int) sources.Page[sources.Album] {
	first := min(index*defaultPageSize, len(albums))
	last := min(first+defaultPageSize, len(albums))

	return sources.Page[sources.Album]{Items: albums[first:last], Total: total}
}

// failPage fails a page in win as a fetch that missing asked for would.
//
// Parameters:
//   - win: the window.
//   - index: the index of the page.
func failPage(win *window[sources.Album], index int) {
	win.loading[index] = struct{}{}
	win.fail(index, errWindowLoad)
}

// designAlbums returns the local albums the design boards list, with the track counts the
// 120x36 board shows, padded with untitled albums up to the total the boards report.
func designAlbums() []sources.Album {
	albums := boardListing(local.Name, designAlbumCount, 0, []boardAlbum{
		{"Mezzanine", "Massive Attack", mmss(63, 23), 1998},
		{"Dummy", "Portishead", mmss(49, 16), 1994},
		{"Moon Safari", "Air", mmss(43, 46), 1998},
		{"Endtroducing.....", "DJ Shadow", mmss(63, 3), 1996},
		{"In Rainbows", "Radiohead", mmss(42, 39), 2007},
		{"Kid A", "Radiohead", mmss(49, 56), 2000},
		{"Donuts", "J Dilla", mmss(43, 16), 2006},
		{"Since I Left You", "The Avalanches", mmss(60, 5), 2000},
		{"Selected Ambient Works 85–92", "Aphex Twin", mmss(74, 26), 1992},
		{"Music Has the Right to Children", "Boards of Canada", mmss(70, 44), 1998},
		{"Blue Lines", "Massive Attack", mmss(45, 1), 1991},
		{"Homogenic", "Björk", mmss(43, 35), 1997},
		{"Ágætis byrjun", "Sigur Rós", mmss(71, 50), 1999},
		{"Mm..Food", "MF DOOM", mmss(48, 51), 2004},
		{"Vespertine", "Björk", mmss(55, 39), 2001},
		{"Geogaddi", "Boards of Canada", mmss(66, 7), 2002},
		{"Hounds of Love", "Kate Bush", mmss(47, 36), 1985},
		{"Loveless", "My Bloody Valentine", mmss(48, 36), 1991},
		{"Ambient 1: Music for Airports", "Brian Eno", mmss(48, 27), 1978},
		{"The Low End Theory", "A Tribe Called Quest", mmss(48, 3), 1991},
		{"Untrue", "Burial", mmss(50, 42), 2007},
		{"Discovery", "Daft Punk", mmss(60, 50), 2001},
		{"Heaven or Las Vegas", "Cocteau Twins", mmss(37, 47), 1990},
		{"Pink Moon", "Nick Drake", mmss(28, 22), 1972},
		{"Kind of Blue", "Miles Davis", mmss(45, 44), 1959},
	})

	for i, tracks := range []int{11, 11, 10, 13, 10, 10, 31, 18, 13, 18, 9, 10, 10, 15, 12, 23, 12, 11, 4, 14, 13, 14, 10, 11, 5} {
		albums[i].Tracks = tracks
	}

	return albums
}

// rowsLoadingAlbums returns the server's first page on the board whose second page is still
// loading. The board shows its last six albums.
func rowsLoadingAlbums() []sources.Album {
	return boardListing(boardServerKey, defaultPageSize, 94, []boardAlbum{
		{"Protection", "Massive Attack", mmss(50, 13), 1994},
		{"Third", "Portishead", mmss(49, 18), 2008},
		{"Tomorrow’s Harvest", "Boards of Canada", mmss(62, 0), 2013},
		{"Talkie Walkie", "Air", mmss(37, 36), 2004},
		{"The Private Press", "DJ Shadow", mmss(59, 47), 2002},
		{"Amnesiac", "Radiohead", mmss(43, 57), 2001},
	})
}

// pageFailedAlbums returns the server's first five pages on the board whose sixth page failed.
// The board shows their last twelve albums.
func pageFailedAlbums() []sources.Album {
	return boardListing(boardServerKey, pageFailedLoaded, 488, []boardAlbum{
		{"Unknown Pleasures", "Joy Division", mmss(39, 24), 1979},
		{"Loveless", "My Bloody Valentine", mmss(48, 36), 1991},
		{"Disintegration", "The Cure", mmss(71, 47), 1989},
		{"Spiderland", "Slint", mmss(39, 36), 1991},
		{"Doolittle", "Pixies", mmss(38, 38), 1989},
		{"Hunky Dory", "David Bowie", mmss(41, 50), 1971},
		{"Low", "David Bowie", mmss(38, 26), 1977},
		{"Pink Moon", "Nick Drake", mmss(28, 22), 1972},
		{"Blue", "Joni Mitchell", mmss(36, 15), 1971},
		{"A Love Supreme", "John Coltrane", mmss(33, 2), 1965},
		{"Maggot Brain", "Funkadelic", mmss(36, 52), 1971},
		{"Horses", "Patti Smith", mmss(43, 10), 1975},
	})
}

// lineup returns n sources keyed s0, s1 and on, each browsing and searching through a mock with
// no expectations, so switching or refreshing that calls a source fails the test.
func lineup(t *testing.T, n int) []Source {
	t.Helper()

	list := make([]Source, 0, n)
	for i := range n {
		list = append(list, Source{
			Browser: sourcemocks.NewMockBrowser(t), Searcher: searchmocks.NewMockSearcher(t), Err: nil,
			Key: "s" + strconv.Itoa(i), Name: "source " + strconv.Itoa(i), Kind: "subsonic",
			Status: StatusUnchecked, InSearch: true,
		})
	}

	return list
}

// modelOver builds a model over the browsers, without sending it a window size, so nothing is
// loaded. The first browser is the local files and the others are servers named "server 1" on,
// in order. A mock controller with no expectations drives it.
//
// Parameters:
//   - t: the test.
//   - browsers: the browsers of the sources, in display order.
//
// Returns:
//   - *Model: the model.
//   - *mocks.MockControls: the controller mock, for setting expectations.
func modelOver(t *testing.T, browsers ...sources.Browser) (*Model, *mocks.MockControls) {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	srcs := make([]Source, 0, len(browsers))
	for i, browser := range browsers {
		key, name := local.Name, localName
		if i > 0 {
			key, name = "server:"+strconv.Itoa(i), "server "+strconv.Itoa(i)
		}

		srcs = append(srcs, Source{
			Browser: browser, Searcher: nil, Err: nil, Key: key, Name: name, Kind: key,
			Status: StatusUnchecked, InSearch: true,
		})
	}

	ctrl := mocks.NewMockControls(t)
	m := NewModel(t.Context(), ctrl, &Options{
		Sources: srcs, Themes: themes, Theme: "gofi", Appearance: "dark", Log: zerolog.Nop(),
	})

	return m, ctrl
}

// tabsModel builds the model of modelOver at a window size, with every page the first frame
// asks for landed.
//
// Parameters:
//   - t: the test.
//   - width: the window width.
//   - height: the window height.
//   - browsers: the browsers of the sources, in display order.
//
// Returns:
//   - *Model: the model.
//   - *mocks.MockControls: the controller mock, for setting expectations.
func tabsModel(t *testing.T, width, height int, browsers ...sources.Browser) (*Model, *mocks.MockControls) {
	t.Helper()

	m, ctrl := modelOver(t, browsers...)

	_, cmd := m.Update(tea.WindowSizeMsg{Width: width, Height: height})
	drain(t, m, cmd)

	return m, ctrl
}
