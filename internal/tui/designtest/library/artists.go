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
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
)

// ArtistsBrowser is a source's browser that lists artists, their albums and the albums' tracks
// from memory. It records what it is asked. Its calls fail with the context's error once the
// context ends, as a server's would.
type ArtistsBrowser struct {
	// Err fails every call when set.
	Err error
	// AlbumLists holds the albums of each artist, by the artist's Ref.
	AlbumLists map[string][]catalog.Album
	// TrackLists holds the tracks of each album, by the album's Ref.
	TrackLists map[string][]catalog.Track
	// ArtistList holds the artists, sorted by name.
	ArtistList []catalog.Artist
	// ArtistQueries records the artist queries, in order.
	ArtistQueries []catalog.ListQuery
	// AlbumQueries records the album queries, in order.
	AlbumQueries []catalog.AlbumQuery
	// TrackRefs records the album refs AlbumTracks was asked for, in order.
	TrackRefs []string
	// Total is the total Artists reports, or [catalog.TotalUnknown].
	Total int
}

// artistAlbum is an album of Massive Attack as the Artists board lists it.
type artistAlbum struct {
	// title is the album's title.
	title string
	// year is the album's year.
	year int
}

// Listings the Artists board shows.
const (
	// ArtistsCount is the number of artists the Artists board reports for the local files.
	ArtistsCount = 336
	// ArtistsArtistRow is the row of Massive Attack in the board's artist listing.
	ArtistsArtistRow = 14
	// ArtistsAlbumRow is the row of Mezzanine in Massive Attack's albums.
	ArtistsAlbumRow = 2
	// mezzaninePlaying is the place of Dissolved Girl among Mezzanine's tracks.
	mezzaninePlaying = 5
)

// ArtistsBrowser serves the Artists view's tests.
var _ source.ArtistBrowser = (*ArtistsBrowser)(nil)

// AlbumTracks records the call and returns the album's tracks.
//
// Parameters:
//   - ctx: the context, which fails the call once it ends.
//   - album: the album's ref, which is recorded.
//
// Returns:
//   - []catalog.Track: the tracks.
//   - error: the context's error, or Err.
func (b *ArtistsBrowser) AlbumTracks(ctx context.Context, album string) ([]catalog.Track, error) {
	b.TrackRefs = append(b.TrackRefs, album)

	if ctx.Err() != nil {
		return nil, fmt.Errorf("list tracks: %w", ctx.Err())
	}

	if b.Err != nil {
		return nil, b.Err
	}

	return b.TrackLists[album], nil
}

// Albums records the query and returns its page of the artist's albums, with their count as the
// total.
//
// Parameters:
//   - ctx: the context, which fails the call once it ends.
//   - query: the page, which is recorded.
//
// Returns:
//   - catalog.Page[catalog.Album]: the page.
//   - error: the context's error, or Err.
func (b *ArtistsBrowser) Albums(ctx context.Context, query catalog.AlbumQuery) (catalog.Page[catalog.Album], error) {
	b.AlbumQueries = append(b.AlbumQueries, query)

	if ctx.Err() != nil {
		return catalog.Page[catalog.Album]{Items: nil, Total: 0}, fmt.Errorf("list albums: %w", ctx.Err())
	}

	if b.Err != nil {
		return catalog.Page[catalog.Album]{Items: nil, Total: 0}, b.Err
	}

	listing := b.AlbumLists[query.Artist]
	first := min(query.Offset, len(listing))
	last := min(first+query.Limit, len(listing))

	return catalog.Page[catalog.Album]{Items: listing[first:last], Total: len(listing)}, nil
}

// Artists records the query and returns its page of the artists, with Total as its total.
//
// Parameters:
//   - ctx: the context, which fails the call once it ends.
//   - query: the page, which is recorded.
//
// Returns:
//   - catalog.Page[catalog.Artist]: the page.
//   - error: the context's error, or Err.
func (b *ArtistsBrowser) Artists(ctx context.Context, query catalog.ListQuery) (catalog.Page[catalog.Artist], error) {
	b.ArtistQueries = append(b.ArtistQueries, query)

	if ctx.Err() != nil {
		return catalog.Page[catalog.Artist]{Items: nil, Total: 0}, fmt.Errorf("list artists: %w", ctx.Err())
	}

	if b.Err != nil {
		return catalog.Page[catalog.Artist]{Items: nil, Total: 0}, b.Err
	}

	first := min(query.Offset, len(b.ArtistList))
	last := min(first+query.Limit, len(b.ArtistList))

	return catalog.Page[catalog.Artist]{Items: b.ArtistList[first:last], Total: b.Total}, nil
}

