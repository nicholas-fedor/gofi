// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package manager

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// refusing is a secrets store that fails every call with why no store could be opened.
type refusing struct {
	// err is the reason.
	err error
}

// A refusing store stands in for the one that could not be opened.
var _ secrets.Store = refusing{err: nil}

// Start lists the source of every account the user added in registrar, with its player. It opens
// the secrets store through openSecrets only when some source keeps credentials. It runs before
// the TUI takes the screen, so the secrets file can ask for its passphrase on the terminal.
// Playback carries on with local files when the secrets store or a source is unavailable, and
// the reason goes to log. A store that cannot be opened leaves the sources that keep credentials
// failing with the reason. The other sources play.
//
// Parameters:
//   - ctx: bounds the queries and credential reads.
//   - db: the database with the accounts.
//   - openSecrets: opens the secrets store the settings name.
//   - registrar: lists the sources.
//   - client: the HTTP client.
//   - log: the logger for failures.
//
// Returns:
//   - secrets.Store: the secrets store it opened, or nil when no source keeps credentials or the
//     store could not be opened.
//
//nolint:ireturn // The secrets backend is chosen at run time.
func (c Connector) Start(
	ctx context.Context, db *store.Store, openSecrets func(ctx context.Context) (secrets.Store, error),
	registrar Registrar, client *http.Client, log *zerolog.Logger,
) secrets.Store {
	all, err := accounts.List(ctx, db)
	if err != nil {
		log.Warn().Err(err).Msg("music servers are off")

		return nil
	}

	var opened, creds secrets.Store

	if slices.ContainsFunc(all, func(acct accounts.Account) bool { return len(acct.Fields) > 0 }) {
		opened, err = openSecrets(ctx)
		if err != nil {
			log.Warn().Err(err).Msg("sources with credentials are off")

			opened = nil
		}

		creds = opened
		if creds == nil {
			creds = refusing{err: err}
		}
	}

	conns := c.enlistAll(ctx, all, creds, registrar, client)

	errs := make([]error, 0, len(conns))
	for i := range conns {
		errs = append(errs, conns[i].Err)
	}

	err = errors.Join(errs...)
	if err != nil {
		log.Warn().Err(err).Msg("some sources are off")
	}

	return opened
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
func (r refusing) Delete(context.Context, ...string) error {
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
func (r refusing) Set(context.Context, map[string]secrets.Secret) error {
	return r.err
}
