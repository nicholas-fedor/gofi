// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// subsonicWidth is the width of the Add Navidrome / Subsonic dialog, borders included, from
// its flow board.
const subsonicWidth = 64

// subsonicFields is how many fields the Add Navidrome / Subsonic dialog asks for.
const subsonicFields = 3

// click focuses the control at a place in the focus order, and presses it when it is a button,
// as enter does.
//
// Parameters:
//   - at: the control's place in the focus order.
//
// Returns:
//   - tea.Cmd: the test or the add, or nil.
//   - bool: whether the dialog closed.
func (d *subsonicDialog) click(at int) (tea.Cmd, bool) {
	if at < 0 || at >= subsonicControls {
		return nil, false
	}

	d.focus.at = at
	if d.field() != nil {
		return nil, false
	}

	return d.press()
}

// gaps returns the dialog's blank rows in the order a short area leaves them out.
//
// Returns:
//   - []int: the rows, as formGaps gives them.
func (d *subsonicDialog) gaps() []int {
	return formGaps(subsonicFields)
}

// draw draws the dialog in the middle of area: the Server URL, Username and masked Password
// fields, the status line, Test at the left, and Cancel and Add source at the right. A click on
// a field or its label focuses it, and a click on a button presses it. A plain http address
// outside a private network gets a dim warning under its field once the field loses focus.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *subsonicDialog) draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	box := drawFlowDialog(cv, area, d.title, subsonicWidth, formHeight(subsonicFields), pal)
	at := d.focus.at

	drawForm(cv, &box, []formField{
		{
			tag: formZone{index: subsonicURLControl}, field: &d.url, label: serverURLCopy,
			focused: at == subsonicURLControl,
		},
		{
			tag: formZone{index: subsonicUserControl}, field: &d.user, label: usernameCopy,
			focused: at == subsonicUserControl,
		},
		{
			tag: formZone{index: subsonicPasswordControl}, field: &d.password, label: passwordCopy,
			focused: at == subsonicPasswordControl,
		},
	}, &d.status,
		[]button{{
			tag: formZone{index: subsonicTestControl}, label: testCopy, kind: buttonSecondary,
			focused: at == subsonicTestControl,
		}},
		[]button{
			{
				tag: formZone{index: subsonicCancelControl}, label: cancelCopy, kind: buttonPlain,
				focused: at == subsonicCancelControl,
			},
			{
				tag: formZone{index: subsonicAddControl}, label: d.action, kind: buttonPrimary,
				focused: at == subsonicAddControl,
			},
		}, pal)

	if at != subsonicURLControl {
		drawPlainWarning(cv, &box, &d.url, pal)
	}
}

// loginStatus returns the status line of a test: the server's software and version and its
// album count after Connected, such as "Connected · Navidrome 0.58 · 2,104 albums", or why the
// login failed.
//
// Parameters:
//   - err: the test's failure, or nil.
//   - login: what the server reported.
//
// Returns:
//   - flowStatus: the status line.
func loginStatus(err error, login *subsonic.Login) flowStatus {
	if err != nil {
		return failedStatus(err)
	}

	text := loggedInCopy + style.Separator + subsonicLabel(&login.Software)

	switch {
	case login.Albums == 1:
		text += style.Separator + format.Thousands(login.Albums) + albumCopy
	case login.Albums >= 0:
		text += style.Separator + format.Thousands(login.Albums) + albumsCopy
	default:
		// The server does not count its albums.
	}

	return flowStatus{text: text, tone: toneDone}
}

// subsonicLabel names a Subsonic server's software and version for the status line, such as
// Navidrome 0.58.
//
// Parameters:
//   - server: what the server reported.
//
// Returns:
//   - string: the label, or "Subsonic API" and its version when the server does not name its
//     software.
func subsonicLabel(server *subsonic.Software) string {
	if server.Type == "" {
		return subsonicAPICopy + server.API
	}

	label := capitalized(server.Type)
	if server.Version != "" {
		label += " " + server.Version
	}

	return label
}
