// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package platform

import (
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/ipc"
)

// TestHere covers the running system's features: the integrations on Linux alone, and an
// attach wherever a terminal passes over the socket.
func TestHere(t *testing.T) {
	t.Parallel()

	assert.Equal(t, Features{Integrations: runtime.GOOS == "linux", Attach: ipc.CanAttach()}, Here())
}

// TestAll covers every feature, as Linux has them.
func TestAll(t *testing.T) {
	t.Parallel()

	assert.Equal(t, Features{Integrations: true, Attach: true}, All())
}
