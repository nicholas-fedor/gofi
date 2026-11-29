// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package views_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/e2e/suite"
	"github.com/nicholas-fedor/gofi/e2e/terminal"
)

// TestSidebarCountsFollowView covers the sidebar's count of the local files following the open
// view through the terminal. Local counts the seeded library's two artists in the Artists view,
// its three albums in the Albums view and its seven tracks in the Tracks view. Each is the count
// the view's panel title shows.
func TestSidebarCountsFollowView(t *testing.T) {
	t.Parallel()

	tui := suite.StartFull(t, "", nil)

	// views lists each view's key with its panel title and the count of the seeded library.
	views := []struct {
		key, panel, count string
	}{
		{key: terminal.ViewArtists, panel: "╭─ Artists 2 ", count: "2"},
		{key: terminal.ViewAlbums, panel: "╭─ Albums 3 ", count: "3"},
		{key: terminal.ViewTracks, panel: "╭─ Tracks 7 ", count: "7"},
		{key: terminal.ViewAlbums, panel: "╭─ Albums 3 ", count: "3"},
	}

	for _, view := range views {
		tui.Press(view.key)
		tui.WaitForFunc(t, view.panel+"with Local counting "+view.count, func(screen []string) bool {
			return terminal.Contains(screen, view.panel) && localCount(screen) == view.count
		}, suite.ScreenTimeout)
	}

	assert.Equal(t, "3", localCount(tui.Term().Screen()))
}

// localCount returns the count the sidebar shows beside Local, or "" when it shows none.
//
// Parameters:
//   - screen: the screen's rows.
//
// Returns:
//   - string: the count.
func localCount(screen []string) string {
	for _, line := range screen {
		_, after, found := strings.Cut(line, "● Local")
		if !found {
			continue
		}

		count, _, _ := strings.Cut(after, "│")

		return strings.TrimSpace(count)
	}

	return ""
}
