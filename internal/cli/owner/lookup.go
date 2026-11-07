// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package owner

import (
	"context"
	"errors"

	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/session/instance"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// LookUp runs fn with a session that reads the data directory before a command changes it, such
// as to find what the command's question names. It reads alongside a running gofi without the
// instance lock. A database an older gofi wrote is upgraded first under the lock, as the
// command's change would upgrade it. While a gofi holds the lock over such a database, that gofi
// is the older one, so the lookup refuses as [session.OpenReadOnly] does.
//
// Parameters:
//   - ctx: bounds opening and fn.
//   - dataDir: the data directory override, or "" for the default.
//   - fn: the lookup.
//
// Returns:
//   - error: the failures of fn and of closing the session, joined, [store.ErrSchemaOutdated]
//     joined with [session.ErrNotUpgraded] while an older gofi runs, or the open failure.
func LookUp(ctx context.Context, dataDir string, fn func(ctx context.Context, sess *session.Session) error) error {
	sess, err := session.OpenReadOnly(ctx, dataDir)
	if errors.Is(err, store.ErrSchemaOutdated) {
		var openErr error

		sess, openErr = session.Open(ctx, dataDir)

		switch {
		case openErr == nil:
			err = nil
		case !errors.Is(openErr, instance.ErrAlreadyRunning):
			err = openErr
		default:
			// An older gofi holds the lock, so the read-only open's refusal says what to do.
		}
	}

	if err != nil {
		return err
	}

	return errors.Join(fn(ctx, sess), sess.Close())
}
