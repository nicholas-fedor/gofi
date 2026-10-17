// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/nicholas-fedor/gofi/internal/playback/resume"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/output"
)

// ErrRemoveWhileRunning is returned by source remove while gofi runs. Credentials never cross
// gofi's socket, so the running gofi's Sources view removes its sources.
var ErrRemoveWhileRunning = errors.New("already running: remove sources from its Sources view, or quit it first")

// removeSource deletes a source and its credentials, then drops its songs from the saved queue.
// A source whose credentials cannot be deleted stays, and so do its queued songs. A source with
// no credentials, such as YouTube with no account or with browser cookies, never opens the
// secrets store.
//
// Parameters:
//   - ctx: bounds the calls.
//   - out: where the result is reported.
//   - sess: the session, which holds the instance lock, so no running gofi saves its queue.
//   - name: the source name.
//   - opts: the secrets store.
//
// Returns:
//   - error: [accounts.ErrNoAccount], or the secrets or database failure.
func removeSource(ctx context.Context, out io.Writer, sess *session.Session, name string, opts *options) error {
	acct, err := accounts.Find(ctx, sess.Store, name)
	if err != nil {
		return err //nolint:wrapcheck // accounts errors already say what failed.
	}

	var store secrets.Store

	if len(acct.Fields) > 0 {
		store, err = opts.Secrets(ctx)
		if err != nil {
			return err
		}
	}

	err = accounts.Remove(ctx, sess.Store, store, &acct)
	if err != nil {
		return err //nolint:wrapcheck // accounts errors already say what failed.
	}

	err = resume.Forget(ctx, sess.Store, acct.Key())
	if err != nil {
		return fmt.Errorf("remove %s songs from the queue: %w", name, err)
	}

	return output.Line(out, "Removed %s.\n", name)
}
