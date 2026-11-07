// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package list

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
)

// TestMove covers the cursor:
//   - the list keys move it within the rows known and scroll to show it.
//   - a click points it at a row.
//   - a resize keeps it in view.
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
	assert.Equal(t, paging.Position{Cursor: 31, Offset: 22}, l.Position())
	assert.Equal(t, paging.Position{Cursor: 31, Offset: 27}, l.Visible(5), "a smaller panel scrolls further")

	l.Point(25)
	assert.Equal(t, paging.Position{Cursor: 25, Offset: 22}, l.Position(), "a click keeps the rows that show")

	l.Resize(3)
	assert.Equal(t, paging.Position{Cursor: 25, Offset: 23}, l.Position())

	l.Move("G")
	landAll(t, l, 1, l.Load(t.Context(), 1))
	assert.Equal(t, 249, l.Cursor())
	assert.Equal(t, []int{0, 100, 200}, asked)

	row, ok := l.Row(249)
	require.True(t, ok)
	assert.Equal(t, 249, row)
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
