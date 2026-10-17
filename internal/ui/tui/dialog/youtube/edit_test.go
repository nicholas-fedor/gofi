// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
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
//   - *Dialog[testSource]: the dialog.
func youtubeEdit(t *testing.T, adder *designtest.YouTube[testSource], login youtube.Login) *Dialog[testSource] {
	t.Helper()

	src := boardSource()
	d := NewEdit(deps(t, adder), src, login, login.Google)
	landOpen(t, d)

	t.Cleanup(d.Release)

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
	assert.Equal(t, nameControl, d.focus)
	assert.Equal(t, nameControl, d.controls()[0])
	assert.Same(t, &d.name, d.field())
	assert.Equal(t, youtube.ModeCookies, d.Mode())
	assert.Equal(t, "vivaldi", d.browserName(), "the browser stays once the browsers are found")
	assert.Equal(t, "Work", d.profileName())
	assert.Equal(t, nameRows, d.top())

	designtest.Keys(t, d, keymap.Enter)
	assert.Equal(t, cookiesControl, d.focus, "enter moves on from the name")

	brave := youtubeEdit(t, newFakeYouTube(t), boardCookiesLogin())
	assert.Equal(t, "brave", brave.browserName())
	assert.Equal(t, lastUsedCopy, brave.profileTitle())
}

// TestYouTubeUseGoogle covers an edit opened again for a new Google account: the Google account
// row checked beside the source's own rows, with the focus in the Client ID field.
func TestYouTubeUseGoogle(t *testing.T) {
	t.Parallel()

	d := youtubeEdit(t, newFakeYouTube(t), boardCookiesLogin())
	d.UseGoogle()

	assert.Equal(t, youtube.ModeBoth, d.Mode())
	assert.Equal(t, clientIDControl, d.focus)
}
