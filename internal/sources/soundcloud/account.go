// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud/oauth"
)

// storeKeeper keeps an account's refresh token in the secrets store, in its one item.
type storeKeeper struct {
	// creds is the secrets store.
	creds secrets.Store
	// item is the refresh token's item.
	item string
}

// The account's credential fields, which the secrets store keeps, one item each, and its details.
const (
	// FieldClientID holds the app's client ID.
	FieldClientID = "client-id"
	// FieldClientSecret holds the app's client secret.
	FieldClientSecret = "client-secret"
	// FieldRefreshToken holds the account's refresh token, which every renewal replaces.
	FieldRefreshToken = "refresh-token"
	// ExtraRedirect is the detail that records the redirect address the account signed in with,
	// which every grant sends again.
	ExtraRedirect = "redirect"
	// Home is the address the account records, as the card shows it.
	Home = "https://soundcloud.com"
	// Name is the name a source gets when the user names none.
	Name = "SoundCloud"
)

// fields are the account's credential fields.
var fields = []string{FieldClientID, FieldClientSecret, FieldRefreshToken}

// The keeper stores the session's refresh tokens.
var _ oauth.Keeper = storeKeeper{creds: nil, item: ""}

// Connect returns the source of a SoundCloud account, keyed by its [accounts.Account.Key], from its
// stored credentials. It sends no request: the first call renews the access token.
//
// Parameters:
//   - ctx: bounds the credential reads.
//   - creds: the secrets store, which also keeps the refresh tokens renewals give.
//   - acct: the SoundCloud account.
//   - client: the HTTP client, usually [httpx.NewClient].
//   - base: the base URL of a server with SoundCloud's paths, such as the end-to-end tests'
//     fake, or "" for SoundCloud.
//
// Returns:
//   - *Source: the source.
//   - error: [secrets.ErrUnavailable] for a nil store, or the credential read's failure, which
//     matches [sources.ErrSignIn] when signing in again fixes it, such as a missing credential.
func Connect(
	ctx context.Context, creds secrets.Store, acct *accounts.Account, client *http.Client, base string,
) (*Source, error) {
	if creds == nil {
		return nil, fmt.Errorf("connect %s: read the SoundCloud sign-in: %w", acct.Name, secrets.ErrUnavailable)
	}

	values := make(map[string]secrets.Secret, len(fields))

	for _, field := range fields {
		value, err := creds.Get(ctx, secrets.Item(acct.ID, field))
		if err != nil {
			return nil, signedOut(fmt.Errorf("connect %s: read the SoundCloud sign-in: %s: %w", acct.Name, field, err))
		}

		values[field] = value
	}

	endpoints, api := addresses(base)
	app := oauth.NewClient(client, endpoints, values[FieldClientID], values[FieldClientSecret], redirectOf(acct))
	keeper := storeKeeper{creds: creds, item: secrets.Item(acct.ID, FieldRefreshToken)}
	token := oauth.Token{Expires: time.Time{}, Access: secrets.Secret{}, Refresh: values[FieldRefreshToken]}

	return newSource(client, app.Session(keeper, token), api, acct.Key())
}

// Keep stores the refresh token that replaced the one a renewal spent.
//
// Parameters:
//   - ctx: bounds the write.
//   - refresh: the new refresh token.
//
// Returns:
//   - error: the store's failure.
func (k storeKeeper) Keep(ctx context.Context, refresh secrets.Secret) error {
	return k.creds.Set(ctx, k.item, refresh) //nolint:wrapcheck // The session says what failed.
}

// Stored returns the refresh token the store holds now.
//
// Parameters:
//   - ctx: bounds the read.
//
// Returns:
//   - secrets.Secret: the token.
//   - error: the store's failure.
func (k storeKeeper) Stored(ctx context.Context) (secrets.Secret, error) {
	return k.creds.Get(ctx, k.item) //nolint:wrapcheck // The session says what failed.
}

// newAccount returns a SoundCloud account, in search, signed in as user through redirect.
//
// Parameters:
//   - name: the source name.
//   - user: the account's username.
//   - redirect: the redirect address the sign-in used.
//
// Returns:
//   - accounts.Account: the account, for [accounts.Add] to fill in.
func newAccount(name, user, redirect string) accounts.Account {
	return accounts.Account{
		Added: time.Time{}, Kind: accounts.KindSoundCloud, Name: name, URL: Home, User: user, Server: "",
		Extra: map[string]string{ExtraRedirect: redirect}, Fields: nil, ID: 0, InSearch: true,
	}
}

// redirectOf returns the redirect address an account signed in with.
//
// Parameters:
//   - acct: the account.
//
// Returns:
//   - string: the address the account records, or [RedirectURI].
func redirectOf(acct *accounts.Account) string {
	if redirect := acct.Extra[ExtraRedirect]; redirect != "" {
		return redirect
	}

	return RedirectURI
}
