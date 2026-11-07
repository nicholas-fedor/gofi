// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/subsonictest"
	"github.com/nicholas-fedor/gofi/e2e/fixture"
	"github.com/nicholas-fedor/gofi/e2e/harness"
	"github.com/nicholas-fedor/gofi/e2e/setup"
	"github.com/nicholas-fedor/gofi/e2e/terminal"
)

// Sizes of the full layout the view tests run at.
const (
	// fullWidth is the width of the 120x36 boards.
	fullWidth = 120
	// fullHeight is the height of the 120x36 boards.
	fullHeight = 36
)

// startFull starts gofi at the 120x36 board's size with the default library, after setup. Then
// it waits for its albums.
func startFull(t *testing.T, passphrase string, seed func(ctx context.Context, sb *harness.Sandbox) error) *harness.TUI {
	t.Helper()

	tui := harness.Start(t, harness.Options{
		Setup: func(ctx context.Context, sb *harness.Sandbox) error {
			err := setup.SeedLibrary(ctx, sb, fixture.DefaultLibrary())
			if err != nil || seed == nil {
				return err
			}

			return seed(ctx, sb)
		},
		Binary: binary, Passphrase: passphrase, Args: nil, Env: nil, Width: fullWidth, Height: fullHeight,
		Keep: false,
	})
	tui.WaitFor(t, "Mezzanine", startTimeout)

	return tui
}

// playMezzanine opens Mezzanine, the newest album, and plays it from its first track.
func playMezzanine(t *testing.T, tui *harness.TUI) {
	t.Helper()

	tui.Press("enter")
	tui.WaitFor(t, "gofi › Albums › Mezzanine", screenTimeout)
	tui.Press("enter")
	tui.WaitForFunc(t, "Angel playing", containsAll("Now playing", "Angel", "0:01"), screenTimeout)
}

// TestFullViewKeys covers the keys 1 to 7 that open each view of the full layout. It also covers
// ? and esc, which open and close the help overlay over the open view.
func TestFullViewKeys(t *testing.T) {
	t.Parallel()

	tui := startFull(t, "", nil)

	// views lists each view key with the breadcrumb and the panel title it shows.
	views := []struct {
		key   string
		crumb string
		panel string
	}{
		{key: terminal.ViewArtists, crumb: "gofi › Artists", panel: "╭─ Artists "},
		{key: terminal.ViewTracks, crumb: "gofi › Tracks", panel: "╭─ Tracks "},
		{key: terminal.ViewPlaylists, crumb: "gofi › Playlists", panel: "╭─ Playlists 2 "},
		{key: terminal.ViewQueue, crumb: "gofi › Queue", panel: "╭─ Queue "},
		{key: terminal.ViewRadio, crumb: "gofi › Radio", panel: "╭─ Radio "},
		{key: terminal.ViewSources, crumb: "gofi › Sources", panel: "╭─ Sources 1 configured"},
		{key: terminal.ViewAlbums, crumb: "gofi › Albums", panel: "╭─ Albums 3 "},
	}

	for _, view := range views {
		tui.Press(view.key)
		tui.WaitForFunc(t, view.crumb, containsAll(view.crumb, view.panel), screenTimeout)
	}

	tui.Press("?")
	tui.WaitForFunc(t, "the help overlay", containsAll("Keyboard shortcuts", "GLOBAL", "PLAYBACK", "esc close"),
		screenTimeout)

	tui.Press("esc")
	tui.WaitForFunc(t, "the help overlay closed", func(screen []string) bool {
		return !terminal.Contains(screen, "Keyboard shortcuts") && terminal.Contains(screen, "╭─ Albums 3 ")
	}, screenTimeout)
}

