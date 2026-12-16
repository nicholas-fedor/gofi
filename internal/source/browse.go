// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"errors"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// Browser lists a source's albums and their tracks live, one page at a time. Every source that
// can be browsed implements it.
//
// The refs it returns are opaque to callers and contain no credentials. A source attaches its
// credentials only when [Source.Open] opens a stream.
type Browser interface {
	// Albums returns one page of the source's albums, in the order q.Sort names. When the query
	// has an artist's Ref, the page has only the albums of that artist, in the same order. A
	// page shorter than q.Limit ends the listing, and an offset at or past the end returns an
	// empty page. A [SortRandom] listing has one page, as [SortRandom] describes.
	//
	// Parameters:
	//   - ctx: bounds the requests.
	//   - q: the page to return.
	//
	// Returns:
	//   - Page[Album]: the albums, with the full count of the listing or [TotalUnknown].
	//   - error: [ErrUnsupportedSort] for an order the source does not support, or the failure
	//     to list the albums.
	Albums(ctx context.Context, q catalog.AlbumQuery) (catalog.Page[catalog.Album], error)
	// AlbumTracks returns the playable tracks of the album whose Ref is album, in disc and track
	// order. Tracks the source cannot open are left out. An [AvailabilityChecker] keeps them
	// and says how much of each it plays.
	//
	// Parameters:
	//   - ctx: bounds the requests.
	//   - album: the Ref of the album.
	//
	// Returns:
	//   - []Track: the tracks.
	//   - error: the failure to list the tracks.
	AlbumTracks(ctx context.Context, album string) ([]catalog.Track, error)
}

// AvailabilityChecker is a source whose listings keep the tracks it cannot play in full, so the
// TUI can show them dimmed. SoundCloud's listings keep a track it serves only as a preview and
// one it blocks for the account. [Source.Open] refuses such a track. A source that leaves those
// tracks out of its listings leaves the interface out.
type AvailabilityChecker interface {
	// Availability returns how much of a track the source lets gofi play, as its listings last
	// said.
	//
	// Parameters:
	//   - ref: the track's Ref.
	//
	// Returns:
	//   - catalog.Availability: [catalog.Available] for a track the source plays, or one it has not
	//     listed.
	Availability(ref string) catalog.Availability
}

// ArtistBrowser is a [Browser] that also lists every artist of the source, one page at a time.
// The TUI's Artists view asks for it, and a source that cannot list its artists leaves it out.
type ArtistBrowser interface {
	// Artists returns one page of the source's album artists in the query's order. A page
	// shorter than q.Limit ends the listing, and an offset at or past the end returns an empty
	// page. [Artist.Ref] selects the artist's albums through [AlbumQuery.Artist].
	//
	// Parameters:
	//   - ctx: bounds the requests.
	//   - q: the page to return.
	//
	// Returns:
	//   - Page[Artist]: the artists, with the full count of the listing or [TotalUnknown].
	//   - error: the failure to list the artists.
	Artists(ctx context.Context, q catalog.ArtistQuery) (catalog.Page[catalog.Artist], error)
}

// Mirrored is the part of a server gofi copies: its albums and its tracks, a page at a time, and
// what it says of its library. gofi copies the listings again once the marker has changed.
type Mirrored interface {
	// Albums returns one page of the server's albums, as [Browser.Albums] does.
	Albums(ctx context.Context, q catalog.AlbumQuery) (catalog.Page[catalog.Album], error)
	// DatedTracks returns one page of every track the server can play, in a stable order of the
	// server's own, each with when the server added it.
	//
	// Parameters:
	//   - ctx: bounds the requests.
	//   - q: the page to return.
	//
	// Returns:
	//   - Page[DatedTrack]: the tracks, with the full count of the listing or [TotalUnknown]. A
	//     track the server gives no time for has the zero time.
	//   - error: [ErrNoTrackListing] for a server that cannot list every track, or the failure to
	//     list them.
	DatedTracks(ctx context.Context, q catalog.ListQuery) (catalog.Page[catalog.DatedTrack], error)
	// Marker returns what the server says of its library now. It stays the same while the server
	// reports no change to its albums and tracks, so a copy of its listings made at one marker is
	// current while the marker is.
	//
	// Parameters:
	//   - ctx: bounds the requests.
	//
	// Returns:
	//   - string: the marker, or "" from a server that says nothing of its library.
	//   - error: [ErrLibraryBusy] while the server scans its library, or the failure to ask.
	Marker(ctx context.Context) (string, error)
}

