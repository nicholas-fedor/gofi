// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// ErrGoogleLink is returned by [Update] for a sign-in that adds a Google account the source keeps
// no credentials for, which signs in through the device flow and stores its credentials with
// [GoogleLink.RelinkWith].
var ErrGoogleLink = errors.New("a Google account signs in through the device flow")

// Update changes how a YouTube source reaches the account in place, keeping its ID, its name and
// its songs in the queue and in playlists: it turns browser cookies on, off or to another browser
// or profile, and turns the Google account on or off. Turning Google off keeps its client ID,
// client secret and refresh token in the secrets store, unused, and its channel name, so turning
// it on again uses them with no new sign-in. Only the mode the account records changes, and the
// secrets store is never opened. [ForgetGoogle] deletes a Google account's credentials, and
// adding one the source keeps none for is [GoogleLink.RelinkWith].
//
// Parameters:
//   - ctx: bounds the write.
//   - db: the database.
//   - acct: the source.
//   - login: the new sign-in, whose Google is set to use the Google account the source keeps.
//     Its Channel is ignored.
//
// Returns:
//   - accounts.Account: the account as stored.
//   - error: [ErrGoogleLink], [browsers.ErrUnknown], [browsers.ErrBadProfile] or [browsers.ErrForkProfilePath] for a
//     sign-in it cannot record, [accounts.ErrNoAccount], or the database failure.
func Update(ctx context.Context, db *store.Store, acct *accounts.Account, login Login) (accounts.Account, error) {
	login, err := checkedCookies(login)
	if err != nil {
		return accounts.Account{}, err
	}

	if login.Google && !KeepsGoogle(acct) {
		return accounts.Account{}, ErrGoogleLink
	}

	updated := *acct

	login.Channel = acct.User
	updated.Extra = login.extra()

	stored, err := accounts.Redetail(ctx, db, &updated)
	if err != nil {
		return accounts.Account{}, err //nolint:wrapcheck // accounts errors already say what failed.
	}

	return stored, nil
}

// ForgetGoogle changes how a YouTube source reaches the account as [Update] does, with Google
// off, and deletes the Google account's client ID, client secret and refresh token from the
// secrets store, after the database records the new sign-in. A source that keeps no credentials
// never opens the store, so creds may be nil for it.
//
// Parameters:
//   - ctx: bounds the write and the deletes.
//   - db: the database.
//   - creds: the secrets store, or nil when the source keeps no credentials.
//   - acct: the source.
//   - login: the new sign-in. Its Google and Channel are ignored.
//
// Returns:
//   - accounts.Account: the account as stored.
//   - error: [browsers.ErrUnknown], [browsers.ErrBadProfile] or [browsers.ErrForkProfilePath] for a sign-in it cannot
//     record, [secrets.ErrUnavailable] for credentials to delete with a nil store,
//     [accounts.ErrNoAccount], or the database or secrets failure.
func ForgetGoogle(
	ctx context.Context, db *store.Store, creds secrets.Store, acct *accounts.Account, login Login,
) (accounts.Account, error) {
	login, err := checkedCookies(login)
	if err != nil {
		return accounts.Account{}, err
	}

	if len(acct.Fields) == 0 {
		login.Google = false

		return Update(ctx, db, acct, login)
	}

	if creds == nil {
		return accounts.Account{}, fmt.Errorf("delete the Google sign-in of %s: %w", acct.Name, secrets.ErrUnavailable)
	}

	login.Channel, login.Google = "", false

	updated := *acct

	updated.User, updated.Extra = "", login.extra()

	stored, err := accounts.Relink(ctx, db, creds, &updated, nil)
	if err != nil {
		return accounts.Account{}, err //nolint:wrapcheck // accounts errors already say what failed.
	}

	return stored, nil
}

// KeepsGoogle reports whether the secrets store keeps a Google account's client ID, client
// secret and refresh token for a YouTube source, whether the source uses them now or not, as the
// account's credential fields record.
//
// Parameters:
//   - acct: the source.
//
// Returns:
//   - bool: whether every Google credential is kept.
func KeepsGoogle(acct *accounts.Account) bool {
	for _, field := range googleFields {
		if !slices.Contains(acct.Fields, field) {
			return false
		}
	}

	return true
}

// checkedCookies checks the browser and profile of a new sign-in.
//
// Parameters:
//   - login: the sign-in.
//
// Returns:
//   - Login: the sign-in, with its cookies as [browsers.NewCookies] gives them.
//   - error: [browsers.ErrUnknown], [browsers.ErrBadProfile] or [browsers.ErrForkProfilePath].
func checkedCookies(login Login) (Login, error) {
	if login.Cookies == nil {
		return login, nil
	}

	cookies, err := browsers.NewCookies(login.Cookies.Browser, login.Cookies.Profile)
	if err != nil {
		return Login{}, err //nolint:wrapcheck // The browsers error is the message the commands and the TUI show.
	}

	login.Cookies = &cookies

	return login, nil
}
