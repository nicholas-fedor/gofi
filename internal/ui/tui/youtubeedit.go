// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
)

// Layout of the Edit dialog of a YouTube source, from its board.
const (
	// youtubeNameRows is how many rows the Name field adds above the ways: its label, its fill,
	// and the row that holds its line while it has focus.
	youtubeNameRows = fieldStride
)

// newYouTubeEdit returns the Edit dialog of a YouTube source: the Add YouTube dialog with the
// source's name first, the way it reaches the account chosen, its browser and profile on their
// pickers, Save in place of Add source, and the focus on the name.
//
// Parameters:
//   - parent: the context the wait for approval derives from.
//   - adder: checks yt-dlp, finds the browsers, saves the edit and signs in to Google.
//   - run: turns work into a command that runs outside the update loop.
//   - now: reads the clock the countdown counts with.
//   - src: the source, by key and name.
//   - login: how the source reaches the account. A source with both cookies and a Google
//     account shows the Google account chosen, whose save keeps both.
//
// Returns:
//   - *youtubeDialog: the dialog, titled Edit and the source's name.
func newYouTubeEdit(
	parent context.Context, adder youtubeAdder, run runFunc, now func() time.Time, src *Source, login youtube.Login,
) *youtubeDialog {
	mode := login.Mode()
	if mode == youtube.ModeBoth {
		mode = youtube.ModeGoogle
	}

	dialog := newYouTubeDialog(parent, adder, run, now, mode)

	dialog.editing, dialog.title, dialog.was = src.Key, editTitleCopy+src.Name, mode
	dialog.name, dialog.focus = newTextField(src.Name), youtubeNameControl

	if mode == youtube.ModeCookies && login.Cookies != nil {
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

	dialog := newYouTubeEdit(m.ctx, m.opts.YouTube, m.run, m.view.now, src, m.view.sources.details.logins[src.Key])
	m.openDialog(dialog)

	return dialog.open()
}

// save starts saving an edit the chosen way, unless the name is empty: at once with no account,
// with a browser's cookies once yt-dlp can read the profile, and with a Google account already
// signed in to while no new client is typed in, which renames it. A new client, or a source that
// switches to a Google account, asks Google for a code first, whose approval then saves the edit.
//
// Returns:
//   - tea.Cmd: the save, which delivers a youtubeAddedMsg, the start, which delivers a
//     youtubeStartedMsg, or nil.
func (d *youtubeDialog) save() tea.Cmd {
	name := strings.TrimSpace(d.name.text())
	if name == "" {
		d.status = flowStatus{text: missingCopy + nameWhatCopy, tone: toneFailed}

		return nil
	}

	login := youtube.Login{Cookies: nil, Channel: "", Google: d.mode == youtube.ModeGoogle}

	switch {
	case d.mode == youtube.ModeCookies:
		cookies, err := youtube.NewCookies(d.browserName(), d.profileName())
		if err != nil {
			d.status = youtubeFailedStatus(err)

			return nil
		}

		login.Cookies = &cookies
	case d.mode == youtube.ModeGoogle && (d.was != youtube.ModeGoogle || !d.clientID.empty() ||
		!d.clientSecret.empty()):
		return d.startGoogle()
	default:
		// No account, or the Google account the source already signs in to.
	}

	adder, gen, key := d.adder, d.busy(savingCopy), d.editing

	return d.run(func(ctx context.Context) tea.Msg {
		src, err := adder.EditYouTube(ctx, key, name, login)

		return youtubeAddedMsg{err: err, owner: d, src: src, gen: gen, relinked: true}
	})
}

// startGoogle asks Google for a code for the client the fields hold, or puts in the status line
// the first one left empty.
//
// Returns:
//   - tea.Cmd: the start, which delivers a youtubeStartedMsg, or nil.
func (d *youtubeDialog) startGoogle() tea.Cmd {
	id, secret, ok := d.client()
	if !ok {
		return nil
	}

	adder, gen := d.adder, d.busy(connectingCopy)

	return d.run(func(ctx context.Context) tea.Msg {
		link, err := adder.StartYouTube(ctx, id, secret)

		return startedMsg(d, gen, link, err)
	})
}

// top returns how many rows an edit's Name field adds above the ways.
//
// Returns:
//   - int: youtubeNameRows for an edit, or 0.
func (d *youtubeDialog) top() int {
	if d.editing != "" {
		return youtubeNameRows
	}

	return 0
}
