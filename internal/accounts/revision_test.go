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

// TestLibraryRevision covers the revision an account's library is taken to begin at.
//
// An edit to another address and a new sign-in as the same user leave it as it was. An edit or a new sign-in
// as another user sets it to the revision of that write, even when the account given is out of date. The account
// keeps it after an edit that changes neither.
func TestLibraryRevision(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db, creds := openStore(t), secretstest.NewMemory()
	kind := &fakeKind{err: nil, users: nil, checked: nil, found: signin.Result{}}

	acct, err := keepAccount(ctx, db, creds, navidrome(), map[string]secrets.Secret{"token": secrets.New("t0k3n")})
	require.NoError(t, err)

	// readdress edits the account to an address.
	readdress := func(rawURL string) {
		in := &signin.Inputs{Text: map[string]string{signin.FieldURL: rawURL}, Secrets: nil}

		acct, err = Revise(ctx, db, creds, kind, &acct, signin.FieldPassword, in, nil)
		require.NoError(t, err)
	}

	// signInAs signs in to the account again as a user.
	signInAs := func(user string) {
		acct, err = RecordAgain(ctx, db, creds, kind, &acct, &signin.Result{
			Secrets: map[string]secrets.Secret{"token": secrets.New("n3w")}, Extra: nil, Name: "", URL: acct.URL,
			User: user, Software: "", Summary: "", Albums: 0,
		})
		require.NoError(t, err)
	}

	readdress("https://moved.example")
	signInAs(acct.User)
	assert.Equal(t, int64(2), acct.Revision)
	assert.Zero(t, acct.LibraryRevision, "the same user's library")

	acct.Revision = 0

	signInAs("other")
	assert.Equal(t, int64(3), acct.Revision)
	assert.Equal(t, int64(3), acct.LibraryRevision, "another user's library begins at the sign-in")

	readdress("https://moved-again.example")
	assert.Equal(t, int64(4), acct.Revision)
	assert.Equal(t, int64(3), acct.LibraryRevision)

	found, err := Find(ctx, db, acct.Name)
	require.NoError(t, err)
	assert.Equal(t, acct.LibraryRevision, found.LibraryRevision)

	stored, err := LibraryRevisionOf(ctx, db.Read(), acct.Key())
	require.NoError(t, err)
	assert.Equal(t, acct.LibraryRevision, stored)

	none, err := LibraryRevisionOf(ctx, db.Read(), "local")
	require.NoError(t, err)
	assert.Zero(t, none, "a source without an account always gives one library")
}
