// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources/youtube/google"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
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

// youtubeChoice is one row of the dialog's form, a way to reach the account the user checks on
// its own.
type youtubeChoice struct {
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
	// youtubeWidth is the form's width, borders included.
	youtubeWidth = 64
	// youtubeHeight is the form's height, borders included.
	youtubeHeight = 17
	// youtubeNameRow is the row of an edit's Name label, above the rows it moves down.
	youtubeNameRow = 4
	// youtubeCookiesRow is the row of the Browser cookies row.
	youtubeCookiesRow = 4
	// youtubeGoogleRow is the row of the Google account row.
	youtubeGoogleRow = 9
	// youtubeButtonsRow is the row of Cancel and Add source.
	youtubeButtonsRow = 14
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

// Click focuses the control at a place in the focus order and presses it when it is a button or
// a row, as enter does, so a click on a row checks or unchecks it. A click on a field of an
// unchecked row checks the row, a click on a picker opens its menu, and a click on an entry of
// the open menu chooses it. A click elsewhere closes the menu.
//
// Parameters:
//   - at: the control's place in the focus order.
//
// Returns:
//   - tea.Cmd: the command the press starts, or nil.
//   - bool: whether the dialog closed.
func (d *youtubeDialog) Click(at int) (tea.Cmd, bool) {
	if d.showsCode() {
		if at != youtubeCopyControl && at != youtubeCodeCancelControl {
			return nil, false
		}

		d.focus = at

		return d.press()
	}

	if d.clickMenu(at) {
		return nil, false
	}

	switch at {
	case youtubeBrowserControl, youtubeProfileControl:
		d.check(at)

		d.focus = at
		d.openMenu()

		return nil, false
	case youtubeClientIDControl, youtubeSecretControl:
		d.check(at)
	case youtubeNameControl:
		// The name is a field, which a click focuses.
	case youtubeCookiesControl, youtubeGoogleControl, youtubeCancelControl, youtubeAddControl:
		d.focus = at

		return d.press()
	default:
		return nil, false
	}

	d.focus = at

	return nil, false
}

// clickMenu takes a click on the open picker menu: an entry chooses it, and the box between the
// entries does nothing. A click anywhere else closes the menu.
//
// Parameters:
//   - at: the place in the focus order the click hit.
//
// Returns:
//   - bool: whether the click was the menu's.
func (d *youtubeDialog) clickMenu(at int) bool {
	switch {
	case at >= youtubeMenuItems && d.menu.open:
		d.pick(at - youtubeMenuItems)

		return true
	case at == youtubeMenuControl:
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
func (d *youtubeDialog) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	if d.showsCode() {
		d.drawCode(cv, area, pal)

		return
	}

	box := dialog.DrawBox(cv, area, d.title, youtubeWidth, youtubeHeight+d.top(), pal)
	col, width := box.Col+dialog.Inset, box.Width-dialog.Insets

	status := d.status
	if status.Tone == form.ToneNone {
		status = d.probe
	}

	form.DrawStatus(cv, col, box.Row+form.Top, width, &status, pal)

	if d.editing != "" {
		row := box.Row + youtubeNameRow

		cv.Text(col, row, stationNameCopy, pal.Style(theme.TextMuted, theme.Surface, false), width)
		cv.Mark(col, row, width, 1, formZone{index: youtubeNameControl})
		form.DrawField(cv, &layout.Rect{Col: col, Row: row + 1, Width: width, Height: 1}, &form.Field{
			Tag: formZone{index: youtubeNameControl}, Input: &d.name, Label: stationNameCopy,
			Focused: d.focus == youtubeNameControl,
		}, pal)
	}

	for _, choice := range youtubeChoices() {
		choice.row += d.top()
		d.drawChoice(cv, &box, &choice, pal)
	}

	d.drawCookies(cv, &box, pal)
	d.drawClient(cv, &box, pal)

	action := addSourceCopy
	if d.editing != "" {
		action = saveCopy
	}

	buttons := layout.Rect{Col: col, Row: box.Row + youtubeButtonsRow + d.top(), Width: width, Height: 1}

	form.DrawButtonRow(cv, &buttons, nil, []form.Button{
		{
			Tag: formZone{index: youtubeCancelControl}, Label: dialog.CancelCopy, Kind: form.ButtonPlain,
			Focused: d.focus == youtubeCancelControl,
		},
		{
			Tag: formZone{index: youtubeAddControl}, Label: action, Kind: form.ButtonPrimary,
			Focused: d.focus == youtubeAddControl,
		},
	}, pal)

	if (d.focus == youtubeBrowserControl || d.focus == youtubeProfileControl) && !d.menu.open {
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
func (d *youtubeDialog) Gaps() []int {
	if d.showsCode() {
		buttons := plexStatusRow + form.StatusToButtons

		return []int{buttons - 1, 1, form.Top + 1, plexStatusRow + 1, plexCodeRow + codeBoxRows, buttons + 1}
	}

	top := d.top()
	gaps := []int{youtubeButtonsRow + top + 1, 1, form.Top + 1}

	if d.editing != "" {
		gaps = append(gaps, youtubeNameRow+youtubeNameRows-1)
	}

	return append(gaps, youtubeButtonsRow+top-1)
}

// drawChoice draws one row: its check box, filled in the accent while checked and empty in
// text-dim while not, its title in bold, underlined while it has focus, and its note below. A
// click on it checks or unchecks it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the dialog's box.
//   - choice: the way.
//   - pal: the styles to draw with.
func (d *youtubeDialog) drawChoice(cv *canvas.Canvas, box *layout.Rect, choice *youtubeChoice, pal *style.Palette) {
	col, row := box.Col+dialog.Inset, box.Row+choice.row
	text, width := col+choiceTextInset, box.Width-dialog.Insets-choiceTextInset

	mark, tone := style.GlyphUnchecked, theme.TextDim
	if d.checked(choice.control) {
		mark, tone = style.GlyphChecked, theme.Accent
	}

	title := pal.Style(theme.Text, theme.Surface, true)

	title.Underline = d.focus == choice.control

	cv.Text(col+1, row, mark, pal.Style(tone, theme.Surface, false), 1)
	cv.Text(text, row, canvas.Fit(choice.title, width), title, width)
	cv.Text(text, row+1, canvas.Fit(choice.note, width), pal.Style(theme.TextDim, theme.Surface, false), width)
	cv.Mark(col, row, width+choiceTextInset, style.BorderCells, formZone{index: choice.control})
}

// drawClient draws the Client ID and Client secret fields under the Google account.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the dialog's box.
//   - pal: the styles to draw with.
func (d *youtubeDialog) drawClient(cv *canvas.Canvas, box *layout.Rect, pal *style.Palette) {
	left, right := choiceFields(box, box.Row+youtubeGoogleRow+d.top()+choiceLabelsRow)
	tones := d.tonesOf(youtubeGoogleControl)

	drawChoiceLabel(cv, &left, clientIDCopy, tones.label, youtubeClientIDControl, pal)
	drawChoiceLabel(cv, &right, clientSecretCopy, tones.label, youtubeSecretControl, pal)
	d.drawChoiceField(cv, &left, &d.clientID, youtubeClientIDControl, tones.value, pal)
	d.drawChoiceField(cv, &right, &d.clientSecret, youtubeSecretControl, tones.value, pal)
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
func (d *youtubeDialog) drawChoiceField(
	cv *canvas.Canvas, label *layout.Rect, field *form.Input, control int, tone theme.Token, pal *style.Palette,
) {
	fill := layout.Rect{Col: label.Col, Row: label.Row + 1, Width: label.Width, Height: 1}
	cv.Mark(fill.Col, fill.Row, fill.Width, 1, formZone{index: control})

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
func (d *youtubeDialog) drawCode(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	box := dialog.DrawBox(cv, area, d.title, plexWidth, plexHeight, pal)
	col, width := box.Col+dialog.Inset, box.Width-dialog.Insets

	page := strings.TrimPrefix(google.DevicePage, httpsScheme)
	if d.link != nil {
		page = d.link.Page()
	}

	drawLinkIntro(cv, &box, goToCopy, page, plexEnterCopy, pal)

	status := d.status

	if d.link != nil && d.phase == youtubeWaiting {
		drawCodeText(cv, &box, box.Row+plexCodeRow, d.link.Code(), googleCodePadding, pal)

		status = form.Status{
			Text: plexWaitingCopy + style.Separator + plexExpiresCopy + format.Countdown(d.expires.Sub(d.now())),
			Tone: form.ToneBusy,
		}
	}

	form.DrawStatus(cv, col, box.Row+plexStatusRow, width, &status, pal)

	buttons := layout.Rect{Col: col, Row: box.Row + plexStatusRow + form.StatusToButtons, Width: width, Height: 1}
	form.DrawButtonRow(cv, &buttons,
		[]form.Button{{
			Tag: formZone{index: youtubeCopyControl}, Label: copyLinkCopy, Kind: form.ButtonSecondary,
			Focused: d.focus == youtubeCopyControl,
		}},
		[]form.Button{{
			Tag: formZone{index: youtubeCodeCancelControl}, Label: dialog.CancelCopy, Kind: form.ButtonPlain,
			Focused: d.focus == youtubeCodeCancelControl,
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
func (d *youtubeDialog) tonesOf(control int) choiceTones {
	if d.checked(control) {
		return choiceTones{label: theme.TextMuted, value: theme.Text, arrow: theme.TextMuted}
	}

	return choiceTones{label: theme.TextDim, value: theme.TextDim, arrow: theme.TextDim}
}

// youtubeChoices returns the rows of the form, in the board's order.
//
// Returns:
//   - []youtubeChoice: the browser cookies and the Google account.
func youtubeChoices() []youtubeChoice {
	return []youtubeChoice{
		{title: cookiesCopy, note: cookiesNote, control: youtubeCookiesControl, row: youtubeCookiesRow},
		{title: googleCopy, note: googleNote, control: youtubeGoogleControl, row: youtubeGoogleRow},
	}
}
