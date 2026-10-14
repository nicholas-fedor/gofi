// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package google

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestAddressesE2E covers the end-to-end build reaching the server BaseEnv names, with Google's
// paths, and Google itself when it names none. It sets the variable, so it runs alone.
func TestAddressesE2E(t *testing.T) {
	t.Setenv(BaseEnv, "http://127.0.0.1:9")

	device, token, api := addresses()
	assert.Equal(t, "http://127.0.0.1:9/device/code", device)
	assert.Equal(t, "http://127.0.0.1:9/token", token)
	assert.Equal(t, "http://127.0.0.1:9/youtube/v3", api)

	t.Setenv(BaseEnv, "")

	device, _, _ = addresses()
	assert.Equal(t, deviceURL, device)
}
