// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sourcecli

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
)

// AddSubsonic logs in to a Subsonic server and adds it as a source. The password is turned
// into a salted token and dropped. Nothing is stored unless the server accepts the login.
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

	store, err := opts.Secrets(ctx)
	if err != nil {
		return err
	}

	auth, err := subsonicAuth(ctx, login, opts.Ask)
	if err != nil {
		return err
	}

	client, err := subsonic.New(rawURL, auth, opts.HTTP)
	if err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}

	server, err := ping(ctx, client)
	if err != nil {
		return fmt.Errorf("log in to %s: %w", name, err)
	}

	acct := accounts.Account{
		Added: time.Time{}, Kind: KindSubsonic, Name: name, URL: rawURL, User: auth.User, Server: server.Type,
		Extra: nil, Fields: nil, ID: 0, InSearch: true,
	}

	_, err = accounts.Add(ctx, sess.Store, store, &acct, auth.Fields())
	if err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}

	return write(out, "Added %s (%s).\n", name, describe(&server))
}

// describe names the server software and version.
//
// Parameters:
//   - server: what the ping reported.
//
// Returns:
//   - string: such as "navidrome 0.53.3", or "Subsonic API 1.16.1" when the server does not say.
func describe(server *subsonic.Server) string {
	if server.Type == "" {
		return "Subsonic API " + server.API
	}

	if server.Version == "" {
		return server.Type
	}

	return server.Type + " " + server.Version
}

// ping checks a server within the API timeout.
//
// Parameters:
//   - ctx: the parent context.
//   - client: the server's client.
//
// Returns:
//   - subsonic.Server: what the server reports.
//   - error: the ping failure.
func ping(ctx context.Context, client *subsonic.Client) (subsonic.Server, error) {
	ctx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	server, err := client.Ping(ctx)
	if err != nil {
		return subsonic.Server{}, err //nolint:wrapcheck // The callers name the source.
	}

	return server, nil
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
