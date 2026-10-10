// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sourcecli

import (
	"context"
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources/remote"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
)

// AddSubsonic logs in to a Subsonic server and adds it as a source through [remote.AddSubsonic].
// The password is turned into a salted token and dropped. Nothing is stored unless the server
// accepts the login. An address at plain http outside a private network gets a warning first.
//
// Parameters:
//   - ctx: bounds the login and the writes.
//   - out: where the result is reported.
//   - sess: the session.
//   - name: the source name.
//   - rawURL: the server address.
//   - login: the user name, or an API key login.
//   - opts: the secrets store, the prompt and the HTTP client.
//
// Returns:
//   - error: [accounts.ErrBadName] or [accounts.ErrReservedName] before anything is asked,
//     [ErrNoUser], a login failure such as [subsonic.ErrBadCredentials], or the failure.
func AddSubsonic(
	ctx context.Context, out io.Writer, sess *session.Session, name, rawURL string, login SubsonicLogin,
	opts *Options,
) error {
	err := accounts.CheckName(name)
	if err != nil {
		return err //nolint:wrapcheck // accounts errors already say what failed.
	}

	if !login.APIKey && login.User == "" {
		return ErrNoUser
	}

	err = warnPlain(out, rawURL)
	if err != nil {
		return err
	}

	store, err := opts.Secrets(ctx)
	if err != nil {
		return err
	}

	auth, err := subsonicAuth(ctx, login, opts.Ask)
	if err != nil {
		return err
	}

	_, added, err := remote.AddSubsonic(ctx, sess.Store, store, name, rawURL, auth, opts.HTTP)
	if err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}

	return write(out, "Added %s (%s).\n", name, remote.DescribeSubsonic(&added.Server))
}

// subsonicAuth asks for the password or API key and builds the credentials.
//
// Parameters:
//   - ctx: bounds the question.
//   - login: the user name, or an API key login.
//   - ask: asks the question.
//
// Returns:
//   - subsonic.Auth: the credentials.
//   - error: the prompt failure.
func subsonicAuth(ctx context.Context, login SubsonicLogin, ask secrets.Asker) (subsonic.Auth, error) {
	if login.APIKey {
		key, err := ask("API key: ")(ctx)
		if err != nil {
			return subsonic.Auth{}, fmt.Errorf("ask for API key: %w", err)
		}

		return subsonic.APIKeyAuth(key), nil
	}

	password, err := ask("Password for " + login.User + ": ")(ctx)
	if err != nil {
		return subsonic.Auth{}, fmt.Errorf("ask for password: %w", err)
	}

	auth, err := subsonic.TokenAuth(login.User, password)
	if err != nil {
		return subsonic.Auth{}, fmt.Errorf("log in: %w", err)
	}

	return auth, nil
}
