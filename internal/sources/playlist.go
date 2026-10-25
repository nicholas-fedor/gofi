// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/media"
)

// PlaylistBrowser lists a source's playlists and their tracks live, read-only. A source that
// keeps playlists implements it beside its [Browser]: YouTube, organized around playlists rather
// than albums, and the library servers, whose playlists list beside their albums. A wrapper
// around a source's browser, such as a listing cache, implements it exactly when the browser
// behind it does, so callers find it by type assertion on either.
//
//nolint:iface // PlaylistBrowser is a plug-in contract. Its implementers and consumers live in other packages.
type PlaylistBrowser interface {
	// Playlists returns one page of the playlists the source keeps for the user. A page shorter
	// than q.Limit ends the listing, and an offset at or past the end returns an empty page. A
	// source with no account to list playlists for returns an empty page.
	//
	// Parameters:
	//   - ctx: bounds the requests.
	//   - q: the page to return.
	//
	// Returns:
	//   - Page[Playlist]: the playlists, with the full count of the listing or [TotalUnknown].
	//   - error: the failure to list the playlists.
	Playlists(ctx context.Context, q media.ListQuery) (media.Page[media.Playlist], error)
	// PlaylistTracks returns the playable tracks of the playlist whose Ref is playlist, in
	// playlist order. Tracks the source cannot open are left out, unless the source is an
	// [AvailabilityChecker], which keeps them and says how much of each it plays.
	//
	// Parameters:
	//   - ctx: bounds the requests.
	//   - playlist: the Ref of the playlist.
	//
	// Returns:
	//   - []Track: the tracks.
	//   - error: the failure to list the tracks.
	PlaylistTracks(ctx context.Context, playlist string) ([]media.Track, error)
}
