// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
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

// TestDialogLandLeavesOtherMessages covers the dialogs' outcomes leaving a message that is no
// outcome to the other parts.
func TestDialogLandLeavesOtherMessages(t *testing.T) {
	t.Parallel()

	m, _ := newTestModel(t, "dark")

	_, ok := m.dialogLand(live.StateMsg{})
	assert.False(t, ok)
}

// TestWelcomeAskWithoutSetup covers the ask for the first run being taken by a model with nothing
// to keep what it picks with, which opens nothing.
func TestWelcomeAskWithoutSetup(t *testing.T) {
	t.Parallel()

	m, _ := newTestModel(t, "dark")
	m.opts.Setup = nil

	cmd, asked := m.dialogAsk(ask.WelcomeMsg{})
	assert.True(t, asked)
	assert.Nil(t, cmd)
	assert.Nil(t, m.view.welcome)
}
