// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/google"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// choiceTones are the colors of a way's fields, as its board draws them.
type choiceTones struct {
	// label colors the labels.
	label theme.Token
	// value colors the fields' text and the chosen browser.
	value theme.Token
	// arrow colors the browser picker's arrow.
	arrow theme.Token
}

// youtubeChoice is one way to reach the account, as the dialog's form draws it.
type youtubeChoice struct {
	// title names the way.
	title string
	// note says what it does.
	note string
	// mode is the way.
	mode youtube.Mode
	// control is its choice's place in the focus order.
	control int
	// row is the row of its choice, counted from the top border.
	row int
}

// Layout of the Add YouTube dialog, from its boards.
const (
	// youtubeWidth is the form's width, borders included.
	youtubeWidth = 64
	// youtubeHeight is the form's height, borders included.
	youtubeHeight = 20
	// youtubeNoneRow is the row of the choice of no account.
	youtubeNoneRow = 4
	// youtubeCookiesRow is the row of the choice of the browser cookies.
	youtubeCookiesRow = 7
	// youtubeGoogleRow is the row of the choice of the Google account.
	youtubeGoogleRow = 12
	// youtubeButtonsRow is the row of Cancel and Add source.
	youtubeButtonsRow = 17
	// choiceTextInset is how far a choice's title, note and fields start from the dialog's
	// inset: its mark, one cell in, and a space.
	choiceTextInset = 3
	// choiceLabelsRow is the row of a choice's labels, below its choice.
	choiceLabelsRow = 2
	// fieldsGap is the blank cells between a choice's two fields.
	fieldsGap = 2
	// pickerArrowInset is how far the picker's arrow sits from the end of its fill.
	pickerArrowInset = 2
	// googleCodePadding is the blank cells either side of the Google code in its box.
	googleCodePadding = 5
)

// click focuses the control at a place in the focus order and presses it when it is a button or
// a choice, as enter does. A click on a field of a way not chosen yet chooses the way.
//
// Parameters:
//   - at: the control's place in the focus order.
//
// Returns:
//   - tea.Cmd: the command the press starts, or nil.
//   - bool: whether the dialog closed.
func (d *youtubeDialog) click(at int) (tea.Cmd, bool) {
	if d.showsCode() {
		if at != youtubeCopyControl && at != youtubeCodeCancelControl {
			return nil, false
		}

		d.focus = at

		return d.press()
	}

	switch at {
	case youtubeBrowserControl, youtubeProfileControl:
		d.choose(youtube.ModeCookies)
	case youtubeClientIDControl, youtubeSecretControl:
		d.choose(youtube.ModeGoogle)
	case youtubeNoneControl, youtubeCookiesControl, youtubeGoogleControl, youtubeCancelControl, youtubeAddControl:
		d.focus = at

		return d.press()
	default:
		return nil, false
	}

	d.focus = at

	return nil, false
}

// draw draws the dialog in the middle of area: the form, or the Google code while it shows.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *youtubeDialog) draw(cv *canvas.Canvas, area *rect, pal *palette) {
	if d.showsCode() {
		d.drawCode(cv, area, pal)

		return
	}

	box := drawFlowDialog(cv, area, d.title, youtubeWidth, youtubeHeight, pal)
	col, width := box.col+dialogInset, box.width-dialogInsets

	status := d.status
	if status.tone == toneNone {
		status = d.probe
	}

	drawStatus(cv, col, box.row+formTop, width, &status, pal)

	for _, choice := range youtubeChoices() {
		d.drawChoice(cv, &box, &choice, pal)
	}

	d.drawCookies(cv, &box, pal)
	d.drawClient(cv, &box, pal)

	drawButtonRow(cv, &rect{col: col, row: box.row + youtubeButtonsRow, width: width, height: 1}, nil,
		[]button{
			{
				tag: formZone{index: youtubeCancelControl}, label: cancelCopy, kind: buttonPlain,
				focused: d.focus == youtubeCancelControl,
			},
			{
				tag: formZone{index: youtubeAddControl}, label: addSourceCopy, kind: buttonPrimary,
				focused: d.focus == youtubeAddControl,
			},
		}, pal)
}

// gaps returns the dialog's blank rows in the order a short area leaves them out. On the form
// they are the one below the buttons, the one below the top border, the one below the status
// line, the one between no account and the browser cookies, and last the one under the Google
// account's fields, which holds their line only while one has focus, whose caret still shows it,
// so the form fits the compact layout's 15 rows. While the code shows, they are the Link Plex
// dialog's.
//
// Returns:
//   - []int: the rows, counted from the top border.
func (d *youtubeDialog) gaps() []int {
	if d.showsCode() {
		buttons := plexStatusRow + statusToButtons

		return []int{buttons - 1, 1, formTop + 1, plexStatusRow + 1, plexCodeRow + codeBoxRows, buttons + 1}
	}

	return []int{youtubeButtonsRow + 1, 1, formTop + 1, youtubeCookiesRow - 1, youtubeButtonsRow - 1}
}

