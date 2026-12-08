// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package menu

import (
	"slices"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// Order is the order a listing runs in, as a sort menu chooses it, with the orders its source
// offers. The order chosen stays while the source changes. A source without it lists in its first
// order, its default, and the chosen order comes back on a source that offers it.
//
// It holds no lock, so only the update loop may use it.
type Order[S catalog.AlbumSort | catalog.ArtistSort | catalog.PlaylistSort | catalog.TrackSort] struct {
	// offered are the orders the source lists in, in menu order.
	offered []S
	// reversible are the offered orders the source also lists the other way.
	reversible []S
	// chosen is the order chosen.
	chosen S
	// reversed reports whether the order chosen runs the other way.
	reversed bool
}

// NewOrder returns an order that has chosen one order, run its own way, with no source's orders
// offered yet.
//
// Parameters:
//   - chosen: the order.
//
// Returns:
//   - Order[S]: the order.
func NewOrder[S catalog.AlbumSort | catalog.ArtistSort | catalog.PlaylistSort | catalog.TrackSort](chosen S) Order[S] {
	return Order[S]{offered: nil, reversible: nil, chosen: chosen, reversed: false}
}

// Choose chooses an order. Choosing the order in use again runs it the other way, where the source
// lists it so, and another order runs its own way first.
//
// Parameters:
//   - chosen: the order chosen.
//
// Returns:
//   - bool: whether the order in use or its direction changed.
func (o *Order[S]) Choose(chosen S) bool {
	before, backward := o.InUse(), o.Reversed()

	o.chosen, o.reversed = chosen, chosen == before && slices.Contains(o.reversible, chosen) && !backward

	return o.InUse() != before || o.Reversed() != backward
}

// InUse returns the order the listing runs in: the order chosen, where the source offers it, or
// the first order the menu offers.
//
// Returns:
//   - S: the order.
//
//nolint:ireturn // S is a concrete order type, not an interface.
func (o *Order[S]) InUse() S {
	if slices.Contains(o.offered, o.chosen) {
		return o.chosen
	}

	return o.Menu()[0]
}

// Menu returns the orders the sort menu offers: those the source offers, or the zero order alone.
//
// Returns:
//   - []S: the orders, in menu order, which the caller must not change.
func (o *Order[S]) Menu() []S {
	if len(o.offered) == 0 {
		return []S{*new(S)}
	}

	return o.offered
}

// Offer takes the orders the source lists in, and those it also lists the other way.
//
// Parameters:
//   - offered: the orders, in menu order, which Offer copies.
//   - reversible: the offered orders the source also lists the other way, which Offer copies.
func (o *Order[S]) Offer(offered, reversible []S) {
	o.offered, o.reversible = slices.Clone(offered), slices.Clone(reversible)
}

// Offers reports whether the source lists in an order, such as the one a column title names.
//
// Parameters:
//   - sort: the order.
//
// Returns:
//   - bool: whether the source offers it.
func (o *Order[S]) Offers(sort S) bool {
	return slices.Contains(o.offered, sort)
}

// Reoffer takes other orders for a source whose listing shows, as [Order.Offer] does, and reports
// whether the order in use or its direction changed.
//
// Parameters:
//   - offered: the orders, in menu order, which are copied.
//   - reversible: the offered orders the source also lists the other way, which are copied.
//
// Returns:
//   - bool: whether the listing that shows is in another order than the one in use. The caller then
//     lists the source again.
func (o *Order[S]) Reoffer(offered, reversible []S) bool {
	inUse, reversed := o.InUse(), o.Reversed()

	o.Offer(offered, reversible)

	return o.InUse() != inUse || o.Reversed() != reversed
}

// Reversed reports whether the listing runs its order the other way: the order chosen was turned
// around, and the source lists the order in use the other way.
//
// Returns:
//   - bool: whether the listing runs the other way.
func (o *Order[S]) Reversed() bool {
	return o.reversed && slices.Contains(o.reversible, o.InUse())
}

// Set chooses an order run its own way, as a listing that leaves its favorites does, where
// choosing the order in use turns nothing around.
//
// Parameters:
//   - chosen: the order chosen.
func (o *Order[S]) Set(chosen S) {
	o.chosen, o.reversed = chosen, false
}
