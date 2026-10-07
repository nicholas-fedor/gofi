// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// openStore opens a fresh database, closed when the test ends.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *store.Store: the database.
func openStore(t *testing.T) *store.Store {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)

	t.Cleanup(func() { _ = db.Close() })

	return db
}

// navidrome returns a source to add.
//
// Returns:
//   - *Account: the source.
func navidrome() *Account {
	return &Account{
		Kind: "subsonic", Name: "home", URL: "https://music.example", User: "nick", Server: "navidrome",
		Extra: map[string]string{"userId": "u1"},
	}
}

// TestAccountLifecycle covers adding a source with its credentials kept only in the secrets
// store, finding and listing it, reading its credentials and removing everything.
func TestAccountLifecycle(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db, creds := openStore(t), secretstest.NewMemory()

	added, err := Add(ctx, db, creds, navidrome(), map[string]secrets.Secret{
		"token": secrets.New("t0k3n-v4lu3"), "salt": secrets.New("s4lt-v4lu3"),
	})
	require.NoError(t, err)
	assert.Positive(t, added.ID)
	assert.Equal(t, []string{"salt", "token"}, added.Fields)
	assert.Len(t, creds.Items(), 2)

	var stored string
	require.NoError(t, db.Read().QueryRowContext(ctx, `SELECT url || username || fields FROM sources`).Scan(&stored))
	assert.NotContains(t, stored, "v4lu3", "credentials stay out of the database")

	found, err := Find(ctx, db, "home")
	require.NoError(t, err)
	assert.Equal(t, added, found)

	all, err := List(ctx, db)
	require.NoError(t, err)
	assert.Equal(t, []Account{added}, all)

	values, err := Credentials(ctx, creds, &found)
	require.NoError(t, err)
	assert.Equal(t, "t0k3n-v4lu3", values["token"].Reveal())

	require.NoError(t, SetServer(ctx, db, found.ID, "gonic"))
	require.NoError(t, SetSyncedScan(ctx, db, found.ID, "2026-10-07T10:00:00Z"))

	found, err = Find(ctx, db, "home")
	require.NoError(t, err)
	assert.Equal(t, "gonic", found.Server)
	assert.Equal(t, "2026-10-07T10:00:00Z", found.SyncedScan)

	require.NoError(t, Remove(ctx, db, creds, &found))
	assert.Empty(t, creds.Items())

	_, err = Find(ctx, db, "home")
	require.ErrorIs(t, err, ErrNoAccount)
}

// TestAddRefusals covers a duplicate name, a bad name, and a secrets store that is down, which
// leaves no source behind.
func TestAddRefusals(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db, creds := openStore(t), secretstest.NewMemory()
	fields := map[string]secrets.Secret{"apikey": secrets.New("k")}

	_, err := Add(ctx, db, creds, navidrome(), fields)
	require.NoError(t, err)

	_, err = Add(ctx, db, creds, navidrome(), fields)
	require.ErrorIs(t, err, ErrExists)

	bad := navidrome()
	bad.Name = "my server"
	_, err = Add(ctx, db, creds, bad, fields)
	require.ErrorIs(t, err, ErrBadName)

	creds.SetDown(true)

	other := navidrome()
	other.Name = "work"
	_, err = Add(ctx, db, creds, other, fields)
	require.ErrorIs(t, err, secrets.ErrUnavailable)

	_, err = Find(ctx, db, "work")
	require.ErrorIs(t, err, ErrNoAccount, "a source is never left without its credentials")
}

// TestRemoveKeepsSourceWhenSecretsDown covers Remove refusing to drop a source whose
// credentials cannot be deleted, and Credentials failing the same way.
func TestRemoveKeepsSourceWhenSecretsDown(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db, creds := openStore(t), secretstest.NewMemory()

	added, err := Add(ctx, db, creds, navidrome(), map[string]secrets.Secret{"apikey": secrets.New("k")})
	require.NoError(t, err)

	creds.SetDown(true)

	_, err = Credentials(ctx, creds, &added)
	require.ErrorIs(t, err, secrets.ErrUnavailable)

	require.ErrorIs(t, Remove(ctx, db, creds, &added), secrets.ErrUnavailable)

	_, err = Find(ctx, db, "home")
	require.NoError(t, err, "the source stays until its credentials can go")
}

// TestClosedStore covers every query failing on a closed database.
func TestClosedStore(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db, creds := openStore(t), secretstest.NewMemory()
	require.NoError(t, db.Close())

	_, err := Add(ctx, db, creds, navidrome(), nil)
	require.Error(t, err)

	_, err = List(ctx, db)
	require.Error(t, err)

	_, err = Find(ctx, db, "home")
	require.Error(t, err)

	require.Error(t, Remove(ctx, db, creds, navidrome()))
	require.Error(t, SetServer(ctx, db, 1, "x"))
	require.Error(t, SetSyncedScan(ctx, db, 1, "x"))
	require.Error(t, rollback(ctx, db, creds, navidrome()))
}
