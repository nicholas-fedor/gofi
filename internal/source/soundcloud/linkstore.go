// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"context"
	"fmt"
	"net/http"
	"net/url"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	soundcloudkind "github.com/nicholas-fedor/gofi/internal/source/kinds/soundcloud"
)

// StartAgain starts a new sign-in for an account whose sign-in SoundCloud no longer accepts. It
// uses the app the account keeps. It listens on the loopback address of the redirect address the
// account signed in with.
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
	id, err := creds.Get(ctx, secrets.Item(acct.ID, signin.FieldClientID))
	if err != nil {
		return nil, fmt.Errorf("read the app of %s: %w", acct.Name, err)
	}

	secret, err := creds.Get(ctx, secrets.Item(acct.ID, signin.FieldClientSecret))
	if err != nil {
		return nil, fmt.Errorf("read the app of %s: %w", acct.Name, err)
	}

	listen := soundcloudkind.ListenAddress

	redirect, parseErr := url.Parse(redirectOf(acct))
	if parseErr == nil && redirect.Host != "" {
		listen = redirect.Host
	}

	return StartAt(ctx, client, base, id, secret, listen)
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
		signin.FieldClientID: l.id, signin.FieldClientSecret: l.secret,
		signin.FieldRefreshToken: refresh,
	}, l.User(), nil
}

// forget drops the refresh token, which the secrets store keeps once a source keeps the sign-in.
func (l *Link) forget() {
	l.keeper.Drop()
}
