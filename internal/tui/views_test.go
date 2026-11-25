// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/assembly/mocks"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// fullTestModel builds a model at the 120x36 board's size in the dark appearance, showing the
// Queue board's queue. A mock controller with no expectations drives it.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *wiredModel: the model.
//   - *mocks.MockControls: the controller mock, for setting expectations.
func fullTestModel(t *testing.T) (*wiredModel, *mocks.MockControls) {
	t.Helper()

	m, ctrl := newTestModel(t, "dark")
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	m.Update(live.StateMsg(designtest.QueueState()))

	return m, ctrl
}
