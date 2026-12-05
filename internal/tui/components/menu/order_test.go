// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package menu

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// TestOrder covers an order through a session:
//   - before any source offers it, the zero order lists, its own way, and the menu offers it alone.
//   - choosing another order lists in it, and choosing it again runs it the other way and back.
//   - an order the source lists one way only never turns around.
//   - a source without the order chosen lists in the zero order, and the chosen order comes back
//     with a source that offers it.
//   - Set chooses an order its own way, even the one in use.
func TestOrder(t *testing.T) {
	t.Parallel()

	order := NewOrder(catalog.TrackLength)
	assert.Equal(t, catalog.TrackArtist, order.InUse(), "no source offers the order chosen yet")
	assert.Equal(t, []catalog.TrackSort{catalog.TrackArtist}, order.Menu())
	assert.False(t, order.Offers(catalog.TrackArtist))

	order.Offer(catalog.TrackSorts(), []catalog.TrackSort{catalog.TrackTitle, catalog.TrackLength})
	assert.Equal(t, catalog.TrackLength, order.InUse())
	assert.Equal(t, catalog.TrackSorts(), order.Menu())
	assert.True(t, order.Offers(catalog.TrackAlbum))

	assert.True(t, order.Choose(catalog.TrackTitle), "another order")
	assert.False(t, order.Reversed())
	assert.True(t, order.Choose(catalog.TrackTitle), "the order in use turns around")
	assert.True(t, order.Reversed())
	assert.True(t, order.Choose(catalog.TrackTitle), "and back")
	assert.False(t, order.Reversed())

	assert.True(t, order.Choose(catalog.TrackAlbum))
	assert.False(t, order.Choose(catalog.TrackAlbum), "an order listed one way only stays")
	assert.False(t, order.Reversed())

	assert.True(t, order.Choose(catalog.TrackLength))
	assert.True(t, order.Choose(catalog.TrackLength))
	assert.True(t, order.Reversed())

	order.Offer(nil, nil)
	assert.Equal(t, catalog.TrackArtist, order.InUse(), "a source without the order lists in the zero order")
	assert.False(t, order.Reversed())

	order.Offer(catalog.TrackSorts(), catalog.TrackSorts())
	assert.Equal(t, catalog.TrackLength, order.InUse(), "the order chosen comes back")
	assert.True(t, order.Reversed())

	order.Set(catalog.TrackLength)
	assert.Equal(t, catalog.TrackLength, order.InUse())
	assert.False(t, order.Reversed(), "Set runs the order its own way")
}

// TestOrderFallsToFirst covers a source without the order chosen listing in the first order it
// offers, its default, as a playlist source does, and the source's own order never turning around
// when it is no reversible order.
func TestOrderFallsToFirst(t *testing.T) {
	t.Parallel()

	order := NewOrder(catalog.PlaylistSort(0))
	order.Offer([]catalog.PlaylistSort{catalog.PlaylistSourceOrder, catalog.PlaylistName}, []catalog.PlaylistSort{catalog.PlaylistName})
	assert.Equal(t, catalog.PlaylistSourceOrder, order.InUse(), "nothing chosen yet")
	assert.False(t, order.Choose(catalog.PlaylistSourceOrder), "the source's own order stays its own way")
	assert.True(t, order.Choose(catalog.PlaylistName))
	assert.True(t, order.Choose(catalog.PlaylistName))
	assert.True(t, order.Reversed())
}
