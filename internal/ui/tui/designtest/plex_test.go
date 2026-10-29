// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	plexkind "github.com/nicholas-fedor/gofi/internal/source/kinds/plex"
	"github.com/nicholas-fedor/gofi/internal/source/plex/plextest"
)

// TestPlex covers the fake showing its plex.tv's code and offering the account's one server. It
// covers adding the server, and linking a source again or renaming it. It also covers recording
// each call, and a held wait ending with its context.
func TestPlex(t *testing.T) {
	t.Parallel()

	linker, ctx := NewPlex(t), t.Context()

	flow, err := linker.Begin(ctx, accounts.KindPlex, plexkind.MethodCode, nil)
	require.NoError(t, err)

	step, err := flow.Next(ctx)
	require.NoError(t, err)

	prompt, ok := step.(signin.Prompt)
	require.True(t, ok)
	assert.Equal(t, plextest.LinkCode, prompt.Code)

	step, err = flow.Next(ctx)
	require.NoError(t, err)

	choose, ok := step.(signin.Choose)
	require.True(t, ok)
	assert.Equal(t, []string{plextest.ServerName}, choose.Options)
	require.ErrorIs(t, choose.Pick(1), signin.ErrNoChoice)
	require.NoError(t, choose.Pick(0))

	conn, _, err := linker.Add(ctx, accounts.KindPlex, flow)
	require.NoError(t, err)
	assert.Equal(t, accounts.KindPlex, conn.Kind)

	flow, err = linker.BeginAgain(ctx, "plex:4", plexkind.MethodCode, nil)
	require.NoError(t, err)

	_, err = linker.SignInAgain(ctx, "plex:4", flow)
	require.ErrorIs(t, err, signin.ErrNeedsUser, "a sign-in again shows its code first")

	acct, err := linker.Rename(ctx, "plex:4", "Den")
	require.NoError(t, err)
	assert.Equal(t, "Den", acct.Name)

	linker.Hold = true

	held, stop := context.WithCancel(ctx)
	stop()

	flow, err = linker.Begin(ctx, accounts.KindPlex, plexkind.MethodCode, nil)
	require.NoError(t, err)

	_, err = flow.Next(held)
	require.NoError(t, err)

	_, err = flow.Next(held)
	require.ErrorIs(t, err, context.Canceled)

	assert.Equal(t, []string{
		"start", "wait", "add " + plextest.ServerName, "start", "rename plex:4 Den", "start", "wait",
	}, linker.Calls)
}
