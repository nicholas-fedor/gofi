// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"strings"

	"github.com/nicholas-fedor/gofi/internal/source/youtube/google"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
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

// formRow is one row of the dialog's form, a way to reach the account the user checks on
// its own.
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
	// googleCodePadding is the blank cells either side of the Google code in its box.
	googleCodePadding = 5
)

// clickMenu takes a click on the open picker menu: an entry chooses it, and the box between the
// entries does nothing. A click anywhere else closes the menu.
//
// Parameters:
//   - at: the place in the focus order the click hit.
//
// Returns:
//   - bool: whether the click was the menu's.
func (d *Dialog) clickMenu(at int) bool {
	switch {
	case at >= menuItems && d.menu.open:
		d.pick(at - menuItems)

		return true
	case at == menuControl:
		return true
	default:
		d.menu.open = false

		return false
	}
}

// Draw draws the dialog in the middle of area: the form, or the Google code while it shows.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *Dialog) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	if d.showsCode() {
		d.drawCode(cv, area, pal)

		return
	}

	box := dialog.DrawBox(cv, area, d.title, dialogWidth, dialogHeight+d.top(), pal)
	col, width := box.Col+dialog.Inset, box.Width-dialog.Insets

	status := d.status
	if status.Tone == form.ToneNone {
		status = d.probe
	}

	form.DrawStatus(cv, col, box.Row+form.Top, width, &status, pal)

	if d.editing != "" {
		row := box.Row + nameRow

		cv.Text(col, row, form.NameCopy, pal.Style(theme.TextMuted, theme.Surface, false), width)
		cv.Mark(col, row, width, 1, dialog.ControlZone{Index: nameControl})
		form.DrawField(cv, &layout.Rect{Col: col, Row: row + 1, Width: width, Height: 1}, &form.Field{
			Tag: dialog.ControlZone{Index: nameControl}, Input: &d.name, Label: form.NameCopy,
			Focused: d.focus == nameControl,
		}, pal)
	}

	for _, way := range formRows() {
		way.row += d.top()
		d.drawChoice(cv, &box, &way, pal)
	}

	d.drawCookies(cv, &box, pal)
	d.drawClient(cv, &box, pal)

	action := signindialog.AddSourceCopy
	if d.editing != "" {
		action = dialog.SaveCopy
	}

	buttons := layout.Rect{Col: col, Row: box.Row + buttonsRow + d.top(), Width: width, Height: 1}

	form.DrawButtonRow(cv, &buttons, nil, []form.Button{
		{
			Tag: dialog.ControlZone{Index: cancelControl}, Label: dialog.CancelCopy, Kind: form.ButtonPlain,
			Focused: d.focus == cancelControl,
		},
		{
			Tag: dialog.ControlZone{Index: addControl}, Label: action, Kind: form.ButtonPrimary,
			Focused: d.focus == addControl,
		},
	}, pal)

	if (d.focus == browserControl || d.focus == profileControl) && !d.menu.open {
		cv.Text(col, buttons.Row, canvas.Fit(pickerKeysCopy, width), pal.Style(theme.TextDim, theme.Surface, false), -1)
	}
}

// Gaps returns the dialog's blank rows in the order a short area leaves them out. On the form
// they are the one below the buttons, the one below the top border, the one below the status
// line, an edit's one under the Name field, and last the one under the Google account's fields,
// which holds their line only while one has focus, whose caret still shows it, so the form fits
// the compact layout's 15 rows. While the code shows, they are the Link Plex dialog's.
//
// Returns:
//   - []int: the rows, counted from the top border.
func (d *Dialog) Gaps() []int {
	if d.showsCode() {
		buttons := signindialog.CodeStatusRow + form.StatusToButtons

		return []int{
			buttons - 1, 1, form.Top + 1, signindialog.CodeStatusRow + 1,
			signindialog.CodeRow + signindialog.CodeRows, buttons + 1,
		}
	}

	top := d.top()
	gaps := []int{buttonsRow + top + 1, 1, form.Top + 1}

	if d.editing != "" {
		gaps = append(gaps, nameRow+nameRows-1)
	}

	return append(gaps, buttonsRow+top-1)
}

// drawChoice draws one row: its check box, filled in the accent while checked and empty in
// text-dim while not, its title in bold, underlined while it has focus, and its note below. A
// click on it checks or unchecks it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the dialog's box.
//   - way: the way.
//   - pal: the styles to draw with.
func (d *Dialog) drawChoice(cv *canvas.Canvas, box *layout.Rect, way *formRow, pal *style.Palette) {
	col, row := box.Col+dialog.Inset, box.Row+way.row
	text, width := col+choiceTextInset, box.Width-dialog.Insets-choiceTextInset

	mark, tone := style.GlyphUnchecked, theme.TextDim
	if d.checked(way.control) {
		mark, tone = style.GlyphChecked, theme.Accent
	}

	title := pal.Style(theme.Text, theme.Surface, true)

	title.Underline = d.focus == way.control

	cv.Text(col+1, row, mark, pal.Style(tone, theme.Surface, false), 1)
	cv.Text(text, row, canvas.Fit(way.title, width), title, width)
	cv.Text(text, row+1, canvas.Fit(way.note, width), pal.Style(theme.TextDim, theme.Surface, false), width)
	cv.Mark(col, row, width+choiceTextInset, style.BorderCells, dialog.ControlZone{Index: way.control})
}

