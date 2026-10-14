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

// ErrGoogleLink is returned by [Update] for [ModeGoogle], which signs in through the device
// flow and stores its credentials with [GoogleLink.Relink].
var ErrGoogleLink = errors.New("a Google account signs in through the device flow")

// Update switches a YouTube source to no account or to a browser's cookies in place, keeping its
// ID, its name and its songs in the queue and in playlists. A source leaving a Google account
// has its client and refresh token deleted from the secrets store after the database records
// the new sign-in. A source that keeps no credentials before or after never opens the store, so
// creds may be nil for it. The switch to a Google account is [GoogleLink.Relink].
//
// Parameters:
//   - ctx: bounds the writes and the deletes.
//   - db: the database.
//   - creds: the secrets store, or nil when the source keeps no credentials.
//   - acct: the source.
//   - login: the new sign-in, in [ModeNone] or [ModeCookies].
//
// Returns:
//   - accounts.Account: the account as stored.
//   - error: [ErrGoogleLink], [ErrBadLogin], [ErrBadBrowser] or [ErrBadProfile] for a sign-in
//     it cannot record, [secrets.ErrUnavailable] for credentials to delete with a nil store,
//     [accounts.ErrNoAccount], or the database or secrets failure.
func Update(
	ctx context.Context, db *store.Store, creds secrets.Store, acct *accounts.Account, login Login,
) (accounts.Account, error) {
	switch login.Mode {
	case ModeNone:
		login.Cookies = Cookies{Browser: "", Profile: ""}
	case ModeCookies:
		cookies, err := NewCookies(login.Cookies.Browser, login.Cookies.Profile)
		if err != nil {
			return accounts.Account{}, err
		}

		login.Cookies = cookies
	case ModeGoogle:
		return accounts.Account{}, ErrGoogleLink
	default:
		return accounts.Account{}, fmt.Errorf("%w: %s", ErrBadLogin, acct.Name)
	}

	if len(acct.Fields) > 0 && creds == nil {
		return accounts.Account{}, fmt.Errorf("delete the Google sign-in of %s: %w", acct.Name, secrets.ErrUnavailable)
	}

	login.Channel = ""

	updated := *acct

	updated.User, updated.Extra = "", login.extra()

	stored, err := accounts.Relink(ctx, db, creds, &updated, nil)
	if err != nil {
		return accounts.Account{}, err //nolint:wrapcheck // accounts errors already say what failed.
	}

	return stored, nil
}