// TrackBrowser is a [Browser] that also lists every track of the source, one page at a time.
// The TUI's Tracks view asks for it, and a source that cannot list its tracks leaves it out.
type TrackBrowser interface {
	// Tracks returns one page of the source's playable tracks, in the order q names, either way,
	// where the source offers it as [Connection.TrackSorts] says. By artist, a source that sorts
	// them itself, as the local files do, sorts them by each track's own artist first. That is the
	// artist a listed [Track.Artist] names. Then it sorts by album, then by disc and track number.
	// A server lists them in its own stable order, such as by album artist. gofi keeps that order.
	// A page shorter than q.Limit ends the listing, and an offset at or past the end returns an
	// empty page.
	//
	// Parameters:
	//   - ctx: bounds the requests.
	//   - q: the page to return.
	//
	// Returns:
	//   - Page[Track]: the tracks, with the full count of the listing or [TotalUnknown].
	//   - error: the failure to list the tracks.
	Tracks(ctx context.Context, q catalog.TrackQuery) (catalog.Page[catalog.Track], error)
}

// PlaylistBrowser lists a source's playlists and their tracks live, read-only.
//
// A source that keeps playlists implements it beside its [Browser]. YouTube does, since it is organized around
// playlists rather than albums. The library servers do too, and list their playlists beside
// their albums. A wrapper around a source's browser, such as a listing cache, implements it
// exactly when the browser behind it does. A source provides it as the Lists of its [Connection].
type PlaylistBrowser interface {
	// Playlists returns one page of the playlists the source keeps for the user, in the order
	// q.Sort names. A page shorter than q.Limit ends the listing, and an offset at or past the end
	// returns an empty page. A source with no account to list playlists for returns an empty page.
	// An order outside the source's [Connection.PlaylistSorts] is refused with
	// [catalog.ErrUnsupportedSort] before any request.
	//
	// Parameters:
	//   - ctx: bounds the requests.
	//   - q: the page to return and its order.
	//
	// Returns:
	//   - Page[Playlist]: the playlists, with the full count of the listing or [TotalUnknown].
	//   - error: the failure to list the playlists.
	Playlists(ctx context.Context, q catalog.PlaylistQuery) (catalog.Page[catalog.Playlist], error)
	// PlaylistTracks returns the playable tracks of the playlist whose Ref is playlist, in
	// playlist order. Tracks the source cannot open are left out. An [AvailabilityChecker] keeps
	// them and says how much of each it plays.
	//
	// Parameters:
	//   - ctx: bounds the requests.
	//   - playlist: the Ref of the playlist.
	//
	// Returns:
	//   - []Track: the tracks.
	//   - error: the failure to list the tracks.
	PlaylistTracks(ctx context.Context, playlist string) ([]catalog.Track, error)
}

// Searcher finds the artists, albums and tracks of one source that match a query. It stays
// apart from [Browser], so a source can be browsed before it can be searched.
type Searcher interface {
	// Search returns up to limit matches of each kind for query, in the source's own order of
	// relevance. Each match has the source's key as its Source. It stops and returns an error
	// once the context is done. Its refs and errors contain no credentials. A kind other than
	// [catalog.KindAll] narrows the search to that kind. A source whose service searches each
	// kind separately requests that kind alone. Any other source may return every kind, and its
	// caller keeps the one.
	//
	// Parameters:
	//   - ctx: bounds the requests.
	//   - query: the words to match, as the user typed them.
	//   - kind: the kind of match asked for, or [catalog.KindAll] for every kind.
	//   - limit: the most artists, the most albums and the most tracks to return.
	//
	// Returns:
	//   - catalog.Results: the matches by kind.
	//   - error: the failure to search.
	Search(ctx context.Context, query string, kind catalog.Kind, limit int) (catalog.Results, error)
}

