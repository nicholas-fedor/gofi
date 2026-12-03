// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package paging

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// TestSelection covers picking rows as a desktop list does:
//   - the zero value picks nothing.
//   - a toggle picks a row, a second toggle drops it, and each sets the anchor.
//   - a range runs from the anchor in place of what was picked, either way.
//   - a range with nothing picked starts where it is told to.
//   - clearing drops every row.
func TestSelection(t *testing.T) {
	t.Parallel()

	var sel Selection

	assert.Zero(t, sel.Len())
	assert.Nil(t, sel.Indices())
	assert.False(t, sel.Has(0))

	sel.Toggle(5)
	sel.Toggle(2)
	assert.Equal(t, []int{2, 5}, sel.Indices(), "the rows come in list order")

	sel.Toggle(5)
	assert.Equal(t, []int{2}, sel.Indices(), "a second toggle drops the row")

	sel.Range(9, 3)
	assert.Equal(t, []int{3, 4, 5}, sel.Indices(), "the range runs from the row the last toggle dropped")

	sel.Range(9, 7)
	assert.Equal(t, []int{5, 6, 7}, sel.Indices(), "a new range replaces the last one")
	assert.True(t, sel.Has(6))

	sel.Clear()
	assert.Zero(t, sel.Len())

	sel.Range(7, 9)
	assert.Equal(t, []int{7, 8, 9}, sel.Indices(), "with nothing picked the range starts where told")
}

// TestSelectionKey covers the keys that pick rows: t picks the row under the cursor only where it
// can be picked, shift and an arrow key pick from it as the cursor moves, esc drops every row and
// is left while none is picked, and another key is left.
func TestSelectionKey(t *testing.T) {
	t.Parallel()

	var sel Selection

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

	assert.True(t, sel.Key(keymap.Select, at, move))
	assert.True(t, sel.Key(keymap.SelectDown, at, move))
	assert.Equal(t, []int{3, 4}, sel.Indices())

	assert.True(t, sel.Key(keymap.SelectUp, at, move))
	assert.True(t, sel.Key(keymap.SelectUp, at, move))
	assert.Equal(t, []int{2, 3}, sel.Indices(), "the range runs from the anchor either way")

	assert.False(t, sel.Key(keymap.Enter, at, move))
	assert.True(t, sel.Key(keymap.Esc, at, move))
	assert.Zero(t, sel.Len())
	assert.False(t, sel.Key(keymap.Esc, at, move))

	pickable = false
	assert.True(t, sel.Key(keymap.Select, at, move))
	assert.Zero(t, sel.Len(), "a row that cannot be picked is not")
}
