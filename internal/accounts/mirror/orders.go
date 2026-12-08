// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mirror

import (
	"context"
	"errors"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Sorting returns the orders a server's source lists in, given the copies the mirror has of its
// listings now. A listing the mirror has a whole copy of lists in every order a copy lists in,
// each either way, beside the server's own orders. A listing with no copy yet lists in the
// server's own orders alone, since the server still lists it.
//
// Parameters:
//   - ctx: bounds the queries.
//   - key: the key of the server's source.
//   - own: the orders the server itself lists in.
//
// Returns:
//   - source.Sorting: the orders, which share nothing with own.
//   - error: the query failure.
func (s *Store) Sorting(ctx context.Context, key string, own *source.Sorting) (source.Sorting, error) {
	orders := source.Sorting{
		Albums: slices.Clone(own.Albums), Reversible: slices.Clone(own.Reversible),
		Artists: slices.Clone(own.Artists), Tracks: slices.Clone(own.Tracks),
	}

	_, err := s.State(ctx, key, Albums)

	switch {
	case err == nil:
		orders.Albums = withCopied(own.Albums)
		orders.Reversible = reversible(orders.Albums, own.Reversible)
		orders.Artists = catalog.ArtistSorts()
	case !errors.Is(err, ErrNoCopy):
		return source.Sorting{}, err
	default:
		// The server lists its albums and its artists until the first copy is whole.
	}

	_, err = s.State(ctx, key, Tracks)

	switch {
	case err == nil:
		orders.Tracks = catalog.TrackSorts()
	case !errors.Is(err, ErrNoCopy):
		return source.Sorting{}, err
	default:
		// The server lists its tracks until the first copy is whole, or always where it lists none
		// to copy.
	}

	return orders, nil
}

// reversible returns the album orders a copied server lists the other way too: those the server
// itself does, and every order a copy lists in.
//
// Parameters:
//   - albums: the album orders the source offers, in menu order.
//   - own: the album orders the server itself lists the other way.
//
// Returns:
//   - []catalog.AlbumSort: the orders, in menu order, in a new slice.
func reversible(albums, own []catalog.AlbumSort) []catalog.AlbumSort {
	copied := store.AlbumOrders()
	both := make([]catalog.AlbumSort, 0, len(albums))

	for _, order := range albums {
		if slices.Contains(own, order) || slices.Contains(copied, order) {
			both = append(both, order)
		}
	}

	return both
}

// withCopied returns a server's album orders with the orders only a copy lists in among them:
// by genre, by track count and by length. They follow the server's other orders and come before
// its random one, as the local files' menu lists them.
//
// Parameters:
//   - own: the album orders the server itself lists in, in menu order.
//
// Returns:
//   - []catalog.AlbumSort: the orders, in menu order, in a new slice.
func withCopied(own []catalog.AlbumSort) []catalog.AlbumSort {
	albums := slices.Clone(own)

	for _, order := range store.AlbumOrders() {
		if slices.Contains(albums, order) {
			continue
		}

		at := slices.Index(albums, catalog.SortRandom)
		if at < 0 {
			at = len(albums)
		}

		albums = slices.Insert(albums, at, order)
	}

	return albums
}
