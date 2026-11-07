// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"slices"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/signin"
)

// MethodOf returns the method a Subsonic account signs in with, from the credential fields the
// database records of it: [MethodAPIKey] for an account that keeps an API key, and
// [MethodPassword] for any other.
//
// Parameters:
//   - acct: the account.
//
// Returns:
//   - string: the method.
func MethodOf(acct *accounts.Account) string {
	if slices.Contains(acct.Fields, signin.FieldAPIKey) {
		return signin.MethodAPIKey
	}

	return signin.MethodPassword
}
