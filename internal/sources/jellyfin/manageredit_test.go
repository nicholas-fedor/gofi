// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
)

// TestManagerEditJellyfin covers renaming a Jellyfin server at its address, signing in to it
// again with a password and by Quick Connect as the device its tokens are tied to, each of which
// keeps its key, and the edits that fail: a name gofi keeps, a refused password and a server
// that is gone.
func TestManagerEditJellyfin(t *testing.T) {
	t.Parallel()

	server, creds, ctx := newSignInFake(t, 0), secretstest.NewMemory(), t.Context()
	manager, _ := openManager(t, memoryOpener(creds))

	added, err := manager.AddJellyfinPassword(ctx, server.URL, "nick", secrets.New(signInPassword))
	require.NoError(t, err)

	key := added.Acct.Key()

	renamed, err := manager.EditJellyfin(ctx, key, "Den", server.URL)
	require.NoError(t, err)
	assert.Equal(t, "Den", renamed.Acct.Name)

	signed, err := manager.EditJellyfinPassword(ctx, key, "Den", server.URL, "nick", secrets.New(signInPassword))
	require.NoError(t, err)
	assert.Equal(t, added.Acct.ID, signed.Acct.ID)

	qc, err := manager.StartJellyfinEdit(ctx, key, server.URL)
	require.NoError(t, err)
	assert.Equal(t, signInCode, qc.Code())

	quick, err := manager.EditJellyfinQuick(ctx, key, "Attic", qc)
	require.NoError(t, err)
	assert.Equal(t, "Attic", quick.Acct.Name)
	assert.Equal(t, key, quick.Acct.Key())

	_, err = manager.EditJellyfin(ctx, key, "local", server.URL)
	require.ErrorIs(t, err, accounts.ErrReservedName)

	_, err = manager.EditJellyfinPassword(ctx, key, "Attic", server.URL, "nick", secrets.New("wrong"))
	require.Error(t, err)

	_, err = manager.StartJellyfinEdit(ctx, "jellyfin:99", server.URL)
	require.ErrorIs(t, err, accounts.ErrNoAccount)
}
