// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mirror

import (
	"context"
	"errors"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// served lists a server's albums, artists, and tracks from the mirror's copies, and asks the server
// for what the copies cannot answer.
type served struct {
	// albums lists the server's albums and the tracks of each.
	albums source.Browser
	// artists lists the server's artists, or is nil.
	artists source.ArtistBrowser
	// tracks lists the server's tracks, or is nil.
	tracks source.TrackBrowser
	// copies lists the mirror's copies of the server's listings.
	copies *Catalog
	// articles returns the articles names sort without.
	articles func() catalog.Articles
	// narrowed holds the albums of the narrowed listings last asked for in an order the server does
	// not list in, each sorted here.
	narrowed catalog.Kept[checkVersion, narrowing, catalog.Album]
}

// narrowing names a listing of the albums of one artist, one genre, or one decade in one order.
type narrowing struct {
	// artist is the Ref of the artist, or "".
	artist string
	// genre is the genre, or "".
	genre string
	// articles are the articles the albums were sorted without, apart by spaces.
	articles string
	// decade is the first year of the decade, or 0.
	decade int
	// sort is the order.
	sort catalog.AlbumSort
	// reversed reports whether the order runs the other way.
	reversed bool
}

// A served connection implements the browser and the listings the mirror copies.
var (
	_ source.Browser       = (*served)(nil)
	_ source.ArtistBrowser = (*served)(nil)
	_ source.TrackBrowser  = (*served)(nil)
)

// Serve returns a connection with its albums, artists, and tracks listed from the mirror's copies,
// when the connection gives a server to copy. Any other connection comes back as it is.
//
// The connection's own listings answer what the copies cannot:
//   - every listing until the first copy is whole.
//   - the albums of a genre or a decade.
//   - an order the copies do not keep.
//   - the tracks of an album.
//
// The returned connection's pages load as a list's scrollbar moves. Its Refresh runs the original
// connection's Refresh and then asks for the copies to be made again.
//
// The connection offers the orders conn does. [Keeper.Run] tells the registry of the orders the
// copies add once they are whole.
//
// Parameters:
//   - conn: the connection, which stays as it is.
//
// Returns:
//   - source.Connection: the connection the copies answer.
func (k *Keeper) Serve(conn *source.Connection) source.Connection {
	if conn.Mirror == nil {
		return *conn
	}

	wrapped := *conn
	listed := &served{
		copies: k.store.Catalog(Origin{Key: conn.Key, Revision: conn.Revision}),
		albums: conn.Browser, artists: conn.Artists, tracks: conn.Tracks,
		narrowed: catalog.Kept[checkVersion, narrowing, catalog.Album]{}, articles: k.store.articles,
	}

	wrapped.Browser = listed

	if conn.Artists != nil {
		wrapped.Artists = listed
	}

	if conn.Tracks != nil {
		wrapped.Tracks = listed
	}

	wrapped.Paging = catalog.Paging{Rows: conn.Paging.Rows, Local: true}

	refresh, key := conn.Refresh, conn.Key

	wrapped.Refresh = func() {
		if refresh != nil {
			refresh()
		}

		k.Resync(key)
	}

	return wrapped
}

// AlbumTracks returns the tracks of an album as the server lists them, with the details its bulk
// listing leaves out.
//
// Parameters:
//   - ctx: bounds the requests.
//   - album: the Ref of the album.
//
// Returns:
//   - []catalog.Track: the tracks.
//   - error: the server's failure.
func (s *served) AlbumTracks(ctx context.Context, album string) ([]catalog.Track, error) {
	return s.albums.AlbumTracks(ctx, album) //nolint:wrapcheck // The server says what failed.
}

// Albums returns one page of the server's albums from the copy, or from the server for a listing
// the copy cannot answer.
//
// The albums of one artist, genre, or decade come from the server. Where the server does not list
// them in the query's order, such as by genre, track count, or length, every album of that listing
// is read from the server and sorted here.
//
// Parameters:
//   - ctx: bounds the queries and the requests.
//   - query: the page.
//
// Returns:
//   - catalog.Page[catalog.Album]: the albums, with the listing's total.
//   - error: the copy's or the server's failure.
func (s *served) Albums(ctx context.Context, query catalog.AlbumQuery) (catalog.Page[catalog.Album], error) {
	page, err := s.copies.Albums(ctx, query)
	if !unanswered(err) {
		return page, err
	}

	page, err = s.albums.Albums(ctx, query)

	narrows := query.Artist != "" || query.Genre != "" || query.Decade != 0
	if !narrows || !errors.Is(err, catalog.ErrUnsupportedSort) {
		return page, err //nolint:wrapcheck // The server says what failed.
	}

	return s.sorted(ctx, &query)
}

// Artists returns one page of the server's album artists from the copy, or from the server while
// the mirror has no copy.
//
// Parameters:
//   - ctx: bounds the queries and the requests.
//   - query: the page.
//
// Returns:
//   - catalog.Page[catalog.Artist]: the artists, with the listing's total.
//   - error: the copy's or the server's failure.
func (s *served) Artists(ctx context.Context, query catalog.ArtistQuery) (catalog.Page[catalog.Artist], error) {
	page, err := s.copies.Artists(ctx, query)
	if unanswered(err) {
		return s.artists.Artists(ctx, query) //nolint:wrapcheck // The server says what failed.
	}

	return page, err
}

// Tracks returns one page of the server's tracks from the copy, or from the server for a listing
// the copy cannot answer.
//
// Parameters:
//   - ctx: bounds the queries and the requests.
//   - query: the page.
//
// Returns:
//   - catalog.Page[catalog.Track]: the tracks, with the listing's total.
//   - error: the copy's or the server's failure.
func (s *served) Tracks(ctx context.Context, query catalog.TrackQuery) (catalog.Page[catalog.Track], error) {
	page, err := s.copies.Tracks(ctx, query)
	if unanswered(err) {
		return s.tracks.Tracks(ctx, query) //nolint:wrapcheck // The server says what failed.
	}

	return page, err
}

// sorted returns one page of the albums of one artist, genre, or decade in an order the server does
// not list them in.
//
// It reads every album of that listing from the server by name, sorts them in the query's order,
// and keeps them until the server's albums are read again, so the pages that follow cost no
// request.
//
// Parameters:
//   - ctx: bounds the queries and the requests.
//   - query: the page, of a listing an artist, a genre, or a decade narrows.
//
// Returns:
//   - catalog.Page[catalog.Album]: the albums, with the listing's total.
//   - error: [ErrNoCopy] while the mirror has no copy of the albums, [catalog.ErrUnsupportedSort]
//     for an order gofi does not sort by either, or the server's failure.
func (s *served) sorted(ctx context.Context, query *catalog.AlbumQuery) (catalog.Page[catalog.Album], error) {
	articles := s.articles()
	key := narrowing{
		artist: query.Artist, genre: query.Genre, decade: query.Decade, sort: query.Sort,
		articles: articles.String(), reversed: query.Reversed,
	}
	checked := func() (checkVersion, error) { return s.copies.checked(ctx) }

	// Every server lists the albums of an artist, a genre, or a decade by name.
	byName := func(ctx context.Context, offset int) (catalog.Page[catalog.Album], error) {
		return s.albums.Albums(ctx, catalog.AlbumQuery{
			Artist: query.Artist, Genre: query.Genre, Decade: query.Decade, Offset: offset, Limit: pageRows,
			Sort: catalog.SortName, Reversed: false,
		})
	}

	albums, total, err := s.narrowed.Page(checked, key, query.Offset, query.Limit, func() ([]catalog.Album, error) {
		every, err := catalog.Collect(ctx, pageRows, byName)
		if err != nil {
			return nil, err
		}

		played := catalog.Convert(every, func(album *catalog.Album) catalog.PlayedAlbum {
			return catalog.PlayedAlbum{Album: *album, Plays: 0}
		})

		whole, err := catalog.SortedPage(played, catalog.AlbumQuery{
			Artist: "", Genre: "", Decade: 0, Offset: 0, Limit: len(played), Sort: query.Sort, Reversed: query.Reversed,
		}, articles)

		return whole.Items, err
	})
	if err != nil {
		return catalog.Page[catalog.Album]{}, err
	}

	return catalog.Page[catalog.Album]{Items: albums, Total: total, Skipped: 0}, nil
}

// unanswered reports whether a copy's failure leaves the listing for the server to answer.
//
// Parameters:
//   - err: the copy's failure, or nil.
//
// Returns:
//   - bool: whether the mirror has no copy for the listing, or its copy does not keep the order.
func unanswered(err error) bool {
	return errors.Is(err, ErrNoCopy) || errors.Is(err, catalog.ErrUnsupportedSort)
}
