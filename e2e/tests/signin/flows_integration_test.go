// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package signin_test

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/e2e/fake/stationtest"
	"github.com/nicholas-fedor/gofi/e2e/fake/subsonictest"
	"github.com/nicholas-fedor/gofi/e2e/fixture"
	"github.com/nicholas-fedor/gofi/e2e/harness"
	"github.com/nicholas-fedor/gofi/e2e/setup"
	"github.com/nicholas-fedor/gofi/e2e/suite"
	"github.com/nicholas-fedor/gofi/e2e/terminal"
)

// TestAddSubsonicDialog covers adding a Subsonic server through the Sources view's Add Navidrome
// / Subsonic dialog:
//   - n opens the add source menu under the panel's button.
//   - its Navidrome / Subsonic entry opens the dialog.
//   - Test logs in and names the server and its album count.
//   - Add source adds it.
//   - the new server joins the sidebar and the cards, and lists its albums.
//
// The password shows masked and never reaches the log. The secrets file opens at start, for the
// server added before it.
func TestAddSubsonicDialog(t *testing.T) {
	t.Parallel()

	first, second := subsonictest.New(fixture.RemoteLibrary()), subsonictest.New(fixture.RemoteLibrary())
	t.Cleanup(first.Close)
	t.Cleanup(second.Close)

	tui := suite.StartFull(t, suite.Passphrase, func(ctx context.Context, sb *harness.Sandbox) error {
		return setup.AddSubsonic(ctx, sb, "Navidrome", first, suite.Passphrase)
	})

	tui.Press(terminal.ViewSources)
	tui.WaitFor(t, "Sources 2 configured", suite.ScreenTimeout)

	tui.Press("n")
	tui.WaitForFunc(t, "the add source menu",
		suite.ContainsAll("│ Jellyfin             │", "│ Navidrome / Subsonic │", "│ Plex                 │"), suite.ScreenTimeout)
	tui.Snapshot("add-source-menu")

	tui.Press("j", "enter")
	tui.WaitForFunc(t, "the dialog", suite.ContainsAll("╭─ Add Navidrome / Subsonic ─", "Server URL", "Username"),
		suite.ScreenTimeout)
	assert.NotContains(t, tui.Term().Text(), "│ Plex                 │", "the menu closed as the dialog opened")

	tui.Type(second.URL())
	tui.Press("tab")
	tui.Type(second.User)
	tui.Press("tab")
	tui.Type(second.Password)
	tui.WaitFor(t, strings.Repeat("•", len(second.Password))+"▏", suite.ScreenTimeout)

	tui.Press("tab", "enter")
	tui.WaitFor(t, "✓ Connected · E2e 1.0 · 2 albums", suite.ScreenTimeout)
	tui.Snapshot("add-subsonic-tested")

	// From Test, past Use API key and Cancel, to Add source.
	tui.Press("tab", "tab", "tab", "enter")
	tui.WaitForFunc(t, "the new server", suite.ContainsAll("Sources 3 configured", "E2e ─ Subsonic", "● E2e"),
		suite.ScreenTimeout)

	assert.NotContains(t, tui.Term().Text(), "Add Navidrome / Subsonic", "the add closed the dialog")
	assert.NotContains(t, tui.Term().Text(), second.Password)

	tui.Press(terminal.ViewAlbums, "]")
	tui.WaitForFunc(t, "the new server's albums", suite.ContainsAll("E2e ▾", "Geogaddi", "Heligoland"), suite.ScreenTimeout)
	tui.Snapshot("add-subsonic-albums")

	assert.NotContains(t, tui.Term().Sandbox().Log(), second.Password, "the password never reaches the log")
}

// TestFirstRun covers the first run on an empty data directory:
//   - the Welcome dialog offers the music folder and counts its audio files.
//   - the Radio button adds a station through the Add station dialog.
//   - a click on the sidebar is dropped.
//   - a click on Light paints the screen.
//   - a click on Start keeps the folder and scans it. Then it lists its albums, with the
//     station in the Radio view.
func TestFirstRun(t *testing.T) {
	t.Parallel()

	station := stationtest.New()
	t.Cleanup(station.Close)

	tracks := 0
	for _, album := range fixture.DefaultLibrary() {
		tracks += len(album.Tracks)
	}

	tui := harness.Start(t, harness.Options{
		Setup: func(_ context.Context, sb *harness.Sandbox) error {
			return fixture.WriteLibrary(sb.Music, fixture.DefaultLibrary())
		},
		Binary: suite.Binary, Passphrase: "", Args: nil, Env: nil, Width: suite.FullWidth, Height: suite.FullHeight, Keep: false,
	})

	tui.WaitForFunc(t, "the Welcome dialog", suite.ContainsAll(
		"gofi › Welcome", "╭─ Welcome to gofi ─", "none yet", tui.Term().Sandbox().Music+"▏",
		strconv.Itoa(tracks)+" audio files found", "+ Jellyfin", "+ Navidrome", "Start ▸",
	), suite.StartTimeout)
	tui.Snapshot("first-run")

	tui.Press("tab", "tab", "tab", "tab", "tab", "enter")
	tui.WaitFor(t, "╭─ Add station ─", suite.ScreenTimeout)
	tui.Type("Test FM")
	tui.Press("enter")
	tui.Type(station.URL())
	tui.Press("enter")
	tui.WaitForFunc(t, "the Welcome dialog again", func(screen []string) bool {
		return terminal.Contains(screen, "Welcome to gofi") && !terminal.Contains(screen, "Add station")
	}, suite.ScreenTimeout)

	tui.ClickText("⚙ Settings")
	tui.ClickText("Light")
	tui.ClickText("Start ▸")
	tui.WaitForFunc(t, "the scanned albums", suite.ContainsAll("gofi › Albums", "Albums 3", "Mezzanine"), suite.StartTimeout)
	assert.NotContains(t, tui.Term().Text(), "gofi › Settings", "the click on the sidebar was dropped")

	tui.Press(terminal.ViewRadio)
	tui.WaitForFunc(t, "the station", suite.ContainsAll("Radio 1 station", "Test FM"), suite.ScreenTimeout)

	tui.Press(terminal.ViewSources)
	tui.WaitForFunc(t, "the kept folder", suite.ContainsAll("╭─ Local ─ files", tui.Term().Sandbox().Music), suite.ScreenTimeout)
}
