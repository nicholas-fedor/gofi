// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e_test

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/e2e/fake/subsonictest"
	"github.com/nicholas-fedor/gofi/e2e/fixture"
	"github.com/nicholas-fedor/gofi/e2e/harness"
	"github.com/nicholas-fedor/gofi/e2e/setup"
	"github.com/nicholas-fedor/gofi/e2e/suite"
	"github.com/nicholas-fedor/gofi/e2e/terminal"
)

// TestMain builds gofi with the null audio sink once and runs the tests. Then it removes the
// build.
func TestMain(m *testing.M) {
	os.Exit(suite.Main(m))
}

// TestAlbumsPanel covers the first screen at 80x24: the Albums panel lists every seeded album,
// newest first, with its artist and year.
func TestAlbumsPanel(t *testing.T) {
	t.Parallel()

	tui := suite.StartLibrary(t, 80, 24)
	tui.WaitForFunc(t, "the seeded albums", suite.ContainsAll("gofi › Albums", "Albums 3", "1–3 of 3"), suite.ScreenTimeout)

	screen := tui.Screen()

	assert.Contains(t, screen[5], "Mezzanine")
	assert.Contains(t, screen[5], "Massive Attack")
	assert.Contains(t, screen[5], "1998")
	assert.Contains(t, screen[6], "Blue Lines")
	assert.Contains(t, screen[7], "Homogenic")
	assert.Contains(t, screen[7], "Björk")
	assert.Contains(t, screen[20], "Nothing playing")
}

// TestSearchLocal covers the Search view: / opens it from the Albums tab, and typing a query
// lists the matching album and tracks in the Local group.
func TestSearchLocal(t *testing.T) {
	t.Parallel()

	tui := suite.StartLibrary(t, 80, 24)

	tui.Press("/")
	tui.WaitFor(t, "gofi › Search", suite.ScreenTimeout)
	tui.Type("mezz")
	tui.WaitForFunc(t, "the Local group",
		suite.ContainsAll("/ mezz", "Local 4", "ALBUMS 1", "TRACKS 3", "Teardrop"), suite.ScreenTimeout)

	tui.Press("esc", "esc")
	tui.WaitFor(t, "gofi › Albums", suite.ScreenTimeout)
}

// TestTabs covers that the number keys open each tab of the compact layout.
func TestTabs(t *testing.T) {
	t.Parallel()

	tui := suite.StartLibrary(t, 80, 24)

	// tabs lists each tab key with the breadcrumb it shows.
	tabs := []struct {
		key   string
		title string
	}{
		{key: terminal.ViewArtists, title: "Artists"},
		{key: terminal.ViewTracks, title: "Tracks"},
		{key: terminal.ViewQueue, title: "Queue"},
		{key: terminal.ViewRadio, title: "Radio"},
		{key: terminal.ViewSources, title: "Sources"},
		{key: terminal.ViewAlbums, title: "Albums"},
	}

	for _, tab := range tabs {
		tui.Press(tab.key)
		tui.WaitFor(t, "gofi › "+tab.title, suite.ScreenTimeout)
	}
}

// TestMiniPlayer covers playback through the null audio sink and the resize to the mini player:
//   - enter opens the album under the cursor, and enter again plays it from its first track.
//   - its position advances.
//   - at 37x12 the mini player shows the playing track with the rest of the album up next.
func TestMiniPlayer(t *testing.T) {
	t.Parallel()

	tui := suite.StartLibrary(t, 80, 24)

	tui.Press("enter")
	tui.WaitFor(t, "gofi › Albums › Mezzanine", suite.ScreenTimeout)
	tui.Press("enter")
	tui.WaitForFunc(t, "Angel playing", suite.ContainsAll("Angel", "Next", "Risingson", "0:01"), suite.ScreenTimeout)

	tui.Resize(37, 12)
	tui.WaitForFunc(t, "the mini player",
		suite.ContainsAll("UP NEXT", "1 Risingson", "2 Teardrop", "Angel · Massive Attack"), suite.ScreenTimeout)

	for _, row := range tui.Screen() {
		assert.LessOrEqual(t, len([]rune(row)), 37, "row %q fits the window", row)
	}

	tui.Resize(80, 24)
	tui.WaitFor(t, "gofi › Albums", suite.ScreenTimeout)
}

// TestQuit covers that q quits cleanly, leaving the alternate screen with a zero exit status.
func TestQuit(t *testing.T) {
	t.Parallel()

	tui := suite.StartLibrary(t, 80, 24)

	tui.Press("q")
	tui.WaitExit(t, suite.ScreenTimeout)

	assert.NotContains(t, tui.Text(), "gofi › Albums", "the TUI left the alternate screen")
}

// TestSubsonicSource covers a music server added headless:
//   - the search lists its matches beside the local ones.
//   - ] switches the Albums tab to it.
//   - the songs of the album opened there stream and play.
//   - the Now playing view names the playing song's format with the bitrate the server reports.
func TestSubsonicSource(t *testing.T) {
	t.Parallel()

	server := subsonictest.New(fixture.RemoteLibrary())
	t.Cleanup(server.Close)

	tui := harness.Start(t, harness.Options{
		Setup: func(ctx context.Context, sb *harness.Sandbox) error {
			err := setup.SeedLibrary(ctx, sb, fixture.DefaultLibrary())
			if err != nil {
				return err
			}

			return setup.AddSubsonic(ctx, sb, "Navidrome", server, suite.Passphrase)
		},
		Binary: suite.Binary, Passphrase: suite.Passphrase, Args: nil, Env: nil, Width: 80, Height: 24, Keep: false,
	})
	tui.WaitFor(t, "Mezzanine", suite.StartTimeout)

	tui.Press("/")
	tui.Type("massive")
	tui.WaitForFunc(t, "both groups", suite.ContainsAll("2 of 2 sources", "Local 8", "Navidrome 1"), suite.ScreenTimeout)

	tui.Press("esc", "esc", "]")
	tui.WaitForFunc(t, "the server's albums", suite.ContainsAll("Navidrome ▾", "Geogaddi", "Heligoland"), suite.ScreenTimeout)

	tui.Press("enter")
	tui.WaitFor(t, "gofi › Albums › Geogaddi", suite.ScreenTimeout)
	tui.Press("enter")
	tui.WaitForFunc(t, "a streamed song playing", suite.ContainsAll("Music Is Math", "Dawn Chorus", "0:01"), suite.ScreenTimeout)

	tui.Snapshot("subsonic-playing")

	tui.Press("o")
	tui.WaitForFunc(t, "the song's format", suite.ContainsAll("gofi › Now playing", "Format", "WAV · 64 kbps"), suite.ScreenTimeout)
}
