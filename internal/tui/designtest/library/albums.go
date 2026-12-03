// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
)

// AlbumsBrowser is a source's browser that lists albums, the albums of each artist and the tracks
// of any album from memory. It records what it is asked, along with the error of the context each
// call ran under. Its calls fail with the context's error once the context ends, as a server's
// would.
type AlbumsBrowser struct {
	// Err fails every call when set.
	Err error
	// ByArtist holds the albums of each artist, by the artist's Ref. A query for an artist lists
	// them, with their count as the total.
	ByArtist map[string][]catalog.Album
	// Listing holds the albums, in the listing's order.
	Listing []catalog.Album
	// Tracks are the tracks AlbumTracks returns for any album.
	Tracks []catalog.Track
	// Queries records the album queries, in order.
	Queries []catalog.AlbumQuery
	// AlbumCtxErrs records the error of the context of each Albums call when it was made.
	AlbumCtxErrs []error
	// Refs records the album refs AlbumTracks was asked for, in order.
	Refs []string
	// TrackCtxErrs records the error of the context of each AlbumTracks call when it was made.
	TrackCtxErrs []error
	// Total is the total Albums reports, or [catalog.TotalUnknown].
	Total int
	// FailFrom fails every page that starts at or past it, when it is above zero.
	FailFrom int
	// Counted makes AlbumTracks return, while Tracks is nil, as many tracks as the listed album
	// with the ref counts, which last as long as the album in all.
	Counted bool
	// mu guards the records of the calls, which calls running at once make, as a page of favorite
	// albums looks up its albums' tracks.
	mu sync.Mutex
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
	// AlbumsCursor is the album the Albums boards highlight. It is the third, Moon Safari.
	AlbumsCursor = 2
	// RowsLoadingTotal is the album count of the board whose second page is still loading.
	RowsLoadingTotal = 2104
	// PageFailedLoaded is how many albums have loaded on the board whose sixth page failed.
	PageFailedLoaded = 500
	// AlbumsArtist is the artist the artist albums board lists, whose name is also its local Ref.
	// It is Boards of Canada, as the search boards name it.
	AlbumsArtist = SearchArtist
	// BoardRadiohead is Radiohead, an artist of the Albums boards.
	BoardRadiohead = "Radiohead"
	// BoardBjork is Björk, an artist of the Albums boards.
	BoardBjork = "Björk"
	// boardNickDrake is Nick Drake, an artist of the Albums boards.
	boardNickDrake = "Nick Drake"
	// boardDummy is Portishead's Dummy, an album of the Albums boards.
	boardDummy = "Dummy"
	// day is a day, for the ages of the design albums.
	day = 24 * time.Hour
)

// AlbumsBrowser serves the Albums view's tests as a source and as its favorite albums.
var _ source.Browser = (*AlbumsBrowser)(nil)

// AlbumTracks records the call and returns the tracks.
//
// Parameters:
//   - ctx: the context, whose error is recorded and fails the call.
//   - album: the album's ref, which is recorded.
//
// Returns:
//   - []catalog.Track: the tracks.
//   - error: the context's error, or Err.
func (b *AlbumsBrowser) AlbumTracks(ctx context.Context, album string) ([]catalog.Track, error) {
	b.mu.Lock()

	b.Refs = append(b.Refs, album)
	b.TrackCtxErrs = append(b.TrackCtxErrs, ctx.Err())
	b.mu.Unlock()

	if ctx.Err() != nil {
		return nil, fmt.Errorf("list album: %w", ctx.Err())
	}

	if b.Err != nil {
		return nil, b.Err
	}

	if b.Tracks == nil && b.Counted {
		return b.counted(album), nil
	}

	return slices.Clone(b.Tracks), nil
}

// Albums records the query and returns its page of the listing, or of the artist's albums.
//
// Parameters:
//   - ctx: the context, whose error is recorded and fails the call.
//   - query: the page, which is recorded.
//
// Returns:
//   - catalog.Page[catalog.Album]: the page, with Total as its total, or the artist's album count.
//   - error: the context's error, Err, or a failure for a page from FailFrom on.
func (b *AlbumsBrowser) Albums(ctx context.Context, query catalog.AlbumQuery) (catalog.Page[catalog.Album], error) {
	b.mu.Lock()

	b.Queries = append(b.Queries, query)
	b.AlbumCtxErrs = append(b.AlbumCtxErrs, ctx.Err())
	b.mu.Unlock()

	switch {
	case ctx.Err() != nil:
		return catalog.Page[catalog.Album]{Items: nil, Total: 0}, fmt.Errorf("list albums: %w", ctx.Err())
	case b.Err != nil:
		return catalog.Page[catalog.Album]{Items: nil, Total: 0}, b.Err
	case b.FailFrom > 0 && query.Offset >= b.FailFrom:
		return catalog.Page[catalog.Album]{Items: nil, Total: 0}, errPageFailed
	}

	listing, total := b.Listing, b.Total
	if query.Artist != "" {
		listing = b.ByArtist[query.Artist]
		total = len(listing)
	}

	if query.Genre != "" || query.Decade != 0 {
		listing = shelved(listing, &query)
		total = len(listing)
	}

	first := min(query.Offset, len(listing))
	last := min(first+query.Limit, len(listing))

	return catalog.Page[catalog.Album]{Items: slices.Clone(listing[first:last]), Total: total}, nil
}

