// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/directorytest"
	"github.com/nicholas-fedor/gofi/e2e/fake/stationtest"
	"github.com/nicholas-fedor/gofi/e2e/fixture"
	"github.com/nicholas-fedor/gofi/e2e/harness"
	"github.com/nicholas-fedor/gofi/e2e/setup"
	"github.com/nicholas-fedor/gofi/e2e/terminal"
	"github.com/nicholas-fedor/gofi/internal/e2eenv"
)

// TestRadioStationDialogs covers the Radio view's dialogs on an empty list:
//   - n adds a station with its genre and country, which the list shows at once.
//   - e edits it.
//   - the Edit station dialog's Remove asks first and then removes it.
func TestRadioStationDialogs(t *testing.T) {
	t.Parallel()

	station := stationtest.New()
	t.Cleanup(station.Close)

	tui := startFull(t, "", nil)

	tui.Press(terminal.ViewRadio)
	tui.WaitForFunc(t, "the empty list", containsAll("gofi › Radio", "No stations yet"), screenTimeout)

	tui.Press("n")
	tui.WaitForFunc(t, "the Add station dialog", containsAll("╭─ Add station ─", "Genre (optional)",
		"Country (optional)"), screenTimeout)
	tui.Type("Test FM")
	tui.Press("tab")
	tui.Type(station.URL())
	tui.Press("tab")
	tui.Type("Ambient")
	tui.Press("tab")
	tui.Type("us")
	tui.Press("enter")

	tui.WaitForFunc(t, "the station added", func(screen []string) bool {
		row := rowWith(screen, "Test FM")

		return !terminal.Contains(screen, "╭─ Add station ─") && strings.Contains(row, "Ambient") &&
			strings.Contains(row, "US") && containsAll("Radio 1 station")(screen)
	}, screenTimeout)
	tui.Snapshot("radio-station-added")

	tui.Press("e")
	tui.WaitForFunc(t, "the Edit station dialog", containsAll("╭─ Edit station ─", "Test FM▏", "Remove",
		"Save"), screenTimeout)
	tui.Press("ctrl+u")
	tui.Type("Groove FM")
	tui.Press("tab", "tab", "tab", "tab", "tab", "tab", "enter")

	tui.WaitForFunc(t, "the station saved", func(screen []string) bool {
		return !terminal.Contains(screen, "╭─ Edit station ─") && strings.Contains(rowWith(screen, "Groove FM"), "Ambient") &&
			!terminal.Contains(screen, "Test FM")
	}, screenTimeout)

	tui.Press("e")
	tui.WaitFor(t, "╭─ Edit station ─", screenTimeout)
	tui.Press("tab", "tab", "tab", "tab", "enter")
	tui.WaitForFunc(t, "the remove dialog", containsAll("Remove Groove FM", station.URL(), "Cancel"), screenTimeout)
	tui.Snapshot("radio-station-remove")

	tui.Press("y")
	tui.WaitForFunc(t, "the station removed", func(screen []string) bool {
		return containsAll("No stations yet")(screen) && !terminal.Contains(screen, "Groove FM")
	}, screenTimeout)
}

// TestRadioImport covers importing an M3U playlist named under ~:
//   - the stations it holds are listed, with the one the Radio view lists already marked and
//     unchecked.
//   - one more is left unchecked.
//   - Import adds the one left checked.
func TestRadioImport(t *testing.T) {
	t.Parallel()

	station := stationtest.New()
	t.Cleanup(station.Close)

	playlist := "#EXTM3U\n" +
		"#EXTINF:-1,FIP\nhttps://icecast.radiofrance.fr/fip-hifi.aac\n" +
		"#EXTINF:-1,KEXP 90.3\nhttps://kexp.streamguys1.com/kexp160.aac\n" +
		"#EXTINF:-1,Groove Salad\n" + station.URL() + "\n"

	tui := startFull(t, "", func(ctx context.Context, sb *harness.Sandbox) error {
		err := os.WriteFile(filepath.Join(sb.Home, "stations.m3u"), []byte(playlist), 0o600)
		if err != nil {
			return err
		}

		return setup.AddStation(ctx, sb, "Groove Salad", station)
	})

	tui.Press(terminal.ViewRadio)
	tui.WaitForFunc(t, "the station", containsAll("gofi › Radio", "Radio 1 station"), screenTimeout)

	tui.Press("i")
	tui.WaitFor(t, "╭─ Import M3U/PLS ─", screenTimeout)
	tui.Type("~/stations.m3u")
	tui.Press("enter")
	tui.WaitForFunc(t, "the playlist read", containsAll("✓ 3 stations · 1 already added", "■ FIP",
		"■ KEXP 90.3", "□ Groove Salad"), screenTimeout)
	tui.Snapshot("radio-import")

	tui.Press("space")
	tui.WaitFor(t, "□ FIP", screenTimeout)
	tui.Press("enter")

	tui.WaitForFunc(t, "the station imported", func(screen []string) bool {
		return !terminal.Contains(screen, "╭─ Import M3U/PLS ─") && containsAll("Radio 2 stations", "KEXP 90.3")(screen) &&
			!terminal.Contains(screen, "FIP")
	}, screenTimeout)
}

