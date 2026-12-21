// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"fmt"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/refusal"
)

// DefaultSort is the order gofi lists its own playlists in until another is chosen.
//
// It lists the most recently created first.
const DefaultSort = catalog.PlaylistAdded

// ErrBadSort is returned for the name of an order gofi does not list its own playlists in.
//
// A refusal's message is a literal, so [ParseSort] names the orders beside it.
var ErrBadSort = refusal.New("no such playlist order")

// Sorts returns the orders gofi lists its own playlists in, in menu order: the most recently
// created first, which is the default, then by name, the most recently changed first, and the
// most entries first.
//
// Returns:
//   - []catalog.PlaylistSort: the orders, in a new slice.
func Sorts() []catalog.PlaylistSort {
	return []catalog.PlaylistSort{DefaultSort, catalog.PlaylistName, catalog.PlaylistChanged, catalog.PlaylistTracks}
}

// ParseSort reads an order gofi lists its own playlists in by its name, such as added or tracks,
// in any case.
//
// Parameters:
//   - name: the order's name, as [catalog.PlaylistSort.String] gives it.
//
// Returns:
//   - catalog.PlaylistSort: the order.
//   - error: [ErrBadSort] for a name that belongs to none of the orders of [Sorts]. The error lists
//     the names of those orders.
func ParseSort(name string) (catalog.PlaylistSort, error) {
	wanted := strings.ToLower(strings.TrimSpace(name))

	for _, order := range Sorts() {
		if order.String() == wanted {
			return order, nil
		}
	}

	return 0, fmt.Errorf("%w: %q, playlists sort by %s", ErrBadSort, name, SortNames())
}

// SortNames returns the names of the orders gofi lists its own playlists in, in menu order, as the
// CLI's help writes them, such as added, name, changed, or tracks.
//
// Returns:
//   - string: the names, the last joined by or.
func SortNames() string {
	names := make([]string, 0, len(Sorts()))
	for _, order := range Sorts() {
		names = append(names, order.String())
	}

	last := len(names) - 1

	return strings.Join(names[:last], ", ") + ", or " + names[last]
}

// orderBy returns the ORDER BY terms of a playlists query that lists the playlists in an order.
//
// The dated orders put the newest first, and the playlist created last among those of one second.
// The count's order puts the most entries first, and those with as many by name.
//
// Parameters:
//   - order: the order, one of [Sorts].
//
// Returns:
//   - string: the terms, over the playlists table p and its entries e.
//   - error: [catalog.ErrUnsupportedSort] for an order gofi does not offer.
func orderBy(order catalog.PlaylistSort) (string, error) {
	switch order {
	case catalog.PlaylistAdded:
		return `p.created DESC, p.id DESC`, nil
	case catalog.PlaylistName:
		return `p.name_key, p.id`, nil
	case catalog.PlaylistChanged:
		return `p.updated DESC, p.id DESC`, nil
	case catalog.PlaylistTracks:
		return `count(e.id) DESC, p.name_key, p.id`, nil
	default:
		return "", fmt.Errorf("list playlists: %w: %s", catalog.ErrUnsupportedSort, order)
	}
}
