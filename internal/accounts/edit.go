// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// rowQuerier runs a query that returns one row.
type rowQuerier interface {
	// QueryRowContext runs the query.
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

var (
	// ErrBadURL is returned by [Revise], [RecordAgain], and [Readdress] for a server address that
	// is not http or https with a host the server clients accept.
	ErrBadURL = errors.New("server URL must start with http:// or https://")
	// errURLSecrets is returned by [Record], [Revise], [RecordAgain], and [Readdress] for a server address
	// that holds a user name, a password, a query, or a fragment. The database would keep the address as it
	// is, while credentials belong in the secrets store.
	errURLSecrets = errors.New("server URL must not hold a user name, password or query")
	// ErrNewUserSignsIn is returned for an edit that gives a server a new user without a new
	// sign-in, when the server's credentials belong to the user it signed in as.
	ErrNewUserSignsIn = errors.New("a new user signs in again")
)

// checkURL checks a server address as the server clients do when a source is added. The address
// must be http or https and have a host. It refuses an address that includes credentials or a
// query, which would be stored with it.
//
// Parameters:
//   - rawURL: the address, such as https://music.example.com.
//
// Returns:
//   - string: the address without its surrounding space.
//   - error: [ErrBadURL], or an error for an address that holds credentials or a query.
func checkURL(rawURL string) (string, error) {
	rawURL = strings.TrimSpace(rawURL)

	parsed, err := url.Parse(rawURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", ErrBadURL
	}

	if parsed.User != nil || parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" {
		return "", errURLSecrets
	}

	return rawURL, nil
}

// CheckRename refuses a new name for a source before anything else changes.
//
// It refuses a name outside the allowed form, a reserved name, and one another source has in any
// case. The source's own name in another case passes.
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

// Rename gives a source a new name and keeps its ID, which its songs in the queue and its playlist
// entries belong to. The name passes [CheckName], and no other source may have it in any case,
// though the source's own name may change case.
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

// update records an account's address, user, and details.
//
// It keeps the account's ID, name, and credentials. The address must be http or https with a host,
// and include no credentials or query. update checks nothing with the service, since its callers
// sign in at a new address first.
//
// Parameters:
//   - ctx: bounds the write.
//   - db: the database.
//   - acct: the account with its ID, and the address, user, and details to keep.
//
// Returns:
//   - Account: the account as stored.
//   - error: [ErrBadURL], [ErrNoAccount], or the database failure. An address that holds
//     credentials or a query fails with an error of its own.
func update(ctx context.Context, db *store.Store, acct *Account) (Account, error) {
	checked, err := checkURL(acct.URL)
	if err != nil {
		return Account{}, err
	}

	updated := *acct

	updated.URL = checked

	err = db.Write(ctx, func(tx *sql.Tx) error {
		return updated.revise(ctx, tx, "url = ?, username = ?, extra = ?", checked, updated.User,
			extraJSON(updated.Extra))
	})
	if err != nil {
		return Account{}, fmt.Errorf("update source: %w", err)
	}

	return updated, nil
}

// Revise records an edit of an account of kind in place and keeps its ID, so the queue's songs of
// the source still play.
//
// An edit that gives a secret, such as a new password, signs in again with method, storing what the
// sign-in found.
//
// Any other edit changes the account as the kind's Revise says, such as its address, and one that
// changes nothing sends nothing. A new address or user is signed in at with the stored credentials
// before it is recorded, with the details that sign-in found.
//
// Parameters:
//   - ctx: bounds the sign-in and the writes.
//   - db: the database.
//   - creds: the secrets store.
//   - kind: the account's kind.
//   - acct: the account.
//   - method: the sign-in method for an edit that gives a secret, which must be one the kind
//     offers.
//   - in: what the edit gives.
//   - client: the HTTP client.
//
// Returns:
//   - Account: the account as stored.
//   - error: [ErrBadURL], the sign-in's failure, [ErrNoAccount], or the secrets or database
//     failure. An address that holds credentials or a query fails with an error of its own, and
//     Revise stores nothing.
func Revise(
	ctx context.Context, db *store.Store, creds secrets.Store, kind Kind, acct *Account, method string,
	in *signin.Inputs, client *http.Client,
) (Account, error) {
	if in.HasSecret() {
		found, err := SignIn(ctx, kind, method, in, acct, creds, client)
		if err != nil {
			return Account{}, err
		}

		return RecordAgain(ctx, db, creds, kind, acct, &found)
	}

	edited, err := kind.Revise(acct, in)
	if err != nil {
		return Account{}, err //nolint:wrapcheck // The kind's refusal says what failed.
	}

	moved := edited.URL != acct.URL || edited.User != acct.User
	if !moved && maps.Equal(edited.Extra, acct.Extra) {
		return *acct, nil
	}

	if moved {
		found, checkErr := Check(ctx, creds, kind, &edited, client)
		if checkErr != nil {
			return Account{}, checkErr
		}

		edited.Extra = found.Extra
	}

	// The new library begins here because the source plays the library before until the check passes.
	edited.Since = librarySince(kind, acct, &edited)

	return update(ctx, db, &edited)
}

