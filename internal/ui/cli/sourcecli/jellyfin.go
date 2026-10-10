// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sourcecli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources/remote"
)

// JellyfinLogin is how a Jellyfin source logs in.
type JellyfinLogin struct {
	// User is the account name, unused with Quick Connect.
	User string
	// Poll is how often to check for approval, or 0 for a second.
	Poll time.Duration
	// Wait is how long to wait for approval, or 0 for five minutes.
	Wait time.Duration
	// QuickConnect signs in with a code the user approves in Jellyfin instead of a password.
	QuickConnect bool
}

// quickConnectPrompt shows the Quick Connect code to approve, then says gofi waits.
const quickConnectPrompt = "Enter this code in Jellyfin's Quick Connect to let gofi sign in:\n\n" +
	"  %s\n\nWaiting for approval...\n"

// ErrNoJellyfinUser is returned when a password login to Jellyfin has no user name.
var ErrNoJellyfinUser = errors.New(
	"a user name is needed (pass --user, or --quick-connect to approve gofi in Jellyfin)",
)

// AddJellyfin logs in to a Jellyfin server and adds it as a source through
// [remote.AddJellyfin]. A password is traded for an access token and dropped, and Quick Connect
// brings a token without one. Nothing is stored unless the server accepts the login. An address
// at plain http outside a private network gets a warning first.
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
//     [ErrNoJellyfinUser], [ErrNotApproved], a login failure such as
//     [jellyfin.ErrBadCredentials] or [jellyfin.ErrQuickConnectOff], or the failure.
func AddJellyfin(
	ctx context.Context, out io.Writer, sess *session.Session, name, rawURL string, login *JellyfinLogin,
	opts *Options,
) error {
	err := accounts.CheckName(name)
	if err != nil {
		return err //nolint:wrapcheck // accounts errors already say what failed.
	}

	if !login.QuickConnect && login.User == "" {
		return ErrNoJellyfinUser
	}

	err = warnPlain(out, rawURL)
	if err != nil {
		return err
	}

	store, err := opts.Secrets(ctx)
	if err != nil {
		return err
	}

	deviceID, err := remote.NewDeviceID()
	if err != nil {
		return err //nolint:wrapcheck // remote errors already say what failed.
	}

	signedIn, err := jellyfinLogin(ctx, out, rawURL, deviceID, login, opts)
	if err != nil {
		return fmt.Errorf("log in to %s: %w", name, err)
	}

	_, err = remote.AddJellyfin(ctx, sess.Store, store, name, &signedIn)
	if err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}

	return write(out, "Added %s (jellyfin %s).\n", name, signedIn.Server.Version)
}

// jellyfinLogin logs in with the password it asks for, or through Quick Connect, showing the
// code and waiting for its approval.
//
// Parameters:
//   - ctx: bounds the login.
//   - out: where the code is shown.
//   - rawURL: the server address.
//   - deviceID: the device the token is tied to.
//   - login: the user name, or a Quick Connect login.
//   - opts: the prompt and the HTTP client.
//
// Returns:
//   - remote.JellyfinLogin: the login.
//   - error: [ErrNotApproved], the prompt failure, or the login failure.
func jellyfinLogin(
	ctx context.Context, out io.Writer, rawURL, deviceID string, login *JellyfinLogin, opts *Options,
) (remote.JellyfinLogin, error) {
	if !login.QuickConnect {
		password, err := opts.Ask("Password for " + login.User + ": ")(ctx)
		if err != nil {
			return remote.JellyfinLogin{}, fmt.Errorf("ask for password: %w", err)
		}

		signedIn, err := remote.LoginJellyfin(ctx, rawURL, deviceID, login.User, password, opts.HTTP)
		if err != nil {
			return remote.JellyfinLogin{}, err //nolint:wrapcheck // The caller names the source.
		}

		return signedIn, nil
	}

	qc, err := remote.StartJellyfinQuickConnect(ctx, rawURL, deviceID, opts.HTTP)
	if err != nil {
		return remote.JellyfinLogin{}, err //nolint:wrapcheck // The caller names the source.
	}

	err = write(out, quickConnectPrompt, qc.Code())
	if err != nil {
		return remote.JellyfinLogin{}, err
	}

	waitCtx, cancel := context.WithTimeout(ctx, cmp.Or(login.Wait, defaultWait))
	defer cancel()

	signedIn, err := qc.Wait(waitCtx, cmp.Or(login.Poll, defaultPoll))
	if err != nil && ctx.Err() == nil && waitCtx.Err() != nil {
		return remote.JellyfinLogin{}, ErrNotApproved
	}

	return signedIn, err //nolint:wrapcheck // The caller names the source.
}
