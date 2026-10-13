// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"math"
	"regexp"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestScrolled covers the first visible row: it keeps the cursor in view, and it never leaves
// blank rows below the last row while the rows fill the view, as after the view grew.
func TestScrolled(t *testing.T) {
	t.Parallel()

	// tests lists each scroll position with the first row it gives.
	tests := []struct {
		// name names the case.
		name string
		// offset, cursor, visible and count are the arguments.
		offset, cursor, visible, count int
		// want is the first visible row.
		want int
	}{
		{name: "the cursor is in view", offset: 4, cursor: 6, visible: 5, count: 20, want: 4},
		{name: "the cursor is above", offset: 4, cursor: 2, visible: 5, count: 20, want: 2},
		{name: "the cursor is below", offset: 4, cursor: 12, visible: 5, count: 20, want: 8},
		{name: "the view grew past the end", offset: 13, cursor: 25, visible: 25, count: 26, want: 1},
		{name: "every row fits", offset: 8, cursor: 9, visible: 30, count: 26, want: 0},
		{name: "no rows fit", offset: 8, cursor: 9, visible: 0, count: 26, want: 0},
		{name: "no rows", offset: 3, cursor: 0, visible: 10, count: 0, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, scrolled(tt.offset, tt.cursor, tt.visible, tt.count))
		})
	}
}

// TestCardRows covers how many grid rows a count of cards fills.
func TestCardRows(t *testing.T) {
	t.Parallel()

	assert.Equal(t, 0, cardRows(0, 4))
	assert.Equal(t, 1, cardRows(4, 4))
	assert.Equal(t, 2, cardRows(5, 4))
	assert.Equal(t, 0, cardRows(5, 0), "a grid without columns has no rows")
	assert.Equal(t, math.MaxInt/4+1, cardRows(math.MaxInt, 4), "no bound stays without one")
}

// TestListsShowEveryRowAfterGrowing covers the Albums list and grid after the window shrank and
// grew again, through the mini layout too: each shows as many rows as fit, with no blank rows
// below its last row.
func TestListsShowEveryRowAfterGrowing(t *testing.T) {
	t.Parallel()

	m, _ := tabsModel(t, 80, 24, listingBrowser("local", 26, 26))
	pressAndLoad(t, m, keyCode(tea.KeyEnd))

	span := regexp.MustCompile(`\d+–\d+ of \d+`)

	// sizes lists the window sizes in turn, with the rows of the list each shows, or "" for the
	// mini layout, which shows no list.
	sizes := []struct {
		// width and height are the window size.
		width, height int
		// want is the footer's span of rows.
		want string
	}{
		{width: 120, height: 36, want: "2–26 of 26"},
		{width: 60, height: 12, want: ""},
		{width: 120, height: 36, want: "2–26 of 26"},
		{width: 80, height: 24, want: "14–26 of 26"},
		{width: 200, height: 50, want: "1–26 of 26"},
		{width: 80, height: 24, want: "14–26 of 26"},
		{width: 200, height: 50, want: "1–26 of 26"},
	}

	for _, size := range sizes {
		_, cmd := m.Update(tea.WindowSizeMsg{Width: size.width, Height: size.height})
		drain(t, m, cmd)

		assert.Equal(t, size.want, span.FindString(plainFrame(m)), "%dx%d", size.width, size.height)
	}

	pressAndLoad(t, m, keyRune('v'))
	require.True(t, m.view.shelf.grid.on)

	_, cmd := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	drain(t, m, cmd)
	_, cmd = m.Update(tea.WindowSizeMsg{Width: 200, Height: 50})
	drain(t, m, cmd)

	// The grid at 200x50 shows three of its four card rows, seven cards to a row, so the cursor on
	// the last card scrolls by one row, not to the cursor's own row.
	assert.Equal(t, "8–26 of 26", span.FindString(plainFrame(m)), "the grid that grew fills its rows")
}
