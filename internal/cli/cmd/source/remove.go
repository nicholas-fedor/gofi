// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"errors"
	"io"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/cli/output"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// errRemoveWhileRunning is returned by source remove while gofi runs, since credentials never cross
// gofi's socket. The running gofi's Sources view removes its sources instead.
var errRemoveWhileRunning = errors.New("already running: remove sources from its Sources view, or quit it first")

// removeSource deletes a source and its credentials through the accounts manager.
//
// It drops its songs from the saved queue. A source whose credentials cannot be deleted stays, and
// so do its queued songs. A source with no credentials, such as YouTube with no account or with
// browser cookies, never opens the secrets store.
//
// Parameters:
//   - ctx: bounds the calls.
//   - out: where the result is reported.
//   - sess: the session, which holds the instance lock, so no running gofi saves its queue.
//   - name: the source name.
//   - opts: the kinds and the secrets store.
//
// Returns:
//   - error: [accounts.ErrNoAccount], or the secrets, database, or queue failure.
func removeSource(ctx context.Context, out io.Writer, sess *session.Session, name string, opts *options) error {
	acct, err := accounts.Find(ctx, sess.Store, name)
	if err != nil {
		return err //nolint:wrapcheck // accounts errors already say what failed.
	}

	err = opts.managerFor(sess).Remove(ctx, acct.Key())
	if err != nil {
		return err
	}

	return output.Line(out, "Removed %s.\n", name)
}
