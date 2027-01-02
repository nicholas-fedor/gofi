// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package suite

import (
	"context"
	"fmt"
	"image/color"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/harness"
	"github.com/nicholas-fedor/gofi/e2e/terminal"
)

// Cells of the full layout the cover tests read.
const (
	// PanelBlankCol is a column inside the main panel that the Settings view leaves blank.
	PanelBlankCol = 60
	// PanelBlankRow is a row inside the main panel that the Settings view leaves blank.
	PanelBlankRow = 25
)

// progressTime finds the elapsed time at the start of the player's progress row, before the bar's
// first cell.
var progressTime = regexp.MustCompile(`(\d+):(\d\d) [━●]`)

// SameColor reports whether two colors have the same red, green, and blue values. The terminal
// default is nil and matches no color.
//
// Parameters:
//   - first: one color, or nil.
//   - second: the other color, or nil.
//
// Returns:
//   - bool: whether they match.
func SameColor(first, second color.Color) bool {
	if first == nil || second == nil {
		return false
	}

	ar, ag, ab, _ := first.RGBA()
	br, bg, bb, _ := second.RGBA()

	return ar == br && ag == bg && ab == bb
}

// BackgroundAt returns the background of a cell, failing the test when the cell is off screen.
//
// Parameters:
//   - t: the test.
//   - tui: the running gofi.
//   - x: the cell's column, from 0.
//   - y: the cell's row, from 0.
//
// Returns:
//   - [color.Color]: the background.
func BackgroundAt(t *testing.T, tui *harness.TUI, x, y int) color.Color {
	t.Helper()

	cell, ok := tui.Term().Cell(x, y)
	require.True(t, ok, "cell %d,%d is on screen", x, y)

	return cell.Bg
}

// ContainsAll returns a condition that holds when the screen shows every text.
//
// Parameters:
//   - texts: the texts.
//
// Returns:
//   - func([]string) bool: the condition.
func ContainsAll(texts ...string) func(screen []string) bool {
	return func(screen []string) bool {
		for _, text := range texts {
			if !terminal.Contains(screen, text) {
				return false
			}
		}

		return true
	}
}

// RowOf returns the first screen row that holds text.
//
// Parameters:
//   - screen: the rows.
//   - text: the text to find.
//
// Returns:
//   - int: the row, or -1 when no row holds text.
func RowOf(screen []string, text string) int {
	return slices.IndexFunc(screen, func(row string) bool { return strings.Contains(row, text) })
}

// InOrder returns a screen condition that holds once every text shows, each on a row below the one
// before it. The albums of a listing show this way in its order.
//
// Parameters:
//   - texts: the texts, from the top.
//
// Returns:
//   - func([]string) bool: the condition.
func InOrder(texts ...string) func(screen []string) bool {
	return func(screen []string) bool {
		above := -1

		for _, text := range texts {
			row := RowOf(screen, text)
			if row <= above {
				return false
			}

			above = row
		}

		return true
	}
}

// StatusOf returns what gofi status prints for the running gofi.
//
// Parameters:
//   - t: the test.
//   - tui: the running gofi.
//
// Returns:
//   - string: the status.
func StatusOf(t *testing.T, tui *harness.TUI) string {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), ScreenTimeout)
	defer cancel()

	out, err := tui.Term().Sandbox().Run(ctx, "", "status")
	require.NoError(t, err)

	return out
}

// Elapsed reads the elapsed time the player's progress row shows.
//
// Parameters:
//   - screen: the screen rows.
//
// Returns:
//   - [time.Duration]: the elapsed time.
//   - bool: whether a progress row shows.
func Elapsed(screen []string) (time.Duration, bool) {
	for _, row := range screen {
		match := progressTime.FindStringSubmatch(row)
		if match == nil {
			continue
		}

		minutes, _ := strconv.Atoi(match[1]) //nolint:errcheck // The pattern matched digits.
		seconds, _ := strconv.Atoi(match[2]) //nolint:errcheck // The pattern matched digits.

		return time.Duration(minutes)*time.Minute + time.Duration(seconds)*time.Second, true
	}

	return 0, false
}

// ElapsedAtLeast returns a check that the progress row shows at least from, and less than to.
//
// Parameters:
//   - from: the least elapsed time.
//   - to: the time the elapsed time stays below.
//
// Returns:
//   - func([]string) bool: the check.
func ElapsedAtLeast(from, to time.Duration) func(screen []string) bool {
	return func(screen []string) bool {
		at, ok := Elapsed(screen)

		return ok && at >= from && at < to
	}
}

// TrackPlaying returns a check that the open album marks a track as playing and that a second of it has
// played.
//
// Parameters:
//   - number: the track's number on the album.
//   - title: the track's title.
//
// Returns:
//   - func([]string) bool: the check.
func TrackPlaying(number int, title string) func(screen []string) bool {
	row := fmt.Sprintf("▶%3d  %s", number, title)

	return func(screen []string) bool {
		at, ok := Elapsed(screen)

		return ok && at >= time.Second && terminal.Contains(screen, row)
	}
}