// TestRadioBrowse covers Browse against a fake radio-browser.info:
//   - nothing reaches the directory before Browse opens.
//   - a search finds a station once typing pauses.
//   - enter plays it from its stream, which tells the directory once.
//   - a adds it to the stations, which tells the directory nothing more.
//   - the Radio list shows it once esc goes back.
func TestRadioBrowse(t *testing.T) {
	t.Parallel()

	station := stationtest.New()
	t.Cleanup(station.Close)

	listed := directorytest.Stations()
	listed[0].ResolvedURL = station.URL()

	directory := directorytest.New(t, listed)

	tui := harness.Start(t, harness.Options{
		Setup: func(ctx context.Context, sb *harness.Sandbox) error {
			return setup.SeedLibrary(ctx, sb, fixture.DefaultLibrary())
		},
		Binary: binary, Passphrase: "", Args: nil, Env: []string{e2eenv.RadioBrowserEnv + "=" + directory.URL()},
		Width: fullWidth, Height: fullHeight, Keep: false,
	})
	tui.WaitFor(t, "Mezzanine", startTimeout)

	tui.Press(terminal.ViewRadio)
	tui.WaitFor(t, "gofi › Radio", screenTimeout)
	assert.Empty(t, directory.Requests(), "nothing reaches radio-browser before Browse opens")

	tui.Press("b")
	tui.WaitForFunc(t, "Browse", containsAll("gofi › Radio › Browse", "Browse 4 stations", "SomaFM Groove Salad",
		"FIP", "Radio Paradise FLAC", "Arte Radio"), screenTimeout)
	tui.Snapshot("radio-browse")

	tui.Press("/")
	tui.Type("groove")
	tui.WaitForFunc(t, "the search", func(screen []string) bool {
		return containsAll("/ groove▏", "Browse 1 station", "SomaFM Groove Salad")(screen) &&
			!terminal.Contains(screen, "Radio Paradise FLAC")
	}, screenTimeout)

	tui.Press("enter")
	tui.WaitForFunc(t, "the field left", containsAll("/ groove ", "Browse 1 station"), screenTimeout)
	assert.Zero(t, directory.Clicks(directorytest.GrooveSalad), "a search counts no play")

	tui.Press("enter")
	tui.WaitForFunc(t, "the live player", containsAll("Bonobo - Kerala", liveBadge, "listening"), screenTimeout)
	require.Eventually(t, func() bool { return directory.Clicks(directorytest.GrooveSalad) == 1 },
		screenTimeout, clickPoll, "playing a station from Browse tells the directory")

	tui.Press("a")
	tui.WaitFor(t, "Added to stations", screenTimeout)

	// The first esc clears the toast, and the second goes back to the Radio list.
	tui.Press("esc")
	tui.WaitForFunc(t, "the toast cleared", func(screen []string) bool {
		return !terminal.Contains(screen, "Added to stations")
	}, screenTimeout)
	tui.Press("esc")
	tui.WaitForFunc(t, "the Radio list", func(screen []string) bool {
		return containsAll("Radio 1 station", "▶ SomaFM Groove Salad")(screen) &&
			strings.Contains(rowWith(screen, "SomaFM Groove Salad"), "ambient")
	}, screenTimeout)

	assert.Never(t, func() bool { return directory.Clicks(directorytest.GrooveSalad) > 1 }, time.Second, clickPoll,
		"adding a station that plays starts nothing")

	for _, req := range directory.Requests() {
		assert.True(t, strings.HasPrefix(req.UserAgent, "gofi/"), req.UserAgent)
	}
}
