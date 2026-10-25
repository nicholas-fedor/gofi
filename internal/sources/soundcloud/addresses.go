// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import "github.com/nicholas-fedor/gofi/internal/sources/soundcloud/oauth"

// addresses returns the addresses a source reaches: SoundCloud's own, or those of the server at
// base with SoundCloud's paths, such as the end-to-end tests' fake.
//
// Parameters:
//   - base: the server's base URL, or "" for SoundCloud.
//
// Returns:
//   - oauth.Endpoints: the sign-in's addresses.
//   - string: the address of the API.
func addresses(base string) (oauth.Endpoints, string) {
	if base == "" {
		return oauth.Endpoints{Authorize: authorizeURL, Token: tokenURL}, apiURL
	}

	return oauth.Endpoints{Authorize: base + "/authorize", Token: base + "/oauth/token"}, base
}
