// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"time"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/jellyfin"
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

// signInJellyfin signs in to a Jellyfin server with the password it asks for, or through Quick
// Connect, showing the code and waiting for its approval. A sign-in to a server again keeps the
// device the server knows gofi by.
//
// Parameters:
//   - ctx: bounds the sign-in.
//   - out: where the code is shown.
//   - rawURL: the server address.
//   - existing: the server signed in to again, or nil for a new one.
//   - login: the user name, or a Quick Connect login.
//   - opts: the prompt and the HTTP client.
//
// Returns:
//   - signin.Result: what the sign-in found.
//   - error: errNotApproved, the prompt failure, or the sign-in failure.
func signInJellyfin(
	ctx context.Context, out io.Writer, rawURL string, existing *accounts.Account, login *jellyfinLogin,
	opts *options,
) (signin.Result, error) {
	in := signin.Inputs{Text: map[string]string{signin.FieldURL: rawURL}, Secrets: map[string]secrets.Secret{}}
	method := jellyfin.MethodQuickConnect

	if !login.QuickConnect {
		password, err := opts.Ask("Password for " + login.User + ": ")(ctx)
		if err != nil {
			return signin.Result{}, fmt.Errorf("ask for password: %w", err)
		}

		method = jellyfin.MethodPassword
		in.Text[signin.FieldUser], in.Secrets[signin.FieldPassword] = login.User, password
	}

	kind := jellyfin.Kind{Poll: cmp.Or(login.Poll, defaultPoll), FFmpeg: false}

	flow, err := kind.Begin(ctx, method, &in, existing, nil, opts.HTTP)
	if err != nil {
		return signin.Result{}, err //nolint:wrapcheck // The caller names the source.
	}

	steps := terminalSteps{
		prompt:  func(prompt signin.Prompt) string { return fmt.Sprintf(quickConnectPrompt, prompt.Code) },
		several: nil, wait: login.Wait,
	}

	return steps.take(ctx, out, flow)
}
