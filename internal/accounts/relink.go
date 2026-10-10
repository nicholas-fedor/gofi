// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Relink stores new credentials for an account the user signed in to again, keeping its ID, so
// the queue's songs of the source still play. The account's address, user and details are
// updated to acct's, and only the credential fields reach the secrets store. Fields the new
// credentials no longer use are deleted from it.
//
// Parameters:
//   - ctx: bounds the writes.
//   - db: the database.
//   - creds: the secrets store.
//   - acct: the account with its ID, and the address, user and details to keep.
//   - fields: the new credentials, by field name.
//
// Returns:
//   - Account: the account as stored.
//   - error: [ErrNoAccount], or the secrets or database failure.
func Relink(
	ctx context.Context, db *store.Store, creds secrets.Store, acct *Account, fields map[string]secrets.Secret,
) (Account, error) {
	relinked := *acct

	relinked.Fields = slices.Sorted(maps.Keys(fields))

	for _, field := range relinked.Fields {
		err := creds.Set(ctx, secrets.Item(relinked.ID, field), fields[field])
		if err != nil {
			return Account{}, fmt.Errorf("store credentials: %w", err)
		}
	}

	err := db.Write(ctx, func(tx *sql.Tx) error {
		result, execErr := tx.ExecContext(ctx, `UPDATE sources SET url = ?, username = ?, fields = ?, extra = ?
			WHERE id = ?`, relinked.URL, relinked.User, strings.Join(relinked.Fields, ","), extraJSON(relinked.Extra),
			relinked.ID)
		if execErr != nil {
			return fmt.Errorf("update source: %w", execErr)
		}

		changed, execErr := result.RowsAffected()
		if execErr != nil {
			return fmt.Errorf("update source: %w", execErr)
		}

		if changed == 0 {
			return fmt.Errorf("%w: ID %d", ErrNoAccount, relinked.ID)
		}

		return nil
	})
	if err != nil {
		return Account{}, fmt.Errorf("relink source: %w", err)
	}

	errs := make([]error, 0, len(acct.Fields))

	for _, field := range acct.Fields {
		if _, kept := fields[field]; kept {
			continue
		}

		deleteErr := creds.Delete(ctx, secrets.Item(relinked.ID, field))
		if deleteErr != nil {
			errs = append(errs, fmt.Errorf("delete %s credential %s: %w", relinked.Name, field, deleteErr))
		}
	}

	return relinked, errors.Join(errs...)
}
