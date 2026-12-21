// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// markCall is the client's request that marks or unmarks one item as a user's favorite.
type markCall func(ctx context.Context, userID, itemID string) error

// The server keeps its user's favorites.
var _ source.Starrer = (*server)(nil)

// Star marks tracks, albums, and artists as the user's favorites, with one request for each.
//
// Parameters:
//   - ctx: bounds each request within the API timeout.
//   - refs: the item IDs of the tracks, albums, and artists.
//
// Returns:
//   - error: the first failure. The items before it are marked.
func (s *server) Star(ctx context.Context, refs source.StarRefs) error {
	return s.mark(ctx, &refs, s.client.MarkFavorite, "mark favorite")
}

// Starred lists the tracks, albums, and artists the user marked as favorites. Jellyfin keeps no
// time of a mark, so each has the zero time. A track without an ID is left out because it cannot
// play.
//
// Parameters:
//   - ctx: bounds the requests, within the API timeout.
//
// Returns:
//   - source.Starred: the favorites, each kind in name order.
//   - error: the call failure.
func (s *server) Starred(ctx context.Context) (source.Starred, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	favs, err := s.client.Favorites(ctx, s.userID)
	if err != nil {
		return source.Starred{}, fmt.Errorf("list favorites: %w", err)
	}

	starred := source.Starred{
		Tracks:  make([]source.Marked[catalog.Track], 0, len(favs.Tracks)),
		Albums:  make([]source.Marked[catalog.Album], 0, len(favs.Albums)),
		Artists: make([]source.Marked[catalog.Artist], 0, len(favs.Artists)),
	}

	for i := range favs.Tracks {
		track, ok := s.track(&favs.Tracks[i])
		if ok {
			starred.Tracks = append(starred.Tracks, source.Marked[catalog.Track]{At: time.Time{}, Item: track})
		}
	}

	for i := range favs.Albums {
		starred.Albums = append(starred.Albums,
			source.Marked[catalog.Album]{At: time.Time{}, Item: s.album(&favs.Albums[i])})
	}

	for i := range favs.Artists {
		starred.Artists = append(starred.Artists,
			source.Marked[catalog.Artist]{At: time.Time{}, Item: s.artist(&favs.Artists[i])})
	}

	return starred, nil
}

// Stars returns the server itself, which keeps its user's favorites.
//
// Returns:
//   - source.Starrer: the server.
func (s *server) Stars() source.Starrer { //nolint:ireturn // The source.Server interface returns it.
	return s
}

// Unstar unmarks tracks, albums, and artists as the user's favorites, with one request for each.
//
// Parameters:
//   - ctx: bounds each request within the API timeout.
//   - refs: the item IDs of the tracks, albums, and artists.
//
// Returns:
//   - error: the first failure. The items before it are unmarked.
func (s *server) Unstar(ctx context.Context, refs source.StarRefs) error {
	return s.mark(ctx, &refs, s.client.UnmarkFavorite, "unmark favorite")
}

// mark sends one request for each item the refs name, in order, and stops at the first failure.
// Jellyfin names tracks, albums, and artists alike by item ID.
//
// Parameters:
//   - ctx: bounds each request within the API timeout.
//   - refs: the item IDs.
//   - call: the client's request for one item.
//   - name: what the request does, for the error.
//
// Returns:
//   - error: the first failure.
func (s *server) mark(ctx context.Context, refs *source.StarRefs, call markCall, name string) error {
	for _, id := range slices.Concat(refs.Tracks, refs.Albums, refs.Artists) {
		err := s.markOne(ctx, id, call)
		if err != nil {
			return fmt.Errorf("%s %s: %w", name, id, err)
		}
	}

	return nil
}

// markOne sends one request for an item, within the API timeout.
//
// Parameters:
//   - ctx: bounds the request.
//   - id: the item ID.
//   - call: the client's request.
//
// Returns:
//   - error: the request's failure.
func (s *server) markOne(ctx context.Context, id string, call markCall) error {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	return call(ctx, s.userID, id)
}
