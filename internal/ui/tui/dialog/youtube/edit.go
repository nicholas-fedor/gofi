// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"github.com/nicholas-fedor/gofi/internal/source/youtube"
	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// Layout of the Edit dialog of a YouTube source, from its board.
const (
	// nameRows is how many rows the Name field adds above the rows: its label, its fill,
	// and the row that holds its line while it has focus.
	nameRows = form.Stride
)

// NewEdit returns the Edit dialog of a YouTube source: Add YouTube with the source's name first,
// the rows it reaches the account through checked, its browser and profile on their pickers,
// Save in place of Add source, and the focus on the name. A source that keeps a Google sign-in
// shows its client ID once the dialog reads it, and its client secret as unchanged.
//
// Parameters:
//   - deps: the adder that checks yt-dlp and finds the browsers, the editor that saves the edit
//     and signs in to Google, the context the wait for approval derives from, how their calls
//     run, and the clock the countdown counts with.
//   - src: the source, by key and name.
//   - login: how the source reaches the account.
//   - kept: whether the source keeps a Google sign-in, in use or not.
//
// Returns:
//   - *Dialog: the dialog, titled Edit and the source's name.
func NewEdit(deps Deps, src *signindialog.Source, login youtube.Login, kept bool) *Dialog {
	edit := New(deps, login.Mode())

	edit.editing, edit.title, edit.had, edit.kept = src.Key, signindialog.EditTitleCopy+src.Name, login, kept
	edit.name, edit.focus = form.NewInput(src.Name), nameControl

	if login.Cookies != nil {
		edit.keepCookies(*login.Cookies)
	}

	return edit
}

// UseGoogle checks the Google account row with the focus in the Client ID field, as an edit
// opens again once the secrets store a new Google account goes to is open.
func (d *Dialog) UseGoogle() {
	d.check(googleControl)

	d.focus = clientIDControl
}

// top returns how many rows an edit's Name field adds above the rows.
//
// Returns:
//   - int: nameRows for an edit, or 0.
func (d *Dialog) top() int {
	if d.editing != "" {
		return nameRows
	}

	return 0
}
