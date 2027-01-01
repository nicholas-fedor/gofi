// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/signin"
)

// TestRelink covers signing in to an account again.
//
// The account keeps its ID and takes the new address, user, details, and credentials. The
// credential field the new sign-in does not use leaves the secrets store. The new credentials go to
// the store in one write, and the unused field leaves it in another.
func TestRelink(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db, creds := openStore(t), secretstest.NewMemory()
	kind := &fakeKind{err: nil, users: nil, checked: nil, found: signin.Result{}}

	added, err := keepAccount(ctx, db, creds, navidrome(), map[string]secrets.Secret{
		"token": secrets.New("old-token"), "salt": secrets.New("old-salt"),
	})
	require.NoError(t, err)

	again := added
	again.URL, again.User, again.Extra = "https://music2.example", "other", map[string]string{"userId": "u2"}

	relinked, err := relink(ctx, db, creds, kind, &added, &again, map[string]secrets.Secret{
		"token": secrets.New("new-token"), "apikey": secrets.New("new-key"),
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"apikey", "token"}, relinked.Fields)
	assert.Equal(t, added.Revision+1, relinked.Revision)
	assert.Equal(t, 3, creds.Writes(), "the add, the new credentials and the unused field write once each")

	found, err := Find(ctx, db, "home")
	require.NoError(t, err)
	assert.Equal(t, added.ID, found.ID)
	assert.Equal(t, "https://music2.example", found.URL)
	assert.Equal(t, "other", found.User)
	assert.Equal(t, "u2", found.Extra["userId"])
	assert.Equal(t, relinked.Revision, found.Revision)
	assert.Equal(t, []string{"apikey", "token"}, found.Fields)

	token, err := creds.Get(ctx, secrets.Item(added.ID, "token"))
	require.NoError(t, err)
	assert.Equal(t, "new-token", token.Reveal())

	_, err = creds.Get(ctx, secrets.Item(added.ID, "salt"))
	require.ErrorIs(t, err, secrets.ErrNotFound, "the field no longer used is deleted")

	again.Revision = 0

	relinked, err = relink(ctx, db, creds, kind, &added, &again, map[string]secrets.Secret{"token": secrets.New("newer")})
	require.NoError(t, err)
	assert.Equal(t, found.Revision+1, relinked.Revision, "the revision rises from the stored one, not the given one")
}

// TestRelinkFails covers an account that has been removed. It also covers an address that holds a
// user and password, and a secrets store that is down, neither of which changes anything.
func TestRelinkFails(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db, creds := openStore(t), secretstest.NewMemory()
	kind := &fakeKind{err: nil, users: nil, checked: nil, found: signin.Result{}}

	gone := navidrome()
	gone.ID = 99

	_, err := relink(ctx, db, creds, kind, gone, gone, map[string]secrets.Secret{"token": secrets.New("t")})
	require.ErrorIs(t, err, ErrNoAccount)

	added, err := keepAccount(ctx, db, creds, navidrome(), map[string]secrets.Secret{"token": secrets.New("old")})
	require.NoError(t, err)

	leaky := added
	leaky.URL = "https://nick:hunter2@music.example"

	_, err = relink(ctx, db, creds, kind, &added, &leaky, map[string]secrets.Secret{"token": secrets.New("new")})
	require.ErrorIs(t, err, errURLSecrets)

	found, err := Find(ctx, db, added.Name)
	require.NoError(t, err)
	assert.Equal(t, added.URL, found.URL, "the password never reaches the database")

	creds.SetDown(true)

	_, err = relink(ctx, db, creds, kind, &added, &added, map[string]secrets.Secret{"token": secrets.New("new")})
	require.ErrorIs(t, err, secrets.ErrUnavailable)

	creds.SetDown(false)

	token, err := creds.Get(ctx, secrets.Item(added.ID, "token"))
	require.NoError(t, err)
	assert.Equal(t, "old", token.Reveal())
}

// TestRelinkRowFails covers a database that fails to record the account after its new credentials
// are stored. The store then has the replaced field's earlier value and no new field, so the
// account's row and its credentials still agree.
func TestRelinkRowFails(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db, creds := openStore(t), secretstest.NewMemory()
	kind := &fakeKind{err: nil, users: nil, checked: nil, found: signin.Result{}}

	added, err := keepAccount(ctx, db, creds, navidrome(), map[string]secrets.Secret{"token": secrets.New("old")})
	require.NoError(t, err)
	require.NoError(t, db.Close())

	_, err = relink(ctx, db, creds, kind, &added, &added, map[string]secrets.Secret{
		"token": secrets.New("new"), "apikey": secrets.New("key"),
	})
	require.Error(t, err)
	assert.Equal(t, map[string]secrets.Secret{secrets.Item(added.ID, "token"): secrets.New("old")}, creds.Items())
}

// TestForget covers an edit that leaves a sign-in.
//
// The fields it names leave the secrets store and the record, and the account keeps the rest of its
// credentials. An edit with no fields to delete records the account alone, and one with fields but
// no store is refused. An edit to another user begins another library.
func TestForget(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db, creds := openStore(t), secretstest.NewMemory()

	added, err := keepAccount(ctx, db, creds, navidrome(), map[string]secrets.Secret{
		"token": secrets.New("t"), "salt": secrets.New("s"),
	})
	require.NoError(t, err)

	kind := &fakeKind{err: nil, users: nil, checked: nil, found: signin.Result{}}
	other := passwordIn("other")

	_, err = Forget(ctx, db, nil, kind, &added, other, []string{"token"})
	require.ErrorIs(t, err, secrets.ErrUnavailable)

	stored, err := Forget(ctx, db, nil, kind, &added, other, nil)
	require.NoError(t, err)
	assert.Equal(t, stored.Revision, stored.LibraryRevision, "another user's library")
	assert.Equal(t, "other", stored.User)
	assert.Equal(t, []string{"salt", "token"}, stored.Fields)

	stored, err = Forget(ctx, db, creds, kind, &stored, other, []string{"token"})
	require.NoError(t, err)
	assert.Equal(t, []string{"salt"}, stored.Fields)

	found, err := Find(ctx, db, "home")
	require.NoError(t, err)
	assert.Equal(t, "other", found.User)
	assert.Equal(t, []string{"salt"}, found.Fields)
	assert.Equal(t, stored.LibraryRevision, found.LibraryRevision)
	assert.Equal(t, map[string]secrets.Secret{secrets.Item(added.ID, "salt"): secrets.New("s")}, creds.Items())
}
