// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	gofiaccounts "github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/call"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// TestDialogKeys covers the keys that close the dialog, esc and Cancel. It also covers the focus
// moving round its controls, and keys on a button typing nothing.
func TestDialogKeys(t *testing.T) {
	t.Parallel()

	d := New(deps(t, accounts.NewAccounts(t)), named(t, gofiaccounts.KindSubsonic))

	_, closed := d.Key(keymap.Esc, "")
	assert.True(t, closed)

	d.Key(keymap.PrevFocus, "")
	assert.Equal(t, d.control(actionControl), d.focus.At)
	d.Key(keymap.PrevFocus, "")
	assert.Equal(t, d.control(cancelControl), d.focus.At)

	d.Key("x", "x")
	d.Paste("pasted")
	assert.True(t, d.inputs.Input(urlField).Empty())

	_, closed = d.Key(keymap.Enter, "")
	assert.True(t, closed)
}

// TestEditKeys covers the keys. Enter moves on from the name, the address and the user. Typing
// edits the field in focus and clears the status line, and a paste goes into it. The focus keys
// move the focus, and esc closes the dialog.
func TestEditKeys(t *testing.T) {
	t.Parallel()

	d := editDialog(t, nil)
	d.status = form.Status{Text: status.MissingCopy + status.NameWhatCopy, Tone: form.ToneFailed}

	designtest.Keys(t, d, keymap.Backspace, "x")
	assert.Equal(t, "Navidromx", d.name.Text())
	assert.Equal(t, form.ToneNone, d.status.Tone)

	designtest.Keys(t, d, keymap.Enter, keymap.Enter, keymap.Enter)
	assert.Same(t, d.inputs.Input(passwordField), d.field())

	d.Paste("secret")
	assert.Equal(t, "secret", d.inputs.Input(passwordField).Text())

	designtest.Keys(t, d, keymap.NextFocus)
	assert.Nil(t, d.field(), "Test takes no text")
	d.Paste("ignored")

	_, closed := d.Key(keymap.Esc, "")
	assert.True(t, closed)

	d.Release()
	assert.True(t, d.inputs.Input(passwordField).Empty())
}

// TestDialogClick covers clicks on Add Navidrome / Subsonic. A click on a field focuses it, and a
// click on Test tests the login. A place past the controls clicks nothing. Cancel closes the
// dialog.
func TestDialogClick(t *testing.T) {
	t.Parallel()

	d := filledDialog(t, accounts.NewAccounts(t))

	cmd, closed := d.Click(d.control(signin.FieldUser))
	assert.Nil(t, cmd)
	assert.False(t, closed)
	assert.Equal(t, d.control(signin.FieldUser), designtest.Focused(t, d))

	cmd, _ = d.Click(d.control(testControl))
	require.NotNil(t, cmd)

	cmd, closed = d.Click(d.controls())
	assert.Nil(t, cmd)
	assert.False(t, closed, "a place past the controls clicks nothing")
	assert.Equal(t, d.control(testControl), designtest.Focused(t, d))

	_, closed = d.Click(d.control(cancelControl))
	assert.True(t, closed)
}

// TestEditClick covers clicks on the Edit dialog. A click on a field focuses it, and a click on
// Cancel closes the dialog. A click outside the controls changes nothing.
func TestEditClick(t *testing.T) {
	t.Parallel()

	d := editDialog(t, nil)

	cmd, closed := d.Click(d.control(signin.FieldUser))
	assert.Nil(t, cmd)
	assert.False(t, closed)
	assert.Same(t, d.inputs.Input(userField), d.field())

	_, closed = d.Click(d.controls())
	assert.False(t, closed)
	assert.Same(t, d.inputs.Input(userField), d.field())

	_, closed = d.Click(d.control(cancelControl))
	assert.True(t, closed)
}

// TestRelink covers the edit of a kind that offers to sign in again. It is titled Edit and the
// source's name, with its Name field alone in focus and no code to start. Link again shows at the
// left. It closes the dialog and requests the dialog that signs in to the source again.
func TestRelink(t *testing.T) {
	t.Parallel()

	d := newEdit(deps(t, accounts.NewAccounts(t)), named(t, gofiaccounts.KindPlex), boardPlex())
	assert.Equal(t, "Edit Plex", d.title)
	assert.Equal(t, d.control(nameControl), d.focus.At)
	assert.Equal(t, 1, d.control(relinkControl), "Link again follows the name")

	frame := drawn(t, d).Plain()
	for _, want := range []string{"╭─ Edit Plex ─", form.NameCopy, "Link again", "Cancel    Save"} {
		assert.Contains(t, frame, want)
	}

	assert.NotContains(t, frame, "plex.tv/link")

	designtest.Keys(t, d, "-", "2")
	assert.Equal(t, "Plex-2", d.name.Text())

	cmd, closed := d.Click(d.control(relinkControl))
	require.NotNil(t, cmd)
	assert.True(t, closed)
	assert.Equal(t, ask.AgainMsg{Key: accounts.PlexKey}, cmd())
}