// Server is a library server that gofi browses, searches and plays from live. It may be of any
// kind, such as a Navidrome, Jellyfin or Plex server. Every artist, album, playlist and track it
// lists carries the key of the server's account as its Source. Every kind of server keeps cover
// art and lyrics, hears of the plays of its own tracks and counts them, so fetching art and
// lyrics, reporting plays and reading play counts are part of the contract. A server may also be
// an [ArtistBrowser], a [TrackBrowser] or a [PlaylistBrowser]. Its failures that signing in again
// fixes match [ErrSignIn].
//
//nolint:iface,interfacebloat // Server is a plug-in contract, the whole of what each server driver meets.
type Server interface {
	Browser
	ArtistBrowser
	TrackBrowser
	PlaylistBrowser
	PlaylistEditor
	ArtFetcher
	Reporter

	// Describe checks the server and returns the software it runs, such as "navidrome", or "".
	Describe(ctx context.Context) (string, error)
	// DatedTracks returns one page of every track the server can play with when it added each, as
	// [Mirrored.DatedTracks] does.
	DatedTracks(ctx context.Context, q catalog.ListQuery) (catalog.Page[catalog.DatedTrack], error)
	// Marker returns what the server says of its library now, as [Mirrored.Marker] does.
	Marker(ctx context.Context) (string, error)
	// Forget drops the lookups the server keeps between requests, such as its music sections or
	// its artist index. Its next listings read them again. The connection's Refresh calls it.
	Forget()
	// PlayCount returns how many times the server counts its user played a track and when the
	// last play was, as [Connection.PlayCount] does.
	//
	// Parameters:
	//   - ctx: bounds the requests.
	//   - track: the track, one the server listed.
	//
	// Returns:
	//   - catalog.PlayCount: the server's count.
	//   - error: [ErrUnknownTrack] for a track the server does not have, or the failure to ask.
	PlayCount(ctx context.Context, track *catalog.Track) (catalog.PlayCount, error)
	// Lyrics returns a track's lyrics as the server keeps them, as [Connection.Lyrics] does.
	//
	// Parameters:
	//   - ctx: bounds the requests.
	//   - track: the track, one the server listed.
	//
	// Returns:
	//   - catalog.Lyrics: the lyrics, or the zero Lyrics for a track without them.
	//   - error: [ErrUnknownTrack] for a track the server does not have, or the failure to ask.
	Lyrics(ctx context.Context, track *catalog.Track) (catalog.Lyrics, error)
	// Search finds the artists, albums and tracks that match query, in the server's order of
	// relevance, as [Searcher] does. A blank query or a limit below 1 finds nothing.
	//
	// Parameters:
	//   - ctx: bounds the requests.
	//   - query: the words to match, as the user typed them.
	//   - kind: the kind of match asked for, or [catalog.KindAll] for every kind.
	//   - limit: the most artists, the most albums and the most tracks to return.
	//
	// Returns:
	//   - Results: the matches by kind, leaving out tracks the server cannot play.
	//   - error: the failure to search.
	Search(ctx context.Context, query string, kind catalog.Kind, limit int) (catalog.Results, error)
	// Source returns the playback source for the server's songs.
	Source() Seekable
	// Shelves returns how the server's albums can be browsed beside their orders: its genre and
	// decade listings, each nil where the server cannot list its albums that way.
	Shelves() Shelves
	// Orders returns the orders the server lists in beyond the album orders every server offers.
	Orders() Orders
	// Stars returns the favorites the server holds for its user, or nil for a server that keeps
	// none, as [Connection.Stars] holds them.
	Stars() Starrer
}

// Orders are the orders a server lists in beyond the album orders every server offers, as
// [Connection.Reversible], [Connection.ArtistSorts] and [Connection.TrackSorts] hold them.
type Orders struct {
	// Reversible are the album orders the server also lists the other way.
	Reversible []catalog.AlbumSort
	// Artists are the artist orders the server lists its artists in, each either way, in menu
	// order.
	Artists []catalog.ArtistSort
	// Tracks are the track orders the server lists its tracks in, each either way, in menu order.
	Tracks []catalog.TrackSort
}

