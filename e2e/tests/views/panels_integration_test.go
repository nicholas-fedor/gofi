// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package views_test

import (
	"image/color"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/harness"
	"github.com/nicholas-fedor/gofi/e2e/suite"
)

// The focus test reads the top left corners of the sidebar and of the main panel beside it in the
// full layout.
const (
	// panelTopRow is the row of the panels' top borders, below the header.
	panelTopRow = 1
	// sidebarCornerCol is the column of the sidebar's top left corner.
	sidebarCornerCol = 0
	// mainCornerCol is the column of the main panel's top left corner, right of the sidebar.
	mainCornerCol = 24
)

// foregroundAt returns the foreground of a cell, failing the test when the cell is off screen.
//
// Parameters:
//   - t: the test.
//   - tui: the running gofi.
//   - x: the cell's column, from 0.
//   - y: the cell's row, from 0.
//
// Returns:
//   - color.Color: the foreground.
func foregroundAt(t *testing.T, tui *harness.TUI, x, y int) color.Color {
	t.Helper()

	cell, ok := tui.Term().Cell(x, y)
	require.True(t, ok, "cell %d,%d is on screen", x, y)

	return cell.Fg
}

// TestFindInList covers f on the Albums view:
//   - f opens the Search view scoped to the local albums, which finds Blue Lines and none of the
//     tracks on it.
//   - esc goes back to the albums.
//   - / then searches every source again.
func TestFindInList(t *testing.T) {
	t.Parallel()

	tui := suite.StartFull(t, "", nil)

	tui.Press("f")
	tui.WaitForFunc(t, "the find", suite.ContainsAll("gofi › Search", "Local · albums ▾"), suite.ScreenTimeout)

	tui.Type("blue")
	tui.WaitForFunc(t, "the local album",
		suite.ContainsAll("Local 1", "ALBUMS 1", "Blue Lines", "Massive Attack · 1991"), suite.ScreenTimeout)
	tui.Snapshot("find-albums")

	assert.NotContains(t, tui.Term().Text(), "TRACKS", "the find asks for albums alone")
	assert.NotContains(t, tui.Term().Text(), "Safe from Harm", "the album's tracks stay out")

	tui.Press("esc")
	tui.WaitForFunc(t, "the albums", suite.ContainsAll("gofi › Albums", "╭─ Albums 3 "), suite.ScreenTimeout)

	tui.Press("/")
	tui.WaitForFunc(t, "a search of every source", suite.ContainsAll("gofi › Search", "all sources ▾"), suite.ScreenTimeout)
}

// TestPanelFocus covers tab in the full layout:
//   - tab moves the focus from the Albums panel to the sidebar, whose border takes the focus color
//     the panel gives up.
//   - j, k, and enter on the sidebar open the Queue view with the sidebar still in focus.
//   - tab gives the focus back to the main panel.
func TestPanelFocus(t *testing.T) {
	t.Parallel()

	tui := suite.StartFull(t, "", nil)

	focused := foregroundAt(t, tui, mainCornerCol, panelTopRow)
	idle := foregroundAt(t, tui, sidebarCornerCol, panelTopRow)
	require.False(t, suite.SameColor(focused, idle), "the focused panel's border stands out")

	// sidebarFocused reports whether the sidebar has the focus colors and the main panel not.
	sidebarFocused := func([]string) bool {
		return suite.SameColor(foregroundAt(t, tui, sidebarCornerCol, panelTopRow), focused) &&
			suite.SameColor(foregroundAt(t, tui, mainCornerCol, panelTopRow), idle)
	}

	tui.Press("tab")
	tui.WaitForFunc(t, "the sidebar in focus", sidebarFocused, suite.ScreenTimeout)
	tui.Snapshot("sidebar-focus")

	// Past Tracks and Playlists to Radio, and then back to Queue.
	tui.Press("j", "j", "j", "j", "k", "enter")
	tui.WaitForFunc(t, "the Queue view", suite.ContainsAll("gofi › Queue", "╭─ Queue "), suite.ScreenTimeout)
	assert.True(t, sidebarFocused(nil), "the sidebar keeps the focus")

	tui.Press("tab")
	tui.WaitForFunc(t, "the main panel in focus", func([]string) bool {
		return suite.SameColor(foregroundAt(t, tui, mainCornerCol, panelTopRow), focused) &&
			suite.SameColor(foregroundAt(t, tui, sidebarCornerCol, panelTopRow), idle)
	}, suite.ScreenTimeout)
}
