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

// openManager returns a manager of the Subsonic servers over a fresh database whose secrets store
// opens through open, with the database and the playback sources it registers.
//
// Parameters:
//   - t: the test.
//   - open: opens the secrets store, or nil for none.
//
// Returns:
//   - *Manager: the manager.
//   - *store.Store: the database.
//   - registered: the playback sources registered.
func openManager(
	t *testing.T, open func(ctx context.Context) (secrets.Store, error),
) (*Manager, *store.Store, registered) {
	t.Helper()

	db := openStore(t)
	enlisted := registered{}
	accts := accounts.NewManager(&accounts.ManagerOptions{
		Registry: enlisted, Queue: nil, Creds: secrets.NewHolder(nil, open, nil), HTTP: httpx.NewClient(),
		DB: db, Settings: settings.New(db, settings.Builtin()),
		Connector: accounts.NewConnector(map[string]accounts.Opener{accounts.KindSubsonic: Open}),
	})

	return NewManager(accts), db, enlisted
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

// TestManagerTestSubsonic covers a test, which logs in and reports the server without opening
// the secrets store or storing anything, and a refused password.
func TestManagerTestSubsonic(t *testing.T) {
	t.Parallel()

	server := tokenServer(t, "2104")
	manager, db, _ := openManager(t, nil)

	login, err := manager.TestSubsonic(t.Context(), server.URL, tokenUser, secrets.New(tokenPassword))
	require.NoError(t, err)
	assert.Equal(t, "navidrome", login.Software.Type)
	assert.Equal(t, managedTotal, login.Albums)

	_, err = manager.TestSubsonic(t.Context(), server.URL, tokenUser, secrets.New("wrong"))
	require.Error(t, err)

	all, err := accounts.List(t.Context(), db)
	require.NoError(t, err)
	assert.Empty(t, all)
}

// TestManagerAddSubsonic covers adding the same software twice, which opens the secrets store
// the first time only, names the servers Navidrome and Navidrome-2, keeps their salted tokens
// and never the password, and registers both playback sources under their keys.
func TestManagerAddSubsonic(t *testing.T) {
	t.Parallel()

	server := tokenServer(t, "2104")
	creds := secretstest.NewMemory()
	opens := 0

	manager, _, enlisted := openManager(t, func(context.Context) (secrets.Store, error) {
		opens++

		return creds, nil
	})

	first, login, err := manager.AddSubsonic(t.Context(), server.URL, tokenUser, secrets.New(tokenPassword))
	require.NoError(t, err)
	require.NoError(t, first.Err)
	assert.Equal(t, "Navidrome", first.Acct.Name)
	assert.Equal(t, managedTotal, login.Albums)
	assert.NotNil(t, first.Server)

	second, _, err := manager.AddSubsonic(t.Context(), server.URL, tokenUser, secrets.New(tokenPassword))
	require.NoError(t, err)
	assert.Equal(t, "Navidrome-2", second.Acct.Name)

	assert.Equal(t, 1, opens)
	assert.Len(t, enlisted, 2)
	assert.Contains(t, enlisted, "navidrome:1")
	assert.Contains(t, enlisted, "navidrome:2")

	for item, value := range creds.Items() {
		assert.NotEqual(t, tokenPassword, value.Reveal(), "the password is not stored, %s", item)
	}
}

// TestManagerAddSubsonicFails covers the adds that store nothing: no secrets store, which fails
// closed, and a refused password.
func TestManagerAddSubsonicFails(t *testing.T) {
	t.Parallel()

	server := tokenServer(t, "2104")
	closed, _, _ := openManager(t, nil)

	_, _, err := closed.AddSubsonic(t.Context(), server.URL, tokenUser, secrets.New(tokenPassword))
	require.ErrorIs(t, err, secrets.ErrNotOpen)

	creds := secretstest.NewMemory()
	manager, db, enlisted := openManager(t, memoryOpener(creds))

	_, _, err = manager.AddSubsonic(t.Context(), server.URL, tokenUser, secrets.New("wrong"))
	require.Error(t, err)

	all, err := accounts.List(t.Context(), db)
	require.NoError(t, err)
	assert.Empty(t, all)
	assert.Empty(t, creds.Items())
	assert.Empty(t, enlisted)
}

// TestManagerRelinkSubsonic covers signing in to a Subsonic server again, which keeps its ID,
// a refused password, and no secrets store, which fails closed.
func TestManagerRelinkSubsonic(t *testing.T) {
	t.Parallel()

	server, creds, ctx := tokenServer(t, "2104"), secretstest.NewMemory(), t.Context()
	manager, _, _ := openManager(t, memoryOpener(creds))

	added, _, err := manager.AddSubsonic(ctx, server.URL, tokenUser, secrets.New(tokenPassword))
	require.NoError(t, err)

	relinked, err := manager.RelinkSubsonic(ctx, added.Acct.Key(), server.URL, tokenUser, secrets.New(tokenPassword))
	require.NoError(t, err)
	assert.Equal(t, added.Acct.ID, relinked.Acct.ID)

	_, err = manager.RelinkSubsonic(ctx, added.Acct.Key(), server.URL, tokenUser, secrets.New("wrong"))
	require.Error(t, err)

	closed, _, _ := openManager(t, nil)

	_, err = closed.RelinkSubsonic(ctx, "navidrome:1", "https://music.example", tokenUser, secrets.New(tokenPassword))
	require.ErrorIs(t, err, secrets.ErrNotOpen)
}

// TestManagerEditSubsonic covers testing an edit with the stored token and with a new password,
// an edit that renames the server and registers it again under its key, and the edits that
// change nothing: a name another server has and a refused password.
func TestManagerEditSubsonic(t *testing.T) {
	t.Parallel()

	server, creds, ctx := tokenServer(t, "2104"), secretstest.NewMemory(), t.Context()
	manager, db, enlisted := openManager(t, memoryOpener(creds))

	first, _, err := manager.AddSubsonic(ctx, server.URL, tokenUser, secrets.New(tokenPassword))
	require.NoError(t, err)

	second, _, err := manager.AddSubsonic(ctx, server.URL, tokenUser, secrets.New(tokenPassword))
	require.NoError(t, err)

	key := first.Acct.Key()
	kept := Edit{Password: secrets.Secret{}, URL: server.URL, User: tokenUser}

	login, err := manager.TestSubsonicEdit(ctx, key, &kept)
	require.NoError(t, err)
	assert.Equal(t, managedTotal, login.Albums, "the stored token logs in")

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

	_, err = manager.TestSubsonicEdit(ctx, "navidrome:99", &kept)
	require.ErrorIs(t, err, accounts.ErrNoAccount)

	closed, _, _ := openManager(t, nil)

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
