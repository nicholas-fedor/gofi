// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
)

// TracksBrowser is a source's browser that lists tracks from memory and records the pages it is
// asked for. Its calls fail with the context's error once the context ends, as a server's would.
// Its album calls go to the browser it embeds.
type TracksBrowser struct {
	sources.Browser

	// Err fails every Tracks call when set.
	Err error
	// Listing holds the tracks, in listing order.
	Listing []sources.Track
	// Queries records the track queries, in order.
	Queries []sources.ListQuery
	// Total is the total Tracks reports, or [sources.TotalUnknown].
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
var _ sources.TrackBrowser = (*TracksBrowser)(nil)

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
//   - sources.Page[sources.Track]: the page, with Total as its total.
//   - error: the context's error, or Err.
func (b *TracksBrowser) Tracks(ctx context.Context, query sources.ListQuery) (sources.Page[sources.Track], error) {
	b.Queries = append(b.Queries, query)

	if ctx.Err() != nil {
		return sources.Page[sources.Track]{Items: nil, Total: 0}, fmt.Errorf("list tracks: %w", ctx.Err())
	}

	if b.Err != nil {
		return sources.Page[sources.Track]{Items: nil, Total: 0}, b.Err
	}

	first := min(query.Offset, len(b.Listing))
	last := min(first+query.Limit, len(b.Listing))

	return sources.Page[sources.Track]{Items: b.Listing[first:last], Total: b.Total}, nil
}

// BoardTracks returns the tracks the Tracks board lists from the local files, padded with
// untitled tracks to a full first page, so the window keeps the total the source reports. Each
// track's ref is its row.
//
// Returns:
//   - []sources.Track: the tracks.
//
//nolint:mnd // The lengths are the board's data.
func BoardTracks() []sources.Track {
	named := []listedTrack{
		{"Dissolved Girl", boardArtist, boardAlbum, MinSec(6, 5)},
		{"Glory Box", boardPortishead, "Dummy", MinSec(5, 6)},
		{"La femme d’argent", boardAir, boardMoonSafari, MinSec(7, 11)},
		{"Midnight in a Perfect World", "DJ Shadow", "Endtroducing.....", MinSec(5, 2)},
		{"Reckoner", "Radiohead", "In Rainbows", MinSec(4, 50)},
		{"Everything in Its Right Place", "Radiohead", "Kid A", MinSec(4, 11)},
		{"Workinonit", "J Dilla", "Donuts", MinSec(2, 57)},
		{"Since I Left You", "The Avalanches", "Since I Left You", MinSec(4, 21)},
		{"Xtal", "Aphex Twin", "Selected Ambient Works 85–92", MinSec(4, 54)},
		{"Roygbiv", SearchArtist, "Music Has the Right to Children", MinSec(2, 31)},
		{"Unfinished Sympathy", boardArtist, "Blue Lines", MinSec(5, 8)},
		{"Jóga", "Björk", "Homogenic", MinSec(5, 5)},
		{"Svefn-g-englar", "Sigur Rós", "Ágætis byrjun", MinSec(10, 4)},
		{"Rhymes Like Dimes", "MF DOOM", "Mm..Food", MinSec(4, 19)},
		{"Hidden Place", "Björk", "Vespertine", MinSec(5, 28)},
		{"Dawn Chorus", SearchArtist, geogaddi, MinSec(3, 53)},
		{"Running Up That Hill", "Kate Bush", "Hounds of Love", MinSec(5, 3)},
		{"Only Shallow", "My Bloody Valentine", "Loveless", MinSec(4, 17)},
		{"1/1", "Brian Eno", "Ambient 1: Music for Airports", MinSec(17, 21)},
		{"Check the Rhime", "A Tribe Called Quest", "The Low End Theory", MinSec(3, 36)},
		{"Archangel", "Burial", "Untrue", MinSec(3, 58)},
		{"Digital Love", "Daft Punk", "Discovery", MinSec(4, 58)},
		{
			"Cherry-coloured Funk", "Cocteau Twins", "Heaven or Las Vegas", //nolint:misspell // The song's title.
			MinSec(3, 12),
		},
		{"Pink Moon", "Nick Drake", "Pink Moon", MinSec(2, 4)},
		{"So What", "Miles Davis", "Kind of Blue", MinSec(9, 22)},
	}

	tracks := TrackListing(sources.LocalKey, paging.DefaultPageSize)
	for i, track := range named {
		tracks[i].Title, tracks[i].Artist, tracks[i].Album = track.title, track.artist, track.album
		tracks[i].Duration = track.length
	}

	return tracks
}

// TrackListing returns n untitled tracks of the source with key, each with its row as its ref.
//
// Parameters:
//   - key: the source's key.
//   - n: how many tracks.
//
// Returns:
//   - []sources.Track: the tracks, three minutes each.
//
//nolint:mnd // The length is the listing's data.
func TrackListing(key string, n int) []sources.Track {
	tracks := make([]sources.Track, 0, n)
	for i := range n {
		tracks = append(tracks, sources.Track{
			Source: key, Ref: "track:" + strconv.Itoa(i), Title: "Track " + strconv.Itoa(i), Artist: "Artist",
			Album: "Album", AlbumRef: "", Genre: "", Format: media.Format{}, Gain: media.Gain{}, Year: 0,
			Disc: 0, Number: 0, Duration: MinSec(3, 0),
		})
	}

	return tracks
}

// TracksPlayback returns the playback state of the Tracks board: the full layout boards' state,
// with the current entry, Dissolved Girl, being the first track of the board's listing.
//
// Returns:
//   - playback.State: the state.
func TracksPlayback() playback.State {
	st := HistoryState()

	st.Queue[st.Index()].Item.Ref = BoardTracks()[0].Ref

	return st
}
