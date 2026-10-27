// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// boardServerName is what the Sources board calls its Navidrome server.
const boardServerName = "Navidrome"

// deps returns the dialogs' dependencies over adder and editor, with their calls run at once.
func deps(t *testing.T, adder Adder, editor Editor) Deps {
	t.Helper()

	return Deps{Adder: adder, Editor: editor, Run: designtest.Run(t)}
}

// boardServer returns the Navidrome server the Sources board lists, with its address and user.
func boardServer() *signindialog.Source {
	return &signindialog.Source{Key: designtest.ServerKey, Name: boardServerName, URL: "https://music.home.lan", User: "nick"}
}

// typeInto types text into the dialog one key press at a time.
func typeInto(d *Dialog, text string) {
	for _, char := range text {
		d.Key(string(char), string(char))
	}
}

// filledDialog returns the dialog with the board's address, user and password typed in, over
// adder, with the focus on the password.
func filledDialog(t *testing.T, adder Adder) *Dialog {
	t.Helper()

	d := New(deps(t, adder, nil))

	typeInto(d, "https://music.home.lan")
	d.Key(keymap.Enter, "")
	typeInto(d, "nick")
	d.Key(keymap.NextFocus, "")
	d.Paste(designtest.BoardPassword)

	require.Equal(t, PasswordControl, d.focus.At)

	return d
}

// editDialog returns the Edit dialog of the board's Navidrome server with editor, its address
// and user filled in.
func editDialog(t *testing.T, editor Editor) *EditDialog {
	t.Helper()

	return NewEdit(deps(t, nil, editor), boardServer())
}

// TestNew covers Add Navidrome / Subsonic as it opens: titled for an add, its fields empty, Add
// source its action, and the focus on the Server URL.
func TestNew(t *testing.T) {
	t.Parallel()

	d := New(deps(t, designtest.NewSubsonic(), nil))

	assert.Equal(t, "Add Navidrome / Subsonic", d.title)
	assert.Equal(t, signindialog.AddSourceCopy, d.action)
	assert.True(t, d.url.Empty())
	assert.True(t, d.password.Masked())
	assert.Equal(t, URLControl, d.Focus())
	assert.Equal(t, form.Status{Text: "", Tone: form.ToneNone}, d.Status())
}

// TestNewSignIn covers the dialog that signs in to a server again: titled for the server, its
// address and user filled in, Sign in its action, and the focus on the password.
func TestNewSignIn(t *testing.T) {
	t.Parallel()

	d := NewSignIn(deps(t, designtest.NewSubsonic(), nil), boardServer())

	assert.Equal(t, "Sign in to Navidrome", d.title)
	assert.Equal(t, signindialog.SignInCopy, d.action)
	assert.Equal(t, "https://music.home.lan", d.url.Text())
	assert.Equal(t, "nick", d.user.Text())
	assert.Equal(t, PasswordControl, d.Focus())
	assert.Equal(t, designtest.ServerKey, d.relink)
}

// TestDialogLand covers the outcomes the dialog takes in: the add that succeeds closing it, and
// a message that is no outcome of its own left alone.
func TestDialogLand(t *testing.T) {
	t.Parallel()

	d := filledDialog(t, designtest.NewSubsonic())

	cmd, _ := d.Key(keymap.Enter, "")
	assert.True(t, designtest.Landed(t, d, cmd))

	_, _, ok := d.Land(tea.KeyPressMsg{})
	assert.False(t, ok)

	d.Release()
	assert.True(t, d.password.Empty())
}