// TestQueueView covers the Queue view on a playing album:
//   - 4 opens it on the playing entry.
//   - J moves that entry down one place.
//   - c clears every entry but it.
func TestQueueView(t *testing.T) {
	t.Parallel()

	tui := startFull(t, "", nil)
	playMezzanine(t, tui)

	tui.Press(terminal.ViewQueue)
	tui.WaitForFunc(t, "the queue",
		containsAll("Queue 3 tracks", "▶  1  Angel", "   2  Risingson", "   3  Teardrop", "up next 2"), screenTimeout)

	tui.Press("J")
	tui.WaitForFunc(t, "Angel moved down", containsAll("   1  Risingson", "▶  2  Angel", "played 1"), screenTimeout)

	tui.Press("c")
	tui.WaitForFunc(t, "the queue cleared", containsAll("Queue 1 track ", "▶  1  Angel", "up next 0"), screenTimeout)

	assert.False(t, terminal.Contains(tui.Screen(), "Risingson"), "the cleared entries are gone")
}

// TestAlbumDetailView covers the album detail:
//   - enter opens the album under the cursor with its tracks.
//   - enter on the second track plays the album from it.
//   - esc goes back to the albums.
func TestAlbumDetailView(t *testing.T) {
	t.Parallel()

	tui := startFull(t, "", nil)

	tui.Press("enter")
	tui.WaitForFunc(t, "the album detail",
		containsAll("gofi › Albums › Mezzanine", "╭─ Mezzanine ─", "esc back", "1  Angel", "3  Teardrop", "3 tracks"),
		screenTimeout)

	tui.Press("j", "enter")
	tui.WaitForFunc(t, "Risingson playing", containsAll("▶  2  Risingson", "Next", "0:01"), screenTimeout)

	tui.Press("esc")
	tui.WaitForFunc(t, "the albums", containsAll("╭─ Albums 3 ", "▶ Mezzanine"), screenTimeout)
}

// TestRadioView covers the Radio view listing the station added with gofi radio add before
// start, and n doing nothing there rather than skipping the playing track. No station is
// played, so the test makes no network call.
func TestRadioView(t *testing.T) {
	t.Parallel()

	tui := startFull(t, "", func(ctx context.Context, sb *harness.Sandbox) error {
		_, err := sb.Run(ctx, "", "radio", "add", "FIP", "https://fip.example/stream.mp3")

		return err
	})
	playMezzanine(t, tui)

	tui.Press(terminal.ViewRadio)
	tui.WaitForFunc(t, "the station", containsAll("gofi › Radio", "Radio 1 station", "Station", "FIP"), screenTimeout)

	// Had n skipped the track, Risingson would play and no row would name Angel.
	tui.Press("n")
	tui.WaitForFunc(t, "Angel still playing", containsAll("FIP", "Angel", "0:04"), screenTimeout)
}

// TestSourcesView covers the Sources view listing the local files and a Subsonic server added
// before start. It also covers i on the server's card taking the server out of search, which the
// search then leaves out.
func TestSourcesView(t *testing.T) {
	t.Parallel()

	server := subsonictest.New(fixture.RemoteLibrary())
	t.Cleanup(server.Close)

	tui := startFull(t, passphrase, func(ctx context.Context, sb *harness.Sandbox) error {
		return setup.AddSubsonic(ctx, sb, "Navidrome", server, passphrase)
	})

	tui.Press(terminal.ViewSources)
	tui.WaitForFunc(t, "the source cards",
		containsAll("Sources 2 configured", "╭─ Local ─ files", "Navidrome ─ Subsonic", "in search"), screenTimeout)

	tui.Press("j", "i")
	tui.WaitFor(t, "not in search", screenTimeout)

	tui.Press("/")
	tui.Type("massive")
	tui.WaitForFunc(t, "the local matches alone", containsAll("1 of 1 source", "Local 8"), screenTimeout)
}

// Sizes of the long album the Tracks test pages through.
const (
	// longTracks is more tracks than one page of the Tracks view, which holds 100.
	longTracks = 120
	// longTrackLength keeps the long album small on disk while a track plays long enough to see.
	longTrackLength = 20 * time.Second
)

// longAlbum returns one album of 120 tracks from Song 001 on, more than a page of tracks.
func longAlbum() []fixture.Album {
	tracks := make([]fixture.Track, 0, longTracks)
	for i := range longTracks {
		tracks = append(tracks, fixture.Track{Title: fmt.Sprintf("Song %03d", i+1), Length: longTrackLength})
	}

	return []fixture.Album{{Title: "Long Player", Artist: "Test Artist", Tracks: tracks, Year: 2020}}
}

