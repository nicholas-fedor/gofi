// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// TestYouTubeForm covers what the form keeps as it hands over to the secrets store: the cookies
// row, its browser and profile and the client ID, never the client secret, and what it fills
// back in, with the focus and the status line on the client secret.
func TestYouTubeForm(t *testing.T) {
	t.Parallel()

	d := newYouTubeDialog(t.Context(), newFakeYouTube(t), testRun(t), designNow, youtube.ModeBoth)
	d.keepCookies(browsers.Cookies{Browser: "vivaldi", Profile: "Work"})
	d.clientID, d.clientSecret = form.NewInput(boardClientID), form.NewInput(boardClientSecret)

	held := d.form()
	assert.Equal(t, &youtubeForm{
		clientID: secrets.New(boardClientID), choice: browsers.Cookies{Browser: "vivaldi", Profile: "Work"}, cookies: true,
	}, held)

	again := newYouTubeDialog(t.Context(), newFakeYouTube(t), testRun(t), designNow, youtube.ModeGoogle)
	again.restore(held)

	assert.True(t, again.cookies)
	assert.True(t, again.picked, "the browsers found later keep the choice")
	assert.Equal(t, "vivaldi", again.browserName())
	assert.Equal(t, "Work", again.profileName())
	assert.Equal(t, boardClientID, again.clientID.Text())
	assert.True(t, again.clientSecret.Empty())
	assert.Equal(t, youtubeSecretControl, again.focus)
	assert.Equal(t, form.Status{Text: missingCopy + clientSecretWhat, Tone: form.ToneFailed}, again.status)
}

// TestYouTubeKeyringFlowUnchecked covers the Browser cookies row left unchecked, which stays
// unchecked with its browser, and a flow that carries no form, which opens the dialog empty on
// the Google account.
func TestYouTubeKeyringFlowUnchecked(t *testing.T) {
	t.Parallel()

	rig, _ := youtubeRig(t)

	held := &youtubeForm{
		clientID: secrets.New(boardClientID), choice: browsers.Cookies{Browser: "brave", Profile: ""}, cookies: false,
	}

	drain(t, rig.model, rig.model.openServerFlow(serverFlow{form: held, key: "", kind: flowYouTubeGoogle}))

	again, ok := rig.model.view.dialog.(*youtubeDialog)
	require.True(t, ok)
	assert.Equal(t, youtube.ModeGoogle, checks(again))
	assert.Equal(t, "brave", again.browserName())
	assert.Empty(t, again.profileName())

	drain(t, rig.model, rig.model.openServerFlow(serverFlow{form: nil, key: "", kind: flowYouTubeGoogle}))

	empty, ok := rig.model.view.dialog.(*youtubeDialog)
	require.True(t, ok)
	assert.True(t, empty.clientID.Empty())
	assert.Equal(t, youtubeClientIDControl, empty.focus)
}
