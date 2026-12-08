// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mirror

import (
	"context"
	"errors"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// served lists a server's albums, artists and tracks from the mirror's copies, and asks the
// server for what the copies cannot answer.
type served struct {
	// copies lists the mirror's copies of the server's listings.
	copies *Catalog
	// albums lists the server's albums and the tracks of each.
	albums source.Browser
	// artists lists the server's artists, or is nil.
	artists source.ArtistBrowser
	// tracks lists the server's tracks, or is nil.
	tracks source.TrackBrowser
}

// A served connection implements the browser and the listings the mirror copies.
var (
	_ source.Browser       = (*served)(nil)
	_ source.ArtistBrowser = (*served)(nil)
	_ source.TrackBrowser  = (*served)(nil)
)

// Serve returns a connection with its albums, artists and tracks listed from the mirror's copies,
// when the connection gives a server to copy. Any other connection comes back as it is.
//
// The connection's own listings answer what the copies cannot:
//   - every listing until the first copy is whole.
//   - the albums of a genre or a decade.
//   - an order the copies do not keep.
//   - the tracks of an album.
//
// The returned connection's pages load as a list's scrollbar moves, as the local files' do. Its
// Refresh runs the original connection's Refresh, then asks for the copies to be made again.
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
		copies: k.store.Catalog(conn.Key), albums: conn.Browser, artists: conn.Artists, tracks: conn.Tracks,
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
// Parameters:
//   - ctx: bounds the queries and the requests.
//   - query: the page.
//
// Returns:
//   - catalog.Page[catalog.Album]: the albums, with the listing's total.
//   - error: the copy's or the server's failure.
func (s *served) Albums(ctx context.Context, query catalog.AlbumQuery) (catalog.Page[catalog.Album], error) {
	page, err := s.copies.Albums(ctx, query)
	if unanswered(err) {
		return s.albums.Albums(ctx, query) //nolint:wrapcheck // The server says what failed.
	}

	return page, err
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
