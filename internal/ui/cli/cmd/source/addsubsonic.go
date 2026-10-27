// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/output"
)

// subsonicLogin is how a Subsonic source logs in.
type subsonicLogin struct {
	// User is the account name, unused with an API key.
	User string
	// APIKey asks for an API key instead of a password.
	APIKey bool
}

// ErrNoUser is returned when a password login has no user name.
var ErrNoUser = errors.New("a user name is needed (pass --user, or --api-key to log in with a key)")

// addSubsonic signs in to a Subsonic server and adds it as a source through [accounts.Record].
// The password is turned into a salted token and dropped. Nothing is stored unless the server
// accepts the login. An address at plain http outside a private network gets a warning first.
//
// Parameters:
//   - ctx: bounds the prompts and the calls.
//   - out: where the warning and the result go.
//   - sess: the session with the store.
//   - name: the source's name.
//   - rawURL: the server's address.
//   - login: the user, or that an API key logs in.
//   - opts: the command's options.
//
// Returns:
//   - error: a name [accounts.CheckName] refuses, [ErrNoUser], a login failure such as
//     [subsonic.ErrBadCredentials], or the failure.
func addSubsonic(
	ctx context.Context, out io.Writer, sess *session.Session, name, rawURL string, login subsonicLogin,
	opts *options,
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

	method, in, err := subsonicInputs(ctx, rawURL, login, opts.Ask)
	if err != nil {
		return err
	}

	flow, err := subsonic.Kind{}.Begin(ctx, method, in, nil, nil, opts.HTTP)
	if err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}

	found, err := signin.Finish(ctx, flow)
	if err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}

	_, err = accounts.Record(ctx, sess.Store, store, accounts.KindSubsonic, name, &found)
	if err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}

	return output.Line(out, "Added %s (%s).\n", name, found.Summary)
}

// subsonicInputs asks for the password or the API key and returns the sign-in it makes.
//
// Parameters:
//   - ctx: bounds the prompt.
//   - rawURL: the server's address.
//   - login: the user, or that an API key logs in.
//   - ask: asks for a secret.
//
// Returns:
//   - string: the sign-in method, [subsonic.MethodPassword] or [subsonic.MethodAPIKey].
//   - *signin.Inputs: what the sign-in takes.
//   - error: the prompt's failure.
func subsonicInputs(
	ctx context.Context, rawURL string, login subsonicLogin, ask secrets.Asker,
) (string, *signin.Inputs, error) {
	if login.APIKey {
		key, err := ask("API key: ")(ctx)
		if err != nil {
			return "", nil, fmt.Errorf("ask for API key: %w", err)
		}

		return subsonic.MethodAPIKey, &signin.Inputs{
			Text:    map[string]string{signin.FieldURL: rawURL},
			Secrets: map[string]secrets.Secret{subsonic.FieldAPIKey: key},
		}, nil
	}

	password, err := ask("Password for " + login.User + ": ")(ctx)
	if err != nil {
		return "", nil, fmt.Errorf("ask for password: %w", err)
	}

	return subsonic.MethodPassword, &signin.Inputs{
		Text:    map[string]string{signin.FieldURL: rawURL, signin.FieldUser: login.User},
		Secrets: map[string]secrets.Secret{signin.FieldPassword: password},
	}, nil
}
