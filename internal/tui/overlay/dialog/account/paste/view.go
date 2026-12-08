// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package paste

import (
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/kind"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
)

// Layout of the wait for the browser, from its boards, in rows counted from the top border.
const (
	// pasteStatusRow is the wait's status line, below the line that shows the page.
	pasteStatusRow = 4
	// pasteFieldRow is the label of the field the browser's address is pasted in.
	pasteFieldRow = 6
	// pasteButtonsRow is the row of Copy link and Cancel.
	pasteButtonsRow = pasteFieldRow + form.Stride + 1
	// pasteHeight is the wait's height, borders included.
	pasteHeight = pasteButtonsRow + form.ButtonsToBottom + 1
	// cancelOverhang is how many cells of the right inset the wait's Cancel covers, as its board
	// draws it.
	cancelOverhang = 1
	// pageButtonsRow is the row of Copy link and Cancel in the wait for the user on a page, which
	// has no field.
	pageButtonsRow = 6
	// pageHeight is the height of the wait for the user on a page, borders included.
	pageHeight = pageButtonsRow + form.ButtonsToBottom + 1
)

// Draw draws the wait for the browser: the line that shows the page where the user approves the
// sign-in, the status line, the field the browser's address is pasted in, and the buttons.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - look: how the dialog shows, with the method whose sign-in waits for the browser.
//   - pal: the styles to draw with.
func (s *State) Draw(cv *canvas.Canvas, area *layout.Rect, look *kind.Look, pal *style.Palette) {
	rect := box.DrawBox(cv, area, look.Title, look.Width, pasteHeight, pal)
	col, width, paste := rect.Col+box.Inset, rect.Width-box.Insets, look.Method.Paste
	row, tag := rect.Row+pasteFieldRow, dialog.ControlZone{Index: 0}

	signindialog.DrawLinkIntro(cv, &rect, signindialog.OpenCopy, paste.Page, paste.After, pal)
	form.DrawStatus(cv, col, rect.Row+pasteStatusRow, width, &look.Status, pal)

	cv.Text(col, row, canvas.Fit(paste.Label, width), pal.Style(theme.TextMuted, theme.Surface, false), width)
	cv.Mark(col, row, width, 1, tag)
	form.DrawField(cv, &layout.Rect{Col: col, Row: row + 1, Width: width, Height: 1}, &form.Field{
		Tag: tag, Input: &s.address, Label: paste.Label, Focused: look.Focus == 0, Width: 0, Beside: false,
	}, pal)

	form.DrawButtonRow(cv, &layout.Rect{
		Col: col, Row: rect.Row + pasteButtonsRow, Width: width + cancelOverhang, Height: 1,
	}, look.Left, look.Right, pal)
}

// Gaps returns the blank rows of the wait for the browser in the order a short area leaves them
// out.
//
// Returns:
//   - []int: the rows, counted from the top border.
func Gaps() []int {
	return []int{pasteButtonsRow - 1, 1, pasteStatusRow + 1, pasteButtonsRow + 1}
}

// DrawPage draws the wait for the user to allow gofi on a page: the line that shows the page, the
// status line, and the buttons.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - look: how the dialog shows, with the method whose sign-in waits on the page.
//   - pal: the styles to draw with.
func DrawPage(cv *canvas.Canvas, area *layout.Rect, look *kind.Look, pal *style.Palette) {
	rect := box.DrawBox(cv, area, look.Title, look.Width, pageHeight, pal)
	col, width, page := rect.Col+box.Inset, rect.Width-box.Insets, look.Method.Page

	signindialog.DrawLinkIntro(cv, &rect, signindialog.OpenCopy, page.Page, page.After, pal)
	form.DrawStatus(cv, col, rect.Row+pasteStatusRow, width, &look.Status, pal)
	form.DrawButtonRow(cv, &layout.Rect{Col: col, Row: rect.Row + pageButtonsRow, Width: width, Height: 1},
		look.Left, look.Right, pal)
}

// PageGaps returns the blank rows of the wait for the user on a page in the order a short area
// leaves them out.
//
// Returns:
//   - []int: the rows, counted from the top border.
func PageGaps() []int {
	return []int{pageButtonsRow - 1, 1, form.Top + 1, pageButtonsRow + 1}
}
