// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package views_test

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/harness"
	"github.com/nicholas-fedor/gofi/e2e/suite"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
)

// Mouse test timing and texts.
const (
	// clickApart is longer than gofi's double-click time, so two clicks a test sends this far apart
	// never pair.
	clickApart = 500 * time.Millisecond
	// volumeStep is how far a step of the wheel turns the volume, in percent.
	volumeStep = 1
	// angelLength is the length of Angel, the first track of Mezzanine.
	angelLength = "6:19"
	// repeatFromNext is how far the repeat icon starts from the next track control. That is the
	// control's two cells and the two between them.
	repeatFromNext = 4
	// statusPoll is the pause between two runs of gofi status while a test waits for it to report
	// a mode.
	statusPoll = 100 * time.Millisecond
)

// TestMouse covers the mouse through the terminal on the full layout:
//   - a click on an album row selects it.
//   - a double-click opens it.
//   - a double-click on a track plays the album from it.
//   - a click on play/pause pauses it.
//   - a click on the sidebar's Queue opens the Queue view.
func TestMouse(t *testing.T) {
	t.Parallel()

	tui := suite.StartFull(t, "", nil)

	x, y := tui.Locate("Mezzanine")
	selected := suite.BackgroundAt(t, tui, x, y)

	x, y = tui.Locate("Blue Lines")
	require.NotEqual(t, selected, suite.BackgroundAt(t, tui, x, y), "the cursor starts on the first album")

	tui.Click(x, y)
	tui.WaitForFunc(t, "Blue Lines selected", func([]string) bool {
		return suite.BackgroundAt(t, tui, x, y) == selected
	}, suite.ScreenTimeout)

	time.Sleep(clickApart)
	tui.DoubleClick(x, y)
	tui.WaitForFunc(t, "the album detail",
		suite.ContainsAll("gofi › Albums › Blue Lines", "1  Safe from Harm", "2  Unfinished Sympathy"), suite.ScreenTimeout)

	x, y = tui.Locate("Unfinished Sympathy")
	tui.DoubleClick(x, y)
	tui.WaitForFunc(t, "Unfinished Sympathy playing",
		suite.ContainsAll("▶  2  Unfinished Sympathy", "Now playing", "0:01"), suite.ScreenTimeout)

	tui.ClickText("▐ ▌")
	tui.WaitFor(t, "│  ▶  │", suite.ScreenTimeout)

	tui.ClickText("≡ Queue")
	tui.WaitForFunc(t, "the queue", suite.ContainsAll("gofi › Queue", "Queue 2 tracks"), suite.ScreenTimeout)
}

// TestMouseWheelAndSeek covers the wheel over the volume turning it down a step, and a drag of the
// progress bar's knob to the middle of the bar seeking there.
func TestMouseWheelAndSeek(t *testing.T) {
	t.Parallel()

	tui := suite.StartFull(t, "", nil)
	suite.PlayMezzanine(t, tui)

	y := lastRow(t, tui.Term().Screen(), "%")
	x, _, ok := designtest.Locate([]string{tui.Term().Screen()[y]}, "♪ ")
	require.True(t, ok, "the volume shows on the player's middle row")

	_, after, _ := strings.Cut(tui.Term().Screen()[y], "♪ ")
	level, err := strconv.Atoi(strings.TrimSuffix(strings.Fields(after)[0], "%"))
	require.NoError(t, err)

	tui.WheelDown(x, y)
	tui.WaitFor(t, "♪ "+strconv.Itoa(level-volumeStep)+"%", suite.ScreenTimeout)

	row := lastRow(t, tui.Term().Screen(), angelLength)
	knob, _, ok := designtest.Locate([]string{tui.Term().Screen()[row]}, "●")
	require.True(t, ok, "the knob shows on the progress row")

	end, _, _ := designtest.Locate([]string{tui.Term().Screen()[row]}, angelLength)

	require.NoError(t, tui.Term().Drag(knob, row, (knob+end)/2, row))
	tui.WaitForFunc(t, "the seek to the middle of Angel", func(screen []string) bool {
		elapsed := strings.Fields(screen[row])

		return len(elapsed) > 1 && (strings.HasPrefix(elapsed[1], "3:") || strings.HasPrefix(elapsed[1], "2:5"))
	}, suite.ScreenTimeout)
}

// TestMouseModeIcons covers the player's shuffle and repeat icons through the terminal.
//
// A click on either cell of an icon works. Clicks turn shuffle on, and step repeat to all and then
// to one, which the icon shows as ↻1 and gofi status reports. The icons show as glyphs, since the
// terminal draws no pictures.
func TestMouseModeIcons(t *testing.T) {
	t.Parallel()

	tui := suite.StartFull(t, "", nil)
	suite.PlayMezzanine(t, tui)

	// The album detail's Shuffle button shows the shuffle glyph too, so the icons are found by the
	// skip controls beside them.
	x, y := tui.Locate("⇄   ▏◀")
	tui.Click(x+1, y)
	waitStatus(t, tui, "shuffle on")

	time.Sleep(clickApart)

	x, y = tui.Locate("▶▕  ↻")
	tui.Click(x+repeatFromNext, y)
	waitStatus(t, tui, "repeat all")

	time.Sleep(clickApart)
	tui.Click(x+repeatFromNext+1, y)
	tui.WaitFor(t, "▶▕  ↻1", suite.ScreenTimeout)
	waitStatus(t, tui, "repeat one")
}

// waitStatus waits for gofi status to report text, failing the test when it does not in time.
//
// Parameters:
//   - t: the test.
//   - tui: the running gofi.
//   - text: what the status must contain, such as "shuffle on".
func waitStatus(t *testing.T, tui *harness.TUI, text string) {
	t.Helper()

	deadline := time.Now().Add(suite.ScreenTimeout)

	for {
		status := suite.StatusOf(t, tui)
		if strings.Contains(status, text) {
			return
		}

		if time.Now().After(deadline) {
			require.Failf(t, "status does not report the mode", "%q in %q", text, status)
		}

		time.Sleep(statusPoll)
	}
}

// lastRow returns the lowest row of a screen that holds text, failing the test when none does.
//
// Parameters:
//   - t: the test.
//   - screen: the screen's rows.
//   - text: the text to find.
//
// Returns:
//   - int: the row, from 0.
func lastRow(t *testing.T, screen []string, text string) int {
	t.Helper()

	for row, line := range slices.Backward(screen) {
		if strings.Contains(line, text) {
			return row
		}
	}

	require.Failf(t, "text not on the screen", "%q", text)

	return 0
}
