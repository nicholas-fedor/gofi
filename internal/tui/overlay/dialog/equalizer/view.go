// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package equalizer

import (
	"math"
	"strconv"

	"github.com/nicholas-fedor/gofi/internal/audio/eq"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
)

// sliderLook is how a slider draws its bar, its knob, its label, and its value.
type sliderLook struct {
	// bar is the bar between 0 dB and the knob.
	bar canvas.Style
	// knob is the knob at the slider's gain.
	knob canvas.Style
	// label is the slider's name under it.
	label canvas.Style
	// value is the slider's gain under its name.
	value canvas.Style
}

// Layout of the Equalizer dialog, from its board. Rows count from the top border, and columns from
// the inset.
const (
	// boxHeight is the dialog's height, borders included.
	boxHeight = buttonRow + form.ButtonsToBottom
	// presetRow is the row of the preset and the On and Off choice.
	presetRow = 2
	// topRow is the sliders' top row, at the most a slider raises.
	topRow = presetRow + 2
	// sliderRows is how many rows each slider takes, from the most it raises to the most it lowers.
	sliderRows = 9
	// rowGain is the gain in dB a row of a slider stands for.
	rowGain = eq.MaxGain / (sliderRows / layout.Halves)
	// zeroRow is the row of 0 dB.
	zeroRow = topRow + sliderRows/layout.Halves
	// labelRow is the row of the sliders' names.
	labelRow = topRow + sliderRows
	// valueRow is the row of the sliders' gains.
	valueRow = labelRow + 1
	// buttonRow is the row of the hint and the buttons.
	buttonRow = valueRow + 2
	// axisCells is how many cells the scale at the left of the sliders takes.
	axisCells = 3
	// sliderCells is how many cells each slider takes.
	sliderCells = 5
	// knobCells is how many cells a knob takes, around the slider's middle.
	knobCells = 3
	// presetCol is where the stepper of the preset starts.
	presetCol = 8
)

// Copy of the Equalizer dialog, from its board.
const (
	// presetCopy labels the preset.
	presetCopy = "Preset"
	// onCopy turns the equalizer on.
	onCopy = "On"
	// offCopy turns the equalizer off.
	offCopy = "Off"
	// doneCopy closes the dialog.
	doneCopy = "Done"
	// preampCopy is the name of the slider of the preamp.
	preampCopy = "Pre"
	// hintCopy names the sliders' keys.
	hintCopy = "↑ ↓ gain" + style.Separator + "← → band" + style.Separator + "0 resets"
	// glyphTrack is a slider's track.
	glyphTrack = "│"
	// glyphBar is the bar between 0 dB and a slider's knob.
	glyphBar = "┃"
	// glyphKnob is a cell of a slider's knob.
	glyphKnob = "━"
)

// Draw draws the dialog in the middle of area. It has the stepper of the preset and the On and Off
// choice, the scale, the sliders with their names and gains, and the hint beside Cancel and Done.
//
// The control in focus has its text underlined, and the slider in focus shows in the accent while
// the sliders have the focus. The sliders show dim while the equalizer is off.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *equalizerDialog) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	rect := box.DrawBox(cv, area, caption.EqualizerLabel, box.FormWidth, boxHeight, pal)
	col, width := rect.Col+box.Inset, rect.Width-box.Insets

	d.drawPreset(cv, col, rect.Row+presetRow, pal)
	d.drawSwitch(cv, col+width, rect.Row+presetRow, pal)
	drawScale(cv, col, rect.Row, pal)

	for at := range sliders {
		d.drawSlider(cv, col+axisCells+at*sliderCells, rect.Row, at, pal)
	}

	cv.Text(col, rect.Row+buttonRow, hintCopy, pal.Style(theme.TextDim, theme.Surface, false), -1)

	buttons := layout.Rect{Col: col, Row: rect.Row + buttonRow, Width: width, Height: 1}
	form.DrawButtonRow(cv, &buttons, nil, []form.Button{
		{
			Tag: dialog.ControlZone{Index: cancelControl}, Label: box.CancelCopy, Kind: form.ButtonPlain,
			Focused: d.focus.At == cancelControl,
		},
		{
			Tag: dialog.ControlZone{Index: doneControl}, Label: doneCopy, Kind: form.ButtonPrimary,
			Focused: d.focus.At == doneControl,
		},
	}, pal)
}

