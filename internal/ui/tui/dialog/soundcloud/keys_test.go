// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// TestSoundCloudDialogKeys covers the keys of the Add SoundCloud form: typing fills the field in
// focus, tab, shift+tab and the arrows move the focus around the four controls, enter on the
// client ID moves on, enter on an empty field's form names the field left empty, an edit clears
// that, Cancel and esc close the dialog, and enter on the client secret starts the sign-in.
func TestSoundCloudDialogKeys(t *testing.T) {
	t.Parallel()

	d := New(deps(t, newFake(t)))
	t.Cleanup(d.Release)

	assert.Equal(t, title, d.title)
	assert.Equal(t, idControl, d.focus.At)

	d.Key("a", "a")
	assert.Equal(t, "a", d.id.Text())

	_, closed := d.Key(keymap.Enter, "")
	assert.False(t, closed)
	assert.Equal(t, secretControl, d.focus.At, "enter on the client ID moves on")

	cmd, _ := d.Key(keymap.Enter, "")
	assert.Nil(t, cmd)
	assert.Equal(t, form.Status{Text: status.MissingCopy + signindialog.ClientSecretWhat, Tone: form.ToneFailed}, d.status)

	d.Key("s", "s")
	assert.Equal(t, form.Status{Text: "", Tone: form.ToneNone}, d.status, "an edit clears the failure")
	assert.Equal(t, "s", d.secret.Text())

	for _, step := range []struct {
		key  string
		want int
	}{
		{key: "tab", want: cancelControl},
		{key: "down", want: addControl},
		{key: "tab", want: idControl},
		{key: "shift+tab", want: addControl},
		{key: "up", want: cancelControl},
	} {
		d.Key(step.key, "")
		assert.Equal(t, step.want, d.focus.At, "after %s", step.key)
	}

	_, closed = d.Key(keymap.Enter, "")
	assert.True(t, closed, "Cancel closes the dialog")

	_, closed = d.Key(keymap.Esc, "")
	assert.True(t, closed, "esc closes the dialog")

	d.id.Wipe()
	d.focus.At = addControl

	cmd, _ = d.Key(keymap.Enter, "")
	assert.Nil(t, cmd)
	assert.Equal(t, form.Status{Text: status.MissingCopy + signindialog.ClientIDWhat, Tone: form.ToneFailed}, d.status)
}

// TestSoundCloudDialogWaitKeys covers the keys of the wait: typing and pasting fill the address
// field, the focus moves to Copy link, which copies the link to SoundCloud's sign-in page, and
// to Cancel, and an outcome of an older call is dropped, a start among them stopping its
// listener.
func TestSoundCloudDialogWaitKeys(t *testing.T) {
	t.Parallel()

	d, _ := startedDialog(t, newFake(t))

	d.Key("h", "h")
	d.Paste("ttp")
	assert.Equal(t, "http", d.address.Text())

	d.Key("tab", "")
	assert.Equal(t, copyControl, d.focus.At)

	copied, closed := d.Key(keymap.Enter, "")
	require.NotNil(t, copied)
	assert.False(t, closed)
	assert.Equal(t, tea.SetClipboard(d.prompt.URL)(), copied(), "Copy link copies the sign-in page's link")

	d.Key("tab", "")
	assert.Equal(t, waitCancelControl, d.focus.At)

	cmd, closed, ok := d.Land(AddedMsg{Err: nil, Owner: d, Source: source.Connection{}, Gen: d.gen - 1, Relinked: false})
	assert.Nil(t, cmd)
	assert.False(t, closed, "an older outcome is dropped")
	assert.True(t, ok)

	other, _ := startedDialog(t, newFake(t))
	stale := startedMsg{err: nil, flow: other.flow, prompt: other.prompt, owner: d, gen: d.gen - 1}
	redirect := other.prompt.Redirect

	d.Land(stale)
	assert.False(t, designtest.Listening(t, redirect), "a start the dialog no longer waits for stops listening")

	_, _, ok = d.Land(tea.QuitMsg{})
	assert.False(t, ok)
}
