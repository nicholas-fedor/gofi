// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	jellyfinkind "github.com/nicholas-fedor/gofi/internal/source/kinds/jellyfin"
)

// TestJellyfin covers the fake's Quick Connect showing the board's code. It covers adding, signing
// in and editing with Quick Connect or a password, and recording each call. It also covers a held
// wait ending with its context.
func TestJellyfin(t *testing.T) {
	t.Parallel()

	adder, ctx := NewJellyfin(t), t.Context()
	quick := &signin.Inputs{Text: map[string]string{signin.FieldURL: BoardJellyfinURL}, Secrets: nil}
	password := &signin.Inputs{
		Text:    map[string]string{signin.FieldURL: BoardJellyfinURL, signin.FieldUser: "nick"},
		Secrets: map[string]secrets.Secret{signin.FieldPassword: secrets.New("pw")},
	}

	flow, err := adder.Begin(ctx, accounts.KindJellyfin, jellyfinkind.MethodQuickConnect, quick)
	require.NoError(t, err)

	step, err := flow.Next(ctx)
	require.NoError(t, err)
	assert.Equal(t, signin.Prompt{Code: BoardQuickCode, URL: "", Expires: 0}, step)

	conn, _, err := adder.Add(ctx, accounts.KindJellyfin, flow)
	require.NoError(t, err)
	assert.Equal(t, accounts.KindJellyfin, conn.Kind)

	flow, err = adder.BeginAgain(ctx, "jellyfin:5", jellyfinkind.MethodPassword, password)
	require.NoError(t, err)

	_, err = adder.SignInAgain(ctx, "jellyfin:5", flow)
	require.NoError(t, err)

	_, err = adder.Edit(ctx, "jellyfin:5", "Den", jellyfinkind.MethodPassword, quick)
	require.NoError(t, err)

	_, err = adder.Edit(ctx, "jellyfin:5", "Den", jellyfinkind.MethodPassword, password)
	require.NoError(t, err)

	flow, err = adder.BeginAgain(ctx, "jellyfin:5", jellyfinkind.MethodQuickConnect, quick)
	require.NoError(t, err)

	_, err = flow.Next(ctx)
	require.NoError(t, err)

	adder.Hold = true

	held, stop := context.WithCancel(ctx)
	stop()

	_, err = adder.EditSignIn(held, "jellyfin:5", "Den", flow)
	require.ErrorIs(t, err, context.Canceled)
	require.NoError(t, flow.Close())

	assert.Equal(t, []string{
		"start", "add", "password-again jellyfin:5 nick pw", "relink jellyfin:5", "edit jellyfin:5 Den",
		"edit-password jellyfin:5 nick pw", "start-again jellyfin:5", "edit-quick jellyfin:5",
	}, adder.Calls)
}
