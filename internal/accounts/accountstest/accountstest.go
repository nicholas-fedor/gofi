// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accountstest

import (
	"testing"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Add stores acct with its credentials as [accounts.Record] stores what a sign-in found and then
// leaves it out of search when acct is, failing the test when the store refuses either.
//
// The account's kind, name, address, user, server software, and details come from the account
// passed in. Its ID, the time it was added, and its credential fields are filled in, as they are
// for every account a sign-in adds.
//
// Parameters:
//   - t: the test.
//   - db: the database.
//   - creds: the secrets store, or nil for an account with no credentials.
//   - acct: the account.
//   - fields: the credential values by field name, or nil.
//
// Returns:
//   - accounts.Account: the account as recorded, with its ID.
func Add(
	t *testing.T, db *store.Store, creds secrets.Store, acct *accounts.Account, fields map[string]secrets.Secret,
) accounts.Account {
	t.Helper()

	found := signin.Result{
		Secrets: fields, Extra: acct.Extra, Name: acct.Name, URL: acct.URL, User: acct.User,
		Software: acct.Server, Summary: "", Albums: signin.UnknownCount,
	}

	added, err := accounts.Record(t.Context(), db, creds, acct.Kind, acct.Name, &found)
	if err != nil {
		t.Fatalf("add %s: %v", acct.Name, err)
	}

	if !acct.InSearch {
		err = accounts.SetInSearch(t.Context(), db, added.ID, false)
		if err != nil {
			t.Fatalf("leave %s out of search: %v", acct.Name, err)
		}

		added.InSearch = false
	}

	return added
}
