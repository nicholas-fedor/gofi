// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// fields is how many fields the Add Navidrome / Subsonic dialog asks for.
const fields = 3

// Draw draws the dialog in the middle of area: the Server URL, Username and masked Password
// fields, the status line, Test at the left, and Cancel and Add source at the right. A click on
// a field or its label focuses it, and a click on a button presses it. A plain http address
// outside a private network gets a dim warning under its field once the field loses focus.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *Dialog) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	box := dialog.DrawBox(cv, area, d.title, dialog.FormWidth, form.Height(fields), pal)
	at := d.focus.At

	form.Draw(cv, &box, []form.Field{
		{
			Tag: dialog.ControlZone{Index: URLControl}, Input: &d.url, Label: signin.ServerURLCopy,
			Focused: at == URLControl,
		},
		{
			Tag: dialog.ControlZone{Index: UserControl}, Input: &d.user, Label: signin.UsernameCopy,
			Focused: at == UserControl,
		},
		{
			Tag: dialog.ControlZone{Index: PasswordControl}, Input: &d.password, Label: signin.PasswordCopy,
			Focused: at == PasswordControl,
		},
	}, &d.status,
		[]form.Button{{
			Tag: dialog.ControlZone{Index: TestControl}, Label: signin.TestCopy, Kind: form.ButtonSecondary,
			Focused: at == TestControl,
		}},
		[]form.Button{
			{
				Tag: dialog.ControlZone{Index: CancelControl}, Label: dialog.CancelCopy, Kind: form.ButtonPlain,
				Focused: at == CancelControl,
			},
			{
				Tag: dialog.ControlZone{Index: AddControl}, Label: d.action, Kind: form.ButtonPrimary,
				Focused: at == AddControl,
			},
		}, pal)

	if at != URLControl {
		form.DrawPlainWarning(cv, &box, &d.url, pal)
	}
}

// Gaps returns the dialog's blank rows in the order a short area leaves them out.
//
// Returns:
//   - []int: the rows, as [form.Gaps] gives them.
func (d *Dialog) Gaps() []int {
	return form.Gaps(fields)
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
		return status.Failed(err)
	}

	text := loggedInCopy + style.Separator + softwareLabel(&login.Software)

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

// softwareLabel names a Subsonic server's software and version for the status line, such as
// Navidrome 0.58.
//
// Parameters:
//   - server: what the server reported.
//
// Returns:
//   - string: the label, or "Subsonic API" and its version when the server does not name its
//     software.
func softwareLabel(server *subsonic.Software) string {
	if server.Type == "" {
		return subsonicAPICopy + server.API
	}

	label := format.Capitalized(server.Type)
	if server.Version != "" {
		label += " " + server.Version
	}

	return label
}
