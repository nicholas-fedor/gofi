// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
)

// AlbumsBrowser is a source's browser that lists albums, the albums of each artist and the tracks
// of any album from memory, and records what it is asked. Its calls fail with the context's error
// once the context ends, as a server's would.
type AlbumsBrowser struct {
	// Err fails every call when set.
	Err error
	// ByArtist holds the albums of each artist, by the artist's Ref. A query for an artist lists
	// them, with their count as the total.
	ByArtist map[string][]sources.Album
	// Listing holds the albums, in the listing's order.
	Listing []sources.Album
	// Tracks are the tracks AlbumTracks returns for any album.
	Tracks []sources.Track
	// Queries records the album queries, in order.
	Queries []sources.AlbumQuery
	// Refs records the album refs AlbumTracks was asked for, in order.
	Refs []string
	// Total is the total Albums reports, or [sources.TotalUnknown].
	Total int
	// FailFrom fails every page that starts at or past it, when it is above zero.
	FailFrom int
}

// listedAlbum is an album as a design board lists it.
type listedAlbum struct {
	// title is the album name.
	title string
	// artist is the album artist.
	artist string
	// length is the album length.
	length time.Duration
	// year is the release year.
	year int
}

// designAlbum is an album the Albums boards name, with the columns the 120x36 and 200x50 boards
// add.
type designAlbum struct {
	// title is the album name.
	title string
	// artist is the album artist.
	artist string
	// genre is the album's genre.
	genre string
	// length is the album length.
	length time.Duration
	// age is how long before BoardNow the album was added, which the added time counts.
	age time.Duration
	// year is the release year.
	year int
	// tracks is the album's track count.
	tracks int
}

// Listings the Albums boards show.
const (
	// AlbumsCount is the number of albums the design boards report for the local files.
	AlbumsCount = 1046
	// AlbumsCursor is the album the Albums boards highlight, Moon Safari, the third.
	AlbumsCursor = 2
	// RowsLoadingTotal is the album count of the board whose second page is still loading.
	RowsLoadingTotal = 2104
	// PageFailedLoaded is how many albums have loaded on the board whose sixth page failed.
	PageFailedLoaded = 500
	// AlbumsArtist is the artist the artist albums board lists, whose name is also its local Ref:
	// Boards of Canada, as the search boards name it.
	AlbumsArtist = SearchArtist
	// boardRadiohead is Radiohead, an artist of the Albums boards.
	boardRadiohead = "Radiohead"
	// boardBjork is Björk, an artist of the Albums boards.
	boardBjork = "Björk"
	// boardNickDrake is Nick Drake, an artist of the Albums boards.
	boardNickDrake = "Nick Drake"
	// boardDummy is Portishead's Dummy, an album of the Albums boards.
	boardDummy = "Dummy"
	// day is a day, for the ages of the design albums.
	day = 24 * time.Hour
)

// AlbumsBrowser serves the Albums view's tests.
var _ sources.Browser = (*AlbumsBrowser)(nil)

// AlbumTracks records the call and returns the tracks.
//
// Parameters:
//   - ctx: the context, whose error fails the call.
//   - album: the album's ref, which is recorded.
//
// Returns:
//   - []sources.Track: the tracks.
//   - error: the context's error, or Err.
func (b *AlbumsBrowser) AlbumTracks(ctx context.Context, album string) ([]sources.Track, error) {
	b.Refs = append(b.Refs, album)

	if ctx.Err() != nil {
		return nil, fmt.Errorf("list album: %w", ctx.Err())
	}

	if b.Err != nil {
		return nil, b.Err
	}

	return slices.Clone(b.Tracks), nil
}

// Albums records the query and returns its page of the listing, or of the artist's albums.
//
// Parameters:
//   - ctx: the context, whose error fails the call.
//   - query: the page, which is recorded.
//
// Returns:
//   - sources.Page[sources.Album]: the page, with Total as its total, or the artist's album count.
//   - error: the context's error, Err, or a failure for a page from FailFrom on.
func (b *AlbumsBrowser) Albums(ctx context.Context, query sources.AlbumQuery) (sources.Page[sources.Album], error) {
	b.Queries = append(b.Queries, query)

	switch {
	case ctx.Err() != nil:
		return sources.Page[sources.Album]{Items: nil, Total: 0}, fmt.Errorf("list albums: %w", ctx.Err())
	case b.Err != nil:
		return sources.Page[sources.Album]{Items: nil, Total: 0}, b.Err
	case b.FailFrom > 0 && query.Offset >= b.FailFrom:
		return sources.Page[sources.Album]{Items: nil, Total: 0}, errPageFailed
	}

	listing, total := b.Listing, b.Total
	if query.Artist != "" {
		listing = b.ByArtist[query.Artist]
		total = len(listing)
	}

	first := min(query.Offset, len(listing))
	last := min(first+query.Limit, len(listing))

	return sources.Page[sources.Album]{Items: slices.Clone(listing[first:last]), Total: total}, nil
}

