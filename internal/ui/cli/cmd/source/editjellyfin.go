// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"cmp"
	"context"
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/jellyfin"
)

// editJellyfin changes a Jellyfin server's address, keeping its token, or signs in to it again
// with a password or Quick Connect, through [jellyfin.Update]. A new sign-in keeps the device the
// server knows gofi by.
//
// Parameters:
//   - ctx: bounds the sign-in and the writes.
//   - out: where the Quick Connect code and the plain http warning go.
//   - sess: the session.
//   - acct: the source.
//   - change: what changes.
//   - opts: the secrets store, the prompt and the HTTP client.
//
// Returns:
//   - string: the address and user, or "" when only the name changes.
//   - error: errNotApproved, the prompt, sign-in, database or secrets failure.
func editJellyfin(
	ctx context.Context, out io.Writer, sess *session.Session, acct *accounts.Account, change *edit, opts *options,
) (string, error) {
	if change.URL == "" && !change.Password && !change.QuickConnect {
		return "", nil
	}

	server := jellyfin.Edit{Login: nil, URL: cmp.Or(change.URL, acct.URL)}

	err := warnPlain(out, server.URL)
	if err != nil {
		return "", err
	}

	store, err := opts.Secrets(ctx)
	if err != nil {
		return "", err
	}

	if change.Password || change.QuickConnect {
		server.Login, err = signInJellyfinAgain(ctx, out, acct, server.URL, change, opts)
		if err != nil {
			return "", err
		}
	}

	updated, err := jellyfin.Update(ctx, sess.Store, store, acct, &server, opts.HTTP)
	if err != nil {
		return "", err //nolint:wrapcheck // The caller names the source.
	}

	return serverSummary(&updated), nil
}

// signInJellyfinAgain signs in to a Jellyfin server again, with the password it asks for or
// through Quick Connect, keeping the device the server knows gofi by.
//
// Parameters:
//   - ctx: bounds the sign-in.
//   - out: where the Quick Connect code goes.
//   - acct: the source.
//   - rawURL: the address to sign in at.
//   - change: the user, the way to sign in and the timing.
//   - opts: the prompt and the HTTP client.
//
// Returns:
//   - *jellyfin.Login: the sign-in.
//   - error: errNotApproved, or the prompt or sign-in failure.
func signInJellyfinAgain(
	ctx context.Context, out io.Writer, acct *accounts.Account, rawURL string, change *edit, opts *options,
) (*jellyfin.Login, error) {
	deviceID, err := jellyfin.Device(acct)
	if err != nil {
		return nil, err //nolint:wrapcheck // jellyfin errors already say what failed.
	}

	login := jellyfinLogin{
		User: cmp.Or(change.User, acct.User), Poll: change.Poll, Wait: change.Wait, QuickConnect: change.QuickConnect,
	}

	signedIn, err := signInJellyfin(ctx, out, rawURL, deviceID, &login, opts)
	if err != nil {
		return nil, fmt.Errorf("log in: %w", err)
	}

	return &signedIn, nil
}
