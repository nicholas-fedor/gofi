// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// ErrGoogleLink is returned by [Kind.Revise] for an edit that turns on a Google account the source
// keeps no credentials for, which signs in through the device flow.
var ErrGoogleLink = errors.New("a Google account signs in through the device flow")

// ForgetGoogle has a YouTube source stop using its Google account and read the cookies cookies
// names, or none, and deletes the Google account's client ID, client secret and refresh token
// from the secrets store after the database records the change. A source that keeps no
// credentials never opens the store, so creds may be nil for it.
//
// Parameters:
//   - ctx: bounds the write and the deletes.
//   - db: the database.
//   - creds: the secrets store, or nil when the source keeps no credentials.
//   - acct: the source.
//   - cookies: the browser and profile to read cookies from, or nil for none.
//
// Returns:
//   - accounts.Account: the account as stored.
//   - error: [secrets.ErrUnavailable] for credentials to delete with a nil store,
//     [accounts.ErrNoAccount], or the database or secrets failure.
func ForgetGoogle(
	ctx context.Context, db *store.Store, creds secrets.Store, acct *accounts.Account, cookies *browsers.Cookies,
) (accounts.Account, error) {
	login := Login{Cookies: cloneCookies(cookies), Channel: "", Google: false}
	forgotten := *acct

	forgotten.User, forgotten.Extra = "", login.extra()

	if len(acct.Fields) == 0 {
		return accounts.Update(ctx, db, &forgotten) //nolint:wrapcheck // accounts errors already say what failed.
	}

	if creds == nil {
		return accounts.Account{}, fmt.Errorf("delete the Google sign-in of %s: %w", acct.Name, secrets.ErrUnavailable)
	}

	stored, err := accounts.Relink(ctx, db, creds, &forgotten, nil)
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
