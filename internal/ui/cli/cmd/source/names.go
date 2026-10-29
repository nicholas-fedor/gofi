// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"errors"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
)

// checkNewName refuses a name no new source may take before anything is asked. It is for the add
// commands whose source has a name of its own unless the user names it.
//
// Parameters:
//   - ctx: bounds the query.
//   - sess: the session.
//   - name: the name.
//
// Returns:
//   - error: [accounts.ErrBadName], [accounts.ErrReservedName], [accounts.ErrExists], or the
//     query failure.
func checkNewName(ctx context.Context, sess *session.Session, name string) error {
	err := accounts.CheckName(name)
	if err != nil {
		return err //nolint:wrapcheck // accounts errors already say what failed.
	}

	_, err = accounts.Find(ctx, sess.Store, name)

	switch {
	case err == nil:
		return fmt.Errorf("%w: %s", accounts.ErrExists, name)
	case errors.Is(err, accounts.ErrNoAccount):
		return nil
	default:
		return err //nolint:wrapcheck // accounts errors already say what failed.
	}
}
