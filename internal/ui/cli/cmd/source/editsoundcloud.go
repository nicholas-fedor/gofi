// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud"
)

// editSoundCloud signs a SoundCloud source in again with the app it keeps, or with one asked for
// on the terminal when the store does not hold it, and stores the new sign-in in place.
//
// Parameters:
//   - ctx: bounds the sign-in and the writes.
//   - out: where the link is reported.
//   - sess: the session.
//   - acct: the source.
//   - change: whether the source signs in again.
//   - opts: the secrets store, the prompt and the HTTP client.
//
// Returns:
//   - string: what the source signs in as, for the result, or "" when only the name changes.
//   - error: the sign-in, database or secrets failure.
func editSoundCloud(
	ctx context.Context, out io.Writer, sess *session.Session, acct *accounts.Account, change *edit, opts *options,
) (string, error) {
	if !change.SignIn {
		return "", nil
	}

	store, err := opts.Secrets(ctx)
	if err != nil {
		return "", err
	}

	link, err := soundcloud.StartAgain(ctx, opts.HTTP, opts.Overrides.SoundCloud, store, acct)
	if err != nil {
		id, secret, askErr := askClient(ctx, opts)
		if askErr != nil {
			return "", askErr
		}

		link, err = soundcloud.Start(ctx, opts.HTTP, opts.Overrides.SoundCloud, id, secret)
		if err != nil {
			return "", fmt.Errorf("sign in to SoundCloud: %w", err)
		}
	}

	defer func() { _ = link.Close() }()

	err = approveSoundCloud(ctx, out, link, &soundCloudLogin{Listen: "", Wait: 0}, opts)
	if err != nil {
		return "", err
	}

	stored, err := link.Relink(ctx, sess.Store, store, acct)
	if err != nil {
		return "", err //nolint:wrapcheck // The soundcloud package says what failed.
	}

	return "SoundCloud · " + stored.User, nil
}
