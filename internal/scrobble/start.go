// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"context"
	"errors"
	"os"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
)

// ErrLocked is returned when the secrets file was not unlocked as gofi started, so the
// scrobbler cannot read the credentials of ListenBrainz and Last.fm until gofi starts again.
var ErrLocked = errors.New("the secrets file is locked (restart gofi to enter its passphrase)")

// Start prepares a scrobbler for a gofi session and returns the function that runs it, for the
// player's wait group, which publishes its reports to feed. Start itself runs before the TUI
// takes the terminal. When startup opened
// no secrets store for the music servers and ListenBrainz or Last.fm is linked, it opens the
// store the settings name at once, so a secrets file asks for its passphrase on the terminal
// then, as it does for the music servers. Otherwise the scrobbler opens the store without
// asking once a service needs it, which a secrets file refuses with [ErrLocked].
//
// Parameters:
//   - ctx: bounds the preparation, and cancels the scrobbler.
//   - ctrl: the controller to watch.
//   - sess: the session with the database, the settings and the secrets settings.
//   - creds: the secrets store startup opened, or nil.
//   - connector: builds the music servers that hear of plays.
//   - ends: the services' API roots.
//   - feed: receives the scrobbler's reports.
//   - log: receives the failures.
//
// Returns:
//   - func(): runs the scrobbler until ctx is canceled, and logs why it stopped if it failed.
func Start(
	ctx context.Context, ctrl playback.Subscriber, sess *session.Session, creds secrets.Store,
	connector accounts.Connector, ends Endpoints, feed *Feed, log *zerolog.Logger,
) func() {
	deps := &Deps{
		Store: sess.Store, Settings: sess.Settings, Secrets: sessionSecrets(ctx, sess, creds, log),
		HTTP: httpx.NewClient(), Connector: connector, Log: log, Feed: feed, Endpoints: ends,
	}

	return func() {
		err := Run(ctx, ctrl, deps)
		if err != nil {
			log.Warn().Err(err).Msg("scrobbling stopped")
		}
	}
}

// sessionSecrets returns how the scrobbler of a session opens the secrets store, as [Start]
// describes.
//
// Parameters:
//   - ctx: bounds the query and the open.
//   - sess: the session.
//   - creds: the secrets store startup opened, or nil.
//   - log: receives the failure to open the store.
//
// Returns:
//   - func(context.Context) (secrets.Store, error): opens the store.
func sessionSecrets(
	ctx context.Context, sess *session.Session, creds secrets.Store, log *zerolog.Logger,
) func(context.Context) (secrets.Store, error) {
	if creds == nil {
		linked, err := anyLinked(ctx, sess.Store)
		if err == nil && linked {
			creds, err = secrets.Terminal(sess, sess.Dirs.SecretsFile(), os.Stdin, os.Stderr)(ctx)
		}

		if err != nil {
			log.Warn().Err(err).Msg("scrobbling to ListenBrainz and Last.fm is off")
		}
	}

	if creds != nil {
		return func(context.Context) (secrets.Store, error) { return creds, nil }
	}

	locked := func(string) secrets.Prompter {
		return func(context.Context) (secrets.Secret, error) { return secrets.Secret{}, ErrLocked }
	}

	return func(ctx context.Context) (secrets.Store, error) {
		return secrets.OpenChosen(ctx, sess, sess.Dirs.SecretsFile(), locked)
	}
}
