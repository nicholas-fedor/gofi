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
)

// TestSoundCloudDialogKeys covers the keys of the Add SoundCloud form: typing fills the field in
// focus, tab, shift+tab and the arrows move the focus around the four controls, enter on the
// client ID moves on, enter on an empty field's form names the field left empty, an edit clears
// that, Cancel and esc close the dialog, and enter on the client secret starts the sign-in.
func TestSoundCloudDialogKeys(t *testing.T) {
	t.Parallel()

	d := newSoundCloudDialog(t.Context(), newFakeSoundCloud(t), testRun(t))
	t.Cleanup(d.release)

	assert.Equal(t, soundcloudTitle, d.title)
	assert.Equal(t, soundcloudIDControl, d.focus.at)

	d.key("a", "a")
	assert.Equal(t, "a", d.id.text())

	_, closed := d.key(keymap.Enter, "")
	assert.False(t, closed)
	assert.Equal(t, soundcloudSecretControl, d.focus.at, "enter on the client ID moves on")

	cmd, _ := d.key(keymap.Enter, "")
	assert.Nil(t, cmd)
	assert.Equal(t, flowStatus{text: missingCopy + clientSecretWhat, tone: toneFailed}, d.status)

	d.key("s", "s")
	assert.Equal(t, flowStatus{text: "", tone: toneNone}, d.status, "an edit clears the failure")
	assert.Equal(t, "s", d.secret.text())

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
		d.key(step.key, "")
		assert.Equal(t, step.want, d.focus.at, "after %s", step.key)
	}

	_, closed = d.key(keymap.Enter, "")
	assert.True(t, closed, "Cancel closes the dialog")

	_, closed = d.key(keymap.Esc, "")
	assert.True(t, closed, "esc closes the dialog")

	d.id.wipe()
	d.focus.at = soundcloudAddControl

	cmd, _ = d.key(keymap.Enter, "")
	assert.Nil(t, cmd)
	assert.Equal(t, flowStatus{text: missingCopy + clientIDWhat, tone: toneFailed}, d.status)
}

// TestSoundCloudDialogStart covers Add source starting the sign-in once: the app reaches the
// adder as typed, a second press while the start runs starts nothing, and the started sign-in
// shows the wait with the address field in focus and the fields kept.
func TestSoundCloudDialogStart(t *testing.T) {
	t.Parallel()

	adder := newFakeSoundCloud(t)
	d := soundcloudFormDialog(t, adder)

	start, _ := d.key(keymap.Enter, "")
	require.NotNil(t, start)

	again, _ := d.key(keymap.Enter, "")
	assert.Nil(t, again, "a start in flight starts nothing more")

	wait, _, ok := d.land(start())
	require.True(t, ok)
	require.NotNil(t, wait)
	assert.Equal(t, soundcloudAuthorize, d.phase)
	assert.Equal(t, soundcloudAddressControl, d.focus.at)
	assert.Equal(t, soundcloudtest.ClientSecret, d.secret.text(), "the fields keep what was typed")
	assert.Equal(t, []string{"start " + soundcloudtest.ClientID}, adder.called())
}

// TestSoundCloudDialogWaitKeys covers the keys of the wait: typing and pasting fill the address
// field, the focus moves to Copy link, which copies the link to SoundCloud's sign-in page, and
// to Cancel, and an outcome of an older call is dropped, a start among them stopping its
// listener.
func TestSoundCloudDialogWaitKeys(t *testing.T) {
	t.Parallel()

	d, _ := startedDialog(t, newFakeSoundCloud(t))

	d.key("h", "h")
	d.paste("ttp")
	assert.Equal(t, "http", d.address.text())

	d.key("tab", "")
	assert.Equal(t, soundcloudCopyControl, d.focus.at)

	copied, closed := d.key(keymap.Enter, "")
	require.NotNil(t, copied)
	assert.False(t, closed)
	assert.Equal(t, tea.SetClipboard(d.link.URL())(), copied(), "Copy link copies the sign-in page's link")

	d.key("tab", "")
	assert.Equal(t, soundcloudWaitCancelControl, d.focus.at)

	cmd, closed, ok := d.land(soundcloudAddedMsg{err: nil, owner: d, src: Source{}, gen: d.gen - 1, relinked: false})
	assert.Nil(t, cmd)
	assert.False(t, closed, "an older outcome is dropped")
	assert.True(t, ok)

	other, _ := startedDialog(t, newFakeSoundCloud(t))
	stale := soundcloudStartedMsg{err: nil, link: other.link, owner: d, gen: d.gen - 1}
	redirect := other.link.Redirect()

	d.land(stale)
	assert.False(t, listening(t, redirect), "a start the dialog no longer waits for stops listening")

	_, _, ok = d.land(tea.QuitMsg{})
	assert.False(t, ok)
}
