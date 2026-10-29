// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/nicholas-fedor/gofi/internal/oauth"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	soundcloudkind "github.com/nicholas-fedor/gofi/internal/source/kinds/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud/auth"
)

// fields are the account's credential fields.
var fields = []string{soundcloudkind.FieldClientID, soundcloudkind.FieldClientSecret, soundcloudkind.FieldRefreshToken}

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
//   - error: [secrets.ErrUnavailable] for a nil store, or the credential read's failure. The
//     read's failure matches [source.ErrSignIn] when signing in again fixes it, as for a missing
//     credential.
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
	app := auth.NewClient(
		client, endpoints, values[soundcloudkind.FieldClientID], values[soundcloudkind.FieldClientSecret],
		redirectOf(acct),
	)
	keeper := oauth.StoreKeeper{Creds: creds, Item: secrets.Item(acct.ID, soundcloudkind.FieldRefreshToken)}
	token := oauth.Token{
		Expires: time.Time{}, Access: secrets.Secret{}, Refresh: values[soundcloudkind.FieldRefreshToken],
	}

	return newSource(client, oauth.NewSession(app, keeper, &token), api, acct.Key())
}

// redirectOf returns the redirect address an account signed in with.
//
// Parameters:
//   - acct: the account.
//
// Returns:
//   - string: the address the account records, or [soundcloudkind.RedirectURI].
func redirectOf(acct *accounts.Account) string {
	if redirect := acct.Extra[soundcloudkind.ExtraRedirect]; redirect != "" {
		return redirect
	}

	return soundcloudkind.RedirectURI
}
