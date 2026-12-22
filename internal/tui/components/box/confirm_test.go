// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package box

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// buttonTag is the tag the tests give a confirm dialog's buttons.
type buttonTag struct {
	// action reports whether the button takes the action.
	action bool
}

// confirmCanvas draws a confirmation over an empty area of the size passed in and returns the
// canvas.
//
// Parameters:
//   - t: the test.
//   - ask: the confirmation.
//   - width: the area's width in cells.
//   - height: the area's height in cells.
//
// Returns:
//   - *canvas.Canvas: the canvas.
func confirmCanvas(t *testing.T, ask *Confirm, width, height int) *canvas.Canvas {
	t.Helper()

	pal := gofiPalette(t)
	cv := canvas.New(width, height, pal.Base)
	area := layout.Rect{Col: 0, Row: 0, Width: width, Height: height}

	DrawConfirm(cv, &area, ask, pal)

	return cv
}

// TestDrawConfirm covers a dialog in the middle of its area, at least MinWidth wide:
//   - the title in its top border.
//   - the text three cells in.
//   - the buttons at the bottom right, with the primary one ending three cells before the border.
//   - each button taking clicks with its tag.
func TestDrawConfirm(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	muted := pal.Style(theme.TextMuted, theme.Surface, false)
	ask := Confirm{
		CancelTag: buttonTag{action: false}, ActionTag: buttonTag{action: true}, Title: "Remove Plex",
		Action: "Remove", Lines: []style.Segment{{Style: muted, Text: "Not linked"}},
	}

	cv := confirmCanvas(t, &ask, 44, 9)

	assert.Equal(t, strings.Join([]string{
		"                                            ",
		"  ╭─ Remove Plex ────────────────────────╮  ",
		"  │                                      │  ",
		"  │  Not linked                          │  ",
		"  │                                      │  ",
		"  │                   Cancel    Remove   │  ",
		"  │                                      │  ",
		"  ╰──────────────────────────────────────╯  ",
		"                                            ",
	}, "\n"), cv.Plain())

	rendered := strings.Split(cv.Render(), "\n")
	assert.Contains(t, rendered[3], sgrOf(muted)+"Not linked")

	zones := cv.Zones()

	cancel, ok := zones.At(22, 5)
	assert.True(t, ok)
	assert.Equal(t, buttonTag{action: false}, cancel.Tag)

	action, ok := zones.At(32, 5)
	assert.True(t, ok)
	assert.Equal(t, buttonTag{action: true}, action.Tag)

	inside, ok := zones.At(4, 2)
	assert.True(t, ok)
	assert.Equal(t, Zone{}, inside.Tag)
}

// TestDrawConfirmNarrow covers a dialog in an area narrower than its lines, which keeps a margin
// from the area's sides and cuts its title and text short.
func TestDrawConfirmNarrow(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	ask := Confirm{
		CancelTag: nil, ActionTag: nil, Title: "Remove a-server-with-a-long-name", Action: "Remove",
		Lines: []style.Segment{{Style: pal.Muted, Text: "https://music.example.com · someone · 2,104 albums"}},
	}

	cv := confirmCanvas(t, &ask, 34, 8)

	assert.Equal(t, strings.Join([]string{
		"  ╭─ Remove a-server-with-a-… ─╮  ",
		"  │                            │  ",
		"  │  https://music.example.c…  │  ",
		"  │                            │  ",
		"  │         Cancel    Remove   │  ",
		"  │                            │  ",
		"  ╰────────────────────────────╯  ",
		"                                  ",
	}, "\n"), cv.Plain())
}

// sgrOf returns the escape sequence that starts a cell drawn in paint.
//
// Parameters:
//   - paint: the style.
//
// Returns:
//   - string: the escape sequence.
func sgrOf(paint canvas.Style) string {
	out := canvas.New(1, 1, paint).Render()

	return out[:strings.Index(out, " ")]
}
