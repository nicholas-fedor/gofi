// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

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
	"github.com/nicholas-fedor/gofi/internal/store"
)

// registered collects the playback sources the manager registers, by key.
type registered map[string]source.Player

// managed is a Subsonic manager over a fresh database, with what it works through.
type managed struct {
	// manager edits the servers.
	manager *Manager
	// accts signs in to the servers and adds them.
	accts *accounts.Manager
	// db is the database.
	db *store.Store
	// enlisted are the players registered.
	enlisted registered
}

// managedTotal is the album count the token server sends to the manager's logins.
const managedTotal = 2104

// Register records a source.
//
// Parameters:
//   - name: the key.
//   - player: the source's player.
func (r registered) Register(name string, player source.Player) {
	r[name] = player
}

// openManager returns the managers of the Subsonic servers over a fresh database whose secrets
// store opens through open, with the database and the playback sources they register.
//
// Parameters:
//   - t: the test.
//   - open: opens the secrets store, or nil for none.
//
// Returns:
//   - *managed: the managers, the database and the sources registered.
func openManager(t *testing.T, open func(ctx context.Context) (secrets.Store, error)) *managed {
	t.Helper()

	db := openStore(t)
	enlisted := registered{}
	accts := accounts.NewManager(&accounts.ManagerOptions{
		Registry: enlisted, Queue: nil, Creds: secrets.NewHolder(nil, open, nil), HTTP: httpx.NewClient(),
		DB: db, Settings: settings.New(db, settings.Builtin()),
		Connector: accounts.NewConnector(map[string]accounts.Opener{accounts.KindSubsonic: Open}),
		Kinds:     map[string]accounts.Kind{accounts.KindSubsonic: Kind{}},
	})

	return &managed{manager: NewManager(accts), accts: accts, db: db, enlisted: enlisted}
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

// TestManagerEditSubsonic covers testing an edit with the stored token and with a new password,
// an edit that renames the server and registers it again under its key, and the edits that
// change nothing: a name another server has and a refused password.
func TestManagerEditSubsonic(t *testing.T) {
	t.Parallel()

	server, creds, ctx := tokenServer(t, "2104"), secretstest.NewMemory(), t.Context()
	m := openManager(t, memoryOpener(creds))
	manager, accts, db, enlisted := m.manager, m.accts, m.db, m.enlisted

	first, _, err := accts.Add(ctx, accounts.KindSubsonic, MethodPassword, passwordInputs(server.URL, tokenPassword))
	require.NoError(t, err)

	second, _, err := accts.Add(ctx, accounts.KindSubsonic, MethodPassword, passwordInputs(server.URL, tokenPassword))
	require.NoError(t, err)

	key := first.Acct.Key()
	kept := Edit{Password: secrets.Secret{}, URL: server.URL, User: tokenUser}

	found, err := manager.TestSubsonicEdit(ctx, key, &kept)
	require.NoError(t, err)
	assert.Equal(t, managedTotal, found.Albums, "the stored token logs in")

	fresh := Edit{Password: secrets.New(tokenPassword), URL: server.URL, User: tokenUser}
	_, err = manager.TestSubsonicEdit(ctx, key, &fresh)
	require.NoError(t, err)

	delete(enlisted, key)

	edited, err := manager.EditSubsonic(ctx, key, "Home", &kept)
	require.NoError(t, err)
	assert.Equal(t, "Home", edited.Acct.Name)
	assert.Equal(t, key, edited.Acct.Key(), "the key stays")
	assert.Contains(t, enlisted, key, "the server is registered again")

	_, err = manager.EditSubsonic(ctx, key, second.Acct.Name, &kept)
	require.ErrorIs(t, err, accounts.ErrExists)

	wrong := Edit{Password: secrets.New("wrong"), URL: server.URL, User: tokenUser}
	_, err = manager.EditSubsonic(ctx, key, "Other", &wrong)
	require.Error(t, err)

	all, err := accounts.List(ctx, db)
	require.NoError(t, err)
	assert.Equal(t, []string{"Home", second.Acct.Name}, []string{all[0].Name, all[1].Name},
		"a failed edit renames nothing")

	_, err = manager.TestSubsonicEdit(ctx, "subsonic:99", &kept)
	require.ErrorIs(t, err, accounts.ErrNoAccount)

	closed := openManager(t, nil).manager

	_, err = closed.TestSubsonicEdit(ctx, key, &Edit{Password: secrets.Secret{}, URL: server.URL, User: ""})
	require.ErrorIs(t, err, secrets.ErrNotOpen)
}

// TestServerName covers naming a server after its software, kept to what a source name allows,
// and the fallback for software that leaves nothing or names the local files.
func TestServerName(t *testing.T) {
	t.Parallel()

	for software, want := range map[string]string{
		"navidrome":         "Navidrome",
		"Airsonic Advanced": "Airsonic-Advanced",
		"gonic/0.16":        "Gonic0.16",
		"":                  Name,
		"Ñandú":             "And",
		"_.":                Name,
		"local":             Name,
	} {
		assert.Equal(t, want, serverName(software, Name), software)
	}
}
