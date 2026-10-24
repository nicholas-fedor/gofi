// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package roster

import "net/url"

// serverHost returns the host name of a server's address, such as music.home.lan for
// https://nick@music.home.lan:4533/rest?u=nick. The scheme, user, port, path and query never
// show, because a token or a password can hide in them.
//
// Parameters:
//   - address: the server's address, as its account keeps it.
//
// Returns:
//   - string: the host name, or "" when the address does not parse or names no host.
func serverHost(address string) string {
	parsed, err := url.Parse(address)
	if err != nil {
		return ""
	}

	return parsed.Hostname()
}
