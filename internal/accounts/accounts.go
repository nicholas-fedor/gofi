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
	"slices"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/refusal"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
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
	// Server is the server software the source reported when added, such as "navidrome", or "",
	// which only [Record] records.
	Server string
	// Extra holds details the source needs that are not credentials, such as a user ID.
	Extra map[string]string
	// Fields lists the credential fields kept in the secrets store.
	Fields []string
	// ID identifies the source in gofi and names its secret items. An ID is never given to another
	// source, even after the source is removed.
	ID int64
	// Revision counts how often the source was edited to another address, user, or detail, or signed in to
	// again. The source may give another library after each.
	Revision int64
	// LibraryRevision is the Revision at which the source began to give another library or to sign in as another
	// user, or 0 when it never did. What gofi kept from a lower revision belongs to the library before.
	LibraryRevision int64
	// InSearch reports whether a search of every source includes this one, which [SetInSearch]
	// changes. A search scoped to the source includes it either way.
	InSearch bool
}

// Source kinds with one for each service an account connects to.
const (
	// KindSubsonic is the kind of a Subsonic-compatible server, such as Navidrome.
	KindSubsonic = "subsonic"
	// KindJellyfin is the kind of a Jellyfin server.
	KindJellyfin = "jellyfin"
	// KindPlex is the kind of a Plex Media Server.
	KindPlex = "plex"
	// KindYouTube is the kind of a YouTube source, which plays YouTube and YouTube Music through
	// yt-dlp. Its details record how it reaches the user's account, with credentials for a Google
	// account alone.
	KindYouTube = "youtube"
	// KindSoundCloud is the kind of a SoundCloud source, which plays the user's SoundCloud through
	// SoundCloud's API with the user's own app. It keeps the app's client and the account's refresh
	// token.
	KindSoundCloud = "soundcloud"
)

// columns lists the account columns the account queries select, in the order one account row is
// read.
const columns = `id, kind, name, url, username, fields, added, server, extra, in_search, revision,
	library_revision`

var (
	// ErrExists is returned by [Record] for a name already in use, in any case.
	ErrExists = errors.New("a source with that name already exists")
	// ErrMissingDetails is returned for a source whose stored details are incomplete, such as a
	// Jellyfin source without its user ID.
	ErrMissingDetails = errors.New("source details are missing (remove and add the source again)")
	// ErrNoAccount is returned for a name no source has, which is the caller's mistake.
	ErrNoAccount = refusal.New("no source with that name")
	// ErrBadName is returned for a source name outside the allowed form.
	ErrBadName = errors.New("source names use letters, digits, dots, dashes and underscores")
)

// Record stores the account a sign-in found under name, with its credentials in the secrets store.
//
// The name is one no source has in any case. The address must be http or https with a host, and
// include no credentials or query. A new account is in search. When the credentials cannot be
// stored, the account is removed again, since an account never exists without them.
//
// Parameters:
//   - ctx: bounds the database and secrets calls.
//   - db: the database.
//   - creds: the secrets store.
//   - kind: the account's kind, such as [KindSubsonic].
//   - name: the account's name.
//   - found: what the sign-in found.
//
// Returns:
//   - Account: the account as stored, with its ID, the time it was added, and its credential
//     fields.
//   - error: [ErrBadName], [ErrReservedName], [ErrBadURL], a refusal of an address holding
//     credentials or a query, [ErrExists], or the database or secrets failure.
func Record(
	ctx context.Context, db *store.Store, creds secrets.Store, kind, name string, found *signin.Result,
) (Account, error) {
	nameErr := CheckName(name)
	if nameErr != nil {
		return Account{}, nameErr
	}

	_, urlErr := checkURL(found.URL)
	if urlErr != nil {
		return Account{}, urlErr
	}

	added := Account{
		Added: time.Now().Truncate(time.Second), Kind: kind, Name: name, URL: found.URL,
		User: found.User, Server: found.Software, Extra: found.Extra, Fields: slices.Sorted(maps.Keys(found.Secrets)),
		ID: 0, Revision: 0, LibraryRevision: 0, InSearch: true,
	}

	err := db.Write(ctx, func(tx *sql.Tx) error {
		var exists int

		err := tx.QueryRowContext(ctx, `SELECT count(*) FROM sources WHERE name = ? COLLATE NOCASE`, added.Name).
			Scan(&exists)
		if err != nil {
			return fmt.Errorf("check name: %w", err)
		}

		if exists > 0 {
			return fmt.Errorf("%w: %s", ErrExists, added.Name)
		}

		return tx.QueryRowContext(ctx, `
			INSERT INTO sources (kind, name, url, username, fields, added, server, extra, in_search)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
			RETURNING id`, added.Kind, added.Name, added.URL, added.User, strings.Join(added.Fields, ","),
			added.Added.Unix(), added.Server, extraJSON(added.Extra), added.InSearch).Scan(&added.ID)
	})
	if err != nil {
		return Account{}, fmt.Errorf("add source: %w", err)
	}

	err = storeCredentials(ctx, creds, added.ID, found.Secrets)
	if err != nil {
		return Account{}, errors.Join(fmt.Errorf("store credentials: %w", err), rollback(ctx, db, &added))
	}

	return added, nil
}

