// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source/kinds/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// youTubeHeld is what the YouTube form held as it handed over to the flow that opens the secrets
// store, so the dialog opens again with it once the store opens. It holds no client secret,
// which never leaves the dialog that typed it.
type youTubeHeld struct {
	// clientID is the OAuth client ID typed in.
	clientID secrets.Secret
	// choice is the browser and the profile chosen, checked or not.
	choice browsers.Cookies
	// cookies reports whether the Browser cookies row was checked.
	cookies bool
	// google reports whether the form was signing in to Google, whose row the form opened again
	// checks.
	google bool
}

// Held returns what the form holds, but for the client secret, and whether it was signing in to
// Google.
//
// Returns:
//   - any: the form, as a *youTubeHeld.
func (f *youTubeForm) Held() any {
	return &youTubeHeld{
		clientID: secrets.New(f.clientID.Text()),
		choice:   browsers.Cookies{Browser: f.browserName(), Profile: f.profileName()},
		cookies:  f.cookies,
		google:   f.google && (f.editing == "" || f.signsIn()),
	}
}

// Restore fills the form with what it held before it handed over to the secrets store. A form
// that was signing in to Google has its Google account row checked. An add also gets back the
// Browser cookies row checked or not, its browser and profile, and the client ID. The browsers
// found later keep that browser and profile. The add asks for the client secret again in its
// field, which takes the focus. An edit starts again from the source, with the focus in the
// Client ID field when it was signing in to Google.
//
// Parameters:
//   - held: what the form held, as Held returned it.
func (f *youTubeForm) Restore(held any) {
	kept, ok := held.(*youTubeHeld)
	if !ok {
		return
	}

	if f.editing != "" {
		if kept.google {
			f.check(googleControl)

			f.focus = clientIDControl
		}

		return
	}

	f.google, f.cookies = kept.google, kept.cookies
	f.keepCookies(kept.choice)

	f.picked = true
	f.clientID = form.NewInput(kept.clientID.Reveal())
	f.focus = secretControl
	*f.status = form.Status{Text: status.MissingCopy + signindialog.ClientSecretWhat, Tone: form.ToneFailed}
}
