// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"context"
	"fmt"
	"io"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/output"
)

// logout unlinks a service: its credentials leave the secrets store, and the plays waiting for
// it are dropped.
//
// Parameters:
//   - ctx: bounds the calls.
//   - out: where the result goes.
//   - sess: the session, whose database holds the link and the plays.
//   - service: [scrobble.ListenBrainz] or [scrobble.Lastfm].
//   - opts: the secrets store.
//
// Returns:
//   - error: [scrobble.ErrUnknownService] before the store opens, or the failure.
func logout(ctx context.Context, out io.Writer, sess *session.Session, service string, opts *options) error {
	if !slices.Contains([]string{scrobble.ListenBrainz, scrobble.Lastfm}, service) {
		return fmt.Errorf("%w: %q", scrobble.ErrUnknownService, service)
	}

	store, err := opts.secrets(ctx)
	if err != nil {
		return err
	}

	err = scrobble.Unlink(ctx, sess.Store, store, service)
	if err != nil {
		return err //nolint:wrapcheck // scrobble errors already say what failed.
	}

	return output.Line(out, "Logged out of %s.\n", service)
}
