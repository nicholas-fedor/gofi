// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
)

// TracksBrowser is a source's browser that lists tracks from memory and records the pages it is
// asked for. Its calls fail with the context's error once the context ends, as a server's would.
// Its album calls go to the browser it embeds.
type TracksBrowser struct {
	source.Browser

	// Err fails every Tracks call when set.
	Err error
	// Listing holds the tracks, in listing order.
	Listing []catalog.Track
	// Queries records the track queries, in order.
	Queries []catalog.TrackQuery
	// Total is the total Tracks reports, or [catalog.TotalUnknown].
	Total int
}

// listedTrack is a track as the Tracks board lists it.
type listedTrack struct {
	// title is the track name.
	title string
	// artist is the track artist.
	artist string
	// album is the album name.
	album string
	// length is the track length.
	length time.Duration
}

// The Tracks board's listing.
const (
	// TracksTotal is how many tracks the Tracks board says the local files hold.
	TracksTotal = 8412
	// TracksCursor is the row the Tracks board highlights, Reckoner.
	TracksCursor = 4
)

// TracksBrowser serves the Tracks view's tests as a source that lists its tracks.
var _ source.TrackBrowser = (*TracksBrowser)(nil)

// From lists the tracks of the listing as the favorite tracks of a source, in the listing's
// order, as the favorites library lists them. The page is recorded as a track query.
//
// Parameters:
//   - ctx: the context, whose error fails the call.
//   - _: the kind, which is always track.
//   - _: the source's key, which every track of the listing has.
//   - query: the page.
//
// Returns:
//   - catalog.Page[favorites.Favorite]: the page, with Total as its total.
//   - error: the failure Tracks gives.
func (b *TracksBrowser) From(
	ctx context.Context, _ favorites.Kind, _ string, query catalog.ListQuery,
) (catalog.Page[favorites.Favorite], error) {
	// A limit of 0 or less asks for every favorite from the offset, as the favorites' own listing
	// reads it.
	limit := query.Limit
	if limit <= 0 {
		limit = max(b.Total, len(b.Listing))
	}

	page, err := b.Tracks(ctx, catalog.TrackQuery{
		Offset: query.Offset, Limit: limit, Sort: catalog.TrackArtist, Reversed: false,
	})
	if err != nil {
		return catalog.Page[favorites.Favorite]{Items: nil, Total: 0}, err
	}

	favs := make([]favorites.Favorite, 0, len(page.Items))

	for i := range page.Items {
		track := &page.Items[i]

		favs = append(favs, favorites.Favorite{
			Added: time.Time{}, Source: track.Source, Ref: track.Ref, Title: track.Title, Artist: track.Artist,
			ArtistRef: "", Album: track.Album, AlbumRef: track.AlbumRef, Year: track.Year, Duration: track.Duration,
			Kind: favorites.KindTrack, Availability: availability.Available,
		})
	}

	return catalog.Page[favorites.Favorite]{Items: favs, Total: page.Total}, nil
}

// Offsets returns the offsets of the track queries, in order.
//
// Returns:
//   - []int: the offsets.
func (b *TracksBrowser) Offsets() []int {
	all := make([]int, 0, len(b.Queries))
	for _, query := range b.Queries {
		all = append(all, query.Offset)
	}

	return all
}

// Tracks records the query and returns its page of the listing.
//
// Parameters:
//   - ctx: the context, whose error fails the call.
//   - query: the page, which is recorded.
//
// Returns:
//   - catalog.Page[catalog.Track]: the page, with Total as its total.
//   - error: the context's error, or Err.
func (b *TracksBrowser) Tracks(ctx context.Context, query catalog.TrackQuery) (catalog.Page[catalog.Track], error) {
	b.Queries = append(b.Queries, query)

	key := ""
	if len(b.Listing) > 0 {
		key = b.Listing[0].Source
	}

	filler := func(index int) catalog.Track { return fillerTrack(key, index) }

	return pageOf(ctx, b.Err, b.Listing, catalog.ListQuery{Offset: query.Offset, Limit: query.Limit}, b.Total,
		filler, "list tracks")
}

