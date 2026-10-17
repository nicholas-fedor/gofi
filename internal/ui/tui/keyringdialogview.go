// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// keyringOption is a choice of the dialog as it shows.
type keyringOption struct {
	// name names the choice.
	name string
	// note describes the choice.
	note string
}

// Layout of the No keyring available dialog, from its board.
const (
	// keyringWidth is the dialog's width, borders included.
	keyringWidth = 66
	// keyringHeight is the dialog's height, borders included.
	keyringHeight = 18
	// keyringChooseRow is the row of the line that asks the user to choose.
	keyringChooseRow = 3
	// keyringChoicesRow is the row of the first choice's name.
	keyringChoicesRow = 5
	// keyringChoiceStride is how many rows each choice takes: its name, its note and a blank
	// row.
	keyringChoiceStride = 3
	// keyringTextIndent is how far the line under the status line starts from the status mark,
	// below the status text.
	keyringTextIndent = 2
	// keyringChoiceIndent is how far each choice's mark starts from the status mark.
	keyringChoiceIndent = 1
	// keyringNameIndent is how far each choice's name and note start from the status mark.
	keyringNameIndent = 3
	// keyringChoiceRows is how many rows each choice's fill takes: its name and its note.
	keyringChoiceRows = 2
)

// Click focuses the control at a place in the focus order: a choice is picked, and a button is
// pressed, as enter does.
//
// Parameters:
//   - at: the control's place in the focus order.
//
// Returns:
//   - tea.Cmd: the command the press starts, or nil.
//   - bool: whether the dialog closed.
func (d *keyringDialog) Click(at int) (tea.Cmd, bool) {
	if at < 0 || at >= keyringControls {
		return nil, false
	}

	d.focus.At = at

	if at < keyringChoices {
		d.choice = at

		return nil, false
	}

	return d.press()
}

// Gaps returns the dialog's blank rows in the order a short area leaves them out: one of the two
// above the buttons, the one below the top border, the one after the line that asks to choose,
// the other above the buttons, the ones between the choices, and the one below the buttons.
//
// Returns:
//   - []int: the rows, counted from the top border.
func (d *keyringDialog) Gaps() []int {
	// The blank rows below the first two choices, and the two between the last choice and the
	// buttons.
	below := keyringChoicesRow + keyringChoiceRows
	last := below + (len(keyringChoiceList(&d.words))-1)*keyringChoiceStride
	buttons := keyringHeight - form.ButtonsToBottom - 1

	return []int{buttons - 1, 1, keyringChooseRow + 1, last, below, below + keyringChoiceStride, buttons + 1}
}

// Draw draws the dialog in the middle of area: the status line and the line that asks the user
// to choose, the three choices with the one picked on the selection fill, and gofi doctor and
// Continue.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *keyringDialog) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	box := dialog.DrawBox(cv, area, keyringTitle, keyringWidth, keyringHeight, pal)
	col, width := box.Col+dialog.Inset, box.Width-dialog.Insets
	text := col + keyringTextIndent

	form.DrawStatus(cv, col, box.Row+form.Top, width, &d.status, pal)
	cv.Text(text, box.Row+keyringChooseRow, canvas.Fit(chooseKeepCopy, width-keyringTextIndent),
		pal.Style(theme.TextMuted, theme.Surface, false), width-keyringTextIndent)

	for i, choice := range keyringChoiceList(&d.words) {
		place := layout.Rect{
			Col: col, Row: box.Row + keyringChoicesRow + i*keyringChoiceStride, Width: width,
			Height: keyringChoiceRows,
		}

		d.drawChoice(cv, &place, i, &choice, pal)
	}

	buttons := layout.Rect{Col: col, Row: box.Row + box.Height - form.ButtonsToBottom - 1, Width: width, Height: 1}
	form.DrawButtonRow(cv, &buttons,
		[]form.Button{{
			Tag: dialog.ControlZone{Index: keyringDoctorControl}, Label: doctorCopy, Kind: form.ButtonSecondary,
			Focused: d.focus.At == keyringDoctorControl,
		}},
		[]form.Button{{
			Tag: dialog.ControlZone{Index: keyringContinueControl}, Label: continueCopy, Kind: form.ButtonPrimary,
			Focused: d.focus.At == keyringContinueControl,
		}}, pal)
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
func (d *keyringDialog) drawChoice(
	cv *canvas.Canvas, place *layout.Rect, index int, choice *keyringOption, pal *style.Palette,
) {
	mark, fill := style.GlyphNotChosen, theme.Surface
	markTone, nameTone, noteTone := theme.TextDim, theme.Text, theme.TextDim

	if index == d.choice {
		mark, fill = style.GlyphChosen, theme.SelectionBg
		markTone, nameTone, noteTone = theme.SelectionFg, theme.SelectionFg, theme.SelectionFg

		cv.Fill(place.Col, place.Row, place.Width, place.Height, pal.Style(theme.SelectionFg, fill, false))
	}

	room := place.Width - keyringNameIndent
	text := place.Col + keyringNameIndent

	cv.Text(place.Col+keyringChoiceIndent, place.Row, mark, pal.Style(markTone, fill, false), 1)
	cv.Text(text, place.Row, canvas.Fit(choice.name, room), pal.Style(nameTone, fill, true), room)
	cv.Text(text, place.Row+1, canvas.Fit(choice.note, room), pal.Style(noteTone, fill, false), room)
	cv.Mark(place.Col, place.Row, place.Width, place.Height, dialog.ControlZone{Index: index})
}

// keyringChoiceList returns the dialog's choices, in focus order.
//
// Parameters:
//   - words: the OS's words for its keyring.
//
// Returns:
//   - []keyringOption: the secrets file, the retry and the skip.
func keyringChoiceList(words *keyringWords) []keyringOption {
	return []keyringOption{
		{name: encryptedFileChoiceCopy, note: encryptedFileNote},
		{name: retryKeyringCopy, note: words.retryNote},
		{name: skipForNowCopy, note: skipForNowNote},
	}
}
