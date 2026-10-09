// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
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

// designAlbums returns the local albums the design boards list, padded with untitled albums up
// to the total the boards report.
func designAlbums() []sources.Album {
	return boardListing(local.Name, designAlbumCount, 0, []boardAlbum{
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
	})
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

// designView returns the TUI state each design board shows, chosen by its file name. The
// Albums boards at 80x24 list the local files, or a Navidrome server in each loading and
// failure state. The other boards show no albums.
func designView(file string) view {
	vw := view{
		albums:    newWindow[sources.Album](defaultPageSize),
		source:    localName,
		albumList: list{cursor: 0, offset: 0},
		tab:       tabAlbums,
		cursor:    0,
	}

	board := strings.TrimSuffix(filepath.Base(file), ".txt")
	if strings.HasPrefix(board, "albums-80x24-") {
		vw.source = boardServerName
	}

	switch board {
	case "compact-albums-80x24":
		deliver(vw.albums, 0, listingPage(designAlbums(), 0, designAlbumCount))
		// The board highlights Moon Safari, the third album.
		vw.albumList.cursor = 2
	case "albums-80x24-first-page-loading":
		vw.albums.missing(0, compactListRows(compactMinHeight))
	case "albums-80x24-rows-loading":
		deliver(vw.albums, 0, listingPage(rowsLoadingAlbums(), 0, rowsLoadingTotal))
		// The board highlights Tomorrow’s Harvest, the third row shown.
		vw.albumList = list{cursor: 96, offset: 94}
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

// fakeBrowser is a source's browser that serves a listing from memory and records what it is
// asked, along with the error of the context each call ran under. Its calls fail with the
// context's error once the context ends, as a server's would.
type fakeBrowser struct {
	// err fails every call when set.
	err error
	// listing holds the albums, most recently added first.
	listing []sources.Album
	// tracks are the tracks AlbumTracks returns for any album.
	tracks []sources.Track
	// queries records the album queries, in order.
	queries []sources.AlbumQuery
	// albumCtxErrs records the error of the context of each Albums call when it was made.
	albumCtxErrs []error
	// refs records the album refs AlbumTracks was asked for, in order.
	refs []string
	// trackCtxErrs records the error of the context of each AlbumTracks call when it was made.
	trackCtxErrs []error
	// total is the total Albums reports, or [sources.TotalUnknown].
	total int
}

// fakeBrowser serves the browsing tests.
var _ sources.Browser = (*fakeBrowser)(nil)

// AlbumTracks records the call and returns the tracks.
//
// Parameters:
//   - ctx: the context, whose error is recorded.
//   - album: the album's ref, which is recorded.
//
// Returns:
//   - []sources.Track: the tracks.
//   - error: the context's error, or err.
func (f *fakeBrowser) AlbumTracks(ctx context.Context, album string) ([]sources.Track, error) {
	f.refs = append(f.refs, album)
	f.trackCtxErrs = append(f.trackCtxErrs, ctx.Err())

	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	if f.err != nil {
		return nil, f.err
	}

	return f.tracks, nil
}

// Albums records the query and returns its page of the listing.
//
// Parameters:
//   - ctx: the context, whose error is recorded.
//   - q: the page, which is recorded.
//
// Returns:
//   - sources.Page[sources.Album]: the page, with total as its total.
//   - error: the context's error, or err.
func (f *fakeBrowser) Albums(ctx context.Context, q sources.AlbumQuery) (sources.Page[sources.Album], error) {
	f.queries = append(f.queries, q)
	f.albumCtxErrs = append(f.albumCtxErrs, ctx.Err())

	if ctx.Err() != nil {
		return sources.Page[sources.Album]{Items: nil, Total: 0}, ctx.Err()
	}

	if f.err != nil {
		return sources.Page[sources.Album]{Items: nil, Total: 0}, f.err
	}

	first := min(q.Offset, len(f.listing))
	last := min(first+q.Limit, len(f.listing))

	return sources.Page[sources.Album]{Items: f.listing[first:last], Total: f.total}, nil
}

// offsets returns the offsets of the album queries, in order.
//
// Returns:
//   - []int: the offsets.
func (f *fakeBrowser) offsets() []int {
	all := make([]int, 0, len(f.queries))
	for _, q := range f.queries {
		all = append(all, q.Offset)
	}

	return all
}

// listingBrowser returns a browser of length albums of the server with key that reports total.
//
// Parameters:
//   - key: the key of the source, which every album carries.
//   - length: how many albums the listing holds.
//   - total: the total Albums reports, or [sources.TotalUnknown].
//
// Returns:
//   - *fakeBrowser: the browser.
func listingBrowser(key string, length, total int) *fakeBrowser {
	return &fakeBrowser{
		err: nil, listing: boardListing(key, length, 0, nil), tracks: nil, queries: nil, albumCtxErrs: nil,
		refs: nil, trackCtxErrs: nil, total: total,
	}
}
