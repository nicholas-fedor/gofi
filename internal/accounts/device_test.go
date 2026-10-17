// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestNewDeviceID covers device IDs naming gofi and differing each time.
func TestNewDeviceID(t *testing.T) {
	t.Parallel()

	first, err := NewDeviceID()
	require.NoError(t, err)

	second, err := NewDeviceID()
	require.NoError(t, err)

	assert.True(t, strings.HasPrefix(first, "gofi-"))
	assert.NotEqual(t, first, second)
}