// Shelves are a source's listings of what its albums can be browsed by, as
// [Connection.Genres] and [Connection.Decades] hold them. Either is nil where the source cannot
// list its albums that way.
type Shelves struct {
	// Genres lists the genres of the source's albums, in name order.
	Genres func(ctx context.Context) ([]string, error)
	// Decades lists the decades the source's albums come from, newest first, each by its first
	// year.
	Decades func(ctx context.Context) ([]int, error)
}

// Totals are how many albums, artists and tracks a source's listings hold. Each is
// [catalog.TotalUnknown] when the source does not list that kind or does not report the listing's size.
type Totals struct {
	// Albums is how many albums the source lists.
	Albums int
	// Artists is how many artists the source lists.
	Artists int
	// Tracks is how many tracks the source lists.
	Tracks int
}

// albumPage is how many of an artist's albums [ArtistAlbums] asks for at once.
const albumPage = 100

// ErrNoTrackListing is returned by [TrackBrowser.Tracks] when the source cannot list every
// track, such as a Subsonic server without the OpenSubsonic extensions. It matches
// [errors.ErrUnsupported].
var ErrNoTrackListing = fmt.Errorf("%w: listing every track needs an OpenSubsonic server", errors.ErrUnsupported)

// ArtistAlbums lists every album of an artist in the order the caller chooses, a page of 100
// albums at a time, as [catalog.Collect] reads a listing.
//
// Parameters:
//   - ctx: bounds the requests.
//   - browser: the browser of the artist's source.
//   - artist: the Ref of the artist.
//   - order: the order of the albums, such as the one the Albums column lists them in.
//
// Returns:
//   - []catalog.Album: the artist's albums, in order.
//   - error: the failure to list them.
func ArtistAlbums(
	ctx context.Context, browser Browser, artist string, order catalog.AlbumSort,
) ([]catalog.Album, error) {
	page := func(ctx context.Context, offset int) (catalog.Page[catalog.Album], error) {
		return browser.Albums(ctx, catalog.AlbumQuery{
			Artist: artist, Genre: "", Decade: 0, Offset: offset, Limit: albumPage, Sort: order, Reversed: false,
		})
	}

	albums, err := catalog.Collect(ctx, albumPage, page)
	if err != nil {
		return nil, fmt.Errorf("load albums: %w", err)
	}

	return albums, nil
}

// CountListings counts the albums of a source, and its artists and tracks where its connection
// lists them. It asks one row of each listing, which reports its size.
//
// Parameters:
//   - ctx: bounds the requests.
//   - conn: the source's connection, whose Browser lists its albums.
//
// Returns:
//   - Totals: the listings' sizes.
//   - error: the failure to count one of them.
func CountListings(ctx context.Context, conn *Connection) (Totals, error) {
	totals := Totals{Albums: catalog.TotalUnknown, Artists: catalog.TotalUnknown, Tracks: catalog.TotalUnknown}

	albums, err := conn.Browser.Albums(ctx,
		catalog.AlbumQuery{
			Artist: "", Genre: "", Decade: 0, Offset: 0, Limit: 1, Sort: catalog.SortAdded, Reversed: false,
		})
	if err != nil {
		return Totals{}, fmt.Errorf("count albums: %w", err)
	}

	totals.Albums = albums.Total

	if conn.Artists != nil {
		artists, err := conn.Artists.Artists(ctx, catalog.ArtistQuery{
			Offset: 0, Limit: 1, Sort: catalog.ArtistName, Reversed: false,
		})
		if err != nil {
			return Totals{}, fmt.Errorf("count artists: %w", err)
		}

		totals.Artists = artists.Total
	}

	if conn.Tracks != nil {
		tracks, err := conn.Tracks.Tracks(ctx, catalog.TrackQuery{
			Offset: 0, Limit: 1, Sort: catalog.TrackArtist, Reversed: false,
		})
		if err != nil {
			return Totals{}, fmt.Errorf("count tracks: %w", err)
		}

		totals.Tracks = tracks.Total
	}

	return totals, nil
}
