// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
)

// choiceTones are the colors of a row's fields, as its board draws them.
type choiceTones struct {
	// label colors the labels.
	label theme.Token
	// value colors the fields' text and the chosen browser.
	value theme.Token
	// arrow colors the browser picker's arrow.
	arrow theme.Token
}

// formRow is one row of the dialog's form, a way to sign in that the user checks on its own.
type formRow struct {
	// title names the way.
	title string
	// note says what it does.
	note string
	// control is the row's place in the focus order.
	control int
	// row is the row's line, counted from the top border.
	row int
}

// Layout of the Add YouTube dialog, from its boards.
const (
	// dialogWidth is the form's width, borders included.
	dialogWidth = 64
	// dialogHeight is the form's height, borders included.
	dialogHeight = 17
	// nameRow is the row of an edit's Name label, above the rows it moves down.
	nameRow = 4
	// nameRows is how many rows the Name field adds above the rows: its label, its fill, and
	// the row its line shows on while it has focus.
	nameRows = form.Stride
	// cookiesRow is the row of the Browser cookies row.
	cookiesRow = 4
	// googleRow is the row of the Google account row.
	googleRow = 9
	// buttonsRow is the row of Cancel and Add source.
	buttonsRow = 14
	// choiceTextInset is how far a row's title, note and fields start from the dialog's inset:
	// its check box, one cell in, and a space.
	choiceTextInset = 3
	// choiceLabelsRow is the row of a row's labels, below its title.
	choiceLabelsRow = 2
	// fieldsGap is the blank cells between a row's two fields.
	fieldsGap = 2
	// pickerArrowInset is how far the picker's arrow sits from the end of its fill.
	pickerArrowInset = 2
)

// clickMenu takes a click on the open picker menu: an entry chooses it, and the box between the
// entries does nothing. A click anywhere else closes the menu.
//
// Parameters:
//   - at: the place in the focus order the click hit.
//
// Returns:
//   - bool: whether the click was the menu's.
func (f *Form) clickMenu(at int) bool {
	switch {
	case at >= menuItems && f.menu.open:
		f.pick(at - menuItems)

		return true
	case at == menuControl:
		return true
	default:
		f.menu.open = false

		return false
	}
}

// Draw draws the form in the middle of area. It draws the status line, which shows what the check
// of yt-dlp found while the dialog's own is blank. It also draws an edit's Name, the two rows with
// their fields, and Cancel and Add source, or an edit's Save.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - title: the dialog's title.
//   - pal: the styles to draw with.
func (f *Form) Draw(cv *canvas.Canvas, area *layout.Rect, title string, pal *style.Palette) {
	rect := box.DrawBox(cv, area, title, dialogWidth, dialogHeight+f.top(), pal)
	col, width := rect.Col+box.Inset, rect.Width-box.Insets

	status := *f.status
	if status.Tone == form.ToneNone {
		status = f.probe
	}

	form.DrawStatus(cv, col, rect.Row+form.Top, width, &status, pal)

	if f.editing != "" {
		row := rect.Row + nameRow

		cv.Text(col, row, form.NameCopy, pal.Style(theme.TextMuted, theme.Surface, false), width)
		cv.Mark(col, row, width, 1, dialog.ControlZone{Index: nameControl})
		form.DrawField(cv, &layout.Rect{Col: col, Row: row + 1, Width: width, Height: 1}, &form.Field{
			Tag: dialog.ControlZone{Index: nameControl}, Input: &f.name, Label: form.NameCopy,
			Focused: f.focus == nameControl, Width: 0, Beside: false,
		}, pal)
	}

	for _, way := range formRows() {
		way.row += f.top()
		f.drawChoice(cv, &rect, &way, pal)
	}

	f.drawCookies(cv, &rect, pal)
	f.drawClient(cv, &rect, pal)

	action := caption.AddSourceLabel
	if f.editing != "" {
		action = box.SaveCopy
	}

	buttons := layout.Rect{Col: col, Row: rect.Row + buttonsRow + f.top(), Width: width, Height: 1}

	form.DrawButtonRow(cv, &buttons, nil, []form.Button{
		{
			Tag: dialog.ControlZone{Index: cancelControl}, Label: box.CancelCopy, Kind: form.ButtonPlain,
			Focused: f.focus == cancelControl,
		},
		{
			Tag: dialog.ControlZone{Index: addControl}, Label: action, Kind: form.ButtonPrimary,
			Focused: f.focus == addControl,
		},
	}, pal)

	if (f.focus == browserControl || f.focus == profileControl) && !f.menu.open {
		cv.Text(col, buttons.Row, canvas.Fit(pickerKeysCopy, width), pal.Style(theme.TextDim, theme.Surface, false), -1)
	}
}

// Gaps returns the form's blank rows in the order a short area leaves them out. Leaving them out
// fits the form into the compact layout's 15 rows. The rows are these:
//   - the one below the buttons.
//   - the one below the top border.
//   - the one below the status line.
//   - an edit's one under the Name field.
//   - last, the one under the Google account's fields. It holds their line only while one has
//     focus, and that field's caret still shows the focus.
//
// Returns:
//   - []int: the rows, counted from the top border.
func (f *Form) Gaps() []int {
	top := f.top()
	gaps := []int{buttonsRow + top + 1, 1, form.Top + 1}

	if f.editing != "" {
		gaps = append(gaps, nameRow+nameRows-1)
	}

	return append(gaps, buttonsRow+top-1)
}

