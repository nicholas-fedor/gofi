// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// refusing is a secrets store that fails every call with why no store could be opened.
type refusing struct {
	// err is the reason.
	err error
}

// A refusing store stands in for the one that could not be opened.
var _ secrets.Store = refusing{err: nil}

// Start registers the playback source of every server the user added, and opens the secrets
// store through openSecrets for them and for the YouTube sources of a Google account, whose
// client and sign-in it keeps. It runs before the TUI takes the screen, so the secrets file can
// ask for its passphrase on the terminal. Playback carries on with local files when the secrets
// store or a server is unavailable, and the reason goes to log.
//
// Parameters:
//   - ctx: bounds the queries and credential reads.
//   - db: the database with the accounts.
//   - openSecrets: opens the secrets store the settings name.
//   - registrar: receives the sources.
//   - client: the HTTP client.
//   - log: the logger for failures.
//
// Returns:
//   - []source.Connection: one source for each account but YouTube's. When the secrets store or the
//     servers cannot be opened, each account still comes back, with the reason as its error.
//     It is nil when the accounts cannot be listed.
//   - secrets.Store: the secrets store it opened, or nil when no source keeps credentials or the
//     store could not be opened.
//
//nolint:ireturn // The secrets backend is chosen at run time.
func (c Connector) Start(
	ctx context.Context, db *store.Store, openSecrets func(ctx context.Context) (secrets.Store, error),
	registrar Registrar, client *http.Client, log *zerolog.Logger,
) ([]source.Connection, secrets.Store) {
	all, err := List(ctx, db)
	if err != nil {
		log.Warn().Err(err).Msg("music servers are off")

		return nil, nil
	}

	// A YouTube source registers through its own package. Only a Google account's keeps
	// credentials, so an instance with no server and no Google account never opens the store.
	keeps := slices.ContainsFunc(all, func(acct Account) bool {
		return acct.Kind != KindYouTube || len(acct.Fields) > 0
	})
	servers := slices.DeleteFunc(all, func(acct Account) bool { return acct.Kind == KindYouTube })

	if !keeps {
		return nil, nil
	}

	creds, err := openSecrets(ctx)
	if err != nil {
		log.Warn().Err(err).Msg("sources with credentials are off")

		return c.unreachable(ctx, servers, err, client), nil
	}

	conns, err := c.Register(ctx, db, creds, registrar, client)
	if err != nil {
		log.Warn().Err(err).Msg("music servers are off")

		return c.unreachable(ctx, servers, err, client), creds
	}

	errs := make([]error, 0, len(conns))
	for i := range conns {
		errs = append(errs, conns[i].Err)
	}

	err = errors.Join(errs...)
	if err != nil {
		log.Warn().Err(err).Msg("some music servers are off")
	}

	return conns, creds
}

// unreachable returns the source of each account built with a secrets store that refuses every
// call with err, so each kind says why it could not be built in its own way.
//
// Parameters:
//   - ctx: bounds the builds.
//   - all: the accounts.
//   - err: why no source could be built.
//   - client: the HTTP client.
//
// Returns:
//   - []source.Connection: the sources, in the order of all.
func (c Connector) unreachable(
	ctx context.Context, all []Account, err error, client *http.Client,
) []source.Connection {
	conns := make([]source.Connection, 0, len(all))
	for i := range all {
		conn, _ := c.Connect(ctx, refusing{err: err}, &all[i], client)

		conns = append(conns, conn)
	}

	return conns
}

// Check fails with why no store could be opened.
//
// Returns:
//   - error: the reason.
func (r refusing) Check(context.Context) error {
	return r.err
}

// Delete fails with why no store could be opened.
//
// Returns:
//   - error: the reason.
func (r refusing) Delete(context.Context, string) error {
	return r.err
}

// Get fails with why no store could be opened.
//
// Returns:
//   - secrets.Secret: nothing.
//   - error: the reason.
func (r refusing) Get(context.Context, string) (secrets.Secret, error) {
	return secrets.Secret{}, r.err
}

// Set fails with why no store could be opened.
//
// Returns:
//   - error: the reason.
func (r refusing) Set(context.Context, string, secrets.Secret) error {
	return r.err
}
