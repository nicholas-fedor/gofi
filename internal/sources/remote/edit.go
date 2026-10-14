// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// SubsonicEdit is what a Subsonic source has after an edit.
type SubsonicEdit struct {
	// Password is the new password, which becomes a new salted token, or the zero Secret to keep
	// the stored credentials.
	Password secrets.Secret
	// URL is the server address.
	URL string
	// User is the account name, or "" for a source that logs in with an API key.
	User string
}

// JellyfinEdit is what a Jellyfin source has after an edit.
type JellyfinEdit struct {
	// Login is a new sign-in, by password or Quick Connect, whose token replaces the stored one,
	// or nil to keep the token. A sign-in carries the address it signed in at, so URL is unused
	// with one.
	Login *JellyfinLogin
	// URL is the server address, for an edit that keeps the token.
	URL string
}

var (
	// ErrNoSubsonicUser is returned for a new Subsonic password with no user name.
	ErrNoSubsonicUser = errors.New("a user name is needed with a password")
	// ErrKeyHasNoUser is returned for a user name given to a Subsonic source that logs in with an
	// API key, which sends no user.
	ErrKeyHasNoUser = errors.New("a source that logs in with an API key has no user name (give a password)")
)

// UpdateSubsonic edits a Subsonic source in place, keeping its ID, its name and its songs in the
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
//   - error: [accounts.ErrBadURL], [ErrNoSubsonicUser], [ErrKeyHasNoUser], a [LoginSubsonic]
//     failure such as [subsonic.ErrBadCredentials], [accounts.ErrNoAccount], or the secrets or
//     database failure.
func UpdateSubsonic(
	ctx context.Context, db *store.Store, creds secrets.Store, acct *accounts.Account, edit *SubsonicEdit,
	client *http.Client,
) (accounts.Account, error) {
	rawURL, err := accounts.CheckURL(edit.URL)
	if err != nil {
		return accounts.Account{}, err //nolint:wrapcheck // accounts errors already say what failed.
	}

	if !edit.Password.Empty() {
		if edit.User == "" {
			return accounts.Account{}, ErrNoSubsonicUser
		}

		auth, authErr := subsonic.TokenAuth(edit.User, edit.Password)
		if authErr != nil {
			return accounts.Account{}, fmt.Errorf("log in: %w", authErr)
		}

		return RelinkSubsonic(ctx, db, creds, acct, rawURL, auth, client)
	}

	if rawURL == acct.URL && edit.User == acct.User {
		return *acct, nil
	}

	auth, err := storedSubsonicAuth(ctx, creds, acct, edit.User)
	if err != nil {
		return accounts.Account{}, err
	}

	_, err = LoginSubsonic(ctx, rawURL, auth, client)
	if err != nil {
		return accounts.Account{}, err
	}

	return accounts.Update(ctx, db, acct, rawURL, edit.User) //nolint:wrapcheck // accounts errors say what failed.
}

// UpdateJellyfin edits a Jellyfin source in place, keeping its ID, its name and its songs in the
// queue. A new sign-in replaces the stored token, as [RelinkJellyfin] stores it. With none, the
// stored token checks the server at the new address before it is recorded. An edit that
// changes nothing sends nothing.
//
// Parameters:
//   - ctx: bounds the check and the writes.
//   - db: the database.
//   - creds: the secrets store.
//   - acct: the source's account.
//   - edit: the new sign-in, or the address after the edit.
//   - client: the HTTP client.
//
// Returns:
//   - accounts.Account: the account as stored.
//   - error: [accounts.ErrBadURL], the check's failure, such as a token the server at the new
//     address refuses, [accounts.ErrNoAccount], or the secrets or database failure.
func UpdateJellyfin(
	ctx context.Context, db *store.Store, creds secrets.Store, acct *accounts.Account, edit *JellyfinEdit,
	client *http.Client,
) (accounts.Account, error) {
	if edit.Login != nil {
		return RelinkJellyfin(ctx, db, creds, acct, edit.Login)
	}

	rawURL, err := accounts.CheckURL(edit.URL)
	if err != nil {
		return accounts.Account{}, err //nolint:wrapcheck // accounts errors already say what failed.
	}

	if rawURL == acct.URL {
		return *acct, nil
	}

	moved := *acct

	moved.URL = rawURL

	server, err := Connect(ctx, creds, &moved, client)
	if err != nil {
		return accounts.Account{}, fmt.Errorf("%s: %w", acct.Name, err)
	}

	_, err = server.Describe(ctx)
	if err != nil {
		return accounts.Account{}, fmt.Errorf("log in: %w", err)
	}

	return accounts.Update(ctx, db, acct, rawURL, acct.User) //nolint:wrapcheck // accounts errors say what failed.
}

// JellyfinDevice returns the device a Jellyfin source's tokens are tied to, so a new sign-in
// keeps one device on the server rather than adding another.
//
// Parameters:
//   - acct: the source's account.
//
// Returns:
//   - string: the stored device ID, or a new one when the account records none.
//   - error: the random source failure.
func JellyfinDevice(acct *accounts.Account) (string, error) {
	if device := acct.Extra[ExtraJellyfinDevice]; device != "" {
		return device, nil
	}

	return NewDeviceID()
}

// storedSubsonicAuth rebuilds a Subsonic source's stored credentials for the user it logs in as
// after an edit.
//
// Parameters:
//   - ctx: bounds the reads.
//   - creds: the secrets store.
//   - acct: the source's account.
//   - user: the user after the edit.
//
// Returns:
//   - subsonic.Auth: the stored salted token for user, or the stored API key.
//   - error: [ErrKeyHasNoUser] for a user with an API key, [subsonic.ErrNoCredentials], or the
//     secrets failure.
func storedSubsonicAuth(
	ctx context.Context, creds secrets.Store, acct *accounts.Account, user string,
) (subsonic.Auth, error) {
	fields, err := accounts.Credentials(ctx, creds, acct)
	if err != nil {
		return subsonic.Auth{}, err //nolint:wrapcheck // accounts errors already say what failed.
	}

	auth, err := subsonic.AuthFromFields(user, fields)
	if err != nil {
		return subsonic.Auth{}, fmt.Errorf("%s: %w", acct.Name, err)
	}

	if !auth.APIKey.Empty() && user != "" {
		return subsonic.Auth{}, ErrKeyHasNoUser
	}

	return auth, nil
}
