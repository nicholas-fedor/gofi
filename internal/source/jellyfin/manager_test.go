// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
)

// registered collects the playback sources the manager registers, by key.
type registered map[string]source.Player

// Register records a source.
//
// Parameters:
//   - name: the key.
//   - player: the source's player.
func (r registered) Register(name string, player source.Player) {
	r[name] = player
}

// openManager returns a manager of the Jellyfin servers over a fresh database whose secrets store
// opens through open, with the playback sources it registers.
//
// Parameters:
//   - t: the test.
//   - open: opens the secrets store, or nil for none.
//
// Returns:
//   - *Manager: the manager.
//   - registered: the playback sources registered.
func openManager(t *testing.T, open func(ctx context.Context) (secrets.Store, error)) (*Manager, registered) {
	t.Helper()

	db := openStore(t)
	enlisted := registered{}
	accts := accounts.NewManager(&accounts.ManagerOptions{
		Registry: enlisted, Queue: nil, Creds: secrets.NewHolder(nil, open, nil), HTTP: httpx.NewClient(),
		DB: db, Settings: settings.New(db, settings.Builtin()),
		Connector: accounts.NewConnector(map[string]accounts.Opener{accounts.KindJellyfin: Open}),
	})

	return NewManager(accts), enlisted
}

// memoryOpener returns an opener of creds.
//
// Parameters:
//   - creds: the store to open.
//
// Returns:
//   - func(context.Context) (secrets.Store, error): the opener.
func memoryOpener(creds secrets.Store) func(context.Context) (secrets.Store, error) {
	return func(context.Context) (secrets.Store, error) { return creds, nil }
}

// TestManagerJellyfin covers a Quick Connect add, which names the server Jellyfin, a password
// add, which names the second Jellyfin-2, the token being all that is stored, both relinks,
// which keep the server's ID, a refused password, and a relink of a server that is gone.
func TestManagerJellyfin(t *testing.T) {
	t.Parallel()

	server, creds, ctx := newSignInFake(t, 0), secretstest.NewMemory(), t.Context()
	manager, enlisted := openManager(t, memoryOpener(creds))

	qc, err := manager.StartJellyfin(ctx, server.URL)
	require.NoError(t, err)
	assert.Equal(t, signInCode, qc.Code())

	first, err := manager.AddJellyfin(ctx, qc)
	require.NoError(t, err)
	require.NoError(t, first.Err)
	assert.Equal(t, Name, first.Acct.Name)

	second, err := manager.AddJellyfinPassword(ctx, server.URL, "nick", secrets.New(signInPassword))
	require.NoError(t, err)
	assert.Equal(t, "Jellyfin-2", second.Acct.Name)
	assert.Len(t, enlisted, 2)

	for item, value := range creds.Items() {
		assert.Equal(t, signInToken, value.Reveal(), "only the token is stored, %s", item)
	}

	key := first.Acct.Key()

	again, err := manager.StartJellyfin(ctx, server.URL)
	require.NoError(t, err)

	relinked, err := manager.RelinkJellyfin(ctx, key, again)
	require.NoError(t, err)
	assert.Equal(t, first.Acct.ID, relinked.Acct.ID)

	relinked, err = manager.RelinkJellyfinPassword(ctx, key, server.URL, "nick", secrets.New(signInPassword))
	require.NoError(t, err)
	assert.Equal(t, first.Acct.ID, relinked.Acct.ID)

	_, err = manager.AddJellyfinPassword(ctx, server.URL, "nick", secrets.New("wrong"))
	require.Error(t, err)

	_, err = manager.RelinkJellyfinPassword(ctx, "jellyfin:99", server.URL, "nick", secrets.New(signInPassword))
	require.ErrorIs(t, err, accounts.ErrNoAccount)
}

// TestManagerSignInsFailClosed covers the sign-ins that need the secrets store failing before
// they reach the server when no store can be opened.
func TestManagerSignInsFailClosed(t *testing.T) {
	t.Parallel()

	manager, _ := openManager(t, nil)
	ctx := t.Context()

	_, err := manager.StartJellyfin(ctx, "https://jf.example")
	require.ErrorIs(t, err, secrets.ErrNotOpen)

	_, err = manager.AddJellyfinPassword(ctx, "https://jf.example", "nick", secrets.New(signInPassword))
	require.ErrorIs(t, err, secrets.ErrNotOpen)

	_, err = manager.StartJellyfinEdit(ctx, "jellyfin:1", "https://jf.example")
	require.ErrorIs(t, err, secrets.ErrNotOpen)
}
