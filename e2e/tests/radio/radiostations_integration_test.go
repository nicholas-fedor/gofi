// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package radio_test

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
	"github.com/nicholas-fedor/gofi/e2e/suite"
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

	tui := suite.StartFull(t, "", nil)

	tui.Press(terminal.ViewRadio)
	tui.WaitForFunc(t, "the empty list", suite.ContainsAll("gofi › Radio", "No stations yet"), suite.ScreenTimeout)

	tui.Press("n")
	tui.WaitForFunc(t, "the Add station dialog", suite.ContainsAll("╭─ Add station ─", "Genre (optional)",
		"Country (optional)"), suite.ScreenTimeout)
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
			strings.Contains(row, "US") && suite.ContainsAll("Radio 1 station")(screen)
	}, suite.ScreenTimeout)
	tui.Snapshot("radio-station-added")

	tui.Press("e")
	tui.WaitForFunc(t, "the Edit station dialog", suite.ContainsAll("╭─ Edit station ─", "Test FM▏", "Remove",
		"Save"), suite.ScreenTimeout)
	tui.Press("ctrl+u")
	tui.Type("Groove FM")
	tui.Press("tab", "tab", "tab", "tab", "tab", "tab", "tab", "enter")

	tui.WaitForFunc(t, "the station saved", func(screen []string) bool {
		return !terminal.Contains(screen, "╭─ Edit station ─") && strings.Contains(rowWith(screen, "Groove FM"), "Ambient") &&
			!terminal.Contains(screen, "Test FM")
	}, suite.ScreenTimeout)

	tui.Press("e")
	tui.WaitFor(t, "╭─ Edit station ─", suite.ScreenTimeout)
	tui.Press("tab", "tab", "tab", "tab", "tab", "enter")
	tui.WaitForFunc(t, "the remove dialog", suite.ContainsAll("Remove Groove FM", station.URL(), "Cancel"), suite.ScreenTimeout)
	tui.Snapshot("radio-station-remove")

	tui.Press("y")
	tui.WaitForFunc(t, "the station removed", func(screen []string) bool {
		return suite.ContainsAll("No stations yet")(screen) && !terminal.Contains(screen, "Groove FM")
	}, suite.ScreenTimeout)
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

	tui := suite.StartFull(t, "", func(ctx context.Context, sb *harness.Sandbox) error {
		err := os.WriteFile(filepath.Join(sb.Home, "stations.m3u"), []byte(playlist), 0o600)
		if err != nil {
			return err
		}

		return setup.AddStation(ctx, sb, "Groove Salad", station)
	})

	tui.Press(terminal.ViewRadio)
	tui.WaitForFunc(t, "the station", suite.ContainsAll("gofi › Radio", "Radio 1 station"), suite.ScreenTimeout)

	tui.Press("i")
	tui.WaitFor(t, "╭─ Import M3U/PLS ─", suite.ScreenTimeout)
	tui.Type("~/stations.m3u")
	tui.Press("enter")
	tui.WaitForFunc(t, "the playlist read", suite.ContainsAll("✓ 3 stations · 1 already added", "■ FIP",
		"■ KEXP 90.3", "□ Groove Salad"), suite.ScreenTimeout)
	tui.Snapshot("radio-import")

	tui.Press("space")
	tui.WaitFor(t, "□ FIP", suite.ScreenTimeout)
	tui.Press("enter")

	tui.WaitForFunc(t, "the station imported", func(screen []string) bool {
		return !terminal.Contains(screen, "╭─ Import M3U/PLS ─") && suite.ContainsAll("Radio 2 stations", "KEXP 90.3")(screen) &&
			!terminal.Contains(screen, "FIP")
	}, suite.ScreenTimeout)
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
		Binary: suite.Binary, Passphrase: "", Args: nil, Env: []string{e2eenv.RadioBrowserEnv + "=" + directory.URL()},
		Width: suite.FullWidth, Height: suite.FullHeight, Keep: false,
	})
	tui.WaitFor(t, "Mezzanine", suite.StartTimeout)

	tui.Press(terminal.ViewRadio)
	tui.WaitFor(t, "gofi › Radio", suite.ScreenTimeout)
	assert.Empty(t, directory.Requests(), "nothing reaches radio-browser before Browse opens")

	tui.Press("b")
	tui.WaitForFunc(t, "Browse", suite.ContainsAll("gofi › Radio › Browse", "Browse 4 stations", "SomaFM Groove Salad",
		"FIP", "Radio Paradise FLAC", "Arte Radio"), suite.ScreenTimeout)
	tui.Snapshot("radio-browse")

	tui.Press("/")
	tui.Type("groove")
	tui.WaitForFunc(t, "the search", func(screen []string) bool {
		return suite.ContainsAll("/ groove▏", "Browse 1 station", "SomaFM Groove Salad")(screen) &&
			!terminal.Contains(screen, "Radio Paradise FLAC")
	}, suite.ScreenTimeout)

	tui.Press("enter")
	tui.WaitForFunc(t, "the field left", suite.ContainsAll("/ groove ", "Browse 1 station"), suite.ScreenTimeout)
	assert.Zero(t, directory.Clicks(directorytest.GrooveSalad), "a search counts no play")

	tui.Press("enter")
	tui.WaitForFunc(t, "the live player", suite.ContainsAll("Bonobo - Kerala", liveBadge, "listening"), suite.ScreenTimeout)
	require.Eventually(t, func() bool { return directory.Clicks(directorytest.GrooveSalad) == 1 },
		suite.ScreenTimeout, clickPoll, "playing a station from Browse tells the directory")

	tui.Press("a")
	tui.WaitFor(t, "Added to stations", suite.ScreenTimeout)

	// The first esc clears the toast, and the second goes back to the Radio list.
	tui.Press("esc")
	tui.WaitForFunc(t, "the toast cleared", func(screen []string) bool {
		return !terminal.Contains(screen, "Added to stations")
	}, suite.ScreenTimeout)
	tui.Press("esc")
	tui.WaitForFunc(t, "the Radio list", func(screen []string) bool {
		return suite.ContainsAll("Radio 1 station", "▶ SomaFM Groove Salad")(screen) &&
			strings.Contains(rowWith(screen, "SomaFM Groove Salad"), "ambient")
	}, suite.ScreenTimeout)

	assert.Never(t, func() bool { return directory.Clicks(directorytest.GrooveSalad) > 1 }, time.Second, clickPoll,
		"adding a station that plays starts nothing")

	for _, req := range directory.Requests() {
		assert.True(t, strings.HasPrefix(req.UserAgent, "gofi/"), req.UserAgent)
	}
}
