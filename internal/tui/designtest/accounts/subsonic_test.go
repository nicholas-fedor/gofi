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
	subsonickind "github.com/nicholas-fedor/gofi/internal/source/kinds/subsonic"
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

	found, err := adder.Test(t.Context(), accounts.KindSubsonic, subsonickind.MethodPassword, in)
	require.NoError(t, err)
	assert.Equal(t, "Navidrome 0.58", found.Summary)
	assert.Equal(t, boardAlbums, found.Albums)

	adder.AddErr = errTest

	flow, err := adder.Begin(t.Context(), accounts.KindSubsonic, subsonickind.MethodPassword, in)
	require.NoError(t, err)

	_, found, err = adder.Add(t.Context(), accounts.KindSubsonic, flow)
	require.ErrorIs(t, err, errTest)
	assert.Equal(t, boardAlbums, found.Albums)

	flow, err = adder.BeginAgain(t.Context(), designtest.ServerKey, subsonickind.MethodPassword, in)
	require.NoError(t, err)

	_, err = adder.SignInAgain(t.Context(), designtest.ServerKey, flow)
	require.ErrorIs(t, err, errTest)

	_, err = adder.Edit(t.Context(), designtest.ServerKey, "Home", subsonickind.MethodPassword, in)
	require.ErrorIs(t, err, errTest)

	found, err = adder.TestEdit(t.Context(), designtest.ServerKey, subsonickind.MethodPassword, in)
	require.NoError(t, err)
	assert.Equal(t, boardAlbums, found.Albums)

	require.Len(t, adder.Forms, 5)
	assert.Equal(t, SubsonicForm{Password: password, URL: "https://music.home.lan", User: designtest.ServerKey}, adder.Forms[2])
	assert.Equal(t, adder.Forms[2], adder.Forms[4])
}
