// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"context"
	"fmt"
	"net/http"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Edit is what a Jellyfin source has after an edit.
type Edit struct {
	// Login is a new sign-in, by password or Quick Connect, whose token replaces the stored one,
	// or nil to keep the token. A sign-in carries the address it signed in at, so URL is unused
	// with one.
	Login *Login
	// URL is the server address, for an edit that keeps the token.
	URL string
}

// Update edits a Jellyfin source in place, keeping its ID, its name and its songs in the
// queue. A new sign-in replaces the stored token, as [Relink] stores it. With none, the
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
func Update(
	ctx context.Context, db *store.Store, creds secrets.Store, acct *accounts.Account, edit *Edit,
	client *http.Client,
) (accounts.Account, error) {
	if edit.Login != nil {
		return Relink(ctx, db, creds, acct, edit.Login)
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

	fields, err := accounts.Credentials(ctx, creds, &moved)
	if err != nil {
		return accounts.Account{}, err //nolint:wrapcheck // accounts errors already say what failed.
	}

	// The server is only checked, never played from, so the formats it sends do not matter.
	server, err := newServer(&moved, fields, client, streamContainers)
	if err != nil {
		return accounts.Account{}, fmt.Errorf("%s: %w", acct.Name, err)
	}

	_, err = server.Describe(ctx)
	if err != nil {
		return accounts.Account{}, fmt.Errorf("log in: %w", err)
	}

	return accounts.Update(ctx, db, acct, rawURL, acct.User) //nolint:wrapcheck // accounts errors say what failed.
}

// Device returns the device a Jellyfin source's tokens are tied to, so a new sign-in
// keeps one device on the server rather than adding another.
//
// Parameters:
//   - acct: the source's account.
//
// Returns:
//   - string: the stored device ID, or a new one when the account records none.
//   - error: the random source failure.
func Device(acct *accounts.Account) (string, error) {
	if device := acct.Extra[ExtraDevice]; device != "" {
		return device, nil
	}

	return accounts.NewDeviceID() //nolint:wrapcheck // accounts errors already say what failed.
}