// pageOf answers a fake's call for a page of a listing, as a source that lists from memory does.
// Rows past the listing, up to a total that counts more, are filler rows. With them, the listing
// has as many rows as the total once every page has loaded.
//
// Parameters:
//   - ctx: the call's context, which fails the call once it ends.
//   - err: the failure the fake is set to return, or nil.
//   - items: the listing.
//   - query: the page.
//   - total: the total the page reports.
//   - filler: returns the filler row at an index past the listing.
//   - what: names the call in the error of an ended context, such as list tracks.
//
// Returns:
//   - catalog.Page[T]: the page of items, with total as its total.
//   - error: the context's error, or err.
func pageOf[T any](
	ctx context.Context, err error, items []T, query catalog.ListQuery, total int, filler func(index int) T,
	what string,
) (catalog.Page[T], error) {
	if ctx.Err() != nil {
		return catalog.Page[T]{Items: nil, Total: 0}, fmt.Errorf("%s: %w", what, ctx.Err())
	}

	if err != nil {
		return catalog.Page[T]{Items: nil, Total: 0}, err
	}

	return catalog.Page[T]{Items: padded(items, query, total, filler), Total: total}, nil
}

// padded returns the rows of a page of a listing, with filler rows past the listing up to a total
// that counts more.
//
// Parameters:
//   - items: the listing.
//   - query: the page.
//   - total: the total the listing reports, or [catalog.TotalUnknown].
//   - filler: returns the filler row at an index past the listing.
//
// Returns:
//   - []T: the rows, a new slice.
func padded[T any](items []T, query catalog.ListQuery, total int, filler func(index int) T) []T {
	end := max(len(items), total)
	first := min(query.Offset, end)
	last := min(first+query.Limit, end)

	rows := make([]T, 0, last-first)
	for i := first; i < last; i++ {
		if i < len(items) {
			rows = append(rows, items[i])
		} else {
			rows = append(rows, filler(i))
		}
	}

	return rows
}

// BoardTracks returns the tracks that the Tracks board lists from the local files. Untitled tracks
// pad them to a full first page. With a full first page, the window keeps the total the source
// reports. Each track's ref is its row, and each track the board names has its artist and album
// refs as the local files give them. Dissolved Girl, the first, has the tags the track details
// board shows, with its file's path as its ref.
//
// Returns:
//   - []catalog.Track: the tracks.
//
//nolint:mnd // The lengths are the board's data.
func BoardTracks() []catalog.Track {
	named := []listedTrack{
		{"Dissolved Girl", designtest.BoardArtist, designtest.BoardAlbum, designtest.MinSec(6, 5)},
		{"Glory Box", designtest.BoardPortishead, "Dummy", designtest.MinSec(5, 6)},
		{"La femme d’argent", designtest.BoardAir, designtest.BoardMoonSafari, designtest.MinSec(7, 11)},
		{"Midnight in a Perfect World", "DJ Shadow", "Endtroducing.....", designtest.MinSec(5, 2)},
		{"Reckoner", "Radiohead", "In Rainbows", designtest.MinSec(4, 50)},
		{"Everything in Its Right Place", "Radiohead", "Kid A", designtest.MinSec(4, 11)},
		{"Workinonit", "J Dilla", "Donuts", designtest.MinSec(2, 57)},
		{"Since I Left You", "The Avalanches", "Since I Left You", designtest.MinSec(4, 21)},
		{"Xtal", "Aphex Twin", "Selected Ambient Works 85–92", designtest.MinSec(4, 54)},
		{"Roygbiv", SearchArtist, "Music Has the Right to Children", designtest.MinSec(2, 31)},
		{"Unfinished Sympathy", designtest.BoardArtist, "Blue Lines", designtest.MinSec(5, 8)},
		{"Jóga", "Björk", "Homogenic", designtest.MinSec(5, 5)},
		{"Svefn-g-englar", "Sigur Rós", "Ágætis byrjun", designtest.MinSec(10, 4)},
		{"Rhymes Like Dimes", "MF DOOM", "Mm..Food", designtest.MinSec(4, 19)},
		{"Hidden Place", "Björk", "Vespertine", designtest.MinSec(5, 28)},
		{"Dawn Chorus", SearchArtist, geogaddi, designtest.MinSec(3, 53)},
		{"Running Up That Hill", "Kate Bush", "Hounds of Love", designtest.MinSec(5, 3)},
		{"Only Shallow", "My Bloody Valentine", "Loveless", designtest.MinSec(4, 17)},
		{"1/1", "Brian Eno", "Ambient 1: Music for Airports", designtest.MinSec(17, 21)},
		{"Check the Rhime", "A Tribe Called Quest", "The Low End Theory", designtest.MinSec(3, 36)},
		{"Archangel", "Burial", "Untrue", designtest.MinSec(3, 58)},
		{"Digital Love", "Daft Punk", "Discovery", designtest.MinSec(4, 58)},
		{
			"Cherry-coloured Funk", "Cocteau Twins", "Heaven or Las Vegas", //nolint:misspell // The song's title.
			designtest.MinSec(3, 12),
		},
		{"Pink Moon", "Nick Drake", "Pink Moon", designtest.MinSec(2, 4)},
		{"So What", "Miles Davis", "Kind of Blue", designtest.MinSec(9, 22)},
	}

	tracks := TrackListing(source.LocalKey, catalog.DefaultPageSize)
	for i, track := range named {
		tracks[i].Title, tracks[i].Artist, tracks[i].Album = track.title, track.artist, track.album
		tracks[i].ArtistRef, tracks[i].AlbumRef = track.artist, track.artist+"\x1f"+track.album
		tracks[i].Duration = track.length
	}

	girl := &tracks[0]

	girl.Ref = "/music/Massive Attack/Mezzanine/06 Dissolved Girl.flac"
	girl.Genre, girl.Year, girl.Number = "Trip hop", designtest.BoardYear, 6
	girl.Format = audio.Format{Codec: "FLAC", BitDepth: 16, SampleRate: 44100, Bitrate: 1011}
	girl.Gain = audio.Gain{
		TrackGain: -8.2, TrackPeak: 0.97, AlbumGain: -7.1, AlbumPeak: 0.98,
		TrackGainKnown: true, TrackPeakKnown: true, AlbumGainKnown: true, AlbumPeakKnown: true,
	}

	return tracks
}

