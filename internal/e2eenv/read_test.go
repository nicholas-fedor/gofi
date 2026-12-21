// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !e2e

package e2eenv

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestReadIgnoresEnvironment covers a release build reading no overrides with every variable set,
// which keeps it from being pointed at another server.
func TestReadIgnoresEnvironment(t *testing.T) {
	for _, name := range variables() {
		t.Setenv(name, "http://127.0.0.1:9")
	}

	assert.Equal(t, Overrides{}, Read())
}
