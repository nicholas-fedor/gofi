// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package library_test

import (
	"context"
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

// nowPlayingRows is how many rows the Now playing panel of the full layout takes at the bottom of
// the screen.
const nowPlayingRows = 6

// TestServerPlaylists covers a music server's playlists in the Playlists view:
//   - 7 opens the view on gofi's own playlists.
//   - ] moves it to the fake Subsonic server, which lists its one playlist with its owner, track
//     count, and length.
//   - enter opens the playlist's detail with its songs.
//   - enter there plays the playlist from its first song, streamed from the server.
func TestServerPlaylists(t *testing.T) {
	t.Parallel()

	server := subsonictest.New(fixture.RemoteLibrary())
	t.Cleanup(server.Close)

	tui := suite.StartFull(t, suite.Passphrase, func(ctx context.Context, sb *harness.Sandbox) error {
		return setup.AddSubsonic(ctx, sb, "Navidrome", server, suite.Passphrase)
	})

	tui.Press(terminal.ViewPlaylists)
	tui.WaitForFunc(t, "gofi's own playlists", suite.ContainsAll("gofi › Playlists", "source gofi ▾"), suite.ScreenTimeout)

	tui.Press("]")
	tui.WaitForFunc(t, "the server's playlists",
		suite.ContainsAll("source Navidrome ▾", "Playlists 1", subsonictest.SubsonicPlaylistTitle, "Tracks", "14:11"), suite.ScreenTimeout)

	tui.Press("enter")
	tui.WaitForFunc(t, "the playlist's detail",
		suite.ContainsAll("gofi › Playlists › "+subsonictest.SubsonicPlaylistTitle, "3 tracks", "Paradise Circus", "Dawn Chorus"),
		suite.ScreenTimeout)

	tui.Press("enter")
	tui.WaitForFunc(t, "the playlist playing", func(screen []string) bool {
		return suite.ContainsAll("Queue 3", "● Navidrome")(screen) && suite.ElapsedAtLeast(time.Second, 10*time.Second)(screen)
	}, suite.ScreenTimeout)

	tui.Snapshot("server-playlist-playing")
}

// TestOwnPlaylistsWhileRunning covers gofi's own playlists made while gofi runs. Mezzanine plays,
// and the Playlists view is open on gofi's own lists, which are Favorites and Recently played
// alone:
//   - gofi playlist create and gofi playlist add --queue reach the running gofi over its socket.
//   - the view lists the new playlist after them at once, with the queue's three tracks.
//   - its detail lists the tracks with their source.
//   - enter on the second entry plays the playlist from it, with the third up next.
func TestOwnPlaylistsWhileRunning(t *testing.T) {
	t.Parallel()

	tui := suite.StartFull(t, "", nil)
	sb := tui.Term().Sandbox()

	suite.PlayAlbum(t, tui, "Mezzanine", "Angel")

	tui.Press(terminal.ViewPlaylists)
	tui.WaitForFunc(t, "gofi's built-in lists alone",
		suite.ContainsAll("source gofi ▾", "Playlists 2", "Favorites", "Recently played", "+ New playlist"), suite.ScreenTimeout)

	out, err := sb.Run(t.Context(), "", "playlist", "create", "Road Trip")
	require.NoError(t, err)
	assert.Equal(t, "Created Road Trip.\n", out)

	tui.WaitForFunc(t, "the new playlist", suite.ContainsAll("Playlists 3", "Road Trip"), suite.ScreenTimeout)

	out, err = sb.Run(t.Context(), "", "playlist", "add", "Road Trip", "--queue")
	require.NoError(t, err)
	assert.Contains(t, out, "Added 3 tracks to Road Trip.")

	tui.WaitForFunc(t, "the playlist's tracks counted", suite.ContainsAll("Road Trip", "gofi", "16:46"), suite.ScreenTimeout)

	tui.Press("j", "j", "enter")
	tui.WaitForFunc(t, "the playlist's entries",
		suite.ContainsAll("gofi › Playlists › Road Trip", "3 tracks", "Source", "Risingson", "Local"), suite.ScreenTimeout)

	tui.Press("j", "enter")
	tui.WaitForFunc(t, "the playlist playing from its second entry", func(screen []string) bool {
		player := strings.Join(screen[max(len(screen)-nowPlayingRows, 0):], "\n")

		return strings.Contains(player, "Risingson") && strings.Contains(player, "Teardrop") &&
			!strings.Contains(player, "Angel")
	}, suite.ScreenTimeout)
}