// Check signs in with an account's stored credentials, at its address and as its user.
//
// Parameters:
//   - ctx: bounds the reads and the sign-in.
//   - creds: the secrets store.
//   - kind: the account's kind.
//   - acct: the account.
//   - client: the HTTP client.
//
// Returns:
//   - signin.Result: what the sign-in found.
//   - error: the secrets failure, or the sign-in's failure.
func Check(
	ctx context.Context, creds secrets.Store, kind Kind, acct *Account, client *http.Client,
) (signin.Result, error) {
	stored, err := credentials(ctx, creds, acct)
	if err != nil {
		return signin.Result{}, err
	}

	found, err := kind.Check(ctx, acct, stored, creds, client)
	if err != nil {
		return signin.Result{}, err //nolint:wrapcheck // The kind's failure says what failed.
	}

	return found, nil
}

// Readdress returns an account with the address and the user an edit gives. It keeps the ones
// the edit leaves out of in.Text. The servers whose address an edit changes revise their
// accounts this way.
//
// Parameters:
//   - acct: the account.
//   - in: what the edit gives.
//
// Returns:
//   - Account: the account after the edit.
//   - error: [ErrBadURL], or an error for an address that holds credentials or a query.
func Readdress(acct *Account, in *signin.Inputs) (Account, error) {
	edited := *acct

	if rawURL, ok := in.Text[signin.FieldURL]; ok {
		checked, err := checkURL(rawURL)
		if err != nil {
			return Account{}, err
		}

		edited.URL = checked
	}

	if user, ok := in.Text[signin.FieldUser]; ok {
		edited.User = user
	}

	return edited, nil
}

// librarySince returns when an edited account began to give its library to its user.
//
// Parameters:
//   - kind: the account's kind, which tells one library from another.
//   - before: the account before the edit.
//   - after: the account after it.
//
// Returns:
//   - [time.Time]: now for an edit to another library or user, and the time of the account before for any
//     other edit.
func librarySince(kind Kind, before, after *Account) time.Time {
	if kind.SameLibrary(before, after) {
		return before.Since
	}

	return time.Now().Truncate(time.Second)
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

// revise changes columns of the account's row with its Since, raises the row's revision, and takes the new
// revision in. Every write that may change which library the account gives goes through it.
//
// Parameters:
//   - ctx: bounds the statement.
//   - tx: the write transaction.
//   - set: the assignments of the columns to change, such as url = ?.
//   - args: the values the assignments take.
//
// Returns:
//   - error: [ErrNoAccount] when no source has the account's ID, or the database failure.
func (a *Account) revise(ctx context.Context, tx *sql.Tx, set string, args ...any) error {
	err := tx.QueryRowContext(ctx,
		"UPDATE sources SET "+set+", library_since = ?, revision = revision + 1 WHERE id = ? RETURNING revision",
		append(args, store.SecondsOf(a.Since), a.ID)...).Scan(&a.Revision)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		return fmt.Errorf("%w: ID %d", ErrNoAccount, a.ID)
	case err != nil:
		return fmt.Errorf("update source: %w", err)
	default:
		return nil
	}
}

// updateRow runs an update of one source's row.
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
	changed, err := store.Affected(ctx, tx, query, args...)
	if err != nil {
		return fmt.Errorf("update source: %w", err)
	}

	if changed == 0 {
		return fmt.Errorf("%w: ID %v", ErrNoAccount, args[len(args)-1])
	}

	return nil
}