// LocalTrack returns a five-minute local track on the boards' album, Massive Attack's Mezzanine,
// whose ref is the path /music/<title>.flac.
//
// Parameters:
//   - title: the track's title.
//
// Returns:
//   - catalog.Track: the track.
//
//nolint:mnd // The length is the track's data.
func LocalTrack(title string) catalog.Track {
	return catalog.Track{
		Source: source.LocalKey, Ref: "/music/" + title + ".flac", Title: title, Artist: designtest.BoardArtist,
		ArtistRef: "", Album: designtest.BoardAlbum, AlbumRef: designtest.BoardArtist + "\x1f" + designtest.BoardAlbum,
		Genre: "", Format: audio.Format{}, Gain: audio.Gain{}, Year: 0, Disc: 0, Number: 0,
		Duration: designtest.MinSec(5, 0),
	}
}

// TrackListing returns n untitled tracks of the source with key, each with its row as its ref.
//
// Parameters:
//   - key: the source's key.
//   - n: how many tracks.
//
// Returns:
//   - []catalog.Track: the tracks, three minutes each.
func TrackListing(key string, n int) []catalog.Track {
	tracks := make([]catalog.Track, 0, n)
	for i := range n {
		tracks = append(tracks, fillerTrack(key, i))
	}

	return tracks
}

// fillerTrack returns the filler track at a row of a source's listing, named for its row.
//
// Parameters:
//   - key: the key of the source.
//   - index: the row.
//
// Returns:
//   - catalog.Track: the track.
//
//nolint:mnd // The filler's length is the boards' data.
func fillerTrack(key string, index int) catalog.Track {
	return catalog.Track{
		Source: key, Ref: "track:" + strconv.Itoa(index), Title: "Track " + strconv.Itoa(index), Artist: "Artist",
		ArtistRef: "", Album: "Album", AlbumRef: "", Genre: "", Format: audio.Format{}, Gain: audio.Gain{},
		Year: 0, Disc: 0, Number: 0, Duration: designtest.MinSec(3, 0),
	}
}

// TracksPlayback returns the playback state of the Tracks board. It is the full layout boards'
// state with Dissolved Girl as the current entry. Dissolved Girl is the first track of the board's
// listing.
//
// Returns:
//   - playback.State: the state.
func TracksPlayback() playback.State {
	st := designtest.HistoryState()

	st.Queue[st.Index()].Item.Ref = BoardTracks()[0].Ref

	return st
}
