// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"github.com/nicholas-fedor/gofi/internal/source"
)

// WithCapabilities returns conn with the capabilities its parts implement, so a fake declares them
// by its methods.
//
// It reads the artist and track listings and the refresh from the browser. It reads the warmer and
// the availability from the searcher or the playlists, the searcher's first. A capability conn
// already sets stays when no part implements it, and the warmer and the availability conn sets
// stay in any case.
//
// Parameters:
//   - conn: the connection, with its parts set, which stays as it is.
//
// Returns:
//   - source.Connection: a copy of conn with its capabilities.
func WithCapabilities(conn *source.Connection) source.Connection {
	capable := *conn

	if artists, ok := conn.Browser.(source.ArtistBrowser); ok {
		capable.Artists = artists
	}

	if tracks, ok := conn.Browser.(source.TrackBrowser); ok {
		capable.Tracks = tracks
	}

	if cached, ok := conn.Browser.(interface{ Refresh() }); ok {
		capable.Refresh = cached.Refresh
	}

	for _, part := range []any{conn.Searcher, conn.Lists} {
		if warm, ok := part.(source.Warmer); ok && capable.Warm == nil {
			capable.Warm = warm
		}

		if avail, ok := part.(source.AvailabilityChecker); ok && capable.Avail == nil {
			capable.Avail = avail
		}
	}

	return capable
}
