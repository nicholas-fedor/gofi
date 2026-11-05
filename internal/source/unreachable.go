// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/media"
)

// Unreachable is the browser and searcher of a server that could not be connected. Every call
// fails with Err, so its listing shows an error row and its search group an error.
type Unreachable struct {
	// Err is why the server could not be connected.
	Err error
}

// A server that could not be connected still browses, lists its artists, tracks and playlists,
// and searches, by failing.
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
//   - []media.Track: nil.
//   - error: the reason.
func (u Unreachable) AlbumTracks(context.Context, string) ([]media.Track, error) {
	return nil, u.Err
}

// Albums fails with the reason the server could not be connected.
//
// Returns:
//   - media.Page[media.Album]: an empty page.
//   - error: the reason.
func (u Unreachable) Albums(context.Context, media.AlbumQuery) (media.Page[media.Album], error) {
	return media.Page[media.Album]{Items: nil, Total: 0}, u.Err
}

// Artists fails with the reason the server could not be connected.
//
// Returns:
//   - media.Page[media.Artist]: an empty page.
//   - error: the reason.
func (u Unreachable) Artists(context.Context, media.ListQuery) (media.Page[media.Artist], error) {
	return media.Page[media.Artist]{Items: nil, Total: 0}, u.Err
}

// PlaylistTracks fails with the reason the server could not be connected.
//
// Returns:
//   - []media.Track: nil.
//   - error: the reason.
func (u Unreachable) PlaylistTracks(context.Context, string) ([]media.Track, error) {
	return nil, u.Err
}

// Playlists fails with the reason the server could not be connected.
//
// Returns:
//   - media.Page[media.Playlist]: an empty page.
//   - error: the reason.
func (u Unreachable) Playlists(context.Context, media.ListQuery) (media.Page[media.Playlist], error) {
	return media.Page[media.Playlist]{Items: nil, Total: 0}, u.Err
}

// Search fails with the reason the server could not be connected.
//
// Returns:
//   - media.Results: no matches.
//   - error: the reason.
func (u Unreachable) Search(context.Context, string, media.Kind, int) (media.Results, error) {
	return media.Results{Artists: nil, Albums: nil, Tracks: nil, Playlists: nil}, u.Err
}

// Tracks fails with the reason the server could not be connected.
//
// Returns:
//   - media.Page[media.Track]: an empty page.
//   - error: the reason.
func (u Unreachable) Tracks(context.Context, media.ListQuery) (media.Page[media.Track], error) {
	return media.Page[media.Track]{Items: nil, Total: 0}, u.Err
}
