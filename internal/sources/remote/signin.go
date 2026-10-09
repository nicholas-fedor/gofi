// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/search"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/jellyfin"
	"github.com/nicholas-fedor/gofi/internal/sources/plex"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
)

// signInServer is a server whose failures that signing in again fixes also match [ErrSignIn].
type signInServer struct {
	// server is the server of the account's kind.
	server Server
}

// signInSource is a playback source whose failures that signing in again fixes also match
// [ErrSignIn].
type signInSource struct {
	// source is the server's own playback source.
	source sources.Source
}

// ErrSignIn is matched by every failure that signing in to the source again fixes: credentials
// missing from the secrets store, credentials the server refuses, a Plex token that renewing
// could not fix, and a revoked Plex sign-in. [Connect], [Register], and the servers and
// playback sources they build return such failures wrapped with it, so callers tell them apart
// with [errors.Is] whatever the source's kind.
var ErrSignIn = errors.New("sign in again")

var (
	_ Server          = signInServer{server: nil}
	_ search.Searcher = signInServer{server: nil}
	_ sources.Source  = signInSource{source: nil}
)

// AlbumTracks returns an album's tracks.
//
// Parameters:
//   - ctx: bounds the requests.
//   - album: the album's Ref.
//
// Returns:
//   - []sources.Track: the playable tracks.
//   - error: the server's failure, matching [ErrSignIn] when signing in again fixes it.
func (s signInServer) AlbumTracks(ctx context.Context, album string) ([]sources.Track, error) {
	return marked(s.server.AlbumTracks(ctx, album))
}

// Albums returns one page of the server's albums.
//
// Parameters:
//   - ctx: bounds the requests.
//   - query: the page.
//
// Returns:
//   - sources.Page[sources.Album]: the albums.
//   - error: the server's failure, matching [ErrSignIn] when signing in again fixes it.
func (s signInServer) Albums(ctx context.Context, query sources.AlbumQuery) (sources.Page[sources.Album], error) {
	return marked(s.server.Albums(ctx, query))
}

// Describe checks the server and returns the software it runs.
//
// Parameters:
//   - ctx: bounds the requests.
//
// Returns:
//   - string: the server software, such as navidrome, or "".
//   - error: the server's failure, matching [ErrSignIn] when signing in again fixes it.
func (s signInServer) Describe(ctx context.Context) (string, error) {
	return marked(s.server.Describe(ctx))
}

// Page returns up to size songs from offset on.
//
// Parameters:
//   - ctx: bounds the requests.
//   - offset: how many songs to skip.
//   - size: the page size.
//
// Returns:
//   - []library.Track: the songs as tracks.
//   - error: the server's failure, matching [ErrSignIn] when signing in again fixes it.
func (s signInServer) Page(ctx context.Context, offset, size int) ([]library.Track, error) {
	return marked(s.server.Page(ctx, offset, size))
}

// Paging returns how a sync pages through the server's songs.
//
// Returns:
//   - Paging: the server's paging.
func (s signInServer) Paging() Paging {
	return s.server.Paging()
}

// Scan reports the state of the server's library scan.
//
// Parameters:
//   - ctx: bounds the requests.
//
// Returns:
//   - ScanState: the scan state, empty when the server cannot say.
//   - error: the server's failure, matching [ErrSignIn] when signing in again fixes it.
func (s signInServer) Scan(ctx context.Context) (ScanState, error) {
	return marked(s.server.Scan(ctx))
}

// Search finds the artists, albums and tracks that match query.
//
// Parameters:
//   - ctx: bounds the requests.
//   - query: the words to match.
//   - limit: the most artists, the most albums and the most tracks to return.
//
// Returns:
//   - sources.Results: the matches by kind.
//   - error: the server's failure, matching [ErrSignIn] when signing in again fixes it.
func (s signInServer) Search(ctx context.Context, query string, limit int) (sources.Results, error) {
	return marked(s.server.Search(ctx, query, limit))
}

// Source returns the playback source for the server's songs.
//
// Returns:
//   - sources.Source: the server's source, whose failures that signing in again fixes match
//     [ErrSignIn].
func (s signInServer) Source() sources.Source { //nolint:ireturn // The Server interface returns it.
	return signInSource{source: s.server.Source()}
}

// Open returns the stream for ref. The caller closes it.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the track's Ref.
//
// Returns:
//   - *sources.Stream: the stream.
//   - error: the source's failure, matching [ErrSignIn] when signing in again fixes it.
func (s signInSource) Open(ctx context.Context, ref string) (*sources.Stream, error) {
	return marked(s.source.Open(ctx, ref))
}

// marked returns a call's result, or the zero value and the call's failure passed through
// [signIn].
//
// Parameters:
//   - value: the call's result.
//   - err: the call's failure, or nil.
//
// Returns:
//   - T: value, or the zero value when err is set.
//   - error: the failure from [signIn], or nil.
//
//nolint:ireturn // T is whatever the call returns, not an interface chosen here.
func marked[T any](value T, err error) (T, error) {
	if err != nil {
		var zero T

		return zero, signIn(err)
	}

	return value, nil
}

// needsSignIn reports whether signing in to the source again fixes a failure: credentials
// missing from the secrets store, credentials the server refuses, or a Plex token the server
// refuses. Every Plex call renews a refused token once before it fails, so a refused token that
// reaches here is one that renewing could not fix. A Plex server that refuses one request for
// its token, such as for a transient token, needs no sign-in, because the token still works.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - bool: whether the failure needs a new sign-in.
func needsSignIn(err error) bool {
	return slices.ContainsFunc([]error{
		secrets.ErrNotFound,
		subsonic.ErrNoCredentials,
		subsonic.ErrBadCredentials,
		subsonic.ErrTokenUnsupported,
		jellyfin.ErrBadCredentials,
		plex.ErrExpired,
	}, func(target error) bool { return errors.Is(err, target) })
}

// signIn wraps a failure that signing in to the source again fixes with [ErrSignIn], so that
// it matches both, and returns any other error as it is.
//
// Parameters:
//   - err: the failure, or nil.
//
// Returns:
//   - error: err wrapped with [ErrSignIn] when it needs a new sign-in and does not match
//     [ErrSignIn] yet, or else err itself.
func signIn(err error) error {
	if err == nil || errors.Is(err, ErrSignIn) || !needsSignIn(err) {
		return err
	}

	return fmt.Errorf("%w: %w", ErrSignIn, err)
}
