// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Account is one remote source.
type Account struct {
	// Added is when the source was added.
	Added time.Time
	// Kind names the source type, such as subsonic.
	Kind string
	// Name is what the user calls the source.
	Name string
	// URL is the server address.
	URL string
	// User is the account name on the server, or "".
	User string
	// Server is the server software the source reported when added, such as navidrome, or "".
	Server string
	// SyncedScan is when the server last finished scanning as of the last sync, or "".
	SyncedScan string
	// Extra holds details the source needs that are not credentials, such as a user ID.
	Extra map[string]string
	// Fields lists the credential fields kept in the secrets store.
	Fields []string
	// ID identifies the source in gofi, and names its secret items.
	ID int64
}

// columns lists the account columns scanAccounts reads, in order.
const columns = `id, kind, name, url, username, fields, added, server, synced_scan, extra`

var (
	// ErrExists is returned by [Add] for a name already in use.
	ErrExists = errors.New("a source with that name already exists")
	// ErrNoAccount is returned for a name no source has.
	ErrNoAccount = errors.New("no source with that name")
	// ErrBadName is returned for a source name outside the allowed form.
	ErrBadName = errors.New("source names use letters, digits, dots, dashes and underscores")
)

// sourceName is the form of a source name.
var sourceName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// Add records a source and stores its credentials. When the credentials cannot be stored, the
// source is removed again, so a source never exists without them.
//
// Parameters:
//   - ctx: bounds the database and secrets calls.
//   - db: the database.
//   - creds: the secrets store.
//   - acct: the source. ID, Added and Fields are filled in.
//   - fields: the credential values by field name.
//
// Returns:
//   - Account: the recorded source.
//   - error: [ErrBadName], [ErrExists], or the database or secrets failure.
func Add(
	ctx context.Context, db *store.Store, creds secrets.Store, acct *Account, fields map[string]secrets.Secret,
) (Account, error) {
	if !sourceName.MatchString(acct.Name) {
		return Account{}, fmt.Errorf("%w: %q", ErrBadName, acct.Name)
	}

	added := *acct

	added.Added = time.Now().Truncate(time.Second)
	added.Fields = slices.Sorted(maps.Keys(fields))

	err := db.Write(ctx, func(tx *sql.Tx) error {
		var exists int

		err := tx.QueryRowContext(ctx, `SELECT count(*) FROM sources WHERE name = ?`, added.Name).Scan(&exists)
		if err != nil {
			return fmt.Errorf("check name: %w", err)
		}

		if exists > 0 {
			return fmt.Errorf("%w: %s", ErrExists, added.Name)
		}

		return tx.QueryRowContext(ctx, `
			INSERT INTO sources (kind, name, url, username, fields, added, server, extra)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			RETURNING id`, added.Kind, added.Name, added.URL, added.User,
			strings.Join(added.Fields, ","), added.Added.Unix(), added.Server, extraJSON(added.Extra)).Scan(&added.ID)
	})
	if err != nil {
		return Account{}, fmt.Errorf("add source: %w", err)
	}

	for _, field := range added.Fields {
		err = creds.Set(ctx, secrets.Item(added.ID, field), fields[field])
		if err != nil {
			return Account{}, errors.Join(fmt.Errorf("store credentials: %w", err), rollback(ctx, db, creds, &added))
		}
	}

	return added, nil
}

// Credentials reads a source's credential fields from the secrets store.
//
// Parameters:
//   - ctx: bounds the secrets calls.
//   - creds: the secrets store.
//   - acct: the source.
//
// Returns:
//   - map[string]secrets.Secret: the values by field name.
//   - error: [secrets.ErrNotFound] for a missing field, or the secrets failure.
func Credentials(ctx context.Context, creds secrets.Store, acct *Account) (map[string]secrets.Secret, error) {
	values := make(map[string]secrets.Secret, len(acct.Fields))

	for _, field := range acct.Fields {
		value, err := creds.Get(ctx, secrets.Item(acct.ID, field))
		if err != nil {
			return nil, fmt.Errorf("read %s credential %s: %w", acct.Name, field, err)
		}

		values[field] = value
	}

	return values, nil
}

// Find returns the source with name.
//
// Parameters:
//   - ctx: bounds the query.
//   - db: the database.
//   - name: the source name.
//
// Returns:
//   - Account: the source.
//   - error: [ErrNoAccount], or the query failure.
func Find(ctx context.Context, db *store.Store, name string) (Account, error) {
	rows, err := db.Read().QueryContext(ctx, `SELECT `+columns+` FROM sources WHERE name = ?`, name)
	if err != nil {
		return Account{}, fmt.Errorf("find source: %w", err)
	}

	found, err := scanAccounts(rows)
	if err != nil {
		return Account{}, err
	}

	if len(found) == 0 {
		return Account{}, fmt.Errorf("%w: %s", ErrNoAccount, name)
	}

	return found[0], nil
}

// List returns every source, by name.
//
// Parameters:
//   - ctx: bounds the query.
//   - db: the database.
//
// Returns:
//   - []Account: the sources.
//   - error: the query failure.
func List(ctx context.Context, db *store.Store) ([]Account, error) {
	rows, err := db.Read().QueryContext(ctx, `SELECT `+columns+` FROM sources ORDER BY name COLLATE NOCASE`)
	if err != nil {
		return nil, fmt.Errorf("list sources: %w", err)
	}

	return scanAccounts(rows)
}

