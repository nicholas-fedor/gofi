// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !e2e

package google

// addresses returns Google's addresses a client reaches.
//
// Returns:
//   - device: the address that starts a device sign-in.
//   - token: the address that gives tokens.
//   - api: the address of the YouTube Data API.
//
//nolint:nonamedreturns // Same-type returns need names.
func addresses() (device, token, api string) {
	return deviceURL, tokenURL, apiURL
}
