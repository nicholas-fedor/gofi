// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"regexp"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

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
