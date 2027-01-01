// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"context"
	"database/sql"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/store/storetest"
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

	db := storetest.Open(t)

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

// keepAccount stores acct with its credentials through [Record] then leaves it out of search when
// acct is.
//
// Parameters:
//   - ctx: bounds the calls.
//   - db: the database.
//   - creds: the secrets store.
//   - acct: the account, whose kind, name, address, user, software, and details are kept.
//   - fields: the credential values by field name.
//
// Returns:
//   - Account: the account as stored.
//   - error: [Record]'s failure, or that of leaving it out of search.
func keepAccount(
	ctx context.Context, db *store.Store, creds secrets.Store, acct *Account, fields map[string]secrets.Secret,
) (Account, error) {
	found := signin.Result{
		Secrets: fields, Extra: acct.Extra, Name: acct.Name, URL: acct.URL, User: acct.User,
		Software: acct.Server, Summary: "", Albums: signin.UnknownCount,
	}

	added, err := Record(ctx, db, creds, acct.Kind, acct.Name, &found)
	if err != nil || acct.InSearch {
		return added, err
	}

	added.InSearch = false

	return added, SetInSearch(ctx, db, added.ID, false)
}

// TestAccountLifecycle covers a source from add to removal:
//   - adding it keeps its credentials only in the secrets store.
//   - finding and listing it show the server software recorded on add.
//   - its credentials read back.
//   - removing it removes everything.
//   - the next source gets a new ID rather than the removed one's.
func TestAccountLifecycle(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db, creds := openStore(t), secretstest.NewMemory()

	added, err := keepAccount(ctx, db, creds, navidrome(), map[string]secrets.Secret{
		"token": secrets.New("t0k3n-v4lu3"), "salt": secrets.New("s4lt-v4lu3"),
	})
	require.NoError(t, err)
	assert.Positive(t, added.ID)
	assert.Equal(t, []string{"salt", "token"}, added.Fields)
	assert.Len(t, creds.Items(), 2)
	assert.Equal(t, 1, creds.Writes(), "the credentials go to the store in one write")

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

	values, err := credentials(ctx, creds, &found)
	require.NoError(t, err)
	assert.Equal(t, "t0k3n-v4lu3", values["token"].Reveal())

	require.NoError(t, Remove(ctx, db, creds, &found))
	assert.Empty(t, creds.Items())
	assert.Equal(t, 2, creds.Writes(), "the credentials leave the store in one write")

	_, err = Find(ctx, db, "home")
	require.ErrorIs(t, err, ErrNoAccount)

	again, err := keepAccount(ctx, db, creds, navidrome(), map[string]secrets.Secret{"apikey": secrets.New("k")})
	require.NoError(t, err)
	assert.Greater(t, again.ID, added.ID, "a removed source's ID is never given out again")
}

// TestAddRefusals covers a duplicate name, a bad name, and an address holding a password. It also
// covers a secrets store that is down, which leaves no source behind.
func TestAddRefusals(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db, creds := openStore(t), secretstest.NewMemory()
	fields := map[string]secrets.Secret{"apikey": secrets.New("k")}

	_, err := keepAccount(ctx, db, creds, navidrome(), fields)
	require.NoError(t, err)

	_, err = keepAccount(ctx, db, creds, navidrome(), fields)
	require.ErrorIs(t, err, ErrExists)

	bad := navidrome()
	bad.Name = "my server"
	_, err = keepAccount(ctx, db, creds, bad, fields)
	require.ErrorIs(t, err, ErrBadName)

	secretURL := navidrome()
	secretURL.Name, secretURL.URL = "secret", "https://bob:pw@music.example"
	_, err = keepAccount(ctx, db, creds, secretURL, fields)
	require.ErrorIs(t, err, errURLSecrets)

	reserved := navidrome()
	reserved.Name = "Local"
	_, err = keepAccount(ctx, db, creds, reserved, fields)
	require.ErrorIs(t, err, ErrReservedName)
	assert.Len(t, creds.Items(), 1, "a refused name stores no credentials")

	creds.SetDown(true)

	other := navidrome()
	other.Name = "work"
	_, err = keepAccount(ctx, db, creds, other, fields)
	require.ErrorIs(t, err, secrets.ErrUnavailable)

	_, err = Find(ctx, db, "work")
	require.ErrorIs(t, err, ErrNoAccount, "a source is never left without its credentials")
}