// From lists the albums of the listing as the favorite albums of a source, in the listing's
// order, as the favorites library lists them. Each keeps its added time. The page is recorded as
// an album query.
//
// Parameters:
//   - ctx: the context, whose error fails the call.
//   - _: the kind, which is always album.
//   - _: the source's key, which every album of the listing has.
//   - query: the page.
//
// Returns:
//   - catalog.Page[favorites.Favorite]: the page, with the listing's total.
//   - error: the failure Albums gives.
func (b *AlbumsBrowser) From(
	ctx context.Context, _ favorites.Kind, _ string, query catalog.ListQuery,
) (catalog.Page[favorites.Favorite], error) {
	page, err := b.Albums(ctx, catalog.AlbumQuery{
		Artist: "", Genre: "", Decade: 0, Offset: query.Offset, Limit: query.Limit, Sort: catalog.SortAdded,
	})
	if err != nil {
		return catalog.Page[favorites.Favorite]{Items: nil, Total: 0}, err
	}

	favs := make([]favorites.Favorite, 0, len(page.Items))

	for i := range page.Items {
		fav := favorites.FromAlbum(&page.Items[i])

		fav.Added = page.Items[i].Added
		favs = append(favs, fav)
	}

	return catalog.Page[favorites.Favorite]{Items: favs, Total: page.Total}, nil
}

// Offsets returns the offsets of the album queries, in order.
//
// Returns:
//   - []int: the offsets.
func (b *AlbumsBrowser) Offsets() []int {
	b.mu.Lock()
	defer b.mu.Unlock()

	all := make([]int, 0, len(b.Queries))
	for _, query := range b.Queries {
		all = append(all, query.Offset)
	}

	return all
}

// counted returns as many tracks as the listed album with ref counts, each an equal share of its
// length.
//
// Parameters:
//   - ref: the album's ref.
//
// Returns:
//   - []catalog.Track: the tracks, or none for an album the listing does not hold.
func (b *AlbumsBrowser) counted(ref string) []catalog.Track {
	at := slices.IndexFunc(b.Listing, func(album catalog.Album) bool { return album.Ref == ref })
	if at < 0 || b.Listing[at].Tracks == 0 {
		return nil
	}

	album := b.Listing[at]
	tracks := make([]catalog.Track, 0, album.Tracks)

	for i := range album.Tracks {
		tracks = append(tracks, catalog.Track{
			Source: album.Source, Ref: ref + "/" + strconv.Itoa(i+1), Title: strconv.Itoa(i + 1), Artist: album.Artist,
			ArtistRef: "", Album: album.Title, AlbumRef: ref, Genre: "", Format: audio.Format{}, Gain: audio.Gain{},
			Year: album.Year, Disc: 0, Number: i + 1, Duration: album.Duration / time.Duration(album.Tracks),
		})
	}

	return tracks
}

// BoardNow returns the time the design boards count from, such as the Albums boards' added times.
//
// Returns:
//   - [time.Time]: the time.
func BoardNow() time.Time {
	return time.Date(2026, time.October, 9, 12, 0, 0, 0, time.UTC)
}

// AlbumListing returns length untitled albums of the source with key, as the filler rows of a
// board's listing. Each album has its row as its Ref.
//
// Parameters:
//   - key: the key of the source, which every album carries.
//   - length: how many albums the listing holds.
//
// Returns:
//   - []catalog.Album: the listing.
func AlbumListing(key string, length int) []catalog.Album {
	return listing(key, length, 0, nil)
}

// ArtistAlbums returns the local albums of AlbumsArtist as the artist albums board lists them.
//
// Returns:
//   - []catalog.Album: the albums.
//
//nolint:mnd // The lengths and the years are the board's data.
func ArtistAlbums() []catalog.Album {
	named := []listedAlbum{
		{"Music Has the Right to Children", AlbumsArtist, designtest.MinSec(70, 44), 1998},
		{"In a Beautiful Place Out in the Country", AlbumsArtist, designtest.MinSec(29, 43), 2000},
		{"Geogaddi", AlbumsArtist, designtest.MinSec(66, 7), 2002},
		{"The Campfire Headphase", AlbumsArtist, designtest.MinSec(62, 12), 2005},
		{"Trans Canada Highway", AlbumsArtist, designtest.MinSec(28, 4), 2006},
		{"Tomorrow’s Harvest", AlbumsArtist, designtest.MinSec(62, 0), 2013},
	}

	return listing(source.LocalKey, len(named), 0, named)
}

