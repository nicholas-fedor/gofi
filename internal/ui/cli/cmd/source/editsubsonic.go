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
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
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

	server := subsonic.Edit{
		URL: cmp.Or(change.URL, acct.URL), User: cmp.Or(change.User, acct.User), Password: secrets.Secret{},
	}

	err := warnPlain(out, server.URL)
	if err != nil {
		return "", err
	}

	store, err := opts.Secrets(ctx)
	if err != nil {
		return "", err
	}

	if change.Password {
		server.Password, err = opts.Ask("Password for " + server.User + ": ")(ctx)
		if err != nil {
			return "", fmt.Errorf("ask for password: %w", err)
		}
	}

	updated, err := subsonic.Update(ctx, sess.Store, store, acct, &server, opts.HTTP)
	if err != nil {
		return "", err //nolint:wrapcheck // The caller names the source.
	}

	return serverSummary(&updated), nil
}
