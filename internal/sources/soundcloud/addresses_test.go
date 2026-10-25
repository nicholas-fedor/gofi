// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud/oauth"
)

// TestAddresses covers a source reaching SoundCloud itself, and a server at a base URL with
// SoundCloud's paths.
func TestAddresses(t *testing.T) {
	t.Parallel()

	ends, api := addresses("")
	assert.Equal(t, oauth.Endpoints{Authorize: authorizeURL, Token: tokenURL}, ends)
	assert.Equal(t, apiURL, api)

	ends, api = addresses("http://127.0.0.1:9")
	assert.Equal(t, oauth.Endpoints{Authorize: "http://127.0.0.1:9/authorize", Token: "http://127.0.0.1:9/oauth/token"}, ends)
	assert.Equal(t, "http://127.0.0.1:9", api)
}
