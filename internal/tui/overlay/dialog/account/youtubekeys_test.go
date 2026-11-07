// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"testing"

	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// youtubeKeys hands the dialog key presses in turn, as the model does, and fails the test when
// one closes it.
//
// Parameters:
//   - t: the test.
//   - d: the dialog.
//   - keys: the key presses, with the text a one-letter key types.
func youtubeKeys(t *testing.T, d *Dialog, keys ...string) {
	t.Helper()

	for _, key := range keys {
		text := ""
		if len([]rune(key)) == 1 {
			text = key
		}

		_, closed := d.Key(key, text)
		require.False(t, closed, "after %q", key)
	}
}

// TestYouTubeFocusKeys covers moving the focus on the form. Tab and down go through each row, the
// fields of a checked row, Cancel and Add source, then round to the first. Shift+tab and up go
// back.
func TestYouTubeFocusKeys(t *testing.T) {
	t.Parallel()

	d, f := ytAdd(t, newFakeYouTube(t), youtubelogin.ModeNone)

	for _, want := range []int{googleControl, cancelControl, addControl, cookiesControl} {
		youtubeKeys(t, d, keymap.NextFocus)
		assert.Equal(t, want, f.focus)
	}

	youtubeKeys(t, d, keymap.PrevFocus)
	assert.Equal(t, addControl, f.focus)

	youtubeKeys(t, d, keymap.Up, keymap.Up, keymap.Down)
	assert.Equal(t, cancelControl, f.focus)
}

// TestYouTubeCheckKeys covers checking the rows by key. Space and enter check or uncheck the row
// in focus, where the focus stays. Each row checks on its own, so both can be checked. A checked
// row's fields take focus.
func TestYouTubeCheckKeys(t *testing.T) {
	t.Parallel()

	d, f := ytAdd(t, newFakeYouTube(t), youtubelogin.ModeNone)

	youtubeKeys(t, d, keymap.Space)
	assert.Equal(t, youtubelogin.ModeCookies, f.mode())
	assert.Equal(t, cookiesControl, f.focus)

	youtubeKeys(t, d, keymap.Down)
	assert.Equal(t, browserControl, f.focus, "the cookies' fields take focus once checked")

	f.focus = googleControl
	youtubeKeys(t, d, keymap.Enter)
	assert.Equal(t, youtubelogin.ModeBoth, f.mode())
	assert.Equal(t, googleControl, f.focus)

	youtubeKeys(t, d, keymap.Down, keymap.Enter)
	assert.Equal(t, secretControl, f.focus, "enter in the Client ID moves on")

	f.focus = cookiesControl
	youtubeKeys(t, d, keymap.Enter)
	assert.Equal(t, youtubelogin.ModeGoogle, f.mode())

	f.focus = googleControl
	youtubeKeys(t, d, keymap.Space)
	assert.Equal(t, youtubelogin.ModeNone, f.mode(), "both unchecked is no account")
	assert.Equal(t, googleControl, f.focus)
}

// TestYouTubePickerKeys covers the browser picker in focus before the browsers on the computer
// are known. It lists every browser by name. Right and space move to the next browser and left to
// the one before, round at either end. Enter opens the menu on the chosen browser. Other keys
// change nothing.
func TestYouTubePickerKeys(t *testing.T) {
	t.Parallel()

	d, f := ytAdd(t, newFakeYouTube(t), youtubelogin.ModeCookies)
	f.focus = browserControl

	youtubeKeys(t, d, keymap.Right)
	assert.Equal(t, "floorp", f.browserName())

	youtubeKeys(t, d, keymap.Space, keymap.Left, keymap.Left, keymap.Left, "x")
	assert.Equal(t, "edge", f.browserName())

	f.browser = len(f.browsers) - 1
	youtubeKeys(t, d, keymap.Right)
	assert.Equal(t, "brave", f.browserName(), "right goes round to the first")

	youtubeKeys(t, d, keymap.Left)
	assert.Equal(t, "zen", f.browserName(), "left goes round to the last")
	assert.True(t, f.picked)

	youtubeKeys(t, d, keymap.Enter)
	assert.Equal(t, pickerMenu{control: browserControl, cursor: f.browser, open: true}, f.menu)
}

