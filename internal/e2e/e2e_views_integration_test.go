// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/e2e"
)

// Sizes of the full layout the view tests run at.
const (
	// fullWidth is the width of the 120x36 boards.
	fullWidth = 120
	// fullHeight is the height of the 120x36 boards.
	fullHeight = 36
)

// startFull starts gofi at the 120x36 board's size with the default library, after setup, and
// waits for its albums.
func startFull(t *testing.T, passphrase string, setup func(ctx context.Context, sb *e2e.Sandbox) error) *e2e.TUI {
	t.Helper()

	tui := e2e.Start(t, e2e.Options{
		Setup: func(ctx context.Context, sb *e2e.Sandbox) error {
			err := e2e.SeedLibrary(ctx, sb, e2e.DefaultLibrary())
			if err != nil || setup == nil {
				return err
			}

			return setup(ctx, sb)
		},
		Binary: binary, Passphrase: passphrase, Args: nil, Env: nil, Width: fullWidth, Height: fullHeight,
		Keep: false,
	})
	tui.WaitFor(t, "Mezzanine", startTimeout)

	return tui
}

// playMezzanine opens Mezzanine, the newest album, and plays it from its first track.
func playMezzanine(t *testing.T, tui *e2e.TUI) {
	t.Helper()

	tui.Press("enter")
	tui.WaitFor(t, "gofi › Albums › Mezzanine", screenTimeout)
	tui.Press("enter")
	tui.WaitForFunc(t, "Angel playing", containsAll("Now playing", "Angel", "0:01"), screenTimeout)
}

// TestFullViewKeys covers the keys that open each view of the full layout, 1 to 6, and ? with
// esc, which open and close the help overlay over the open view.
func TestFullViewKeys(t *testing.T) {
	t.Parallel()

	tui := startFull(t, "", nil)

	// views lists each view key with the breadcrumb and the panel title it shows.
	views := []struct {
		key   string
		crumb string
		panel string
	}{
		{key: "1", crumb: "gofi › Artists", panel: "╭─ Artists "},
		{key: "3", crumb: "gofi › Tracks", panel: "╭─ Tracks "},
		{key: "4", crumb: "gofi › Queue", panel: "╭─ Queue "},
		{key: "5", crumb: "gofi › Radio", panel: "╭─ Radio "},
		{key: "6", crumb: "gofi › Sources", panel: "╭─ Sources 1 configured"},
		{key: "2", crumb: "gofi › Albums", panel: "╭─ Albums 3 "},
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
		return !e2e.Contains(screen, "Keyboard shortcuts") && e2e.Contains(screen, "╭─ Albums 3 ")
	}, screenTimeout)
}

// TestQueueView covers the Queue view on a playing album: 4 opens it on the playing entry, J
// moves that entry down one place, and c clears every entry but it.
func TestQueueView(t *testing.T) {
	t.Parallel()

	tui := startFull(t, "", nil)
	playMezzanine(t, tui)

	tui.Press("4")
	tui.WaitForFunc(t, "the queue",
		containsAll("Queue 3 tracks", "▶  1  Angel", "   2  Risingson", "   3  Teardrop", "up next 2"), screenTimeout)

	tui.Press("J")
	tui.WaitForFunc(t, "Angel moved down", containsAll("   1  Risingson", "▶  2  Angel", "played 1"), screenTimeout)

	tui.Press("c")
	tui.WaitForFunc(t, "the queue cleared", containsAll("Queue 1 track ", "▶  1  Angel", "up next 0"), screenTimeout)

	assert.False(t, e2e.Contains(tui.Screen(), "Risingson"), "the cleared entries are gone")
}

// TestAlbumDetailView covers the album detail: enter opens the album under the cursor with its
// tracks, enter on the second track plays the album from it, and esc goes back to the albums.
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

	tui := startFull(t, "", func(ctx context.Context, sb *e2e.Sandbox) error {
		_, err := sb.Run(ctx, "", "radio", "add", "FIP", "https://fip.example/stream.mp3")

		return err
	})
	playMezzanine(t, tui)

	tui.Press("5")
	tui.WaitForFunc(t, "the station", containsAll("gofi › Radio", "Radio 1 station", "Station", "FIP"), screenTimeout)

	// Had n skipped the track, Risingson would play and no row would name Angel.
	tui.Press("n")
	tui.WaitForFunc(t, "Angel still playing", containsAll("FIP", "Angel", "0:04"), screenTimeout)
}

// TestSourcesView covers the Sources view listing the local files and a Subsonic server added
// before start, and i on the server's card taking it out of search, which the search then
// leaves out.
func TestSourcesView(t *testing.T) {
	t.Parallel()

	server := e2e.NewSubsonic(e2e.RemoteLibrary())
	t.Cleanup(server.Close)

	tui := startFull(t, passphrase, func(ctx context.Context, sb *e2e.Sandbox) error {
		return e2e.AddSubsonic(ctx, sb, "Navidrome", server, passphrase)
	})

	tui.Press("6")
	tui.WaitForFunc(t, "the source cards",
		containsAll("Sources 2 configured", "╭─ Local ─ files", "Navidrome ─ Subsonic", "in search"), screenTimeout)

	tui.Press("j", "i")
	tui.WaitFor(t, "not in search", screenTimeout)

	tui.Press("/")
	tui.Type("massive")
	tui.WaitForFunc(t, "the local matches alone", containsAll("1 of 1 source", "Local 8"), screenTimeout)
}
