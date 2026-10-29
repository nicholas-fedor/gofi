// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcasts

import (
	"context"
	"net/http"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// StartOptions is what [Start] readies the podcasts with.
type StartOptions struct {
	// Creds is the secrets store startup opened, or nil when none was opened.
	Creds secrets.Store
	// OpenNow opens the secrets store the settings name before the TUI takes the terminal. It
	// asks for the secrets file's passphrase on the terminal.
	OpenNow func(ctx context.Context) (secrets.Store, error)
	// OpenLater opens the secrets store the settings name without asking for anything, once the
	// TUI holds the terminal.
	OpenLater func(ctx context.Context) (secrets.Store, error)
	// HTTP is the HTTP client the podcasts fetch their feeds over.
	HTTP *http.Client
}

// Start readies the podcasts in db at startup and returns them. The source that plays their
// episodes, the refresher and the socket's commands use them. The private feeds' addresses live
// in the secrets store. That is the one startup opened. Without one, when there are private
// podcasts, it is the one opts.OpenNow opens, so the secrets file can ask for its passphrase.
// Without private podcasts, or when that fails, the store opens on first need through
// opts.OpenLater. The secrets file then fails closed. The rows that still hold a private feed's
// address move to the store before anything fetches a feed.
//
// Parameters:
//   - ctx: bounds the count, the open and the move.
//   - db: the database with the podcasts.
//   - opts: the secrets store startup opened, how to open it now and later, and the HTTP client.
//   - log: receives the move and its failure, and the failure to open the store.
//
// Returns:
//   - *Library: the podcasts.
//   - secrets.Store: the secrets store startup opened, now or before, or nil.
//
//nolint:ireturn // The store is the backend the user chose.
func Start(ctx context.Context, db *store.Store, opts *StartOptions, log *zerolog.Logger) (*Library, secrets.Store) {
	pods := NewLibrary(db, opts.HTTP)
	creds := useSecrets(ctx, db, pods, opts, log)

	sealed, err := pods.Seal(ctx)

	switch {
	case err != nil && sealed.Left > 0:
		log.Warn().Err(err).Int("podcasts", sealed.Left).Msg("private podcast feeds stay in the database")
	case err != nil:
		log.Warn().Err(err).Msg("moved the private podcast feeds, but could not rewrite the database")
	case sealed.Moved > 0:
		log.Info().Int("podcasts", sealed.Moved).Msg("moved the private podcast feeds to the secrets store")
	default:
	}

	return pods, creds
}

// useSecrets gives the podcasts the secrets store their private feeds' addresses live in, as
// [Start] describes.
//
// Parameters:
//   - ctx: bounds the count and the open.
//   - db: the database with the podcasts.
//   - pods: the podcasts.
//   - opts: the secrets store startup opened, and how to open it now and later.
//   - log: receives the failure to open the store.
//
// Returns:
//   - secrets.Store: the store opened, now or before, or nil.
//
//nolint:ireturn // The store is the backend the user chose.
func useSecrets(
	ctx context.Context, db *store.Store, pods *Library, opts *StartOptions, log *zerolog.Logger,
) secrets.Store {
	creds := opts.Creds

	if creds == nil {
		count, err := CountPrivate(ctx, db)
		if err == nil && count > 0 {
			creds, err = opts.OpenNow(ctx)
		}

		if err != nil {
			creds = nil

			log.Warn().Err(err).Int("podcasts", count).Msg("private podcasts are off")
		}
	}

	if creds == nil {
		pods.UseSecrets(opts.OpenLater)

		return nil
	}

	opened := creds

	pods.UseSecrets(func(context.Context) (secrets.Store, error) { return opened, nil })

	return creds
}