// TestNamesIgnoreCase covers source names that differ only in case.
//
// Add refuses a second one, such as for "gofi source add youtube" beside a source named "YouTube".
// Find matches a name in any case. A database with two such names anyway finds each in its own
// case, and the one added first for any other case.
func TestNamesIgnoreCase(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db, creds := openStore(t), secretstest.NewMemory()
	fields := map[string]secrets.Secret{"apikey": secrets.New("k")}

	_, err := keepAccount(ctx, db, creds, navidrome(), fields)
	require.NoError(t, err)

	shouted := navidrome()
	shouted.Name = "HOME"
	_, err = keepAccount(ctx, db, creds, shouted, fields)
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

// TestSetInSearch covers a source added in search or out of it reading back that way. It covers
// taking the source out of search and back in, which Find and List both see. It also covers an ID
// no source has.
func TestSetInSearch(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db, creds := openStore(t), secretstest.NewMemory()
	fields := map[string]secrets.Secret{"apikey": secrets.New("k")}

	home, err := keepAccount(ctx, db, creds, navidrome(), fields)
	require.NoError(t, err)

	mirror := navidrome()
	mirror.Name, mirror.InSearch = "plex", false
	_, err = keepAccount(ctx, db, creds, mirror, fields)
	require.NoError(t, err)

	// inSearch returns whether each source is in search, by name.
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

// TestRemoveKeepsSourceWhenSecretsDown covers Remove refusing to drop a source whose credentials
// cannot be deleted, and Credentials failing the same way.
func TestRemoveKeepsSourceWhenSecretsDown(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db, creds := openStore(t), secretstest.NewMemory()

	added, err := keepAccount(ctx, db, creds, navidrome(), map[string]secrets.Secret{"apikey": secrets.New("k")})
	require.NoError(t, err)

	creds.SetDown(true)

	_, err = credentials(ctx, creds, &added)
	require.ErrorIs(t, err, secrets.ErrUnavailable)

	require.ErrorIs(t, Remove(ctx, db, creds, &added), secrets.ErrUnavailable)

	_, err = Find(ctx, db, "home")
	require.NoError(t, err, "the source stays until its credentials can go")
}

// TestClosedStore covers each query failing on a closed database.
func TestClosedStore(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db, creds := openStore(t), secretstest.NewMemory()
	require.NoError(t, db.Close())

	_, err := keepAccount(ctx, db, creds, navidrome(), nil)
	require.Error(t, err)

	_, err = List(ctx, db)
	require.Error(t, err)

	_, err = Find(ctx, db, "home")
	require.Error(t, err)

	require.Error(t, Remove(ctx, db, creds, navidrome()))
	require.Error(t, SetInSearch(ctx, db, 1, false))
	require.Error(t, rollback(ctx, db, navidrome()))
}

// TestIsService covers telling the streaming services from the library servers, which register
// through their own source packages.
func TestIsService(t *testing.T) {
	t.Parallel()

	assert.True(t, IsService(KindYouTube))
	assert.True(t, IsService(KindSoundCloud))
	assert.False(t, IsService("subsonic"))
	assert.False(t, IsService(""))
}

// TestAccountSummary covers how a server's account reads after an edit. It gives the account's user
// at its address, or the address alone.
func TestAccountSummary(t *testing.T) {
	t.Parallel()

	withUser := Account{URL: "https://music.example", User: "nick"}
	alone := Account{URL: "https://music.example"}

	assert.Equal(t, "nick at https://music.example", withUser.Summary())
	assert.Equal(t, "https://music.example", alone.Summary())
}

// TestByKey covers finding a source by its key. A key that no source has is an [ErrNoAccount].
func TestByKey(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := openStore(t)

	added, err := keepAccount(ctx, db, secretstest.NewMemory(), navidrome(), nil)
	require.NoError(t, err)

	found, err := ByKey(ctx, db.Read(), added.Key())
	require.NoError(t, err)
	assert.Equal(t, added.ID, found.ID)

	_, err = ByKey(ctx, db.Read(), "plex:9")
	require.ErrorIs(t, err, ErrNoAccount)
}
