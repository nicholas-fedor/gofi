// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"context"
	"database/sql"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Forget records an edit that leaves a sign-in as the kind's Revise says, and deletes the credential fields
// the sign-in kept from the secrets store and the record. The account keeps the rest of its credentials. An
// edit that has no fields to delete records the account alone.
//
// Parameters:
//   - ctx: bounds the reads and the writes.
//   - db: the database.
//   - creds: the secrets store, or nil for an account that keeps no credentials.
//   - kind: the account's kind.
//   - acct: the account.
//   - in: what the edit gives.
//   - fields: the fields to delete.
//
// Returns:
//   - Account: the account as stored.
//   - error: the kind's refusal, [secrets.ErrUnavailable] for credentials to delete with no store, or the
//     secrets or database failure.
func Forget(
	ctx context.Context, db *store.Store, creds secrets.Store, kind Kind, acct *Account, in *signin.Inputs,
	fields []string,
) (Account, error) {
	edited, err := kind.Revise(acct, in)
	if err != nil {
		return Account{}, err //nolint:wrapcheck // The kind's refusal says what failed.
	}

	if len(fields) == 0 {
		return update(ctx, db, kind, acct, &edited)
	}

	if creds == nil {
		return Account{}, fmt.Errorf("delete the credentials of %s: %w", acct.Name, secrets.ErrUnavailable)
	}

	kept := edited

	kept.Fields = slices.DeleteFunc(slices.Clone(acct.Fields), func(field string) bool {
		return slices.Contains(fields, field)
	})

	stored, err := credentials(ctx, creds, &kept)
	if err != nil {
		return Account{}, err
	}

	return relink(ctx, db, creds, kind, acct, &edited, stored)
}

// relink stores new credentials for an account the user signed in to again and keeps its ID, so the
// queue's songs of the source still play. The account's address, user, and details are updated to
// those of the account passed in.
//
// The address must be http or https with a host, and include no credentials or query. Only the
// credential fields go into the secrets store. Stored fields the new credentials do not use are
// deleted from it.
//
// When the account cannot be updated, the secrets store gets back what it held, so the account's
// row and its credentials still agree.
//
// Parameters:
//   - ctx: bounds the writes.
//   - db: the database.
//   - creds: the secrets store.
//   - kind: the account's kind.
//   - before: the account before the sign-in.
//   - acct: the account with its ID, and the address, user, and details to keep.
//   - fields: the new credentials, by field name.
//
// Returns:
//   - Account: the account as stored.
//   - error: [ErrBadURL], [ErrNoAccount], or the secrets or database failure. An address that
//     holds credentials or a query fails with an error of its own.
func relink(
	ctx context.Context, db *store.Store, creds secrets.Store, kind Kind, before, acct *Account,
	fields map[string]secrets.Secret,
) (Account, error) {
	_, urlErr := checkURL(acct.URL)
	if urlErr != nil {
		return Account{}, urlErr
	}

	relinked := *acct

	relinked.Fields = slices.Sorted(maps.Keys(fields))

	err := secrets.Replace(ctx, creds, credentialItems(relinked.ID, fields), func(ctx context.Context) error {
		return db.Write(ctx, func(tx *sql.Tx) error {
			return relinked.revise(ctx, tx, kind, before, "url = ?, username = ?, fields = ?, extra = ?", relinked.URL,
				relinked.User, strings.Join(relinked.Fields, ","), extraJSON(relinked.Extra))
		})
	})
	if err != nil {
		return Account{}, fmt.Errorf("relink source: %w", err)
	}

	unused := slices.DeleteFunc(slices.Clone(acct.Fields), func(field string) bool {
		_, kept := fields[field]

		return kept
	})

	err = deleteCredentials(ctx, creds, relinked.ID, unused)
	if err != nil {
		return relinked, fmt.Errorf("delete %s credentials: %w", relinked.Name, err)
	}

	return relinked, nil
}
