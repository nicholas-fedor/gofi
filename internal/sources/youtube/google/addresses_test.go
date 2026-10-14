// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !e2e

package google

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestAddresses covers a client reaching Google itself outside the end-to-end build.
func TestAddresses(t *testing.T) {
	t.Parallel()

	device, token, api := addresses()
	assert.Equal(t, deviceURL, device)
	assert.Equal(t, tokenURL, token)
	assert.Equal(t, apiURL, api)
}
