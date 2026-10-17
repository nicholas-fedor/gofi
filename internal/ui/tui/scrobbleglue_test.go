// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestScrobbleChanged covers the command that tells the Settings view a service was linked or
// unlinked.
func TestScrobbleChanged(t *testing.T) {
	t.Parallel()

	assert.Equal(t, scrobbleChangedMsg{}, scrobbleChanged()())
}
