// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !e2e

package e2eenv

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestReadIgnoresEnvironment keeps a release build from being pointed at another server: with
// every variable set, it still reads no overrides.
func TestReadIgnoresEnvironment(t *testing.T) {
	for _, name := range variables() {
		t.Setenv(name, "http://127.0.0.1:9")
	}

	assert.Equal(t, Overrides{}, Read())
}
