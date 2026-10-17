// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/sources"
)

// signInPlaylists lists a server's playlists, and its failures that signing in again fixes also
// match [sources.ErrSignIn].
type signInPlaylists struct {
	// playlists is the server's own playlist listing.
	playlists sources.PlaylistBrowser
}

// signInPlaylistServer is a [signInServer] for a server that lists its playlists but neither
// its artists nor its tracks.
type signInPlaylistServer struct {
	// signInServer wraps the calls every server has.
	signInServer
	// signInPlaylists wraps the playlist listing.
	signInPlaylists
}

// signInArtistPlaylistServer is a [signInServer] for a server that lists its artists and its
// playlists but not its tracks.
type signInArtistPlaylistServer struct {
	// signInServer wraps the calls every server has.
	signInServer
	// signInArtists wraps the artist listing.
	signInArtists
	// signInPlaylists wraps the playlist listing.
	signInPlaylists
}

// signInTrackPlaylistServer is a [signInServer] for a server that lists its tracks and its
// playlists but not its artists.
type signInTrackPlaylistServer struct {
	// signInServer wraps the calls every server has.
	signInServer
	// signInTracks wraps the track listing.
	signInTracks
	// signInPlaylists wraps the playlist listing.
	signInPlaylists
}

// signInFullServer is a [signInServer] for a server that lists its artists, its tracks and its
// playlists, as every kind of server gofi connects to does.
type signInFullServer struct {
	// signInServer wraps the calls every server has.
	signInServer
	// signInArtists wraps the artist listing.
	signInArtists
	// signInTracks wraps the track listing.
	signInTracks
	// signInPlaylists wraps the playlist listing.
	signInPlaylists
}

// The playlist listing each wrapper takes from the embedded type, whose methods it promotes.
// The returns of [withSignIn] check that every wrapper is a [Server].
var _ sources.PlaylistBrowser = signInPlaylists{playlists: nil}

// PlaylistTracks returns a playlist's tracks.
//
// Parameters:
//   - ctx: bounds the requests.
//   - playlist: the playlist's Ref.
//
// Returns:
//   - []sources.Track: the playable tracks.
//   - error: the server's failure, matching [sources.ErrSignIn] when signing in again fixes it.
func (s signInPlaylists) PlaylistTracks(ctx context.Context, playlist string) ([]sources.Track, error) {
	return marked(s.playlists.PlaylistTracks(ctx, playlist))
}

// Playlists returns one page of the server's playlists.
//
// Parameters:
//   - ctx: bounds the requests.
//   - query: the page.
//
// Returns:
//   - sources.Page[sources.Playlist]: the playlists.
//   - error: the server's failure, matching [sources.ErrSignIn] when signing in again fixes it.
func (s signInPlaylists) Playlists(
	ctx context.Context, query sources.ListQuery,
) (sources.Page[sources.Playlist], error) {
	return marked(s.playlists.Playlists(ctx, query))
}

// withSignInPlaylists wraps a server that lists its playlists, as [withSignIn] does, offering
// the artist and track listings the server offers beside them.
//
// Parameters:
//   - base: the wrapper of the calls every server has.
//   - playlists: the server's playlist listing.
//   - artists: the server's artist listing, or nil for a server that does not list its artists.
//   - tracks: the server's track listing, or nil for a server that does not list its tracks.
//
// Returns:
//   - Server: the wrapped server.
//
//nolint:ireturn // Which listings the wrapper offers depends on the server, so callers get the contract.
func withSignInPlaylists(
	base signInServer, playlists sources.PlaylistBrowser, artists sources.ArtistBrowser, tracks sources.TrackBrowser,
) Server {
	switch {
	case artists != nil && tracks != nil:
		return signInFullServer{signInServer: base, artists: artists, tracks: tracks, playlists: playlists}
	case artists != nil:
		return signInArtistPlaylistServer{signInServer: base, artists: artists, playlists: playlists}
	case tracks != nil:
		return signInTrackPlaylistServer{signInServer: base, tracks: tracks, playlists: playlists}
	default:
		return signInPlaylistServer{signInServer: base, playlists: playlists}
	}
}
