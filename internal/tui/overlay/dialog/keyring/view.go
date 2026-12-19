// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package keyring

import (
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
)

// option is a choice of the dialog as it shows.
type option struct {
	// name names the choice.
	name string
	// note describes the choice.
	note string
}

// Layout of the No keyring available dialog, from its board.
const (
	// boxWidth is the dialog's width, borders included.
	boxWidth = 66
	// boxHeight is the dialog's height, borders included.
	boxHeight = 18
	// chooseRow is the row of the line "Choose where to keep credentials:".
	chooseRow = 3
	// choicesRow is the row of the first choice's name.
	choicesRow = 5
	// choiceStride is how many rows each choice takes: its name, its note and a blank
	// row.
	choiceStride = 3
	// textIndent is how far the line under the status line starts from the status mark,
	// below the status text.
	textIndent = 2
	// choiceIndent is how far each choice's mark starts from the status mark.
	choiceIndent = 1
	// nameIndent is how far each choice's name and note start from the status mark.
	nameIndent = 3
	// choiceRows is how many rows each choice's fill takes: its name and its note.
	choiceRows = 2
)

// Draw draws the dialog in the middle of the area. It shows the status line and then the line
// "Choose where to keep credentials:". The choices follow, with the one picked on the selection
// fill. Then come the "gofi doctor" button and Continue.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *noKeyring[F]) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	rect := box.DrawBox(cv, area, title, boxWidth, boxHeight, pal)
	col, width := rect.Col+box.Inset, rect.Width-box.Insets
	text := col + textIndent

	form.DrawStatus(cv, col, rect.Row+form.Top, width, &d.status, pal)
	cv.Text(text, rect.Row+chooseRow, canvas.Fit(chooseKeepCopy, width-textIndent),
		pal.Style(theme.TextMuted, theme.Surface, false), width-textIndent)

	for i, choice := range choiceList(&d.words) {
		place := layout.Rect{
			Col: col, Row: rect.Row + choicesRow + i*choiceStride, Width: width,
			Height: choiceRows,
		}

		d.drawChoice(cv, &place, i, &choice, pal)
	}

	buttons := layout.Rect{Col: col, Row: rect.Row + rect.Height - form.ButtonsToBottom - 1, Width: width, Height: 1}
	form.DrawButtonRow(cv, &buttons,
		[]form.Button{{
			Tag: dialog.ControlZone{Index: doctorControl}, Label: doctorCopy, Kind: form.ButtonSecondary,
			Focused: d.focus.At == doctorControl,
		}},
		[]form.Button{{
			Tag: dialog.ControlZone{Index: continueControl}, Label: box.ContinueCopy, Kind: form.ButtonPrimary,
			Focused: d.focus.At == continueControl,
		}}, pal)
}

// Gaps returns the dialog's blank rows in the order a short area leaves them out:
//   - one of the two above the buttons.
//   - the one below the top border.
//   - the one after the line that asks to choose.
//   - the other above the buttons.
//   - the ones between the choices.
//   - the one below the buttons.
//
// Returns:
//   - []int: the rows, counted from the top border.
func (d *noKeyring[F]) Gaps() []int {
	// The blank rows below the first two choices, and the two between the last choice and the
	// buttons.
	below := choicesRow + choiceRows
	last := below + (len(choiceList(&d.words))-1)*choiceStride
	buttons := boxHeight - form.ButtonsToBottom - 1

	return []int{buttons - 1, 1, chooseRow + 1, last, below, below + choiceStride, buttons + 1}
}

// drawChoice draws one choice on its two rows: its mark and name, and its note. The choice
// picked shows on the selection fill, and the others show their marks and notes dimmed.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - place: the choice's rows, from the status mark's column across the dialog's inside.
//   - index: the choice's control.
//   - choice: the choice.
//   - pal: the styles to draw with.
func (d *noKeyring[F]) drawChoice(
	cv *canvas.Canvas, place *layout.Rect, index int, choice *option, pal *style.Palette,
) {
	mark, fill := style.GlyphNotChosen, theme.Surface
	markTone, nameTone, noteTone := theme.TextDim, theme.Text, theme.TextDim

	if index == d.choice {
		mark, fill = style.GlyphChosen, theme.SelectionBg
		markTone, nameTone, noteTone = theme.SelectionFg, theme.SelectionFg, theme.SelectionFg

		cv.Fill(place.Col, place.Row, place.Width, place.Height, pal.Style(theme.SelectionFg, fill, false))
	}

	room := place.Width - nameIndent
	text := place.Col + nameIndent

	cv.Text(place.Col+choiceIndent, place.Row, mark, pal.Style(markTone, fill, false), 1)
	cv.Text(text, place.Row, canvas.Fit(choice.name, room), pal.Style(nameTone, fill, true), room)
	cv.Text(text, place.Row+1, canvas.Fit(choice.note, room), pal.Style(noteTone, fill, false), room)
	cv.MarkHover(place.Col, place.Row, place.Width, place.Height, dialog.ControlZone{Index: index})
}

// choiceList returns the dialog's choices, in focus order.
//
// Parameters:
//   - words: the OS's words for its keyring.
//
// Returns:
//   - []option: the secrets file, the retry and the skip.
func choiceList(words *osWords) []option {
	return []option{
		{name: encryptedFileChoiceCopy, note: encryptedFileNote},
		{name: retryKeyringCopy, note: words.RetryNote},
		{name: skipForNowCopy, note: skipForNowNote},
	}
}
