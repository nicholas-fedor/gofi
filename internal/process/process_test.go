// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package process

import (
	"runtime/debug"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestHarden covers the memory limit: Harden sets its own when GOMEMLIMIT sets none, and leaves
// the one the variable set otherwise. It changes the runtime's limit and sets a variable, so it
// runs alone and puts the limit back.
func TestHarden(t *testing.T) {
	before := debug.SetMemoryLimit(-1)
	t.Cleanup(func() { debug.SetMemoryLimit(before) })

	t.Setenv(memoryLimitEnv, "")
	Harden()
	assert.Equal(t, int64(defaultMemoryLimit), debug.SetMemoryLimit(-1))

	debug.SetMemoryLimit(before)
	t.Setenv(memoryLimitEnv, "2GiB")
	Harden()
	assert.Equal(t, before, debug.SetMemoryLimit(-1))
}
