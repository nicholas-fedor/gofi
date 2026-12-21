// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package radio_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/stationtest"
	"github.com/nicholas-fedor/gofi/e2e/harness"
	"github.com/nicholas-fedor/gofi/e2e/setup"
	"github.com/nicholas-fedor/gofi/e2e/suite"
	"github.com/nicholas-fedor/gofi/e2e/terminal"
)

// liveBadge is the LIVE badge's text, without the blank cells of its background.
const liveBadge = "● LIVE"

// TestRadioLive covers a station played from the Radio view whose stream says what it is. The
// live player shows:
//   - the title on air and the station.
//   - the LIVE badge in the accent, with the listening time.
//   - on the right, the station's description, internet radio as the source, and the stream's
//     format.
//
// The station's row and the NOW STREAMING block fill in with what the stream reported.
func TestRadioLive(t *testing.T) {
	t.Parallel()

	station := stationtest.New()
	t.Cleanup(station.Close)

	tui := suite.StartFull(t, "", func(ctx context.Context, sb *harness.Sandbox) error {
		return setup.AddStation(ctx, sb, "Groove Salad", station)
	})

	tui.Press(terminal.ViewRadio)
	tui.WaitForFunc(t, "the station", suite.ContainsAll("gofi › Radio", "Radio 1 station", "Groove Salad"), suite.ScreenTimeout)

	tui.Press("enter")
	tui.WaitForFunc(t, "the live player", suite.ContainsAll(
		"Bonobo - Kerala", liveBadge, "listening", "Ambient beats & grooves", "● Internet radio",
		"MP3 · 128 kbps · ICY",
	), suite.ScreenTimeout)

	tui.WaitForFunc(t, "the station's details", func(screen []string) bool {
		row := rowWith(screen, "▶ Groove Salad")

		return strings.Contains(row, "Ambient") && strings.Contains(row, "MP3") && strings.Contains(row, "128") &&
			strings.Contains(row, "✓ native")
	}, suite.ScreenTimeout)

	tui.WaitForFunc(t, "the NOW STREAMING block",
		suite.ContainsAll("NOW STREAMING", "Groove Salad · MP3 128 kbps · title updated"), suite.ScreenTimeout)

	tui.Snapshot("radio-live")

	screen := tui.Term().Screen()
	row := rowIndex(screen, liveBadge)
	require.GreaterOrEqual(t, row, 0)

	col := len([]rune(screen[row][:strings.Index(screen[row], liveBadge)]))

	badge, ok := tui.Term().Cell(col, row)
	require.True(t, ok)

	after, ok := tui.Term().Cell(col+len([]rune(liveBadge))+2, row)
	require.True(t, ok)

	assert.Equal(t, "●", badge.Text)
	assert.NotNil(t, badge.Bg, "the badge has a background of its own")
	assert.NotEqual(t, after.Bg, badge.Bg, "the badge stands out from the panel")
}

// TestRadioReconnects covers a station whose connection drops mid-frame and that refuses the
// first redial. The live player shows the reconnecting mark in place of the listening time
// while gofi redials. It keeps the title on air and plays on once the station answers again.
func TestRadioReconnects(t *testing.T) {
	t.Parallel()

	station := stationtest.New()
	t.Cleanup(station.Close)

	tui := suite.StartFull(t, "", func(ctx context.Context, sb *harness.Sandbox) error {
		return setup.AddStation(ctx, sb, "Groove Salad", station)
	})

	station.DropOnce(3*time.Second, 1)

	tui.Press(terminal.ViewRadio)
	tui.WaitForFunc(t, "the station", suite.ContainsAll("gofi › Radio", "Groove Salad"), suite.ScreenTimeout)

	tui.Press("enter")
	tui.WaitForFunc(t, "the live player", suite.ContainsAll("Bonobo - Kerala", liveBadge, "listening"), suite.ScreenTimeout)
	tui.WaitForFunc(t, "the reconnecting mark", suite.ContainsAll("Bonobo - Kerala", liveBadge, "◐ reconnecting"),
		suite.ScreenTimeout)
	tui.WaitForFunc(t, "the station back", func(screen []string) bool {
		return suite.ContainsAll("Bonobo - Kerala", liveBadge, "listening")(screen) && !terminal.Contains(screen, "reconnecting")
	}, suite.ScreenTimeout)

	assert.GreaterOrEqual(t, station.Connections(), 3, "the station dropped, refused and answered again")
}

// TestRadioPauseReconnects covers pausing and resuming a station. A pause hangs up on it, and
// resuming it connects again, so it plays what is on air rather than what gofi held on to.
func TestRadioPauseReconnects(t *testing.T) {
	t.Parallel()

	station := stationtest.New()
	t.Cleanup(station.Close)

	tui := suite.StartFull(t, "", func(ctx context.Context, sb *harness.Sandbox) error {
		return setup.AddStation(ctx, sb, "Groove Salad", station)
	})

	tui.Press(terminal.ViewRadio)
	tui.WaitForFunc(t, "the station", suite.ContainsAll("gofi › Radio", "Groove Salad"), suite.ScreenTimeout)

	tui.Press("enter")
	tui.WaitForFunc(t, "the live player", suite.ContainsAll("Bonobo - Kerala", liveBadge, "listening"), suite.ScreenTimeout)
	require.Equal(t, 1, station.Listeners())

	tui.Press("space")
	require.Eventually(t, func() bool { return station.Listeners() == 0 }, suite.ScreenTimeout, 10*time.Millisecond,
		"pausing hangs up on the station")
	assert.Equal(t, 1, station.Connections(), "a paused station is not dialed again")
	assert.True(t, terminal.Contains(tui.Term().Screen(), "Bonobo - Kerala"), "the title stays while paused")

	tui.Press("space")
	require.Eventually(t, func() bool { return station.Listeners() == 1 && station.Connections() == 2 },
		suite.ScreenTimeout, 10*time.Millisecond, "resuming connects again")
	tui.WaitForFunc(t, "the station back", suite.ContainsAll("Bonobo - Kerala", liveBadge, "listening"), suite.ScreenTimeout)
}

// rowWith returns the first screen row that holds text.
//
// Parameters:
//   - screen: the screen rows.
//   - text: the text.
//
// Returns:
//   - string: the row, or "" when no row holds text.
func rowWith(screen []string, text string) string {
	if i := rowIndex(screen, text); i >= 0 {
		return screen[i]
	}

	return ""
}

// rowIndex returns the index of the first screen row that holds text.
//
// Parameters:
//   - screen: the screen rows.
//   - text: the text.
//
// Returns:
//   - int: the row, or -1 when no row holds text.
func rowIndex(screen []string, text string) int {
	for i, line := range screen {
		if strings.Contains(line, text) {
			return i
		}
	}

	return -1
}
