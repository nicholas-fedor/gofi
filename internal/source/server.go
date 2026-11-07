// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// Server is a library server gofi browses, searches and plays from live. It may be of any kind,
// such as a Navidrome, Jellyfin or Plex server. Every artist, album, playlist and track it lists
// carries the key of the server's account as its Source. Every kind of server keeps cover art
// and hears of the plays of its own tracks, so fetching art and reporting plays are part of the
// contract. A server may also be an [ArtistBrowser], a [TrackBrowser] or a [PlaylistBrowser].
// Its failures that signing in again fixes match [ErrSignIn].
//
//nolint:iface // Server is a plug-in contract. Its implementers and consumers live in other packages.
type Server interface {
	Browser
	ArtistBrowser
	TrackBrowser
	PlaylistBrowser
	ArtFetcher
	Reporter

	// Describe checks the server and returns the software it runs, such as navidrome, or "".
	Describe(ctx context.Context) (string, error)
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
}
