// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
)

// TestSubsonic covers the fake recording each form it is asked about, with the server's key as
// the user of a sign-in again and of an edit. It also covers the fake answering with the board's
// login or the failures it is given.
func TestSubsonic(t *testing.T) {
	t.Parallel()

	adder := NewSubsonic()
	password := secrets.New(designtest.BoardPassword)

	in := &signin.Inputs{
		Text:    map[string]string{signin.FieldURL: "https://music.home.lan", signin.FieldUser: "nick"},
		Secrets: map[string]secrets.Secret{signin.FieldPassword: password},
	}

	found, err := adder.test(t.Context(), accounts.KindSubsonic, signin.MethodPassword, in)
	require.NoError(t, err)
	assert.Equal(t, "Navidrome 0.58", found.Summary)
	assert.Equal(t, boardAlbums, found.Albums)

	adder.AddErr = errTest

	flow, err := adder.begin(t.Context(), accounts.KindSubsonic, signin.MethodPassword, in)
	require.NoError(t, err)

	_, found, err = adder.add(t.Context(), accounts.KindSubsonic, "", flow)
	require.ErrorIs(t, err, errTest)
	assert.Equal(t, boardAlbums, found.Albums)

	flow, err = adder.beginAgain(t.Context(), designtest.ServerKey, signin.MethodPassword, in)
	require.NoError(t, err)

	_, err = adder.signInAgain(t.Context(), designtest.ServerKey, flow)
	require.ErrorIs(t, err, errTest)

	_, err = adder.edit(t.Context(), designtest.ServerKey, "Home", signin.MethodPassword, in)
	require.ErrorIs(t, err, errTest)

	found, err = adder.testEdit(t.Context(), designtest.ServerKey, signin.MethodPassword, in)
	require.NoError(t, err)
	assert.Equal(t, boardAlbums, found.Albums)

	require.Len(t, adder.Forms, 5)
	assert.Equal(t, SubsonicForm{Password: password, URL: "https://music.home.lan", User: designtest.ServerKey}, adder.Forms[2])
	assert.Equal(t, adder.Forms[2], adder.Forms[4])
}

// TestErrRefused covers the refusal a Subsonic server's driver reports, which falls in both
// categories the frontends read and keeps its text.
func TestErrRefused(t *testing.T) {
	t.Parallel()

	require.ErrorIs(t, ErrRefused, source.ErrSignIn)
	require.ErrorIs(t, ErrRefused, signin.ErrRefused)
	assert.EqualError(t, ErrRefused, "the server refused the user name or password")
}