// PageFailedAlbums returns the server's first five pages on the board whose sixth page failed.
// The board shows their last twelve albums.
//
// Returns:
//   - []catalog.Album: the albums.
//
//nolint:mnd // The lengths and the years are the board's data.
func PageFailedAlbums() []catalog.Album {
	return listing(designtest.ServerKey, PageFailedLoaded, 488, []listedAlbum{
		{"Unknown Pleasures", "Joy Division", designtest.MinSec(39, 24), 1979},
		{"Loveless", "My Bloody Valentine", designtest.MinSec(48, 36), 1991},
		{"Disintegration", "The Cure", designtest.MinSec(71, 47), 1989},
		{"Spiderland", "Slint", designtest.MinSec(39, 36), 1991},
		{"Doolittle", "Pixies", designtest.MinSec(38, 38), 1989},
		{"Hunky Dory", "David Bowie", designtest.MinSec(41, 50), 1971},
		{"Low", "David Bowie", designtest.MinSec(38, 26), 1977},
		{"Pink Moon", boardNickDrake, designtest.MinSec(28, 22), 1972},
		{"Blue", "Joni Mitchell", designtest.MinSec(36, 15), 1971},
		{"A Love Supreme", "John Coltrane", designtest.MinSec(33, 2), 1965},
		{"Maggot Brain", "Funkadelic", designtest.MinSec(36, 52), 1971},
		{"Horses", "Patti Smith", designtest.MinSec(43, 10), 1975},
	})
}

// RowsLoadingAlbums returns the server's first page on the board whose second page is still
// loading. The board shows its last six albums.
//
// Returns:
//   - []catalog.Album: the albums.
//
//nolint:mnd // The lengths and the years are the board's data.
func RowsLoadingAlbums() []catalog.Album {
	return listing(designtest.ServerKey, catalog.DefaultPageSize, 94, []listedAlbum{
		{"Protection", designtest.BoardArtist, designtest.MinSec(50, 13), 1994},
		{"Third", designtest.BoardPortishead, designtest.MinSec(49, 18), 2008},
		{"Tomorrow’s Harvest", AlbumsArtist, designtest.MinSec(62, 0), 2013},
		{"Talkie Walkie", designtest.BoardAir, designtest.MinSec(37, 36), 2004},
		{"The Private Press", "DJ Shadow", designtest.MinSec(59, 47), 2002},
		{"Amnesiac", BoardRadiohead, designtest.MinSec(43, 57), 2001},
	})
}

// listing returns a source's listing of albums, with the named albums from row at on and filler
// albums in every other row. Each album's ref is its row, and its artist's ref is the artist's name, as
// the local files' index files it.
//
// Parameters:
//   - key: the key of the source, which every album carries.
//   - length: how many albums the listing holds.
//   - at: the row of the first named album.
//   - named: the albums the board names, in order.
//
// Returns:
//   - []catalog.Album: the listing.
//
//nolint:mnd // The filler's length and year are the boards' data.
func listing(key string, length, at int, named []listedAlbum) []catalog.Album {
	albums := make([]catalog.Album, 0, length)

	for i := range length {
		album := listedAlbum{title: "Album", artist: "Artist", length: time.Hour, year: 2000}
		if i >= at && i-at < len(named) {
			album = named[i-at]
		}

		albums = append(albums, catalog.Album{
			Added: time.Time{}, Source: key, Ref: strconv.Itoa(i), Title: album.title, Artist: album.artist,
			ArtistRef: album.artist, Genre: "", Year: album.year, Tracks: 0, Duration: album.length,
		})
	}

	return albums
}

// shelved returns the albums of a listing that the genre and the decade a query names hold.
//
// Parameters:
//   - listing: the albums.
//   - query: the query, whose genre and decade keep to where they are set.
//
// Returns:
//   - []catalog.Album: the albums, in the listing's order.
func shelved(listing []catalog.Album, query *catalog.AlbumQuery) []catalog.Album {
	return slices.DeleteFunc(slices.Clone(listing), func(album catalog.Album) bool {
		return (query.Genre != "" && album.Genre != query.Genre) ||
			(query.Decade != 0 && (album.Year < query.Decade || album.Year >= query.Decade+catalog.DecadeYears))
	})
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
