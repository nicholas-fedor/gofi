// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package paging

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// TestSelection covers picking rows as a desktop list does:
//   - nothing is picked in the zero value.
//   - a toggle picks a row, a second toggle drops it, and each sets the anchor.
//   - a range runs from the anchor in place of what was picked, either way.
//   - a range with nothing picked starts where it is told to.
//   - clearing drops every row.
func TestSelection(t *testing.T) {
	t.Parallel()

	var sel Selection[int]

	assert.Zero(t, sel.Len())
	assert.Nil(t, sel.Keys())
	assert.False(t, sel.Has(0))

	sel.Toggle(5)
	sel.Toggle(2)
	assert.Equal(t, []int{2, 5}, sel.Keys(), "the rows come in list order")

	sel.Toggle(5)
	assert.Equal(t, []int{2}, sel.Keys(), "a second toggle drops the row")

	sel.Range(9, 3, Places)
	assert.Equal(t, []int{3, 4, 5}, sel.Keys(), "the range runs from the row the last toggle dropped")

	sel.Range(9, 7, Places)
	assert.Equal(t, []int{5, 6, 7}, sel.Keys(), "a new range replaces the last one")
	assert.True(t, sel.Has(6))

	sel.Clear()
	assert.Zero(t, sel.Len())

	sel.Range(7, 9, Places)
	assert.Equal(t, []int{7, 8, 9}, sel.Keys(), "with nothing picked the range starts where told")
}

// TestSelectionKey covers the keys that pick rows. t picks the row under the cursor only where it
// can be picked, and shift and an arrow key pick from it as the cursor moves. esc drops every row,
// and is left while none is picked. Another key is left.
func TestSelectionKey(t *testing.T) {
	t.Parallel()

	var sel Selection[int]

	cursor, pickable := 3, true
	at := func() (int, bool) { return cursor, pickable }
	move := func(key string) int {
		if key == keymap.Down {
			cursor++
		} else {
			cursor--
		}

		return cursor
	}

	assert.True(t, sel.Key(keymap.Select, at, move, Places))
	assert.True(t, sel.Key(keymap.SelectDown, at, move, Places))
	assert.Equal(t, []int{3, 4}, sel.Keys())

	assert.True(t, sel.Key(keymap.SelectUp, at, move, Places))
	assert.True(t, sel.Key(keymap.SelectUp, at, move, Places))
	assert.Equal(t, []int{2, 3}, sel.Keys(), "the range runs from the anchor either way")

	assert.False(t, sel.Key(keymap.Enter, at, move, Places))
	assert.True(t, sel.Key(keymap.Esc, at, move, Places))
	assert.Zero(t, sel.Len())
	assert.False(t, sel.Key(keymap.Esc, at, move, Places))

	pickable = false
	assert.True(t, sel.Key(keymap.Select, at, move, Places))
	assert.Zero(t, sel.Len(), "a row that cannot be picked is not")
}

// TestSelectionMove covers picked rows whose places change. Each stays picked at its new place, and a
// range then runs from the anchor's. A row without a new place is dropped. An empty selection moves its
// anchor alone.
func TestSelectionMove(t *testing.T) {
	t.Parallel()

	up := func(key int) (int, bool) { return key - 1, key != 7 }

	var sel Selection[int]

	sel.Toggle(4)
	sel.Toggle(6)
	sel.Move(up)
	assert.Equal(t, []int{3, 5}, sel.Keys())

	sel.Range(0, 7, Places)
	assert.Equal(t, []int{5, 6, 7}, sel.Keys())

	sel.Move(up)
	assert.Equal(t, []int{4, 5}, sel.Keys())

	sel.Clear()
	sel.Move(up)
	assert.Zero(t, sel.Len())
}

// TestSelectionMoveAnchor covers a range whose anchor has no new place. The range then runs from the picked
// row that was next to the anchor, on whichever side the range was. With no picked row left, the next range
// starts where it is told to.
func TestSelectionMoveAnchor(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		// name names the case.
		name string
		// end is where the range from row 9 ends, and gone are the rows without a new place.
		end  int
		gone []int
		// to is where the next range ends, and want are the rows it picks.
		to   int
		want []int
	}{
		{name: "range above the anchor", end: 7, gone: []int{9}, to: 6, want: []int{6, 7, 8}},
		{name: "two rows gone", end: 6, gone: []int{8, 9}, to: 5, want: []int{5, 6, 7}},
		{name: "range below the anchor", end: 11, gone: []int{9}, to: 11, want: []int{9, 10, 11}},
		{name: "no row left", end: 9, gone: []int{9}, to: 4, want: []int{3, 4}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var sel Selection[int]

			sel.Range(9, tt.end, Places)
			sel.Move(func(key int) (int, bool) {
				if key > 9 {
					return key - len(tt.gone), true
				}

				return key, !slices.Contains(tt.gone, key)
			})

			sel.Range(3, tt.to, Places)
			assert.Equal(t, tt.want, sel.Keys())
		})
	}
}

// TestPlaces covers the run of places between two rows either way, with both included.
func TestPlaces(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []int{2, 3, 4}, Places(4, 2))
	assert.Equal(t, []int{5}, Places(5, 5))
}
