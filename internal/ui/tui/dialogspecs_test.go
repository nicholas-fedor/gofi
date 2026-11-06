// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
)

// TestDialogAsk covers the dialog specs taking only the asks they answer: a message no view
// asks a dialog with is left to the other parts.
func TestDialogAsk(t *testing.T) {
	t.Parallel()

	m, _ := newTestModel(t, "dark")

	cmd, ok := m.dialogAsk(tea.KeyPressMsg{})
	assert.False(t, ok)
	assert.Nil(t, cmd)
	assert.Nil(t, m.view.dialog)
}
