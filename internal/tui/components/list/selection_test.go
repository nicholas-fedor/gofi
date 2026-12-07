// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package list

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// TestSelectKeys covers picking rows with the keys:
//   - t picks the row under the cursor without moving it, and a second t drops it.
//   - shift and down move the cursor and pick from the anchor t set.
//   - shift and up from an unpicked list start the range at the row the cursor leaves.
//   - another key is left.
//   - esc drops every row, and is left while nothing is picked.
func TestSelectKeys(t *testing.T) {
	t.Parallel()

	var asked []int

	l := newList(50, 10, &asked)
	landAll(t, l, 1, l.Load(t.Context(), 1))

	l.Move(keymap.Down)
	l.SelectKey(keymap.Select)
	assert.Equal(t, 1, l.Cursor(), "t leaves the cursor on the row it picks")
	assert.Equal(t, []int{1}, l.Picked())

	l.SelectKey(keymap.SelectDown)
	l.SelectKey(keymap.SelectDown)
	assert.Equal(t, 3, l.Cursor())
	assert.Equal(t, []int{1, 2, 3}, l.Picked())
	assert.Equal(t, 3, l.Selection.Len())
	assert.True(t, l.Selection.Has(2))

	assert.False(t, l.SelectKey(keymap.Enter), "another key is left")
	assert.Equal(t, 3, l.Cursor())

	l.SelectKey(keymap.Select)
	assert.Equal(t, []int{1, 2}, l.Picked(), "a second t drops the row")

	assert.True(t, l.SelectKey(keymap.Esc))
	assert.False(t, l.SelectKey(keymap.Esc), "with nothing to drop esc is left")

	l.SelectKey(keymap.SelectUp)
	assert.Equal(t, []int{2, 3}, l.Picked(), "the range starts at the row the cursor left")
}

// TestSelectClicks covers picking rows with a click: ctrl picks or drops one row and moves the
// cursor to it, shift picks from the anchor, and a new listing drops what was picked.
func TestSelectClicks(t *testing.T) {
	t.Parallel()

	var asked []int

	l := newList(50, 10, &asked)
	landAll(t, l, 1, l.Load(t.Context(), 1))

	l.SelectAt(4)
	l.SelectAt(7)
	assert.Equal(t, 7, l.Cursor())
	assert.Equal(t, []int{4, 7}, l.Picked())

	l.ExtendTo(5)
	assert.Equal(t, []int{5, 6, 7}, l.Picked(), "the range runs from the last row ctrl picked")

	l.SelectAt(6)
	assert.Equal(t, []int{5, 7}, l.Picked(), "ctrl drops a picked row")

	l.Reset("a", 2, numbers(50, &asked), catalog.Paging{Rows: 0, Fill: true, Local: false})
	assert.Nil(t, l.Picked(), "a new listing picks nothing")

	l.SelectKey(keymap.Select)
	l.SelectAt(3)
	assert.Nil(t, l.Picked(), "a row that has not loaded is not picked")
}

// TestRowsMarkPicked covers the table rows of picked rows, which the table marks, while the rows
// around them and the rows still loading stay unmarked.
func TestRowsMarkPicked(t *testing.T) {
	t.Parallel()

	var asked []int

	l := newList(500, 10, &asked)
	_ = l.Load(t.Context(), 1)
	page := catalog.Page[int]{Items: rowsUpTo(100), Total: catalog.TotalUnknown}
	l.Land(&PageMsg[int]{Err: nil, Key: "a", Page: page, Index: 0, Gen: 1}, 1)

	l.Point(98)
	l.SelectKey(keymap.SelectDown)
	l.SelectKey(keymap.SelectDown)

	rows := l.Rows(97, 4, numberRow, &testEnds)

	picked := make([]bool, 0, len(rows))
	for _, row := range rows {
		picked = append(picked, row.Selected)
	}

	assert.Equal(t, []bool{false, true, true, false}, picked, "the row still loading is not marked")
}
