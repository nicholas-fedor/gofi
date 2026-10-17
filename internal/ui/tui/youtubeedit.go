// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// Layout of the Edit dialog of a YouTube source, from its board.
const (
	// youtubeNameRows is how many rows the Name field adds above the rows: its label, its fill,
	// and the row that holds its line while it has focus.
	youtubeNameRows = form.Stride
)

// newYouTubeEdit returns the Edit dialog of a YouTube source: the Add YouTube dialog with the
// source's name first, the rows it reaches the account through checked, its browser and profile
// on their pickers, Save in place of Add source, and the focus on the name. A source that keeps
// a Google sign-in shows its client ID once the dialog reads it, and its client secret as
// unchanged.
//
// Parameters:
//   - parent: the context the wait for approval derives from.
//   - adder: checks yt-dlp, finds the browsers, saves the edit and signs in to Google.
//   - run: turns work into a command that runs outside the update loop.
//   - now: reads the clock the countdown counts with.
//   - src: the source, by key and name.
//   - login: how the source reaches the account.
//   - kept: whether the source keeps a Google sign-in, in use or not.
//
// Returns:
//   - *youtubeDialog: the dialog, titled Edit and the source's name.
func newYouTubeEdit(
	parent context.Context, adder youtubeAdder, run runFunc, now func() time.Time, src *Source, login youtube.Login,
	kept bool,
) *youtubeDialog {
	dialog := newYouTubeDialog(parent, adder, run, now, login.Mode())

	dialog.editing, dialog.title, dialog.had, dialog.kept = src.Key, editTitleCopy+src.Name, login, kept
	dialog.name, dialog.focus = form.NewInput(src.Name), youtubeNameControl

	if login.Cookies != nil {
		dialog.keepCookies(*login.Cookies)
	}

	return dialog
}

// openYouTubeEdit opens the Edit dialog of a YouTube source, which checks yt-dlp and finds the
// browsers as it opens, unless the model has nothing to edit YouTube sources with.
//
// Parameters:
//   - src: the source.
//
// Returns:
//   - tea.Cmd: the check and the search, or nil.
func (m *Model) openYouTubeEdit(src *Source) tea.Cmd {
	if m.opts.YouTube == nil {
		return nil
	}

	details := &m.view.sources.details
	dialog := newYouTubeEdit(m.ctx, m.opts.YouTube, m.run, m.view.now, src, details.logins[src.Key],
		details.googles[src.Key])

	if !m.openDialog(dialog) {
		return nil
	}

	return dialog.open()
}

// openYouTubeEditGoogle opens the Edit dialog of the YouTube source with key with its Google
// account row checked and the focus in the Client ID field, as the dialog opens again once the
// secrets store a new Google account goes to is open.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - tea.Cmd: the check and the search, or nil.
func (m *Model) openYouTubeEditGoogle(key string) tea.Cmd {
	src, ok := m.lineup.byKey(key)
	if !ok {
		return nil
	}

	cmd := m.openYouTubeEdit(&src)

	if dialog, open := m.view.dialog.(*youtubeDialog); open && dialog.editing == key {
		dialog.check(youtubeGoogleControl)

		dialog.focus = youtubeClientIDControl
	}

	return cmd
}

// top returns how many rows an edit's Name field adds above the rows.
//
// Returns:
//   - int: youtubeNameRows for an edit, or 0.
func (d *youtubeDialog) top() int {
	if d.editing != "" {
		return youtubeNameRows
	}

	return 0
}
