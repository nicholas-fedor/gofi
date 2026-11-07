// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"testing"

	youtubekind "github.com/nicholas-fedor/gofi/internal/source/kinds/youtube"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source/kinds/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// TestYouTubeHeld covers what the form keeps as it hands over to the secrets store. It keeps the
// cookies row, its browser and profile and the client ID, but never the client secret. It also
// covers what an add opened again fills back in, with the focus and the status line on the client
// secret.
func TestYouTubeHeld(t *testing.T) {
	t.Parallel()

	_, f := ytAdd(t, newFakeYouTube(t), youtubekind.ModeBoth)
	f.keepCookies(browsers.Cookies{Browser: "vivaldi", Profile: "Work"})
	f.clientID, f.clientSecret = form.NewInput(designtest.BoardClientID), form.NewInput(designtest.BoardClientSecret)

	held := f.Held()
	assert.Equal(t, &youTubeHeld{
		clientID: secrets.New(designtest.BoardClientID), choice: browsers.Cookies{Browser: "vivaldi", Profile: "Work"},
		cookies: true, google: true,
	}, held)

	again, againForm := ytAdd(t, newFakeYouTube(t), youtubekind.ModeNone)
	againForm.Restore(held)

	assert.Equal(t, youtubekind.ModeBoth, againForm.mode())
	assert.True(t, againForm.picked, "the browsers found later keep the choice")
	assert.Equal(t, "vivaldi", againForm.browserName())
	assert.Equal(t, "Work", againForm.profileName())
	assert.Equal(t, designtest.BoardClientID, againForm.clientID.Text())
	assert.True(t, againForm.clientSecret.Empty())
	assert.Equal(t, secretControl, againForm.focus)
	assert.Equal(t, form.Status{Text: status.MissingCopy + signindialog.ClientSecretWhat, Tone: form.ToneFailed},
		again.status)
}

// TestYouTubeRestoreUnchecked covers a form held with the Browser cookies row unchecked. It opens
// again with the row unchecked and its browser kept, and the Google account row checked. It also
// covers a hold of another kind, which changes nothing.
func TestYouTubeRestoreUnchecked(t *testing.T) {
	t.Parallel()

	held := &youTubeHeld{
		clientID: secrets.New(designtest.BoardClientID), choice: browsers.Cookies{Browser: "brave", Profile: ""},
		cookies: false, google: true,
	}

	_, f := ytAdd(t, newFakeYouTube(t), youtubekind.ModeNone)
	f.Restore("not YouTube's")
	assert.Equal(t, youtubekind.ModeNone, f.mode())

	f.Restore(held)

	assert.Equal(t, youtubekind.ModeGoogle, f.mode())
	assert.Equal(t, "brave", f.browserName())
	assert.Empty(t, f.profileName())
}

// TestYouTubeReopen covers the dialogs a handover to the secrets store opens again:
//   - an add, with its form back.
//   - an edit that was signing in to Google, with its Google account row checked and the focus in
//     the Client ID field.
//   - an edit that was not, as the source is.
//   - a sign-in again.
func TestYouTubeReopen(t *testing.T) {
	t.Parallel()

	adder := newFakeYouTube(t)
	dep := ytDeps(t, adder, boardCookiesLogin())
	held := &youTubeHeld{
		clientID: secrets.New(designtest.BoardClientID), choice: browsers.Cookies{Browser: "brave", Profile: ""},
		cookies: true, google: true,
	}

	add := Reopen(dep, &SecretsMsg{Err: nil, held: held, src: nil, Key: "", kind: YouTube(), mode: modeAdd}, nil)
	t.Cleanup(add.Release)

	addForm, ok := add.own.(*youTubeForm)
	require.True(t, ok)
	assert.Equal(t, youtubekind.ModeBoth, addForm.mode())
	assert.Equal(t, designtest.BoardClientID, addForm.clientID.Text())

	edit := Reopen(dep, &SecretsMsg{Err: nil, held: held, src: nil, Key: designtest.YouTubeKey, kind: YouTube(), mode: modeEdit},
		boardYouTube())
	t.Cleanup(edit.Release)

	editForm, ok := edit.own.(*youTubeForm)
	require.True(t, ok)
	assert.Equal(t, youtubekind.ModeBoth, editForm.mode())
	assert.Equal(t, clientIDControl, editForm.focus)
	assert.True(t, editForm.clientID.Empty(), "an edit starts again from the source")

	held.google = false
	plain := Reopen(dep, &SecretsMsg{Err: nil, held: held, src: nil, Key: designtest.YouTubeKey, kind: YouTube(), mode: modeEdit},
		boardYouTube())
	t.Cleanup(plain.Release)

	plainForm, ok := plain.own.(*youTubeForm)
	require.True(t, ok)
	assert.Equal(t, youtubekind.ModeCookies, plainForm.mode())
	assert.Equal(t, nameControl, plainForm.focus)

	again := Reopen(dep, &SecretsMsg{Err: nil, held: nil, src: nil, Key: designtest.YouTubeKey, kind: YouTube(), mode: modeSignIn},
		boardYouTube())
	t.Cleanup(again.Release)

	assert.Nil(t, again.own, "signing in again shows no form")
	assert.Equal(t, "Sign in to YouTube", again.title)
}
