// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package process

import (
	"os"
	"runtime/debug"
)

// Memory limits.
const (
	// memoryLimitEnv is the variable that sets the Go runtime's memory limit. When it is set, gofi
	// sets no limit of its own.
	memoryLimitEnv = "GOMEMLIMIT"
	// defaultMemoryLimit is the soft limit of 512 MiB gofi sets when GOMEMLIMIT sets none, many
	// times what playing and browsing take.
	defaultMemoryLimit = 512 << 20
)

// Harden hardens the process, once, before anything else. Other programs may not attach to it or
// read its memory, and the heap has a soft limit of 512 MiB unless GOMEMLIMIT sets one.
func Harden() {
	undumpable()

	if os.Getenv(memoryLimitEnv) == "" {
		debug.SetMemoryLimit(defaultMemoryLimit)
	}
}
