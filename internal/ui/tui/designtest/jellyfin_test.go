// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
)

// TestJellyfin covers the fake starting Quick Connect against its server with the board's code,
// adding, signing in and editing with it or a password, recording each call, and a held wait
// ending with its context.
func TestJellyfin(t *testing.T) {
	t.Parallel()

	adder := NewJellyfin(t)

	qc, err := adder.StartJellyfin(t.Context(), adder.Server.URL)
	require.NoError(t, err)
	assert.Equal(t, BoardQuickCode, qc.Code())

	conn, err := adder.AddJellyfin(t.Context(), qc)
	require.NoError(t, err)
	assert.Equal(t, accounts.KindJellyfin, conn.Acct.Kind)

	_, err = adder.RelinkJellyfin(t.Context(), "jellyfin:5", qc)
	require.NoError(t, err)

	_, err = adder.AddJellyfinPassword(t.Context(), BoardJellyfinURL, "nick", secrets.New("pw"))
	require.NoError(t, err)

	_, err = adder.RelinkJellyfinPassword(t.Context(), "jellyfin:5", BoardJellyfinURL, "nick", secrets.New("pw"))
	require.NoError(t, err)

	edit, err := adder.StartJellyfinEdit(t.Context(), "jellyfin:5", adder.Server.URL)
	require.NoError(t, err)
	assert.Equal(t, BoardQuickCode, edit.Code())

	_, err = adder.EditJellyfin(t.Context(), "jellyfin:5", "Den", BoardJellyfinURL)
	require.NoError(t, err)

	_, err = adder.EditJellyfinPassword(t.Context(), "jellyfin:5", "Den", BoardJellyfinURL, "nick", secrets.New("pw"))
	require.NoError(t, err)

	_, err = adder.EditJellyfinQuick(t.Context(), "jellyfin:5", "Den", edit)
	require.NoError(t, err)

	adder.Hold = true

	held, stop := context.WithCancel(t.Context())
	stop()

	_, err = adder.AddJellyfin(held, qc)
	require.ErrorIs(t, err, context.Canceled)

	assert.Equal(t, []string{
		"start", "add", "relink jellyfin:5", "password nick pw", "relink-password jellyfin:5 nick pw",
		"start-edit jellyfin:5", "edit jellyfin:5 Den", "edit-password jellyfin:5 nick pw", "edit-quick jellyfin:5",
		"add",
	}, adder.Calls)
}
