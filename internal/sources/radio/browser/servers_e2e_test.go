// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package browser

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestDefaultServersE2E covers the end-to-end build asking the server ServersEnv names in place
// of the ones DNS names, and DNS finding them when it names none. It sets the variable, so it
// runs alone.
func TestDefaultServersE2E(t *testing.T) {
	t.Setenv(ServersEnv, "http://127.0.0.1:9")
	assert.Equal(t, []string{"http://127.0.0.1:9"}, defaultServers())

	t.Setenv(ServersEnv, "")
	assert.Nil(t, defaultServers())
}
