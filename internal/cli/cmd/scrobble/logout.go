// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"context"
	"io"

	"github.com/nicholas-fedor/gofi/internal/cli/output"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// logout unlinks a service, removing its credentials from the secrets store and dropping the plays
// waiting for it.
//
// Parameters:
//   - ctx: bounds the calls.
//   - out: where the result goes.
//   - sess: the session, whose database has the link and the plays.
//   - service: [scrobble.ListenBrainz] or [scrobble.Lastfm].
//   - opts: the secrets store.
//
// Returns:
//   - error: [scrobble.ErrUnknownService] before the store opens, or the failure.
func logout(ctx context.Context, out io.Writer, sess *session.Session, service string, opts *options) error {
	unlinked, err := opts.services.Named(service)
	if err != nil {
		return err //nolint:wrapcheck // The services name the ones there are.
	}

	store, err := opts.secrets(ctx)
	if err != nil {
		return err
	}

	err = scrobble.Unlink(ctx, sess.Store, store, unlinked)
	if err != nil {
		return err //nolint:wrapcheck // scrobble errors already say what failed.
	}

	return output.Line(out, "Logged out of %s.\n", service)
}
