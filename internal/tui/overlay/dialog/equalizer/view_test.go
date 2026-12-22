// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package equalizer

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/eq"
	"github.com/nicholas-fedor/gofi/internal/playback/equalizer"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
)

// board is the Equalizer board's dialog, Bass boost, on, with the focus on the 63 Hz slider.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *equalizerDialog: the dialog.
func board(t *testing.T) *equalizerDialog {
	t.Helper()

	d, _ := opened(t, equalizer.Setting{Curve: eq.Presets()[1].Curve, On: true})
	d.slider = 2

	return d
}

// drawn draws a dialog over the board's dialog area.
//
// Parameters:
//   - t: the test.
//   - d: the dialog.
//
// Returns:
//   - *canvas.Canvas: the canvas.
func drawn(t *testing.T, d *equalizerDialog) *canvas.Canvas {
	t.Helper()

	pal := designtest.Palette(t)
	area := designtest.DialogArea()
	cv := canvas.New(area.Width, area.Height, pal.Base)
	d.Draw(cv, &area, pal)

	return cv
}

// locate returns where a text first shows on rows of plain text, and fails the test where it shows
// nowhere.
//
// Parameters:
//   - t: the test.
//   - rows: the rows.
//   - text: the text.
//
// Returns:
//   - int: the column of the text's first cell.
//   - int: the row.
func locate(t *testing.T, rows []string, text string) (int, int) {
	t.Helper()

	col, row, found := designtest.Locate(rows, text)
	require.True(t, found, text)

	return col, row
}

// TestDraw covers the dialog as the Equalizer board draws it, with the box, the preset, the choice,
// the scale, the sliders with their names and gains, and the hint beside the buttons.
//
// The slider in focus shows in the accent with its name underlined, and the On pill in the accent
// fill.
func TestDraw(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	cv := drawn(t, board(t))
	rect, ok := box.Drawn(cv)
	require.True(t, ok)

	rows := strings.Split(cv.Plain(), "\n")
	got := make([]string, 0, rect.Height)

	for _, row := range rows[rect.Row : rect.Row+rect.Height] {
		got = append(got, string([]rune(row)[rect.Col:rect.Col+rect.Width]))
	}

	want := layout.Rect{Col: rect.Col, Row: 6, Width: box.FormWidth, Height: boxHeight}
	assert.Equal(t, designtest.Region(t, "settings-playback-120x36-equalizer.txt", &want), got)

	name := pal.Style(theme.Accent, theme.Surface, true)
	name.Underline = true

	col, row := locate(t, rows, " 63 ")
	assert.Equal(t, name, cv.StyleAt(col+1, row), "the name of the slider in focus")
	assert.Equal(t, pal.Style(theme.TextMuted, theme.Surface, false), cv.StyleAt(col+6, row), "the 125 Hz name")

	col, row = locate(t, rows, "On ")
	assert.Equal(t, pal.Style(theme.AccentFg, theme.Accent, true), cv.StyleAt(col, row))
	assert.Equal(t, 0, designtest.Focused(t, onlyFocus{d: board(t), at: presetControl}))
}

// onlyFocus draws a dialog with the focus on one control.
type onlyFocus struct {
	// d is the dialog.
	d *equalizerDialog
	// at is the control in focus.
	at int
}

// Draw draws the dialog with the focus on its control.
//
// Parameters:
//   - cv: the canvas.
//   - area: the area to center the dialog in.
//   - pal: the palette.
func (o onlyFocus) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	o.d.focus.At = o.at
	o.d.Draw(cv, area, pal)
}

// TestDrawFocus covers each control in focus, which the dialog marks with an underline. The name of
// the preset and the buttons have it on their own zones, the chosen pill on its pill's, and the
// slider on its name's.
func TestDrawFocus(t *testing.T) {
	t.Parallel()

	for at, zone := range map[int]int{
		presetControl: presetControl, switchControl: onZone, slidersControl: cellZones + sliders*sliderRows + 2,
		cancelControl: cancelControl, doneControl: doneControl,
	} {
		assert.Equal(t, zone, designtest.Focused(t, onlyFocus{d: board(t), at: at}), "control %d", at)
	}
}

// TestDrawOff covers the sliders while the equalizer is off, when they are all dim, the one in
// focus included.
func TestDrawOff(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	d := board(t)
	d.set.On = false

	cv := drawn(t, d)
	rows := strings.Split(cv.Plain(), "\n")

	col, row := locate(t, rows, " 63 ")
	assert.Equal(t, pal.Style(theme.TextDim, theme.Surface, false), cv.StyleAt(col+1, row))

	col, row = locate(t, rows, "Off ")
	assert.Equal(t, pal.Style(theme.AccentFg, theme.Accent, true), cv.StyleAt(col, row), "Off is chosen")
}

// TestGaps covers the rows a short area leaves out, each blank on the board.
func TestGaps(t *testing.T) {
	t.Parallel()

	designtest.GapsBlank(t, "settings-playback-120x36-equalizer", board(t))
	assert.Equal(t, []int{buttonRow - 1, presetRow + 1, presetRow - 1}, board(t).Gaps())
	assert.Implements(t, (*dialog.Scroller)(nil), board(t))
}

// TestSignedGain covers the gains the sliders show in whole dB. One above zero has a plus, one
// below it the minus sign, and 0 is bare.
func TestSignedGain(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "+6", signedGain(6))
	assert.Equal(t, "−12", signedGain(-12))
	assert.Equal(t, "0", signedGain(0.2))
}
