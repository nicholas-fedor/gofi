// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !e2e

package soundcloud

import "github.com/nicholas-fedor/gofi/internal/sources/soundcloud/oauth"

// addresses returns SoundCloud's addresses a source reaches.
//
// Returns:
//   - oauth.Endpoints: the sign-in's addresses.
//   - string: the address of the API.
func addresses() (oauth.Endpoints, string) {
	return oauth.Endpoints{Authorize: authorizeURL, Token: tokenURL}, apiURL
}
