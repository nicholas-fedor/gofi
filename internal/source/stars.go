// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"time"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// Starrer keeps the favorites a server holds for its user, which Subsonic calls stars. gofi's
// favorites of the server's tracks, albums and artists follow the server's.
type Starrer interface {
	// Star marks items as the user's favorites on the server. Marking a favorite again changes
	// nothing.
	//
	// Parameters:
	//   - ctx: bounds the requests.
	//   - refs: the items, by their refs in the source.
	//
	// Returns:
	//   - error: the failure to mark them. The server may have marked some of them.
	Star(ctx context.Context, refs StarRefs) error
	// Unstar unmarks items on the server. Unmarking an item that is no favorite changes nothing.
	//
	// Parameters:
	//   - ctx: bounds the requests.
	//   - refs: the items, by their refs in the source.
	//
	// Returns:
	//   - error: the failure to unmark them. The server may have unmarked some of them.
	Unstar(ctx context.Context, refs StarRefs) error
	// Starred lists every item the server keeps as the user's favorite.
	//
	// Parameters:
	//   - ctx: bounds the requests.
	//
	// Returns:
	//   - Starred: the favorites.
	//   - error: the failure to list them.
	Starred(ctx context.Context) (Starred, error)
}

// StarRefs names the items [Starrer.Star] and [Starrer.Unstar] act on, by their refs in the
// source.
type StarRefs struct {
	// Tracks are the refs of tracks, as [catalog.Track] names them.
	Tracks []string
	// Albums are the refs of albums.
	Albums []string
	// Artists are the refs of artists.
	Artists []string
}

// Starred holds the items a server keeps as its user's favorites.
type Starred struct {
	// Tracks are the favorite tracks.
	Tracks []Marked[catalog.Track]
	// Albums are the favorite albums.
	Albums []Marked[catalog.Album]
	// Artists are the favorite artists.
	Artists []Marked[catalog.Artist]
}

// Marked is an item a server keeps as a favorite, with when its user marked it.
type Marked[T any] struct {
	// At is when the user marked the item, or the zero time when the server does not say.
	At time.Time
	// Item is the item.
	Item T
}
