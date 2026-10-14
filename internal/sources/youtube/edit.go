// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"context"
	"errors"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// ErrGoogleLink is returned by [Update] for a sign-in that adds a Google account the source does
// not have yet, which signs in through the device flow and stores its credentials with
// [GoogleLink.RelinkWith].
var ErrGoogleLink = errors.New("a Google account signs in through the device flow")

// Update changes how a YouTube source reaches the account in place, keeping its ID, its name and
// its songs in the queue and in playlists: it turns browser cookies on, off or to another browser
// or profile, and keeps or leaves the Google account the source has. A source that keeps its
// Google account keeps its client and refresh token and its channel name, and never opens the
// secrets store. A source leaving its Google account has them deleted from the secrets store
// after the database records the new sign-in. A source that keeps no credentials before or after
// never opens the store, so creds may be nil for it. Adding a Google account is
// [GoogleLink.RelinkWith].
//
// Parameters:
//   - ctx: bounds the writes and the deletes.
//   - db: the database.
//   - creds: the secrets store, or nil when the source keeps no credentials to delete.
//   - acct: the source.
//   - login: the new sign-in, whose Google is set only to keep the Google account the source
//     has. Its Channel is ignored.
//
// Returns:
//   - accounts.Account: the account as stored.
//   - error: [ErrGoogleLink], [ErrBadBrowser], [ErrBadProfile] or [ErrForkProfilePath] for a
//     sign-in it cannot record, [secrets.ErrUnavailable] for credentials to delete with a nil
//     store, [accounts.ErrNoAccount], or the database or secrets failure.
func Update(
	ctx context.Context, db *store.Store, creds secrets.Store, acct *accounts.Account, login Login,
) (accounts.Account, error) {
	if login.Cookies != nil {
		cookies, err := NewCookies(login.Cookies.Browser, login.Cookies.Profile)
		if err != nil {
			return accounts.Account{}, err
		}

		login.Cookies = &cookies
	}

	updated := *acct

	if login.Google {
		was, err := LoginOf(acct)
		if err != nil || !was.Google {
			return accounts.Account{}, ErrGoogleLink
		}

		login.Channel = acct.User
		updated.Extra = login.extra()

		stored, err := accounts.Redetail(ctx, db, &updated)
		if err != nil {
			return accounts.Account{}, err //nolint:wrapcheck // accounts errors already say what failed.
		}

		return stored, nil
	}

	if len(acct.Fields) > 0 && creds == nil {
		return accounts.Account{}, fmt.Errorf("delete the Google sign-in of %s: %w", acct.Name, secrets.ErrUnavailable)
	}

	login.Channel = ""
	updated.User, updated.Extra = "", login.extra()

	stored, err := accounts.Relink(ctx, db, creds, &updated, nil)
	if err != nil {
		return accounts.Account{}, err //nolint:wrapcheck // accounts errors already say what failed.
	}

	return stored, nil
}
