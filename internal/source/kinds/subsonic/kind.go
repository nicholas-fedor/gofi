// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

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
