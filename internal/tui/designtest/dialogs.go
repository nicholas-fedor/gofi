// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"context"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
)

// The flow boards' dialogs.
const (
	// boardWidth is how wide the 120x36 boards are.
	boardWidth = 120
	// boardDialogRows is how many rows of the 120x36 boards lie above the player, where the
	// dialogs show.
	boardDialogRows = 30
	// BoardPassword is the password the Add Navidrome / Subsonic board masks: twelve characters.
	BoardPassword = "hunter2hunte"
)

// DialogArea returns where the dialogs show on the 120x36 boards: every row above the player,
// across the whole width.
//
// Returns:
//   - layout.Rect: the area.
func DialogArea() layout.Rect {
	return layout.Rect{Col: 0, Row: 0, Width: boardWidth, Height: boardDialogRows}
}

// Run returns how a dialog's calls run in the tests: as a command that calls the work at once,
// under the test's context.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - func(func(context.Context) tea.Msg) tea.Cmd: turns work into its command.
func Run(t *testing.T) func(fn func(ctx context.Context) tea.Msg) tea.Cmd {
	t.Helper()

	return func(fn func(ctx context.Context) tea.Msg) tea.Cmd {
		return func() tea.Msg { return fn(t.Context()) }
	}
}

// WarningRow draws a dialog over the rows above the player at 120x36. Server URL is the first
// field of a form. WarningRow returns the row under that field and the style of the row's first
// cell inside the dialog.
//
// Parameters:
//   - t: the test.
//   - shown: the dialog.
//   - width: the dialog's width.
//   - fields: how many fields the dialog's form asks for, which give it its height.
//
// Returns:
//   - string: the row's text inside the dialog, trimmed.
//   - canvas.Style: the style of its first cell.
func WarningRow(t *testing.T, shown box.Drawer, width, fields int) (string, canvas.Style) {
	t.Helper()

	pal := Palette(t)
	area := DialogArea()
	cv := canvas.New(area.Width, area.Height, pal.Base)

	shown.Draw(cv, &area, pal)

	col := (area.Width-width)/layout.Halves + box.Inset
	row := (area.Height-form.Height(fields))/layout.Halves + form.Top + form.Stride - 1
	line := []rune(strings.Split(cv.Plain(), "\n")[row])

	return strings.TrimSpace(string(line[col : col+width-box.Insets])), cv.StyleAt(col, row)
}

// Keys hands each key to a dialog, with the text a key of one character types.
//
// Parameters:
//   - t: the test.
//   - open: the dialog.
//   - keys: the keys.
func Keys(t *testing.T, open dialog.Dialog, keys ...string) {
	t.Helper()

	for _, key := range keys {
		text := ""
		if len([]rune(key)) == 1 {
			text = key
		}

		open.Key(key, text)
	}
}

// Landed runs a dialog's call and hands its outcome to the dialog. It fails the test unless the
// dialog takes it. It returns whether the dialog closed.
//
// Parameters:
//   - t: the test.
//   - open: the dialog.
//   - cmd: the call.
//
// Returns:
//   - bool: whether the dialog closed.
func Landed(t *testing.T, open dialog.Dialog, cmd tea.Cmd) bool {
	t.Helper()

	require.NotNil(t, cmd)

	_, closed, ok := open.Land(cmd())
	require.True(t, ok)

	return closed
}

// Now returns the time the boards' clocks read, from which their countdowns and the ages they
// show count.
//
// Returns:
//   - [time.Time]: the time.
func Now() time.Time {
	return time.Date(2026, time.October, 9, 12, 0, 0, 0, time.UTC)
}
