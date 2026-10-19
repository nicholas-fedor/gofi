// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build unix

package ipc

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestCanAttach covers Unix systems, which pass a terminal over the socket.
func TestCanAttach(t *testing.T) {
	t.Parallel()

	assert.True(t, CanAttach())
}
