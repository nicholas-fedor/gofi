// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/store"
)

// LibraryRevisionOf returns the revision at which the source with key began to give the library it gives now. What
// gofi keeps of the source's items is kept with it, to tell the items of an earlier library apart.
//
// Parameters:
//   - ctx: bounds the query.
//   - db: the read pool or a write transaction.
//   - key: the source's key, such as subsonic:3.
//
// Returns:
//   - int64: the revision, or 0 for a source without an account, such as the local files.
//   - error: the query failure.
func LibraryRevisionOf(ctx context.Context, db store.Querier, key string) (int64, error) {
	acct, err := ByKey(ctx, db, key)

	switch {
	case errors.Is(err, ErrNoAccount):
		return 0, nil
	case err != nil:
		return 0, fmt.Errorf("read the library of %s: %w", key, err)
	default:
		return acct.LibraryRevision, nil
	}
}

// revise changes columns of the account's row, raises the row's revision, and takes the new revision in. Every write
// that may change which library the account gives goes through it.
//
// A write that gives another library, or the library of another user, begins that library at the new revision. Any
// other keeps the revision the row has for it.
//
// Parameters:
//   - ctx: bounds the statement.
//   - tx: the write transaction.
//   - kind: the account's kind, which tells one library from another.
//   - before: the account before the write.
//   - set: the assignments of the columns to change, such as url = ?.
//   - args: the values the assignments take.
//
// Returns:
//   - error: [ErrNoAccount] when no source has the account's ID, or the database failure.
func (a *Account) revise(ctx context.Context, tx *sql.Tx, kind Kind, before *Account, set string, args ...any) error {
	err := tx.QueryRowContext(ctx, "UPDATE sources SET "+set+`, revision = revision + 1,
		library_revision = CASE WHEN ? THEN library_revision ELSE revision + 1 END
		WHERE id = ? RETURNING revision, library_revision`,
		append(args, kind.SameLibrary(before, a), a.ID)...).Scan(&a.Revision, &a.LibraryRevision)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		return fmt.Errorf("%w: ID %d", ErrNoAccount, a.ID)
	case err != nil:
		return fmt.Errorf("update source: %w", err)
	default:
		return nil
	}
}
