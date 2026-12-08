// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package views_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/subsonictest"
	"github.com/nicholas-fedor/gofi/e2e/fixture"
	"github.com/nicholas-fedor/gofi/e2e/harness"
	"github.com/nicholas-fedor/gofi/e2e/setup"
	"github.com/nicholas-fedor/gofi/e2e/suite"
	"github.com/nicholas-fedor/gofi/e2e/terminal"
)

// The sort menu's rows, as its box draws them at every size. Each order's name is padded to the
// longest, Recently added, between the box's borders.
const (
	// sortAdded is the menu row of the recently added order.
	sortAdded = "│ Recently added │"
	// sortName is the menu row of the name order.
	sortName = "│ Name           │"
	// sortArtist is the menu row of the artist order.
	sortArtist = "│ Artist         │"
	// sortYear is the menu row of the year order.
	sortYear = "│ Year           │"
	// sortPlays is the menu row of the most played order.
	sortPlays = "│ Most played    │"
	// sortRandom is the menu row of the random order.
	sortRandom = "│ Random         │"
	// sortGenre is the menu row of the genre order.
	sortGenre = "│ Genre          │"
	// sortTracks is the menu row of the track count order.
	sortTracks = "│ Tracks         │"
	// sortLength is the menu row of the length order.
	sortLength = "│ Length         │"
)

// rowOf returns the first screen row that holds text.
//
// Parameters:
//   - screen: the rows.
//   - text: the text to find.
//
// Returns:
//   - int: the row, or -1 when no row holds text.
func rowOf(screen []string, text string) int {
	return slices.IndexFunc(screen, func(row string) bool { return strings.Contains(row, text) })
}

// inOrder returns a screen condition that holds once every text shows, each on a row below the
// one before it. The albums of a listing show this way in its order.
//
// Parameters:
//   - texts: the texts, from the top.
//
// Returns:
//   - func(screen []string) bool: the condition.
func inOrder(texts ...string) func(screen []string) bool {
	return func(screen []string) bool {
		above := -1

		for _, text := range texts {
			row := rowOf(screen, text)
			if row <= above {
				return false
			}

			above = row
		}

		return true
	}
}

// TestLocalSortMenu covers the sort menu over the local files:
//   - ctrl+o lists the seven orders the index supports, and Most played by the plays gofi counts.
//   - esc closes it.
//   - choosing Name lists the albums again by title under the picker's new name.
func TestLocalSortMenu(t *testing.T) {
	t.Parallel()

	tui := suite.StartFull(t, "", nil)
	tui.WaitForFunc(t, "the newest album first", inOrder("Mezzanine", "Blue Lines", "Homogenic"), suite.ScreenTimeout)

	tui.Press("ctrl+o")
	tui.WaitForFunc(t, "the local orders", func(screen []string) bool {
		return inOrder(sortAdded, sortName, sortArtist, sortYear, sortPlays, sortGenre, sortTracks, sortLength)(screen) &&
			!terminal.Contains(screen, "Random")
	}, suite.ScreenTimeout)

	tui.Press("esc")
	tui.WaitForFunc(t, "the menu closed", func(screen []string) bool {
		return !terminal.Contains(screen, sortAdded) && terminal.Contains(screen, "sort Recently added ▾")
	}, suite.ScreenTimeout)

	tui.Press("ctrl+o")
	tui.WaitFor(t, sortName, suite.ScreenTimeout)
	tui.Press("j", "enter")
	tui.WaitForFunc(t, "the albums by name", func(screen []string) bool {
		return terminal.Contains(screen, "sort Name ▾") && !terminal.Contains(screen, sortName) &&
			inOrder("Blue Lines", "Homogenic", "Mezzanine")(screen)
	}, suite.ScreenTimeout)
}

// TestServerSortMenu covers the sort menu over a Subsonic server. ctrl+o lists the server's six
// orders and, once gofi has copied the server's albums, the three orders only a copy lists in.
// Choosing Year lists the server's albums again oldest first, in place of the newest first. The
// order comes from the copy gofi made of the server's albums, so the server is not asked for it.
func TestServerSortMenu(t *testing.T) {
	t.Parallel()

	// The server's newest album is its latest release. Sorting by year then reverses the listing.
	albums := fixture.RemoteLibrary()
	slices.Reverse(albums)

	server := subsonictest.New(albums)
	t.Cleanup(server.Close)

	tui := suite.StartFull(t, suite.Passphrase, func(ctx context.Context, sb *harness.Sandbox) error {
		return setup.AddSubsonic(ctx, sb, "Navidrome", server, suite.Passphrase)
	})

	tui.Press("]")
	tui.WaitForFunc(t, "the server's newest album first", func(screen []string) bool {
		return terminal.Contains(screen, "source Navidrome ▾") && inOrder("Heligoland", "Geogaddi")(screen)
	}, suite.ScreenTimeout)

	// A copy starts by asking the server of its library, then lists its albums.
	require.Eventually(t, func() bool {
		calls := server.Calls()
		asked := slices.Index(calls, "getScanStatus")

		return asked >= 0 && slices.Contains(calls[asked:], "getAlbumList2 newest")
	}, suite.ScreenTimeout, 10*time.Millisecond, "gofi copies the server's albums")

	tui.Press("ctrl+o")
	tui.WaitForFunc(t, "the server's orders and the copy's",
		suite.ContainsAll(
			sortAdded, sortName, sortArtist, sortYear, sortPlays, sortGenre, sortTracks, sortLength, sortRandom,
		), suite.ScreenTimeout)

	tui.Press("j", "j", "j", "enter")
	tui.WaitForFunc(t, "the albums by year", func(screen []string) bool {
		return terminal.Contains(screen, "sort Year ▾") && !terminal.Contains(screen, sortYear) &&
			inOrder("Geogaddi", "Heligoland")(screen)
	}, suite.ScreenTimeout)

	assert.NotContains(t, server.Calls(), "getAlbumList2 byYear", "the copy lists the albums by year")
}