// Gaps returns the dialog's blank rows, which are the one above the buttons, the one below the
// preset, and the one below the top border.
//
// Returns:
//   - []int: the rows, counted from the top border.
func (*equalizerDialog) Gaps() []int {
	return []int{buttonRow - 1, presetRow + 1, presetRow - 1}
}

// drawPreset draws the label Preset and its stepper, with the name of the curve between the arrows
// to the preset before and after.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the first column.
//   - row: the row.
//   - pal: the styles to draw with.
func (d *equalizerDialog) drawPreset(cv *canvas.Canvas, col, row int, pal *style.Palette) {
	cv.Text(col, row, presetCopy, pal.Style(theme.TextMuted, theme.Surface, false), -1)

	arrow, shown := pal.Style(theme.TextMuted, theme.SurfaceAlt, false), pal.Style(theme.Text, theme.SurfaceAlt, false)
	named := pal.Style(theme.Text, theme.SurfaceAlt, false)

	named.Underline = d.focus.At == presetControl

	at := col + presetCol

	for _, part := range []struct {
		text  string
		paint canvas.Style
		zone  int
	}{
		{text: " ", paint: shown, zone: -1},
		{text: style.GlyphStepDown, paint: arrow, zone: earlierZone},
		{text: " ", paint: shown, zone: -1},
		{text: caption.CurveName(&d.set.Curve), paint: named, zone: presetControl},
		{text: " ", paint: shown, zone: -1},
		{text: style.GlyphStepUp, paint: arrow, zone: laterZone},
		{text: " ", paint: shown, zone: -1},
	} {
		width := cv.Text(at, row, part.text, part.paint, -1)
		if part.zone >= 0 {
			cv.MarkHover(at, row, width, 1, dialog.ControlZone{Index: part.zone})
		}

		at += width
	}
}

// drawSwitch draws the On and Off choice ending before a column, the chosen one with the accent
// fill.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - end: the column after the choice.
//   - row: the row.
//   - pal: the styles to draw with.
func (d *equalizerDialog) drawSwitch(cv *canvas.Canvas, end, row int, pal *style.Palette) {
	pills := make([]style.Segment, 0, 2) //nolint:mnd // The two pills, On and Off.

	for i, label := range []string{onCopy, offCopy} {
		chosen := (i == 0) == d.set.On

		paint := pal.Style(theme.TextMuted, theme.SurfaceAlt, false)
		if chosen {
			paint = pal.Style(theme.AccentFg, theme.Accent, true)
			paint.Underline = d.focus.At == switchControl
		}

		pills = append(pills, style.Segment{Style: paint, Text: " " + label + " "})
	}

	cols := style.DrawRightAligned(cv, end, row, style.PillGap, pills)
	for i, zone := range []int{onZone, offZone} {
		cv.MarkHover(cols[i], row, canvas.Width(pills[i].Text), 1, dialog.ControlZone{Index: zone})
	}
}

// drawScale draws the gains at the top, the middle, and the bottom of the sliders.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the first column.
//   - top: the row of the top border.
//   - pal: the styles to draw with.
func drawScale(cv *canvas.Canvas, col, top int, pal *style.Palette) {
	paint := pal.Style(theme.TextDim, theme.Surface, false)

	for _, mark := range []struct {
		row  int
		gain int
	}{{row: topRow, gain: eq.MaxGain}, {row: zeroRow, gain: 0}, {row: topRow + sliderRows - 1, gain: -eq.MaxGain}} {
		text := signedGain(float64(mark.gain))
		cv.Text(col+axisCells-canvas.Width(text), top+mark.row, text, paint, -1)
	}
}