// progressRow returns the row of the Now playing panel's progress bar, which holds the position.
func progressRow(t *testing.T, screen []string) string {
	t.Helper()

	for _, row := range screen {
		if strings.Contains(row, "●─") {
			return row
		}
	}

	require.Failf(t, "no progress bar", "%s", strings.Join(screen, "\n"))

	return ""
}

// TestArtistsView covers the Artists view:
//   - 1 opens it on the local artists.
//   - down moves to Massive Attack, whose albums list by year, as the Albums tab lists one
//     artist's albums. Blue Lines from 1991 comes before Mezzanine from 1998.
//   - right moves into the albums and then into the tracks of Blue Lines.
//   - enter on the first track plays the album from it.
//   - A on the artist adds every album to the queue in the same order.
func TestArtistsView(t *testing.T) {
	t.Parallel()

	tui := startFull(t, "", nil)

	tui.Press(terminal.ViewArtists)
	tui.WaitForFunc(t, "the local artists",
		containsAll("gofi › Artists › Björk", "╭─ Artists 2 ", "Björk", "Massive Attack", "Hunter", "Jóga"),
		screenTimeout)

	tui.Press("down")
	tui.WaitForFunc(t, "Massive Attack's albums by year", func(screen []string) bool {
		return containsAll("gofi › Artists › Massive Attack", "Safe from Harm", "Unfinished Sympathy")(screen) &&
			inOrder("Blue Lines", "Mezzanine")(screen)
	}, screenTimeout)

	tui.Press("right", "right", "enter")
	tui.WaitForFunc(t, "Safe from Harm playing",
		containsAll("▶ 1  Safe from Harm", "Next", "Unfinished Sympathy", "0:01"), screenTimeout)

	tui.Press("left", "left", "A", terminal.ViewQueue)
	tui.WaitForFunc(t, "the artist's albums queued by year", containsAll(
		"Queue 7 tracks", "   3  Safe from Harm", "   4  Unfinished Sympathy", "   5  Angel", "   7  Teardrop",
	), screenTimeout)
}

// TestTracksView covers the Tracks view over more tracks than one page:
//   - 3 opens it on the first tracks.
//   - page down reaches the second page.
//   - the end key reaches the last track.
//   - enter plays it.
func TestTracksView(t *testing.T) {
	t.Parallel()

	tui := harness.Start(t, harness.Options{
		Setup: func(ctx context.Context, sb *harness.Sandbox) error {
			return setup.SeedLibrary(ctx, sb, longAlbum())
		},
		Binary: binary, Passphrase: "", Args: nil, Env: nil, Width: 80, Height: 24, Keep: false,
	})
	tui.WaitFor(t, "Long Player", startTimeout)

	tui.Press(terminal.ViewTracks)
	tui.WaitForFunc(t, "the first tracks", containsAll("gofi › Tracks", "Tracks 120", "Song 001", "1–13 of 120"),
		screenTimeout)

	for range 8 {
		tui.Press("pgdown")
	}

	tui.WaitForFunc(t, "the second page", containsAll("Song 105", "93–105 of 120"), screenTimeout)

	tui.Press("end")
	tui.WaitForFunc(t, "the last track", containsAll("Song 120", "108–120 of 120"), screenTimeout)

	tui.Press("enter")
	tui.WaitForFunc(t, "the last track playing", containsAll("▶ Song 120", "0:01"), screenTimeout)
}

