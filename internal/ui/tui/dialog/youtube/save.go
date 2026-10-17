// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/browsers"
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
func (d *Dialog[S]) add() tea.Cmd {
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

	adder := d.deps.Adder

	switch {
	case d.google:
		return d.startGoogle(cookies)
	case cookies != nil:
		gen := d.busy(status.AddingCopy)

		return d.deps.Run(func(ctx context.Context) tea.Msg {
			src, err := adder.AddYouTubeCookies(ctx, *cookies)

			return AddedMsg[S]{Err: err, Owner: d, Source: src, Gen: gen, Relinked: false}
		})
	default:
		gen := d.busy(status.AddingCopy)

		return d.deps.Run(func(ctx context.Context) tea.Msg {
			src, err := adder.AddYouTube(ctx)

			return AddedMsg[S]{Err: err, Owner: d, Source: src, Gen: gen, Relinked: false}
		})
	}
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
func (d *Dialog[S]) save() tea.Cmd {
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

	editor, gen, key := d.deps.Editor, d.busy(status.SavingCopy), d.editing
	login := youtube.Login{Cookies: cookies, Channel: "", Google: d.google}

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		src, err := editor.EditYouTube(ctx, key, name, login)

		return AddedMsg[S]{Err: err, Owner: d, Source: src, Gen: gen, Relinked: true}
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
func (d *Dialog[S]) startGoogle(cookies *browsers.Cookies) tea.Cmd {
	id, secret, ok := d.client()
	if !ok {
		return nil
	}

	d.keep = cookies

	adder, gen := d.deps.Adder, d.busy(status.ConnectingCopy)

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		link, err := adder.StartYouTube(ctx, id, secret)

		return startOutcome(d, gen, link, err)
	})
}

// signsIn reports whether saving an edit signs in to Google: while the Google account row is
// checked for a source that keeps no Google sign-in, or with a new client typed into it, a
// client secret or a client ID other than the one kept.
//
// Returns:
//   - bool: whether the save asks Google for a code first.
func (d *Dialog[S]) signsIn() bool {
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
func (d *Dialog[S]) chosenCookies() (*browsers.Cookies, bool) {
	if !d.cookies {
		return nil, true
	}

	cookies, err := browsers.NewCookies(d.browserName(), d.profileName())
	if err != nil {
		d.status = failure(err)

		return nil, false
	}

	return &cookies, true
}
