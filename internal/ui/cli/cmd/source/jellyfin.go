// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"time"

	"github.com/nicholas-fedor/gofi/internal/sources/jellyfin"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/output"
)

// jellyfinLogin is how source add jellyfin and source edit sign in to a Jellyfin server.
type jellyfinLogin struct {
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

// signInJellyfin logs in with the password it asks for, or through Quick Connect, showing the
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
//   - jellyfin.Login: the login.
//   - error: errNotApproved, the prompt failure, or the login failure.
func signInJellyfin(
	ctx context.Context, out io.Writer, rawURL, deviceID string, login *jellyfinLogin, opts *options,
) (jellyfin.Login, error) {
	if !login.QuickConnect {
		password, err := opts.Ask("Password for " + login.User + ": ")(ctx)
		if err != nil {
			return jellyfin.Login{}, fmt.Errorf("ask for password: %w", err)
		}

		signedIn, err := jellyfin.LogIn(ctx, rawURL, deviceID, login.User, password, opts.HTTP)
		if err != nil {
			return jellyfin.Login{}, err //nolint:wrapcheck // The caller names the source.
		}

		return signedIn, nil
	}

	qc, err := jellyfin.StartQuickConnect(ctx, rawURL, deviceID, opts.HTTP)
	if err != nil {
		return jellyfin.Login{}, err //nolint:wrapcheck // The caller names the source.
	}

	err = output.Line(out, quickConnectPrompt, qc.Code())
	if err != nil {
		return jellyfin.Login{}, err
	}

	waitCtx, cancel := context.WithTimeout(ctx, cmp.Or(login.Wait, defaultWait))
	defer cancel()

	signedIn, err := qc.Wait(waitCtx, cmp.Or(login.Poll, defaultPoll))
	if err != nil && ctx.Err() == nil && waitCtx.Err() != nil {
		return jellyfin.Login{}, errNotApproved
	}

	return signedIn, err //nolint:wrapcheck // The caller names the source.
}
