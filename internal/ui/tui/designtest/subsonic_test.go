// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
)

// TestSubsonic covers the fake recording each form it is asked about, the server's key as the
// user of a sign-in again and of an edit, and answering with the board's login or the failures
// it is given.
func TestSubsonic(t *testing.T) {
	t.Parallel()

	adder := NewSubsonic()
	password := secrets.New(BoardPassword)

	login, err := adder.TestSubsonic(t.Context(), "https://music.home.lan", "nick", password)
	require.NoError(t, err)
	assert.Equal(t, "navidrome", login.Software.Type)
	assert.Equal(t, boardAlbums, login.Albums)

	adder.AddErr = errTest

	_, _, err = adder.AddSubsonic(t.Context(), "https://music.home.lan", "nick", password)
	require.ErrorIs(t, err, errTest)

	_, err = adder.RelinkSubsonic(t.Context(), ServerKey, "https://music.home.lan", "nick", password)
	require.ErrorIs(t, err, errTest)

	edit := subsonic.Edit{Password: password, URL: "https://music.home.lan", User: "nick"}

	_, err = adder.EditSubsonic(t.Context(), ServerKey, "Home", &edit)
	require.ErrorIs(t, err, errTest)

	login, err = adder.TestSubsonicEdit(t.Context(), ServerKey, &edit)
	require.NoError(t, err)
	assert.Equal(t, boardAlbums, login.Albums)

	require.Len(t, adder.Forms, 5)
	assert.Equal(t, SubsonicForm{Password: password, URL: "https://music.home.lan", User: ServerKey}, adder.Forms[2])
	assert.Equal(t, adder.Forms[2], adder.Forms[4])
}
