// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	searchmocks "github.com/nicholas-fedor/gofi/internal/search/mocks"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
	sourcemocks "github.com/nicholas-fedor/gofi/internal/sources/mocks"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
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

// designView returns the TUI state each design board shows, chosen by its file name. Every board
// lists the sources of the source menu boards, with the local files active. The Albums boards
// at 80x24 list the local files, with or without the source menu open, one artist's local
// albums, or a Navidrome server in each loading and failure state. The Albums boards of the
// full layout list the local files, with or without the source menu open. The Search board
// shows the search for "boards". The Queue board shows its queue with the cursor on Black
// Milk, the Sources board the cards of its sources, and the album detail board Mezzanine's
// tracks. The help overlay board shows the overlay over the Albums board. The other boards show
// no albums.
func designView(t *testing.T, file string) view {
	t.Helper()

	vw := view{
		albums:    newWindow[sources.Album](defaultPageSize),
		search:    nil,
		queue:     newQueueState(nil, nil),
		artist:    artistFilter{ref: "", name: ""},
		source:    localName,
		lineup:    designMenu(),
		menu:      sourceMenu{entries: nil, cursor: 0, open: false},
		albumList: list{cursor: 0, offset: 0},
		tab:       tabAlbums,
		active:    0,
		cursor:    0,
		searching: false,
		typing:    false,
	}

	board := strings.TrimSuffix(filepath.Base(file), ".txt")
	if strings.HasPrefix(board, "albums-80x24-") {
		vw.source = boardServerName
	}

	switch board {
	case "albums-80x24-source-menu":
		vw.source = localName
		deliver(vw.albums, 0, listingPage(designAlbums(), 0, designAlbumCount))
		// The board highlights Moon Safari, the third album, and opens the menu on Local.
		vw.albumList.cursor = 2
		vw.menu = sourceMenu{entries: designMenu(), cursor: 0, open: true}
	case "albums-120x36-playing", "albums-200x50-playing", "help-overlay-120x36":
		deliver(vw.albums, 0, listingPage(designAlbums(), 0, designAlbumCount))
		// The boards highlight Moon Safari, the third album.
		vw.albumList.cursor = 2
		vw.help.open = board == "help-overlay-120x36"
	case "albums-120x36-source-menu", "albums-200x50-source-menu":
		deliver(vw.albums, 0, listingPage(designAlbums(), 0, designAlbumCount))
		vw.albumList.cursor = 2
		vw.menu = sourceMenu{entries: designMenu(), cursor: 0, open: true}
	case "compact-albums-80x24":
		deliver(vw.albums, 0, listingPage(designAlbums(), 0, designAlbumCount))
		// The board highlights Moon Safari, the third album.
		vw.albumList.cursor = 2
	case "albums-80x24-first-page-loading":
		vw.albums.missing(0, listRows(compactMinHeight))
	case "albums-80x24-rows-loading":
		deliver(vw.albums, 0, listingPage(rowsLoadingAlbums(), 0, rowsLoadingTotal))
		// The board highlights Tomorrow’s Harvest, the third row shown.
		vw.albumList = list{cursor: 96, offset: 94}
	case "albums-80x24-artist":
		vw.source = localName
		vw.artist = artistFilter{ref: boardArtist, name: boardArtist}
		deliver(vw.albums, 0, sources.Page[sources.Album]{Items: artistAlbums(), Total: len(artistAlbums())})
		// The board highlights Geogaddi, the third album.
		vw.albumList.cursor = 2
	case "search-80x24":
		vw.search = boardState(t, searchRows(compactMinHeight))
		// The board highlights the first album, one row below the artist, with the results in
		// focus.
		vw.search.move("down")
		vw.searching = true
	case "queue-120x36":
		st := queueBoardState()
		vw.tab = tabQueue
		vw.queue = boardQueueState(&st, panelHeight(36))
	case "album-detail-120x36":
		deliver(vw.albums, 0, listingPage(designAlbums(), 0, designAlbumCount))
		vw.detail = detailBoardState(t)
	case "sources-120x36":
		vw.tab = tabSources
		vw.sources = boardSources(t)
		vw.lineup = menuEntries(vw.sources.lineup)
	case "albums-80x24-load-failed":
		failPage(vw.albums, 0)
	case "albums-80x24-page-failed":
		for index := range pageFailedLoaded / defaultPageSize {
			deliver(vw.albums, index, listingPage(pageFailedAlbums(), index, sources.TotalUnknown))
		}

		failPage(vw.albums, pageFailedLoaded/defaultPageSize)
		// The board highlights Disintegration, the third row shown.
		vw.albumList = list{cursor: 490, offset: 488}
	default:
		// The mini player and too small boards show no albums.
	}

	return vw
}

// designMenu returns the sources the source menu boards list: the local files and Navidrome
// connected with the counts the boards show, Jellyfin not checked yet, and Plex waiting to be
// signed in to.
func designMenu() []menuEntry {
	return []menuEntry{
		{key: local.Name, name: localName, count: menuLocalCount, status: StatusConnected, counted: true},
		{key: "jellyfin:1", name: "Jellyfin", count: 0, status: StatusUnchecked, counted: false},
		{key: boardServerKey, name: boardServerName, count: menuServerCount, status: StatusConnected, counted: true},
		{key: "plex:2", name: "Plex", count: 0, status: StatusSignIn, counted: false},
	}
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
