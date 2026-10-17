// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// TestSubsonic covers the fake recording each form it is asked about, the server's key as the
// user of a sign-in again, and answering with the board's login or the failures it is given.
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

	require.Len(t, adder.Forms, 3)
	assert.Equal(t, SubsonicForm{Password: password, URL: "https://music.home.lan", User: ServerKey}, adder.Forms[2])
}
