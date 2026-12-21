// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"errors"
	"os"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	gofiaccounts "github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/call/mocks"
)

// TestMain points the home and XDG directories at a temporary directory.
//
// The package's flow tests run a TUI that opens a session under them.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// TestNew covers Add Navidrome / Subsonic as it opens, titled for an add, with its fields empty,
// Add source as its action, and the focus on the Server URL.
func TestNew(t *testing.T) {
	t.Parallel()

	d := New(deps(t, accounts.NewAccounts(t)), named(t, gofiaccounts.KindSubsonic))

	assert.Equal(t, "Add Navidrome / Subsonic", d.title)
	assert.Equal(t, caption.AddSourceLabel, d.action)
	assert.True(t, d.inputs.Input(urlField).Empty())
	assert.True(t, designtest.Masks(t, d.inputs.Input(passwordField)))
	assert.Equal(t, d.control(signin.FieldURL), designtest.Focused(t, d))
	assert.Equal(t, form.Status{Text: "", Tone: form.ToneNone}, d.status)
}

// TestNewSignIn covers the dialog that signs in to a server again, titled for the server, with its
// address and user filled in, Sign in as its action, and the focus on the password.
func TestNewSignIn(t *testing.T) {
	t.Parallel()

	d := newSignIn(deps(t, accounts.NewAccounts(t)), named(t, gofiaccounts.KindSubsonic), boardServer())

	assert.Equal(t, "Sign in to Navidrome", d.title)
	assert.Equal(t, caption.SignInCopy, d.action)
	assert.Equal(t, "https://music.home.lan", d.inputs.Input(urlField).Text())
	assert.Equal(t, "nick", d.inputs.Input(userField).Text())
	assert.Equal(t, d.control(signin.FieldPassword), designtest.Focused(t, d))
	assert.Equal(t, designtest.ServerKey, d.key)
}

// TestDialogLand covers the outcomes the dialog takes in. An add that succeeds closes it, and a
// message that is no outcome of its own is left alone.
func TestDialogLand(t *testing.T) {
	t.Parallel()

	d := filledDialog(t, accounts.NewAccounts(t))

	cmd, _ := d.Key(keymap.Enter, "")
	assert.True(t, designtest.Landed(t, d, cmd))

	_, _, ok := d.Land(tea.KeyPressMsg{})
	assert.False(t, ok)

	d.Release()
	assert.True(t, d.inputs.Input(passwordField).Empty())
}

// TestReleasePaste covers the wait for the browser as the dialog closes. Its field is wiped, since
// the address pasted into it can include the sign-in's code.
func TestReleasePaste(t *testing.T) {
	t.Parallel()

	d, _ := soundcloudStarted(t, newSoundCloud(t))
	require.Equal(t, 0, designtest.Focused(t, d), "the address field has focus")

	d.Paste("http://127.0.0.1:8765/callback?code=secret")
	require.False(t, d.paste.Address().Empty())

	d.Release()
	assert.True(t, d.paste.Address().Empty(), "the pasted address is wiped")
}

// TestNewEdit covers the dialog as it opens. It is titled Edit and the server's name, with its
// name, address, and user filled in. The password is empty and the focus is on the name.
func TestNewEdit(t *testing.T) {
	t.Parallel()

	d := editDialog(t, nil)

	assert.Equal(t, "Edit Navidrome", d.title)
	assert.Equal(t, boardServerName, d.name.Text())
	assert.Equal(t, "https://music.home.lan", d.inputs.Input(urlField).Text())
	assert.Equal(t, "nick", d.inputs.Input(userField).Text())
	assert.True(t, d.inputs.Input(passwordField).Empty())
	assert.True(t, designtest.Masks(t, d.inputs.Input(passwordField)))
	assert.Same(t, &d.name, d.field())
	assert.Equal(t, form.Gaps(d.fields()), d.Gaps())
}

// TestEditLand covers the outcomes the dialog takes in. A saved edit closes the dialog. An earlier
// save it stopped waiting for is its own but changes nothing, and another dialog's outcome is not
// its own.
func TestEditLand(t *testing.T) {
	t.Parallel()

	editor := mocks.NewMockAccounts(t)
	d := editDialog(t, editor)

	editor.EXPECT().Edit(mock.Anything, designtest.ServerKey, boardServerName, signin.MethodPassword, mock.Anything).
		Return(source.Connection{}, nil).Once()

	stale := d.submit()

	_, closed, ok := d.Land(ask.SourceEditedMsg{Err: errors.New("late"), Owner: d, Conn: source.Connection{}, Gen: 0})
	assert.True(t, ok, "an old outcome is the dialog's")
	assert.False(t, closed)

	_, _, ok = d.Land(ask.SourceEditedMsg{Err: nil, Owner: nil, Conn: source.Connection{}, Gen: d.gen})
	assert.False(t, ok, "another dialog's outcome")

	assert.True(t, designtest.Landed(t, d, stale), "a saved edit closes the dialog")
}

// TestControlPlaces covers the places of the controls in the focus order. The buttons come after
// the fields, and an edit's name comes first. A control the dialog has not has no place.
func TestControlPlaces(t *testing.T) {
	t.Parallel()

	add := New(deps(t, nil), named(t, gofiaccounts.KindSubsonic))

	assert.Equal(t, []int{0, 1, 2, 3, 4, 5, 6}, []int{
		add.control(signin.FieldURL), add.control(signin.FieldUser), add.control(signin.FieldPassword),
		add.control(testControl), add.control(switchControl), add.control(cancelControl),
		add.control(actionControl),
	})
	assert.Equal(t, -1, add.control(nameControl), "an add has no name field")
	assert.Equal(t, -1, add.control("server"))

	edit := editDialog(t, nil)

	assert.Equal(t, []int{0, 1, 4, 5, 7}, []int{
		edit.control(nameControl), edit.control(signin.FieldURL), edit.control(testControl),
		edit.control(switchControl), edit.control(actionControl),
	})
}

// TestLandOtherMode covers an outcome of the other mode's call, which an add or an edit leaves
// alone.
func TestLandOtherMode(t *testing.T) {
	t.Parallel()

	add := New(deps(t, nil), named(t, gofiaccounts.KindSubsonic))

	_, _, ok := add.Land(ask.SourceEditedMsg{Err: nil, Owner: add, Conn: source.Connection{}, Gen: 0})
	assert.False(t, ok, "an add takes no edit's outcome")

	edit := editDialog(t, nil)

	_, _, ok = edit.Land(ask.ServerAddedMsg{
		Err: nil, Conn: source.Connection{}, Owner: edit, Albums: 0, Gen: 0, Relinked: false,
	})
	assert.False(t, ok, "an edit takes no add's outcome")
}
