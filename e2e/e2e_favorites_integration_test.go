// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/terminal"
)

// TestFavoriteKey covers * on the track that plays. In the Now playing view, * marks it as a
// favorite. The toast says so, and the player marks it after its title. gofi favorite list holds
// it.
func TestFavoriteKey(t *testing.T) {
	t.Parallel()

	tui := startFull(t, "", nil)
	playMezzanine(t, tui)

	tui.Press("o")
	tui.WaitFor(t, "gofi › Now playing", screenTimeout)

	tui.Press("*")
	tui.WaitForFunc(t, "the favorite marked", containsAll("Added to favorites", "Angel · Massive Attack", "Angel *"),
		screenTimeout)

	out, err := tui.Sandbox().Run(t.Context(), "", "favorite", "list")
	require.NoError(t, err)
	assert.Contains(t, out, "Angel")
}

// TestRecentlyPlayed covers a track heard for 30 seconds, which counts as a play. Recently
// played, the second of gofi's own lists, lists it at its top. It shows the track from the local
// files, with when it started.
func TestRecentlyPlayed(t *testing.T) {
	t.Parallel()

	tui := startFull(t, "", nil)
	playMezzanine(t, tui)
	tui.WaitForFunc(t, "Angel heard for 30 seconds", elapsedAtLeast(31*time.Second, time.Minute), 45*time.Second)

	tui.Press(terminal.ViewPlaylists)
	tui.WaitForFunc(t, "a play counted", containsAll("Recently played", "gofi"), screenTimeout)

	tui.Press("j", "enter")
	tui.WaitForFunc(t, "Angel at the top of Recently played", func(screen []string) bool {
		if !containsAll("gofi › Playlists › Recently played", "1 play", "Played")(screen) {
			return false
		}

		for _, line := range screen {
			if strings.Contains(line, "♪  ") && !strings.Contains(line, "Tracks") {
				return strings.Contains(line, "Angel") && strings.Contains(line, "Local") &&
					(strings.Contains(line, "now") || strings.Contains(line, "min ago"))
			}
		}

		return false
	}, screenTimeout)
}

// TestAddToNewPlaylist covers P on a track of an album's detail:
//   - the Add to playlist menu opens on the row that creates a playlist.
//   - enter there opens the New playlist dialog.
//   - Create makes the playlist and adds the track to it. The toast says so, and gofi playlist
//     show lists the track.
func TestAddToNewPlaylist(t *testing.T) {
	t.Parallel()

	tui := startFull(t, "", nil)

	tui.Press("enter")
	tui.WaitFor(t, "gofi › Albums › Mezzanine", screenTimeout)

	tui.Press("P")
	tui.WaitForFunc(t, "the Add to playlist menu", containsAll("Add to playlist", "+ New playlist"), screenTimeout)

	tui.Press("enter")
	tui.WaitForFunc(t, "the New playlist dialog", containsAll("New playlist", "Name", "Create"), screenTimeout)

	tui.Type("Trip Hop")
	tui.Press("enter")
	tui.WaitForFunc(t, "the track added", containsAll("Added to Trip Hop", "Angel · Massive Attack"), screenTimeout)

	out, err := tui.Sandbox().Run(t.Context(), "", "playlist", "show", "Trip Hop")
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

	tui := startFull(t, "", nil)
	sb := tui.Sandbox()

	tui.Press(terminal.ViewPlaylists)
	tui.WaitForFunc(t, "gofi's own lists", containsAll("source gofi ▾", "Favorites", "+ New playlist"), screenTimeout)

	tui.Press("n")
	tui.WaitFor(t, "New playlist", screenTimeout)
	tui.Type("Road Trip")
	tui.Press("enter")
	tui.WaitForFunc(t, "the new playlist", containsAll("Playlists 3", "Road Trip"), screenTimeout)

	tui.Press("j", "j", "e")
	tui.WaitForFunc(t, "the Rename playlist dialog", containsAll("Rename playlist", "Road Trip", "Save"), screenTimeout)
	tui.Type(" 2026")
	tui.Press("enter")
	tui.WaitFor(t, "Road Trip 2026", screenTimeout)

	out, err := sb.Run(t.Context(), "", "playlist", "list")
	require.NoError(t, err)
	assert.Contains(t, out, "Road Trip 2026")

	tui.Press("x")
	tui.WaitForFunc(t, "the delete dialog", containsAll("Delete Road Trip 2026", "0 tracks", "Delete"), screenTimeout)
	tui.Press("y")
	tui.WaitForFunc(t, "the playlist gone", func(screen []string) bool {
		return containsAll("Playlists 2", "+ New playlist")(screen) && !containsAll("Road Trip 2026")(screen)
	}, screenTimeout)

	out, err = sb.Run(t.Context(), "", "playlist", "list")
	require.NoError(t, err)
	assert.NotContains(t, out, "Road Trip")
}