// drawChoice draws one way to reach the account: its mark, filled in the accent once chosen, its
// title in bold, underlined while it has focus, and its note below. A click on it chooses it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the dialog's box.
//   - choice: the way.
//   - pal: the styles to draw with.
func (d *youtubeDialog) drawChoice(cv *canvas.Canvas, box *rect, choice *youtubeChoice, pal *palette) {
	col, row := box.col+dialogInset, box.row+choice.row
	text, width := col+choiceTextInset, box.width-dialogInsets-choiceTextInset

	mark, tone := glyphNotChosen, theme.TextDim
	if d.mode == choice.mode {
		mark, tone = glyphChosen, theme.Accent
	}

	title := pal.style(theme.Text, theme.Surface, true)

	title.Underline = d.focus == choice.control

	cv.Text(col+1, row, mark, pal.style(tone, theme.Surface, false), 1)
	cv.Text(text, row, canvas.Fit(choice.title, width), title, width)
	cv.Text(text, row+1, canvas.Fit(choice.note, width), pal.style(theme.TextDim, theme.Surface, false), width)
	cv.Mark(col, row, width+choiceTextInset, borderCells, formZone{index: choice.control})
}

// drawCookies draws the browser picker and the Profile field under the browser cookies.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the dialog's box.
//   - pal: the styles to draw with.
func (d *youtubeDialog) drawCookies(cv *canvas.Canvas, box *rect, pal *palette) {
	left, right := choiceFields(box, box.row+youtubeCookiesRow+choiceLabelsRow)
	tones := d.tonesOf(youtube.ModeCookies)

	drawChoiceLabel(cv, &left, browserCopy, tones.label, youtubeBrowserControl, pal)
	drawChoiceLabel(cv, &right, profileCopy, tones.label, youtubeProfileControl, pal)

	fill := rect{col: left.col, row: left.row + 1, width: left.width, height: 1}
	cv.Fill(fill.col, fill.row, fill.width, 1, pal.style(theme.Text, theme.SurfaceAlt, false))
	cv.Mark(fill.col, fill.row, fill.width, 1, formZone{index: youtubeBrowserControl})

	room := fill.width - fieldTextInset - pickerArrowInset - 1
	name := canvas.Fit(youtube.BrowserTitle(d.browsers[d.browser]), room)

	cv.Text(fill.col+fieldTextInset, fill.row, name, pal.style(tones.value, theme.SurfaceAlt, false), room)
	cv.Text(fill.col+fill.width-pickerArrowInset, fill.row, strings.TrimSpace(menuArrow),
		pal.style(tones.arrow, theme.SurfaceAlt, false), 1)

	if d.focus == youtubeBrowserControl {
		drawFocusLine(cv, &fill, pal)
	}

	d.drawChoiceField(cv, &right, &d.profile, youtubeProfileControl, tones.value, pal)
}

// drawClient draws the Client ID and Client secret fields under the Google account.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the dialog's box.
//   - pal: the styles to draw with.
func (d *youtubeDialog) drawClient(cv *canvas.Canvas, box *rect, pal *palette) {
	left, right := choiceFields(box, box.row+youtubeGoogleRow+choiceLabelsRow)
	tones := d.tonesOf(youtube.ModeGoogle)

	drawChoiceLabel(cv, &left, clientIDCopy, tones.label, youtubeClientIDControl, pal)
	drawChoiceLabel(cv, &right, clientSecretCopy, tones.label, youtubeSecretControl, pal)
	d.drawChoiceField(cv, &left, &d.clientID, youtubeClientIDControl, tones.value, pal)
	d.drawChoiceField(cv, &right, &d.clientSecret, youtubeSecretControl, tones.value, pal)
}

