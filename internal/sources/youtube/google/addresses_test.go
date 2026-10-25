// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package google

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestAddresses covers a client reaching Google itself, and a server at a base URL with Google's
// paths.
func TestAddresses(t *testing.T) {
	t.Parallel()

	device, token, api := addresses("")
	assert.Equal(t, deviceURL, device)
	assert.Equal(t, tokenURL, token)
	assert.Equal(t, apiURL, api)

	device, token, api = addresses("http://127.0.0.1:9")
	assert.Equal(t, "http://127.0.0.1:9/device/code", device)
	assert.Equal(t, "http://127.0.0.1:9/token", token)
	assert.Equal(t, "http://127.0.0.1:9/youtube/v3", api)
}
