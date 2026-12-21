// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package list

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// TestMove covers the cursor:
//   - the list keys move it within the rows known and scroll to show it.
//   - a click points it at a row.
//   - a resize keeps it in view, and a list with no room keeps no scroll.
func TestMove(t *testing.T) {
	t.Parallel()

	var asked []int

	l := newList(250, 10, &asked)
	landAll(t, l, 1, l.Load(t.Context(), 1))

	l.Move("j")
	assert.Equal(t, 1, l.Cursor())

	for range 3 {
		l.Move("pgdown")
		landAll(t, l, 1, l.Load(t.Context(), 1))
	}

	assert.Equal(t, 31, l.Cursor())
	assert.Equal(t, paging.Position{Cursor: 31, Offset: 22, Free: false}, l.pos)
	assert.Equal(t, paging.Position{Cursor: 31, Offset: 27, Free: false}, l.Visible(5), "a smaller panel scrolls further")

	l.Point(25)
	assert.Equal(t, paging.Position{Cursor: 25, Offset: 22, Free: false}, l.pos, "a click keeps the rows that show")

	l.Resize(3)
	assert.Equal(t, paging.Position{Cursor: 25, Offset: 23, Free: false}, l.pos)

	l.Move("G")
	landAll(t, l, 1, l.Load(t.Context(), 1))
	assert.Equal(t, 249, l.Cursor())
	assert.Equal(t, []int{0, 200, 100}, asked, "the page under the cursor, then the one its reach touches")

	row, ok := l.Row(249)
	require.True(t, ok)
	assert.Equal(t, 249, row)

	l.Resize(0)
	assert.Equal(t, paging.Position{Cursor: 249, Offset: 0, Free: false}, l.pos, "a list with no room keeps no scroll")
}

// TestTrail covers the rows after a listing's last row, such as the row that creates a playlist.
// The cursor moves onto them once the end is known and stops at the last of them.
func TestTrail(t *testing.T) {
	t.Parallel()

	var asked []int

	l := newList(5, 10, &asked)
	l.Trail(1)
	landAll(t, l, 1, l.Load(t.Context(), 1))

	l.Move("G")
	assert.Equal(t, 5, l.Cursor(), "the cursor reaches the row after the last")

	l.Point(99)
	assert.Equal(t, 5, l.Cursor(), "and stops there")

	l.Trail(0)
	l.Move("G")
	assert.Equal(t, 4, l.Cursor(), "without it the cursor stops on the last row")
}

// TestFailureRow covers the row where a page failed while the total is unknown.
//
// The cursor moves onto it after the rows that loaded and stops there, and the list scrolls to show
// it. Once the listing starts over, the cursor moves through the rows that load again.
func TestFailureRow(t *testing.T) {
	t.Parallel()

	// failing lists numbers without a total and fails every page from row 500 on.
	failing := func(_ context.Context, offset, limit int) (catalog.Page[int], error) {
		if offset >= 500 {
			return catalog.Page[int]{Items: nil, Total: 0}, errPage
		}

		items := make([]int, 0, limit)
		for i := offset; i < offset+limit; i++ {
			items = append(items, i)
		}

		return catalog.Page[int]{Items: items, Total: catalog.TotalUnknown}, nil
	}

	l := New(func(page PageMsg[int]) tea.Msg { return testMsg{PageMsg: page} })
	l.Reset("a", 1, failing, catalog.Paging{Rows: 0, Local: false})
	l.Resize(13)
	landAll(t, l, 1, l.Load(t.Context(), 1))

	for range 5 {
		l.Move("G")
		landAll(t, l, 1, l.Load(t.Context(), 1))
	}

	require.ErrorIs(t, l.Err(), errPage)
	assert.Equal(t, 499, l.Cursor(), "G stops on the last row that loaded")

	l.Move("j")
	assert.Equal(t, paging.Position{Cursor: 500, Offset: 488, Free: false}, l.pos, "the cursor reaches the failure row")

	l.Move("j")
	assert.Equal(t, 500, l.Cursor(), "and stops there")

	_, ok := l.Row(500)
	assert.False(t, ok, "the failure row holds no row")

	l.Move("k")
	assert.Equal(t, paging.Position{Cursor: 499, Offset: 488, Free: false}, l.pos)

	l.Reset("a", 1, failing, catalog.Paging{Rows: 0, Local: false})
	landAll(t, l, 1, l.Load(t.Context(), 1))
	l.Move("G")
	assert.Equal(t, 99, l.Cursor(), "a listing that starts over reaches the rows that loaded")
}

// TestScrollTo covers the window a scrollbar scrolls to and the wheel.
//
// The cursor stays on its row out of view, the window stops at the listing's last rows, and a
// resize keeps it where it is. A key's move of the cursor brings the cursor back into view.
func TestScrollTo(t *testing.T) {
	t.Parallel()

	var asked []int

	l := newList(100, 10, &asked)
	landAll(t, l, 1, l.Load(t.Context(), 1))
	l.Point(3)

	l.ScrollTo(40, 10)
	assert.Equal(t, paging.Position{Cursor: 3, Offset: 40, Free: true}, l.Visible(10), "the cursor stays on its row")

	l.ScrollTo(500, 10)
	assert.Equal(t, 90, l.Visible(10).Offset, "the last window")

	l.Wheel(keymap.Up)
	assert.Equal(t, 87, l.Visible(10).Offset, "3 rows up")

	l.Resize(8)
	assert.Equal(t, 87, l.Visible(8).Offset, "a resize keeps the window")

	l.Move(keymap.Down)
	assert.Equal(t, paging.Position{Cursor: 4, Offset: 4, Free: false}, l.Visible(8), "the cursor shows again, on the first row")

	l.ScrollTo(-5, 8)
	assert.Equal(t, 0, l.Visible(8).Offset)
	assert.Equal(t, 4, l.Cursor())
}

// TestVisibleTrail covers a listing whose last row is followed by a trail row, such as a new
// playlist's. With the cursor on the trail row, the window shows it.
func TestVisibleTrail(t *testing.T) {
	t.Parallel()

	var asked []int

	l := newList(20, 10, &asked)
	l.Trail(1)
	landAll(t, l, 1, l.Load(t.Context(), 1))

	l.Move("G")
	require.Equal(t, 20, l.Cursor())
	assert.Equal(t, 11, l.Visible(10).Offset, "the trail row shows")
}

// TestExtent covers the rows a scrollbar counts. It counts the rows that loaded while more may
// follow, and the trail row too once the listing's end is known.
func TestExtent(t *testing.T) {
	t.Parallel()

	var asked []int

	l := newList(20, 10, &asked)
	l.Trail(1)
	assert.Equal(t, 0, l.Extent(), "nothing loaded")

	landAll(t, l, 1, l.Load(t.Context(), 1))
	assert.Equal(t, 21, l.Extent())
}
