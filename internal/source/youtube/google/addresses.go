// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package google

// addresses returns the addresses a client reaches: Google's own, or those of the server at
// base with Google's paths, such as the end-to-end tests' fake.
//
// Parameters:
//   - base: the server's base URL, or "" for Google.
//
// Returns:
//   - device: the address that starts a device sign-in.
//   - token: the address that gives tokens.
//   - api: the address of the YouTube Data API.
//
//nolint:nonamedreturns // Same-type returns need names.
func addresses(base string) (device, token, api string) {
	if base == "" {
		return deviceURL, tokenURL, apiURL
	}

	return base + "/device/code", base + "/token", base + "/youtube/v3"
}
