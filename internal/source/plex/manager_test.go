// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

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
	"github.com/nicholas-fedor/gofi/internal/source/plex/plextest"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// managed collects the playback sources the manager registers, by key.
type managed map[string]source.Player

// Register records a source.
//
// Parameters:
//   - name: the key.
//   - player: the source's player.
func (r managed) Register(name string, player source.Player) {
	r[name] = player
}

// openManager returns a manager of the Plex servers over a fresh database whose secrets store
// opens through open, signing in at tv, with the database and the playback sources it registers.
//
// Parameters:
//   - t: the test.
//   - open: opens the secrets store, or nil for none.
//   - tv: plex.tv's address.
//
// Returns:
//   - *Manager: the manager.
//   - *store.Store: the database.
//   - managed: the playback sources registered.
func openManager(
	t *testing.T, open func(ctx context.Context) (secrets.Store, error), tv string,
) (*Manager, *store.Store, managed) {
	t.Helper()

	db := openStore(t)
	enlisted := managed{}
	accts := accounts.NewManager(&accounts.ManagerOptions{
		Registry: enlisted, Queue: nil, Creds: secrets.NewHolder(nil, open, nil), HTTP: httpx.NewClient(),
		DB: db, Settings: settings.New(db, settings.Builtin()),
		Connector: accounts.NewConnector(map[string]accounts.Opener{accounts.KindPlex: Open}),
	})

	return NewManager(accts, tv), db, enlisted
}

// TestManagerPlex covers signing in, adding the one server offered as Plex with its two tokens,
// signing in again for it, which keeps its ID, renaming it, which keeps its key, a server no longer on the account, and a link
// whose server was added, which holds no token.
func TestManagerPlex(t *testing.T) {
	t.Parallel()

	fake := plextest.New(t, 0, [2]int{1, 0})
	creds, ctx := secretstest.NewMemory(), t.Context()
	open := func(context.Context) (secrets.Store, error) { return creds, nil }
	manager, db, enlisted := openManager(t, open, fake.URL())

	link, err := manager.StartPlex(ctx)
	require.NoError(t, err)

	choices, err := manager.WaitPlex(ctx, link)
	require.NoError(t, err)
	require.Len(t, choices, 1)

	added, err := manager.AddPlex(ctx, link, &choices[0])
	require.NoError(t, err)
	assert.Equal(t, Name, added.Acct.Name)
	assert.Contains(t, enlisted, added.Acct.Key())
	assert.Len(t, creds.Items(), 2)

	again, err := manager.StartPlex(ctx)
	require.NoError(t, err)

	_, err = manager.WaitPlex(ctx, again)
	require.NoError(t, err)

	relinked, err := manager.RelinkPlex(ctx, added.Acct.Key(), again)
	require.NoError(t, err)
	assert.Equal(t, added.Acct.ID, relinked.Acct.ID)

	renamed, err := manager.RenameSource(ctx, added.Acct.Key(), "Den")
	require.NoError(t, err)
	assert.Equal(t, "Den", renamed.Acct.Name)
	assert.Equal(t, added.Acct.Key(), renamed.Acct.Key())

	moved := added.Acct
	moved.Extra = map[string]string{ExtraMachine: "elsewhere", ExtraClient: "c"}
	_, err = accounts.Relink(ctx, db, creds, &moved, map[string]secrets.Secret{"token": secrets.New("t")})
	require.NoError(t, err)

	gone, err := manager.StartPlex(ctx)
	require.NoError(t, err)

	_, err = manager.WaitPlex(ctx, gone)
	require.NoError(t, err)

	_, err = manager.RelinkPlex(ctx, added.Acct.Key(), gone)
	require.ErrorIs(t, err, ErrServerGone)

	_, err = manager.RelinkPlex(ctx, added.Acct.Key(), link)
	require.ErrorIs(t, err, ErrNotLinked, "a link whose server was added holds no token")
}

// TestManagerStartPlexFailsClosed covers a sign-in that fails before it reaches plex.tv when no
// secrets store can be opened.
func TestManagerStartPlexFailsClosed(t *testing.T) {
	t.Parallel()

	manager, _, _ := openManager(t, nil, "https://plex.example")

	_, err := manager.StartPlex(t.Context())
	require.ErrorIs(t, err, secrets.ErrNotOpen)
}
