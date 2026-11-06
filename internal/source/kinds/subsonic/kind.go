// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"slices"

	"github.com/nicholas-fedor/gofi/internal/source/accounts"
)

// The sign-in methods of a Subsonic server.
const (
	// MethodPassword signs in with the address, the user and the password. The password becomes a
	// salted token and goes no further.
	MethodPassword = "password"
	// MethodAPIKey signs in with the address and an API key, as OpenSubsonic servers take.
	MethodAPIKey = "api-key"
	// FieldAPIKey is the API key, a secret. [MethodAPIKey] takes it and the secrets store keeps it.
	FieldAPIKey = "apikey"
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
	if slices.Contains(acct.Fields, FieldAPIKey) {
		return MethodAPIKey
	}

	return MethodPassword
}
