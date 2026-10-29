// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"context"
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/scrobble/listenbrainz"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/output"
)

// loginListenBrainz links ListenBrainz. It asks for the user token, then checks it with
// ListenBrainz and stores it. Nothing is stored unless ListenBrainz takes the token.
//
// Parameters:
//   - ctx: bounds the question, the check and the writes.
//   - out: where the result goes.
//   - sess: the session, whose database records the link.
//   - opts: the secrets store, the prompt, the HTTP client and the API root.
//
// Returns:
//   - error: a refusal of an empty answer, [listenbrainz.ErrBadToken], or the failure.
func loginListenBrainz(ctx context.Context, out io.Writer, sess *session.Session, opts *options) error {
	store, err := opts.secrets(ctx)
	if err != nil {
		return err
	}

	token, err := askCredential(ctx, opts.ask, "ListenBrainz user token: ")
	if err != nil {
		return err
	}

	client, err := listenbrainz.New(opts.endpoints.ListenBrainz, opts.http)
	if err != nil {
		return fmt.Errorf("listenbrainz: %w", err)
	}

	user, err := client.Validate(ctx, token)
	if err != nil {
		return fmt.Errorf("log in to ListenBrainz: %w", err)
	}

	err = scrobble.LinkListenBrainz(ctx, sess.Store, store, token, user)
	if err != nil {
		return err //nolint:wrapcheck // scrobble errors already say what failed.
	}

	return output.Line(out, "Linked ListenBrainz as %s.\n", user)
}
