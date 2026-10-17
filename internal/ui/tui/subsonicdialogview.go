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
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// subsonicWidth is the width of the Add Navidrome / Subsonic dialog, borders included, from
// its flow board.
const subsonicWidth = 64

// subsonicFields is how many fields the Add Navidrome / Subsonic dialog asks for.
const subsonicFields = 3

// Click focuses the control at a place in the focus order, and presses it when it is a button,
// as enter does.
//
// Parameters:
//   - at: the control's place in the focus order.
//
// Returns:
//   - tea.Cmd: the test or the add, or nil.
//   - bool: whether the dialog closed.
func (d *subsonicDialog) Click(at int) (tea.Cmd, bool) {
	if at < 0 || at >= subsonicControls {
		return nil, false
	}

	d.focus.At = at
	if d.field() != nil {
		return nil, false
	}

	return d.press()
}

// Gaps returns the dialog's blank rows in the order a short area leaves them out.
//
// Returns:
//   - []int: the rows, as [form.Gaps] gives them.
func (d *subsonicDialog) Gaps() []int {
	return form.Gaps(subsonicFields)
}

// Draw draws the dialog in the middle of area: the Server URL, Username and masked Password
// fields, the status line, Test at the left, and Cancel and Add source at the right. A click on
// a field or its label focuses it, and a click on a button presses it. A plain http address
// outside a private network gets a dim warning under its field once the field loses focus.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *subsonicDialog) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	box := dialog.DrawBox(cv, area, d.title, subsonicWidth, form.Height(subsonicFields), pal)
	at := d.focus.At

	form.Draw(cv, &box, []form.Field{
		{
			Tag: formZone{index: subsonicURLControl}, Input: &d.url, Label: serverURLCopy,
			Focused: at == subsonicURLControl,
		},
		{
			Tag: formZone{index: subsonicUserControl}, Input: &d.user, Label: usernameCopy,
			Focused: at == subsonicUserControl,
		},
		{
			Tag: formZone{index: subsonicPasswordControl}, Input: &d.password, Label: passwordCopy,
			Focused: at == subsonicPasswordControl,
		},
	}, &d.status,
		[]form.Button{{
			Tag: formZone{index: subsonicTestControl}, Label: testCopy, Kind: form.ButtonSecondary,
			Focused: at == subsonicTestControl,
		}},
		[]form.Button{
			{
				Tag: formZone{index: subsonicCancelControl}, Label: dialog.CancelCopy, Kind: form.ButtonPlain,
				Focused: at == subsonicCancelControl,
			},
			{
				Tag: formZone{index: subsonicAddControl}, Label: d.action, Kind: form.ButtonPrimary,
				Focused: at == subsonicAddControl,
			},
		}, pal)

	if at != subsonicURLControl {
		form.DrawPlainWarning(cv, &box, &d.url, pal)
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
//   - form.Status: the status line.
func loginStatus(err error, login *subsonic.Login) form.Status {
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

	return form.Status{Text: text, Tone: form.ToneDone}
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