// ArtistsBoard returns the local files as the Artists board lists them: 24 named artists padded
// to the board's count, Massive Attack's five albums, and the eleven tracks of Mezzanine.
//
// Returns:
//   - *ArtistsBrowser: the browser.
func ArtistsBoard() *ArtistsBrowser {
	// names lists the artists the board shows, in order.
	names := []string{
		designtest.BoardAir, "Aphex Twin", "A Tribe Called Quest", "The Avalanches", "Björk", SearchArtist, "Brian Eno",
		"Burial", "Cocteau Twins", "Daft Punk", "DJ Shadow", "Goldfrapp", "J Dilla", "Kate Bush",
		designtest.BoardArtist, "MF DOOM", "My Bloody Valentine", "Nick Drake", designtest.BoardPortishead,
		"Radiohead", "Sigur Rós", "Stereolab", "Tricky", "Zero 7",
	}

	artists := make([]catalog.Artist, 0, ArtistsCount)
	for i := range ArtistsCount {
		name := "Artist " + strconv.Itoa(i)
		if i < len(names) {
			name = names[i]
		}

		artists = append(artists, catalog.Artist{
			Source: source.LocalKey, Ref: "artist-" + strconv.Itoa(i), Name: name, Albums: 0,
		})
	}

	// named lists Massive Attack's albums with their years.
	named := []artistAlbum{
		{"Blue Lines", 1991},
		{"Protection", 1994},
		{designtest.BoardAlbum, 1998},
		{"100th Window", 2003},
		{"Heligoland", 2010},
	}

	albums := make([]catalog.Album, 0, len(named))
	for i, album := range named {
		albums = append(albums, catalog.Album{
			Source: source.LocalKey, Ref: "album-" + strconv.Itoa(i), Title: album.title,
			Artist: designtest.BoardArtist, Genre: "", Year: album.year, Tracks: 0, Duration: 0, Added: time.Time{},
		})
	}

	return &ArtistsBrowser{
		Err: nil, ArtistList: artists,
		AlbumLists:    map[string][]catalog.Album{"artist-" + strconv.Itoa(ArtistsArtistRow): albums},
		TrackLists:    map[string][]catalog.Track{"album-" + strconv.Itoa(ArtistsAlbumRow): MezzanineTracks()},
		ArtistQueries: nil, AlbumQueries: nil, TrackRefs: nil, Total: ArtistsCount,
	}
}

// MezzanineTracks returns the eleven tracks of Mezzanine the Artists board lists, each with its
// own Ref.
//
// Returns:
//   - []catalog.Track: the tracks, in album order.
//
//nolint:mnd // The lengths are the board's data.
func MezzanineTracks() []catalog.Track {
	// lengths lists the tracks in order.
	lengths := []designtest.BoardTrack{
		{Title: "Angel", Length: designtest.MinSec(6, 18)},
		{Title: "Risingson", Length: designtest.MinSec(4, 58)},
		{Title: "Teardrop", Length: designtest.MinSec(5, 29)},
		{Title: "Inertia Creeps", Length: designtest.MinSec(5, 56)},
		{Title: "Exchange", Length: designtest.MinSec(4, 11)},
		{Title: "Dissolved Girl", Length: designtest.MinSec(6, 5)},
		{Title: "Man Next Door", Length: designtest.MinSec(5, 55)},
		{Title: "Black Milk", Length: designtest.MinSec(6, 20)},
		{Title: designtest.BoardAlbum, Length: designtest.MinSec(5, 54)},
		{Title: "Group Four", Length: designtest.MinSec(8, 13)},
		{Title: "(Exchange)", Length: designtest.MinSec(4, 12)},
	}

	tracks := make([]catalog.Track, 0, len(lengths))
	for i, track := range lengths {
		tracks = append(tracks, catalog.Track{
			Source: source.LocalKey, Ref: "mezzanine-" + strconv.Itoa(i+1), Title: track.Title,
			Artist: designtest.BoardArtist, Album: designtest.BoardAlbum, AlbumRef: "", Genre: "",
			Format: audio.Format{}, Gain: audio.Gain{}, Year: designtest.BoardYear, Disc: 1, Number: i + 1,
			Duration: track.Length,
		})
	}

	return tracks
}

// ArtistsPlayback returns the playback state of the full Artists board. It is the full layout
// boards' state with Dissolved Girl as the current entry. Dissolved Girl is the sixth track of the
// board's Mezzanine, so the Tracks column marks it.
//
// Returns:
//   - playback.State: the state.
func ArtistsPlayback() playback.State {
	st := designtest.HistoryState()

	st.Queue[st.Index()].Item.Ref = MezzanineTracks()[mezzaninePlaying].Ref

	return st
}
