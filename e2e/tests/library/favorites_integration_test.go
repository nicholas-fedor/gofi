// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package library_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/suite"
	"github.com/nicholas-fedor/gofi/e2e/terminal"
)

// TestFavoriteKey covers * on the track that plays. In the Now playing view, * marks it as a
// favorite, which the toast says, the player shows after its title, and gofi favorite list lists.
func TestFavoriteKey(t *testing.T) {
	t.Parallel()

	tui := suite.StartFull(t, "", nil)
	suite.PlayAlbum(t, tui, "Mezzanine", "Angel")

	tui.Press("o")
	tui.WaitFor(t, "gofi › Now playing", suite.ScreenTimeout)

	tui.Press("*")
	tui.WaitForFunc(t, "the favorite marked", suite.ContainsAll("Added to favorites", "Angel · Massive Attack", "Angel *"),
		suite.ScreenTimeout)

	out, err := tui.Term().Sandbox().Run(t.Context(), "", "favorite", "list")
	require.NoError(t, err)
	assert.Contains(t, out, "Angel")
}

// TestRecentlyPlayed covers a track heard for 30 seconds, which counts as a play. Recently played,
// the second of gofi's own lists, lists it at its top. It shows the track from the local files,
// with when it started.
func TestRecentlyPlayed(t *testing.T) {
	t.Parallel()

	tui := suite.StartFull(t, "", nil)
	suite.PlayAlbum(t, tui, "Mezzanine", "Angel")
	tui.WaitForFunc(t, "Angel heard for 30 seconds", suite.ElapsedAtLeast(31*time.Second, time.Minute), 45*time.Second)

	tui.Press(terminal.ViewPlaylists)
	tui.WaitForFunc(t, "gofi's own lists", suite.ContainsAll("Playlists 2", "Recently played", "+ New playlist"), suite.ScreenTimeout)

	tui.Press("j", "enter")
	tui.WaitForFunc(t, "Angel at the top of Recently played", func(screen []string) bool {
		if !suite.ContainsAll("gofi › Playlists › Recently played", "1 play", "Played")(screen) {
			return false
		}

		for _, line := range screen {
			if strings.Contains(line, "♪  ") && !strings.Contains(line, "Tracks") {
				return strings.Contains(line, "Angel") && strings.Contains(line, "Local") &&
					(strings.Contains(line, "now") || strings.Contains(line, "min ago"))
			}
		}

		return false
	}, suite.ScreenTimeout)
}

// TestAddToNewPlaylist covers P on a track of an album's detail:
//   - the Add to playlist menu opens on the row that creates a playlist.
//   - enter there opens the New playlist dialog.
//   - Create makes the playlist and adds the track to it. The toast says so, and gofi playlist show
//     lists the track.
func TestAddToNewPlaylist(t *testing.T) {
	t.Parallel()

	tui := suite.StartFull(t, "", nil)

	suite.OpenAlbum(t, tui, "Mezzanine", "Angel")

	tui.Press("P")
	tui.WaitForFunc(t, "the Add to playlist menu", suite.ContainsAll("Add to playlist", "+ New playlist"), suite.ScreenTimeout)

	tui.Press("enter")
	tui.WaitForFunc(t, "the New playlist dialog", suite.ContainsAll("New playlist", "Name", "Create"), suite.ScreenTimeout)

	tui.Type("Trip Hop")
	tui.Press("enter")
	tui.WaitForFunc(t, "the track added", suite.ContainsAll("Added to Trip Hop", "Angel · Massive Attack"), suite.ScreenTimeout)

	out, err := tui.Term().Sandbox().Run(t.Context(), "", "playlist", "show", "Trip Hop")
	require.NoError(t, err)
	assert.Contains(t, out, "Angel")
}

// TestRenameDeletePlaylist covers editing gofi's own playlists in the Playlists view:
//   - n creates one through the New playlist dialog.
//   - e renames it through the Rename playlist dialog.
//   - x deletes it once y confirms.
//
// gofi playlist list follows each of these.
func TestRenameDeletePlaylist(t *testing.T) {
	t.Parallel()

	tui := suite.StartFull(t, "", nil)
	sb := tui.Term().Sandbox()

	tui.Press(terminal.ViewPlaylists)
	tui.WaitForFunc(t, "gofi's own lists", suite.ContainsAll("source gofi ▾", "Favorites", "+ New playlist"), suite.ScreenTimeout)

	tui.Press("n")
	tui.WaitForFunc(t, "the New playlist dialog", suite.ContainsAll("New playlist", "Name", "Create"), suite.ScreenTimeout)
	tui.Type("Road Trip")
	tui.Press("enter")
	tui.WaitForFunc(t, "the new playlist", suite.ContainsAll("Playlists 3", "Road Trip"), suite.ScreenTimeout)

	tui.Press("j", "j", "e")
	tui.WaitForFunc(t, "the Rename playlist dialog", suite.ContainsAll("Rename playlist", "Road Trip", "Save"), suite.ScreenTimeout)
	tui.Type(" 2026")
	tui.Press("enter")
	// The dialog's field shows the new name too. The wait ends only once the dialog is gone.
	tui.WaitForFunc(t, "the renamed playlist", func(screen []string) bool {
		return terminal.Contains(screen, "Road Trip 2026") && !terminal.Contains(screen, "Rename playlist")
	}, suite.ScreenTimeout)

	out, err := sb.Run(t.Context(), "", "playlist", "list")
	require.NoError(t, err)
	assert.Contains(t, out, "Road Trip 2026")

	tui.Press("x")
	tui.WaitForFunc(t, "the delete dialog", suite.ContainsAll("Delete Road Trip 2026", "0 tracks", "Delete"), suite.ScreenTimeout)
	tui.Press("y")
	tui.WaitForFunc(t, "the playlist gone", func(screen []string) bool {
		return suite.ContainsAll("Playlists 2", "+ New playlist")(screen) && !suite.ContainsAll("Road Trip 2026")(screen)
	}, suite.ScreenTimeout)

	out, err = sb.Run(t.Context(), "", "playlist", "list")
	require.NoError(t, err)
	assert.NotContains(t, out, "Road Trip")
}
