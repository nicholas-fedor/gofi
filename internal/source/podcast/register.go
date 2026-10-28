// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcast

import (
	"context"
	"net/http"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/library/podcasts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Registrar plays the episodes under [source.PodcastKey], as [source.Registry] does.
type Registrar interface {
	// Register adds the player of a source that no list shows, in place of any with its key.
	Register(key string, player source.Player)
}

// RegisterOptions is what [Register] readies the podcasts with.
type RegisterOptions struct {
	// Creds is the secrets store startup opened, or nil when none was opened.
	Creds secrets.Store
	// OpenNow opens the secrets store the settings name, asking for the secrets file's
	// passphrase on the terminal, before the TUI takes it.
	OpenNow func(ctx context.Context) (secrets.Store, error)
	// OpenLater opens the secrets store the settings name without asking for anything, once the
	// TUI holds the terminal.
	OpenLater func(ctx context.Context) (secrets.Store, error)
	// HTTP is the HTTP client the podcasts fetch their feeds and episodes over.
	HTTP *http.Client
}

// Register registers the podcast source, which plays the episodes of the podcasts in db, under
// [source.PodcastKey], and returns the podcasts, whose feeds the refresher and the socket's
// commands fetch. The private feeds' addresses live in the secrets store: the one startup
// opened, or else, when there are private podcasts, the one opts.OpenNow opens, so the secrets
// file can ask for its passphrase. Without private podcasts, or when that fails, the store opens
// on first need through opts.OpenLater, and the secrets file fails closed then. The rows that
// still hold a private feed's address move to the store before anything fetches a feed.
//
// Parameters:
//   - ctx: bounds opening the secrets store and the move.
//   - db: the database with the podcasts.
//   - registrar: receives the source.
//   - opts: the secrets store startup opened, how to open it now and later, and the HTTP client.
//   - log: receives the move and its failure, and the failure to open the store.
//
// Returns:
//   - *podcasts.Library: the podcasts.
//   - secrets.Store: the secrets store startup opened, now or before, or nil.
//
//nolint:ireturn // The store is the backend the user chose.
func Register(
	ctx context.Context, db *store.Store, registrar Registrar, opts *RegisterOptions, log *zerolog.Logger,
) (*podcasts.Library, secrets.Store) {
	pods := podcasts.NewLibrary(db, opts.HTTP)
	creds := useSecrets(ctx, db, pods, opts, log)

	episodes := NewSource(db, opts.HTTP, pods)

	registrar.Register(source.PodcastKey, source.Player{Open: episodes, Seek: episodes, Warm: nil, Report: nil})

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
// [Register] describes.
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
	ctx context.Context, db *store.Store, pods *podcasts.Library, opts *RegisterOptions, log *zerolog.Logger,
) secrets.Store {
	creds := opts.Creds

	if creds == nil {
		count, err := podcasts.CountPrivate(ctx, db)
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
