// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Edit is what a Subsonic source has after an edit.
type Edit struct {
	// Password is the new password, which becomes a new salted token, or the zero Secret to keep
	// the stored credentials.
	Password secrets.Secret
	// URL is the server address.
	URL string
	// User is the account name, or "" for a source that logs in with an API key.
	User string
}

var (
	// ErrNoUser is returned for a new Subsonic password with no user name.
	ErrNoUser = errors.New("a user name is needed with a password")
	// ErrKeyHasNoUser is returned for a user name given to a Subsonic source that logs in with an
	// API key, which sends no user.
	ErrKeyHasNoUser = errors.New("a source that logs in with an API key has no user name (give a password)")
)

// Update edits a Subsonic source in place, keeping its ID, its name and its songs in the
// queue. A new password becomes a salted token, as an add makes it, and replaces the stored
// credentials. With no password, the stored token or API key logs in at the new address as the
// new user. Nothing is stored unless the server accepts the login, and an edit that changes
// nothing sends nothing.
//
// Parameters:
//   - ctx: bounds the login and the writes.
//   - db: the database.
//   - creds: the secrets store.
//   - acct: the source's account.
//   - edit: the address, the user and the password after the edit.
//   - client: the HTTP client.
//
// Returns:
//   - accounts.Account: the account as stored.
//   - error: [accounts.ErrBadURL], [ErrNoUser], [ErrKeyHasNoUser], a [LogIn]
//     failure such as [ErrBadCredentials], [accounts.ErrNoAccount], or the secrets or
//     database failure.
func Update(
	ctx context.Context, db *store.Store, creds secrets.Store, acct *accounts.Account, edit *Edit,
	client *http.Client,
) (accounts.Account, error) {
	rawURL, err := accounts.CheckURL(edit.URL)
	if err != nil {
		return accounts.Account{}, err //nolint:wrapcheck // accounts errors already say what failed.
	}

	if !edit.Password.Empty() {
		if edit.User == "" {
			return accounts.Account{}, ErrNoUser
		}

		auth, authErr := TokenAuth(edit.User, edit.Password)
		if authErr != nil {
			return accounts.Account{}, fmt.Errorf("log in: %w", authErr)
		}

		_, err = LogIn(ctx, rawURL, auth, client)
		if err != nil {
			return accounts.Account{}, err
		}

		again := *acct

		again.URL, again.User = rawURL, auth.User

		//nolint:wrapcheck // accounts errors say what failed.
		return accounts.Relink(ctx, db, creds, &again, auth.Fields())
	}

	if rawURL == acct.URL && edit.User == acct.User {
		return *acct, nil
	}

	auth, err := storedAuth(ctx, creds, acct, edit.User)
	if err != nil {
		return accounts.Account{}, err
	}

	_, err = LogIn(ctx, rawURL, auth, client)
	if err != nil {
		return accounts.Account{}, err
	}

	return accounts.Update(ctx, db, acct, rawURL, edit.User) //nolint:wrapcheck // accounts errors say what failed.
}

// storedAuth rebuilds a Subsonic source's stored credentials for the user it logs in as
// after an edit.
//
// Parameters:
//   - ctx: bounds the reads.
//   - creds: the secrets store.
//   - acct: the source's account.
//   - user: the user after the edit.
//
// Returns:
//   - Auth: the stored salted token for user, or the stored API key.
//   - error: [ErrKeyHasNoUser] for a user with an API key, [ErrNoCredentials], or the
//     secrets failure.
func storedAuth(
	ctx context.Context, creds secrets.Store, acct *accounts.Account, user string,
) (Auth, error) {
	fields, err := accounts.Credentials(ctx, creds, acct)
	if err != nil {
		return Auth{}, err //nolint:wrapcheck // accounts errors already say what failed.
	}

	auth, err := AuthFromFields(user, fields)
	if err != nil {
		return Auth{}, fmt.Errorf("%s: %w", acct.Name, err)
	}

	if !auth.APIKey.Empty() && user != "" {
		return Auth{}, ErrKeyHasNoUser
	}

	return auth, nil
}
