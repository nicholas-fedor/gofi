// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
)

// youtubeKeys hands the dialog key presses in turn, as the model does, and fails the test when
// one closes it.
//
// Parameters:
//   - t: the test.
//   - d: the dialog.
//   - keys: the key presses, with the text a one-letter key types.
func youtubeKeys(t *testing.T, d *youtubeDialog, keys ...string) {
	t.Helper()

	for _, key := range keys {
		text := ""
		if len([]rune(key)) == 1 {
			text = key
		}

		_, closed := d.key(key, text)
		require.False(t, closed, "after %q", key)
	}
}

// TestYouTubeFocusKeys covers moving the focus on the form: tab and down go through each row,
// the fields of a checked row, Cancel and Add source, round to the first, and shift+tab and up go
// back.
func TestYouTubeFocusKeys(t *testing.T) {
	t.Parallel()

	d := newYouTubeDialog(t.Context(), newFakeYouTube(t), testRun(t), designNow, youtube.ModeNone)

	for _, want := range []int{
		youtubeGoogleControl, youtubeCancelControl, youtubeAddControl, youtubeCookiesControl,
	} {
		youtubeKeys(t, d, nextPanelKey)
		assert.Equal(t, want, d.focus)
	}

	youtubeKeys(t, d, prevFocusKey)
	assert.Equal(t, youtubeAddControl, d.focus)

	youtubeKeys(t, d, upKey, upKey, downKey)
	assert.Equal(t, youtubeCancelControl, d.focus)
}

// TestYouTubeCheckKeys covers checking the rows by key: space and enter check or uncheck the row
// in focus, where the focus stays, each row on its own, so both can be checked, and a checked
// row's fields take focus.
func TestYouTubeCheckKeys(t *testing.T) {
	t.Parallel()

	d := newYouTubeDialog(t.Context(), newFakeYouTube(t), testRun(t), designNow, youtube.ModeNone)

	youtubeKeys(t, d, spaceKey)
	assert.Equal(t, youtube.ModeCookies, checks(d))
	assert.Equal(t, youtubeCookiesControl, d.focus)

	youtubeKeys(t, d, downKey)
	assert.Equal(t, youtubeBrowserControl, d.focus, "the cookies' fields take focus once checked")

	d.focus = youtubeGoogleControl
	youtubeKeys(t, d, enterKey)
	assert.Equal(t, youtube.ModeBoth, checks(d))
	assert.Equal(t, youtubeGoogleControl, d.focus)

	youtubeKeys(t, d, downKey, enterKey)
	assert.Equal(t, youtubeSecretControl, d.focus, "enter in the Client ID moves on")

	d.focus = youtubeCookiesControl
	youtubeKeys(t, d, enterKey)
	assert.Equal(t, youtube.ModeGoogle, checks(d))

	d.focus = youtubeGoogleControl
	youtubeKeys(t, d, spaceKey)
	assert.Equal(t, youtube.ModeNone, checks(d), "both unchecked is no account")
	assert.Equal(t, youtubeGoogleControl, d.focus)
}

// TestYouTubePickerKeys covers the browser picker in focus, before the browsers on the computer
// are known, which lists every browser by name: right and space move to the next browser and
// left to the one before, round at either end, enter opens the menu on the chosen browser, and
// other keys change nothing.
func TestYouTubePickerKeys(t *testing.T) {
	t.Parallel()

	d := newYouTubeDialog(t.Context(), newFakeYouTube(t), testRun(t), designNow, youtube.ModeCookies)
	d.focus = youtubeBrowserControl

	youtubeKeys(t, d, rightKey)
	assert.Equal(t, "floorp", d.browserName())

	youtubeKeys(t, d, spaceKey, leftKey, leftKey, leftKey, "x")
	assert.Equal(t, "edge", d.browserName())

	d.browser = len(d.browsers) - 1
	youtubeKeys(t, d, rightKey)
	assert.Equal(t, "brave", d.browserName(), "right goes round to the first")

	youtubeKeys(t, d, leftKey)
	assert.Equal(t, "zen", d.browserName(), "left goes round to the last")
	assert.True(t, d.picked)

	youtubeKeys(t, d, enterKey)
	assert.Equal(t, pickerMenu{control: youtubeBrowserControl, cursor: d.browser, open: true}, d.menu)
}

// TestYouTubeFieldKeys covers typing into the fields: the keys edit the field in focus and clear
// a refusal, a paste goes into it, and the client secret shows masked.
func TestYouTubeFieldKeys(t *testing.T) {
	t.Parallel()

	d := newYouTubeDialog(t.Context(), newFakeYouTube(t), testRun(t), designNow, youtube.ModeGoogle)
	d.status = flowStatus{text: missingCopy + clientIDWhat, tone: toneFailed}

	youtubeKeys(t, d, "1", "0", "4", backspaceKey)
	assert.Equal(t, "10", d.clientID.text())
	assert.Equal(t, toneNone, d.status.tone, "an edit clears the refusal")

	d.focus = youtubeSecretControl
	assert.Nil(t, d.paste("GOCSPX-x\n"))

	before, after := d.clientSecret.shown()
	assert.Equal(t, "•••••••••", before+after, "the line break became a space, masked too")
	assert.Equal(t, "GOCSPX-x", d.clientSecret.text())

	d.focus = youtubeCancelControl
	assert.Nil(t, d.paste("ignored"))
	assert.Equal(t, "10", d.clientID.text())
}

// TestYouTubeCloseKeys covers closing the dialog: esc anywhere, and enter on Cancel, on the form
// and on the code step.
func TestYouTubeCloseKeys(t *testing.T) {
	t.Parallel()

	d := newYouTubeDialog(t.Context(), newFakeYouTube(t), testRun(t), designNow, youtube.ModeNone)

	_, closed := d.key(escKey, "")
	assert.True(t, closed)

	d.focus = youtubeCancelControl
	_, closed = d.key(enterKey, "")
	assert.True(t, closed)

	code := youtubeCodeBoard(t)
	code.focus = youtubeCodeCancelControl
	_, closed = code.key(enterKey, "")
	assert.True(t, closed)
}

// TestYouTubeCopyLink covers Copy link on the code step: enter copies Google's device page, with
// its scheme, and nothing else on the step takes the keys.
func TestYouTubeCopyLink(t *testing.T) {
	t.Parallel()

	d := youtubeCodeBoard(t)

	cmd, closed := d.key(enterKey, "")
	require.False(t, closed)
	require.NotNil(t, cmd)
	assert.Equal(t, tea.SetClipboard("https://www.google.com/device")(), cmd())

	youtubeKeys(t, d, spaceKey, "a")
	assert.Equal(t, youtubeWaiting, d.phase)

	d.link = nil

	cmd, closed = d.key(enterKey, "")
	assert.Nil(t, cmd, "without a code there is nothing to copy")
	assert.False(t, closed)
}
