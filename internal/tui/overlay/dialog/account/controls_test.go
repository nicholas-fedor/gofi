// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	gofiaccounts "github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/call/mocks"
)

// keyServer returns the Navidrome server of the API key boards, which signs in with an API key and
// so has no user.
//
// Returns:
//   - *ask.Source: the server.
func keyServer() *ask.Source {
	return &ask.Source{
		Key: designtest.ServerKey, Name: boardServerName, URL: "https://music.home.lan", User: "",
		Method: signin.MethodAPIKey,
	}
}

// TestSubsonicSwitch covers Subsonic's two methods, each with Test and the switch side by side, and
// the switch to the API key and back, which puts the focus on the key and keeps the address.
func TestSubsonicSwitch(t *testing.T) {
	t.Parallel()

	subsonic := named(t, gofiaccounts.KindSubsonic)
	assert.Equal(t, []string{testControl, switchControl}, leftNames(&subsonic.Methods[0]))
	assert.Equal(t, []string{testControl, switchControl}, leftNames(&subsonic.Methods[1]))

	d := New(deps(t, nil), subsonic)
	typeInto(d, "https://music.home.lan")

	assert.Equal(t, []string{testControl, switchControl}, d.leftNames())
	assert.Equal(t, subsonic.Methods[0].Switch, d.shown().Switch)

	_, closed := d.pressLeft(switchControl)
	require.False(t, closed)

	assert.Equal(t, signin.MethodAPIKey, d.shown().Name)
	assert.Equal(t, d.control(signin.FieldAPIKey), designtest.Focused(t, d), "the focus moves to the key")
	assert.Equal(t, "https://music.home.lan", d.inputs.Input(signin.FieldURL).Text(), "the address stays")
	assert.Equal(t, -1, d.control(signin.FieldUser), "the key has no user")
	assert.Equal(t, subsonic.Methods[1].Switch, d.shown().Switch)

	d.pressLeft(switchControl)
	assert.Equal(t, signin.MethodPassword, d.shown().Name)
}

// TestOpenOnMethod covers the dialogs opening on the method the source signs in with. An edit and a
// sign-in again of an API-key source show the key. A method the kind has not, or none, leaves the
// first method shown.
func TestOpenOnMethod(t *testing.T) {
	t.Parallel()

	edit := newEdit(deps(t, nil), named(t, gofiaccounts.KindSubsonic), keyServer())
	assert.Equal(t, signin.MethodAPIKey, edit.shown().Name)
	assert.Equal(t, 0, designtest.Focused(t, edit), "an edit starts on the name")
	assert.Equal(t, edit.controls(), edit.focus.Count)

	again := newSignIn(deps(t, nil), named(t, gofiaccounts.KindSubsonic), keyServer())
	assert.Equal(t, signin.MethodAPIKey, again.shown().Name)
	assert.Equal(t, again.control(signin.FieldAPIKey), designtest.Focused(t, again), "a sign-in starts on the key")
	assert.Equal(t, again.controls(), again.focus.Count)

	for _, method := range []string{"", "token"} {
		src := keyServer()
		src.Method = method

		d := newEdit(deps(t, nil), named(t, gofiaccounts.KindSubsonic), src)
		assert.Equal(t, signin.MethodPassword, d.shown().Name, method)
		assert.True(t, d.keepsStored(), "a method not known keeps the stored secrets, %q", method)
	}
}

// TestEditKeepsOwnSecret covers an edit of an API-key source. Save with the key left empty keeps
// the stored key and saves on the API key method. An edit switched to the password needs the
// password, says so, and calls nothing.
func TestEditKeepsOwnSecret(t *testing.T) {
	t.Parallel()

	editor := mocks.NewMockAccounts(t)
	editor.EXPECT().Edit(mock.Anything, designtest.ServerKey, boardServerName, signin.MethodAPIKey,
		mock.MatchedBy(func(in *signin.Inputs) bool { return len(in.Secrets) == 1 })).
		Return(source.Connection{}, nil).Once()

	d := newEdit(deps(t, editor), named(t, gofiaccounts.KindSubsonic), keyServer())
	assert.True(t, d.keepsStored())
	assert.True(t, designtest.Landed(t, d, d.submit()), "the edit saves with the key kept")

	switched := newEdit(deps(t, editor), named(t, gofiaccounts.KindSubsonic), keyServer())
	switched.pressLeft(switchControl)
	typeInto(switched, "nick")

	assert.False(t, switched.keepsStored())
	assert.Nil(t, switched.submit(), "the password is needed")
	assert.Equal(t, form.Status{Text: "Enter the password", Tone: form.ToneFailed}, switched.status)
	assert.Nil(t, switched.test(), "a test needs it too")
}
