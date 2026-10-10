// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"database/sql"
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
		Extra: map[string]string{"userId": "u1"}, InSearch: true,
	}
}

// TestAccountLifecycle covers adding a source with its credentials kept only in the secrets
// store, finding and listing it with the server software recorded on add, reading its
// credentials, removing everything, and the next source getting a new ID rather than the
// removed one's.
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
	assert.Equal(t, "navidrome", found.Server)

	all, err := List(ctx, db)
	require.NoError(t, err)
	assert.Equal(t, []Account{added}, all)

	values, err := Credentials(ctx, creds, &found)
	require.NoError(t, err)
	assert.Equal(t, "t0k3n-v4lu3", values["token"].Reveal())

	require.NoError(t, Remove(ctx, db, creds, &found))
	assert.Empty(t, creds.Items())

	_, err = Find(ctx, db, "home")
	require.ErrorIs(t, err, ErrNoAccount)

	again, err := Add(ctx, db, creds, navidrome(), map[string]secrets.Secret{"apikey": secrets.New("k")})
	require.NoError(t, err)
	assert.Greater(t, again.ID, added.ID, "a removed source's ID is never given out again")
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

	reserved := navidrome()
	reserved.Name = "Local"
	_, err = Add(ctx, db, creds, reserved, fields)
	require.ErrorIs(t, err, ErrReservedName)
	assert.Len(t, creds.Items(), 1, "a refused name stores no credentials")

	creds.SetDown(true)

	other := navidrome()
	other.Name = "work"
	_, err = Add(ctx, db, creds, other, fields)
	require.ErrorIs(t, err, secrets.ErrUnavailable)

	_, err = Find(ctx, db, "work")
	require.ErrorIs(t, err, ErrNoAccount, "a source is never left without its credentials")
}

// TestNamesIgnoreCase covers source names that differ only in case: Add refuses a second one,
// as for gofi source add youtube beside a youtube source, and Find matches a name in any case.
// A database that holds two such names, which Add never writes, finds each in its own case, and
// the one added first for any other case.
func TestNamesIgnoreCase(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db, creds := openStore(t), secretstest.NewMemory()
	fields := map[string]secrets.Secret{"apikey": secrets.New("k")}

	_, err := Add(ctx, db, creds, navidrome(), fields)
	require.NoError(t, err)

	shouted := navidrome()
	shouted.Name = "HOME"
	_, err = Add(ctx, db, creds, shouted, fields)
	require.ErrorIs(t, err, ErrExists)
	assert.Len(t, creds.Items(), 1, "a refused name stores no credentials")

	for _, name := range []string{"home", "HOME", "Home"} {
		found, findErr := Find(ctx, db, name)
		require.NoError(t, findErr, name)
		assert.Equal(t, "home", found.Name, name)
	}

	err = db.Write(ctx, func(tx *sql.Tx) error {
		_, execErr := tx.ExecContext(ctx, `INSERT INTO sources (kind, name, url, added) VALUES (?, ?, ?, ?)`,
			"youtube", "Home", "https://www.youtube.com", 1)

		return execErr
	})
	require.NoError(t, err)

	for name, want := range map[string]string{"home": "home", "Home": "Home", "HOME": "home"} {
		found, findErr := Find(ctx, db, name)
		require.NoError(t, findErr, name)
		assert.Equal(t, want, found.Name, name)
	}
}

// TestCheckName covers the names a source may take, and the ones refused: names outside the
// allowed form, and the name of the local music folders in any case. Names that only start
// with it are allowed.
func TestCheckName(t *testing.T) {
	t.Parallel()

	// tests lists each name and the error CheckName wraps, or nil.
	tests := []struct {
		// want is the error, or nil.
		want error
		// name is the source name.
		name string
	}{
		{name: "home", want: nil},
		{name: "attic.lan", want: nil},
		{name: "locale", want: nil},
		{name: "local2", want: nil},
		{name: "local", want: ErrReservedName},
		{name: "Local", want: ErrReservedName},
		{name: "LOCAL", want: ErrReservedName},
		{name: "my server", want: ErrBadName},
		{name: "", want: ErrBadName},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := CheckName(tt.name)
			if tt.want == nil {
				require.NoError(t, err)

				return
			}

			require.ErrorIs(t, err, tt.want)
		})
	}
}

// TestSetInSearch covers a source added in search or out of it reading back that way, taking
// it out of search and back in, which Find and List both see, and an ID no source has.
func TestSetInSearch(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db, creds := openStore(t), secretstest.NewMemory()
	fields := map[string]secrets.Secret{"apikey": secrets.New("k")}

	home, err := Add(ctx, db, creds, navidrome(), fields)
	require.NoError(t, err)

	mirror := navidrome()
	mirror.Name, mirror.InSearch = "plex", false
	_, err = Add(ctx, db, creds, mirror, fields)
	require.NoError(t, err)

	// inSearch returns whether each source is in search, by name, as Find and List read it.
	inSearch := func() map[string]bool {
		all, listErr := List(ctx, db)
		require.NoError(t, listErr)

		got := map[string]bool{}
		for _, acct := range all {
			found, findErr := Find(ctx, db, acct.Name)
			require.NoError(t, findErr)
			assert.Equal(t, acct.InSearch, found.InSearch, acct.Name)

			got[acct.Name] = acct.InSearch
		}

		return got
	}

	assert.Equal(t, map[string]bool{"home": true, "plex": false}, inSearch())

	require.NoError(t, SetInSearch(ctx, db, home.ID, false))
	assert.Equal(t, map[string]bool{"home": false, "plex": false}, inSearch())

	require.NoError(t, SetInSearch(ctx, db, home.ID, true))
	require.NoError(t, SetInSearch(ctx, db, home.ID, true), "setting the same value again is fine")
	assert.Equal(t, map[string]bool{"home": true, "plex": false}, inSearch())

	require.ErrorIs(t, SetInSearch(ctx, db, home.ID+100, false), ErrNoAccount)
	assert.Equal(t, map[string]bool{"home": true, "plex": false}, inSearch(), "nothing changes")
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
	require.Error(t, SetInSearch(ctx, db, 1, false))
	require.Error(t, rollback(ctx, db, creds, navidrome()))
}
