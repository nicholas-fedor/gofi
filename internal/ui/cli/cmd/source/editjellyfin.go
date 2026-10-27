// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"cmp"
	"context"
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/jellyfin"
)

// editJellyfin changes a Jellyfin server's address, keeping its token, through
// [accounts.Revise], or signs in to it again with a password or Quick Connect and stores the new
// token through [accounts.RecordAgain]. A new sign-in keeps the device the server knows gofi by.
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

	rawURL := cmp.Or(change.URL, acct.URL)

	err := warnPlain(out, rawURL)
	if err != nil {
		return "", err
	}

	store, err := opts.Secrets(ctx)
	if err != nil {
		return "", err
	}

	var updated accounts.Account

	if change.Password || change.QuickConnect {
		login := jellyfinLogin{
			User: cmp.Or(change.User, acct.User), Poll: change.Poll, Wait: change.Wait,
			QuickConnect: change.QuickConnect,
		}

		found, signInErr := signInJellyfin(ctx, out, rawURL, acct, &login, opts)
		if signInErr != nil {
			return "", fmt.Errorf("log in: %w", signInErr)
		}

		updated, err = accounts.RecordAgain(ctx, sess.Store, store, acct, &found)
	} else {
		in := signin.Inputs{Text: map[string]string{signin.FieldURL: rawURL}, Secrets: nil}

		kind := jellyfin.Kind{Poll: defaultPoll, FFmpeg: false}

		updated, err = accounts.Revise(ctx, sess.Store, store, kind, acct, jellyfin.MethodPassword, &in, opts.HTTP)
	}

	if err != nil {
		return "", err //nolint:wrapcheck // The caller names the source.
	}

	return serverSummary(&updated), nil
}
