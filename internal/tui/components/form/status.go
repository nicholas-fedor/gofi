// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package form

import (
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// tone is what the status line of a flow dialog reports.
type tone int

// Status is the status line of a flow dialog. It says what a call in flight is doing, or how the
// last one ended.
type Status struct {
	// Text is the line after its mark, or "" for a blank line.
	Text string
	// Tone picks the mark and its color.
	Tone tone
}

// Status tones.
const (
	// ToneNone leaves the status line blank.
	ToneNone tone = iota
	// ToneBusy marks a call in flight.
	ToneBusy
	// ToneDone marks a call that succeeded.
	ToneDone
	// ToneFailed marks a call that failed, or input the dialog refused.
	ToneFailed
	// ToneWarn marks a check that found something lacking, such as no JavaScript runtime.
	ToneWarn
	// ToneNote shows a dim line without a mark, for something the user may leave as it is.
	ToneNote
)

// DrawStatus draws the status line of a flow dialog with its mark in the tone's color and then its
// text, cut to width. A note is its text alone, and a blank status draws nothing.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the first column.
//   - row: the row.
//   - width: the cells the line may take.
//   - status: the status.
//   - pal: the styles to draw with.
func DrawStatus(cv *canvas.Canvas, col, row, width int, status *Status, pal *style.Palette) {
	var mark string

	var tone theme.Token

	switch status.Tone {
	case ToneBusy:
		mark, tone = style.GlyphLoading, theme.Accent
	case ToneDone:
		mark, tone = style.GlyphDone, theme.Success
	case ToneFailed:
		mark, tone = style.GlyphFailed, theme.Error
	case ToneWarn:
		mark, tone = style.GlyphSignIn, theme.Warning
	case ToneNote:
		cv.Text(col, row, canvas.Fit(status.Text, width), pal.Style(theme.TextDim, theme.Surface, false), width)

		return
	case ToneNone:
		return
	default:
		return
	}

	cv.Text(col, row, mark, pal.Style(tone, theme.Surface, false), 1)

	room := width - canvas.Width(mark) - 1
	cv.Text(col+canvas.Width(mark)+1, row, canvas.Fit(status.Text, room), pal.Style(theme.Text, theme.Surface, false),
		room)
}
