// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// youtubeKeys hands the form key presses in turn, as its dialog does, and fails the test when
// one closes the dialog or asks for the form's call.
//
// Parameters:
//   - t: the test.
//   - f: the form.
//   - keys: the key presses, with the text a one-letter key types.
func youtubeKeys(t *testing.T, f *Form, keys ...string) {
	t.Helper()

	for _, key := range keys {
		text := ""
		if len([]rune(key)) == 1 {
			text = key
		}

		assert.Equal(t, Press{Submit: false, Closed: false}, f.Key(key, text), "after %q", key)
	}
}

// TestYouTubeFocusKeys covers moving the focus on the form. Tab and down go through each row, the
// fields of a checked row, Cancel and Add source, then round to the first. Shift+tab and up go
// back.
func TestYouTubeFocusKeys(t *testing.T) {
	t.Parallel()

	f := ytAdd(t, newFakeYouTube(t), accounts.Ways{})

	for _, want := range []int{googleControl, cancelControl, addControl, cookiesControl} {
		youtubeKeys(t, f, keymap.NextFocus)
		assert.Equal(t, want, f.focus)
	}

	youtubeKeys(t, f, keymap.PrevFocus)
	assert.Equal(t, addControl, f.focus)

	youtubeKeys(t, f, keymap.Up, keymap.Up, keymap.Down)
	assert.Equal(t, cancelControl, f.focus)
}

// TestYouTubeCheckKeys covers checking the rows by key. Space and enter check or uncheck the row
// in focus, where the focus stays. Each row checks on its own, so both can be checked. A checked
// row's fields take focus.
func TestYouTubeCheckKeys(t *testing.T) {
	t.Parallel()

	f := ytAdd(t, newFakeYouTube(t), accounts.Ways{})

	youtubeKeys(t, f, keymap.Space)
	assert.Equal(t, accounts.Ways{Cookies: true}, checkedMode(f))
	assert.Equal(t, cookiesControl, f.focus)

	youtubeKeys(t, f, keymap.Down)
	assert.Equal(t, browserControl, f.focus, "the cookies' fields take focus once checked")

	f.focus = googleControl
	youtubeKeys(t, f, keymap.Enter)
	assert.Equal(t, accounts.Ways{Cookies: true, Google: true}, checkedMode(f))
	assert.Equal(t, googleControl, f.focus)

	youtubeKeys(t, f, keymap.Down, keymap.Enter)
	assert.Equal(t, secretControl, f.focus, "enter in the Client ID moves on")

	f.focus = cookiesControl
	youtubeKeys(t, f, keymap.Enter)
	assert.Equal(t, accounts.Ways{Google: true}, checkedMode(f))

	f.focus = googleControl
	youtubeKeys(t, f, keymap.Space)
	assert.Equal(t, accounts.Ways{}, checkedMode(f), "both unchecked is no account")
	assert.Equal(t, googleControl, f.focus)
}

// TestYouTubePickerKeys covers the browser picker in focus before the browsers on the computer
// are known. It lists every browser by name. Right and space move to the next browser and left to
// the one before, round at either end. Enter opens the menu on the chosen browser. Other keys
// change nothing.
func TestYouTubePickerKeys(t *testing.T) {
	t.Parallel()

	f := ytAdd(t, newFakeYouTube(t), accounts.Ways{Cookies: true})
	f.focus = browserControl

	youtubeKeys(t, f, keymap.Right)
	assert.Equal(t, "floorp", f.browserName())

	youtubeKeys(t, f, keymap.Space, keymap.Left, keymap.Left, keymap.Left, "x")
	assert.Equal(t, "edge", f.browserName())

	f.browser = len(f.browsers) - 1
	youtubeKeys(t, f, keymap.Right)
	assert.Equal(t, "brave", f.browserName(), "right goes round to the first")

	youtubeKeys(t, f, keymap.Left)
	assert.Equal(t, "zen", f.browserName(), "left goes round to the last")
	assert.True(t, f.picked)

	youtubeKeys(t, f, keymap.Enter)
	assert.Equal(t, pickerMenu{control: browserControl, cursor: f.browser, open: true}, f.menu)
}

