// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// youtubeEdit returns the Edit YouTube dialog of the board's YouTube source signing in as login,
// with the browsers on the computer found, and with a Google account, the sign-in it keeps read.
//
// Parameters:
//   - t: the test.
//   - adder: saves the edit.
//   - login: how the source reaches the account.
//
// Returns:
//   - *youtubeDialog: the dialog.
func youtubeEdit(t *testing.T, adder *fakeYouTube, login youtube.Login) *youtubeDialog {
	t.Helper()

	src := Source{Key: boardYouTubeKey, Name: youtubeDisplay}
	d := newYouTubeEdit(t.Context(), adder, testRun(t), designNow, &src, login, login.Google)
	landOpen(t, d)

	t.Cleanup(d.release)

	return d
}

// TestNewYouTubeEdit covers the dialog as it opens: titled Edit and the source's name, the name
// first in the focus order and in focus, the source's rows checked, its browser and profile
// picked even when the computer does not have them, and the rows the name adds.
func TestNewYouTubeEdit(t *testing.T) {
	t.Parallel()

	login := youtube.Login{Cookies: &browsers.Cookies{Browser: "vivaldi", Profile: "Work"}, Google: false}
	d := youtubeEdit(t, newFakeYouTube(t), login)

	assert.Equal(t, "Edit YouTube", d.title)
	assert.Equal(t, youtubeNameControl, d.focus)
	assert.Equal(t, youtubeNameControl, d.controls()[0])
	assert.Same(t, &d.name, d.field())
	assert.Equal(t, youtube.ModeCookies, checks(d))
	assert.Equal(t, "vivaldi", d.browserName(), "the browser stays once the browsers are found")
	assert.Equal(t, "Work", d.profileName())
	assert.Equal(t, youtubeNameRows, d.top())

	editKeys(t, d, keymap.Enter)
	assert.Equal(t, youtubeCookiesControl, d.focus, "enter moves on from the name")

	brave := youtubeEdit(t, newFakeYouTube(t), boardCookiesLogin())
	assert.Equal(t, "brave", brave.browserName())
	assert.Equal(t, lastUsedCopy, brave.profileTitle())
}

// TestOpenYouTubeEditGoogle covers the Edit dialog that opens again once the secrets store a new
// Google account goes to is open: the source's own rows checked, the Google account row checked
// beside them with the focus in the Client ID field, and nothing for a source the sources do not list.
func TestOpenYouTubeEditGoogle(t *testing.T) {
	t.Parallel()

	rig, _ := youtubeRig(t)
	rig.model.lineup.add(Source{Key: boardYouTubeKey, Name: youtubeDisplay, Kind: accounts.KindYouTube})
	rig.model.view.sources.details.logins[boardYouTubeKey] = boardCookiesLogin()

	assert.Nil(t, rig.model.openServerFlow(serverFlow{key: "youtube:99", kind: flowEditYouTubeGoogle}))
	assert.Nil(t, rig.model.view.dialog)

	assert.NotNil(t, rig.model.openServerFlow(serverFlow{key: boardYouTubeKey, kind: flowEditYouTubeGoogle}))

	d, ok := rig.model.view.dialog.(*youtubeDialog)
	require.True(t, ok)
	assert.Equal(t, boardYouTubeKey, d.editing)
	assert.Equal(t, youtube.ModeBoth, checks(d))
	assert.Equal(t, youtubeClientIDControl, d.focus)

	rig.model.closeDialog()
}

// TestOpenYouTubeEdit covers the model opening the Edit YouTube dialog of a source with how its
// card says it signs in, and opening nothing without a YouTube adder.
func TestOpenYouTubeEdit(t *testing.T) {
	t.Parallel()

	rig := newFlowRig(t, false)
	src := Source{Key: boardYouTubeKey, Name: youtubeDisplay}

	assert.Nil(t, rig.model.openYouTubeEdit(&src))
	assert.Nil(t, rig.model.view.dialog)

	rig.model.opts.YouTube = newFakeYouTube(t)
	rig.model.view.sources.details.logins[boardYouTubeKey] = boardCookiesLogin()

	assert.NotNil(t, rig.model.openYouTubeEdit(&src))

	d, ok := rig.model.view.dialog.(*youtubeDialog)
	require.True(t, ok)
	assert.Equal(t, boardYouTubeKey, d.editing)
	assert.Equal(t, youtube.ModeCookies, checks(d))

	rig.model.closeDialog()
}