// drawSlider draws one slider with its track, the bar from the 0 dB row to its knob, the knob, and
// its name and gain under it.
//
// Each of its cells takes the clicks that set it to the gain of the cell's row, and its name and
// gain take the clicks that put the focus on it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the slider's first column.
//   - top: the row of the top border.
//   - at: the slider, or 0 for the preamp.
//   - pal: the styles to draw with.
func (d *equalizerDialog) drawSlider(cv *canvas.Canvas, col, top, at int, pal *style.Palette) {
	look := d.sliderLook(at, pal)
	knob := zeroRow - int(math.Round(d.gain(at)/rowGain))
	track := pal.Style(theme.Border, theme.Surface, false)

	for row := topRow; row < topRow+sliderRows; row++ {
		drawCell(cv, col, top+row, sliderCell(row, knob), &look, track)
		cv.Mark(col, top+row, sliderCells, 1, dialog.ControlZone{Index: cellZones + at*sliderRows + row - topRow})
	}

	name := preampCopy
	if at > 0 {
		name = eq.Names()[at-1]
	}

	value := signedGain(d.gain(at))

	cv.Text(col+(sliderCells-canvas.Width(name)+1)/layout.Halves, top+labelRow, name, look.label, -1)
	cv.Text(col+(sliderCells-canvas.Width(value)+1)/layout.Halves, top+valueRow, value, look.value, -1)
	cv.MarkHover(col, top+labelRow, sliderCells, valueRow-labelRow+1,
		dialog.ControlZone{Index: cellZones + sliders*sliderRows + at})
}

// sliderLook returns how a slider draws. It is dim while the equalizer is off, in the accent while
// it has the focus, and in the text colors otherwise.
//
// Parameters:
//   - at: the slider, or 0 for the preamp.
//   - pal: the styles to draw with.
//
// Returns:
//   - sliderLook: the styles.
func (d *equalizerDialog) sliderLook(at int, pal *style.Palette) sliderLook {
	switch {
	case !d.set.On:
		dim := pal.Style(theme.TextDim, theme.Surface, false)

		return sliderLook{bar: dim, knob: dim, label: dim, value: dim}
	case d.focus.At == slidersControl && at == d.slider:
		accent := pal.Style(theme.Accent, theme.Surface, false)

		named := pal.Style(theme.Accent, theme.Surface, true)

		named.Underline = true

		return sliderLook{
			bar: accent, knob: accent, label: named, value: pal.Style(theme.Text, theme.Surface, false),
		}
	default:
		muted := pal.Style(theme.TextMuted, theme.Surface, false)

		return sliderLook{
			bar: muted, knob: pal.Style(theme.Text, theme.Surface, false), label: muted,
			value: pal.Style(theme.TextDim, theme.Surface, false),
		}
	}
}

// sliderCell returns the slider's knob, bar, or track, whichever shows on a row.
//
// Parameters:
//   - row: the row, counted from the top border.
//   - knob: the knob's row.
//
// Returns:
//   - string: the cell's glyph, the knob's for every cell of the knob.
func sliderCell(row, knob int) string {
	switch {
	case row == knob:
		return glyphKnob
	case knob < zeroRow && row > knob && row <= zeroRow, knob > zeroRow && row >= zeroRow && row < knob:
		return glyphBar
	default:
		return glyphTrack
	}
}

// drawCell draws a slider's glyph on a row. The knob goes across its cells around the slider's
// middle, and the bar and the track in the middle alone.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the slider's first column.
//   - row: the row.
//   - glyph: the glyph.
//   - look: the slider's styles.
//   - track: the track's style.
func drawCell(cv *canvas.Canvas, col, row int, glyph string, look *sliderLook, track canvas.Style) {
	middle := col + sliderCells/layout.Halves

	switch glyph {
	case glyphKnob:
		for i := range knobCells {
			cv.Text(middle-knobCells/layout.Halves+i, row, glyph, look.knob, 1)
		}
	case glyphBar:
		cv.Text(middle, row, glyph, look.bar, 1)
	default:
		cv.Text(middle, row, glyph, track, 1)
	}
}

// signedGain writes a gain in whole dB with its sign. That is a plus above zero, a minus below it,
// and none for 0.
//
// Parameters:
//   - gain: the gain in dB.
//
// Returns:
//   - string: the text.
func signedGain(gain float64) string {
	whole := int(math.Round(gain))
	text := strconv.Itoa(max(whole, -whole))

	switch {
	case whole > 0:
		return format.Plus + text
	case whole < 0:
		return format.Minus + text
	default:
		return text
	}
}
