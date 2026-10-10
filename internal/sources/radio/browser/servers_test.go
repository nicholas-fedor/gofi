// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !e2e

package browser

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestDefaultServers covers gofi finding radio-browser's servers through DNS outside the
// end-to-end build.
func TestDefaultServers(t *testing.T) {
	t.Parallel()

	assert.Nil(t, defaultServers())
}
