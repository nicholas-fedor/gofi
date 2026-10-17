// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// youtubeForm is what the Add YouTube dialog's form held as it handed over to the flow that
// opens the secrets store, so the dialog opens again with it once the store opens. It holds no
// client secret, which never leaves the dialog that typed it.
type youtubeForm struct {
	// clientID is the OAuth client ID typed in.
	clientID secrets.Secret
	// choice is the browser and the profile chosen, checked or not.
	choice browsers.Cookies
	// cookies reports whether the Browser cookies row was checked.
	cookies bool
}

// form returns what the dialog's form holds, but for the client secret.
//
// Returns:
//   - *youtubeForm: the form.
func (d *youtubeDialog) form() *youtubeForm {
	return &youtubeForm{
		clientID: d.clientID.Secret(),
		choice:   browsers.Cookies{Browser: d.browserName(), Profile: d.profileName()},
		cookies:  d.cookies,
	}
}

// restore fills the form with what it held before it handed over to the secrets store: the
// Browser cookies row checked or not, its browser and profile, which the browsers found later
// keep, and the client ID. The client secret is asked for again, in its field, which takes the
// focus.
//
// Parameters:
//   - held: what the form held.
func (d *youtubeDialog) restore(held *youtubeForm) {
	d.cookies = held.cookies
	d.keepCookies(held.choice)

	d.picked = true
	d.clientID = form.NewInput(held.clientID.Reveal())
	d.focus = youtubeSecretControl
	d.status = form.Status{Text: missingCopy + clientSecretWhat, Tone: form.ToneFailed}
}

// openYouTubeAgain opens the Add YouTube dialog with the Google account row checked once the
// secrets store opened for it, with what its form held before, when the flow carries that.
//
// Parameters:
//   - held: what the form held, or nil for an empty form.
//
// Returns:
//   - tea.Cmd: the command the dialog starts as it opens, or nil.
func (m *Model) openYouTubeAgain(held *youtubeForm) tea.Cmd {
	cmd := m.openYouTube(youtube.ModeGoogle)

	if dialog, open := m.view.dialog.(*youtubeDialog); open && held != nil {
		dialog.restore(held)
	}

	return cmd
}
