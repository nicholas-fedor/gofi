// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sourcecli

import (
	"cmp"
	"context"
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources/remote"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
)

// editSubsonic changes a Subsonic server's address, user or password through
// [subsonic.Update].
//
// Parameters:
//   - ctx: bounds the login and the writes.
//   - out: where the plain http warning goes.
//   - sess: the session.
//   - acct: the source.
//   - edit: what changes.
//   - opts: the secrets store, the prompt and the HTTP client.
//
// Returns:
//   - string: the address and user, or "" when only the name changes.
//   - error: the prompt, login, database or secrets failure.
func editSubsonic(
	ctx context.Context, out io.Writer, sess *session.Session, acct *accounts.Account, edit *Edit, opts *Options,
) (string, error) {
	if edit.URL == "" && edit.User == "" && !edit.Password {
		return "", nil
	}

	change := subsonic.Edit{
		URL: cmp.Or(edit.URL, acct.URL), User: cmp.Or(edit.User, acct.User), Password: secrets.Secret{},
	}

	err := warnPlain(out, change.URL)
	if err != nil {
		return "", err
	}

	store, err := opts.Secrets(ctx)
	if err != nil {
		return "", err
	}

	if edit.Password {
		change.Password, err = opts.Ask("Password for " + change.User + ": ")(ctx)
		if err != nil {
			return "", fmt.Errorf("ask for password: %w", err)
		}
	}

	updated, err := subsonic.Update(ctx, sess.Store, store, acct, &change, opts.HTTP)
	if err != nil {
		return "", err //nolint:wrapcheck // The caller names the source.
	}

	return serverSummary(&updated), nil
}

// editJellyfin changes a Jellyfin server's address, keeping its token, or signs in to it again
// with a password or Quick Connect, through [remote.UpdateJellyfin]. A new sign-in keeps the
// device the server knows gofi by.
//
// Parameters:
//   - ctx: bounds the sign-in and the writes.
//   - out: where the Quick Connect code and the plain http warning go.
//   - sess: the session.
//   - acct: the source.
//   - edit: what changes.
//   - opts: the secrets store, the prompt and the HTTP client.
//
// Returns:
//   - string: the address and user, or "" when only the name changes.
//   - error: [ErrNotApproved], the prompt, sign-in, database or secrets failure.
func editJellyfin(
	ctx context.Context, out io.Writer, sess *session.Session, acct *accounts.Account, edit *Edit, opts *Options,
) (string, error) {
	if edit.URL == "" && !edit.Password && !edit.QuickConnect {
		return "", nil
	}

	change := remote.JellyfinEdit{Login: nil, URL: cmp.Or(edit.URL, acct.URL)}

	err := warnPlain(out, change.URL)
	if err != nil {
		return "", err
	}

	store, err := opts.Secrets(ctx)
	if err != nil {
		return "", err
	}

	if edit.Password || edit.QuickConnect {
		change.Login, err = signInJellyfin(ctx, out, acct, change.URL, edit, opts)
		if err != nil {
			return "", err
		}
	}

	updated, err := remote.UpdateJellyfin(ctx, sess.Store, store, acct, &change, opts.HTTP)
	if err != nil {
		return "", err //nolint:wrapcheck // The caller names the source.
	}

	return serverSummary(&updated), nil
}

// signInJellyfin signs in to a Jellyfin server again, with the password it asks for or through
// Quick Connect, keeping the device the server knows gofi by.
//
// Parameters:
//   - ctx: bounds the sign-in.
//   - out: where the Quick Connect code goes.
//   - acct: the source.
//   - rawURL: the address to sign in at.
//   - edit: the user, the way to sign in and the timing.
//   - opts: the prompt and the HTTP client.
//
// Returns:
//   - *remote.JellyfinLogin: the sign-in.
//   - error: [ErrNotApproved], or the prompt or sign-in failure.
func signInJellyfin(
	ctx context.Context, out io.Writer, acct *accounts.Account, rawURL string, edit *Edit, opts *Options,
) (*remote.JellyfinLogin, error) {
	deviceID, err := remote.JellyfinDevice(acct)
	if err != nil {
		return nil, err //nolint:wrapcheck // remote errors already say what failed.
	}

	login := JellyfinLogin{
		User: cmp.Or(edit.User, acct.User), Poll: edit.Poll, Wait: edit.Wait, QuickConnect: edit.QuickConnect,
	}

	signedIn, err := jellyfinLogin(ctx, out, rawURL, deviceID, &login, opts)
	if err != nil {
		return nil, fmt.Errorf("log in: %w", err)
	}

	return &signedIn, nil
}

// serverSummary describes a server as source edit reports it.
//
// Parameters:
//   - acct: the server's account.
//
// Returns:
//   - string: such as nick at https://music.example, or the address alone with no user.
func serverSummary(acct *accounts.Account) string {
	if acct.User == "" {
		return acct.URL
	}

	return acct.User + " at " + acct.URL
}