// TestYouTubeFieldKeys covers typing into the fields. The keys edit the field in focus and clear
// a refusal, and a paste goes into it. The client secret shows masked.
func TestYouTubeFieldKeys(t *testing.T) {
	t.Parallel()

	d, f := ytAdd(t, newFakeYouTube(t), youtubelogin.ModeGoogle)
	d.status = form.Status{Text: status.MissingCopy + signindialog.ClientIDWhat, Tone: form.ToneFailed}

	youtubeKeys(t, d, "1", "0", "4", keymap.Backspace)
	assert.Equal(t, "10", f.clientID.Text())
	assert.Equal(t, form.ToneNone, d.status.Tone, "an edit clears the refusal")

	f.focus = secretControl
	assert.Nil(t, d.Paste("GOCSPX-x\n"))

	before, after := f.clientSecret.Shown()
	assert.Equal(t, "•••••••••", before+after, "the line break became a space, masked too")
	assert.Equal(t, "GOCSPX-x", f.clientSecret.Text())

	f.focus = cancelControl
	assert.Nil(t, d.Paste("ignored"))
	assert.Equal(t, "10", f.clientID.Text())
}

// TestYouTubeCloseKeys covers closing the dialog on the form: esc anywhere, and enter on Cancel.
func TestYouTubeCloseKeys(t *testing.T) {
	t.Parallel()

	d, f := ytAdd(t, newFakeYouTube(t), youtubelogin.ModeNone)

	_, closed := d.Key(keymap.Esc, "")
	assert.True(t, closed)

	f.focus = cancelControl
	_, closed = d.Key(keymap.Enter, "")
	assert.True(t, closed)
}

// TestYouTubeClicks covers clicks on the form. A click on a row checks or unchecks it and focuses
// it. One on a dimmed field checks its row and focuses the field. One on a picker opens its menu,
// and one on the name focuses it. One elsewhere does nothing. Add source asks for the add, and
// Cancel closes the dialog.
func TestYouTubeClicks(t *testing.T) {
	t.Parallel()

	d, f := ytAdd(t, newFakeYouTube(t), youtubelogin.ModeNone)

	_, closed := d.Click(cookiesControl)
	assert.False(t, closed)
	assert.Equal(t, youtubelogin.ModeCookies, f.mode())
	assert.Equal(t, cookiesControl, f.focus)

	_, closed = d.Click(secretControl)
	assert.False(t, closed)
	assert.Equal(t, youtubelogin.ModeBoth, f.mode())
	assert.Equal(t, secretControl, f.focus)

	_, closed = d.Click(cookiesControl)
	assert.False(t, closed)
	assert.Equal(t, youtubelogin.ModeGoogle, f.mode(), "a second click unchecks the row")

	_, closed = d.Click(profileControl)
	assert.False(t, closed)
	assert.Equal(t, youtubelogin.ModeBoth, f.mode())
	assert.Equal(t, profileControl, f.focus)
	assert.True(t, f.menu.open)

	cmd, closed := d.Click(-1)
	assert.Nil(t, cmd)
	assert.False(t, closed)
	assert.False(t, f.menu.open)

	_, closed = d.Click(nameControl)
	assert.False(t, closed)
	assert.Equal(t, nameControl, f.focus)

	_, closed = d.Click(googleControl)
	assert.False(t, closed)
	assert.Equal(t, youtubelogin.ModeCookies, f.mode())

	assert.Equal(t, formPress{submit: true, closed: false}, f.Click(addControl), "Add source asks for the add")

	_, closed = d.Click(cancelControl)
	assert.True(t, closed)
}
