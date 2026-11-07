// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e_test

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/harness"
	"github.com/nicholas-fedor/gofi/e2e/terminal"
)

// Mouse test timing and texts.
const (
	// clickApart is longer than gofi's double-click time, so two clicks a test sends this far
	// apart never pair.
	clickApart = 500 * time.Millisecond
	// volumeStep is how far a step of the wheel turns the volume, in percent.
	volumeStep = 5
	// angelLength is the length of Angel, the first track of Mezzanine, as the player shows it.
	angelLength = "6:19"
	// repeatFromNext is how far the repeat icon starts from the next track control: the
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

	tui := startFull(t, "", nil)

	x, y := tui.Locate("Mezzanine")
	selected := backgroundAt(t, tui, x, y)

	x, y = tui.Locate("Blue Lines")
	require.NotEqual(t, selected, backgroundAt(t, tui, x, y), "the cursor starts on the first album")

	tui.Click(x, y)
	tui.WaitForFunc(t, "Blue Lines selected", func([]string) bool {
		return backgroundAt(t, tui, x, y) == selected
	}, screenTimeout)

	time.Sleep(clickApart)
	tui.DoubleClick(x, y)
	tui.WaitForFunc(t, "the album detail",
		containsAll("gofi › Albums › Blue Lines", "1  Safe from Harm", "2  Unfinished Sympathy"), screenTimeout)

	x, y = tui.Locate("Unfinished Sympathy")
	tui.DoubleClick(x, y)
	tui.WaitForFunc(t, "Unfinished Sympathy playing",
		containsAll("▶  2  Unfinished Sympathy", "Now playing", "0:01"), screenTimeout)

	tui.ClickText("▐ ▌")
	tui.WaitFor(t, "│  ▶  │", screenTimeout)

	tui.ClickText("≡ Queue")
	tui.WaitForFunc(t, "the queue", containsAll("gofi › Queue", "Queue 2 tracks"), screenTimeout)
}

// TestMouseWheelAndSeek covers the wheel and the progress bar through the terminal: the wheel
// over the volume turns it down a step, and a drag of the bar's knob to the middle of the bar
// seeks there.
func TestMouseWheelAndSeek(t *testing.T) {
	t.Parallel()

	tui := startFull(t, "", nil)
	playMezzanine(t, tui)

	y := lastRow(t, tui.Screen(), "%")
	x, _, ok := terminal.Locate([]string{tui.Screen()[y]}, "♪ ")
	require.True(t, ok, "the volume shows on the player's middle row")

	_, after, _ := strings.Cut(tui.Screen()[y], "♪ ")
	level, err := strconv.Atoi(strings.TrimSuffix(strings.Fields(after)[0], "%"))
	require.NoError(t, err)

	tui.WheelDown(x, y)
	tui.WaitFor(t, "♪ "+strconv.Itoa(level-volumeStep)+"%", screenTimeout)

	row := lastRow(t, tui.Screen(), angelLength)
	knob, _, ok := terminal.Locate([]string{tui.Screen()[row]}, "●")
	require.True(t, ok, "the knob shows on the progress row")

	end, _, _ := terminal.Locate([]string{tui.Screen()[row]}, angelLength)

	require.NoError(t, tui.Term().Drag(knob, row, (knob+end)/2, row))
	tui.WaitForFunc(t, "the seek to the middle of Angel", func(screen []string) bool {
		elapsed := strings.Fields(screen[row])

		return len(elapsed) > 1 && (strings.HasPrefix(elapsed[1], "3:") || strings.HasPrefix(elapsed[1], "2:5"))
	}, screenTimeout)
}

// TestMouseModeIcons covers the player's shuffle and repeat icons through the terminal. A click
// on either cell of an icon works. Clicks turn shuffle on and step repeat to all and then to one,
// which the icon shows as ↻1. gofi status reports each mode. The terminal draws no pictures, so
// the icons show their glyphs.
func TestMouseModeIcons(t *testing.T) {
	t.Parallel()

	tui := startFull(t, "", nil)
	playMezzanine(t, tui)

	// The album detail's Shuffle button shows the shuffle glyph too, so the icons are found by
	// the skip controls beside them.
	x, y := tui.Locate("⇄   ▏◀")
	tui.Click(x+1, y)
	waitStatus(t, tui, "shuffle on")

	time.Sleep(clickApart)

	x, y = tui.Locate("▶▕  ↻")
	tui.Click(x+repeatFromNext, y)
	waitStatus(t, tui, "repeat all")

	time.Sleep(clickApart)
	tui.Click(x+repeatFromNext+1, y)
	tui.WaitFor(t, "▶▕  ↻1", screenTimeout)
	waitStatus(t, tui, "repeat one")
}

// waitStatus waits for gofi status to report text, failing the test when it does not in time.
//
// Parameters:
//   - t: the test.
//   - tui: the running gofi.
//   - text: what the status must hold, such as "shuffle on".
func waitStatus(t *testing.T, tui *harness.TUI, text string) {
	t.Helper()

	deadline := time.Now().Add(screenTimeout)

	for {
		status := statusOf(t, tui)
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