// TestYouTubeFieldKeys covers typing into the fields. The keys edit the field in focus and clear
// a refusal, and a paste goes into it. The client secret shows masked.
func TestYouTubeFieldKeys(t *testing.T) {
	t.Parallel()

	f := ytAdd(t, newFakeYouTube(t), accounts.Ways{Google: true})
	*f.status = form.Status{Text: status.MissingCopy + signindialog.ClientIDWhat, Tone: form.ToneFailed}

	youtubeKeys(t, f, "1", "0", "4", keymap.Backspace)
	assert.Equal(t, "10", f.clientID.Text())
	assert.Equal(t, form.ToneNone, f.status.Tone, "an edit clears the refusal")

	f.focus = secretControl
	f.Paste("GOCSPX-x\n")

	before, after := f.clientSecret.Shown()
	assert.Equal(t, "•••••••••", before+after, "the line break became a space, masked too")
	assert.Equal(t, "GOCSPX-x", f.clientSecret.Text())

	f.focus = cancelControl
	f.Paste("ignored")
	assert.Equal(t, "10", f.clientID.Text())
}

// TestYouTubeCloseKeys covers closing the dialog on the form: esc anywhere, and enter on Cancel.
func TestYouTubeCloseKeys(t *testing.T) {
	t.Parallel()

	f := ytAdd(t, newFakeYouTube(t), accounts.Ways{})

	assert.Equal(t, Press{Submit: false, Closed: true}, f.Key(keymap.Esc, ""))

	f.focus = cancelControl
	assert.Equal(t, Press{Submit: false, Closed: true}, f.Key(keymap.Enter, ""))
}

// TestYouTubeClicks covers clicks on the form. A click on a row checks or unchecks it and focuses
// it. One on a dimmed field checks its row and focuses the field. One on a picker opens its menu,
// and one on the name focuses it. One elsewhere does nothing. Add source asks for the add, and
// Cancel closes the dialog.
func TestYouTubeClicks(t *testing.T) {
	t.Parallel()

	f := ytAdd(t, newFakeYouTube(t), accounts.Ways{})

	assert.Equal(t, Press{Submit: false, Closed: false}, f.Click(cookiesControl))
	assert.Equal(t, accounts.Ways{Cookies: true}, checkedMode(f))
	assert.Equal(t, cookiesControl, f.focus)

	assert.Equal(t, Press{Submit: false, Closed: false}, f.Click(secretControl))
	assert.Equal(t, accounts.Ways{Cookies: true, Google: true}, checkedMode(f))
	assert.Equal(t, secretControl, f.focus)

	assert.Equal(t, Press{Submit: false, Closed: false}, f.Click(cookiesControl))
	assert.Equal(t, accounts.Ways{Google: true}, checkedMode(f), "a second click unchecks the row")

	assert.Equal(t, Press{Submit: false, Closed: false}, f.Click(profileControl))
	assert.Equal(t, accounts.Ways{Cookies: true, Google: true}, checkedMode(f))
	assert.Equal(t, profileControl, f.focus)
	assert.True(t, f.menu.open)

	assert.Equal(t, Press{Submit: false, Closed: false}, f.Click(-1))
	assert.False(t, f.menu.open)

	assert.Equal(t, Press{Submit: false, Closed: false}, f.Click(nameControl))
	assert.Equal(t, nameControl, f.focus)

	assert.Equal(t, Press{Submit: false, Closed: false}, f.Click(googleControl))
	assert.Equal(t, accounts.Ways{Cookies: true}, checkedMode(f))

	assert.Equal(t, Press{Submit: true, Closed: false}, f.Click(addControl), "Add source asks for the add")
	assert.Equal(t, Press{Submit: false, Closed: true}, f.Click(cancelControl))
}
