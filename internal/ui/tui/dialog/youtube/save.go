// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/youtube"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	accountdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/account"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// add starts adding the source through the checked rows, unless a call is in flight: with
// neither checked, as an anonymous viewer at once, with the browser cookies alone once yt-dlp
// can read the profile, and with the Google account, alone or beside the cookies, once Google
// gives a code for the client. A field left empty, or a profile yt-dlp cannot read, puts its
// refusal in the status line. An edit saves instead, as save does.
//
// Returns:
//   - tea.Cmd: the add, which delivers an [AddedMsg], the start, which delivers a
//     startedMsg, or nil.
func (d *Dialog) add() tea.Cmd {
	if d.phase != phaseChoosing {
		return nil
	}

	if d.editing != "" {
		return d.save()
	}

	cookies, ok := d.chosenCookies()
	if !ok {
		return nil
	}

	if d.google {
		return d.startGoogle(cookies)
	}

	method := youtube.MethodNone
	if cookies != nil {
		method = youtube.MethodCookies
	}

	accts, gen, in := d.deps.Accounts, d.busy(status.AddingCopy), youtube.CookiesInputs(cookies)

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		flow, err := accts.Begin(ctx, accounts.KindYouTube, method, in)
		if err != nil {
			return AddedMsg{Err: err, Owner: d, Source: source.Connection{}, Gen: gen, Relinked: false}
		}

		src, _, err := accts.Add(ctx, accounts.KindYouTube, flow)

		return AddedMsg{Err: err, Owner: d, Source: src, Gen: gen, Relinked: false}
	})
}

// save starts saving an edit through the checked rows, unless the name is empty or yt-dlp cannot
// read the profile. A checked Google account the source keeps no sign-in for, or a new client
// typed into its row, asks Google for a code first, whose approval saves the edit with the
// cookies checked beside it. Every other edit saves at once: a checked Google account uses the
// sign-in the source keeps, and an unchecked one keeps it in the secrets store, unused.
//
// Returns:
//   - tea.Cmd: the save, which delivers an [AddedMsg], the start, which delivers a
//     startedMsg, or nil.
func (d *Dialog) save() tea.Cmd {
	name := strings.TrimSpace(d.name.Text())
	if name == "" {
		d.status = form.Status{Text: status.MissingCopy + status.NameWhatCopy, Tone: form.ToneFailed}

		return nil
	}

	cookies, ok := d.chosenCookies()
	if !ok {
		return nil
	}

	if d.signsIn() {
		return d.startGoogle(cookies)
	}

	accts, gen, key, in := d.deps.Accounts, d.busy(status.SavingCopy), d.editing, youtube.CookiesInputs(cookies)

	in.Text[youtube.FieldGoogle] = youtube.GoogleOff
	if d.google {
		in.Text[youtube.FieldGoogle] = youtube.GoogleOn
	}

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		src, err := accts.Edit(ctx, key, name, youtube.MethodNone, in)

		return AddedMsg{Err: err, Owner: d, Source: src, Gen: gen, Relinked: true}
	})
}

// startGoogle asks Google for a code for the client the fields hold, or puts in the status line
// the first one left empty. The sign-in keeps cookies beside the Google account once approved.
//
// Parameters:
//   - cookies: the browser cookies checked beside the Google account, or nil for none.
//
// Returns:
//   - tea.Cmd: the start, which delivers a startedMsg, or nil.
func (d *Dialog) startGoogle(cookies *browsers.Cookies) tea.Cmd {
	id, secret, ok := d.client()
	if !ok {
		return nil
	}

	d.keep = cookies

	accts, gen, key, in := d.deps.Accounts, d.busy(status.ConnectingCopy), d.editing, youtube.CookiesInputs(cookies)

	in.Secrets = map[string]secrets.Secret{youtube.FieldClientID: id, youtube.FieldClientSecret: secret}

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		var (
			flow signin.Flow
			err  error
		)

		if key != "" {
			flow, err = accts.BeginAgain(ctx, key, youtube.MethodGoogle, in)
		} else {
			flow, err = accts.Begin(ctx, accounts.KindYouTube, youtube.MethodGoogle, in)
		}

		return startOutcome(ctx, d, gen, flow, err)
	})
}

// signsIn reports whether saving an edit signs in to Google: while the Google account row is
// checked for a source that keeps no Google sign-in, or with a new client typed into it, a
// client secret or a client ID other than the one kept.
//
// Returns:
//   - bool: whether the save asks Google for a code first.
func (d *Dialog) signsIn() bool {
	if !d.google {
		return false
	}

	newID := !d.clientID.Empty() && d.clientID.Text() != d.keptID.Reveal()

	return !d.kept || newID || !d.clientSecret.Empty()
}

// chosenCookies returns the browser and profile of the checked Browser cookies row, or puts in
// the status line why yt-dlp cannot read the profile.
//
// Returns:
//   - *browsers.Cookies: the browser and profile, or nil while the row is unchecked.
//   - bool: whether the row is unchecked or yt-dlp can read the profile.
func (d *Dialog) chosenCookies() (*browsers.Cookies, bool) {
	if !d.cookies {
		return nil, true
	}

	cookies, err := browsers.NewCookies(d.browserName(), d.profileName())
	if err != nil {
		kind := accountdialog.YouTube()

		d.status = kind.Word(err)

		return nil, false
	}

	return &cookies, true
}
