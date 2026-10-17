// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/sources"
)

// signInArtists lists a server's artists, and its failures that signing in again fixes also
// match [sources.ErrSignIn].
type signInArtists struct {
	// artists is the server's own artist listing.
	artists sources.ArtistBrowser
}

// signInTracks lists a server's tracks, and its failures that signing in again fixes also
// match [sources.ErrSignIn].
type signInTracks struct {
	// tracks is the server's own track listing.
	tracks sources.TrackBrowser
}

// signInArtistServer is a [signInServer] for a server that lists its artists but not its
// tracks.
type signInArtistServer struct {
	// signInServer wraps the calls every server has.
	signInServer
	// signInArtists wraps the artist listing.
	signInArtists
}

// signInTrackServer is a [signInServer] for a server that lists its tracks but not its
// artists.
type signInTrackServer struct {
	// signInServer wraps the calls every server has.
	signInServer
	// signInTracks wraps the track listing.
	signInTracks
}

// signInListingServer is a [signInServer] for a server that lists both its artists and its
// tracks.
type signInListingServer struct {
	// signInServer wraps the calls every server has.
	signInServer
	// signInArtists wraps the artist listing.
	signInArtists
	// signInTracks wraps the track listing.
	signInTracks
}

// The listings each wrapper takes from the embedded types, whose methods it promotes. The
// returns of [withSignIn] check that every wrapper is a [Server].
var (
	_ sources.ArtistBrowser = signInArtists{artists: nil}
	_ sources.TrackBrowser  = signInTracks{tracks: nil}
)

// Artists returns one page of the server's artists.
//
// Parameters:
//   - ctx: bounds the requests.
//   - query: the page.
//
// Returns:
//   - sources.Page[sources.Artist]: the artists.
//   - error: the server's failure, matching [sources.ErrSignIn] when signing in again fixes it.
func (s signInArtists) Artists(ctx context.Context, query sources.ListQuery) (sources.Page[sources.Artist], error) {
	return marked(s.artists.Artists(ctx, query))
}

// Tracks returns one page of the server's tracks.
//
// Parameters:
//   - ctx: bounds the requests.
//   - query: the page.
//
// Returns:
//   - sources.Page[sources.Track]: the tracks.
//   - error: the server's failure, matching [sources.ErrSignIn] when signing in again fixes it.
func (s signInTracks) Tracks(ctx context.Context, query sources.ListQuery) (sources.Page[sources.Track], error) {
	return marked(s.tracks.Tracks(ctx, query))
}

// withSignIn wraps a server so that its failures, and its playback source's, that signing in
// again fixes also match [sources.ErrSignIn]. The wrapper offers exactly the optional listings the
// server offers, so asserting [sources.ArtistBrowser], [sources.TrackBrowser] or
// [sources.PlaylistBrowser] on it succeeds when, and only when, it succeeds on the server.
//
// Parameters:
//   - server: the server of the account's kind.
//
// Returns:
//   - Server: the wrapped server.
//
//nolint:ireturn // Which listings the wrapper offers depends on the server, so callers get the contract.
func withSignIn(server Server) Server {
	base := signInServer{server: server}
	artists, listsArtists := server.(sources.ArtistBrowser)
	tracks, listsTracks := server.(sources.TrackBrowser)

	if playlists, ok := server.(sources.PlaylistBrowser); ok {
		return withSignInPlaylists(base, playlists, artists, tracks)
	}

	switch {
	case listsArtists && listsTracks:
		return signInListingServer{signInServer: base, artists: artists, tracks: tracks}
	case listsArtists:
		return signInArtistServer{signInServer: base, artists: artists}
	case listsTracks:
		return signInTrackServer{signInServer: base, tracks: tracks}
	default:
		return base
	}
}
