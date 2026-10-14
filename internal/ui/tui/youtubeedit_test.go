// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
)

// youtubeEdit returns the Edit YouTube dialog of the board's YouTube source signing in as login,
// with the browsers on the computer found.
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
	d := newYouTubeEdit(t.Context(), adder, testRun(t), designNow, &src, login)
	landOpen(t, d)

	t.Cleanup(d.release)

	return d
}

// TestNewYouTubeEdit covers the dialog as it opens: titled Edit and the source's name, the name
// first in the focus order and in focus, the source's way chosen, its browser and profile picked
// even when the computer does not have them, and the rows the name adds.
func TestNewYouTubeEdit(t *testing.T) {
	t.Parallel()

	login := youtube.Login{Cookies: &youtube.Cookies{Browser: "vivaldi", Profile: "Work"}, Google: false}
	d := youtubeEdit(t, newFakeYouTube(t), login)

	assert.Equal(t, "Edit YouTube", d.title)
	assert.Equal(t, youtubeNameControl, d.focus)
	assert.Equal(t, youtubeNameControl, d.controls()[0])
	assert.Same(t, &d.name, d.field())
	assert.Equal(t, youtube.ModeCookies, d.mode)
	assert.Equal(t, "vivaldi", d.browserName(), "the browser stays once the browsers are found")
	assert.Equal(t, "Work", d.profileName())
	assert.Equal(t, youtubeNameRows, d.top())

	editKeys(t, d, enterKey)
	assert.Equal(t, youtubeNoneControl, d.focus, "enter moves on from the name")

	brave := youtubeEdit(t, newFakeYouTube(t), boardCookiesLogin())
	assert.Equal(t, "brave", brave.browserName())
	assert.Equal(t, lastUsedCopy, brave.profileTitle())
}

// TestYouTubeEditSave covers Save each way: an empty name is refused, no account and a browser's
// cookies save at once, a Google account the source keeps is renamed with no client typed, and a
// source that switches to a Google account asks Google for a code, whose approval saves the edit.
func TestYouTubeEditSave(t *testing.T) {
	t.Parallel()

	adder := newFakeYouTube(t)
	d := youtubeEdit(t, adder, boardCookiesLogin())

	d.name = newTextField(" ")
	assert.Nil(t, d.add())
	assert.Equal(t, flowStatus{text: "Enter the name", tone: toneFailed}, d.status)

	d.name = newTextField("Tubes")
	_, closed := ytLanded(t, d, d.add())
	assert.True(t, closed)

	d.phase = youtubeChoosing
	d.choose(youtube.ModeNone)
	_, closed = ytLanded(t, d, d.add())
	assert.True(t, closed)

	google := youtube.Login{Cookies: nil, Channel: "nick", Google: true}
	kept := youtubeEdit(t, adder, google)
	_, closed = ytLanded(t, kept, kept.add())
	assert.True(t, closed, "a Google account the source keeps is renamed")

	both := youtubeEdit(t, newFakeYouTube(t), youtube.Login{
		Cookies: &youtube.Cookies{Browser: "brave", Profile: ""}, Channel: "nick", Google: true,
	})
	assert.Equal(t, youtube.ModeGoogle, both.mode, "a source with both shows its Google account chosen")
	assert.Equal(t, youtube.ModeGoogle, both.was)

	assert.Equal(t, "probe\nedit "+boardYouTubeKey+" Tubes cookies from Brave\n"+
		"edit "+boardYouTubeKey+" Tubes no account\nprobe\n"+
		"edit "+boardYouTubeKey+" YouTube Google account", adder.called())

	switched := youtubeEdit(t, newFakeYouTube(t), boardCookiesLogin())
	switched.choose(youtube.ModeGoogle)
	assert.Nil(t, switched.add())
	assert.Equal(t, flowStatus{text: "Enter the client ID", tone: toneFailed}, switched.status)

	switched.clientID, switched.clientSecret = newTextField(boardClientID), newTextField(boardClientSecret)

	wait, closed := ytLanded(t, switched, switched.add())
	require.False(t, closed)
	require.Equal(t, youtubeWaiting, switched.phase)
	assert.True(t, switched.showsCode())
	assert.NotNil(t, wait)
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
	assert.Equal(t, youtube.ModeCookies, d.mode)

	rig.model.closeDialog()
}
