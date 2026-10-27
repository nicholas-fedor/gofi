// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"cmp"
	"context"
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic"
)

// editSubsonic changes a Subsonic server's address, user or password through
// [accounts.Revise], filling in what the flags leave out from the server as it is.
//
// Parameters:
//   - ctx: bounds the login and the writes.
//   - out: where the plain http warning goes.
//   - sess: the session.
//   - acct: the source.
//   - change: what changes.
//   - opts: the secrets store, the prompt and the HTTP client.
//
// Returns:
//   - string: the address and user, or "" when only the name changes.
//   - error: the prompt, login, database or secrets failure.
func editSubsonic(
	ctx context.Context, out io.Writer, sess *session.Session, acct *accounts.Account, change *edit, opts *options,
) (string, error) {
	if change.URL == "" && change.User == "" && !change.Password {
		return "", nil
	}

	in := signin.Inputs{
		Text: map[string]string{
			signin.FieldURL: cmp.Or(change.URL, acct.URL), signin.FieldUser: cmp.Or(change.User, acct.User),
		},
		Secrets: map[string]secrets.Secret{},
	}

	err := warnPlain(out, in.Text[signin.FieldURL])
	if err != nil {
		return "", err
	}

	store, err := opts.Secrets(ctx)
	if err != nil {
		return "", err
	}

	if change.Password {
		in.Secrets[signin.FieldPassword], err = opts.Ask("Password for " + in.Text[signin.FieldUser] + ": ")(ctx)
		if err != nil {
			return "", fmt.Errorf("ask for password: %w", err)
		}
	}

	updated, err := accounts.Revise(
		ctx, sess.Store, store, subsonic.Kind{}, acct, subsonic.MethodPassword, &in, opts.HTTP,
	)
	if err != nil {
		return "", err //nolint:wrapcheck // The caller names the source.
	}

	return serverSummary(&updated), nil
}