// TestAlbumGridView covers the Albums grid:
//   - v shows the albums as cards.
//   - enter opens the album under the cursor and plays it.
//   - once paused, right moves the cursor to the next card without seeking. The album opened
//     from it leaves the position as it was.
func TestAlbumGridView(t *testing.T) {
	t.Parallel()

	tui := startFull(t, "", nil)

	// The list's header names the Length column, which the cards leave out.
	tui.Press("v")
	tui.WaitForFunc(t, "the album cards", func(screen []string) bool {
		return containsAll("╭────────────────╮", "Blue Lines", "Homogenic")(screen) && !terminal.Contains(screen, "Length")
	}, screenTimeout)

	tui.Press("enter")
	tui.WaitFor(t, "gofi › Albums › Mezzanine", screenTimeout)
	tui.Press("enter")
	tui.WaitForFunc(t, "Angel playing", containsAll("Angel", "0:01"), screenTimeout)

	tui.Press("space")
	tui.WaitFor(t, "│  ▶  │", screenTimeout)

	paused := progressRow(t, tui.Screen())

	tui.Press("esc")
	tui.WaitForFunc(t, "the cards again", func(screen []string) bool {
		return containsAll("▶ Mezzanine", "Homogenic")(screen) && !terminal.Contains(screen, "› Mezzanine")
	}, screenTimeout)

	tui.Press("right", "enter")
	tui.WaitForFunc(t, "Blue Lines", containsAll("gofi › Albums › Blue Lines", "Safe from Harm"), screenTimeout)

	assert.Equal(t, paused, progressRow(t, tui.Screen()), "right moved the cursor rather than seek")
}

// TestBrowseSourceKeys covers the source keys on the Artists and Tracks tabs:
//   - ] lists the next source in the Artists view, the server's artists from its artist index.
//     Its first artist's albums list beside them.
//   - [ lists the local artists again from the top.
//   - the source menu opened with ctrl+s on the Tracks tab lists every one of the server's
//     tracks once the server is chosen. It does so through the match-all search Navidrome
//     answers.
func TestBrowseSourceKeys(t *testing.T) {
	t.Parallel()

	server := subsonictest.New(fixture.RemoteLibrary())
	t.Cleanup(server.Close)

	tui := startFull(t, passphrase, func(ctx context.Context, sb *harness.Sandbox) error {
		return setup.AddSubsonic(ctx, sb, "Navidrome", server, passphrase)
	})

	tui.Press(terminal.ViewArtists)
	tui.WaitForFunc(t, "the local artists", containsAll("source Local ▾", "Björk"), screenTimeout)

	tui.Press("down", "]")
	tui.WaitForFunc(t, "the server's artists", func(screen []string) bool {
		return containsAll("source Navidrome ▾", "gofi › Artists › Boards of Canada", "Massive Attack", "Geogaddi")(
			screen,
		) && !terminal.Contains(screen, "Björk")
	}, screenTimeout)

	tui.Press("[")
	tui.WaitForFunc(t, "the local artists from the top", containsAll("gofi › Artists › Björk", "source Local ▾"),
		screenTimeout)

	tui.Press(terminal.ViewTracks)
	tui.WaitForFunc(t, "the local tracks", containsAll("Tracks 7", "source Local ▾"), screenTimeout)

	tui.Press("ctrl+s", "j", "enter")
	tui.WaitForFunc(t, "the server's tracks", func(screen []string) bool {
		return containsAll("source Navidrome ▾", "Music Is Math", "Dawn Chorus", "Paradise Circus")(screen) &&
			!terminal.Contains(screen, "Teardrop")
	}, screenTimeout)
}

// TestWideAlbumColumns covers the 200x50 layout over the seeded library:
//   - the Albums table adds the Genre and Added columns.
//   - each album's added time is counted from its files' changes. It ends where the panel's
//     values end.
//   - the playing track's format follows its source in the Now playing panel.
//
// The fixture files carry no genre, so the Genre cells stay blank.
func TestWideAlbumColumns(t *testing.T) {
	t.Parallel()

	tui := startLibrary(t, 200, 50)
	tui.WaitForFunc(t, "the genre and added columns", func(screen []string) bool {
		row := rowOf(screen, "Mezzanine")

		return containsAll("Genre", "Year", "Trk", "Length", "Added")(screen) && row >= 0 &&
			strings.Contains(screen[row], " ago │")
	}, screenTimeout)

	playMezzanine(t, tui)
	tui.WaitFor(t, "● Local  WAV · 8-bit · 8 kHz", screenTimeout)
}
