// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"errors"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// ArtistBrowser is a [Browser] that also lists every artist of the source, one page at a time.
// The TUI's Artists view asks for it, and a source that cannot list its artists leaves it out.
type ArtistBrowser interface {
	// Artists returns one page of the source's album artists, sorted by name. A page shorter
	// than q.Limit ends the listing, and an offset at or past the end returns an empty page.
	// [Artist.Ref] selects the artist's albums through [AlbumQuery.Artist].
	//
	// Parameters:
	//   - ctx: bounds the requests.
	//   - q: the page to return.
	//
	// Returns:
	//   - Page[Artist]: the artists, with the full count of the listing or [TotalUnknown].
	//   - error: the failure to list the artists.
	Artists(ctx context.Context, q catalog.ListQuery) (catalog.Page[catalog.Artist], error)
}

// TrackBrowser is a [Browser] that also lists every track of the source, one page at a time.
// The TUI's Tracks view asks for it, and a source that cannot list its tracks leaves it out.
type TrackBrowser interface {
	// Tracks returns one page of the source's playable tracks. A source that sorts them itself,
	// as the local files do, sorts them by each track's own artist first. That is the artist a
	// listed [Track.Artist] names. Then it sorts by album, then by disc and track number. A server
	// lists them in its own stable order, such as by album artist. gofi keeps that order. A page
	// shorter than q.Limit ends the listing, and an offset at or past the end returns an empty
	// page.
	//
	// Parameters:
	//   - ctx: bounds the requests.
	//   - q: the page to return.
	//
	// Returns:
	//   - Page[Track]: the tracks, with the full count of the listing or [TotalUnknown].
	//   - error: the failure to list the tracks.
	Tracks(ctx context.Context, q catalog.ListQuery) (catalog.Page[catalog.Track], error)
}

// ErrNoTrackListing is returned by [TrackBrowser.Tracks] when the source cannot list every
// track, such as a Subsonic server without the OpenSubsonic extensions. It matches
// [errors.ErrUnsupported].
var ErrNoTrackListing = fmt.Errorf("%w: listing every track needs an OpenSubsonic server", errors.ErrUnsupported)
