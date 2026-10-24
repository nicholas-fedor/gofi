// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package process

import (
	"os"
	"runtime/debug"
)

// Memory limits.
const (
	// memoryLimitEnv names the variable that sets the Go runtime's memory limit, which wins over
	// gofi's own.
	memoryLimitEnv = "GOMEMLIMIT"
	// defaultMemoryLimit is the soft limit gofi sets when memoryLimitEnv sets none, many times
	// what playing and browsing take.
	defaultMemoryLimit = 512 << 20
)

// Harden hardens the process: other programs may not attach to it or read its memory, and the
// heap has a soft limit unless [memoryLimitEnv] sets one. It runs once, before anything else.
func Harden() {
	undumpable()

	if os.Getenv(memoryLimitEnv) == "" {
		debug.SetMemoryLimit(defaultMemoryLimit)
	}
}
