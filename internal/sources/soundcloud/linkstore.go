// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"context"
	"fmt"
	"net/http"
	"net/url"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// StartAgain starts a new sign-in with the app an account keeps, listening on the loopback
// address of the redirect address the account signed in with, for an account whose sign-in
// SoundCloud no longer accepts.
//
// Parameters:
//   - ctx: bounds the reads and binding the address.
//   - client: the HTTP client.
//   - base: the base URL of a server with SoundCloud's paths, such as the end-to-end tests'
//     fake, or "" for SoundCloud.
//   - creds: the secrets store with the account's app.
//   - acct: the account.
//
// Returns:
//   - *Link: the sign-in, which the caller closes.
//   - error: [secrets.ErrNotFound] for an app the store does not hold, or as [StartAt] returns.
func StartAgain(
	ctx context.Context, client *http.Client, base string, creds secrets.Store, acct *accounts.Account,
) (*Link, error) {
	id, err := creds.Get(ctx, secrets.Item(acct.ID, FieldClientID))
	if err != nil {
		return nil, fmt.Errorf("read the app of %s: %w", acct.Name, err)
	}

	secret, err := creds.Get(ctx, secrets.Item(acct.ID, FieldClientSecret))
	if err != nil {
		return nil, fmt.Errorf("read the app of %s: %w", acct.Name, err)
	}

	listen := ListenAddress

	redirect, parseErr := url.Parse(redirectOf(acct))
	if parseErr == nil && redirect.Host != "" {
		listen = redirect.Host
	}

	return StartAt(ctx, client, base, id, secret, listen)
}

// Add records a SoundCloud source of the approved account. The client ID, the client secret and
// the refresh token go to the secrets store, one item each, the username is the account's user,
// the redirect address is a detail, and the link forgets the refresh token after.
//
// Parameters:
//   - ctx: bounds the writes.
//   - db: the database.
//   - creds: the secrets store.
//   - name: the source name.
//
// Returns:
//   - accounts.Account: the account.
//   - error: [ErrNotApproved], or as [accounts.Add] returns.
func (l *Link) Add(ctx context.Context, db *store.Store, creds secrets.Store, name string) (accounts.Account, error) {
	values, user, err := l.credentials(ctx)
	if err != nil {
		return accounts.Account{}, err
	}

	acct := newAccount(name, user, l.Redirect())

	added, err := accounts.Add(ctx, db, creds, &acct, values)
	if err != nil {
		return accounts.Account{}, err //nolint:wrapcheck // accounts errors say what failed.
	}

	l.forget(ctx)

	return added, nil
}

// Relink stores the approved account's new sign-in for a SoundCloud source that exists, keeping
// its ID, its name and its songs in the queue, with the username as its user and the redirect
// address the sign-in used. The link forgets the refresh token after.
//
// Parameters:
//   - ctx: bounds the writes.
//   - db: the database.
//   - creds: the secrets store.
//   - acct: the source.
//
// Returns:
//   - accounts.Account: the account as stored.
//   - error: [ErrNotApproved], or as [accounts.Relink] returns.
func (l *Link) Relink(
	ctx context.Context, db *store.Store, creds secrets.Store, acct *accounts.Account,
) (accounts.Account, error) {
	values, user, err := l.credentials(ctx)
	if err != nil {
		return accounts.Account{}, err
	}

	relinked := *acct

	relinked.URL, relinked.User = Home, user
	relinked.Extra = map[string]string{ExtraRedirect: l.Redirect()}

	stored, err := accounts.Relink(ctx, db, creds, &relinked, values)
	if err != nil {
		return accounts.Account{}, err //nolint:wrapcheck // accounts errors say what failed.
	}

	l.forget(ctx)

	return stored, nil
}

// credentials returns the approved sign-in's credentials.
//
// Parameters:
//   - ctx: bounds reading the refresh token from memory.
//
// Returns:
//   - map[string]secrets.Secret: the client ID, the client secret and the refresh token.
//   - string: the username.
//   - error: [ErrNotApproved] before approval.
func (l *Link) credentials(ctx context.Context) (map[string]secrets.Secret, string, error) {
	refresh, _ := l.keeper.Stored(ctx) //nolint:errcheck // Memory always answers.
	if !l.done() || refresh.Empty() {
		return nil, "", ErrNotApproved
	}

	return map[string]secrets.Secret{
		FieldClientID: l.id, FieldClientSecret: l.secret, FieldRefreshToken: refresh,
	}, l.User(), nil
}

// forget drops the refresh token, which the secrets store keeps from now on.
//
// Parameters:
//   - ctx: bounds the write to memory.
func (l *Link) forget(ctx context.Context) {
	_ = l.keeper.Keep(ctx, secrets.Secret{}) //nolint:errcheck // Memory takes it.
}
