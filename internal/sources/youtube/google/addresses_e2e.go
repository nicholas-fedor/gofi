// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package google

import "os"

// BaseEnv names the variable a gofi built for the end-to-end tests reads the address of a fake
// Google from, such as the one package googletest serves, so the tests sign in to it and read
// its YouTube Data API. Only the e2e build reads it.
const BaseEnv = "GOFI_E2E_GOOGLE"

// addresses returns the addresses a client reaches: those of the server BaseEnv names, with
// Google's paths, or Google's own when it names none.
//
// Returns:
//   - device: the address that starts a device sign-in.
//   - token: the address that gives tokens.
//   - api: the address of the YouTube Data API.
//
//nolint:nonamedreturns // Same-type returns need names.
func addresses() (device, token, api string) {
	base := os.Getenv(BaseEnv)
	if base == "" {
		return deviceURL, tokenURL, apiURL
	}

	return base + "/device/code", base + "/token", base + "/youtube/v3"
}