// Remove deletes a source's credentials, then the source. A credential that cannot be deleted
// keeps the source, so its items are never orphaned.
//
// Parameters:
//   - ctx: bounds the database and secrets calls.
//   - db: the database.
//   - creds: the secrets store.
//   - acct: the source.
//
// Returns:
//   - error: the secrets or database failure.
func Remove(ctx context.Context, db *store.Store, creds secrets.Store, acct *Account) error {
	for _, field := range acct.Fields {
		err := creds.Delete(ctx, secrets.Item(acct.ID, field))
		if err != nil {
			return fmt.Errorf("delete %s credential %s: %w", acct.Name, field, err)
		}
	}

	err := db.Write(ctx, func(tx *sql.Tx) error {
		_, execErr := tx.ExecContext(ctx, `DELETE FROM sources WHERE id = ?`, acct.ID)
		if execErr != nil {
			return fmt.Errorf("delete source: %w", execErr)
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("remove source: %w", err)
	}

	return nil
}

// rollback undoes a failed Add: it deletes whatever credentials were stored, then the source
// row, which goes even when a delete fails, so no source is left without credentials.
//
// Parameters:
//   - ctx: bounds the database and secrets calls.
//   - db: the database.
//   - creds: the secrets store.
//   - acct: the half-added source.
//
// Returns:
//   - error: the delete failures, joined.
func rollback(ctx context.Context, db *store.Store, creds secrets.Store, acct *Account) error {
	errs := make([]error, 0, len(acct.Fields)+1)

	for _, field := range acct.Fields {
		err := creds.Delete(ctx, secrets.Item(acct.ID, field))
		if err != nil {
			errs = append(errs, fmt.Errorf("delete %s credential %s: %w", acct.Name, field, err))
		}
	}

	err := db.Write(ctx, func(tx *sql.Tx) error {
		_, execErr := tx.ExecContext(ctx, `DELETE FROM sources WHERE id = ?`, acct.ID)
		if execErr != nil {
			return fmt.Errorf("delete source: %w", execErr)
		}

		return nil
	})
	if err != nil {
		errs = append(errs, fmt.Errorf("remove source: %w", err))
	}

	return errors.Join(errs...)
}

// SetServer records the server software a source reports, such as after an upgrade.
//
// Parameters:
//   - ctx: bounds the write.
//   - db: the database.
//   - id: the source ID.
//   - server: the server software, such as navidrome.
//
// Returns:
//   - error: the write failure.
func SetServer(ctx context.Context, db *store.Store, id int64, server string) error {
	err := db.Write(ctx, func(tx *sql.Tx) error {
		_, execErr := tx.ExecContext(ctx, `UPDATE sources SET server = ? WHERE id = ?`, server, id)
		if execErr != nil {
			return fmt.Errorf("update source: %w", execErr)
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("record server: %w", err)
	}

	return nil
}

// SetSyncedScan records the server's last scan time as of a finished sync.
//
// Parameters:
//   - ctx: bounds the write.
//   - db: the database.
//   - id: the source ID.
//   - scan: the scan time the server reported.
//
// Returns:
//   - error: the write failure.
func SetSyncedScan(ctx context.Context, db *store.Store, id int64, scan string) error {
	err := db.Write(ctx, func(tx *sql.Tx) error {
		_, execErr := tx.ExecContext(ctx, `UPDATE sources SET synced_scan = ? WHERE id = ?`, scan, id)
		if execErr != nil {
			return fmt.Errorf("update source: %w", execErr)
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("record sync: %w", err)
	}

	return nil
}

// extraJSON encodes a source's extra details.
//
// Parameters:
//   - extra: the details, or nil.
//
// Returns:
//   - string: the JSON object.
func extraJSON(extra map[string]string) string {
	if extra == nil {
		extra = map[string]string{}
	}

	// A map of strings always encodes.
	raw, _ := json.Marshal(extra)

	return string(raw)
}

// scanAccounts reads account rows and closes them.
//
// Parameters:
//   - rows: the rows, selected with columns.
//
// Returns:
//   - []Account: the accounts.
//   - error: the scan failure.
func scanAccounts(rows *sql.Rows) ([]Account, error) {
	defer func() { _ = rows.Close() }()

	var found []Account

	for rows.Next() {
		var (
			acct   Account
			fields string
			extra  string
			added  int64
		)

		err := rows.Scan(&acct.ID, &acct.Kind, &acct.Name, &acct.URL, &acct.User, &fields, &added, &acct.Server,
			&acct.SyncedScan, &extra)
		if err != nil {
			return nil, fmt.Errorf("read source: %w", err)
		}

		acct.Added = time.Unix(added, 0)
		acct.Extra = map[string]string{}

		err = json.Unmarshal([]byte(extra), &acct.Extra)
		if err != nil {
			return nil, fmt.Errorf("read source %s details: %w", acct.Name, err)
		}

		if fields != "" {
			acct.Fields = strings.Split(fields, ",")
		}

		found = append(found, acct)
	}

	err := rows.Err()
	if err != nil {
		return nil, fmt.Errorf("read sources: %w", err)
	}

	return found, nil
}
