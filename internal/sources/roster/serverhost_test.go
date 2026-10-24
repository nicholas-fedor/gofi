// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package roster

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestServerHost covers the host name a server's address shows as: never its scheme, user,
// password, port, path, query or fragment, where a token can hide, the brackets of an IPv6
// address dropped, and nothing for an address that names no host or does not parse.
func TestServerHost(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"https://music.home.lan":                                  "music.home.lan",
		"https://nick:hunter2@music.home.lan:4533/rest?t=abc&s=1": "music.home.lan",
		"http://jellyfin.home.lan/web/#/home?api_key=secret":      "jellyfin.home.lan",
		"http://[fd00::12]:32400":                                 "fd00::12",
		"https://Plex.Example":                                    "Plex.Example",
		"music.home.lan":                                          "",
		"":                                                        "",
		"http://bad host:x":                                       "",
	}

	for address, want := range tests {
		t.Run(address, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, want, serverHost(address))
		})
	}
}