// drawClient draws the Client ID and Client secret fields under the Google account.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the dialog's box.
//   - pal: the styles to draw with.
func (d *Dialog) drawClient(cv *canvas.Canvas, box *layout.Rect, pal *style.Palette) {
	left, right := choiceFields(box, box.Row+googleRow+d.top()+choiceLabelsRow)
	tones := d.tonesOf(googleControl)

	drawChoiceLabel(cv, &left, signindialog.ClientIDCopy, tones.label, clientIDControl, pal)
	drawChoiceLabel(cv, &right, signindialog.ClientSecretCopy, tones.label, secretControl, pal)
	d.drawChoiceField(cv, &left, &d.clientID, clientIDControl, tones.value, pal)
	d.drawChoiceField(cv, &right, &d.clientSecret, secretControl, tones.value, pal)
	d.drawKeptSecret(cv, &right, pal)
}

// drawChoiceField draws a text field of a row below its label: with the caret and its line while
// it has focus, and otherwise its text from the start, cut short with an ellipsis, in tone.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - label: the label's place, whose row the field's fill follows.
//   - field: the field.
//   - control: its place in the focus order.
//   - tone: the color of its text, as tonesOf gives it.
//   - pal: the styles to draw with.
func (d *Dialog) drawChoiceField(
	cv *canvas.Canvas, label *layout.Rect, field *form.Input, control int, tone theme.Token, pal *style.Palette,
) {
	fill := layout.Rect{Col: label.Col, Row: label.Row + 1, Width: label.Width, Height: 1}
	cv.Mark(fill.Col, fill.Row, fill.Width, 1, dialog.ControlZone{Index: control})

	if d.focus == control {
		form.DrawFocusedInput(cv, &fill, field, pal)

		return
	}

	cv.Fill(fill.Col, fill.Row, fill.Width, 1, pal.Style(theme.Text, theme.SurfaceAlt, false))

	before, after := field.Shown()
	room := fill.Width - form.TextInset - 1

	cv.Text(fill.Col+form.TextInset, fill.Row, canvas.Fit(before+after, room), pal.Style(tone, theme.SurfaceAlt, false),
		room)
}

// drawCode draws the dialog while the Google code shows, as the Link Plex dialog draws its code:
// the line that names Google's device page, the code as Google gives it in its box, the status
// line with the countdown, and Copy link and Cancel. Without a code, such as while Google is
// asked for one or once signing in again stopped, the status line says why.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *Dialog) drawCode(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	box := dialog.DrawBox(cv, area, d.title, signindialog.CodeWidth, signindialog.CodeHeight, pal)
	col, width := box.Col+dialog.Inset, box.Width-dialog.Insets

	page := strings.TrimPrefix(google.DevicePage, httpsScheme)
	if d.page != "" {
		page = d.page
	}

	signindialog.DrawLinkIntro(cv, &box, goToCopy, page, signindialog.EnterCopy, pal)

	status := d.status

	if d.code != "" && d.phase == phaseWaiting {
		signindialog.DrawCodeText(cv, &box, box.Row+signindialog.CodeRow, d.code, googleCodePadding, pal)

		left := format.Countdown(d.expires.Sub(d.deps.Now()))

		status = form.Status{
			Text: signindialog.WaitingCopy + style.Separator + signindialog.ExpiresCopy + left, Tone: form.ToneBusy,
		}
	}

	form.DrawStatus(cv, col, box.Row+signindialog.CodeStatusRow, width, &status, pal)

	buttons := layout.Rect{
		Col: col, Row: box.Row + signindialog.CodeStatusRow + form.StatusToButtons, Width: width, Height: 1,
	}
	form.DrawButtonRow(cv, &buttons,
		[]form.Button{{
			Tag: dialog.ControlZone{Index: copyControl}, Label: signindialog.CopyLinkCopy, Kind: form.ButtonSecondary,
			Focused: d.focus == copyControl,
		}},
		[]form.Button{{
			Tag: dialog.ControlZone{Index: codeCancelControl}, Label: dialog.CancelCopy, Kind: form.ButtonPlain,
			Focused: d.focus == codeCancelControl,
		}}, pal)
}

// tonesOf returns the colors of a row's fields: muted labels, the body text and a muted arrow
// while the row is checked, and dim while it is not.
//
// Parameters:
//   - control: the row's place in the focus order.
//
// Returns:
//   - choiceTones: the colors.
func (d *Dialog) tonesOf(control int) choiceTones {
	if d.checked(control) {
		return choiceTones{label: theme.TextMuted, value: theme.Text, arrow: theme.TextMuted}
	}

	return choiceTones{label: theme.TextDim, value: theme.TextDim, arrow: theme.TextDim}
}

// formRows returns the rows of the form, in the board's order.
//
// Returns:
//   - []choice: the browser cookies and the Google account.
func formRows() []formRow {
	return []formRow{
		{title: cookiesCopy, note: cookiesNote, control: cookiesControl, row: cookiesRow},
		{title: googleCopy, note: googleNote, control: googleControl, row: googleRow},
	}
}