// top returns how many rows an edit's Name field adds above the rows.
//
// Returns:
//   - int: 3 for an edit, the Name label, its fill and the row of its line, or 0.
func (f *Form) top() int {
	if f.editing != "" {
		return nameRows
	}

	return 0
}

// drawChoice draws one row. Its check box is filled in the accent while checked and empty in
// text-dim while not. Its title is in bold, and underlined while it has focus. Its note shows
// below. A click on it checks or unchecks it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - rect: the dialog's box.
//   - way: the way.
//   - pal: the styles to draw with.
func (f *Form) drawChoice(cv *canvas.Canvas, rect *layout.Rect, way *formRow, pal *style.Palette) {
	col, row := rect.Col+box.Inset, rect.Row+way.row
	text, width := col+choiceTextInset, rect.Width-box.Insets-choiceTextInset

	mark, tone := style.GlyphUnchecked, theme.TextDim
	if f.checked(way.control) {
		mark, tone = style.GlyphChecked, theme.Accent
	}

	title := pal.Style(theme.Text, theme.Surface, true)

	title.Underline = f.focus == way.control

	cv.Text(col+1, row, mark, pal.Style(tone, theme.Surface, false), 1)
	cv.Text(text, row, canvas.Fit(way.title, width), title, width)
	cv.Text(text, row+1, canvas.Fit(way.note, width), pal.Style(theme.TextDim, theme.Surface, false), width)
	cv.MarkHover(col, row, width+choiceTextInset, style.BorderCells, dialog.ControlZone{Index: way.control})
}

// drawClient draws the Client ID and Client secret fields under the Google account.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - rect: the dialog's box.
//   - pal: the styles to draw with.
func (f *Form) drawClient(cv *canvas.Canvas, rect *layout.Rect, pal *style.Palette) {
	left, right := choiceFields(rect, rect.Row+googleRow+f.top()+choiceLabelsRow)
	tones := f.tonesOf(googleControl)

	drawChoiceLabel(cv, &left, signindialog.ClientIDCopy, tones.label, clientIDControl, pal)
	drawChoiceLabel(cv, &right, signindialog.ClientSecretCopy, tones.label, secretControl, pal)
	f.drawChoiceField(cv, &left, &f.clientID, clientIDControl, tones.value, pal)
	f.drawChoiceField(cv, &right, &f.clientSecret, secretControl, tones.value, pal)
	f.drawKeptSecret(cv, &right, pal)
}

// drawChoiceField draws a text field of a row below its label: with the caret and its line while
// it has focus, and otherwise its text from the start, cut short with an ellipsis, in tone.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - label: the label's place, whose row the field's fill follows.
//   - field: the field.
//   - control: its place in the focus order.
//   - tone: the color of its text, which is dim while the field's row is not checked.
//   - pal: the styles to draw with.
func (f *Form) drawChoiceField(
	cv *canvas.Canvas, label *layout.Rect, field *form.Input, control int, tone theme.Token, pal *style.Palette,
) {
	fill := layout.Rect{Col: label.Col, Row: label.Row + 1, Width: label.Width, Height: 1}
	cv.Mark(fill.Col, fill.Row, fill.Width, 1, dialog.ControlZone{Index: control})

	if f.focus == control {
		form.DrawFocusedInput(cv, &fill, field, pal)

		return
	}

	cv.Fill(fill.Col, fill.Row, fill.Width, 1, pal.Style(theme.Text, theme.SurfaceAlt, false))

	before, after := field.Shown()
	room := fill.Width - form.TextInset - 1

	cv.Text(fill.Col+form.TextInset, fill.Row, canvas.Fit(before+after, room), pal.Style(tone, theme.SurfaceAlt, false),
		room)
}

// tonesOf returns the colors of a row's fields: muted labels, the body text and a muted arrow
// while the row is checked, and dim while it is not.
//
// Parameters:
//   - control: the row's place in the focus order.
//
// Returns:
//   - choiceTones: the colors.
func (f *Form) tonesOf(control int) choiceTones {
	if f.checked(control) {
		return choiceTones{label: theme.TextMuted, value: theme.Text, arrow: theme.TextMuted}
	}

	return choiceTones{label: theme.TextDim, value: theme.TextDim, arrow: theme.TextDim}
}

// formRows returns the rows of the form, in the board's order.
//
// Returns:
//   - []formRow: the browser cookies and the Google account.
func formRows() []formRow {
	return []formRow{
		{title: cookiesCopy, note: cookiesNote, control: cookiesControl, row: cookiesRow},
		{title: googleCopy, note: googleNote, control: googleControl, row: googleRow},
	}
}

// drawKeptSecret writes unchanged in text-dim in the empty Client secret field of a source that
// keeps a Google sign-in, away from the focus, as the Edit dialogs of the servers show a stored
// password.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - label: the Client secret label's place, whose row the field follows.
//   - pal: the styles to draw with.
func (f *Form) drawKeptSecret(cv *canvas.Canvas, label *layout.Rect, pal *style.Palette) {
	if !f.kept || !f.google || !f.clientSecret.Empty() || f.focus == secretControl {
		return
	}

	room := label.Width - form.TextInset - 1

	cv.Text(label.Col+form.TextInset, label.Row+1, canvas.Fit(form.UnchangedCopy, room),
		pal.Style(theme.TextDim, theme.SurfaceAlt, false), room)
}