// drawChoiceField draws a text field of a way below its label: with the caret and its line while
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
	cv *canvas.Canvas, label *rect, field *textField, control int, tone theme.Token, pal *palette,
) {
	fill := rect{col: label.col, row: label.row + 1, width: label.width, height: 1}
	cv.Mark(fill.col, fill.row, fill.width, 1, formZone{index: control})

	if d.focus == control {
		drawFocusedField(cv, &fill, field, pal)

		return
	}

	cv.Fill(fill.col, fill.row, fill.width, 1, pal.style(theme.Text, theme.SurfaceAlt, false))

	before, after := field.shown()
	room := fill.width - fieldTextInset - 1

	cv.Text(fill.col+fieldTextInset, fill.row, canvas.Fit(before+after, room), pal.style(tone, theme.SurfaceAlt, false),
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
func (d *youtubeDialog) drawCode(cv *canvas.Canvas, area *rect, pal *palette) {
	box := drawFlowDialog(cv, area, d.title, plexWidth, plexHeight, pal)
	col, width := box.col+dialogInset, box.width-dialogInsets

	page := strings.TrimPrefix(google.DevicePage, httpsScheme)
	if d.link != nil {
		page = d.link.Page()
	}

	drawLinkIntro(cv, &box, goToCopy, page, plexEnterCopy, pal)

	status := d.status

	if d.link != nil && d.phase == youtubeWaiting {
		drawCodeText(cv, &box, box.row+plexCodeRow, d.link.Code(), googleCodePadding, pal)

		status = flowStatus{
			text: plexWaitingCopy + separator + plexExpiresCopy + countdown(d.expires.Sub(d.now())), tone: toneBusy,
		}
	}

	drawStatus(cv, col, box.row+plexStatusRow, width, &status, pal)
	drawButtonRow(cv, &rect{col: col, row: box.row + plexStatusRow + statusToButtons, width: width, height: 1},
		[]button{{
			tag: formZone{index: youtubeCopyControl}, label: copyLinkCopy, kind: buttonSecondary,
			focused: d.focus == youtubeCopyControl,
		}},
		[]button{{
			tag: formZone{index: youtubeCodeCancelControl}, label: cancelCopy, kind: buttonPlain,
			focused: d.focus == youtubeCodeCancelControl,
		}}, pal)
}

// tonesOf returns the colors of a way's fields: muted labels, the body text and a muted arrow
// once the way is chosen, and dim before.
//
// Parameters:
//   - mode: the way.
//
// Returns:
//   - choiceTones: the colors.
func (d *youtubeDialog) tonesOf(mode youtube.Mode) choiceTones {
	if d.mode == mode {
		return choiceTones{label: theme.TextMuted, value: theme.Text, arrow: theme.TextMuted}
	}

	return choiceTones{label: theme.TextDim, value: theme.TextDim, arrow: theme.TextDim}
}

// youtubeChoices returns the ways to reach the account, in the board's order.
//
// Returns:
//   - []youtubeChoice: no account, the browser cookies and the Google account.
func youtubeChoices() []youtubeChoice {
	return []youtubeChoice{
		{
			title: noAccountCopy, note: noAccountNote, mode: youtube.ModeNone, control: youtubeNoneControl,
			row: youtubeNoneRow,
		},
		{
			title: cookiesCopy, note: cookiesNote, mode: youtube.ModeCookies, control: youtubeCookiesControl,
			row: youtubeCookiesRow,
		},
		{
			title: googleCopy, note: googleNote, mode: youtube.ModeGoogle, control: youtubeGoogleControl,
			row: youtubeGoogleRow,
		},
	}
}

// choiceFields returns the places of a way's two fields' labels on a row: the left one under the
// way's title, and the right one ending at the dialog's inset, fieldsGap cells after it.
//
// Parameters:
//   - box: the dialog's box.
//   - row: the labels' row.
//
// Returns:
//   - left: the left field's label.
//   - right: the right field's label.
//
//nolint:nonamedreturns // Same-type returns need names.
func choiceFields(box *rect, row int) (left, right rect) {
	col := box.col + dialogInset + choiceTextInset
	room := box.width - dialogInsets - choiceTextInset - fieldsGap
	wide := (room + 1) / halves

	return rect{col: col, row: row, width: wide, height: 1},
		rect{col: col + wide + fieldsGap, row: row, width: room - wide, height: 1}
}

// drawChoiceLabel draws a field's label in tone. A click on it focuses the field.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - place: the label's place.
//   - label: the label.
//   - tone: the color, as tonesOf gives it.
//   - control: the field's place in the focus order.
//   - pal: the styles to draw with.
func drawChoiceLabel(cv *canvas.Canvas, place *rect, label string, tone theme.Token, control int, pal *palette) {
	cv.Text(place.col, place.row, canvas.Fit(label, place.width), pal.style(tone, theme.Surface, false), place.width)
	cv.Mark(place.col, place.row, place.width, 1, formZone{index: control})
}

// drawFocusLine draws the line in the focus color under a control in focus, such as the browser
// picker.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - fill: the control's fill.
//   - pal: the styles to draw with.
func drawFocusLine(cv *canvas.Canvas, fill *rect, pal *palette) {
	line := pal.style(theme.BorderFocus, theme.Surface, false)
	for i := range fill.width {
		cv.Text(fill.col+i, fill.row+1, glyphUnderline, line, 1)
	}
}
