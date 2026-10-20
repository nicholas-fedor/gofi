// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/store"
)

// rowQuerier runs a query that returns one row, as both the read pool and a write transaction
// do.
type rowQuerier interface {
	// QueryRowContext runs the query.
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

var (
	// ErrBadURL is returned by [Update] and [CheckURL] for a server address that is not http or
	// https with a host, which no server client accepts.
	ErrBadURL = errors.New("server URL must start with http:// or https://")
	// ErrURLSecrets is returned by [Add], [Update] and [CheckURL] for a server address that holds
	// a user name, a password, a query or a fragment, which the database would keep as it is,
	// while credentials belong in the secrets store.
	ErrURLSecrets = errors.New("server URL must not hold a user name, password or query")
)

// CheckURL checks a server address as the server clients do when a source is added: http or
// https, with a host. It refuses an address that carries credentials or a query, which would be
// stored with it.
//
// Parameters:
//   - rawURL: the address, such as https://music.example.com.
//
// Returns:
//   - string: the address without its surrounding space.
//   - error: [ErrBadURL] or [ErrURLSecrets].
func CheckURL(rawURL string) (string, error) {
	rawURL = strings.TrimSpace(rawURL)

	parsed, err := url.Parse(rawURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", ErrBadURL
	}

	if parsed.User != nil || parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" {
		return "", ErrURLSecrets
	}

	return rawURL, nil
}

// CheckRename refuses a new name for a source before anything else changes: a name outside the
// allowed form, a reserved name, or one another source has in any case. The source's own name in
// another case passes.
//
// Parameters:
//   - ctx: bounds the query.
//   - db: the database.
//   - acct: the source.
//   - name: the new name.
//
// Returns:
//   - error: [ErrBadName], [ErrReservedName], [ErrExists], or the query failure.
func CheckRename(ctx context.Context, db *store.Store, acct *Account, name string) error {
	err := CheckName(name)
	if err != nil {
		return err
	}

	return checkTaken(ctx, db.Read(), acct.ID, name)
}

// Rename gives a source a new name, keeping its ID, so its songs in the queue and its playlist
// entries stay its own. The name passes [CheckName], and no other source may have it in any
// case, while the source's own name may change case.
//
// Parameters:
//   - ctx: bounds the write.
//   - db: the database.
//   - acct: the source.
//   - name: the new name.
//
// Returns:
//   - Account: the source as stored.
//   - error: [ErrBadName], [ErrReservedName], [ErrExists], [ErrNoAccount], or the database
//     failure.
func Rename(ctx context.Context, db *store.Store, acct *Account, name string) (Account, error) {
	err := CheckName(name)
	if err != nil {
		return Account{}, err
	}

	renamed := *acct

	renamed.Name = name

	err = db.Write(ctx, func(tx *sql.Tx) error {
		takenErr := checkTaken(ctx, tx, acct.ID, name)
		if takenErr != nil {
			return takenErr
		}

		return updateRow(ctx, tx, `UPDATE sources SET name = ? WHERE id = ?`, name, acct.ID)
	})
	if err != nil {
		return Account{}, fmt.Errorf("rename source: %w", err)
	}

	return renamed, nil
}

// Update records a new address and user for a server, keeping its ID, its name and its
// credentials. The address passes [CheckURL]. It checks nothing with the server, so the
// callers log in at the new address first.
//
// Parameters:
//   - ctx: bounds the write.
//   - db: the database.
//   - acct: the source.
//   - rawURL: the new address.
//   - user: the new user, or "" for none.
//
// Returns:
//   - Account: the source as stored.
//   - error: [ErrBadURL], [ErrURLSecrets], [ErrNoAccount], or the database failure.
func Update(ctx context.Context, db *store.Store, acct *Account, rawURL, user string) (Account, error) {
	checked, err := CheckURL(rawURL)
	if err != nil {
		return Account{}, err
	}

	updated := *acct

	updated.URL, updated.User = checked, user

	err = db.Write(ctx, func(tx *sql.Tx) error {
		return updateRow(ctx, tx, `UPDATE sources SET url = ?, username = ? WHERE id = ?`, checked, user, acct.ID)
	})
	if err != nil {
		return Account{}, fmt.Errorf("update source: %w", err)
	}

	return updated, nil
}

// checkTaken refuses a name another source has, in any case.
//
// Parameters:
//   - ctx: bounds the query.
//   - db: the read pool or the write transaction.
//   - id: the ID of the source the name is for, whose own name does not count.
//   - name: the name.
//
// Returns:
//   - error: [ErrExists], or the query failure.
func checkTaken(ctx context.Context, db rowQuerier, id int64, name string) error {
	var taken int

	err := db.QueryRowContext(ctx, `SELECT count(*) FROM sources WHERE name = ? COLLATE NOCASE AND id != ?`, name,
		id).Scan(&taken)
	if err != nil {
		return fmt.Errorf("check name: %w", err)
	}

	if taken > 0 {
		return fmt.Errorf("%w: %s", ErrExists, name)
	}

	return nil
}

// updateRow runs an update of one source's row, whose ID is the last argument.
//
// Parameters:
//   - ctx: bounds the statement.
//   - tx: the write transaction.
//   - query: the UPDATE statement.
//   - args: the statement's arguments, ending with the source's ID.
//
// Returns:
//   - error: [ErrNoAccount] when no source has the ID, or the database failure.
func updateRow(ctx context.Context, tx *sql.Tx, query string, args ...any) error {
	result, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("update source: %w", err)
	}

	changed, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("update source: %w", err)
	}

	if changed == 0 {
		return fmt.Errorf("%w: ID %v", ErrNoAccount, args[len(args)-1])
	}

	return nil
}
