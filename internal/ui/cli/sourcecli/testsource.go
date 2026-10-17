// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sourcecli

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
)

// TestSource opens the session source test needs and runs [Test]: a read-only one, which works
// alongside a running gofi, for every source but SoundCloud, and for a SoundCloud source, whose
// test renews its sign-in and stores the new refresh token, one that holds the instance lock, so
// it is refused with [ErrTestWhileRunning] while gofi runs and could spend the same token.
//
// Parameters:
//   - ctx: bounds the session and the calls.
//   - out: where the result is reported.
//   - dataDir: the data directory override, or "" for the default.
//   - name: the source name.
//   - optsFor: builds the options for a session.
//
// Returns:
//   - error: [ErrTestWhileRunning], as [Test] returns, or the session's failure.
func TestSource(
	ctx context.Context, out io.Writer, dataDir, name string, optsFor func(sess *session.Session) *Options,
) error {
	sess, err := session.OpenReadOnly(ctx, dataDir)
	if err != nil {
		return fmt.Errorf("source: %w", err)
	}

	acct, findErr := accounts.Find(ctx, sess.Store, name)
	if findErr != nil || acct.Kind != accounts.KindSoundCloud {
		return errors.Join(Test(ctx, out, sess, name, optsFor(sess)), sess.Close())
	}

	err = sess.Close()
	if err != nil {
		return fmt.Errorf("source: %w", err)
	}

	locked, err := Open(ctx, dataDir, ErrTestWhileRunning)
	if err != nil {
		return err
	}

	return errors.Join(Test(ctx, out, locked, name, optsFor(locked)), locked.Close())
}
