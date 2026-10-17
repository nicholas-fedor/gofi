// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud/soundcloudtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// TestSoundCloudDialogKeys covers the keys of the Add SoundCloud form: typing fills the field in
// focus, tab, shift+tab and the arrows move the focus around the four controls, enter on the
// client ID moves on, enter on an empty field's form names the field left empty, an edit clears
// that, Cancel and esc close the dialog, and enter on the client secret starts the sign-in.
func TestSoundCloudDialogKeys(t *testing.T) {
	t.Parallel()

	d := newSoundCloudDialog(t.Context(), newFakeSoundCloud(t), testRun(t))
	t.Cleanup(d.Release)

	assert.Equal(t, soundcloudTitle, d.title)
	assert.Equal(t, soundcloudIDControl, d.focus.At)

	d.Key("a", "a")
	assert.Equal(t, "a", d.id.Text())

	_, closed := d.Key(keymap.Enter, "")
	assert.False(t, closed)
	assert.Equal(t, soundcloudSecretControl, d.focus.At, "enter on the client ID moves on")

	cmd, _ := d.Key(keymap.Enter, "")
	assert.Nil(t, cmd)
	assert.Equal(t, form.Status{Text: missingCopy + clientSecretWhat, Tone: form.ToneFailed}, d.status)

	d.Key("s", "s")
	assert.Equal(t, form.Status{Text: "", Tone: form.ToneNone}, d.status, "an edit clears the failure")
	assert.Equal(t, "s", d.secret.Text())

	for _, step := range []struct {
		key  string
		want int
	}{
		{key: "tab", want: soundcloudCancelControl},
		{key: "down", want: soundcloudAddControl},
		{key: "tab", want: soundcloudIDControl},
		{key: "shift+tab", want: soundcloudAddControl},
		{key: "up", want: soundcloudCancelControl},
	} {
		d.Key(step.key, "")
		assert.Equal(t, step.want, d.focus.At, "after %s", step.key)
	}

	_, closed = d.Key(keymap.Enter, "")
	assert.True(t, closed, "Cancel closes the dialog")

	_, closed = d.Key(keymap.Esc, "")
	assert.True(t, closed, "esc closes the dialog")

	d.id.Wipe()
	d.focus.At = soundcloudAddControl

	cmd, _ = d.Key(keymap.Enter, "")
	assert.Nil(t, cmd)
	assert.Equal(t, form.Status{Text: missingCopy + clientIDWhat, Tone: form.ToneFailed}, d.status)
}

// TestSoundCloudDialogStart covers Add source starting the sign-in once: the app reaches the
// adder as typed, a second press while the start runs starts nothing, and the started sign-in
// shows the wait with the address field in focus and the fields kept.
func TestSoundCloudDialogStart(t *testing.T) {
	t.Parallel()

	adder := newFakeSoundCloud(t)
	d := soundcloudFormDialog(t, adder)

	start, _ := d.Key(keymap.Enter, "")
	require.NotNil(t, start)

	again, _ := d.Key(keymap.Enter, "")
	assert.Nil(t, again, "a start in flight starts nothing more")

	wait, _, ok := d.Land(start())
	require.True(t, ok)
	require.NotNil(t, wait)
	assert.Equal(t, soundcloudAuthorize, d.phase)
	assert.Equal(t, soundcloudAddressControl, d.focus.At)
	assert.Equal(t, soundcloudtest.ClientSecret, d.secret.Text(), "the fields keep what was typed")
	assert.Equal(t, []string{"start " + soundcloudtest.ClientID}, adder.called())
}

// TestSoundCloudDialogWaitKeys covers the keys of the wait: typing and pasting fill the address
// field, the focus moves to Copy link, which copies the link to SoundCloud's sign-in page, and
// to Cancel, and an outcome of an older call is dropped, a start among them stopping its
// listener.
func TestSoundCloudDialogWaitKeys(t *testing.T) {
	t.Parallel()

	d, _ := startedDialog(t, newFakeSoundCloud(t))

	d.Key("h", "h")
	d.Paste("ttp")
	assert.Equal(t, "http", d.address.Text())

	d.Key("tab", "")
	assert.Equal(t, soundcloudCopyControl, d.focus.At)

	copied, closed := d.Key(keymap.Enter, "")
	require.NotNil(t, copied)
	assert.False(t, closed)
	assert.Equal(t, tea.SetClipboard(d.link.URL())(), copied(), "Copy link copies the sign-in page's link")

	d.Key("tab", "")
	assert.Equal(t, soundcloudWaitCancelControl, d.focus.At)

	cmd, closed, ok := d.Land(soundcloudAddedMsg{err: nil, owner: d, src: Source{}, gen: d.gen - 1, relinked: false})
	assert.Nil(t, cmd)
	assert.False(t, closed, "an older outcome is dropped")
	assert.True(t, ok)

	other, _ := startedDialog(t, newFakeSoundCloud(t))
	stale := soundcloudStartedMsg{err: nil, link: other.link, owner: d, gen: d.gen - 1}
	redirect := other.link.Redirect()

	d.Land(stale)
	assert.False(t, listening(t, redirect), "a start the dialog no longer waits for stops listening")

	_, _, ok = d.Land(tea.QuitMsg{})
	assert.False(t, ok)
}
