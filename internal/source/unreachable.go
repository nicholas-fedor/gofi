// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// Unreachable is the browser and searcher of a server that could not be connected. Every call fails
// with Err, which its listing shows as an error row and its search group as an error.
type Unreachable struct {
	// Err is why the server could not be connected.
	Err error
}

// A server that could not be connected still browses, lists its artists, tracks, and playlists, and
// searches, by failing.
var (
	_ Browser         = Unreachable{Err: nil}
	_ ArtistBrowser   = Unreachable{Err: nil}
	_ TrackBrowser    = Unreachable{Err: nil}
	_ PlaylistBrowser = Unreachable{Err: nil}
	_ Searcher        = Unreachable{Err: nil}
)

// AlbumTracks fails with the reason the server could not be connected.
//
// Returns:
//   - []catalog.Track: nil.
//   - error: the reason.
func (u Unreachable) AlbumTracks(context.Context, string) ([]catalog.Track, error) {
	return nil, u.Err
}

// Albums fails with the reason the server could not be connected.
//
// Returns:
//   - catalog.Page[catalog.Album]: an empty page.
//   - error: the reason.
func (u Unreachable) Albums(context.Context, catalog.AlbumQuery) (catalog.Page[catalog.Album], error) {
	return catalog.Page[catalog.Album]{Items: nil, Total: 0, Skipped: 0}, u.Err
}

// Artists fails with the reason the server could not be connected.
//
// Returns:
//   - catalog.Page[catalog.Artist]: an empty page.
//   - error: the reason.
func (u Unreachable) Artists(context.Context, catalog.ArtistQuery) (catalog.Page[catalog.Artist], error) {
	return catalog.Page[catalog.Artist]{Items: nil, Total: 0, Skipped: 0}, u.Err
}

// PlaylistTracks fails with the reason the server could not be connected.
//
// Returns:
//   - []catalog.Track: nil.
//   - error: the reason.
func (u Unreachable) PlaylistTracks(context.Context, string) ([]catalog.Track, error) {
	return nil, u.Err
}

// Playlists fails with the reason the server could not be connected.
//
// Returns:
//   - catalog.Page[catalog.Playlist]: an empty page.
//   - error: the reason.
func (u Unreachable) Playlists(context.Context, catalog.PlaylistQuery) (catalog.Page[catalog.Playlist], error) {
	return catalog.Page[catalog.Playlist]{Items: nil, Total: 0, Skipped: 0}, u.Err
}

// Search fails with the reason the server could not be connected.
//
// Returns:
//   - catalog.Results: no matches.
//   - error: the reason.
func (u Unreachable) Search(context.Context, string, catalog.Kind, int) (catalog.Results, error) {
	return catalog.Results{Artists: nil, Albums: nil, Tracks: nil, Playlists: nil}, u.Err
}

// Tracks fails with the reason the server could not be connected.
//
// Returns:
//   - catalog.Page[catalog.Track]: an empty page.
//   - error: the reason.
func (u Unreachable) Tracks(context.Context, catalog.TrackQuery) (catalog.Page[catalog.Track], error) {
	return catalog.Page[catalog.Track]{Items: nil, Total: 0, Skipped: 0}, u.Err
}