// TestPasteFormKeys covers the keys of SoundCloud's form. Typing fills the field in focus. Tab,
// shift+tab and the arrows move the focus around the four controls. Enter on the client ID moves
// on. Enter on an empty field's form names the field left empty, and an edit clears that. Cancel
// and esc close the dialog. Add source names an empty client ID.
func TestPasteFormKeys(t *testing.T) {
	t.Parallel()

	d := New(deps(t, soundcloudOver(t, newSoundCloud(t))), named(t, gofiaccounts.KindSoundCloud))
	t.Cleanup(d.Release)

	id, secret := d.control(signin.FieldClientID), d.control(signin.FieldClientSecret)
	cancel, add := d.control(cancelControl), d.control(actionControl)

	assert.Equal(t, "Add SoundCloud", d.title)
	assert.Equal(t, id, d.focus.At)
	assert.Equal(t, -1, d.control(testControl), "a method that waits for the browser has no Test")

	d.Key("a", "a")
	assert.Equal(t, "a", d.inputs.Input(signin.FieldClientID).Text())

	_, closed := d.Key(keymap.Enter, "")
	assert.False(t, closed)
	assert.Equal(t, secret, d.focus.At, "enter on the client ID moves on")

	cmd, _ := d.Key(keymap.Enter, "")
	assert.Nil(t, cmd)
	assert.Equal(t, form.Status{
		Text: status.MissingCopy + signindialog.ClientSecretWhat, Tone: form.ToneFailed,
	}, d.status)

	d.Key("s", "s")
	assert.Equal(t, form.Status{Text: "", Tone: form.ToneNone}, d.status, "an edit clears the failure")
	assert.Equal(t, "s", d.inputs.Input(signin.FieldClientSecret).Text())

	for _, step := range []struct {
		key  string
		want int
	}{
		{key: "tab", want: cancel},
		{key: "down", want: add},
		{key: "tab", want: id},
		{key: "shift+tab", want: add},
		{key: "up", want: cancel},
	} {
		d.Key(step.key, "")
		assert.Equal(t, step.want, d.focus.At, "after %s", step.key)
	}

	_, closed = d.Key(keymap.Enter, "")
	assert.True(t, closed, "Cancel closes the dialog")

	_, closed = d.Key(keymap.Esc, "")
	assert.True(t, closed, "esc closes the dialog")

	d.inputs.Input(signin.FieldClientID).Wipe()
	d.focus.At = add

	cmd, _ = d.Key(keymap.Enter, "")
	assert.Nil(t, cmd)
	assert.Equal(t, form.Status{Text: status.MissingCopy + signindialog.ClientIDWhat, Tone: form.ToneFailed}, d.status)
}

// TestPasteWaitKeys covers the keys of the wait for the browser. Typing and pasting fill the
// address field. The focus moves to Copy link and to Cancel. Copy link copies the link to
// SoundCloud's sign-in page. An outcome of an older call is dropped, and a dropped start stops its
// listener.
func TestPasteWaitKeys(t *testing.T) {
	t.Parallel()

	d, _ := soundcloudStarted(t, newSoundCloud(t))

	d.Key("h", "h")
	d.Paste("ttp")
	assert.Equal(t, "http", d.paste.Address().Text())

	d.Key(keymap.NextFocus, "")
	assert.Equal(t, d.control(copyControl), d.focus.At)

	copied, closed := d.Key(keymap.Enter, "")
	require.NotNil(t, copied)
	assert.False(t, closed)
	assert.Equal(t, ask.CopyMsg{Text: d.paste.Prompt().URL}, copied(), "Copy link copies the sign-in page's link")

	d.Key(keymap.NextFocus, "")
	assert.Equal(t, d.control(cancelControl), d.focus.At)

	cmd, closed, ok := d.Land(ask.ServerAddedMsg{
		Err: nil, Owner: d, Conn: source.Connection{}, Albums: ask.NoCount, Gen: d.gen - 1, Relinked: false,
	})
	assert.Nil(t, cmd)
	assert.False(t, closed, "an older outcome is dropped")
	assert.True(t, ok)

	other, _ := soundcloudStarted(t, newSoundCloud(t))
	stale := call.StartedMsg{
		Err: nil, Flow: other.pending.Flow(), Owner: d, Name: "", Prompt: other.paste.Prompt(), Gen: d.gen - 1,
	}
	redirect := other.paste.Prompt().Redirect

	d.Land(stale)
	assert.False(t, accounts.Listening(t, redirect), "a start the dialog no longer waits for stops listening")

	_, _, ok = d.Land(tea.QuitMsg{})
	assert.False(t, ok)
}

// TestRenameKeys covers SoundCloud's Edit dialog. It shows its Name alone, with no button at the
// left. Enter on the name renames the source.
func TestRenameKeys(t *testing.T) {
	t.Parallel()

	adder := newSoundCloud(t)
	d := newEdit(deps(t, soundcloudOver(t, adder)), named(t, gofiaccounts.KindSoundCloud), boardSoundCloud())

	assert.Equal(t, []string{cancelControl, actionControl}, d.buttons())
	assert.Equal(t, 1, d.fields())

	d.Paste("-work")

	cmd, closed := d.Key(keymap.Enter, "")
	require.NotNil(t, cmd)
	assert.False(t, closed)
	assert.True(t, designtest.Landed(t, d, cmd), "the rename closes the dialog")
	assert.Equal(t, []string{"rename " + accounts.SoundCloudKey + " SoundCloud-work"}, adder.Called())
}
