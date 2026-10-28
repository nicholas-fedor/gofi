// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// Form is what the Add YouTube dialog's form held as it handed over to the flow that
// opens the secrets store, so the dialog opens again with it once the store opens. It holds no
// client secret, which never leaves the dialog that typed it.
type Form struct {
	// clientID is the OAuth client ID typed in.
	clientID secrets.Secret
	// choice is the browser and the profile chosen, checked or not.
	choice browsers.Cookies
	// cookies reports whether the Browser cookies row was checked.
	cookies bool
}

// Restore fills the form with what it held before it handed over to the secrets store: the
// Browser cookies row checked or not, its browser and profile, which the browsers found later
// keep, and the client ID. The client secret is asked for again, in its field, which takes the
// focus.
//
// Parameters:
//   - held: what the form held.
func (d *Dialog) Restore(held *Form) {
	d.cookies = held.cookies
	d.keepCookies(held.choice)

	d.picked = true
	d.clientID = form.NewInput(held.clientID.Reveal())
	d.focus = secretControl
	d.status = form.Status{Text: status.MissingCopy + signindialog.ClientSecretWhat, Tone: form.ToneFailed}
}

// form returns what the dialog's form holds, but for the client secret.
//
// Returns:
//   - *Form: the form.
func (d *Dialog) form() *Form {
	return &Form{
		clientID: secrets.New(d.clientID.Text()),
		choice:   browsers.Cookies{Browser: d.browserName(), Profile: d.profileName()},
		cookies:  d.cookies,
	}
}
