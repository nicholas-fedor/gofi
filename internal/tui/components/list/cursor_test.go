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
	assert.Equal(t, paging.Position{Cursor: 31, Offset: 22}, l.pos)
	assert.Equal(t, paging.Position{Cursor: 31, Offset: 27}, l.Visible(5), "a smaller panel scrolls further")

	l.Point(25)
	assert.Equal(t, paging.Position{Cursor: 25, Offset: 22}, l.pos, "a click keeps the rows that show")

	l.Resize(3)
	assert.Equal(t, paging.Position{Cursor: 25, Offset: 23}, l.pos)

	l.Move("G")
	landAll(t, l, 1, l.Load(t.Context(), 1))
	assert.Equal(t, 249, l.Cursor())
	assert.Equal(t, []int{0, 100, 200}, asked)

	row, ok := l.Row(249)
	require.True(t, ok)
	assert.Equal(t, 249, row)

	l.Resize(0)
	assert.Equal(t, paging.Position{Cursor: 249, Offset: 0}, l.pos, "a list with no room keeps no scroll")
}

// TestTrail covers the rows after a listing's last row, such as the row that creates a playlist.
// The cursor reaches them once the end is known and stops at the last of them.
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

// TestFailureRow covers the row where a page failed while the total is unknown. The cursor reaches
// it after the rows that loaded and stops there, and the list scrolls to show it. Once the listing
// starts over, the cursor reaches the rows that load again.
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
	l.Reset("a", 1, failing)
	l.Resize(13)
	landAll(t, l, 1, l.Load(t.Context(), 1))

	for range 5 {
		l.Move("G")
		landAll(t, l, 1, l.Load(t.Context(), 1))
	}

	require.ErrorIs(t, l.Err(), errPage)
	assert.Equal(t, 499, l.Cursor(), "G stops on the last row that loaded")

	l.Move("j")
	assert.Equal(t, paging.Position{Cursor: 500, Offset: 488}, l.pos, "the cursor reaches the failure row")

	l.Move("j")
	assert.Equal(t, 500, l.Cursor(), "and stops there")

	_, ok := l.Row(500)
	assert.False(t, ok, "the failure row holds no row")

	l.Move("k")
	assert.Equal(t, paging.Position{Cursor: 499, Offset: 488}, l.pos)

	l.Reset("a", 1, failing)
	landAll(t, l, 1, l.Load(t.Context(), 1))
	l.Move("G")
	assert.Equal(t, 99, l.Cursor(), "a listing that starts over reaches the rows that loaded")
}

// TestScrollTo covers the window a scrollbar asks for. The cursor moves with it, so it keeps its
// row on the screen, and the window stops at the listing's last rows.
func TestScrollTo(t *testing.T) {
	t.Parallel()

	var asked []int

	l := newList(100, 10, &asked)
	landAll(t, l, 1, l.Load(t.Context(), 1))
	l.Point(3)

	l.ScrollTo(40, 10)
	assert.Equal(t, 43, l.Cursor(), "the cursor keeps its row")
	assert.Equal(t, 40, l.Visible(10).Offset)

	l.ScrollTo(500, 10)
	assert.Equal(t, 90, l.Visible(10).Offset, "the last window")
	assert.Equal(t, 93, l.Cursor())

	l.ScrollTo(-5, 10)
	assert.Equal(t, 0, l.Visible(10).Offset)
	assert.Equal(t, 3, l.Cursor())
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

// TestExtent covers the rows a scrollbar counts: the rows that loaded while more may follow, and
// the trail row once the listing's end is known.
func TestExtent(t *testing.T) {
	t.Parallel()

	var asked []int

	l := newList(20, 10, &asked)
	l.Trail(1)
	assert.Equal(t, 0, l.Extent(), "nothing loaded")

	landAll(t, l, 1, l.Load(t.Context(), 1))
	assert.Equal(t, 21, l.Extent())
}
