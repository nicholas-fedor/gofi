// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package soundcloud

import (
	"os"

	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud/oauth"
)

// BaseEnv names the variable a gofi built for the end-to-end tests reads the address of a fake
// SoundCloud from, such as the one package soundcloudtest serves with its Direct option, so the
// tests sign in to it, read its API and play its streams. Only the e2e build reads it.
const BaseEnv = "GOFI_E2E_SOUNDCLOUD"

// addresses returns the addresses a source reaches: those of the server BaseEnv names, with
// SoundCloud's paths, or SoundCloud's own when it names none.
//
// Returns:
//   - oauth.Endpoints: the sign-in's addresses.
//   - string: the address of the API.
func addresses() (oauth.Endpoints, string) {
	base := os.Getenv(BaseEnv)
	if base == "" {
		return oauth.Endpoints{Authorize: authorizeURL, Token: tokenURL}, apiURL
	}

	return oauth.Endpoints{Authorize: base + "/authorize", Token: base + "/oauth/token"}, base
}
