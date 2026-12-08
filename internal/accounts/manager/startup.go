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
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// refusing is a secrets store that fails every call with why no store could be opened.
type refusing struct {
	// err is the reason.
	err error
}

// readOnlySecrets lends a check the stored credentials without letting it change them. The check
// then writes nothing, alongside a running gofi or not. A credential the server's sign-in
// renews, such as the Plex server token plex.tv hands out again, serves the check from memory. It
// is not stored, and gofi renews it again the next time it signs in. A delete is refused.
type readOnlySecrets struct {
	// store holds the credentials.
	store secrets.Store
}

// errChangesNoCredential is returned by a delete through the credentials a check reads.
var errChangesNoCredential = errors.New("source test changes no credential")

// A refusing store replaces the one that could not be opened, and a read-only one lends a
// check the credentials it reads.
var (
	_ secrets.Store = refusing{err: nil}
	_ secrets.Store = readOnlySecrets{store: nil}
)

// Start lists the source of every account the user added in registry, with its player. It opens
// the secrets store through openSecrets only when some source keeps credentials. It runs before
// the TUI takes the screen, while the secrets file can still ask for its passphrase on the
// terminal. Playback carries on with local files when the secrets store or a source is
// unavailable, and the reason goes to log. A store that cannot be opened leaves the sources that
// keep credentials failing with the reason. The other sources play.
//
// Parameters:
//   - ctx: bounds the queries and credential reads.
//   - db: the database with the accounts.
//   - openSecrets: opens the secrets store the settings name.
//   - registry: lists the sources.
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
	registry *source.Registry, client *http.Client, log *zerolog.Logger,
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

	conns := c.enlistAll(ctx, all, creds, registry, client)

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

// Check reports whether the store can be used now.
//
// Parameters:
//   - ctx: bounds the check.
//
// Returns:
//   - error: [secrets.ErrUnavailable], or the store's failure.
func (r readOnlySecrets) Check(ctx context.Context) error {
	return r.store.Check(ctx) //nolint:wrapcheck // The store's errors say what failed.
}

// Delete refuses, because a check changes no credential.
//
// Parameters:
//   - _: the context, which a refusal does not need.
//   - _: the items, which stay.
//
// Returns:
//   - error: a refusal saying a check changes no credential.
func (readOnlySecrets) Delete(_ context.Context, _ ...string) error {
	return errChangesNoCredential
}

// Get returns a stored credential.
//
// Parameters:
//   - ctx: bounds the read.
//   - item: the item name.
//
// Returns:
//   - secrets.Secret: the value.
//   - error: [secrets.ErrNotFound], or the store's failure.
func (r readOnlySecrets) Get(ctx context.Context, item string) (secrets.Secret, error) {
	return r.store.Get(ctx, item) //nolint:wrapcheck // The store's errors say what failed.
}

// Set keeps nothing, so a credential the sign-in renews during the check serves the check alone.
//
// Parameters:
//   - _: the context, which keeping nothing does not need.
//   - _: the renewed values by item, which keep their stored values.
//
// Returns:
//   - error: always nil.
func (readOnlySecrets) Set(_ context.Context, _ map[string]secrets.Secret) error {
	return nil
}
