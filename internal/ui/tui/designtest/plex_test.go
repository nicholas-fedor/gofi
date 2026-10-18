// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/plex/plextest"
)

// TestPlex covers the fake starting a sign-in against its plex.tv, offering the account's one
// server, adding it, linking a source again or renaming it, recording each call, and a held wait ending with
// its context.
func TestPlex(t *testing.T) {
	t.Parallel()

	linker := NewPlex(t)

	link, err := linker.StartPlex(t.Context())
	require.NoError(t, err)
	assert.Equal(t, plextest.LinkCode, link.Code())

	choices, err := linker.WaitPlex(t.Context(), link)
	require.NoError(t, err)
	require.Len(t, choices, 1)

	conn, err := linker.AddPlex(t.Context(), link, &choices[0])
	require.NoError(t, err)
	assert.Equal(t, accounts.KindPlex, conn.Acct.Kind)

	_, err = linker.RelinkPlex(t.Context(), "plex:4", link)
	require.NoError(t, err)

	_, err = linker.RenameSource(t.Context(), "plex:4", "Den")
	require.NoError(t, err)

	linker.Hold = true

	held, stop := context.WithCancel(t.Context())
	stop()

	_, err = linker.WaitPlex(held, link)
	require.ErrorIs(t, err, context.Canceled)

	assert.Equal(t, []string{
		"start", "wait", "add " + plextest.ServerName, "relink plex:4", "rename plex:4 Den", "wait",
	}, linker.Calls)
}
