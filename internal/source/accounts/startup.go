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
	"github.com/nicholas-fedor/gofi/internal/store"
)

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
//   - []Connection: one connection for each server account. When the secrets store or the
//     servers cannot be opened, each account still comes back, with the reason as its error.
//     It is nil when the accounts cannot be listed.
//   - secrets.Store: the secrets store it opened, or nil when no source keeps credentials or the
//     store could not be opened.
//
//nolint:ireturn // The secrets backend is chosen at run time.
func (c Connector) Start(
	ctx context.Context, db *store.Store, openSecrets func(ctx context.Context) (secrets.Store, error),
	registrar Registrar, client *http.Client, log *zerolog.Logger,
) ([]Connection, secrets.Store) {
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
	servers := slices.DeleteFunc(all, func(acct Account) bool { return IsService(acct.Kind) })

	if !keeps {
		return nil, nil
	}

	creds, err := openSecrets(ctx)
	if err != nil {
		log.Warn().Err(err).Msg("sources with credentials are off")

		return unreachable(servers, err), nil
	}

	conns, err := c.Register(ctx, db, creds, registrar, client)
	if err != nil {
		log.Warn().Err(err).Msg("music servers are off")

		return unreachable(servers, err), creds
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

// unreachable returns a connection for each account that carries err in place of a server.
//
// Parameters:
//   - all: the accounts.
//   - err: why no server could be built.
//
// Returns:
//   - []Connection: the connections, in the order of all.
func unreachable(all []Account, err error) []Connection {
	conns := make([]Connection, 0, len(all))
	for i := range all {
		conns = append(conns, Connection{Server: nil, Err: err, Acct: all[i]})
	}

	return conns
}