// ByKey returns the source with key.
//
// Parameters:
//   - ctx: bounds the query.
//   - db: the read pool or a write transaction.
//   - key: the source's key, such as subsonic:3.
//
// Returns:
//   - Account: the source.
//   - error: [ErrNoAccount], or the query failure.
func ByKey(ctx context.Context, db store.Querier, key string) (Account, error) {
	found, err := store.Rows(ctx, db, scanAccount, `SELECT `+columns+` FROM sources WHERE kind || ':' || id = ?`, key)
	if err != nil {
		return Account{}, fmt.Errorf("find source: %w", err)
	}

	if len(found) == 0 {
		return Account{}, fmt.Errorf("%w: %s", ErrNoAccount, key)
	}

	return found[0], nil
}

// Find returns the source with name, ignoring case. [Record] refuses two names that differ only in
// case. When two sources have such names anyway, the one with name in its own case comes first and
// then the one added first.
//
// Parameters:
//   - ctx: bounds the query.
//   - db: the database.
//   - name: the source name, in any case.
//
// Returns:
//   - Account: the source.
//   - error: [ErrNoAccount], or the query failure.
func Find(ctx context.Context, db *store.Store, name string) (Account, error) {
	found, err := store.Rows(ctx, db.Read(), scanAccount, `SELECT `+columns+` FROM sources
		WHERE name = ? COLLATE NOCASE ORDER BY name = ? DESC, id`, name, name)
	if err != nil {
		return Account{}, fmt.Errorf("find source: %w", err)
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
	found, err := store.Rows(ctx, db.Read(), scanAccount,
		`SELECT `+columns+` FROM sources ORDER BY name COLLATE NOCASE`)
	if err != nil {
		return nil, fmt.Errorf("list sources: %w", err)
	}

	return found, nil
}

// Remove deletes a source's credentials and then the source. A credential that cannot be deleted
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
	err := deleteCredentials(ctx, creds, acct.ID, acct.Fields)
	if err != nil {
		return fmt.Errorf("delete %s credentials: %w", acct.Name, err)
	}

	err = db.Write(ctx, func(tx *sql.Tx) error {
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

// SetInSearch records whether a search of every source includes one source.
//
// Parameters:
//   - ctx: bounds the write.
//   - db: the database.
//   - id: the source's ID.
//   - on: whether the source is in search.
//
// Returns:
//   - error: [ErrNoAccount] when no source has id, or the database failure.
func SetInSearch(ctx context.Context, db *store.Store, id int64, on bool) error {
	err := db.Write(ctx, func(tx *sql.Tx) error {
		changed, execErr := store.Affected(ctx, tx, `UPDATE sources SET in_search = ? WHERE id = ?`, on, id)
		if execErr != nil {
			return fmt.Errorf("update source: %w", execErr)
		}

		if changed == 0 {
			return fmt.Errorf("%w: ID %d", ErrNoAccount, id)
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("set source in search: %w", err)
	}

	return nil
}

// IsService reports whether a kind of source is a streaming service, such as YouTube or SoundCloud,
// which hears of no plays. Every other kind is a library server.
//
// Parameters:
//   - kind: the account's kind.
//
// Returns:
//   - bool: whether the kind is [KindYouTube] or [KindSoundCloud].
func IsService(kind string) bool {
	return kind == KindYouTube || kind == KindSoundCloud
}

// rollback undoes a failed Add by deleting the source row. A store write that fails puts back what
// it stored, so no credentials are left to delete.
//
// Parameters:
//   - ctx: bounds the database call.
//   - db: the database.
//   - acct: the half-added source.
//
// Returns:
//   - error: the delete failure.
func rollback(ctx context.Context, db *store.Store, acct *Account) error {
	err := db.Write(ctx, func(tx *sql.Tx) error {
		_, execErr := tx.ExecContext(ctx, `DELETE FROM sources WHERE id = ?`, acct.ID)

		return execErr //nolint:wrapcheck // The caller wraps it once.
	})
	if err != nil {
		return fmt.Errorf("remove source: %w", err)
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

// scanAccount reads one account row.
//
// Parameters:
//   - rows: the rows, selected with columns.
//
// Returns:
//   - Account: the account.
//   - error: the scan failure.
func scanAccount(rows *sql.Rows) (Account, error) {
	var (
		acct   Account
		fields string
		extra  string
		added  int64
	)

	err := rows.Scan(&acct.ID, &acct.Kind, &acct.Name, &acct.URL, &acct.User, &fields, &added, &acct.Server,
		&extra, &acct.InSearch, &acct.Revision, &acct.LibraryRevision)
	if err != nil {
		return Account{}, fmt.Errorf("read source: %w", err)
	}

	acct.Added = time.Unix(added, 0)
	acct.Extra = map[string]string{}

	err = json.Unmarshal([]byte(extra), &acct.Extra)
	if err != nil {
		return Account{}, fmt.Errorf("read source %s details: %w", acct.Name, err)
	}

	if fields != "" {
		acct.Fields = strings.Split(fields, ",")
	}

	return acct, nil
}

// Summary describes a server's account as the frontends report it after an edit.
//
// Returns:
//   - string: such as nick at https://music.example, or the address alone with no user.
func (a *Account) Summary() string {
	if a.User == "" {
		return a.URL
	}

	return a.User + " at " + a.URL
}
