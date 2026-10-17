// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/jellyfin"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/output"
)

// errNoJellyfinUser is returned when a password login to Jellyfin has no user name.
var errNoJellyfinUser = errors.New(
	"a user name is needed (pass --user, or --quick-connect to approve gofi in Jellyfin)",
)

// addJellyfin logs in to a Jellyfin server and adds it as a source through [jellyfin.Add]. A
// password is traded for an access token and dropped, and Quick Connect brings a token without
// one. Nothing is stored unless the server accepts the login. An address at plain http outside a
// private network gets a warning first.
//
// Parameters:
//   - ctx: bounds the login and the writes.
//   - out: where the code and the result are reported.
//   - sess: the session.
//   - name: the source name.
//   - rawURL: the server address.
//   - login: the user name, or a Quick Connect login.
//   - opts: the secrets store, the prompt and the HTTP client.
//
// Returns:
//   - error: [accounts.ErrBadName] or [accounts.ErrReservedName] before anything is asked,
//     errNoJellyfinUser, errNotApproved, a login failure such as [jellyfin.ErrBadCredentials] or
//     [jellyfin.ErrQuickConnectOff], or the failure.
func addJellyfin(
	ctx context.Context, out io.Writer, sess *session.Session, name, rawURL string, login *jellyfinLogin,
	opts *options,
) error {
	err := accounts.CheckName(name)
	if err != nil {
		return err //nolint:wrapcheck // accounts errors already say what failed.
	}

	if !login.QuickConnect && login.User == "" {
		return errNoJellyfinUser
	}

	err = warnPlain(out, rawURL)
	if err != nil {
		return err
	}

	store, err := opts.Secrets(ctx)
	if err != nil {
		return err
	}

	deviceID, err := accounts.NewDeviceID()
	if err != nil {
		return err //nolint:wrapcheck // accounts errors already say what failed.
	}

	signedIn, err := signInJellyfin(ctx, out, rawURL, deviceID, login, opts)
	if err != nil {
		return fmt.Errorf("log in to %s: %w", name, err)
	}

	_, err = jellyfin.Add(ctx, sess.Store, store, name, &signedIn)
	if err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}

	return output.Line(out, "Added %s (jellyfin %s).\n", name, signedIn.Info.Version)
}
