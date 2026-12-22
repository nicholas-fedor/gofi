// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// titles returns the titles of tracks.
//
// Parameters:
//   - tracks: the tracks.
//
// Returns:
//   - []string: the titles, in order.
func titles(tracks []catalog.Track) []string {
	out := make([]string, 0, len(tracks))
	for _, track := range tracks {
		out = append(out, track.Title)
	}

	return out
}

// TestListSelect covers picking tracks of a detail:
//   - t picks the track under the cursor, and shift and down pick on from it.
//   - ctrl and a click pick or drop one, and shift and a click pick a range.
//   - esc and Unselect drop them all.
//   - a new listing starts with none picked.
func TestListSelect(t *testing.T) {
	t.Parallel()

	list := List{Rows: 20}
	list.Land(library.DetailTracks(), nil)

	list.Move(keymap.Down)
	assert.True(t, list.SelectKey(keymap.Select))
	assert.True(t, list.SelectKey(keymap.SelectDown))
	assert.Equal(t, []string{"Risingson", "Teardrop"}, titles(list.Picked()))
	assert.Equal(t, []int{1, 2}, list.PickedPlaces())
	assert.Equal(t, 2, list.Pos.Cursor)
	assert.False(t, list.SelectKey(keymap.Enter), "another key is left")

	list.SelectAt(5)
	assert.Equal(t, 3, list.Selection.Len())
	assert.True(t, list.Selection.Has(5))

	list.ExtendTo(7)
	assert.Equal(t, []int{5, 6, 7}, list.PickedPlaces(), "the range runs from the track ctrl picked")

	assert.True(t, list.SelectKey(keymap.Esc))
	assert.Nil(t, list.Picked())
	assert.False(t, list.SelectKey(keymap.Esc), "with none picked esc is left")

	list.SelectAt(3)
	list.Selection.Clear()
	assert.Zero(t, list.Selection.Len())

	list.SelectAt(4)
	list.Start(2)
	assert.Zero(t, list.Selection.Len(), "a new listing picks nothing")

	list.SelectAt(0)
	assert.Nil(t, list.Picked(), "nothing has loaded to pick")
}