// BoardNow returns the time the design boards count from, such as the Albums boards' added times.
//
// Returns:
//   - [time.Time]: the time.
func BoardNow() time.Time {
	return time.Date(2026, time.October, 9, 12, 0, 0, 0, time.UTC)
}

// AlbumListing returns length untitled albums of the source with key, each with its row as its
// Ref, as the filler rows of a board's listing.
//
// Parameters:
//   - key: the key of the source, which every album carries.
//   - length: how many albums the listing holds.
//
// Returns:
//   - []sources.Album: the listing.
func AlbumListing(key string, length int) []sources.Album {
	return listing(key, length, 0, nil)
}

// ArtistAlbums returns the local albums of AlbumsArtist as the artist albums board lists them.
//
// Returns:
//   - []sources.Album: the albums.
//
//nolint:mnd // The lengths and the years are the board's data.
func ArtistAlbums() []sources.Album {
	named := []listedAlbum{
		{"Music Has the Right to Children", AlbumsArtist, MinSec(70, 44), 1998},
		{"In a Beautiful Place Out in the Country", AlbumsArtist, MinSec(29, 43), 2000},
		{"Geogaddi", AlbumsArtist, MinSec(66, 7), 2002},
		{"The Campfire Headphase", AlbumsArtist, MinSec(62, 12), 2005},
		{"Trans Canada Highway", AlbumsArtist, MinSec(28, 4), 2006},
		{"Tomorrow’s Harvest", AlbumsArtist, MinSec(62, 0), 2013},
	}

	return listing(sources.LocalKey, len(named), 0, named)
}

// PageFailedAlbums returns the server's first five pages on the board whose sixth page failed.
// The board shows their last twelve albums.
//
// Returns:
//   - []sources.Album: the albums.
//
//nolint:mnd // The lengths and the years are the board's data.
func PageFailedAlbums() []sources.Album {
	return listing(ServerKey, PageFailedLoaded, 488, []listedAlbum{
		{"Unknown Pleasures", "Joy Division", MinSec(39, 24), 1979},
		{"Loveless", "My Bloody Valentine", MinSec(48, 36), 1991},
		{"Disintegration", "The Cure", MinSec(71, 47), 1989},
		{"Spiderland", "Slint", MinSec(39, 36), 1991},
		{"Doolittle", "Pixies", MinSec(38, 38), 1989},
		{"Hunky Dory", "David Bowie", MinSec(41, 50), 1971},
		{"Low", "David Bowie", MinSec(38, 26), 1977},
		{"Pink Moon", boardNickDrake, MinSec(28, 22), 1972},
		{"Blue", "Joni Mitchell", MinSec(36, 15), 1971},
		{"A Love Supreme", "John Coltrane", MinSec(33, 2), 1965},
		{"Maggot Brain", "Funkadelic", MinSec(36, 52), 1971},
		{"Horses", "Patti Smith", MinSec(43, 10), 1975},
	})
}

// RowsLoadingAlbums returns the server's first page on the board whose second page is still
// loading. The board shows its last six albums.
//
// Returns:
//   - []sources.Album: the albums.
//
//nolint:mnd // The lengths and the years are the board's data.
func RowsLoadingAlbums() []sources.Album {
	return listing(ServerKey, paging.DefaultPageSize, 94, []listedAlbum{
		{"Protection", boardArtist, MinSec(50, 13), 1994},
		{"Third", boardPortishead, MinSec(49, 18), 2008},
		{"Tomorrow’s Harvest", AlbumsArtist, MinSec(62, 0), 2013},
		{"Talkie Walkie", boardAir, MinSec(37, 36), 2004},
		{"The Private Press", "DJ Shadow", MinSec(59, 47), 2002},
		{"Amnesiac", boardRadiohead, MinSec(43, 57), 2001},
	})
}

// listing returns a source's listing of albums, with the named albums from row at on and filler
// albums in every other row. Each album's ref is its row.
//
// Parameters:
//   - key: the key of the source, which every album carries.
//   - length: how many albums the listing holds.
//   - at: the row of the first named album.
//   - named: the albums the board names, in order.
//
// Returns:
//   - []sources.Album: the listing.
//
//nolint:mnd // The filler's length and year are the boards' data.
func listing(key string, length, at int, named []listedAlbum) []sources.Album {
	albums := make([]sources.Album, 0, length)

	for i := range length {
		album := listedAlbum{title: "Album", artist: "Artist", length: time.Hour, year: 2000}
		if i >= at && i-at < len(named) {
			album = named[i-at]
		}

		albums = append(albums, sources.Album{
			Added: time.Time{}, Source: key, Ref: strconv.Itoa(i), Title: album.title, Artist: album.artist,
			Genre: "", Year: album.year, Tracks: 0, Duration: album.length,
		})
	}

	return albums
}

// daysAgo returns an age of n days and five hours, so the board's added times stay clear of the
// boundaries between their units.
//
// Parameters:
//   - n: the days.
//
// Returns:
//   - [time.Duration]: the age.
func daysAgo(n int) time.Duration {
	return time.Duration(n)*day + 5*time.Hour
}
