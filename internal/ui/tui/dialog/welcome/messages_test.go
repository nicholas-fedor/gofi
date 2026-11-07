// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package welcome

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
)

// TestWelcomeLandOthers covers messages that are not the dialog's being left to the caller.
func TestWelcomeLandOthers(t *testing.T) {
	t.Parallel()

	r := newRig(t)

	cmd, closed, ok := r.dialog.Land(tea.FocusMsg{})
	assert.False(t, ok)
	assert.False(t, closed)
	assert.Nil(t, cmd)
}
